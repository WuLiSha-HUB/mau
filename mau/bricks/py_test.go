package bricks

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cathome5/mau/fs"
)

// TestPyBricksArgs 十二件参数面 + 服务未注入（Validate 文案对齐 C# JsonArgs）。
func TestPyBricksArgs(t *testing.T) {
	root := t.TempDir()
	svc := NewPyService([]fs.Root{{ID: "ws", Path: root, Writable: true}}, pyMapConfig{}.get, nil, nil)
	badJSON := "ERR|BAD_ARGS|工具参数 JSON 解析失败（LLM 生成参数可能被截断——超长内容请分段写入）"

	// 空参——Validate 先行拒（py.run / py.run_async 必填 script）
	if got, ok := PyRun(nil, ""); ok || got != badJSON {
		t.Fatalf("py.run 空参: %s ok=%v", got, ok)
	}
	if got, ok := PyRun(nil, `{}`); ok || got != "ERR|BAD_ARGS|缺参数 script（必填：script）" {
		t.Fatalf("py.run 缺 script: %s ok=%v", got, ok)
	}
	if got, ok := PyRun(svc, `{"script":"ws:missing.py","bogus":1}`); ok || got != "ERR|BAD_ARGS|未知参数: bogus（支持 script args cwd timeout_ms）" {
		t.Fatalf("py.run 未知参数: %s ok=%v", got, ok)
	}
	if got, ok := PyRun(svc, `{"script":"ws:missing.py"}`); !ok || !strings.HasPrefix(got, "ERR|PY_SCRIPT_NOT_FOUND|脚本不存在：") {
		t.Fatalf("py.run 脚本不存在: %s ok=%v", got, ok)
	}
	if got, ok := PyRun(nil, `{"script":"a.py"}`); ok || got != "ERR|PY_NO_SERVICE|宿主未注入 IPyService" {
		t.Fatalf("py.run 未注入: %s ok=%v", got, ok)
	}
	if got, ok := PyRunAsync(nil, `{"script":"a.py"}`); ok || got != "ERR|PY_NO_SERVICE|宿主未注入 IPyService" {
		t.Fatalf("py.run_async 未注入: %s ok=%v", got, ok)
	}
	if got, ok := PyList(nil, ""); ok || got != "ERR|PY_NO_SERVICE|宿主未注入 IPyService" {
		t.Fatalf("py.list 空参: %s ok=%v", got, ok)
	}
	if got, ok := PyList(nil, `{"dir":"a"}`); ok || got != "ERR|BAD_ARGS|未知参数: dir（本工具无参数）" {
		t.Fatalf("py.list 未知参数: %s ok=%v", got, ok)
	}
	if got, ok := PyGet(nil, `{}`); ok || got != "ERR|BAD_ARGS|缺参数 id（必填：id）" {
		t.Fatalf("py.get 缺 id: %s ok=%v", got, ok)
	}
	if got, ok := PyGet(nil, `{"id":"py-1"}`); ok || got != "ERR|PY_NO_SERVICE|宿主未注入 IPyService" {
		t.Fatalf("py.get 未注入: %s ok=%v", got, ok)
	}
	// 书写面——参数面 + 服务未注入（PY_SERVICE_NOT_INJECTED 文案对齐 C# 书写八件）
	if got, ok := PyCheck(nil, nil, `{}`); ok || got != "ERR|BAD_ARGS|缺参数 path（必填：path）" {
		t.Fatalf("py.check 缺 path: %s ok=%v", got, ok)
	}
	if got, ok := PyCheck(nil, nil, `{"path":"x.py"}`); ok || got != "ERR|PY_SERVICE_NOT_INJECTED|宿主未注入 IPyHostService" {
		t.Fatalf("py.check 未注入: %s ok=%v", got, ok)
	}
	if got, ok := PySymbols(nil, nil, `{"path":"x.py","kind":"bogus"}`); ok ||
		got != "ERR|BAD_ARGS|kind 非法值: bogus（all|class|function|method|const）" {
		t.Fatalf("py.symbols 枚举: %s ok=%v", got, ok)
	}
	if got, ok := PyPatch(nil, nil, `{}`); ok || got != "ERR|BAD_ARGS|缺参数 file（必填：file）" {
		t.Fatalf("py.patch 缺 file: %s ok=%v", got, ok)
	}
	if got, ok := PyInfo(nil, nil, ""); ok || got != badJSON {
		t.Fatalf("py.info 空参: %s ok=%v", got, ok)
	}
	if got, ok := PyLint(nil, nil, `{"path":"x.py"}`); ok || got != "ERR|PY_SERVICE_NOT_INJECTED|宿主未注入 IPyHostService" {
		t.Fatalf("py.lint 未注入: %s ok=%v", got, ok)
	}
}

