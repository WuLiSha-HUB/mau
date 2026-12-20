package packexec

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// workflow 原生执行面（dsh 的 workflow / claude-code 的 Workflow）。
//
// 对侧实现（读源码 / 二进制取证）：
//   - dsh：`dsh-tool-workflow` + `dsh-workflow-ptc` —— 一个 Node PTC 子进程里跑 guest JS
//     （顶层 await + `return`），钩子 agent(prompt,opts) / parallel(thunks) / pipeline(items,...stages)
//     / phase(title) / log(msg) / args；agent() 由宿主启动 subagent 并等待文本或结构化结果。
//   - claude-code：Workflow 工具 —— 脚本 `export const meta = {name,description,phases}` + 同一族钩子，
//     客户端内 VM 执行 + 子代理编排。
//
// Mau 原生实现：Node 子进程跑脚本，钩子经 stdin/stdout JSON 行协议回到 Go；
// agent() 走本包已有的本地子代理执行面（Config.Subagent：同一 LLM 端点的独立子会话）。
// 边界：claude-code 恒后台（返回 task id + 完成后系统消息）；dsh run_in_background=true 后台（本包 job 簿）；
// 其余同步。claude-code 脚本来源 scriptPath（读文件）> script（内联，落盘副本）> name（查预置库
// workspace:tools/workflows/<name>.js）；resumeFromRunId 读 .runs/<run>.journal.json 按位置重放
// （缓存命中的 agent() 直接回结果，重放到第一个 prompt 变化处后全部实测）；agent 并发上限 = CPU 并行度。

