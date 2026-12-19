package packexec

import (
	"strings"
	"sync"
)

// claudePack 是 claude-code 工具包的独立执行面：
//   - 读写/编辑：Read-before-Edit/Write 语义（本包 readSet 跟踪，切包即失效）
//   - Bash：Git Bash（POSIX sh），timeout 毫秒 · run_in_background 走本包任务簿
//   - Grep 默认 files_with_matches；Glob 按 mtime 升序（最旧在前）
//   - 其余：ToolSearch / ReportFindings / ScheduleWakeup / Skill / AskUserQuestion
type claudePack struct {
	*core
	mu       sync.Mutex
	findings []string
	wakeups  []string
	agents   *subagentBook
}

func newClaudePack(cfg Config) *claudePack {
	return &claudePack{core: newCore(cfg), agents: newSubagentBook("claude-code", cfg.Subagent)}
}

func (p *claudePack) exec(name, argsJSON string) (string, bool) {
	a := parseArgs(argsJSON)
	switch name {
	case "Bash":
		return p.bash(a), true
	case "Read":
		offset := a.intv("offset", 1)
		if offset < 1 {
			offset = 1
		}
		return p.readText(a.str("file_path"), offset, a.intv("limit", 2000), 60000), true
	case "Write":
		return p.writeText(a.str("file_path"), a.str("content"), true), true
	case "Edit":
		replaceAll, _ := a.boolv("replace_all")
		return p.editText(a.str("file_path"), a.str("old_string"), a.str("new_string"), replaceAll, true), true
	case "Glob":
		hits, total, etext := p.globFiles(a.str("pattern"), a.str("path"), 100, true)
		if etext != "" {
			return etext, true
		}
		if total == 0 {
			return "无匹配文件（pattern=" + a.str("pattern") + "）", true
		}
		return strings.Join(hits, "\n") + "\n共 " + itoa(total) + " 个文件（按修改时间升序）", true
	case "Grep":
		return p.grepFiles(grepOptsFromArgs(a)), true
	case "ToolSearch":
		return toolSearch("claude-code", a.str("query"), a.intv("max_results", 20)), true
	case "AskUserQuestion":
		return claudeAskQuestions(a), true
	case "Agent":
		return spawnReply(p.agents.spawn(a.str("prompt"), a.str("name"))), true
	case "ListAgents":
		return p.agents.listText(), true
	case "ReportFindings":
		items := a.arr("findings")
		p.mu.Lock()
		for _, raw := range items {
			p.findings = append(p.findings, strings.TrimSpace(string(raw)))
		}
		n := len(p.findings)
		p.mu.Unlock()
		return "已记录发现 " + itoa(len(items)) + " 条（本会话累计 " + itoa(n) + " 条）", true
	case "ScheduleWakeup":
		p.mu.Lock()
		p.wakeups = append(p.wakeups, strings.TrimSpace(argsJSON))
		n := len(p.wakeups)
		p.mu.Unlock()
		return "已登记唤醒条目（本会话累计 " + itoa(n) + " 条）——注意：Mau 会话当前没有空闲后自动唤醒时钟，不会自动续跑", true
	case "Skill":
		return "（本会话未注册 skill 库）——skill=" + a.str("skill"), true
	case "Workflow":
		return runWorkflowText("claude-code", a, p.cfg.Subagent, p.getCwd()), true
	case "DeferredToolPlaceholder":
		return unsupported("claude-code", "DeferredToolPlaceholder", "占位工具，无执行语义"), true
	}
	return "", false
}

// bash 执行 Bash 工具（Git Bash；支持 run_in_background 与 timeout 毫秒）。
func (p *claudePack) bash(a argsObj) string {
	command := a.str("command")
	if strings.TrimSpace(command) == "" {
		return errText("BAD_ARGS", "缺少参数 command")
	}
	if bg, _ := a.boolv("run_in_background"); bg {
		id, etext := p.startJob(shellBash, command, p.getCwd(), firstLine(command))
		if etext != "" {
			return etext
		}
		return "已在后台启动（job " + id + "）——用 job 查询类工具读输出；当前不自动回投退出通知"
	}
	timeoutMs := a.intv("timeout", 120000)
	if timeoutMs > 600000 {
		timeoutMs = 600000
	}
	return p.runBashText(command, p.getCwd(), timeoutMs)
}

// claudeAskQuestions 把人读得懂的问题清单拼成回执。
func claudeAskQuestions(a argsObj) string {
	var sb strings.Builder
	for i, raw := range a.arr("questions") {
		var q struct {
			Question    string `json:"question"`
			Header      string `json:"header"`
			MultiSelect bool   `json:"multiSelect"`
			Options     []struct {
				Label       string `json:"label"`
				Description string `json:"description"`
			} `json:"options"`
		}
		if err := jsonUnmarshal(raw, &q); err != nil {
			continue
		}
		sb.WriteString(itoa(i+1) + ". " + q.Question)
		if q.Header != "" {
			sb.WriteString(" [" + q.Header + "]")
		}
		sb.WriteString("\n")
		for j, opt := range q.Options {
			sb.WriteString("   " + string(rune('A'+j)) + ". " + opt.Label)
			if opt.Description != "" {
				sb.WriteString(" —— " + opt.Description)
			}
			sb.WriteString("\n")
		}
		if q.MultiSelect {
			sb.WriteString("   （可多选）\n")
		}
	}
	if sb.Len() == 0 {
		return errText("BAD_ARGS", "缺少 questions")
	}
	return needsUserInput(strings.TrimRight(sb.String(), "\n"))
}