// TestPyPathAndPythonErrors 路径面 + 解释器面错误文案。
func TestPyPathAndPythonErrors(t *testing.T) {
	root := t.TempDir()
	readonlyRoot := filepath.Join(root, "ro")
	_ = os.MkdirAll(readonlyRoot, 0o755)
	roots := []fs.Root{
		{ID: "ws", Path: root, Writable: true},
		{ID: "ro", Path: readonlyRoot, Writable: false},
	}
	scriptPath := filepath.Join(root, "a.py")
	_ = os.WriteFile(scriptPath, []byte("print(1)\n"), 0o644)

	// 只读根不在可写表内——按未知根拒绝（C# 只认 writable entries）
	svc := NewPyService(roots, pyMapConfig{}.get, nil, nil)
	if got := svc.Run(`{"script":"ro:a.py"}`); !strings.HasPrefix(got, "ERR|PY_BAD_PATH|脚本路径非法: ") {
		t.Fatalf("只读根脚本: %s", got)
	}
	// 越界
	if got := svc.Run(`{"script":"D:\\outside\\a.py"}`); !strings.HasPrefix(got, "ERR|PY_OUT_OF_ROOT|脚本超出受控根范围：") {
		t.Fatalf("越界脚本: %s", got)
	}
	// 不存在
	if got := svc.Run(`{"script":"ws:missing.py"}`); !strings.HasPrefix(got, "ERR|PY_SCRIPT_NOT_FOUND|脚本不存在：") {
		t.Fatalf("脚本不存在: %s", got)
	}
	// 解释器未配置
	if got := svc.Run(`{"script":"ws:a.py"}`); got != "ERR|PY_NOT_CONFIGURED|Python 解释器未配置——请在配置面填写 py.python_path（python.exe 全路径；获取方式 py -0p）" {
		t.Fatalf("未配置解释器: %s", got)
	}
	// 解释器路径不存在
	svc = NewPyService(roots, pyMapConfig{"py.python_path": filepath.Join(root, "python.exe")}.get, nil, nil)
	if got := svc.Run(`{"script":"ws:a.py"}`); !strings.HasPrefix(got, "ERR|PY_PYTHON_NOT_FOUND|配置的解释器路径不存在：") {
		t.Fatalf("解释器不存在: %s", got)
	}
	// 服务脚本未配置
	if got := svc.Service(`{"name":"probe","action":"start"}`); got != "ERR|PY_SERVICE_NOT_CONFIGURED|服务未配置：probe——请在配置面填写 py.service.probe.script" {
		t.Fatalf("服务脚本未配置: %s", got)
	}
	// 服务脚本越界
	svc = NewPyService(roots, pyMapConfig{
		"py.python_path":          filepath.Join(root, "python.exe"),
		"py.service.probe.script": `D:\outside\srv.py`,
	}.get, nil, nil)
	if got := svc.Service(`{"name":"probe","action":"start"}`); !strings.HasPrefix(got, "ERR|PY_SCRIPT_OUTSIDE_ROOT|服务脚本超出受控根：") {
		t.Fatalf("服务脚本越界: %s", got)
	}
	// status（未启动）
	if got := svc.Service(`{"name":"probe","action":"status"}`); got != `{"name":"probe","state":"stopped","alive":false,"note":"服务未启动"}` {
		t.Fatalf("status 未启动: %s", got)
	}
	// stop（未启动）
	if got := svc.Service(`{"name":"probe","action":"stop"}`); got != `{"name":"probe","state":"stopped","alive":false,"note":"服务未启动"}` {
		t.Fatalf("stop 未启动: %s", got)
	}
}

