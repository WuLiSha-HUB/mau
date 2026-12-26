package packexec

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// codexAppPack 是 codex-app（桌面包）工具包的独立执行面：
//   - functions__exec：JS code-mode —— 经本机 Node 跑一段脚本，脚本里可用
//     `await tools.exec_command({cmd})` 与 `text(...)`（原生桥到 PowerShell）
//   - functions__wait / clock__sleep / functions__send_message_to_user_async
//   - collaboration__*（子代理协作）：无子代理执行面 → 具名未接 / 空列表
//   - update_plan（本包计划态）/ web_search（宿主注入的 Search 面）
type codexAppPack struct {
	*core
	agents *subagentBook
	// plan 是 update_plan 的本包计划态（步骤 + 状态）
	plan []planStep
	// planExplanation 最近一次 update_plan 的说明（可选）
	planExplanation string
}

// planStep 是 update_plan 的一步（status ∈ pending / in_progress / completed）。
type planStep struct {
	Step   string
	Status string
}

func newCodexAppPack(cfg Config) *codexAppPack {
	return &codexAppPack{core: newCore(cfg), agents: newSubagentBook("codex-app", cfg.Subagent)}
}

func (p *codexAppPack) exec(name, argsJSON string) (string, bool) {
	a := parseArgs(argsJSON)
	switch name {
	case "update_plan":
		return p.updatePlan(a), true
	case "web_search":
		return p.webSearch(a), true
	case "functions__exec":
		return p.jsExec(a.str("input")), true
	case "functions__wait":
		id := strings.TrimSpace(a.str("cell_id"))
		if id == "" {
			return errText("BAD_ARGS", "缺少参数 cell_id"), true
		}
		yield := a.intv("yield_time_ms", 10000)
		if yield <= 0 {
			yield = 10000
		}
		return p.jobOutputText(id, yield), true
	case "functions__request_user_input_async":
		return needsUserInput(strings.TrimSpace(argsJSON)), true
	case "functions__send_message_to_user_async":
		msg := strings.TrimSpace(a.str("message"))
		if msg == "" {
			return errText("BAD_ARGS", "缺少参数 message"), true
		}
		return "已记录给用户的消息：" + msg, true
	case "functions__list_agent_models":
		return "（无子代理模型清单——Mau 侧未接入子代理执行面）", true
	case "clock__sleep":
		ms := a.intv("duration_ms", 0)
		if ms <= 0 {
			return errText("BAD_ARGS", "缺少参数 duration_ms"), true
		}
		sleepMs(ms)
		return "已等待 " + itoa(ms) + " ms", true
	case "collaboration__list_agents":
		return p.agents.listText(), true
	case "collaboration__spawn_agent":
		return spawnReply(p.agents.spawn(a.str("message"), a.str("task_name"))), true
	case "collaboration__followup_task", "collaboration__send_message":
		return p.agents.followup(a.str("target"), a.str("message")), true
	case "collaboration__interrupt_agent":
		entry := p.agents.find(a.str("target"))
		if entry == nil {
			return errText("AGENT_NOT_FOUND", "没有这个子代理: "+a.str("target")), true
		}
		return "子代理 " + entry.ID + " 状态 " + entry.Status + "（本地子会话同步执行，无在途中可打断）", true
	case "collaboration__wait_agent":
		return p.agents.waitText(nil), true
	}
	return "", false
}

