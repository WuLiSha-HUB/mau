package packexec

import (
	"os"
	"strings"
	"time"
)

// antigravityPack 是 Antigravity 工具包的独立执行面（参数 camelCase 一名一义）：
//   - read_file（StartLine/EndLine 闭区间 + 每次 ≤800 行 / ≤46080 字节）
//   - write_file（已存在须 Overwrite 或 Append）
//   - edit_file（Target/Replacement 或 Edits 列表；全文所有出现处替换、原子）
//   - run_command（Windows PowerShell 5.1；WaitMsBeforeAsync 内未完 → 转后台任务）
//   - manage_task / schedule / send_message / search_web / ask_question / generate_image
type antigravityPack struct {
	*core
	schedules []string
	agents    *subagentBook
}

func newAntigravityPack(cfg Config) *antigravityPack {
	return &antigravityPack{core: newCore(cfg), agents: newSubagentBook("antigravity", cfg.Subagent)}
}

func (p *antigravityPack) exec(name, argsJSON string) (string, bool) {
	a := parseArgs(argsJSON)
	switch name {
	case "read_file":
		return p.readFile(a), true
	case "write_file":
		return p.writeFile(a), true
	case "edit_file":
		return p.editFile(a), true
	case "run_command":
		return p.runCommand(a), true
	case "manage_task":
		return p.manageTask(a), true
	case "schedule":
		return p.schedule(a), true
	case "send_message":
		return p.agents.followup(a.str("Recipient"), a.str("Message")), true
	case "search_web":
		return p.searchWeb(a), true
	case "ask_question":
		return needsUserInput(strings.TrimSpace(argsJSON)), true
	case "generate_image":
		return unsupported("antigravity", "generate_image", "生图服务未接入（无图像生成端点）"), true
	}
	return "", false
}

// readFile 读文件（StartLine/EndLine 闭区间；单次 ≤800 行 / ≤46080 字节）。
func (p *antigravityPack) readFile(a argsObj) string {
	path := a.str("Path")
	if strings.TrimSpace(path) == "" {
		return errText("BAD_ARGS", "缺少参数 Path")
	}
	start := a.intv("StartLine", 1)
	if start < 1 {
		start = 1
	}
	end := a.intv("EndLine", 0)
	maxLines := 800
	if end > 0 {
		if end < start {
			return errText("BAD_ARGS", "EndLine 不能小于 StartLine")
		}
		if end-start+1 < maxLines {
			maxLines = end - start + 1
		}
	}
	out := p.readText(path, start, maxLines, 46080)
	if a.intv("ByteOffset", 0) > 0 {
		out += "\n（注：ByteOffset 续读需按字节切分——本实现从 StartLine 起按字节预算 46080 截断）"
	}
	return out
}

// writeFile 写文件（已存在须 Overwrite 或 Append）。
func (p *antigravityPack) writeFile(a argsObj) string {
	path := a.str("Path")
	if strings.TrimSpace(path) == "" {
		return errText("BAD_ARGS", "缺少参数 Path")
	}
	abs, etext := p.resolvePath(path, true)
	if etext != "" {
		return etext
	}
	appendMode, _ := a.boolv("Append")
	overwrite, _ := a.boolv("Overwrite")
	if appendMode && overwrite {
		return errText("BAD_ARGS", "Append 与 Overwrite 不能同时为 true")
	}
	_, statErr := os.Stat(abs)
	exists := statErr == nil
	if exists && !overwrite && !appendMode {
		return errText("FILE_EXISTS", "文件已存在: "+abs+"（要覆盖设 Overwrite=true，要追加设 Append=true）")
	}
	if appendMode {
		return p.appendText(path, a.str("Content"))
	}
	return p.writeText(path, a.str("Content"), false)
}