const workflowRunnerJS = `'use strict';
const fs = require('fs');
const readline = require('readline');

const guestPath = process.argv[2];
const argsPath = process.argv[3];
const mode = process.argv[4] || 'dsh';

const rawWrite = process.stdout.write.bind(process.stdout);
function send(obj) { rawWrite(JSON.stringify(obj) + '\n'); }
// 脚本里的 console.log / stdout 写 → 作为 log 事件回宿主，不污染协议流。
process.stdout.write = function (chunk) {
  try { send({ type: 'log', message: String(chunk) }); } catch (e) {}
  return true;
};

let argsData = {};
try { argsData = JSON.parse(fs.readFileSync(argsPath, 'utf8')); } catch (e) { argsData = {}; }

let pending = new Map();
let seq = 0;
const rl = readline.createInterface({ input: process.stdin, crlfDelay: Infinity });
rl.on('line', function (line) {
  if (!line) return;
  let m;
  try { m = JSON.parse(line); } catch (e) { return; }
  const p = pending.get(m.id);
  if (!p) return;
  pending.delete(m.id);
  p(m);
});
function rpc(payload) {
  return new Promise(function (resolve) {
    const id = ++seq;
    pending.set(id, resolve);
    send(Object.assign({ id: id }, payload));
  });
}

let agentsStarted = 0;
const MAX_AGENTS = 1000;
const MAX_ITEMS = 4096;

function Fatal(message) { this.message = message; this.fatal = true; this.stack = (new Error(message)).stack; }
Fatal.prototype = Object.create(Error.prototype);
Fatal.prototype.constructor = Fatal;

function defaultLabel(prompt) {
  const nl = prompt.indexOf('\n');
  const line = nl === -1 ? prompt : prompt.slice(0, nl);
  return line.length <= 48 ? line : line.slice(0, 47) + '…';
}

function typeOk(type, v) {
  if (type === 'null') return v === null;
  if (type === 'object') return v !== null && typeof v === 'object' && !Array.isArray(v);
  if (type === 'array') return Array.isArray(v);
  if (type === 'string') return typeof v === 'string';
  if (type === 'boolean') return typeof v === 'boolean';
  if (type === 'number') return typeof v === 'number' && isFinite(v);
  if (type === 'integer') return typeof v === 'number' && Number.isInteger(v);
  return true;
}

function validate(schema, v, path) {
  if (!schema || typeof schema !== 'object') return null;
  if (schema.const !== undefined) {
    if (JSON.stringify(schema.const) !== JSON.stringify(v)) return path + ' must equal ' + JSON.stringify(schema.const);
  }
  if (Array.isArray(schema.enum)) {
    if (!schema.enum.some(function (x) { return JSON.stringify(x) === JSON.stringify(v); })) return path + ' must be one of ' + JSON.stringify(schema.enum);
  }
  if (Array.isArray(schema.oneOf)) {
    let ok = 0;
    for (const sub of schema.oneOf) if (validate(sub, v, path) === null) ok++;
    if (ok !== 1) return path + ' must match exactly one oneOf branch';
  }
  if (schema.type !== undefined) {
    const types = Array.isArray(schema.type) ? schema.type : [schema.type];
    if (!types.some(function (t) { return typeOk(t, v); })) return path + ' must be of type ' + types.join('|');
  }
  if (v !== null && typeof v === 'object' && !Array.isArray(v)) {
    const req = Array.isArray(schema.required) ? schema.required : [];
    for (const k of req) if (!(k in v)) return path + '.' + k + ' is required';
    const props = (schema.properties && typeof schema.properties === 'object') ? schema.properties : {};
    for (const k of Object.keys(v)) {
      if (k in props) {
        const err = validate(props[k], v[k], path + '.' + k);
        if (err) return err;
      } else if (schema.additionalProperties === false) {
        return path + '.' + k + ' is not allowed';
      } else if (schema.additionalProperties && typeof schema.additionalProperties === 'object') {
        const err = validate(schema.additionalProperties, v[k], path + '.' + k);
        if (err) return err;
      }
    }
  }
  if (Array.isArray(v) && schema.items && typeof schema.items === 'object') {
    for (let i = 0; i < v.length; i++) {
      const err = validate(schema.items, v[i], path + '[' + i + ']');
      if (err) return err;
    }
  }
  return null;
}

function checkSchemaShape(schema) {
  if (!schema || typeof schema !== 'object' || Array.isArray(schema)) return 'schema must be an object';
  if (schema.type !== 'object') return 'schema root must be type "object"';
  const allowed = ['type', 'properties', 'required', 'additionalProperties', 'items', 'enum', 'const', 'oneOf'];
  function walk(s, where) {
    if (!s || typeof s !== 'object' || Array.isArray(s)) return where + ' must be an object';
    for (const k of Object.keys(s)) if (allowed.indexOf(k) === -1) return where + '.' + k + ' is not supported';
    if (s.type !== undefined) {
      const ts = Array.isArray(s.type) ? s.type : [s.type];
      for (const t of ts) if (['object', 'array', 'string', 'number', 'integer', 'boolean', 'null'].indexOf(t) === -1) return where + '.type invalid: ' + t;
    }
    if (s.properties) for (const k of Object.keys(s.properties)) { const e = walk(s.properties[k], where + '.properties.' + k); if (e) return e; }
    if (s.items) { const e = walk(s.items, where + '.items'); if (e) return e; }
    if (s.additionalProperties && typeof s.additionalProperties === 'object') { const e = walk(s.additionalProperties, where + '.additionalProperties'); if (e) return e; }
    if (s.oneOf) for (let i = 0; i < s.oneOf.length; i++) { const e = walk(s.oneOf[i], where + '.oneOf[' + i + ']'); if (e) return e; }
    if (s.enum !== undefined && !Array.isArray(s.enum)) return where + '.enum must be an array';
    return null;
  }
  return walk(schema, 'schema');
}

async function agent(prompt, opts) {
  if (typeof prompt !== 'string' || prompt.length === 0) throw new Fatal('agent() requires a non-empty prompt string');
  let o = {};
  if (opts !== undefined) {
    if (opts === null || typeof opts !== 'object' || Array.isArray(opts)) throw new Fatal('agent() options must be an object');
    o = opts;
  }
  for (const k of Object.keys(o)) {
    if (['label', 'phase', 'schema', 'provider', 'model'].indexOf(k) === -1) {
      throw new Fatal('agent() option "' + k + '" is not recognized (supported: label, phase, schema, provider, model)');
    }
  }
  if (o.schema !== undefined) {
    const e = checkSchemaShape(o.schema);
    if (e) throw new Fatal('agent() schema is outside the supported subset — ' + e);
  }
  if (agentsStarted >= MAX_AGENTS) throw new Fatal('this run reached its total agent cap (' + MAX_AGENTS + ')');
  agentsStarted++;
  const r = await rpc({ type: 'agent', prompt: prompt, label: o.label || defaultLabel(prompt) });
  if (r.error) throw new Fatal(String(r.error));
  if (r.value === null || r.value === undefined) return null;
  if (o.schema !== undefined) {
    let value = r.value;
    if (typeof value === 'string') {
      let text = value.trim();
      const bt = String.fromCharCode(96);
      const fence = text.match(new RegExp(bt + bt + bt + '(?:json)?([\\s\\S]*?)' + bt + bt + bt));
      if (fence) text = fence[1].trim();
      let parsed = null;
      try { parsed = JSON.parse(text); } catch (e) {
        const a = text.indexOf('{'); const b = text.lastIndexOf('}');
        if (a >= 0 && b > a) { try { parsed = JSON.parse(text.slice(a, b + 1)); } catch (e2) { parsed = null; } }
      }
      if (parsed === null || parsed === undefined) return null;
      value = parsed;
    }
    if (validate(o.schema, value, '$') !== null) return null;
    return value;
  }
  return r.value;
}

async function parallel(thunks) {
  if (!Array.isArray(thunks)) throw new Fatal('parallel() requires an array of zero-argument functions');
  if (thunks.length > MAX_ITEMS) throw new Fatal('parallel() received ' + thunks.length + ' items — over the per-call cap (' + MAX_ITEMS + ')');
  thunks.forEach(function (t, i) { if (typeof t !== 'function') throw new Fatal('parallel() item ' + i + ' is not a function'); });
  return Promise.all(thunks.map(async function (t) {
    try { return await t(); } catch (e) { if (e && e.fatal) throw e; return null; }
  }));
}

async function pipeline(items) {
  const stages = Array.prototype.slice.call(arguments, 1);
  if (!Array.isArray(items)) throw new Fatal('pipeline() requires an items array');
  if (items.length > MAX_ITEMS) throw new Fatal('pipeline() received ' + items.length + ' items — over the per-call cap (' + MAX_ITEMS + ')');
  if (stages.length === 0) throw new Fatal('pipeline() requires at least one stage function');
  stages.forEach(function (s, i) { if (typeof s !== 'function') throw new Fatal('pipeline() stage ' + i + ' is not a function'); });
  return Promise.all(items.map(async function (item, index) {
    let value = item;
    try {
      for (const stage of stages) value = await stage(value, item, index);
      return value;
    } catch (e) {
      if (e && e.fatal) throw e;
      return null;
    }
  }));
}

function phase(title) {
  if (typeof title !== 'string' || title.length === 0) throw new Fatal('phase() requires a non-empty title string');
  send({ type: 'phase', title: title });
}

function log(message) {
  if (typeof message !== 'string') throw new Fatal('log() requires a message string');
  send({ type: 'log', message: message });
}

function extractMeta(src) {
  const m = src.match(/export\s+const\s+meta\s*=\s*/);
  if (!m) return null;
  const start = m.index + m[0].length;
  if (src[start] !== '{') return null;
  let depth = 0, i = start, inStr = null, esc = false;
  for (; i < src.length; i++) {
    const ch = src[i];
    if (inStr) {
      if (esc) { esc = false; continue; }
      if (ch === '\\') { esc = true; continue; }
      if (ch === inStr) inStr = null;
      continue;
    }
    if (ch === '"' || ch === "'" || ch === String.fromCharCode(96)) { inStr = ch; continue; }
    if (ch === '{') depth++;
    else if (ch === '}') { depth--; if (depth === 0) { i++; break; } }
  }
  const lit = src.slice(start, i);
  try { return Function('return (' + lit + ')')(); } catch (e) { return null; }
}

(async function main() {
  let src = fs.readFileSync(guestPath, 'utf8');
  let meta = null;
  if (mode === 'claude-code') {
    meta = extractMeta(src);
    src = src.replace(/^\s*export\s+/gm, '');
  }
  const AsyncFunction = Object.getPrototypeOf(async function () {}).constructor;
  let fn;
  try {
    fn = new AsyncFunction('agent', 'parallel', 'pipeline', 'phase', 'log', 'args', 'budget', src);
  } catch (e) {
    send({ type: '__error', message: 'workflow script does not parse: ' + String((e && e.message) || e), agentsStarted: 0, meta: meta });
    process.exit(0);
  }
  const budget = { total: MAX_AGENTS, spent: function () { return agentsStarted; }, remaining: function () { return MAX_AGENTS - agentsStarted; } };
  try {
    const value = await fn(agent, parallel, pipeline, phase, log, argsData, budget);
    send({ type: '__result', value: value === undefined ? null : value, agentsStarted: agentsStarted, meta: meta });
  } catch (e) {
    send({ type: '__error', message: String((e && e.message) || e), agentsStarted: agentsStarted, meta: meta });
  }
  process.exit(0);
})();
`

