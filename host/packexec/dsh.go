package packexec

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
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
		return p.dshGlob(a), true
	case "grep":
		return p.dshGrep(a), true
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
		// 对侧 read-render.ts：按 JS String.length（UTF-16 码元）截 2000 并后缀；按 UTF-8 字节计预算（只算行文本 + 换行）
		if utf16Len(line) > dshReadMaxLineLength {
			line = utf16Prefix(line, dshReadMaxLineLength) + "... (line truncated to " + itoa(dshReadMaxLineLength) + " chars)"
		}
		row := itoa(i+1) + ": " + line
		add := len(line)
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

// ---------- dsh glob / grep 的模型面输出（逐字对齐 @deepseek-ai/dsh-tool-fs-search） ----------

const (
	// dshGlobMaxResults glob 内联上限（globMaxResults 默认 100）
	dshGlobMaxResults = 100
	// dshGrepMaxMatches grep 内联上限（grepMaxMatches 默认 250）
	dshGrepMaxMatches = 250
	// dshGrepMaxLineBytes 单行预览字节上限（grepMaxLineBytes 默认 2000）
	dshGrepMaxLineBytes = 2000
)

// utf16Len UTF-16 码元数（JS String.length 口径；BMP 外字符算 2）。
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r > 0xFFFF {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// utf16Prefix 截到 n 个 UTF-16 码元以内（不拆代理对——Go 字符串不留半截字符）。
func utf16Prefix(s string, n int) string {
	if n <= 0 {
		return ""
	}
	units := 0
	for i, r := range s {
		w := 1
		if r > 0xFFFF {
			w = 2
		}
		if units+w > n {
			return s[:i]
		}
		units += w
	}
	return s
}

// workdirRelative 把绝对路径转成 workdir 相对（dsh toWorkdirRelative：界内→相对，否则原样）。
func workdirRelative(p, workdir string) string {
	if !filepath.IsAbs(p) {
		return p
	}
	rel, err := filepath.Rel(workdir, p)
	if err != nil {
		return p
	}
	if rel == "." {
		return "."
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return p
	}
	return rel
}

// previewLineBytes 行预览按字节上限截（UTF-8 边界不拆字）+ ` (line truncated)`。
func previewLineBytes(line string, maxBytes int) string {
	if len(line) <= maxBytes {
		return line
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(line[cut]) {
		cut--
	}
	return line[:cut] + " (line truncated)"
}

// dshGlob 对齐 dsh glob 的模型面输出（glob.ts · 部署 config sampleOverCapGlobResults:false）：
//   - 命中 ≤100：workdir 相对路径逐行（mtime 升序——rg --sort=modified）
//   - 0：No files found
//   - >100：前 100 条 + 脚注 `(Showing 100 of N paths. The complete result could not be saved; narrow pattern or path to see more.)`
func (p *dshPack) dshGlob(a argsObj) string {
	pattern := strings.TrimSpace(a.str("pattern"))
	if pattern == "" {
		return errText("BAD_ARGS", "pattern must be a non-empty string")
	}
	if path := a.str("path"); a.has("path") && strings.TrimSpace(path) == "" {
		return errText("BAD_ARGS", "path must be a non-empty string when given")
	}
	hits, total, etext := p.globFiles(pattern, a.str("path"), dshGlobMaxResults, true)
	if etext != "" {
		return etext
	}
	if total == 0 {
		return "No files found"
	}
	workdir := p.getCwd()
	lines := make([]string, 0, len(hits))
	for _, h := range hits {
		lines = append(lines, workdirRelative(h, workdir))
	}
	body := strings.Join(lines, "\n")
	if total <= len(lines) {
		return body
	}
	return body + "\n\n(Showing " + itoa(len(lines)) + " of " + itoa(total) + " paths. The complete result could not be saved; narrow pattern or path to see more.)"
}

// dshGrep 对齐 dsh grep 的模型面输出（grep.ts）：
//   - `Found N matches` 头 + 按文件分组（`path\nLine N: text`，组间空行）
//   - 每行预览截 2000 字节 + ` (line truncated)`；上限 250 条
//   - 截断：`Found 250 of N matches` + `(The complete result could not be saved; narrow pattern, path, or include to see more.)`
//   - 0：`No matches found`；include 必须是单个正向 glob
func (p *dshPack) dshGrep(a argsObj) string {
	pattern := a.str("pattern")
	if pattern == "" {
		return errText("BAD_ARGS", "pattern must be a non-empty string")
	}
	include := a.str("include")
	if a.has("include") && include != "" && strings.TrimSpace(include) == "" {
		return errText("BAD_ARGS", "include must be a non-empty glob when given")
	}
	if include != "" {
		if strings.HasPrefix(include, "!") {
			return errText("BAD_ARGS", `include must be a positive glob filter; negated patterns ("!…") are not supported`)
		}
		depth := 0
		for _, ch := range include {
			if ch == '{' {
				depth++
			} else if ch == '}' {
				if depth > 0 {
					depth--
				}
			} else if ch == ',' && depth == 0 {
				return errText("BAD_ARGS", "include must be one glob, not a comma-separated list (use {a,b} alternation instead)")
			}
		}
	}
	root := strings.TrimSpace(a.str("path"))
	if root == "" {
		root = p.getCwd()
	}
	abs, etext := p.resolvePath(root, false)
	if etext != "" {
		return etext
	}
	info, statErr := os.Stat(abs)
	if statErr != nil {
		return errText("FILE_NOT_FOUND", "路径不存在: "+abs)
	}
	re, reErr := regexp.Compile(pattern)
	if reErr != nil {
		return errText("BAD_REGEX", "正则无效: "+reErr.Error())
	}
	files := make([]string, 0)
	if info.IsDir() {
		_ = filepath.WalkDir(abs, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if path != abs && skipDirs[strings.ToLower(d.Name())] {
					return filepath.SkipDir
				}
				return nil
			}
			if include != "" && !matchGlobFilter(include, d.Name()) {
				return nil
			}
			files = append(files, path)
			return nil
		})
	} else {
		files = append(files, abs)
	}
	sort.Strings(files)
	workdir := p.getCwd()
	type dshGrepMatch struct {
		path string
		line int
		text string
	}
	matches := make([]dshGrepMatch, 0)
	for _, file := range files {
		raw, readErr := os.ReadFile(file)
		if readErr != nil || len(raw) > 4*1024*1024 {
			continue
		}
		probe := raw
		if len(probe) > 8192 {
			probe = probe[:8192]
		}
		if bytes.IndexByte(probe, 0) >= 0 {
			continue
		}
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		lines := strings.Split(text, "\n")
		for i, ln := range lines {
			if re.MatchString(ln) {
				matches = append(matches, dshGrepMatch{
					path: workdirRelative(file, workdir),
					line: i + 1,
					text: previewLineBytes(strings.TrimSuffix(ln, "\r"), dshGrepMaxLineBytes),
				})
			}
		}
	}
	if len(matches) == 0 {
		return "No matches found"
	}
	seen := len(matches)
	if seen > dshGrepMaxMatches {
		matches = matches[:dshGrepMaxMatches]
	}
	noun := "matches"
	if seen == 1 {
		noun = "match"
	}
	var sb strings.Builder
	if seen > len(matches) {
		sb.WriteString("Found " + itoa(len(matches)) + " of " + itoa(seen) + " matches")
	} else {
		sb.WriteString("Found " + itoa(seen) + " " + noun)
	}
	sb.WriteString("\n\n")
	type group struct {
		path string
		rows []string
	}
	groups := make([]group, 0)
	for _, m := range matches {
		if len(groups) == 0 || groups[len(groups)-1].path != m.path {
			groups = append(groups, group{path: m.path})
		}
		groups[len(groups)-1].rows = append(groups[len(groups)-1].rows, "Line "+itoa(m.line)+": "+m.text)
	}
	parts := make([]string, 0, len(groups))
	for _, g := range groups {
		parts = append(parts, g.path+"\n"+strings.Join(g.rows, "\n"))
	}
	sb.WriteString(strings.Join(parts, "\n\n"))
	if seen > len(matches) {
		sb.WriteString("\n\n(The complete result could not be saved; narrow pattern, path, or include to see more.)")
	}
	return sb.String()
}