// editFile 多编辑：Target/Replacement 或 Edits 列表（全部替换、原子）。
func (p *antigravityPack) editFile(a argsObj) string {
	path := a.str("Path")
	if strings.TrimSpace(path) == "" {
		return errText("BAD_ARGS", "缺少参数 Path")
	}
	pairs := make([]editPair, 0)
	for _, raw := range a.arr("Edits") {
		var e struct {
			Target      string `json:"Target"`
			Replacement string `json:"Replacement"`
		}
		if err := jsonUnmarshal(raw, &e); err != nil {
			return errText("BAD_ARGS", "Edits 项解析失败: "+err.Error())
		}
		pairs = append(pairs, editPair{Old: e.Target, New: e.Replacement})
	}
	if len(pairs) == 0 {
		target := a.str("Target")
		if target == "" {
			return errText("BAD_ARGS", "需要 Target/Replacement 或 Edits 列表")
		}
		pairs = append(pairs, editPair{Old: target, New: a.str("Replacement")})
	}
	return p.editTextMulti(path, pairs)
}

// runCommand 执行 PowerShell 命令；WaitMsBeforeAsync 内未完则转后台任务。
func (p *antigravityPack) runCommand(a argsObj) string {
	command := a.str("CommandLine")
	if strings.TrimSpace(command) == "" {
		return errText("BAD_ARGS", "缺少参数 CommandLine")
	}
	waitMs := a.intv("WaitMsBeforeAsync", 2000)
	if waitMs < 500 {
		waitMs = 500
	}
	if waitMs > 10000 {
		waitMs = 10000
	}
	id, etext := p.startJob(shellPowerShell, command, p.getCwd(), a.str("toolSummary"))
	if etext != "" {
		return etext
	}
	job := p.getJob(id)
	if job == nil {
		return errText("JOB_NOT_FOUND", "任务启动失败: "+id)
	}
	deadline := time.Now().Add(time.Duration(waitMs) * time.Millisecond)
	for {
		out, done, code := job.snapshot()
		if done {
			text := strings.TrimRight(capText(out, 24000), "\n")
			if text == "" {
				text = "（无输出）"
			}
			return "completed | exit " + itoa(code) + "\n" + text
		}
		if !time.Now().Before(deadline) {
			text := strings.TrimRight(capText(out, 8000), "\n")
			return "task " + id + " 运行中（超过等待 " + itoa(waitMs) + " ms，已转后台）\n" + text
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// manageTask 管理后台任务（list / status / kill / send_input）。
func (p *antigravityPack) manageTask(a argsObj) string {
	action := strings.ToLower(strings.TrimSpace(a.str("Action")))
	switch action {
	case "list", "":
		return p.jobListText()
	case "status":
		id := a.str("TaskId")
		if id == "" {
			return errText("BAD_ARGS", "缺少参数 TaskId")
		}
		return p.jobOutputText(id, 0)
	case "kill":
		id := a.str("TaskId")
		if id == "" {
			return errText("BAD_ARGS", "缺少参数 TaskId")
		}
		return p.jobKillText(id)
	case "send_input":
		id := a.str("TaskId")
		if id == "" {
			return errText("BAD_ARGS", "缺少参数 TaskId")
		}
		return p.jobWriteText(id, a.str("Input"), 250)
	}
	return errText("BAD_ARGS", "未知 Action: "+action+"（list / status / kill / send_input）")
}

// schedule 登记一次性 / 周期定时提醒（本会话无自动唤醒时钟——只登记，不假称会触发）。
func (p *antigravityPack) schedule(a argsObj) string {
	prompt := a.str("Prompt")
	if strings.TrimSpace(prompt) == "" {
		return errText("BAD_ARGS", "缺少参数 Prompt")
	}
	desc := "schedule"
	if d := a.intv("DurationSeconds", 0); d > 0 {
		desc = "timer " + itoa(d) + "s"
	} else if cron := a.str("CronExpression"); cron != "" {
		desc = "cron " + cron
	}
	p.schedules = append(p.schedules, desc+" | "+firstLine(prompt))
	return "已登记定时（" + desc + "）——本会话没有到点自动唤醒机制，不会自动触发；Prompt: " + firstLine(prompt)
}

// searchWeb 执行 search_web（query + 可选 domain）。
func (p *antigravityPack) searchWeb(a argsObj) string {
	q := strings.TrimSpace(a.str("query"))
	if q == "" {
		return errText("BAD_ARGS", "缺少参数 query")
	}
	if domain := strings.TrimSpace(a.str("domain")); domain != "" {
		q += " site:" + domain
	}
	if p.cfg.Search == nil {
		return errText("SEARCH_NOT_CONFIGURED", "网页搜索未配置（search 面未注入）")
	}
	return p.cfg.Search(q)
}