// wfLine 是子进程 stdout 的一行 JSON 协议消息。
type wfLine struct {
	Type          string          `json:"type"`
	ID            int             `json:"id"`
	Prompt        string          `json:"prompt"`
	Label         string          `json:"label"`
	Value         json.RawMessage `json:"value"`
	Error         string          `json:"error"`
	Message       string          `json:"message"`
	Title         string          `json:"title"`
	AgentsStarted int             `json:"agentsStarted"`
	Meta          json.RawMessage `json:"meta"`
}

// workflowLibAddr 是预置工作流库的受控根地址（claude-code Workflow 的 name 参数查这里 <name>.js）。
const workflowLibAddr = "workspace:tools/workflows"

// workflowRunAddr 是 claude-code Workflow 每次调用落盘脚本副本的目录（结果文本报路径 · 供 scriptPath 迭代）。
const workflowRunAddr = "workspace:tools/workflows/.runs"

// workflowPlan 是 workflow 调用的执行计划——参数校验 + 脚本来源解析的产物。
type workflowPlan struct {
	script   string // 最终脚本文本
	scriptAt string // claude-code：脚本落盘路径（结果文本报出，供 scriptPath 迭代）；空 = 无
	// resume claude-code resumeFromRunId：非 nil = 该 run 的 journal（按位置重放 agent 结果）
	resume *workflowJournal
}

