package packexec

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
)

// dshPack 是 deepseek-harness 工具包的独立执行面：
//   - read / edit / write / glob / grep / read_image（不提 Read-before-Edit 门槛）
//   - pwsh（PowerShell，workdir / timeoutMs / run_in_background → 本包 job 簿）
//   - working_directory（本包 cwd；相对路径跟随它）
//   - todo_write / create_goal·get_goal·update_goal（本包状态）
//   - job_list / job_output / job_kill · web_fetch · web_search
type dshPack struct {
	*core
	goals    []*dshGoal
	goalSeq  int
	todos    []map[string]string
	webFails int
	agents   *subagentBook
}

type dshGoal struct {
	ID            string
	Objective     string
	Status        string
	Revision      int
	MaxGoalRounds int
	BlockedReason string
}

func newDSHPack(cfg Config) *dshPack {
	return &dshPack{core: newCore(cfg), agents: newSubagentBook("dsh", cfg.Subagent)}
}

func (p *dshPack) exec(name, argsJSON string) (string, bool) {
	a := parseArgs(argsJSON)
	switch name {
	case "read":
		return p.dshRead(a.str("file_path"), a.intv("offset", 1), a.intv("limit", 2000)), true
	case "read_image":
		return p.readImageInfo(a.str("file_path")), true
	case "write":
		return p.dshWrite(a.str("file_path"), a.str("content")), true
	case "edit":
		replaceAll, _ := a.boolv("replace_all")
		return p.dshEdit(a.str("file_path"), a.str("old_string"), a.str("new_string"), replaceAll), true
	case "glob":
		hits, total, etext := p.globFiles(a.str("pattern"), a.str("path"), 100, false)
		if etext != "" {
			return etext, true
		}
		if total == 0 {
			return "无匹配文件（pattern=" + a.str("pattern") + "）", true
		}
		out := strings.Join(hits, "\n") + "\n共 " + itoa(total) + " 个文件（按修改时间）"
		if total > len(hits) {
			out += "；仅列前 " + itoa(len(hits)) + " 条"
		}
		return out, true
	case "grep":
		return p.grepFiles(grepOpts{
			Pattern: a.str("pattern"), Path: a.str("path"), Glob: a.str("include"),
			OutputMode: "content", LineNo: true, HeadLimit: 250,
		}), true
	case "pwsh":
		return p.pwsh(a), true
	case "working_directory":
		return p.workingDir(a), true
	case "job_list":
		return p.jobListText(), true
	case "job_output":
		waitMs := a.intv("timeout_ms", 0)
		if waitMs <= 0 {
			if wait, _ := a.boolv("wait"); wait {
				waitMs = 10000
			}
		}
		return p.jobOutputText(a.str("job_id"), waitMs), true
	case "job_kill":
		return p.jobKillText(a.str("job_id")), true
	case "todo_write":
		return p.todoWrite(a), true
	case "create_goal":
		return p.createGoal(a), true
	case "get_goal":
		return p.getGoal(), true
	case "update_goal":
		return p.updateGoal(a), true
	case "web_fetch":
		return webFetchText(a.str("url")), true
	case "web_search":
		return p.webSearch(a), true
	case "list_agents":
		return p.agents.listText(), true
	case "wait_agent":
		return p.agents.waitText(nil), true
	case "send_message":
		return p.agents.followup(a.str("agent"), a.str("message")), true
	case "subagent", "subagent_fork":
		return spawnReply(p.agents.spawn(a.str("prompt"), a.str("name"))), true
	case "skill":
		return "（本会话未注册 skill 库）——skill=" + a.str("name"), true
	case "workflow":
		if bg, _ := a.boolv("run_in_background"); bg {
			return p.startWorkflowAsync("dsh", a, p.cfg.Subagent), true
		}
		return p.runWorkflowText("dsh", a, p.cfg.Subagent, p.getCwd()), true
	}
	return "", false
}

