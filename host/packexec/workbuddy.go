package packexec

import (
	"strings"
	"sync"
)

// workbuddyPack 是 WorkBuddy（CLI / 桌面端两个 schema 包）的独立执行面。
//
// CLI 与桌面端是两套工具清单（桌面端多 AskUserQuestion / automation_update / present_files
// / show_widget / widget_guidelines / screenshot_file_preview，少 SendMessage / TeamCreate /
// TeamDelete / LibraryUpload），共享同一套内核：
//   - Read / Write / Edit / Glob / Grep（CodeBuddy / Claude Code 同源语义）
//   - Bash（Git Bash）+ PowerShell（Windows PowerShell）双壳
//   - 任务表 TaskCreate/TaskGet/TaskUpdate/TaskList/TaskOutput（本包状态）
//   - WebFetch / WebSearch / ViewImage / ToolSearch / DeferExecuteTool
type workbuddyPack struct {
	*core
	desktop  bool
	mu       sync.Mutex
	taskSeq  int
	tasks    map[string]*wbTask
	teams    map[string]string
	widgets  []string
	automata []string
	agents   *subagentBook
}

type wbTask struct {
	ID          string
	Subject     string
	Description string
	Status      string
	Owner       string
	Output      string
}

func newWorkBuddyPack(cfg Config, desktop bool) *workbuddyPack {
	packID := "workbuddy-cli"
	if desktop {
		packID = "workbuddy-desktop"
	}
	return &workbuddyPack{
		core: newCore(cfg), desktop: desktop, tasks: map[string]*wbTask{}, teams: map[string]string{},
		agents: newSubagentBook(packID, cfg.Subagent),
	}
}

func (p *workbuddyPack) exec(name, argsJSON string) (string, bool) {
	a := parseArgs(argsJSON)
	switch name {
	case "Read":
		offset := a.intv("offset", 1)
		if offset < 1 {
			offset = 1
		}
		return p.readText(a.str("file_path"), offset, a.intv("limit", 2000), 60000), true
	case "Write":
		return p.writeText(a.str("file_path"), a.str("content"), false), true
	case "Edit":
		replaceAll, _ := a.boolv("replace_all")
		return p.editText(a.str("file_path"), a.str("old_string"), a.str("new_string"), replaceAll, false), true
	case "Glob":
		limit := a.intv("limit", 100)
		hits, total, etext := p.globFiles(a.str("pattern"), a.str("path"), limit, true)
		if etext != "" {
			return etext, true
		}
		if total == 0 {
			return "无匹配文件（pattern=" + a.str("pattern") + "）", true
		}
		return strings.Join(hits, "\n") + "\n共 " + itoa(total) + " 个文件", true
	case "Grep":
		return p.grepFiles(grepOptsFromArgs(a)), true
	case "Bash":
		command := a.str("command")
		if bg, _ := a.boolv("run_in_background"); bg {
			id, etext := p.startJob(shellBash, command, p.getCwd(), firstLine(command))
			if etext != "" {
				return etext, true
			}
			return "已在后台启动（job " + id + "）", true
		}
		return p.runBashText(command, p.getCwd(), a.intv("timeout", 120000)), true
	case "PowerShell":
		command := a.str("command")
		if bg, _ := a.boolv("run_in_background"); bg {
			id, etext := p.startJob(shellPowerShell, command, p.getCwd(), firstLine(command))
			if etext != "" {
				return etext, true
			}
			return "已在后台启动（job " + id + "）", true
		}
		return p.runPowerShellText(command, p.getCwd(), a.intv("timeout", 120000)), true
	case "TaskCreate":
		return p.taskCreate(a), true
	case "TaskGet":
		return p.taskShow(a.str("taskId")), true
	case "TaskUpdate":
		return p.taskUpdate(a), true
	case "TaskList":
		return p.taskList(), true
	case "TaskOutput":
		return p.taskShow(a.str("task_id")), true
	case "WebFetch":
		return webFetchText(a.str("url")), true
	case "WebSearch":
		return p.webSearch(a), true
	case "ViewImage":
		return p.readImageInfo(a.str("image_path")), true
	case "ToolSearch":
		return p.toolSearch(a), true
	case "DeferExecuteTool":
		return p.deferTool(a), true
	case "Skill":
		return "（本会话未注册 skill 库）——skill=" + a.str("skill"), true
	case "TeamCreate":
		p.mu.Lock()
		name := a.str("team_name")
		if name == "" {
			name = "team-" + itoa(len(p.teams)+1)
		}
		p.teams[name] = a.str("description")
		p.mu.Unlock()
		return "已创建团队 " + name + "（本会话状态；Mau 侧无子代理执行面）", true
	case "TeamDelete":
		p.mu.Lock()
		n := len(p.teams)
		p.teams = map[string]string{}
		p.mu.Unlock()
		return "已删除全部团队记录（" + itoa(n) + " 个）", true
	case "SendMessage":
		if t := a.str("type"); t == "" || t == "message" {
			return p.agents.followup(a.str("recipient"), a.str("content")), true
		}
		return errText("AGENT_NOT_FOUND", "没有这个协作成员: "+a.str("recipient")), true
	case "Agent":
		return spawnReply(p.agents.spawn(a.str("prompt"), a.str("name"))), true
	case "LibraryUpload":
		return unsupported("workbuddy", "LibraryUpload", "素材库上传面未接入（缺上传端点）"), true
	case "AskUserQuestion":
		if !p.desktop {
			return "", false
		}
		return claudeAskQuestions(a), true
	case "automation_update":
		if !p.desktop {
			return "", false
		}
		p.mu.Lock()
		p.automata = append(p.automata, strings.TrimSpace(argsJSON))
		n := len(p.automata)
		p.mu.Unlock()
		return "已登记自动化（mode=" + a.str("mode") + "，本会话累计 " + itoa(n) + " 条）——不会自动按 cron 触发（本会话无定时唤醒）", true
	case "present_files":
		files := a.strSlice("files")
		return "已展示 " + itoa(len(files)) + " 个文件：\n" + strings.Join(files, "\n"), true
	case "show_widget":
		p.mu.Lock()
		p.widgets = append(p.widgets, a.str("title"))
		n := len(p.widgets)
		p.mu.Unlock()
		return "已登记小组件「" + a.str("title") + "」（本会话累计 " + itoa(n) + " 个）——Widget 渲染面未接入", true
	case "widget_guidelines":
		return "（未配置 widget 指南；modules=" + strings.Join(a.strSlice("modules"), ",") + "）", true
	case "screenshot_file_preview":
		if !p.desktop {
			return "", false
		}
		return p.readImageInfo(a.str("file_path")), true
	}
	return "", false
}