// workflowJournal 是 claude-code Workflow 的按位置 journal——resumeFromRunId 的重放账本。
//
// 语义（对齐客户端「按位置缓存 agent() 结果，重放到第一个失败/变化处」）：
//   - 每次 claude-code Workflow 调用（run id = task id）把 agent() 的成功结果按调用序号记到
//     workspace:tools/workflows/.runs/<runid>.journal.json
//   - resumeFromRunId 给旧 run id：脚本从 journal 记录的 scriptPath 重读；从开头起序号与
//     prompt 都对得上的 agent() 直接返回缓存结果（不再调子代理），第一个对不上处之后全部实测并续写 journal。
type workflowJournal struct {
	RunID        string                 `json:"runId"`
	ScriptSha256 string                 `json:"scriptSha256"`
	ScriptPath   string                 `json:"scriptPath,omitempty"`
	Entries      []workflowJournalEntry `json:"entries"`
}

// workflowJournalEntry 是一次 agent() 调用的缓存（Index 1 起）。
type workflowJournalEntry struct {
	Index  int    `json:"index"`
	Prompt string `json:"prompt"`
	Result string `json:"result"`
}

// scriptSha256 脚本内容哈希（十六进制）。
func scriptSha256(script string) string {
	sum := sha256.Sum256([]byte(script))
	return hex.EncodeToString(sum[:])
}

// workflowJournalPath 返回某 run 的 journal 落盘路径（.runs/<runid>.journal.json）。
func (c *core) workflowJournalPath(runID string) (string, string) {
	dir, etext := c.workflowRunDir()
	if etext != "" {
		return "", etext
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", errText("WORKFLOW_JOURNAL", "建 journal 目录失败："+dir+"（"+err.Error()+"）")
	}
	return filepath.Join(dir, runID+".journal.json"), ""
}

// writeWorkflowJournal 落盘 journal（覆盖写；fail-visible 由后续读回验证兜底，这里只落盘）。
func writeWorkflowJournal(path string, j *workflowJournal) {
	if path == "" || j == nil {
		return
	}
	sort.Slice(j.Entries, func(i, k int) bool { return j.Entries[i].Index < j.Entries[k].Index })
	b, err := json.Marshal(j)
	if err != nil {
		return
	}
	_ = os.WriteFile(path, b, 0o644)
}

// loadWorkflowJournal 读某 run 的 journal。
func (c *core) loadWorkflowJournal(runID string) (*workflowJournal, string) {
	path, etext := c.workflowJournalPath(runID)
	if etext != "" {
		return nil, etext
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errText("WORKFLOW_RESUME_NOT_FOUND", "workflow run `"+runID+"` 的 journal 不存在（无法 resume）——可去掉 resumeFromRunId 从头重跑")
	}
	var j workflowJournal
	if json.Unmarshal(data, &j) != nil || j.RunID == "" {
		return nil, errText("WORKFLOW_RESUME_JOURNAL", "workflow run `"+runID+"` 的 journal 损坏："+path)
	}
	return &j, ""
}