// TestPyStdioProtocol 替身成功链——ready 握手 / 回执 id / restarted 浅合并 / stop。
func TestPyStdioProtocol(t *testing.T) {
	svc := NewPyService(nil, nil, nil, nil)
	svc.mu.Lock()
	svc.servers["probe"] = pyTestHost("")
	svc.mu.Unlock()

	reply := svc.Invoke("probe", `{"id":"r1","op":"ping"}`)
	if !strings.Contains(reply, `"id":"r1"`) || !strings.Contains(reply, `"ok":true`) {
		t.Fatalf("协议回执: %s", reply)
	}
	// 首次拉起浅合并 restarted
	if !strings.Contains(reply, `"restarted":true`) {
		t.Fatalf("首次回执应标注 restarted: %s", reply)
	}
	reply = svc.Invoke("probe", `{"id":"r2","op":"echo"}`)
	if !strings.Contains(reply, `"id":"r2"`) || strings.Contains(reply, `"restarted":true`) {
		t.Fatalf("第二次回执: %s", reply)
	}
	if !svc.Alive("probe") {
		t.Fatalf("服务应存活")
	}
	if got := svc.Service(`{"name":"probe","action":"stop"}`); got != `{"name":"probe","state":"stopped","alive":false,"note":""}` {
		t.Fatalf("stop 回执: %s", got)
	}
	if svc.Alive("probe") {
		t.Fatalf("stop 后应不存活")
	}
	// 服务名缺失 / 载荷缺失（Invoke 入口参数面）
	if got := svc.Invoke("", "{}"); got != "ERR|PY_BAD_ARGS|缺少参数 name" {
		t.Fatalf("Invoke 缺 name: %s", got)
	}
	if got := svc.Invoke("probe", ""); got != "ERR|PY_BAD_ARGS|缺少参数 payload（请求体 JSON 文本）" {
		t.Fatalf("Invoke 缺 payload: %s", got)
	}
}

// TestPyHostFailureCodes 失败码——PY_START_FAILED（启动即退）/ PY_TIMEOUT（超时不杀）。
func TestPyHostFailureCodes(t *testing.T) {
	host := pyTestHost("exit")
	host.timeoutMs = 3000
	if got := host.start(); !strings.HasPrefix(got, "ERR|PY_START_FAILED|服务进程启动即退出（probe）") {
		t.Fatalf("启动即退: %s", got)
	}

	host = pyTestHost("silent")
	// 先以充足预算完成 ready 握手，再把调用超时压到 200 ms——否则量到的是启动握手超时（PY_READY_TIMEOUT）
	host.timeoutMs = 5000
	if errText := host.start(); errText != "" {
		t.Fatalf("静默替身启动失败: %s", errText)
	}
	host.timeoutMs = 200
	if got := host.invoke(`{"id":"r1"}`); !strings.HasPrefix(got, "ERR|PY_TIMEOUT|服务调用超时（probe，200 ms；进程未杀）") {
		t.Fatalf("超时: %s", got)
	}
	// 超时不杀——进程仍存活
	if !host.alive() {
		t.Fatalf("超时不应杀进程")
	}
	host.stop()
}

