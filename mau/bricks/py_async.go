package bricks

// py 异步任务面——py-run-async / py-run-list / py-run-get 的服务实现（对齐 C# PyService.Run.cs）。
//
// 任务模型：RunAsync 立即返回任务号（后台起-跑-退，单次超时固定 120s）→ List 查运行中 /
// 已完成 → Get 拉取已完成回执并出表（一次性）。并发运行上限 24，已完成保留 48（超限淘汰
// 最老并出声）。执行缓存隔离（A477）：子进程 PYTHONPYCACHEPREFIX / TMP / TEMP /
// XDG_CACHE_HOME 指向服务脚本同目录的 pyrun_cache。

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"cathome5/mau/fs"
)

// 异步任务面常量（对齐 C# PyService：DefaultTimeoutMs / MaxRunningJobs / MaxFinishedJobs）。
const (
	// pyAsyncTimeoutMs 是单次异步任务超时毫秒（固定 120 秒，不提供参数）。
	pyAsyncTimeoutMs = 120000
	// pyMaxRunningJobs 是并发运行上限——超限拒绝（防 py 任务风暴拖垮宿主）。
	pyMaxRunningJobs = 24
	// pyMaxFinishedJobs 是已完成任务保留上限——超限淘汰最老（未拉取的回执随之丢失，出声）。
	pyMaxFinishedJobs = 48
)

// pyJob 是异步任务实体——进程句柄归任务表持有（Shutdown 时统一终止）。
type pyJob struct {
	// id 任务号（py-<序号>）
	id string
	// script 脚本全路径
	script string
	// args 命令行附加参数串
	args string
	// cwd 工作目录（默认脚本所在目录）
	cwd string
	// pid 进程号（启动失败前为 0）
	pid int
	// startedAt 启动时刻（毫秒时间戳）
	startedAt int64
	// finished 是否已完成（正常 / 非零 / 超时）
	finished bool
	// timeout 是否超时（超时进程树已终止）
	timeout bool
	// exitCode 退出码（超时 -1）
	exitCode int
	// elapsedMs 从启动到采集完成的耗时（毫秒）
	elapsedMs int64
	// stdout stdout 全文（按行以 \n 连接；达上限截断）
	stdout string
	// stderr stderr 全文（按行以 \n 连接；达上限截断）
	stderr string
	// outTruncated stdout 是否被截断
	outTruncated bool
	// errTruncated stderr 是否被截断
	errTruncated bool
	// drained 输出是否完整排空
	drained bool
	// proc 进程引用（运行中才持有——Shutdown 终止用）
	proc *exec.Cmd
}

// pyCapture 是一次采集的结果（RunAsync 后台线程回填任务实体的来源）。
type pyCapture struct {
	// exitCode 退出码（超时 -1）
	exitCode int
	// timeout 是否超时
	timeout bool
	// stdout stdout 全文
	stdout string
	// stderr stderr 全文
	stderr string
	// outTruncated stdout 是否被截断
	outTruncated bool
	// errTruncated stderr 是否被截断
	errTruncated bool
	// drained 输出是否完整排空
	drained bool
	// elapsedMs 采集耗时毫秒
	elapsedMs int64
}