// runWorkflowText 执行 workflow 的脚本编排（同步等待）——Node 子进程 + 钩子回宿主。
//
// 返回工具结果文本（成功 / Error: …）。
func (c *core) runWorkflowText(pack string, a argsObj, sub func(prompt string) string, base string) string {
	plan, etext := c.planWorkflow(pack, a)
	if etext != "" {
		return etext
	}
	return runWorkflow(pack, a, plan, sub, base, nil, nil, "")
}

// planWorkflow 校验参数并解析脚本来源：
//   - claude-code：resumeFromRunId（读该 run 的 journal · 脚本 = journal 记录的 scriptPath）
//     > scriptPath（读文件）> script（内联，落盘副本）> name（查预置库 <name>.js）
//   - dsh：script + meta（name / description 必填）
func (c *core) planWorkflow(pack string, a argsObj) (*workflowPlan, string) {
	if pack != "claude-code" {
		meta := a.obj("meta")
		if meta == nil {
			return nil, "Error: workflow meta is required (name, description)"
		}
		if strings.TrimSpace(meta.str("name")) == "" || strings.TrimSpace(meta.str("description")) == "" {
			return nil, `Error: workflow meta requires non-empty "name" and "description"`
		}
		script := a.str("script")
		if strings.TrimSpace(script) == "" {
			return nil, "Error: workflow script is required"
		}
		return &workflowPlan{script: script}, ""
	}
	if rid := strings.TrimSpace(a.str("resumeFromRunId")); rid != "" {
		if !safeWorkflowName(rid) {
			return nil, errText("WORKFLOW_RESUME_ID", "resumeFromRunId 非法（只允许字母数字与 _ - .）："+rid)
		}
		j, etext := c.loadWorkflowJournal(rid)
		if etext != "" {
			return nil, etext
		}
		if strings.TrimSpace(j.ScriptPath) == "" {
			return nil, errText("WORKFLOW_RESUME_SCRIPT", "workflow run `"+rid+"` 没有记录脚本路径，无法 resume——可去掉 resumeFromRunId 从头重跑")
		}
		script, etext := readWorkflowScriptFile(j.ScriptPath, "resumeFromRunId")
		if etext != "" {
			return nil, etext
		}
		return &workflowPlan{script: script, scriptAt: j.ScriptPath, resume: j}, ""
	}
	if sp := strings.TrimSpace(a.str("scriptPath")); sp != "" {
		abs, etext := c.workflowScriptPath(sp)
		if etext != "" {
			return nil, etext
		}
		script, etext := readWorkflowScriptFile(abs, "scriptPath")
		if etext != "" {
			return nil, etext
		}
		return &workflowPlan{script: script, scriptAt: abs}, ""
	}
	if script := a.str("script"); strings.TrimSpace(script) != "" {
		saved, etext := c.saveWorkflowScript(script)
		if etext != "" {
			return nil, etext
		}
		return &workflowPlan{script: script, scriptAt: saved}, ""
	}
	if name := strings.TrimSpace(a.str("name")); name != "" {
		abs, etext := c.lookupWorkflowByName(name)
		if etext != "" {
			return nil, etext
		}
		script, etext := readWorkflowScriptFile(abs, "name")
		if etext != "" {
			return nil, etext
		}
		return &workflowPlan{script: script, scriptAt: abs}, ""
	}
	return nil, "Error: workflow script is required"
}

// workflowScriptPath 把 scriptPath 参数解析为可读文件路径（受控根地址 / 绝对 / 相对 cwd）。
func (c *core) workflowScriptPath(p string) (string, string) {
	if c.cfg.FS != nil {
		abs, err := c.cfg.FS.Resolve(p, false)
		if err != nil {
			return "", errText("WORKFLOW_SCRIPT_PATH", "scriptPath 解析失败："+p+"（"+err.Error()+"）")
		}
		return abs, ""
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(c.getCwd(), p)
	}
	return filepath.Clean(p), ""
}

// readWorkflowScriptFile 读脚本文件（scriptPath / name 两条来源共用）。
func readWorkflowScriptFile(abs, via string) (string, string) {
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", errText("WORKFLOW_SCRIPT_READ", via+" 读取失败："+abs+"（"+err.Error()+"）")
	}
	script := string(data)
	if strings.TrimSpace(script) == "" {
		return "", errText("WORKFLOW_SCRIPT_EMPTY", via+" 指向的脚本文件为空："+abs)
	}
	return script, ""
}

