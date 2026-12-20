package packexec

import (
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// core 是单包执行器自有的基础状态（每包一份实例，不跨包共享）。
type core struct {
	cfg Config
	mu  sync.Mutex
	// cwd 本包的当前工作目录（相对路径基准 / 壳命令 cwd；working_directory 等工具可改）
	cwd string
	// readSet 本包「已读文件」集合（小写绝对路径）——claude-code 的 Read-before-Edit 语义用
	readSet map[string]bool
	// jobs 本包的后台命令簿（进程会话 / 后台任务）
	jobs   map[string]*procJob
	jobSeq int
}

// newCore 构造包内基础状态。
func newCore(cfg Config) *core {
	cwd := strings.TrimSpace(cfg.Base)
	if cwd == "" {
		cwd = "."
	}
	return &core{cfg: cfg, cwd: cwd, readSet: map[string]bool{}, jobs: map[string]*procJob{}}
}

// skipDirs 是遍历时跳过的目录（与 fs 服务同一份忽略名单 + 常见噪声）。
var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "bin": true, "obj": true, ".vs": true,
	"dist": true, "build": true, "out": true, ".idea": true, ".godot": true,
	"__pycache__": true, ".venv": true, "venv": true,
}

// markRead 记录「本包会话已读」的绝对路径。
func (c *core) markRead(abs string) {
	c.mu.Lock()
	c.readSet[strings.ToLower(abs)] = true
	c.mu.Unlock()
}

// wasRead 查询「本包会话已读」。
func (c *core) wasRead(abs string) bool {
	c.mu.Lock()
	v := c.readSet[strings.ToLower(abs)]
	c.mu.Unlock()
	return v
}

// getCwd 当前工作目录。
func (c *core) getCwd() string {
	c.mu.Lock()
	v := c.cwd
	c.mu.Unlock()
	return v
}

// setCwd 设置当前工作目录（校验存在）。
//
// 支持三种写法：绝对路径 / 相对当前 cwd / 受控根地址（`<rootid>:<rel>`，经猫级 fs.Service 解析）。
func (c *core) setCwd(dir string) error {
	abs := dir
	if c.cfg.FS != nil && looksLikeRootAddr(dir) {
		resolved, etext := c.resolvePath(dir, false)
		if etext != "" {
			return fmt.Errorf("目录不存在: %s", dir)
		}
		abs = resolved
	} else if !filepath.IsAbs(abs) {
		abs = filepath.Join(c.getCwd(), dir)
	}
	abs = filepath.Clean(abs)
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("目录不存在: %s", abs)
	}
	c.mu.Lock()
	c.cwd = abs
	c.mu.Unlock()
	return nil
}

// resolvePath 解析路径——走猫级 fs.Service（受控根 + 写权限），返回绝对路径。
func (c *core) resolvePath(p string, forWrite bool) (string, string) {
	if c.cfg.FS == nil {
		return "", errText("TOOLPACK_NO_FS", "文件服务未接线（猫级受控根表缺失）")
	}
	p = strings.TrimSpace(p)
	if p == "" {
		return "", errText("BAD_ARGS", "缺少参数 path / file_path")
	}
	if !filepath.IsAbs(p) && !looksLikeRootAddr(p) {
		p = filepath.Join(c.getCwd(), p)
	}
	abs, err := c.cfg.FS.Resolve(p, forWrite)
	if err != nil {
		return "", errText("PATH", err.Error())
	}
	return abs, ""
}

