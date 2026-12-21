// Command gotools-service —— CH4 GoCat 工具组常驻 stdio 服务。
//
// 协议（与 ts / py 服务同构）：stdin 一行一条 JSON 请求，stdout 一行一条回执；
// 首行输出 ready 事件；日志一律 stderr（不进协议面）。
// 启动参数：--go <go.exe 全路径>（宿主注入——工具链路径）。
// 错误码：GO_BAD_ARGS / GO_OP_UNKNOWN / GO_BAD_JSON / GO_NOT_FOUND / GO_BAD_DIR。
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// 服务级常量。
const (
	// serviceVersion 服务协议版本（ready / info 回执携带）。
	serviceVersion = "0.1"
	// maxOutputChars 单路输出字符上限（超出截断并留提示行）。
	maxOutputChars = 20000
	// defaultTimeoutMs 单次子进程默认超时毫秒。
	defaultTimeoutMs = 120000
)

// request 请求载荷——宿主按 op 分派。
type request struct {
	ID        string `json:"id"`
	Op        string `json:"op"`
	Dir       string `json:"dir"`
	Path      string `json:"path"`
	Output    string `json:"output"`
	Args      string `json:"args"`
	Filter    string `json:"filter"`
	Count1    bool   `json:"count1"`
	Verbose   bool   `json:"verbose"`
	Mode      string `json:"mode"`
	TimeoutMs int    `json:"timeout_ms"`
	Race      bool   `json:"race"`
	File      string `json:"file"`
	Symbol    string `json:"symbol"`
	Kind      string `json:"kind"`
	Body      string `json:"body"`
	Old       string `json:"old"`
	New       string `json:"new"`
}

// reply 回执——成功形态固定键序：ok / tool / dir / exit / timeout / stdout / stderr /
// stdoutLines / stderrLines / truncated / elapsedMs / argv；失败形态 ok=false + error + message。
type reply struct {
	ID          string   `json:"id"`
	OK          bool     `json:"ok"`
	Tool        string   `json:"tool,omitempty"`
	Dir         string   `json:"dir,omitempty"`
	Exit        int      `json:"exit"`
	Timeout     bool     `json:"timeout"`
	Stdout      string   `json:"stdout"`
	Stderr      string   `json:"stderr"`
	StdoutLines int      `json:"stdoutLines"`
	StderrLines int      `json:"stderrLines"`
	Truncated   bool     `json:"truncated"`
	ElapsedMs   int64    `json:"elapsedMs"`
	Argv        []string `json:"argv,omitempty"`
	Op          string   `json:"op,omitempty"`
	Error       string   `json:"error,omitempty"`
	Message     string   `json:"message,omitempty"`
	Cached      bool     `json:"cached,omitempty"`
	Note        string   `json:"note,omitempty"`
}

// readyEvent 首行 ready 事件——携带服务版本与工具链实况。
type readyEvent struct {
	Event          string `json:"event"`
	PID            int    `json:"pid"`
	Version        string `json:"version"`
	GoVersion      string `json:"go_version"`
	GoPath         string `json:"go_path"`
	ServiceVersion string `json:"service_version"`
}

// infoReply info 回执——服务与工具链实况。
type infoReply struct {
	ID             string `json:"id"`
	OK             bool   `json:"ok"`
	Op             string `json:"op"`
	GoVersion      string `json:"goVersion"`
	GoPath         string `json:"goPath"`
	ServiceVersion string `json:"serviceVersion"`
	GOOS           string `json:"goos"`
	GOARCH         string `json:"goarch"`
}

// execResult 子进程执行结果——原始输出 + 截断后输出 + 退出语义。
type execResult struct {
	StartFailed bool
	Exit        int
	Timeout     bool
	RawStdout   string
	RawStderr   string
	Stdout      string
	Stderr      string
	Truncated   bool
	ElapsedMs   int64
}

// outEncoder stdout 协议写出口——不转义 HTML 字符（诊断文本里的 <> 原样保留）。
var outEncoder = json.NewEncoder(os.Stdout)

// writeReply 写一行协议回执——stdout 唯一出口。
func writeReply(v interface{}) {
	outEncoder.SetEscapeHTML(false)
	_ = outEncoder.Encode(v)
}

// main 启动自检 → ready 握手 → 协议主循环。
// ccPath C 编译器路径（启动参数 --cc 注入；空 = 回落 go env CC）。
var ccPath = ""