// workflowLibDir 返回预置工作流库目录（workspace:tools/workflows）。
// 无 fs.Service（单测）时按 cwd 下的 tools/workflows 对齐同一相对路径。
func (c *core) workflowLibDir() (string, string) {
	if c.cfg.FS != nil {
		abs, err := c.cfg.FS.Resolve(workflowLibAddr, false)
		if err != nil {
			return "", errText("WORKFLOW_LIB", "解析工作流库目录失败（"+workflowLibAddr+"）："+err.Error())
		}
		return abs, ""
	}
	return filepath.Join(c.getCwd(), "tools", "workflows"), ""
}

// workflowRunDir 返回脚本副本落盘目录（workspace:tools/workflows/.runs）。
func (c *core) workflowRunDir() (string, string) {
	if c.cfg.FS != nil {
		abs, err := c.cfg.FS.Resolve(workflowRunAddr, true)
		if err != nil {
			return "", errText("WORKFLOW_RUNDIR", "解析脚本落盘目录失败（"+workflowRunAddr+"）："+err.Error())
		}
		return abs, ""
	}
	return filepath.Join(c.getCwd(), "tools", "workflows", ".runs"), ""
}

// saveWorkflowScript 把内联 script 落一份副本（会话持久位），返回路径——供 scriptPath 反复迭代。
func (c *core) saveWorkflowScript(script string) (string, string) {
	dir, etext := c.workflowRunDir()
	if etext != "" {
		return "", etext
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", errText("WORKFLOW_SCRIPT_SAVE", "建脚本落盘目录失败："+dir+"（"+err.Error()+"）")
	}
	abs := filepath.Join(dir, "wf_"+strconv.FormatInt(time.Now().UnixNano(), 36)+".js")
	if err := os.WriteFile(abs, []byte(script), 0o644); err != nil {
		return "", errText("WORKFLOW_SCRIPT_SAVE", "写脚本副本失败："+abs+"（"+err.Error()+"）")
	}
	return abs, ""
}

// lookupWorkflowByName 在预置库（workspace:tools/workflows）按 name 找 <name>.js。
func (c *core) lookupWorkflowByName(name string) (string, string) {
	stem := strings.TrimSuffix(strings.TrimSpace(name), ".js")
	if !safeWorkflowName(stem) {
		return "", errText("WORKFLOW_NAME_INVALID", "name 只允许字母数字与 _ - .（不含路径分隔符）："+name)
	}
	dir, etext := c.workflowLibDir()
	if etext != "" {
		return "", etext
	}
	abs := filepath.Join(dir, stem+".js")
	if info, err := os.Stat(abs); err == nil && !info.IsDir() {
		return abs, ""
	}
	names := listWorkflowNames(dir)
	if len(names) == 0 {
		return "", errText("WORKFLOW_NOT_FOUND", `预置工作流 "`+name+`" 不存在：库 `+workflowLibAddr+` 里没有 .js 文件（放 `+stem+`.js 后重试）`)
	}
	return "", errText("WORKFLOW_NOT_FOUND", `预置工作流 "`+name+`" 不存在（库 `+workflowLibAddr+` 现有：`+strings.Join(names, "、")+`）`)
}

// safeWorkflowName 校验工作流名——不许路径分隔符 / 上跳。
func safeWorkflowName(name string) bool {
	if name == "" || strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		return false
	}
	for _, r := range name {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.'
		if !ok {
			return false
		}
	}
	return true
}

// listWorkflowNames 列出库目录里的 .js 文件名（去后缀 · 跳过点开头 / 子目录）。
func listWorkflowNames(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		n := e.Name()
		if strings.HasPrefix(n, ".") || !strings.HasSuffix(n, ".js") {
			continue
		}
		names = append(names, strings.TrimSuffix(n, ".js"))
	}
	return names
}