// pwsh 执行 PowerShell（dsh 语义：每个命令独立 pwsh 进程；workdir 指定目录）。
func (p *dshPack) pwsh(a argsObj) string {
	command := a.str("command")
	if strings.TrimSpace(command) == "" {
		return errText("BAD_ARGS", "缺少参数 command")
	}
	cwd := a.str("workdir")
	absCwd := p.getCwd()
	if strings.TrimSpace(cwd) != "" {
		if abs, etext := p.resolvePath(cwd, false); etext == "" {
			absCwd = abs
		} else {
			return etext
		}
	}
	if bg, _ := a.boolv("run_in_background"); bg {
		id, etext := p.startJob(shellPowerShell, command, absCwd, firstLine(command))
		if etext != "" {
			return etext
		}
		return "已在后台启动（job_id=" + id + "）——用 job_output 取输出、job_kill 停止"
	}
	timeoutMs := a.intv("timeoutMs", 120000)
	if timeoutMs <= 0 {
		timeoutMs = 120000
	}
	return p.runPowerShellText(command, absCwd, timeoutMs)
}

// workingDir 读取 / 切换当前工作目录。
func (p *dshPack) workingDir(a argsObj) string {
	if cd := strings.TrimSpace(a.str("cd")); cd != "" {
		if err := p.setCwd(cd); err != nil {
			return errText("BAD_ARGS", err.Error())
		}
	}
	return "cwd: " + p.getCwd()
}

// todoWrite 覆盖式记录任务清单。
func (p *dshPack) todoWrite(a argsObj) string {
	items := a.arr("todos")
	if items == nil {
		return errText("BAD_ARGS", "缺少参数 todos")
	}
	list := make([]map[string]string, 0, len(items))
	for _, raw := range items {
		var entry map[string]string
		if err := jsonUnmarshal(raw, &entry); err != nil {
			continue
		}
		list = append(list, entry)
	}
	p.todos = list
	var sb strings.Builder
	for i, e := range list {
		sb.WriteString(itoa(i+1) + ". [" + e["status"] + "] " + e["content"] + "\n")
	}
	return "待办已更新（" + itoa(len(list)) + " 条）：\n" + strings.TrimRight(sb.String(), "\n")
}

// createGoal 新建目标（dsh 目标表）。
func (p *dshPack) createGoal(a argsObj) string {
	objective := strings.TrimSpace(a.str("objective"))
	if objective == "" {
		return errText("BAD_ARGS", "缺少参数 objective")
	}
	p.goalSeq++
	g := &dshGoal{ID: "goal-" + itoa(p.goalSeq), Objective: objective, Status: "active", Revision: 1,
		MaxGoalRounds: a.intv("max_goal_rounds", 0)}
	p.goals = append(p.goals, g)
	return "已创建目标 " + g.ID + "：" + g.Objective
}

// getGoal 读当前目标。
func (p *dshPack) getGoal() string {
	if len(p.goals) == 0 {
		return "（无目标）"
	}
	g := p.goals[len(p.goals)-1]
	return dshGoalText(g)
}

// updateGoal 更新目标（goal_id / revision / action / objective / max_goal_rounds / blocked_reason）。
func (p *dshPack) updateGoal(a argsObj) string {
	if len(p.goals) == 0 {
		return errText("GOAL_NOT_FOUND", "没有目标可更新（先 create_goal）")
	}
	var g *dshGoal
	if id := a.str("goal_id"); id != "" {
		for _, item := range p.goals {
			if item.ID == id {
				g = item
				break
			}
		}
		if g == nil {
			return errText("GOAL_NOT_FOUND", "没有这个目标: "+id)
		}
	} else {
		g = p.goals[len(p.goals)-1]
	}
	if rev := a.intv("revision", 0); rev != 0 && rev != g.Revision {
		return errText("GOAL_REVISION", "revision 不匹配（当前 "+itoa(g.Revision)+"，传入 "+itoa(rev)+"）")
	}
	if action := strings.TrimSpace(a.str("action")); action != "" {
		switch strings.ToLower(action) {
		case "complete", "completed", "done":
			g.Status = "completed"
		case "pause", "paused":
			g.Status = "paused"
		case "block", "blocked":
			g.Status = "blocked"
		case "resume", "active", "reopen":
			g.Status = "active"
		default:
			g.Status = action
		}
	}
	if obj := a.str("objective"); obj != "" {
		g.Objective = obj
	}
	if rounds, ok := a.num("max_goal_rounds"); ok {
		g.MaxGoalRounds = int(rounds)
	}
	if br := a.str("blocked_reason"); br != "" {
		g.BlockedReason = br
	}
	g.Revision++
	return dshGoalText(g)
}

