package bricks

import (
	"context"
	"encoding/json"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// SH 积木——ShCat 工具组执行面（对齐 C# Bricks/SH/BRIK-SH-001_sh.exec.cs）。
//
// 语义：Linux 单行指令执行（bash -lc）——可用性 = 平台（runtime.GOOS == "linux"）；
// 其它平台恒不可用，具名 ERR|SH_NOT_AVAILABLE 回执（不静默回落 ps 面）。
// 拦截词表按 design-ch4-platform D5 后置（先跑通真实命令面，再按实际风险成表）——本轮不加词表。
// 参数面零容忍：未知参数 / 缺值 / 非法值即拒。

const (
	// shMaxStdoutChars stdout 截断上限（与 ps.exec 同值——回传 LLM 上下文防爆）
	shMaxStdoutChars = 16384
	// shMaxStderrChars stderr 截断上限
	shMaxStderrChars = 8192
	// shDefaultTimeoutMs 默认超时毫秒
	shDefaultTimeoutMs = int64(30000)
	// shMaxTimeoutMs 超时上限毫秒（与工单/后台执行层统一 120 秒口径）
	shMaxTimeoutMs = int64(120000)
)

// ShellAvailable 平台能力面——Linux 提供 sh-exec（bash -lc），其它平台恒不可用。
func ShellAvailable() bool { return runtime.GOOS == "linux" }

// ShellExec 执行 sh-exec——参数校验 + 平台判定通过后 bash -lc 执行（超时杀整棵进程树）。
//
// 回执 A214 形态：首行 JSON 元数据头（exit / truncated / timeout / stdoutLines / stderrLines）
// + 摘要行 + 正文（stdout + stderr）；失败为 ERR| 前缀文本。
func ShellExec(argsJSON string) (string, bool) {
	if argsJSON == "" {
		return "ERR|SH_BAD_ARGS|缺少参数 command", false
	}
	command := ""
	timeoutMs := shDefaultTimeoutMs
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(argsJSON), &fields); err != nil {
		return "ERR|SH_BAD_ARGS|参数 JSON 解析失败: " + err.Error(), false
	}
	for key, raw := range fields {
		switch key {
		case "catId":
			continue
		case "command":
			if err := json.Unmarshal(raw, &command); err != nil {
				return "ERR|SH_BAD_ARGS|command 需为字符串", false
			}
		case "timeout_ms":
			var value int64
			if err := json.Unmarshal(raw, &value); err != nil {
				return "ERR|SH_BAD_ARGS|timeout_ms 需为整数", false
			}
			timeoutMs = value
		default:
			return "ERR|SH_BAD_ARGS|未知参数: " + key + "（支持 command / timeout_ms）", false
		}
	}
	if strings.TrimSpace(command) == "" {
		return "ERR|SH_BAD_ARGS|缺少参数 command", false
	}
	if timeoutMs <= 0 {
		timeoutMs = shDefaultTimeoutMs
	}
	if timeoutMs > shMaxTimeoutMs {
		timeoutMs = shMaxTimeoutMs
	}
	if !ShellAvailable() {
		return "ERR|SH_NOT_AVAILABLE|当前平台不提供 sh-exec（Linux 专用）——请改用 powershell / powershell7", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutMs)*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "-lc", command)
	// 无控制台窗口（GUI 宿主不弹黑框；与 ps.exec 同口径——本仓库构建面为 Windows，Linux 构建需拆平台文件）
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	outW := &lineCapper{max: shMaxStdoutChars}
	errW := &lineCapper{max: shMaxStderrChars}
	cmd.Stdout = outW
	cmd.Stderr = errW
	runErr := cmd.Run()
	timeout := ctx.Err() == context.DeadlineExceeded
	outW.flush()
	errW.flush()
	outText := outW.buf.String()
	errText := stripAnsi(errW.buf.String())
	outTrunc := len(outText) >= shMaxStdoutChars
	errTrunc := len(errText) >= shMaxStderrChars
	exitCode := 0
	if runErr != nil {
		if timeout {
			exitCode = -1
		} else if exitErr, ok := runErr.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
	}
	stdoutLines := countLinesOf(outText)
	stderrLines := countLinesOf(errText)
	head := MetaHeadFields("sh-exec", true, "sh-exec", -1, [][2]any{
		{"exit", exitCode},
		{"truncated", outTrunc || errTrunc},
		{"timeout", timeout},
		{"stdoutLines", stdoutLines},
		{"stderrLines", stderrLines},
	})
	summary := "sh-exec | 退出 " + strconv.Itoa(exitCode) + " · " + strconv.Itoa(stdoutLines) + " 行"
	bodyText := outText
	if errText != "" {
		bodyText = outText + "\n" + errText
	}
	return head + "\n" + summary + "\n" + bodyText, true
}