// startWorkflowAsync 把 workflow 起成后台任务（按客户端语义：claude-code 恒后台；dsh run_in_background=true）。
//
// 立即返回任务号；结果落本包 job 簿输出（job_output / job_list / job_kill），完成时经 Config.Notify 发系统消息。
func (c *core) startWorkflowAsync(pack string, a argsObj, sub func(prompt string) string) string {
	plan, etext := c.planWorkflow(pack, a)
	if etext != "" {
		return etext
	}
	job := c.registerJob("workflow ("+pack+")", nil)
	jobID := job.id
	taskID := "wf_" + jobID + "-" + strconv.FormatInt(time.Now().Unix(), 36)
	// claude-code：每次调用一份 journal（按位置缓存 agent() 结果）——resumeFromRunId 的重放账本。
	// resume 时续写原 run 的 journal（RunID 不变）；新 run 用 taskID 新建。
	journal := plan.resume
	journalPath := ""
	if pack == "claude-code" {
		if journal != nil {
			if p, etext := c.workflowJournalPath(journal.RunID); etext == "" {
				journalPath = p
			}
		} else {
			journal = &workflowJournal{RunID: taskID, ScriptSha256: scriptSha256(plan.script), ScriptPath: plan.scriptAt}
			if p, etext := c.workflowJournalPath(taskID); etext == "" {
				journalPath = p
				writeWorkflowJournal(journalPath, journal)
			}
		}
	}
	go func() {
		res := runWorkflow(pack, a, plan, sub, c.getCwd(), func(cmd *exec.Cmd) { job.setCmd(cmd) }, journal, journalPath)
		job.writeOut([]byte(res))
		job.finish(0)
		if c.cfg.Notify != nil {
			c.cfg.Notify(workflowNotice(pack, jobID, taskID, res))
		}
	}()
	if pack == "claude-code" {
		msg := "Workflow started in background (task id: " + taskID + "). A <task-notification> will arrive when it completes."
		if plan.scriptAt != "" {
			msg += "\nScript path: " + plan.scriptAt + "（编辑后用 scriptPath 重跑即可迭代）"
		}
		return msg
	}
	return "job " + jobID + " started in background（用 job_output 取结果 / job_kill 终止）"
}

// workflowNotice 后台 workflow 完成通知的正文（SystemAuto 消息）。
func workflowNotice(pack, jobID, taskID, result string) string {
	if pack == "claude-code" {
		return "（系统自动 · 后台任务）<task-notification> " + taskID + "\n" + result
	}
	return "（系统自动 · 后台任务）workflow job " + jobID + " 完成：\n" + result
}

// runWorkflow 执行 workflow 的脚本编排——Node 子进程 + 钩子回宿主（onReady 在进程起来后回填句柄）。
func runWorkflow(pack string, a argsObj, plan *workflowPlan, sub func(prompt string) string, base string, onReady func(cmd *exec.Cmd), journal *workflowJournal, journalPath string) string {
	isClaude := pack == "claude-code"
	script := plan.script
	argsRaw := "null"
	if a.has("args") {
		argsRaw = string(a["args"])
	}
	node := nodeExe()
	if node == "" {
		return errText("NODE_MISSING", "未找到 node.exe（workflow 需要本机 Node 运行时）")
	}
	dir, err := os.MkdirTemp("", "mau-wf-*")
	if err != nil {
		return errText("TMP", err.Error())
	}
	defer os.RemoveAll(dir)
	runnerPath := filepath.Join(dir, "runner.js")
	guestPath := filepath.Join(dir, "guest.js")
	argsPath := filepath.Join(dir, "args.json")
	if err := os.WriteFile(runnerPath, []byte(workflowRunnerJS), 0o644); err != nil {
		return errText("TMP", err.Error())
	}
	if err := os.WriteFile(guestPath, []byte(script), 0o644); err != nil {
		return errText("TMP", err.Error())
	}
	if err := os.WriteFile(argsPath, []byte(argsRaw), 0o644); err != nil {
		return errText("TMP", err.Error())
	}
	mode := "dsh"
	if isClaude {
		mode = "claude-code"
	}
	cmd := exec.Command(node, runnerPath, guestPath, argsPath, mode)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if strings.TrimSpace(base) != "" {
		cmd.Dir = base
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return errText("NODE_LAUNCH", err.Error())
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return errText("NODE_LAUNCH", err.Error())
	}
	var errBuf strings.Builder
	cmd.Stderr = &stringWriter{b: &errBuf}
	if err := cmd.Start(); err != nil {
		return errText("NODE_LAUNCH", err.Error())
	}
	if onReady != nil {
		onReady(cmd)
	}
	lines := make(chan wfLine, 4)
	eof := make(chan struct{})
	go func() {
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 0, 1<<20), 64<<20)
		for sc.Scan() {
			raw := append([]byte(nil), sc.Bytes()...)
			var m wfLine
			if json.Unmarshal(raw, &m) != nil {
				continue
			}
			lines <- m
		}
		close(eof)
	}()
	var replyMu sync.Mutex
	reply := func(id int, value any, errMsg string) {
		obj := map[string]any{"id": id}
		if errMsg != "" {
			obj["error"] = errMsg
		} else {
			obj["value"] = value
		}
		b, _ := json.Marshal(obj)
		replyMu.Lock()
		_, _ = stdin.Write(append(b, '\n'))
		replyMu.Unlock()
	}
	// agent 并发：FIFO 信号量 = CPU 并行度（dsh maxConcurrentAgents 默认 0 → 从 CPU 并行度解算）。
	conc := runtime.NumCPU()
	if conc < 1 {
		conc = 1
	}
	agentSem := make(chan struct{}, conc)
	var agentWG sync.WaitGroup
	var journalMu sync.Mutex
	agentSeq := 0
	var final *wfLine
	var runErr string
	deadline := time.After(600 * time.Second)