// TestPyRunReplyJSON Run 回执八键固定序 + 行数边界。
func TestPyRunReplyJSON(t *testing.T) {
	reply := pyRunJSON(0, false, "a\nb\n", "", `D:\x\a.py`, 12)
	want := `{"exit":0,"timeout":false,"stdout":"a\nb\n","stderr":"","stdoutLines":3,"stderrLines":0,"elapsedMs":12,"script":"D:\\x\\a.py"}`
	if reply != want {
		t.Fatalf("回执字节:\n got %s\nwant %s", reply, want)
	}
	cases := map[string]int{"": 0, "a": 1, "a\n": 2, "a\nb": 2, "\n": 2}
	for text, wantLines := range cases {
		if got := countPyLines(text); got != wantLines {
			t.Fatalf("countLines(%q)=%d want %d", text, got, wantLines)
		}
	}
	// 截断：达上限后不再追加（上限按 UTF-16 码元）
	buffer := &cappedText{cap: 3}
	buffer.appendLine("ab") // 2 + 1 = 3
	buffer.appendLine("cd") // 已达上限，丢弃
	if got := buffer.String(); got != "ab\n" {
		t.Fatalf("截断结果: %q", got)
	}
	// 中文按单码元、emoji 按双码元
	buffer = &cappedText{cap: 2}
	buffer.appendLine("🔴") // 2 码元 + 换行 → 3
	if got := buffer.String(); got != "🔴\n" {
		t.Fatalf("emoji 截断: %q", got)
	}
}

// TestPyAutostart follow 自启——声明面枚举 + 未配置服务记 errors。
func TestPyAutostart(t *testing.T) {
	svc := NewPyService(nil, pyMapConfig{}.get, nil, nil)
	if got := svc.Autostart(); got != "ERR|PY_NOT_CONFIGURED|配置存储未就绪——无法读取 py 服务声明" {
		t.Fatalf("配置存储未就绪: %s", got)
	}
	values := func() [][2]string {
		return [][2]string{
			{"py.python_path", `D:\x\python.exe`},
			{"py.service.kokoro.script", "mau:tools/kokoro.py"},
			{"py.service.kokoro.follow", "false"},
		}
	}
	svc = NewPyService(nil, pyMapConfig{"py.service.kokoro.follow": "false"}.get, values, nil)
	if got := svc.Autostart(); got != `{"started":[],"skipped":["kokoro"],"errors":[]}` {
		t.Fatalf("follow=false 应跳过: %s", got)
	}
	svc = NewPyService(nil, pyMapConfig{"py.service.kokoro.follow": "true"}.get, values, nil)
	if got := svc.Autostart(); got != `{"started":[],"skipped":[],"errors":["kokoro"]}` {
		t.Fatalf("follow=true 但无解释器应记 errors: %s", got)
	}
}

// pyMapConfig 是配置读取替身。
type pyMapConfig map[string]string

// get 读配置。
func (m pyMapConfig) get(key string) string { return m[key] }

// pyTestHost 构造指向本测试二进制的 stdio 替身宿主（mode："" 正常 / exit 立退 / silent 不回话）。
func pyTestHost(mode string) *stdioHost {
	host := &stdioHost{
		name:      "probe",
		errPrefix: "PY",
		exe:       os.Args[0],
		script:    "-test.run=TestPyHelperProcess",
		timeoutMs: 5000,
		env:       []string{"PY_HELPER=1"},
	}
	if mode != "" {
		host.env = append(host.env, "PY_HELPER_MODE="+mode)
	}
	return host
}

// TestPyHelperProcess 是子进程替身——PY_HELPER=1 时首行 ready，逐行回 JSON。
func TestPyHelperProcess(t *testing.T) {
	if os.Getenv("PY_HELPER") != "1" {
		t.Skip("helper process only")
	}
	switch os.Getenv("PY_HELPER_MODE") {
	case "exit":
		os.Exit(0)
	case "silent":
		// 先完成 ready 握手，再只读不回——用于量「调用超时」而不是「启动握手超时」
		fmt.Fprintln(os.Stdout, `{"event":"ready","pid":1}`)
		_, _ = io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	}
	out := bufio.NewWriter(os.Stdout)
	fmt.Fprintln(out, `{"event":"ready","pid":1}`)
	out.Flush()
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		var req struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal([]byte(scanner.Text()), &req)
		reply, _ := json.Marshal(map[string]any{"id": req.ID, "ok": true})
		fmt.Fprintln(out, string(reply))
		out.Flush()
	}
	os.Exit(0)
}
