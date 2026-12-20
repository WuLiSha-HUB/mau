package packexec

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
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
// 其余同步。不支持 name / scriptPath / resumeFromRunId。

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

// runWorkflowText 执行 workflow / Workflow 的脚本编排（同步等待）——Node 子进程 + 钩子回宿主。
//
// 返回工具结果文本（成功 / Error: …）；未接面（name / scriptPath / resumeFromRunId）给具名 ERR。
func runWorkflowText(pack string, a argsObj, sub func(prompt string) string, base string) string {
	return runWorkflow(pack, a, sub, base, nil)
}

// validateWorkflow 参数前置校验（同步路径与后台路径同口径）——返回错误文本或 ""。
func validateWorkflow(pack string, a argsObj) string {
	isClaude := pack == "claude-code"
	script := a.str("script")
	if isClaude {
		if strings.TrimSpace(script) == "" {
			if a.has("name") || a.has("scriptPath") {
				return unsupported(pack, "Workflow", "name / scriptPath 预置工作流未接（只接内联 script）")
			}
			if a.has("resumeFromRunId") {
				return unsupported(pack, "Workflow", "resumeFromRunId 未接")
			}
			return "Error: workflow script is required"
		}
		return ""
	}
	meta := a.obj("meta")
	if meta == nil {
		return "Error: workflow meta is required (name, description)"
	}
	if strings.TrimSpace(meta.str("name")) == "" || strings.TrimSpace(meta.str("description")) == "" {
		return `Error: workflow meta requires non-empty "name" and "description"`
	}
	if strings.TrimSpace(script) == "" {
		return "Error: workflow script is required"
	}
	return ""
}

// startWorkflowAsync 把 workflow 起成后台任务（按客户端语义：claude-code 恒后台；dsh run_in_background=true）。
//
// 立即返回任务号；结果落本包 job 簿输出（job_output / job_list / job_kill），完成时经 Config.Notify 发系统消息。
func (c *core) startWorkflowAsync(pack string, a argsObj, sub func(prompt string) string) string {
	if etext := validateWorkflow(pack, a); etext != "" {
		return etext
	}
	job := c.registerJob("workflow ("+pack+")", nil)
	jobID := job.id
	taskID := "wf_" + jobID + "-" + strconv.FormatInt(time.Now().Unix(), 36)
	go func() {
		res := runWorkflow(pack, a, sub, c.getCwd(), func(cmd *exec.Cmd) { job.setCmd(cmd) })
		job.writeOut([]byte(res))
		job.finish(0)
		if c.cfg.Notify != nil {
			c.cfg.Notify(workflowNotice(pack, jobID, taskID, res))
		}
	}()
	if pack == "claude-code" {
		return "Workflow started in background (task id: " + taskID + "). A <task-notification> will arrive when it completes."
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
func runWorkflow(pack string, a argsObj, sub func(prompt string) string, base string, onReady func(cmd *exec.Cmd)) string {
	isClaude := pack == "claude-code"
	script := a.str("script")
	argsRaw := "null"
	if a.has("args") {
		argsRaw = string(a["args"])
	}
	if isClaude {
		if strings.TrimSpace(script) == "" {
			if a.has("name") || a.has("scriptPath") {
				return unsupported(pack, "Workflow", "name / scriptPath 预置工作流未接（只接内联 script）")
			}
			if a.has("resumeFromRunId") {
				return unsupported(pack, "Workflow", "resumeFromRunId 未接")
			}
			return "Error: workflow script is required"
		}
	} else {
		meta := a.obj("meta")
		if meta == nil {
			return "Error: workflow meta is required (name, description)"
		}
		if strings.TrimSpace(meta.str("name")) == "" || strings.TrimSpace(meta.str("description")) == "" {
			return `Error: workflow meta requires non-empty "name" and "description"`
		}
		if strings.TrimSpace(script) == "" {
			return "Error: workflow script is required"
		}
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
	reply := func(id int, value any, errMsg string) {
		obj := map[string]any{"id": id}
		if errMsg != "" {
			obj["error"] = errMsg
		} else {
			obj["value"] = value
		}
		b, _ := json.Marshal(obj)
		_, _ = stdin.Write(append(b, '\n'))
	}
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
				if sub == nil {
					reply(m.ID, nil, "宿主未注入本地子会话（子代理执行面未接入）")
					continue
				}
				res := sub(m.Prompt)
				if strings.HasPrefix(res, "ERR|") {
					reply(m.ID, nil, "")
					continue
				}
				reply(m.ID, res, "")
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