func main() {
	goPath := parseGoFlag(os.Args[1:])
	ccPath = parseFlagValue(os.Args[1:], "--cc")
	if goPath == "" {
		fmt.Fprintln(os.Stderr, "[gotools] 缺少启动参数 --go <go.exe 全路径>")
		os.Exit(2)
	}
	version, verr := readGoVersion(goPath)
	if verr != nil {
		fmt.Fprintln(os.Stderr, "[gotools] go 工具链自检失败: "+verr.Error())
		os.Exit(2)
	}
	writeReply(readyEvent{
		Event:          "ready",
		PID:            os.Getpid(),
		Version:        serviceVersion,
		GoVersion:      version,
		GoPath:         goPath,
		ServiceVersion: serviceVersion,
	})

	reader := bufio.NewReaderSize(os.Stdin, 4*1024*1024)
	quit := false
	for !quit {
		line, err := reader.ReadString('\n')
		text := strings.TrimSpace(line)
		if text != "" {
			quit = handleLine(text, goPath)
		}
		if err != nil {
			// stdin 关闭 = 宿主退出 → 进程自然结束（不留孤儿）。
			return
		}
	}
}

// parseGoFlag 解析启动参数 --go 的值（无则空串）。
func parseGoFlag(args []string) string {
	for i := 0; i < len(args); i++ {
		if args[i] == "--go" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// parseFlagValue 解析启动参数指定旗标的值（无则空串）。
func parseFlagValue(args []string, flag string) string {
	for i := 0; i < len(args); i++ {
		if args[i] == flag && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// handleLine 处理一行请求——返回 true 表示退出主循环。
func handleLine(text string, goPath string) bool {
	var req request
	if err := json.Unmarshal([]byte(text), &req); err != nil {
		writeReply(reply{ID: "", OK: false, Error: "GO_BAD_JSON", Message: "请求 JSON 解析失败: " + err.Error()})
		return false
	}
	switch req.Op {
	case "ping":
		writeReply(reply{ID: req.ID, OK: true, Op: "ping"})
		return false
	case "quit":
		writeReply(reply{ID: req.ID, OK: true, Op: "quit"})
		return true
	case "info", "version":
		if req.Op == "info" && req.Dir != "" {
			writeReply(goInfoOp(req, goPath))
			return false
		}
		version, _ := readGoVersion(goPath)
		writeReply(infoReply{
			ID:             req.ID,
			OK:             true,
			Op:             req.Op,
			GoVersion:      version,
			GoPath:         goPath,
			ServiceVersion: serviceVersion,
			GOOS:           runtime.GOOS,
			GOARCH:         runtime.GOARCH,
		})
		return false
	case "build", "test", "vet", "fmt":
		writeReply(runOp(req, goPath))
		return false
	case "check":
		writeReply(goCheckOp(req))
		return false
	case "list":
		writeReply(goListOp(req))
		return false
	case "read":
		writeReply(goReadOp(req))
		return false
	case "findRef":
		writeReply(goFindRefOp(req))
		return false
	case "patch":
		writeReply(goPatchOp(req))
		return false
	}
	writeReply(reply{ID: req.ID, OK: false, Error: "GO_OP_UNKNOWN", Message: "未知操作: " + req.Op})
	return false
}

// runOp 按 op 组装命令行并执行。
func runOp(req request, goPath string) reply {
	timeoutMs := req.TimeoutMs
	if timeoutMs <= 0 {
		timeoutMs = defaultTimeoutMs
	}
	switch req.Op {
	case "build":
		return runBuild(req, goPath, timeoutMs)
	case "test":
		return runTest(req, goPath, timeoutMs)
	case "vet":
		return runVet(req, goPath, timeoutMs)
	case "fmt":
		return runFmt(req, goPath, timeoutMs)
	}
	return errReply(req.ID, "GO_OP_UNKNOWN", "未知操作: "+req.Op)
}

// runBuild go-build 线——go build；args 缺省时默认 ./...。
func runBuild(req request, goPath string, timeoutMs int) reply {
	if req.Dir == "" {
		return errReply(req.ID, "GO_BAD_ARGS", "缺少参数 dir（仓库或模块目录）")
	}
	if !isDir(req.Dir) {
		return errReply(req.ID, "GO_BAD_DIR", "dir 不存在或不是目录: "+req.Dir)
	}
	args := []string{"build"}
	if req.Output != "" {
		args = append(args, "-o", req.Output)
	}
	extras := strings.Fields(req.Args)
	args = append(args, extras...)
	if len(extras) == 0 {
		args = append(args, "./...")
	}
	return runAndReply(req, "go-build", goPath, args, timeoutMs, false)
}

// runTest go-test 线——go test；filter→-run · count1→-count=1 · verbose→-v；args 缺省时默认 ./...。
func runTest(req request, goPath string, timeoutMs int) reply {
	if req.Dir == "" {
		return errReply(req.ID, "GO_BAD_ARGS", "缺少参数 dir（仓库或模块目录）")
	}
	if !isDir(req.Dir) {
		return errReply(req.ID, "GO_BAD_DIR", "dir 不存在或不是目录: "+req.Dir)
	}
	if req.Race {
		if _, ccErr := resolveCC(goPath); ccErr != "" {
			return errReply(req.ID, "GO_CC_MISSING", ccErr)
		}
	}
	args := []string{"test"}
	if req.Race {
		args = append(args, "-race")
	}
	if req.Count1 {
		args = append(args, "-count=1")
	}
	if req.Verbose {
		args = append(args, "-v")
	}
	if req.Filter != "" {
		args = append(args, "-run", req.Filter)
	}
	extras := strings.Fields(req.Args)
	args = append(args, extras...)
	if len(extras) == 0 {
		args = append(args, "./...")
	}
	return runAndReply(req, "go-test", goPath, args, timeoutMs, true)
}

// runVet go-vet 线——go vet；args 缺省时默认 ./...。
func runVet(req request, goPath string, timeoutMs int) reply {
	if req.Dir == "" {
		return errReply(req.ID, "GO_BAD_ARGS", "缺少参数 dir（仓库或模块目录）")
	}
	if !isDir(req.Dir) {
		return errReply(req.ID, "GO_BAD_DIR", "dir 不存在或不是目录: "+req.Dir)
	}
	args := []string{"vet"}
	extras := strings.Fields(req.Args)
	args = append(args, extras...)
	if len(extras) == 0 {
		args = append(args, "./...")
	}
	return runAndReply(req, "go-vet", goPath, args, timeoutMs, false)
}

// runFmt go-fmt 线——gofmt；mode=check 干跑（-l 零写入）/ mode=apply 写盘（-w）。
func runFmt(req request, goPath string, timeoutMs int) reply {
	mode := req.Mode
	if mode == "" {
		mode = "check"
	}
	if mode != "check" && mode != "apply" {
		return errReply(req.ID, "GO_BAD_ARGS", "mode 非法值: "+mode+"（check|apply）")
	}
	target := req.Path
	if target == "" {
		target = req.Dir
	}
	if target == "" {
		return errReply(req.ID, "GO_BAD_ARGS", "缺少参数 path（文件或目录）")
	}
	bin := gofmtPath(goPath)
	if _, err := os.Stat(bin); err != nil {
		return errReply(req.ID, "GO_NOT_FOUND", "gofmt 不存在: "+bin)
	}
	args := []string{}
	if mode == "check" {
		args = append(args, "-l")
	} else {
		args = append(args, "-w")
	}
	args = append(args, strings.Fields(req.Args)...)
	args = append(args, target)
	dir := req.Dir
	if dir == "" {
		dir = filepath.Dir(target)
	}
	fmReq := req
	fmReq.Dir = dir
	return runAndReply(fmReq, "go-fmt", bin, args, timeoutMs, false)
}

// runAndReply 执行命令并组装十二键回执。
func runAndReply(req request, toolName string, bin string, args []string, timeoutMs int, markCached bool) reply {
	dir := req.Dir
	if dir == "" {
		dir = filepath.Dir(bin)
	}
	raceCc := ""
	if toolName == "go-test" && req.Race {
		raceCc, _ = resolveCC(bin)
	}
	res := runProcess(bin, args, dir, timeoutMs, raceCc)
	if res.StartFailed {
		return errReply(req.ID, "GO_LAUNCH", "子进程启动失败: "+res.RawStderr)
	}
	argv := append([]string{filepath.Base(bin)}, args...)
	out := reply{
		ID:          req.ID,
		OK:          res.Exit == 0 && !res.Timeout,
		Tool:        toolName,
		Dir:         dir,
		Exit:        res.Exit,
		Timeout:     res.Timeout,
		Stdout:      res.Stdout,
		Stderr:      res.Stderr,
		StdoutLines: countLines(res.RawStdout),
		StderrLines: countLines(res.RawStderr),
		Truncated:   res.Truncated,
		ElapsedMs:   res.ElapsedMs,
		Argv:        argv,
	}
	if markCached && strings.Contains(res.RawStdout, "(cached)") {
		out.Cached = true
		out.Note = "(cached) = 输入哈希命中缓存，非未执行（怀疑缓存时用 count1=true 强制重跑）"
	}
	return out
}

// errReply 组装失败回执。
func errReply(id string, code string, message string) reply {
	return reply{ID: id, OK: false, Error: code, Message: message}
}

// runProcess 起子进程——双流采集 + 超时杀进程树 + 截断。
// raceCc 非空 = race 路径：CGO_ENABLED=1 + CC=<raceCc>（其余调用固定 CGO_ENABLED=0）。
func runProcess(bin string, args []string, dir string, timeoutMs int, raceCc string) execResult {
	res := execResult{}
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutMs)*time.Millisecond)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	if raceCc != "" {
		cmd.Env = append(os.Environ(), "CGO_ENABLED=1", "CC="+raceCc)
	} else {
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	cmd.WaitDelay = 5 * time.Second
	cmd.Cancel = func() error {
		killTree(cmd.Process)
		return nil
	}
	if err := cmd.Start(); err != nil {
		res.StartFailed = true
		res.Exit = -1
		res.RawStderr = err.Error()
		res.ElapsedMs = time.Since(start).Milliseconds()
		return res
	}
	waitErr := cmd.Wait()
	res.ElapsedMs = time.Since(start).Milliseconds()
	if ctx.Err() == context.DeadlineExceeded {
		res.Timeout = true
		res.Exit = -1
	} else if waitErr != nil {
		var ee *exec.ExitError
		if errors.As(waitErr, &ee) {
			res.Exit = ee.ExitCode()
		} else {
			res.Exit = -1
			errBuf.WriteString("\n" + waitErr.Error())
		}
	}
	res.RawStdout = outBuf.String()
	res.RawStderr = errBuf.String()
	var outTrunc bool
	res.Stdout, outTrunc = truncateOutput(res.RawStdout, maxOutputChars)
	var errTrunc bool
	res.Stderr, errTrunc = truncateOutput(res.RawStderr, maxOutputChars)
	res.Truncated = outTrunc || errTrunc
	return res
}

// killTree 终止进程树——超时兜底（Windows 走 taskkill /T /F）。
func killTree(p *os.Process) {
	if p == nil {
		return
	}
	if runtime.GOOS == "windows" {
		_ = exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(p.Pid)).Run()
		return
	}
	_ = p.Kill()
}

// truncateOutput 按字符上限截断——达上限补提示行（不静默）。
func truncateOutput(s string, max int) (string, bool) {
	runes := []rune(s)
	if len(runes) <= max {
		return s, false
	}
	return string(runes[:max]) + "\n…[输出超过 " + strconv.Itoa(max) + " 字符，其余已截断]", true
}

// countLines 统计行数（空串 0 行）。
func countLines(s string) int {
	if s == "" {
		return 0
	}
	n := strings.Count(s, "\n")
	if !strings.HasSuffix(s, "\n") {
		n++
	}
	return n
}

// readGoVersion 读 go version 输出并抽出纯版本号（如 1.27.4）。
func readGoVersion(goPath string) (string, error) {
	cmd := exec.Command(goPath, "version")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	line := strings.TrimSpace(string(out))
	for _, field := range strings.Fields(line) {
		if strings.HasPrefix(field, "go") && len(field) > 2 {
			return strings.TrimPrefix(field, "go"), nil
		}
	}
	return "", fmt.Errorf("无法从 go version 输出解析版本: %s", line)
}

// gofmtPath gofmt 路径——同 go.exe 目录推导。
func gofmtPath(goPath string) string {
	name := "gofmt"
	if runtime.GOOS == "windows" {
		name = "gofmt.exe"
	}
	return filepath.Join(filepath.Dir(goPath), name)
}

// isDir 路径是否为存在的目录。
func isDir(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.IsDir()
}