// RunAsync 异步执行一个 py 脚本——立即返回任务号，后台起-跑-退（超时固定 120s）。
//
// 参数：script（必填）/ args（可选）/ cwd（可选，默认脚本所在目录）。
// 回执：id / pid / script / state=running / startedAt / timeoutMs / cacheDir（+ warn）。
func (s *PyService) RunAsync(argsJSON string) string {
	scriptArg := Get(argsJSON, "script")
	if scriptArg == "" || scriptArg == ParseFail {
		return "ERR|PY_BAD_ARGS|缺少参数 script"
	}
	script, errText := s.resolveRunScript(scriptArg)
	if errText != "" {
		return errText
	}
	python, errText := s.resolvePython("")
	if errText != "" {
		return errText
	}
	extra := Get(argsJSON, "args")
	if extra == ParseFail {
		extra = ""
	}
	workDir := Get(argsJSON, "cwd")
	if workDir == "" || workDir == ParseFail {
		workDir = filepath.Dir(script)
	}

	// [段1a] 任务登记——并发上限前置校验（超限拒绝，进不了表）
	job := &pyJob{script: script, args: extra, cwd: workDir}
	sameCwdJobs := make([]string, 0, 4)
	sameCwdWarn := ""
	s.jobMu.Lock()
	if s.disposed {
		s.jobMu.Unlock()
		return "ERR|PY_DISPOSED|执行服务已释放——请重启宿主"
	}
	running := 0
	for _, existing := range s.jobs {
		if existing.finished {
			continue
		}
		running++
		if workDir != "" && strings.EqualFold(existing.cwd, workDir) {
			sameCwdJobs = append(sameCwdJobs, existing.id)
		}
	}
	if running >= pyMaxRunningJobs {
		s.jobMu.Unlock()
		return "ERR|PY_TOO_MANY|运行中任务已达上限 " + strconv.Itoa(pyMaxRunningJobs) + "——先等现有任务完成（py-list 查看）"
	}
	s.seq++
	job.id = "py-" + strconv.FormatInt(s.seq, 10)
	job.startedAt = time.Now().UnixMilli()
	s.jobs = append(s.jobs, job)
	s.trimFinishedLocked()
	s.jobMu.Unlock()
	if len(sameCwdJobs) > 0 {
		sameCwdWarn = "同 cwd 已有运行中任务 " + strings.Join(sameCwdJobs, "、") + "——脚本自有缓存或产物可能撞，建议分 cwd 或串行该批"
		s.log(2, sameCwdWarn)
	}

	// [段1b] 命令行组装——-u 后接脚本，args 按空白追加
	argv := make([]string, 0, 4)
	argv = append(argv, "-u", script)
	if trimmed := strings.TrimSpace(extra); trimmed != "" {
		argv = append(argv, strings.Fields(trimmed)...)
	}
	cmd := exec.Command(python, argv...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if workDir != "" {
		if stat, statErr := os.Stat(workDir); statErr == nil && stat.IsDir() {
			cmd.Dir = workDir
		}
	}

	// [段1b-2] 缓存隔离（A477）——pycache 与 tmp 落服务级缓存根
	cacheRoot := s.ensureCacheRoot()
	if cacheRoot != "" {
		cmd.Env = append(os.Environ(),
			"PYTHONPYCACHEPREFIX="+cacheRoot, "TMP="+cacheRoot, "TEMP="+cacheRoot, "XDG_CACHE_HOME="+cacheRoot)
	}

	// [段1c] 启动——失败回退任务登记（不留在表里）
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		s.dropJob(job)
		return "ERR|PY_LAUNCH|" + err.Error()
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		s.dropJob(job)
		return "ERR|PY_LAUNCH|" + err.Error()
	}
	if err := cmd.Start(); err != nil {
		s.dropJob(job)
		return "ERR|PY_LAUNCH|" + err.Error()
	}
	s.jobMu.Lock()
	job.pid = cmd.Process.Pid
	job.proc = cmd
	s.jobMu.Unlock()

	// [段1d] 后台采集——超时杀树 / 读流上限 / 排空收尾
	jobID := job.id
	go func() {
		res := pyDrainCapture(cmd, stdoutPipe, stderrPipe, pyAsyncTimeoutMs, pyMaxOutputChars, pyMaxOutputChars)
		s.finishJob(jobID, res)
	}()

	var b strings.Builder
	b.WriteString(`{"id":` + jsonRelaxedString(job.id))
	b.WriteString(`,"pid":` + strconv.Itoa(job.pid))
	b.WriteString(`,"script":` + jsonRelaxedString(script))
	b.WriteString(`,"state":"running"`)
	b.WriteString(`,"startedAt":` + strconv.FormatInt(job.startedAt, 10))
	b.WriteString(`,"timeoutMs":` + strconv.Itoa(pyAsyncTimeoutMs))
	b.WriteString(`,"cacheDir":` + jsonRelaxedString(cacheRoot))
	if sameCwdWarn != "" {
		b.WriteString(`,"warn":` + jsonRelaxedString(sameCwdWarn))
	}
	b.WriteByte('}')
	return b.String()
}