// taskCreate 新建任务。
func (p *workbuddyPack) taskCreate(a argsObj) string {
	subject := strings.TrimSpace(a.str("subject"))
	if subject == "" {
		return errText("BAD_ARGS", "缺少参数 subject")
	}
	p.mu.Lock()
	p.taskSeq++
	id := itoa(p.taskSeq)
	p.tasks[id] = &wbTask{ID: id, Subject: subject, Description: a.str("description"), Status: "pending", Owner: a.str("owner")}
	p.mu.Unlock()
	return "已创建任务 #" + id + "：" + subject
}

// taskShow 查看任务详情（TaskGet / TaskOutput）。
func (p *workbuddyPack) taskShow(id string) string {
	p.mu.Lock()
	t := p.tasks[strings.TrimSpace(id)]
	p.mu.Unlock()
	if t == nil {
		return errText("TASK_NOT_FOUND", "没有任务: "+id)
	}
	return "task #" + t.ID + " | " + t.Status + " | " + t.Subject + "\n" + t.Description + "\n" + t.Output
}

// taskUpdate 更新任务。
func (p *workbuddyPack) taskUpdate(a argsObj) string {
	id := strings.TrimSpace(a.str("taskId"))
	p.mu.Lock()
	t := p.tasks[id]
	if t != nil {
		if v := a.str("subject"); v != "" {
			t.Subject = v
		}
		if v := a.str("description"); v != "" {
			t.Description = v
		}
		if v := a.str("status"); v != "" {
			t.Status = v
		}
		if v := a.str("owner"); v != "" {
			t.Owner = v
		}
	}
	p.mu.Unlock()
	if t == nil {
		return errText("TASK_NOT_FOUND", "没有任务: "+id)
	}
	return "已更新 task #" + t.ID + " | " + t.Status + " | " + t.Subject
}

// taskList 列出任务。
func (p *workbuddyPack) taskList() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.tasks) == 0 {
		return "（无任务）"
	}
	var sb strings.Builder
	for i := 1; i <= p.taskSeq; i++ {
		if t := p.tasks[itoa(i)]; t != nil {
			sb.WriteString("#" + t.ID + " [" + t.Status + "] " + t.Subject + "\n")
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

// webSearch 执行 WebSearch（query 或 task 字段）。
func (p *workbuddyPack) webSearch(a argsObj) string {
	q := strings.TrimSpace(a.str("query"))
	if q == "" {
		q = strings.TrimSpace(a.str("task"))
	}
	if q == "" {
		return errText("BAD_ARGS", "缺少参数 query")
	}
	if p.cfg.Search == nil {
		return errText("SEARCH_NOT_CONFIGURED", "网页搜索未配置（search 面未注入）")
	}
	return p.cfg.Search(q)
}

// toolSearch 执行 ToolSearch（queries / tool_names）。
func (p *workbuddyPack) toolSearch(a argsObj) string {
	packID := "workbuddy-cli"
	if p.desktop {
		packID = "workbuddy-desktop"
	}
	queries := a.strSlice("queries")
	names := a.strSlice("tool_names")
	limit := a.intv("top_k", 20)
	if len(names) > 0 {
		parts := make([]string, 0, len(names))
		for _, n := range names {
			parts = append(parts, toolSearch(packID, n, limit))
		}
		return strings.Join(parts, "\n")
	}
	if len(queries) == 0 {
		return toolSearch(packID, "", limit)
	}
	parts := make([]string, 0, len(queries))
	for _, q := range queries {
		parts = append(parts, toolSearch(packID, q, limit))
	}
	return strings.Join(parts, "\n")
}

// deferTool 执行 DeferExecuteTool——把 toolName + params 交给本包执行器原生执行。
func (p *workbuddyPack) deferTool(a argsObj) string {
	name := strings.TrimSpace(a.str("toolName"))
	if name == "" {
		return errText("BAD_ARGS", "缺少参数 toolName")
	}
	params := a.obj("params")
	raw := []byte("{}")
	if params != nil {
		raw = mustJSON(params)
	}
	if out, ok := p.exec(name, string(raw)); ok {
		return out
	}
	return errText("TOOL_NOT_FOUND", "工具不存在: "+name)
}