loop:
	for {
		select {
		case <-deadline:
			killTree(cmd)
			return errText("TIMEOUT", "workflow 执行超时（600 s）")
		case m := <-lines:
			switch m.Type {
			case "agent":
				agentSeq++
				if plan.resume != nil && agentSeq <= len(plan.resume.Entries) && plan.resume.Entries[agentSeq-1].Index == agentSeq {
					if entry := plan.resume.Entries[agentSeq-1]; entry.Prompt == m.Prompt {
						reply(m.ID, entry.Result, "")
						continue
					}
					// 第一个变化处：截断到这一调用之前，之后全部实测
					plan.resume.Entries = plan.resume.Entries[:agentSeq-1]
					plan.resume = nil
					writeWorkflowJournal(journalPath, journal)
				}
				if sub == nil {
					reply(m.ID, nil, "宿主未注入本地子会话（子代理执行面未接入）")
					continue
				}
				agentWG.Add(1)
				go func(msg wfLine, seq int) {
					defer agentWG.Done()
					agentSem <- struct{}{}
					defer func() { <-agentSem }()
					res := sub(msg.Prompt)
					if strings.HasPrefix(res, "ERR|") {
						reply(msg.ID, nil, "")
						return
					}
					reply(msg.ID, res, "")
					if journal != nil {
						journalMu.Lock()
						journal.Entries = append(journal.Entries, workflowJournalEntry{Index: seq, Prompt: msg.Prompt, Result: res})
						writeWorkflowJournal(journalPath, journal)
						journalMu.Unlock()
					}
				}(m, agentSeq)
			case "phase", "log":
				if c := m.Title; c == "" {
					c = m.Message
				}
			case "__result":
				final = &m
				break loop
			case "__error":
				runErr = m.Message
				final = &m
				break loop
			}
		case <-eof:
			break loop
		}
	}
	_ = stdin.Close()
	waitDone := make(chan struct{})
	go func() { _ = cmd.Wait(); close(waitDone) }()
	select {
	case <-waitDone:
	case <-time.After(15 * time.Second):
		killTree(cmd)
	}
	if final == nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = "workflow 子进程没有返回结果"
		}
		return "Error: workflow run failed: " + msg
	}
	metaName := ""
	if len(final.Meta) > 0 && string(final.Meta) != "null" {
		var meta struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(final.Meta, &meta) == nil && meta.Name != "" {
			metaName = meta.Name
		}
	}
	if metaName == "" && !isClaude {
		metaName = a.obj("meta").str("name")
	}
	if metaName == "" {
		metaName = "workflow"
	}
	if runErr != "" {
		return "Error: workflow run failed: " + runErr
	}
	agents := final.AgentsStarted
	suffix := "agents"
	if agents == 1 {
		suffix = "agent"
	}
	pretty := prettyJSON(final.Value, 50000)
	head := "workflow"
	if isClaude {
		head = "Workflow"
	}
	return head + " \"" + metaName + "\" completed (" + itoa(agents) + " " + suffix + ").\nReturn value:\n" + pretty
}

// prettyJSON 把 JSON 值缩进成 2 空格文本，超过 maxChars 截断并附省略计数。
func prettyJSON(raw json.RawMessage, maxChars int) string {
	if len(raw) == 0 {
		return "null"
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, raw, "", "  "); err != nil {
		return string(raw)
	}
	s := buf.String()
	if maxChars > 0 && len(s) > maxChars {
		return s[:maxChars] + "\n… [truncated: " + itoa(len(s)-maxChars) + " more characters]"
	}
	return s
}