// dshGoalText 目标文本形态。
func dshGoalText(g *dshGoal) string {
	var sb strings.Builder
	sb.WriteString("goal " + g.ID + " | status=" + g.Status + " | revision=" + itoa(g.Revision) + "\n")
	sb.WriteString("objective: " + g.Objective + "\n")
	if g.MaxGoalRounds > 0 {
		sb.WriteString("max_goal_rounds: " + itoa(g.MaxGoalRounds) + "\n")
	}
	if g.BlockedReason != "" {
		sb.WriteString("blocked_reason: " + g.BlockedReason + "\n")
	}
	return strings.TrimRight(sb.String(), "\n")
}

// webSearch 执行 dsh web_search（queries 数组）。
func (p *dshPack) webSearch(a argsObj) string {
	queries := a.strSlice("queries")
	if len(queries) == 0 {
		if q := a.str("query"); q != "" {
			queries = []string{q}
		}
	}
	if len(queries) == 0 {
		return errText("BAD_ARGS", "缺少参数 queries")
	}
	if p.cfg.Search == nil {
		return errText("SEARCH_NOT_CONFIGURED", "网页搜索未配置（search 面未注入）")
	}
	parts := make([]string, 0, len(queries))
	for _, q := range queries {
		parts = append(parts, "### "+q+"\n"+p.cfg.Search(q))
	}
	return strings.Join(parts, "\n\n")
}

// sortedGoalIDs 目标 id 清单（调试 / 列表用）。
func (p *dshPack) sortedGoalIDs() []string {
	ids := make([]string, 0, len(p.goals))
	for _, g := range p.goals {
		ids = append(ids, g.ID)
	}
	sort.Strings(ids)
	return ids
}

// ---------- dsh 原生文件输出形态（对齐 @deepseek-ai/dsh-tool-fs 的 render） ----------

const (
	// dshReadMaxLineLength 单行最长字符数（readMaxLineLength）
	dshReadMaxLineLength = 2000
	// dshReadMaxBytes 读面字节上限（readMaxBytes = 50 KiB）
	dshReadMaxBytes = 50 * 1024
)

// dshRead dsh 的 read：<path>/<type>/<content> 信封 + `行号: 文本` + 续读脚注。
// 对照对侧源码：dsh-tool-fs/src/read-render.ts（buildWindow / formatReadOutput）。
func (p *dshPack) dshRead(filePath string, offset, limit int) string {
	if offset < 1 {
		offset = 1
	}
	if limit <= 0 {
		limit = 2000
	}
	abs, etext := p.resolvePath(filePath, false)
	if etext != "" {
		return etext
	}
	if p.cfg.FS == nil {
		return errText("TOOLPACK_NO_FS", "文件服务未接线")
	}
	content, err := p.cfg.FS.ReadTextAuto(filePath)
	if err != nil {
		return errText("FS_NOT_FOUND", err.Error())
	}
	text := strings.ReplaceAll(content, "\r\n", "\n")
	rawLines := strings.Split(text, "\n")
	if len(rawLines) > 0 && rawLines[len(rawLines)-1] == "" {
		rawLines = rawLines[:len(rawLines)-1]
	}
	total := len(rawLines)
	if offset > total && !(total == 0 && offset == 1) {
		return errText("FS_NOT_FOUND", "offset "+itoa(offset)+" is out of range for \""+abs+"\" ("+itoa(total)+" lines)")
	}
	shown := make([]string, 0)
	usedBytes := 0
	truncatedByBytes := false
	lastNumber := offset - 1
	for i := offset - 1; i < total && len(shown) < limit; i++ {
		line := strings.TrimSuffix(rawLines[i], "\r")
		if runes := []rune(line); len(runes) > dshReadMaxLineLength {
			line = string(runes[:dshReadMaxLineLength]) + "... (line truncated to " + itoa(dshReadMaxLineLength) + " chars)"
		}
		row := itoa(i+1) + ": " + line
		add := len(row)
		if len(shown) > 0 {
			add++
		}
		if usedBytes+add > dshReadMaxBytes {
			truncatedByBytes = true
			break
		}
		usedBytes += add
		shown = append(shown, row)
		lastNumber = i + 1
	}
	var footer string
	switch {
	case truncatedByBytes:
		footer = "(Output capped. Showing lines " + itoa(offset) + "-" + itoa(lastNumber) + ". Use offset=" + itoa(lastNumber+1) + " to continue.)"
	case lastNumber < total:
		footer = "(Showing lines " + itoa(offset) + "-" + itoa(lastNumber) + " of " + itoa(total) + ". Use offset=" + itoa(lastNumber+1) + " to continue.)"
	default:
		footer = "(End of file - total " + itoa(total) + " lines)"
	}
	body := footer
	if len(shown) > 0 {
		body = strings.Join(shown, "\n") + "\n\n" + footer
	}
	p.markRead(abs)
	return "<path>" + abs + "</path>\n<type>file</type>\n<content>\n" + body + "\n</content>"
}