// codexAppJSWrapper 是 functions__exec 的 Node 运行壳（对齐对侧 JS code mode 的全局面）：
// 把用户脚本当 async 函数体执行，注入 text/image/audio/generatedImage/store/load/notify/
// yield_control/exit/ALL_TOOLS + tools.exec_command（真执行）· view_image（data URL）·
// clock__curr_time · clock__sleep · MCP 清单（空）· write_stdin/apply_patch（具名未接）·
// update_plan / web_search（经本地回调桥回 Go：startCodexAppBridge）。
const codexAppJSWrapper = `const fs = require('fs');
const { execFileSync } = require('child_process');
const codePath = process.argv[2];
const code = fs.readFileSync(codePath, 'utf8');
const out = [];
function stringify(v) {
  if (typeof v === 'string') return v;
  try { var s = JSON.stringify(v); return s === undefined ? String(v) : s; } catch (e) { return String(v); }
}
function text(v) { out.push(stringify(v)); }
function image(v) { out.push('[image] ' + (typeof v === 'string' ? v.slice(0, 120) : stringify(v).slice(0, 120))); }
function audio(v) { out.push('[audio] ' + (typeof v === 'string' ? v.slice(0, 120) : stringify(v).slice(0, 120))); }
function generatedImage(v) { out.push('[generatedImage] ' + stringify(v).slice(0, 200)); }
function notify(v) { out.push(stringify(v)); }
function yield_control() {}
function exit() { var e = new Error('__exec_exit__'); e.__execExit = true; throw e; }
var storeMap = {};
function store(k, v) { storeMap[k] = v; }
function load(k) { return storeMap[k]; }
function encodePS(cmd) {
  const prefix = "[Console]::OutputEncoding=[Text.Encoding]::UTF8; $ProgressPreference='SilentlyContinue'; ";
  return Buffer.from(prefix + cmd, 'utf16le').toString('base64');
}
var ALL_TOOLS = [
  { name: 'exec_command', description: 'Runs a command in a PTY, returning output or a session ID for ongoing interaction.' },
  { name: 'write_stdin', description: 'Writes characters to an existing unified exec session and returns recent output.' },
  { name: 'view_image', description: 'View a local image file from the filesystem when visual inspection is needed.' },
  { name: 'apply_patch', description: 'Edit files with a patch (FREEFORM).' },
  { name: 'list_mcp_resources', description: 'Lists resources provided by MCP servers.' },
  { name: 'list_mcp_resource_templates', description: 'Lists resource templates provided by MCP servers.' },
  { name: 'read_mcp_resource', description: 'Read a specific resource from an MCP server.' },
  { name: 'clock__curr_time', description: 'Return the current time in UTC.' },
  { name: 'clock__sleep', description: 'Pause execution for a specified duration.' },
  { name: 'update_plan', description: 'Updates the task plan (step + status per item; at most one in_progress).' },
  { name: 'web_search', description: 'Search the web for a query and return a synthesized answer with source URLs.' },
];
const bridgeUrl = process.env.MAU_EXEC_BRIDGE_URL || '';
const bridgeToken = process.env.MAU_EXEC_BRIDGE_TOKEN || '';
async function bridgeCall(tool, args) {
  if (!bridgeUrl) throw new Error(tool + ' 本地回调桥未起（functions__exec 桥未注入 env）');
  const res = await fetch(bridgeUrl + '/' + tool, {
    method: 'POST',
    headers: { 'content-type': 'application/json', 'x-mau-token': bridgeToken },
    body: JSON.stringify(args || {}),
  });
  const body = await res.text();
  if (!res.ok) throw new Error(tool + ' 桥失败（HTTP ' + res.status + '）: ' + body);
  return body;
}
const tools = {
  async update_plan(args) { return await bridgeCall('update_plan', args); },
  async web_search(args) { return await bridgeCall('web_search', args); },
  async exec_command(args) {
    const cmd = (args && (args.cmd || args.command)) || '';
    if (!cmd) throw new Error('exec_command requires cmd');
    const exe = 'powershell.exe';
    try {
      const r = execFileSync(exe, ['-NoLogo','-NoProfile','-NonInteractive','-ExecutionPolicy','Bypass','-EncodedCommand', encodePS(cmd)], { encoding: 'utf8', timeout: 120000, maxBuffer: 8 * 1024 * 1024, cwd: (args && args.workdir) || process.cwd() });
      return { output: r, exit_code: 0, wall_time_seconds: 0 };
    } catch (e) {
      return { output: (e.stdout || '') + (e.stderr || ''), exit_code: typeof e.status === 'number' ? e.status : 1, wall_time_seconds: 0 };
    }
  },
  async write_stdin(args) {
    return { output: '', note: 'write_stdin 未接（Mau 壳无长驻 PTY 会话；exec_command 为一次性同步执行）' };
  },
  async view_image(args) {
    const p = (args && args.path) || '';
    if (!p) throw new Error('view_image requires path');
    const b = fs.readFileSync(p);
    const ext = (p.split('.').pop() || '').toLowerCase();
    const mime = ext === 'jpg' || ext === 'jpeg' ? 'image/jpeg' : (ext === 'gif' ? 'image/gif' : (ext === 'webp' ? 'image/webp' : 'image/png'));
    return { image_url: 'data:' + mime + ';base64,' + b.toString('base64') };
  },
  async apply_patch(patch) {
    return { error: 'apply_patch 未接（Mau 壳不支持补丁格式；可用 exec_command 写文件）' };
  },
  async list_mcp_resources() { return { resources: [] }; },
  async list_mcp_resource_templates() { return { resourceTemplates: [] }; },
  async read_mcp_resource(args) { return { error: 'read_mcp_resource 未接（无 MCP 服务器）' }; },
  async clock__curr_time() {
    const d = new Date();
    const pad = function (n) { return (n < 10 ? '0' : '') + n; };
    return { current_time: d.getUTCFullYear() + '-' + pad(d.getUTCMonth() + 1) + '-' + pad(d.getUTCDate()) + ' ' + pad(d.getUTCHours()) + ':' + pad(d.getUTCMinutes()) + ':' + pad(d.getUTCSeconds()) + ' UTC' };
  },
  async clock__sleep(args) {
    const ms = Math.max(0, Math.min((args && args.duration_ms) || 0, 60000));
    await new Promise(function (r) { setTimeout(r, ms); });
    return { slept_ms: ms };
  },
  async wait(args) { return { status: 'completed' }; },
};
(async () => {
  const AsyncFunction = Object.getPrototypeOf(async function(){}).constructor;
  try {
    await new AsyncFunction('tools', 'text', 'console', 'image', 'audio', 'generatedImage', 'store', 'load', 'notify', 'yield_control', 'exit', 'ALL_TOOLS', code)(tools, text, console, image, audio, generatedImage, store, load, notify, yield_control, exit, ALL_TOOLS);
  } catch (e) {
    if (!(e && e.__execExit)) throw e;
  }
  process.stdout.write(out.join('\n'));
})().catch((e) => {
  process.stderr.write(String((e && e.stack) || e));
  process.exit(1);
});
`