// List 任务清单——运行中（含已运行时长）+ 已完成（含退出码 / 耗时；回执待 Get 拉取）。
func (s *PyService) List(argsJSON string) string {
	var b strings.Builder
	b.WriteString(`{"running":[`)
	s.jobMu.Lock()
	now := time.Now().UnixMilli()
	runningIdx := 0
	for _, job := range s.jobs {
		if job.finished {
			continue
		}
		if runningIdx > 0 {
			b.WriteByte(',')
		}
		runningIdx++
		b.WriteString(`{"id":` + jsonRelaxedString(job.id))
		b.WriteString(`,"script":` + jsonRelaxedString(job.script))
		b.WriteString(`,"args":` + jsonRelaxedString(job.args))
		b.WriteString(`,"pid":` + strconv.Itoa(job.pid))
		b.WriteString(`,"elapsedMs":` + strconv.FormatInt(now-job.startedAt, 10))
		b.WriteByte('}')
	}
	b.WriteString(`],"finished":[`)
	finishedIdx := 0
	for _, job := range s.jobs {
		if !job.finished {
			continue
		}
		if finishedIdx > 0 {
			b.WriteByte(',')
		}
		finishedIdx++
		b.WriteString(`{"id":` + jsonRelaxedString(job.id))
		b.WriteString(`,"script":` + jsonRelaxedString(job.script))
		b.WriteString(`,"exit":` + strconv.Itoa(job.exitCode))
		b.WriteString(`,"timeout":` + strconv.FormatBool(job.timeout))
		b.WriteString(`,"elapsedMs":` + strconv.FormatInt(job.elapsedMs, 10))
		b.WriteString(`,"stdoutLines":` + strconv.Itoa(countPyLines(job.stdout)))
		b.WriteString(`,"stderrLines":` + strconv.Itoa(countPyLines(job.stderr)))
		b.WriteString(`,"truncated":` + strconv.FormatBool(job.outTruncated || job.errTruncated))
		b.WriteByte('}')
	}
	s.jobMu.Unlock()
	b.WriteString(`],"runningLimit":` + strconv.Itoa(pyMaxRunningJobs))
	b.WriteString(`,"finishedCapacity":` + strconv.Itoa(pyMaxFinishedJobs))
	b.WriteByte('}')
	return b.String()
}

// Get 拉取任务回执——运行中返回当前状态（不报错）；已完成返回全量结果并出表（一次性）。
func (s *PyService) Get(argsJSON string) string {
	id := Get(argsJSON, "id")
	if id == "" || id == ParseFail {
		return "ERR|PY_BAD_ARGS|缺少参数 id（任务号；用 py-list 查当前任务）"
	}
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	var job *pyJob
	for _, candidate := range s.jobs {
		if candidate.id == id {
			job = candidate
			break
		}
	}
	if job == nil {
		return "ERR|PY_JOB_NOT_FOUND|任务不存在或已被拉取：" + id + "（用 py-list 查当前任务）"
	}
	if !job.finished {
		var b strings.Builder
		b.WriteString(`{"id":` + jsonRelaxedString(job.id))
		b.WriteString(`,"state":"running"`)
		b.WriteString(`,"pid":` + strconv.Itoa(job.pid))
		b.WriteString(`,"script":` + jsonRelaxedString(job.script))
		b.WriteString(`,"elapsedMs":` + strconv.FormatInt(time.Now().UnixMilli()-job.startedAt, 10))
		b.WriteString(`,"note":"任务仍在运行——完成后再拉取"}`)
		return b.String()
	}
	// 已完成——出表（一次性）
	for i, candidate := range s.jobs {
		if candidate == job {
			s.jobs = append(s.jobs[:i], s.jobs[i+1:]...)
			break
		}
	}
	var b strings.Builder
	b.WriteString(`{"id":` + jsonRelaxedString(job.id))
	b.WriteString(`,"state":"finished"`)
	b.WriteString(`,"script":` + jsonRelaxedString(job.script))
	b.WriteString(`,"exit":` + strconv.Itoa(job.exitCode))
	b.WriteString(`,"timeout":` + strconv.FormatBool(job.timeout))
	b.WriteString(`,"elapsedMs":` + strconv.FormatInt(job.elapsedMs, 10))
	b.WriteString(`,"stdout":` + jsonRelaxedString(job.stdout))
	b.WriteString(`,"stderr":` + jsonRelaxedString(job.stderr))
	b.WriteString(`,"stdoutLines":` + strconv.Itoa(countPyLines(job.stdout)))
	b.WriteString(`,"stderrLines":` + strconv.Itoa(countPyLines(job.stderr)))
	b.WriteString(`,"outTruncated":` + strconv.FormatBool(job.outTruncated))
	b.WriteString(`,"errTruncated":` + strconv.FormatBool(job.errTruncated))
	b.WriteString(`,"drained":` + strconv.FormatBool(job.drained))
	b.WriteByte('}')
	return b.String()
}

// dropJob 移除一个启动失败的任务（不留在表里）。
func (s *PyService) dropJob(job *pyJob) {
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	for i, candidate := range s.jobs {
		if candidate == job {
			s.jobs = append(s.jobs[:i], s.jobs[i+1:]...)
			return
		}
	}
}

// finishJob 任务完成结算——后台采集线程回填结果（进程 / 输出 / 状态）。
func (s *PyService) finishJob(jobID string, res pyCapture) {
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	for _, job := range s.jobs {
		if job.id != jobID {
			continue
		}
		job.finished = true
		job.timeout = res.timeout
		job.exitCode = res.exitCode
		job.elapsedMs = res.elapsedMs
		job.stdout = res.stdout
		job.stderr = res.stderr
		job.outTruncated = res.outTruncated
		job.errTruncated = res.errTruncated
		job.drained = res.drained
		job.proc = nil
		break
	}
	s.trimFinishedLocked()
}

