package packexec

import (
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
type codexAppPack struct {
	*core
	agents *subagentBook
}

func newCodexAppPack(cfg Config) *codexAppPack {
	return &codexAppPack{core: newCore(cfg), agents: newSubagentBook("codex-app", cfg.Subagent)}
}

func (p *codexAppPack) exec(name, argsJSON string) (string, bool) {
	a := parseArgs(argsJSON)
	switch name {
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
// clock__curr_time · clock__sleep · MCP 清单（空）· write_stdin/apply_patch（具名未接）。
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
];
const tools = {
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
	cmd := exec.Command(node, wrapperPath, codePath)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Dir = p.getCwd()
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