// nodeExe 找本机 Node（functions__exec 的 JS 运行时）。
func nodeExe() string {
	if p, err := exec.LookPath("node"); err == nil {
		return p
	}
	for _, p := range []string{`C:\Program Files\nodejs\node.exe`, `C:\Program Files (x86)\nodejs\node.exe`} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// jsExec 跑 functions__exec 的 JS 代码（临时文件 + Node 壳）。
func (p *codexAppPack) jsExec(code string) string {
	if strings.TrimSpace(code) == "" {
		return errText("BAD_ARGS", "缺少参数 input（JS 代码）")
	}
	node := nodeExe()
	if node == "" {
		return errText("NODE_MISSING", "未找到 node.exe（functions__exec 需要本机 Node 运行时）")
	}
	dir, err := os.MkdirTemp("", "mau-codexapp-*")
	if err != nil {
		return errText("TMP", err.Error())
	}
	defer os.RemoveAll(dir)
	wrapperPath := filepath.Join(dir, "wrap.js")
	codePath := filepath.Join(dir, "user.js")
	if err := os.WriteFile(wrapperPath, []byte(codexAppJSWrapper), 0o644); err != nil {
		return errText("TMP", err.Error())
	}
	if err := os.WriteFile(codePath, []byte(code), 0o644); err != nil {
		return errText("TMP", err.Error())
	}
	// 本地回调桥：仅本次 exec 存活（127.0.0.1 随机端口 + 一次性 token）；
	// 脚本里 tools.update_plan / tools.web_search 经它回本执行面（updatePlan / webSearch）。
	bridgeURL, token, stopBridge := startCodexAppBridge(p)
	defer stopBridge()
	cmd := exec.Command(node, wrapperPath, codePath)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Dir = p.getCwd()
	if bridgeURL != "" {
		cmd.Env = append(os.Environ(), "MAU_EXEC_BRIDGE_URL="+bridgeURL, "MAU_EXEC_BRIDGE_TOKEN="+token)
	}
	done := make(chan error, 1)
	var outBuf strings.Builder
	var errBuf strings.Builder
	cmd.Stdout = &stringWriter{b: &outBuf}
	cmd.Stderr = &stringWriter{b: &errBuf}
	if err := cmd.Start(); err != nil {
		return errText("NODE_LAUNCH", err.Error())
	}
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(120 * time.Second):
		killTree(cmd)
		<-done
		return errText("TIMEOUT", "functions__exec 超时（120 s）") + "\n" + capText(outBuf.String(), 8000)
	}
	out := strings.TrimRight(capText(outBuf.String(), 24000), "\n")
	errOut := strings.TrimRight(capText(errBuf.String(), 8000), "\n")
	if cmd.ProcessState != nil && cmd.ProcessState.ExitCode() != 0 {
		return errText("JS_ERROR", "functions__exec 退出 "+itoa(cmd.ProcessState.ExitCode())+"\n"+out+"\n"+errOut)
	}
	if out == "" && errOut != "" {
		return errOut
	}
	if out == "" {
		return "（无输出）"
	}
	return out
}