// looksLikeRootAddr 判 p 是否形如 `<rootid>:<rel>`（冒号在分隔符前）。
func looksLikeRootAddr(p string) bool {
	colon := strings.Index(p, ":")
	if colon <= 0 || colon == 1 {
		return false
	}
	return !strings.ContainsAny(p[:colon], `/\`)
}

// readText 读取文本文件的指定行区间——行号格式 `%6d→%s`。
// startLine 1 起（<=0 → 1）；maxLines <=0 → 2000；maxBytes <=0 → 40000。
func (c *core) readText(filePath string, startLine, maxLines, maxBytes int) string {
	if c.cfg.FS == nil {
		return errText("TOOLPACK_NO_FS", "文件服务未接线")
	}
	abs, etext := c.resolvePath(filePath, false)
	if etext != "" {
		return etext
	}
	info, statErr := os.Stat(abs)
	if statErr != nil {
		return errText("FILE_NOT_FOUND", "文件不存在: "+abs)
	}
	if info.IsDir() {
		return errText("IS_DIRECTORY", "目标是目录，不是文件: "+abs)
	}
	content, readErr := c.cfg.FS.ReadTextAuto(abs)
	if readErr != nil {
		return errText("READ", readErr.Error())
	}
	if startLine <= 0 {
		startLine = 1
	}
	if maxLines <= 0 {
		maxLines = 2000
	}
	if maxBytes <= 0 {
		maxBytes = 40000
	}
	text := strings.ReplaceAll(content, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	total := len(lines)
	if total == 0 {
		return abs + " | 空文件（0 行）"
	}
	if startLine > total {
		return errText("OFFSET", "起始行 "+itoa(startLine)+" 超出文件总行数 "+itoa(total)+"（"+abs+"）")
	}
	end := startLine + maxLines - 1
	if end > total {
		end = total
	}
	var sb strings.Builder
	sb.WriteString(abs + " | 共 " + itoa(total) + " 行 | 显示 " + itoa(startLine) + "–" + itoa(end) + "\n")
	written := 0
	lastShown := startLine - 1
	truncated := false
	for i := startLine; i <= end; i++ {
		row := fmt.Sprintf("%6d→%s\n", i, lines[i-1])
		if written+len(row) > maxBytes {
			truncated = true
			break
		}
		sb.WriteString(row)
		written += len(row)
		lastShown = i
	}
	if truncated || end < total {
		sb.WriteString("…（未显示完：本页截止第 " + itoa(lastShown) + " 行；用 offset=" + itoa(lastShown+1) + " 继续）")
	}
	c.markRead(abs)
	return strings.TrimRight(sb.String(), "\n")
}

// readImageInfo 读取图片文件的元信息（不返回像素；视觉通道由宿主另接）。
func (c *core) readImageInfo(filePath string) string {
	abs, etext := c.resolvePath(filePath, false)
	if etext != "" {
		return etext
	}
	info, err := os.Stat(abs)
	if err != nil {
		return errText("FILE_NOT_FOUND", "图片不存在: "+abs)
	}
	if info.IsDir() {
		return errText("IS_DIRECTORY", "目标是目录: "+abs)
	}
	f, openErr := os.Open(abs)
	if openErr != nil {
		return errText("OPEN", openErr.Error())
	}
	defer f.Close()
	cfg, format, decErr := image.DecodeConfig(f)
	if decErr != nil {
		return abs + " | 非图片或未知格式 | " + itoa(int(info.Size())) + " 字节（" + decErr.Error() + "）"
	}
	return abs + " | 图片 " + format + " | " + itoa(cfg.Width) + "x" + itoa(cfg.Height) +
		" | " + itoa(int(info.Size())) + " 字节 | （图片内容未进文本通道）"
}

// writeFileRaw 写入已解析的绝对路径（自动建父目录）。
func writeFileRaw(abs, content string, appendMode bool) error {
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	if appendMode {
		f, err := os.OpenFile(abs, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return err
		}
		if _, err := f.WriteString(content); err != nil {
			f.Close()
			return err
		}
		return f.Close()
	}
	return os.WriteFile(abs, []byte(content), 0o644)
}

// writeText 写文件——requireRead=true 时先要求本包会话已 Read（Claude Code 语义）。
func (c *core) writeText(filePath, content string, requireRead bool) string {
	abs, etext := c.resolvePath(filePath, true)
	if etext != "" {
		return etext
	}
	if info, err := os.Stat(abs); err == nil && !info.IsDir() && requireRead && !c.wasRead(abs) {
		return errText("NOT_READ", "文件已存在且本会话未 Read 过，拒绝覆盖: "+abs+"（先 Read 再 Write，或改用 Edit）")
	}
	if err := writeFileRaw(abs, content, false); err != nil {
		return errText("WRITE", err.Error())
	}
	c.markRead(abs)
	return "已写入 " + abs + " | " + itoa(len(content)) + " 字符 · " + itoa(countLines(content)) + " 行"
}

// appendText 追加文本。
func (c *core) appendText(filePath, content string) string {
	abs, etext := c.resolvePath(filePath, true)
	if etext != "" {
		return etext
	}
	if err := writeFileRaw(abs, content, true); err != nil {
		return errText("WRITE", err.Error())
	}
	c.markRead(abs)
	return "已追加 " + abs + " | +" + itoa(len(content)) + " 字符"
}

// editPair 是一次字面替换。
type editPair struct{ Old, New string }

// editText 字面替换——requireRead（claude-code 语义）/ replaceAll。
func (c *core) editText(filePath, oldStr, newStr string, replaceAll, requireRead bool) string {
	abs, etext := c.resolvePath(filePath, true)
	if etext != "" {
		return etext
	}
	if requireRead && !c.wasRead(abs) {
		return errText("NOT_READ", "必须先在本次会话里 Read 该文件再 Edit: "+abs)
	}
	if oldStr == "" {
		return errText("BAD_ARGS", "old_string 不能为空")
	}
	if c.cfg.FS == nil {
		return errText("TOOLPACK_NO_FS", "文件服务未接线")
	}
	content, readErr := c.cfg.FS.ReadTextAuto(abs)
	if readErr != nil {
		return errText("READ", readErr.Error())
	}
	count := strings.Count(content, oldStr)
	if count == 0 {
		return errText("NOT_FOUND", "未找到要替换的文本（old_string 与文件内容不匹配）: "+abs)
	}
	if count > 1 && !replaceAll {
		return errText("AMBIGUOUS", "old_string 在文件中出现 "+itoa(count)+" 次——需唯一（加长上下文）或设 replace_all=true")
	}
	replaced := 1
	if replaceAll {
		replaced = count
	}
	updated := strings.Replace(content, oldStr, newStr, replaced)
	if err := os.WriteFile(abs, []byte(updated), 0o644); err != nil {
		return errText("WRITE", err.Error())
	}
	c.markRead(abs)
	return "已编辑 " + abs + " | 替换 " + itoa(replaced) + " 处 · " + lineDelta(content, updated)
}

// editTextMulti 多处编辑（antigravity edit_file）——全部在原文上定位、互不重叠、原子落盘。
func (c *core) editTextMulti(filePath string, pairs []editPair) string {
	abs, etext := c.resolvePath(filePath, true)
	if etext != "" {
		return etext
	}
	if len(pairs) == 0 {
		return errText("BAD_ARGS", "需要 Target/Replacement 或 Edits 列表")
	}
	if c.cfg.FS == nil {
		return errText("TOOLPACK_NO_FS", "文件服务未接线")
	}
	content, readErr := c.cfg.FS.ReadTextAuto(abs)
	if readErr != nil {
		return errText("READ", readErr.Error())
	}
	type span struct {
		start, end int
		newText    string
	}
	spans := make([]span, 0)
	for i, pair := range pairs {
		if pair.Old == "" {
			return errText("BAD_ARGS", "Edits["+itoa(i)+"].Target 不能为空")
		}
		found := false
		offset := 0
		for {
			idx := strings.Index(content[offset:], pair.Old)
			if idx < 0 {
				break
			}
			found = true
			start := offset + idx
			spans = append(spans, span{start: start, end: start + len(pair.Old), newText: pair.New})
			offset = start + len(pair.Old)
		}
		if !found {
			return errText("NOT_FOUND", "Edits["+itoa(i)+"] 的 Target 未在文件中找到: "+abs)
		}
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	for i := 1; i < len(spans); i++ {
		if spans[i].start < spans[i-1].end {
			return errText("OVERLAP", "多个 Edits 的 Target 重叠——请合并为一个编辑或错开范围")
		}
	}
	var sb strings.Builder
	cursor := 0
	for _, sp := range spans {
		sb.WriteString(content[cursor:sp.start])
		sb.WriteString(sp.newText)
		cursor = sp.end
	}
	sb.WriteString(content[cursor:])
	updated := sb.String()
	if err := os.WriteFile(abs, []byte(updated), 0o644); err != nil {
		return errText("WRITE", err.Error())
	}
	c.markRead(abs)
	return "已编辑 " + abs + " | " + itoa(len(spans)) + " 处替换 · " + lineDelta(content, updated)
}

// countLines 文本行数（末行无换行也算一行）。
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

// lineDelta 估算行变化（-N/+M 行）。
func lineDelta(before, after string) string {
	b := strings.Count(before, "\n")
	a := strings.Count(after, "\n")
	if a >= b {
		return "+" + itoa(a-b) + " 行"
	}
	return "-" + itoa(b-a) + " 行"
}

// globMatch 判断相对路径是否匹配 glob 模式（支持 `**` 与 basename 匹配）。
func globMatch(pattern, rel string) bool {
	pattern = strings.ReplaceAll(pattern, `\`, "/")
	rel = strings.ReplaceAll(rel, `\`, "/")
	pattern = strings.TrimPrefix(pattern, "./")
	rel = strings.TrimPrefix(rel, "./")
	if pattern == "" {
		return false
	}
	if !strings.Contains(pattern, "/") {
		matched, err := path.Match(pattern, path.Base(rel))
		return err == nil && matched
	}
	return matchParts(strings.Split(pattern, "/"), strings.Split(rel, "/"))
}

// matchParts 分段递归匹配（`**` 吃掉零或多段）。
func matchParts(pat, rel []string) bool {
	if len(pat) == 0 {
		return len(rel) == 0
	}
	if pat[0] == "**" {
		for i := 0; i <= len(rel); i++ {
			if matchParts(pat[1:], rel[i:]) {
				return true
			}
		}
		return false
	}
	if len(rel) == 0 {
		return false
	}
	ok, err := path.Match(pat[0], rel[0])
	if err != nil || !ok {
		return false
	}
	return matchParts(pat[1:], rel[1:])
}

// globFiles 文件匹配——按 mtime 升序返回路径清单（total 为命中总数，hits 截到 limit）。
func (c *core) globFiles(pattern, dir string, limit int, oldestFirst bool) (hits []string, total int, etext string) {
	if strings.TrimSpace(pattern) == "" {
		return nil, 0, errText("BAD_ARGS", "缺少参数 pattern")
	}
	if limit <= 0 {
		limit = 100
	}
	root := strings.TrimSpace(dir)
	if root == "" {
		root = c.getCwd()
	}
	abs, e2 := c.resolvePath(root, false)
	if e2 != "" {
		return nil, 0, e2
	}
	type item struct {
		path string
		mod  int64
	}
	items := make([]item, 0)
	_ = filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != abs && skipDirs[strings.ToLower(d.Name())] {
				return filepath.SkipDir
			}
			return nil
		}
		rel, relErr := filepath.Rel(abs, p)
		if relErr != nil {
			rel = p
		}
		if globMatch(pattern, rel) {
			var mod int64
			if info, ierr := d.Info(); ierr == nil {
				mod = info.ModTime().UnixNano()
			}
			items = append(items, item{path: p, mod: mod})
		}
		return nil
	})
	sort.Slice(items, func(i, j int) bool {
		if items[i].mod != items[j].mod {
			if oldestFirst {
				return items[i].mod < items[j].mod
			}
			return items[i].mod > items[j].mod
		}
		return items[i].path < items[j].path
	})
	total = len(items)
	for i := 0; i < total && i < limit; i++ {
		hits = append(hits, items[i].path)
	}
	return hits, total, ""
}

// grepOpts 是内容搜索的参数面（Claude Code Grep 超集；其它包按各自 schema 映射进来）。
type grepOpts struct {
	Pattern    string
	Path       string
	Glob       string
	Type       string
	OutputMode string
	Before     int
	After      int
	LineNo     bool
	IgnoreCase bool
	OnlyMatch  bool
	HeadLimit  int
	Offset     int
	Multiline  bool
}

// typeExts 是常见 rg --type 的文件扩展名表。
var typeExts = map[string][]string{
	"go": {".go"}, "py": {".py", ".pyi"}, "js": {".js", ".mjs", ".cjs", ".jsx"},
	"ts": {".ts", ".tsx", ".mts", ".cts"}, "rust": {".rs"}, "rs": {".rs"},
	"java": {".java"}, "c": {".c", ".h"}, "cpp": {".cpp", ".cc", ".hpp", ".h"},
	"cs": {".cs"}, "json": {".json"}, "md": {".md", ".markdown"}, "yaml": {".yaml", ".yml"},
	"html": {".html", ".htm"}, "css": {".css", ".scss"}, "sh": {".sh"}, "ps": {".ps1"},
}

// matchGlobFilter 文件名过滤——支持 `*.{ts,tsx}` 花括号与空格/逗号分隔的多模式。
func matchGlobFilter(filter, name string) bool {
	if strings.TrimSpace(filter) == "" {
		return true
	}
	for _, part := range splitGlobFilter(filter) {
		if strings.Contains(part, "{") && strings.Contains(part, "}") {
			l := strings.Index(part, "{")
			r := strings.LastIndex(part, "}")
			prefix, suffix := part[:l], part[r+1:]
			for _, alt := range strings.Split(part[l+1:r], ",") {
				if ok, err := path.Match(prefix+alt+suffix, name); err == nil && ok {
					return true
				}
			}
			continue
		}
		if ok, err := path.Match(part, name); err == nil && ok {
			return true
		}
	}
	return false
}

// splitGlobFilter 切分过滤串（空白与花括号外的逗号）。
func splitGlobFilter(filter string) []string {
	var out []string
	var cur strings.Builder
	depth := 0
	for _, r := range filter {
		switch r {
		case '{':
			depth++
			cur.WriteRune(r)
		case '}':
			if depth > 0 {
				depth--
			}
			cur.WriteRune(r)
		case ',', ' ', '\t', '\n':
			if r == ',' && depth > 0 {
				cur.WriteRune(r)
				continue
			}
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// grepFiles 内容搜索——按 output_mode 输出。
func (c *core) grepFiles(o grepOpts) string {
	if strings.TrimSpace(o.Pattern) == "" {
		return errText("BAD_ARGS", "缺少参数 pattern")
	}
	root := strings.TrimSpace(o.Path)
	if root == "" {
		root = c.getCwd()
	}
	abs, etext := c.resolvePath(root, false)
	if etext != "" {
		return etext
	}
	expr := o.Pattern
	flags := ""
	if o.IgnoreCase {
		flags += "i"
	}
	if o.Multiline {
		flags += "s"
	}
	if flags != "" {
		expr = "(?" + flags + ")" + expr
	}
	re, reErr := regexp.Compile(expr)
	if reErr != nil {
		return errText("BAD_REGEX", "正则无效: "+reErr.Error())
	}
	if o.OutputMode == "" {
		o.OutputMode = "files_with_matches"
	}
	if o.HeadLimit < 0 {
		o.HeadLimit = 0
	}
	if o.HeadLimit == 0 {
		o.HeadLimit = 250
	}
	files := make([]string, 0)
	info, statErr := os.Stat(abs)
	if statErr != nil {
		return errText("FILE_NOT_FOUND", "路径不存在: "+abs)
	}
	if info.IsDir() {
		_ = filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if p != abs && skipDirs[strings.ToLower(d.Name())] {
					return filepath.SkipDir
				}
				return nil
			}
			if !matchGlobFilter(o.Glob, d.Name()) {
				return nil
			}
			if o.Type != "" {
				matched := false
				for _, ext := range typeExts[strings.ToLower(o.Type)] {
					if strings.EqualFold(filepath.Ext(d.Name()), ext) {
						matched = true
						break
					}
				}
				if !matched {
					return nil
				}
			}
			files = append(files, p)
			return nil
		})
	} else {
		files = append(files, abs)
	}
	sort.Strings(files)
	type fileResult struct {
		path   string
		count  int
		blocks []string
	}
	results := make([]fileResult, 0)
	totalMatches := 0
	for _, file := range files {
		raw, readErr := os.ReadFile(file)
		if readErr != nil || len(raw) > 4*1024*1024 {
			continue
		}
		probe := raw
		if len(probe) > 8192 {
			probe = probe[:8192]
		}
		if strings.IndexByte(string(probe), 0) >= 0 {
			continue
		}
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		fr := fileResult{path: file}
		if o.Multiline {
			locs := re.FindAllStringIndex(text, -1)
			if len(locs) == 0 {
				continue
			}
			fr.count = len(locs)
			totalMatches += len(locs)
			for _, loc := range locs {
				lineNo := strings.Count(text[:loc[0]], "\n") + 1
				fr.blocks = append(fr.blocks, file+":"+itoa(lineNo)+": "+firstLine(text[loc[0]:loc[1]]))
				if len(fr.blocks) >= 50 {
					break
				}
			}
			results = append(results, fr)
			continue
		}
		lines := strings.Split(text, "\n")
		lineHits := make([]int, 0)
		for idx, ln := range lines {
			if re.MatchString(ln) {
				lineHits = append(lineHits, idx)
			}
		}
		if len(lineHits) == 0 {
			continue
		}
		fr.count = len(lineHits)
		totalMatches += len(lineHits)
		if o.OutputMode == "content" {
			shown := make(map[int]bool)
			order := make([]int, 0)
			for _, idx := range lineHits {
				lo, hi := idx-o.Before, idx+o.After
				if lo < 0 {
					lo = 0
				}
				if hi >= len(lines) {
					hi = len(lines) - 1
				}
				for j := lo; j <= hi; j++ {
					if !shown[j] {
						shown[j] = true
						order = append(order, j)
					}
				}
				if len(order) >= o.HeadLimit*4 {
					break
				}
			}
			sort.Ints(order)
			for _, j := range order {
				content := lines[j]
				if o.OnlyMatch {
					content = re.FindString(content)
				}
				if o.LineNo {
					fr.blocks = append(fr.blocks, file+":"+itoa(j+1)+": "+content)
				} else {
					fr.blocks = append(fr.blocks, file+": "+content)
				}
				if len(fr.blocks) >= 200 {
					break
				}
			}
		}
		results = append(results, fr)
	}
	switch o.OutputMode {
	case "count":
		entries := make([]string, 0, len(results))
		for _, fr := range results {
			entries = append(entries, fr.path+":"+itoa(fr.count))
		}
		entries = applyWindow(entries, o.Offset, o.HeadLimit)
		return strings.Join(entries, "\n") + "\n共 " + itoa(len(results)) + " 个文件 / " + itoa(totalMatches) + " 处匹配"
	case "content":
		entries := make([]string, 0)
		for _, fr := range results {
			entries = append(entries, fr.blocks...)
		}
		totalLines := len(entries)
		entries = applyWindow(entries, o.Offset, o.HeadLimit)
		out := strings.Join(entries, "\n")
		if totalLines == 0 {
			out = "无匹配"
		}
		return out + "\n共匹配 " + itoa(totalMatches) + " 处 / 输出 " + itoa(len(entries)) + " 行"
	default:
		entries := make([]string, 0, len(results))
		for _, fr := range results {
			entries = append(entries, fr.path)
		}
		entries = applyWindow(entries, o.Offset, o.HeadLimit)
		if len(entries) == 0 {
			return "无匹配"
		}
		return strings.Join(entries, "\n") + "\n共 " + itoa(len(results)) + " 个文件匹配 / " + itoa(totalMatches) + " 处"
	}
}

// applyWindow 对输出条目施加 offset + head_limit。
func applyWindow(entries []string, offset, limit int) []string {
	if offset < 0 {
		offset = 0
	}
	if offset >= len(entries) {
		return []string{}
	}
	entries = entries[offset:]
	if limit > 0 && len(entries) > limit {
		entries = entries[:limit]
	}
	return entries
}

// firstLine 取文本第一行（截到 200 字符）。
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

// grepOptsFromArgs 从 claude-code / workbuddy 形态的参数解析 grepOpts。
func grepOptsFromArgs(a argsObj) grepOpts {
	o := grepOpts{
		Pattern:    a.str("pattern"),
		Path:       a.str("path"),
		Glob:       a.str("glob"),
		Type:       a.str("type"),
		OutputMode: a.str("output_mode"),
		Before:     a.intv("-B", 0),
		After:      a.intv("-A", 0),
		HeadLimit:  a.intv("head_limit", 0),
		Offset:     a.intv("offset", 0),
		LineNo:     true,
	}
	if c, ok := a.num("context"); ok {
		o.Before, o.After = int(c), int(c)
	}
	if c, ok := a.num("-C"); ok {
		o.Before, o.After = int(c), int(c)
	}
	if v, ok := a.boolv("-n"); ok {
		o.LineNo = v
	}
	if v, ok := a.boolv("-i"); ok {
		o.IgnoreCase = v
	}
	if v, ok := a.boolv("-o"); ok {
		o.OnlyMatch = v
	}
	if v, ok := a.boolv("multiline"); ok {
		o.Multiline = v
	}
	return o
}
