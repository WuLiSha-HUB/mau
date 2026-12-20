package packexec

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
)

// psCommandPrefix 是每次 PowerShell 命令的内建前缀（UTF-8 输出 + 静默进度流）。
const psCommandPrefix = "[Console]::OutputEncoding=[Text.Encoding]::UTF8; $ProgressPreference='SilentlyContinue'; "

// utf16LE 把字符串编码为 UTF-16LE 字节（PowerShell -EncodedCommand 用）。
func utf16LE(s string) []byte {
	u := utf16.Encode([]rune(s))
	out := make([]byte, 0, len(u)*2)
	for _, v := range u {
		out = append(out, byte(v), byte(v>>8))
	}
	return out
}

// encodePowerShell 生成 -EncodedCommand 实参。
func encodePowerShell(command string) string {
	return base64.StdEncoding.EncodeToString(utf16LE(psCommandPrefix + command))
}

// resolvePowerShellPath 选 PowerShell 解释器：pwsh 配置存在 → 它；否则 Windows PowerShell 5.1。
func resolvePowerShellPath(cfg Config) string {
	if cfg.Pwsh != nil {
		if p := strings.TrimSpace(cfg.Pwsh()); p != "" {
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	return "powershell.exe"
}

// resolveBashPath 找 Git Bash（claude-code / workbuddy 的 Bash 工具用它）。
func resolveBashPath() (string, bool) {
	candidates := []string{
		`C:\Program Files\Git\bin\bash.exe`,
		`C:\Program Files\Git\usr\bin\bash.exe`,
		`C:\Program Files (x86)\Git\bin\bash.exe`,
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p, true
		}
	}
	if p, err := exec.LookPath("bash"); err == nil {
		return p, true
	}
	return "", false
}

// shellKind 是要用的壳。
type shellKind int

const (
	shellPowerShell shellKind = iota
	shellBash
	shellCmd
)

// buildShellCmd 按壳种类构造命令（不启动；控制台隐藏由 SysProcAttr 统一遮盖）。
func buildShellCmd(kind shellKind, cfg Config, command string) (*exec.Cmd, error) {
	var cmd *exec.Cmd
	switch kind {
	case shellBash:
		bash, ok := resolveBashPath()
		if !ok {
			return nil, errors.New("未找到 Git Bash（bash.exe）")
		}
		cmd = exec.Command(bash, "-c", command)
	case shellCmd:
		cmd = exec.Command("cmd.exe", "/d", "/s", "/c", command)
	default:
		cmd = exec.Command(resolvePowerShellPath(cfg), "-NoLogo", "-NoProfile", "-NonInteractive",
			"-ExecutionPolicy", "Bypass", "-EncodedCommand", encodePowerShell(command))
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd, nil
}

// killTree 杀进程树（taskkill /T /F；失败忽略——进程可能已退）。
func killTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = kill.Run()
	_ = cmd.Process.Kill()
}

// capText 截断文本到 max 字符（保留尾部提示）。
func capText(s string, max int) string {
	if len(s) <= max {
		return s
	}
	drop := len(s) - max
	return s[:max] + "\n…[截断 " + itoa(drop) + " 字符（完整输出过长）]"
}

// runShellSync 同步跑一条壳命令——返回 (stdout, stderr, 退出码, 是否超时, 错误)。
func runShellSync(kind shellKind, cfg Config, command, cwd string, timeout time.Duration, stdinText string) (string, string, int, bool, error) {
	cmd, err := buildShellCmd(kind, cfg, command)
	if err != nil {
		return "", "", -1, false, err
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if strings.TrimSpace(cwd) != "" {
		cmd.Dir = cwd
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if stdinText != "" {
		cmd.Stdin = strings.NewReader(stdinText)
	}
	if err := cmd.Start(); err != nil {
		return "", "", -1, false, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	timedOut := false
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	select {
	case <-done:
	case <-time.After(timeout):
		timedOut = true
		killTree(cmd)
		<-done
	}
	exit := 0
	if cmd.ProcessState != nil {
		exit = cmd.ProcessState.ExitCode()
	}
	if timedOut {
		exit = -1
	}
	return outBuf.String(), errBuf.String(), exit, timedOut, nil
}

// formatShellText 统一壳工具结果文本（各包可自行加工）。
func formatShellText(label string, exit int, stdout, stderr string, timedOut bool) string {
	var sb strings.Builder
	if timedOut {
		sb.WriteString(label + " | 超时中止（exit -1）\n")
	} else {
		sb.WriteString(label + " | exit " + strconv.Itoa(exit) + "\n")
	}
	if strings.TrimSpace(stdout) != "" {
		sb.WriteString("stdout:\n" + capText(strings.TrimRight(stdout, "\n"), 24000) + "\n")
	}
	if strings.TrimSpace(stderr) != "" {
		sb.WriteString("stderr:\n" + capText(strings.TrimRight(stderr, "\n"), 8000) + "\n")
	}
	if strings.TrimSpace(stdout) == "" && strings.TrimSpace(stderr) == "" {
		sb.WriteString("（无输出）\n")
	}
	return strings.TrimRight(sb.String(), "\n")
}

// runPowerShellText 同步 PowerShell——返回统一文本结果。
func (c *core) runPowerShellText(command, cwd string, timeoutMs int) string {
	if strings.TrimSpace(command) == "" {
		return errText("BAD_ARGS", "缺少命令文本（command / cmd）")
	}
	if cwd == "" {
		cwd = c.getCwd()
	}
	timeout := time.Duration(timeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	if timeout > 600*time.Second {
		timeout = 600 * time.Second
	}
	out, errOut, exit, timedOut, err := runShellSync(shellPowerShell, c.cfg, command, cwd, timeout, "")
	if err != nil {
		return errText("SHELL_LAUNCH", err.Error())
	}
	return formatShellText("powershell", exit, out, errOut, timedOut)
}

// runBashText 同步 Git Bash——返回统一文本结果。
func (c *core) runBashText(command, cwd string, timeoutMs int) string {
	if strings.TrimSpace(command) == "" {
		return errText("BAD_ARGS", "缺少命令文本（command）")
	}
	if cwd == "" {
		cwd = c.getCwd()
	}
	timeout := time.Duration(timeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	if timeout > 600*time.Second {
		timeout = 600 * time.Second
	}
	out, errOut, exit, timedOut, err := runShellSync(shellBash, c.cfg, command, cwd, timeout, "")
	if err != nil {
		return errText("SHELL_LAUNCH", err.Error())
	}
	return formatShellText("bash", exit, out, errOut, timedOut)
}

// ---------- 后台进程会话（exec_command / write_stdin / job_* / 后台任务） ----------

// procJob 是一个在后台跑的壳会话。
type procJob struct {
	id         string
	desc       string
	cmd        *exec.Cmd
	stdin      io.WriteCloser
	mu         sync.Mutex
	out        strings.Builder
	done       bool
	exitCode   int
	startedAt  time.Time
	finishedAt time.Time
}

// writeOut 追加输出（并发安全）。
func (j *procJob) writeOut(p []byte) {
	j.mu.Lock()
	j.out.Write(p)
	j.mu.Unlock()
}

// snapshot 取输出快照 + 完成态。
func (j *procJob) snapshot() (string, bool, int) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.out.String(), j.done, j.exitCode
}

// finish 标记完成。
func (j *procJob) finish(code int) {
	j.mu.Lock()
	if !j.done {
		j.done = true
		j.exitCode = code
		j.finishedAt = time.Now()
	}
	j.mu.Unlock()
}

// setCmd 绑定后台任务的进程句柄（workflow 异步起进程后回填）。
func (j *procJob) setCmd(cmd *exec.Cmd) {
	j.mu.Lock()
	j.cmd = cmd
	j.mu.Unlock()
}

// kill 终止后台任务（有句柄杀进程树；无句柄时由调用方标记完成）。
func (j *procJob) kill() {
	j.mu.Lock()
	cmd := j.cmd
	j.mu.Unlock()
	if cmd != nil {
		killTree(cmd)
	}
}

// startJob 起一个后台进程会话——返回 job id（"1" 起的数字串）与错误文本。
func (c *core) startJob(kind shellKind, command, cwd, desc string) (string, string) {
	cmd, err := buildShellCmd(kind, c.cfg, command)
	if err != nil {
		return "", errText("SHELL_LAUNCH", err.Error())
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if strings.TrimSpace(cwd) != "" {
		cmd.Dir = cwd
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return "", errText("SHELL_LAUNCH", err.Error())
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", errText("SHELL_LAUNCH", err.Error())
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", errText("SHELL_LAUNCH", err.Error())
	}
	if err := cmd.Start(); err != nil {
		return "", errText("SHELL_LAUNCH", err.Error())
	}
	c.mu.Lock()
	c.jobSeq++
	id := itoa(c.jobSeq)
	job := &procJob{id: id, desc: desc, cmd: cmd, stdin: stdin, startedAt: time.Now()}
	c.jobs[id] = job
	c.mu.Unlock()
	go func() {
		buf := make([]byte, 4096)
		for {
			n, rerr := stdout.Read(buf)
			if n > 0 {
				job.writeOut(buf[:n])
			}
			if rerr != nil {
				break
			}
		}
	}()
	go func() {
		buf := make([]byte, 4096)
		for {
			n, rerr := stderr.Read(buf)
			if n > 0 {
				job.writeOut(buf[:n])
			}
			if rerr != nil {
				break
			}
		}
	}()
	go func() {
		werr := cmd.Wait()
		code := 0
		if cmd.ProcessState != nil {
			code = cmd.ProcessState.ExitCode()
		} else if werr != nil {
			code = -1
		}
		job.finish(code)
	}()
	return id, ""
}

// registerJob 给非壳启动的后台任务（workflow）分配 job id 并登记本包 job 簿。
func (c *core) registerJob(desc string, cmd *exec.Cmd) *procJob {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.jobSeq++
	id := itoa(c.jobSeq)
	job := &procJob{id: id, desc: desc, cmd: cmd, startedAt: time.Now()}
	c.jobs[id] = job
	return job
}

// getJob 取后台簿里的任务。
func (c *core) getJob(id string) *procJob {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.jobs[strings.TrimSpace(id)]
}

// jobOutputText 取后台任务输出——waitMs>0 时最多等这么久。
func (c *core) jobOutputText(id string, waitMs int) string {
	job := c.getJob(id)
	if job == nil {
		return errText("JOB_NOT_FOUND", "没有这个后台任务/会话: "+id)
	}
	deadline := time.Now().Add(time.Duration(waitMs) * time.Millisecond)
	for {
		out, done, code := job.snapshot()
		if done || waitMs <= 0 || time.Now().After(deadline) {
			status := "running"
			if done {
				status = "completed exit=" + itoa(code)
			}
			text := strings.TrimRight(capText(out, 24000), "\n")
			if text == "" {
				text = "（暂无输出）"
			}
			return "job " + job.id + " | " + status + "\n" + text
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// jobWriteText 向后台会话 stdin 写字符并取回显输出（codex write_stdin 语义）。
func (c *core) jobWriteText(id, chars string, waitMs int) string {
	job := c.getJob(id)
	if job == nil {
		return errText("JOB_NOT_FOUND", "没有这个后台会话: "+id)
	}
	if chars != "" && job.stdin != nil {
		if _, err := job.stdin.Write([]byte(chars)); err != nil {
			return errText("JOB_STDIN", "写入 stdin 失败: "+err.Error())
		}
	}
	return c.jobOutputText(id, waitMs)
}

// jobKillText 终止后台任务。
func (c *core) jobKillText(id string) string {
	job := c.getJob(id)
	if job == nil {
		return errText("JOB_NOT_FOUND", "没有这个后台任务: "+id)
	}
	job.kill()
	job.finish(-1)
	return "已终止 job " + job.id
}

// jobListText 列出后台任务。
func (c *core) jobListText() string {
	c.mu.Lock()
	ids := make([]string, 0, len(c.jobs))
	for id := range c.jobs {
		ids = append(ids, id)
	}
	jobs := make([]*procJob, 0, len(ids))
	for _, id := range ids {
		jobs = append(jobs, c.jobs[id])
	}
	c.mu.Unlock()
	sort.Slice(jobs, func(i, j int) bool { return jobs[i].startedAt.Before(jobs[j].startedAt) })
	if len(jobs) == 0 {
		return "（无后台任务）"
	}
	var sb strings.Builder
	for _, job := range jobs {
		_, done, code := job.snapshot()
		status := "running"
		if done {
			status = "completed exit=" + itoa(code)
		}
		sb.WriteString("job " + job.id + " | " + status + " | " + job.desc + "\n")
	}
	return strings.TrimRight(sb.String(), "\n")
}