// stringWriter 把写入追加到 strings.Builder。
type stringWriter struct{ b *strings.Builder }

func (w *stringWriter) Write(p []byte) (int, error) {
	w.b.Write(p)
	return len(p), nil
}

// updatePlan 是 update_plan 的执行面（对齐 Codex tools.handlers.plan.rs）：
// 收 explanation + plan[]（step + status ∈ pending / in_progress / completed），
// 校验「至多一个 in_progress」，存本包计划态并回渲染后的清单。
func (p *codexAppPack) updatePlan(a argsObj) string {
	items := a.arr("plan")
	if items == nil {
		return errText("BAD_ARGS", "缺少参数 plan（步骤数组）")
	}
	steps := make([]planStep, 0, len(items))
	inProgress := 0
	for i, raw := range items {
		var obj argsObj
		if err := json.Unmarshal(raw, &obj); err != nil {
			return errText("BAD_ARGS", "plan["+itoa(i)+"] 不是对象")
		}
		step := strings.TrimSpace(obj.str("step"))
		status := strings.TrimSpace(obj.str("status"))
		if step == "" {
			return errText("BAD_ARGS", "plan["+itoa(i)+"].step 为空")
		}
		switch status {
		case "pending", "in_progress", "completed":
		default:
			return errText("BAD_ARGS", "plan["+itoa(i)+"].status 需为 pending / in_progress / completed: "+status)
		}
		if status == "in_progress" {
			inProgress++
		}
		steps = append(steps, planStep{Step: step, Status: status})
	}
	if inProgress > 1 {
		return errText("BAD_ARGS", "至多一个步骤可为 in_progress（收到 "+itoa(inProgress)+" 个）")
	}
	p.plan = steps
	p.planExplanation = strings.TrimSpace(a.str("explanation"))
	return planText(steps, p.planExplanation)
}

// planText 把计划渲染成回执（计数行 + 可选说明 + 逐条 [status] step）。
func planText(steps []planStep, explanation string) string {
	counts := map[string]int{}
	for _, s := range steps {
		counts[s.Status]++
	}
	var sb strings.Builder
	sb.WriteString("计划已更新（" + itoa(len(steps)) + " 步：completed " + itoa(counts["completed"]) +
		" / in_progress " + itoa(counts["in_progress"]) + " / pending " + itoa(counts["pending"]) + "）")
	if explanation != "" {
		sb.WriteString("\n说明：" + explanation)
	}
	for i, s := range steps {
		sb.WriteString("\n" + itoa(i+1) + ". [" + s.Status + "] " + s.Step)
	}
	return sb.String()
}

// webSearch 是 web_search 的执行面——单查询走宿主注入的 Search 面（bricks WebSearchRunner）。
func (p *codexAppPack) webSearch(a argsObj) string {
	query := strings.TrimSpace(a.str("query"))
	if query == "" {
		return errText("BAD_ARGS", "缺少参数 query")
	}
	if p.cfg.Search == nil {
		return errText("SEARCH_NOT_CONFIGURED", "网页搜索未配置（search 面未注入）")
	}
	return p.cfg.Search(query)
}

// startCodexAppBridge 起 functions__exec 的本地回调桥（仅单次 exec 期间存活）。
// 返回 (baseURL, token, stop)；监听失败 → ("", "", noop)——不阻断 exec，脚本里调桥工具会抛具名错误。
func startCodexAppBridge(p *codexAppPack) (string, string, func()) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", "", func() {}
	}
	token := execBridgeToken()
	mux := http.NewServeMux()
	handle := func(path string, fn func(argsJSON string) string) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || subtle.ConstantTimeCompare([]byte(r.Header.Get("x-mau-token")), []byte(token)) != 1 {
				http.Error(w, "ERR|BRIDGE_DENIED|方法或 token 不符", http.StatusForbidden)
				return
			}
			body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
			_, _ = w.Write([]byte(fn(string(body))))
		})
	}
	handle("/update_plan", func(argsJSON string) string { return p.updatePlan(parseArgs(argsJSON)) })
	handle("/web_search", func(argsJSON string) string { return p.webSearch(parseArgs(argsJSON)) })
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	return "http://" + ln.Addr().String(), token, func() { _ = srv.Close() }
}

// execBridgeToken 取一次性桥 token（16 字节 hex；rand 失败回落时间戳）。
func execBridgeToken() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return itoa(int(time.Now().UnixNano() & 0x7fffffff))
	}
	return hex.EncodeToString(b[:])
}