// trimFinishedLocked 已完成任务淘汰——超出保留上限时删最老（出声，不静默丢回执）。调用方持锁。
func (s *PyService) trimFinishedLocked() {
	finishedCount := 0
	for _, job := range s.jobs {
		if job.finished {
			finishedCount++
		}
	}
	overflow := finishedCount - pyMaxFinishedJobs
	for overflow > 0 {
		oldest := -1
		var oldestStart int64 = 1<<62 - 1
		for i, job := range s.jobs {
			if job.finished && job.startedAt < oldestStart {
				oldest = i
				oldestStart = job.startedAt
			}
		}
		if oldest < 0 {
			return
		}
		droppedID := s.jobs[oldest].id
		s.jobs = append(s.jobs[:oldest], s.jobs[oldest+1:]...)
		s.log(2, "已完成任务超出保留上限，淘汰最老："+droppedID+"（未拉取的回执随之丢失）")
		overflow--
	}
}

// pyDrainCapture 阻塞采集——逐行读双流（带上限）+ 超时杀树 + 排空收尾。
func pyDrainCapture(cmd *exec.Cmd, stdoutPipe, stderrPipe io.Reader,
	timeoutMs, outCap, errCap int) pyCapture {
	started := time.Now()
	res := pyCapture{exitCode: -1, drained: true}
	outBuf := &cappedText{cap: outCap}
	errBuf := &cappedText{cap: errCap}
	readersDone := make(chan struct{})
	go func() {
		done := make(chan struct{}, 2)
		go func() { scanCappedLines(stdoutPipe, outBuf); done <- struct{}{} }()
		go func() { scanCappedLines(stderrPipe, errBuf); done <- struct{}{} }()
		<-done
		<-done
		close(readersDone)
	}()
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	select {
	case <-exited:
	case <-time.After(time.Duration(timeoutMs) * time.Millisecond):
		res.timeout = true
		killCmdTree(cmd)
		<-exited
	}
	select {
	case <-readersDone:
	case <-time.After(5 * time.Second):
		res.drained = false
	}
	res.elapsedMs = time.Since(started).Milliseconds()
	if !res.timeout && cmd.ProcessState != nil {
		res.exitCode = cmd.ProcessState.ExitCode()
	}
	res.stdout = outBuf.String()
	res.stderr = errBuf.String()
	res.outTruncated = outBuf.truncated
	res.errTruncated = errBuf.truncated
	return res
}

// ensureCacheRoot 执行缓存根（A477）——py 服务脚本同目录的 pyrun_cache；惰性初始化。
func (s *PyService) ensureCacheRoot() string {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	if s.cacheInit {
		return s.cacheDir
	}
	s.cacheInit = true
	root := s.resolveCacheRoot()
	if root == "" {
		return ""
	}
	if stat, err := os.Stat(root); err == nil && stat.IsDir() {
		s.log(1, "执行缓存目录残留已清理重建："+root)
		_ = os.RemoveAll(root)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		s.log(2, "执行缓存目录初始化失败（隔离未启用）："+root+" —— "+err.Error())
		return ""
	}
	s.cacheDir = root
	return root
}

// resolveCacheRoot 解析执行缓存根——py.service.pytools.script 同目录 → 回落 mau 根 tools/py。
func (s *PyService) resolveCacheRoot() string {
	scriptDir := ""
	if script := s.cfgValue("py.service.pytools.script"); script != "" {
		base, _ := os.Getwd()
		if full, _, _, _, ok := fs.ResolveOwnedRoot(script, s.roots.Snapshot(), base); ok {
			scriptDir = filepath.Dir(full)
		}
	}
	if scriptDir == "" || !dirExists(scriptDir) {
		for _, root := range s.roots.Snapshot() {
			if strings.EqualFold(root.ID, "mau") && root.Path != "" {
				scriptDir = filepath.Join(root.Path, "tools", "py")
				break
			}
		}
	}
	if scriptDir == "" || !dirExists(scriptDir) {
		s.log(2, "未找到 py 服务脚本目录——执行缓存隔离未启用（py-run-async 回执 cacheDir 为空）")
		return ""
	}
	return filepath.Join(scriptDir, "pyrun_cache")
}

// dirExists 判定目录存在。
func dirExists(path string) bool {
	stat, err := os.Stat(path)
	return err == nil && stat.IsDir()
}