// dshWrite dsh 的 write：Created file / Updated file 信封（对照 write.ts::formatWriteOutput）。
func (p *dshPack) dshWrite(filePath, content string) string {
	abs, etext := p.resolvePath(filePath, true)
	if etext != "" {
		return etext
	}
	verb := "Created"
	if _, statErr := os.Stat(abs); statErr == nil {
		verb = "Updated"
	}
	if err := writeFileRaw(abs, content, false); err != nil {
		return errText("WRITE", err.Error())
	}
	p.markRead(abs)
	return "<path>" + abs + "</path>\n<type>file</type>\n<content>\n" + verb + " file\n</content>"
}

// dshEdit dsh 的 edit：Claude 风格确认句 + Read-before-Edit 观察策略
// （对照 edit.ts::formatEditOutput / parseEditArgs）。
func (p *dshPack) dshEdit(filePath, oldStr, newStr string, replaceAll bool) string {
	abs, etext := p.resolvePath(filePath, true)
	if etext != "" {
		return etext
	}
	if strings.TrimSpace(oldStr) == "" {
		return errText("BAD_ARGS", "old_string must be a non-empty string")
	}
	if oldStr == newStr {
		return errText("BAD_ARGS", "old_string and new_string must differ")
	}
	if !p.wasRead(abs) {
		return errText("FS_NOT_OBSERVED", "Read a file before editing it unless you just created or edited it in this session: "+abs)
	}
	if p.cfg.FS == nil {
		return errText("TOOLPACK_NO_FS", "文件服务未接线")
	}
	content, err := p.cfg.FS.ReadTextAuto(filePath)
	if err != nil {
		return errText("FS_NOT_FOUND", err.Error())
	}
	count := strings.Count(content, oldStr)
	if count == 0 {
		return errText("FS_NOT_FOUND", "old_string not found in "+abs)
	}
	if count > 1 && !replaceAll {
		return errText("FS_AMBIGUOUS", "old_string appears "+itoa(count)+" times in "+abs+" — make it unique or pass replace_all=true")
	}
	replaced := 1
	if replaceAll {
		replaced = count
	}
	updated := strings.Replace(content, oldStr, newStr, replaced)
	if err := os.WriteFile(abs, []byte(updated), 0o644); err != nil {
		return errText("WRITE", err.Error())
	}
	p.markRead(abs)
	if replaceAll {
		return "The file " + abs + " has been updated. All occurrences were successfully replaced."
	}
	return "The file " + abs + " has been updated successfully."
}

// jsonUnmarshal 小包装（避免每个文件重复 import encoding/json）。
func jsonUnmarshal(raw json.RawMessage, v any) error {
	return json.Unmarshal(raw, v)
}
