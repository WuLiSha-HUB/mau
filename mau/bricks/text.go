package bricks

import (
	"strconv"
	"strings"

	"cathome5/mau/fs"
)

// badParse 是参数 JSON 解析失败的统一文案（与 C# 逐字一致）。
const badParse = "ERR|BAD_ARGS|工具参数 JSON 解析失败（LLM 生成参数可能被截断——超长内容请分段写入）"

// TextRead 复现 text-read——自动编码读取，20K 截断。
func TextRead(svc *fs.Service, argsJSON string) (string, bool) {
	if bad := Validate(argsJSON, "path", "path", "", ""); bad != "" {
		return bad, false
	}
	path := Get(argsJSON, "path")
	if path == ParseFail {
		return badParse, false
	}
	if path == "" {
		return "ERR|BAD_ARGS|缺少参数 path", false
	}
	content, err := svc.ReadTextAuto(path)
	if err != nil {
		return fs.ErrText(err), false
	}
	lines := countTextLines(content)
	return MetaHead("text-read", true, path, lines) + "\n" + path + " | " + strconv.Itoa(lines) + " 行" + "\n" + trimResult(content, 20000), true
}

// TextWrite 复现 text-write——自动编码覆写。
func TextWrite(svc *fs.Service, argsJSON string) (string, bool) {
	if bad := Validate(argsJSON, "path content", "path content", "", ""); bad != "" {
		return bad, false
	}
	path := Get(argsJSON, "path")
	content := Get(argsJSON, "content")
	if path == ParseFail || content == ParseFail {
		return badParse, false
	}
	if path == "" {
		return "ERR|BAD_ARGS|缺少参数 path", false
	}
	style, err := svc.WriteTextAuto(path, content)
	if err != nil {
		return fs.ErrText(err), false
	}
	lines := countLines(content)
	return MetaHead("text-write", true, path, lines) + "\n" + path + " | 已覆写 · " + strconv.Itoa(lines) + " 行 · " + style, true
}

// TextAppend 复现 text-append——自动编码追加。
func TextAppend(svc *fs.Service, argsJSON string) (string, bool) {
	if bad := Validate(argsJSON, "path content", "path content", "", ""); bad != "" {
		return bad, false
	}
	path := Get(argsJSON, "path")
	content := Get(argsJSON, "content")
	if path == ParseFail || content == ParseFail {
		return badParse, false
	}
	if path == "" {
		return "ERR|BAD_ARGS|缺少参数 path", false
	}
	style, err := svc.AppendTextAuto(path, content)
	if err != nil {
		return fs.ErrText(err), false
	}
	lines := countLines(content)
	return MetaHead("text-append", true, path, lines) + "\n" + path + " | 已追加 · " + strconv.Itoa(lines) + " 行 · " + style, true
}

// TextReadLines 复现 text-read_lines——行号区间读取（1 起，end=0 至文件尾）。
func TextReadLines(svc *fs.Service, argsJSON string) (string, bool) {
	if bad := Validate(argsJSON, "path start end", "path", "", ""); bad != "" {
		return bad, false
	}
	path := Get(argsJSON, "path")
	if path == ParseFail {
		return badParse, false
	}
	if path == "" {
		return "ERR|BAD_ARGS|缺少参数 path", false
	}
	start, end := 1, 0
	startRaw := Get(argsJSON, "start")
	endRaw := Get(argsJSON, "end")
	if startRaw != "" {
		n, err := strconv.Atoi(startRaw)
		if err != nil {
			return "ERR|BAD_ARGS|参数 start 非整数: " + startRaw, false
		}
		start = n
	}
	if endRaw != "" {
		n, err := strconv.Atoi(endRaw)
		if err != nil {
			return "ERR|BAD_ARGS|参数 end 非整数: " + endRaw, false
		}
		end = n
	}
	if start < 1 {
		return "ERR|BAD_ARGS|参数 start 必须 ≥1", false
	}
	body, err := svc.ReadLinesAuto(path, start, end)
	if err != nil {
		return fs.ErrText(err), false
	}
	lines := countLines(body)
	body = trimResultRange(body, 20000, start, "缩小 start/end 区间续读")
	return MetaHead("text-read_lines", true, path, lines) + "\n" + path + " | " + strconv.Itoa(lines) + " 行" + "\n" + body, true
}

// TextReadBetween 复现 text-read_between——锚点区间读取（str1 空 = 文件头 / str2 空 = 文件尾）。
func TextReadBetween(svc *fs.Service, argsJSON string) (string, bool) {
	if bad := Validate(argsJSON, "path str1 str2", "path", "", ""); bad != "" {
		return bad, false
	}
	path := Get(argsJSON, "path")
	if path == ParseFail {
		return badParse, false
	}
	if path == "" {
		return "ERR|BAD_ARGS|缺少参数 path", false
	}
	str1 := Get(argsJSON, "str1")
	str2 := Get(argsJSON, "str2")
	if str1 == ParseFail || str2 == ParseFail {
		return badParse, false
	}
	unified, err := svc.ReadTextFull(path)
	if err != nil {
		return fs.ErrText(err), false
	}
	a1 := strings.ReplaceAll(str1, "\r\n", "\n")
	a2 := strings.ReplaceAll(str2, "\r\n", "\n")
	start := 0
	if a1 != "" {
		idx := findOccurrences(unified, a1)
		if len(idx) == 0 {
			return "ERR|ANCHOR_NOT_FOUND|起始锚点未找到: " + a1 + escapeHint(a1), false
		}
		if len(idx) > 1 {
			return "ERR|ANCHOR_AMBIGUOUS|起始锚点多次出现: " + a1, false
		}
		start = idx[0] + len([]rune(a1))
	}
	end := len([]rune(unified))
	if a2 != "" {
		idx := findOccurrences(unified, a2)
		if len(idx) == 0 {
			return "ERR|ANCHOR_NOT_FOUND|结束锚点未找到: " + a2 + escapeHint(a2), false
		}
		if len(idx) > 1 {
			return "ERR|ANCHOR_AMBIGUOUS|结束锚点多次出现: " + a2, false
		}
		end = idx[0]
	}
	if end < start {
		return "ERR|ANCHOR_ORDER|结束锚点位于起始锚点之前", false
	}
	runeAll := []rune(unified)
	firstLine := 1
	for i := 0; i < start; i++ {
		if runeAll[i] == '\n' {
			firstLine++
		}
	}
	body := string(runeAll[start:end])
	lines := countTextLines(body)
	body = trimResultRange(body, 20000, firstLine, "缩窄锚点区间续读")
	return MetaHead("text-read_between", true, path, lines) + "\n" + path + " | " + strconv.Itoa(lines) + " 行" + "\n" + body, true
}

// countLines 行数——换行符数 + 1（旧口径：空串 1 行——text-write / text-append / text-read_lines 用）。
func countLines(text string) int {
	return strings.Count(text, "\n") + 1
}

// countTextLines 实际行数——以换行结尾不额外算空行（A476 · text-read / text-read_between 同口径）。
func countTextLines(text string) int {
	if text == "" {
		return 0
	}
	lines := strings.Count(text, "\n")
	if !strings.HasSuffix(text, "\n") {
		lines++
	}
	return lines
}

// trimResult 超长截断——保留头部 + 截断提示（含截断所在行号——A471 上下文防爆）。
func trimResult(text string, max int) string {
	r := []rune(text)
	if len(r) <= max {
		return text
	}
	head := string(r[:max])
	nl := strings.Count(head, "\n")
	note := "截断于 line 1"
	if nl > 0 {
		note = "已完整读取 line 1-" + strconv.Itoa(nl) + "，截断于 line " + strconv.Itoa(nl+1)
	}
	return head + "\n…[截断: 共 " + strconv.Itoa(len(r)) + " 字符，仅保留前 " + strconv.Itoa(max) + " 字符——" + note + "；续读用 text-read_lines]"
}

// trimResultRange 超长截断（带首行基准）——text-read_lines / text-read_between 共用（A471）。
func trimResultRange(text string, max, firstLine int, tail string) string {
	r := []rune(text)
	if len(r) <= max {
		return text
	}
	head := string(r[:max])
	nl := strings.Count(head, "\n")
	note := "截断于 line " + strconv.Itoa(firstLine)
	if nl > 0 {
		note = "已完整读取 line " + strconv.Itoa(firstLine) + "-" + strconv.Itoa(firstLine+nl-1) + "，截断于 line " + strconv.Itoa(firstLine+nl)
	}
	return head + "\n…[截断: 共 " + strconv.Itoa(len(r)) + " 字符，仅保留前 " + strconv.Itoa(max) + " 字符——" + note + "；" + tail + "]"
}

// findOccurrences 非重叠精确子串匹配——返回 rune 起始索引。
func findOccurrences(text, target string) []int {
	var out []int
	if target == "" {
		return out
	}
	hay := []rune(text)
	needle := []rune(target)
	for i := 0; i+len(needle) <= len(hay); {
		match := true
		for j := range needle {
			if hay[i+j] != needle[j] {
				match = false
				break
			}
		}
		if match {
			out = append(out, i)
			i += len(needle)
			continue
		}
		i++
	}
	return out
}

// escapeHint 锚点含转义字符时的报错引导后缀。
func escapeHint(s string) string {
	if strings.ContainsAny(s, "\\\"") {
		return "｜提示：锚点按标准 JSON 语义——字面反斜杠写成两个反斜杠、字面引号写成反斜杠加引号；锚点取 text-read 的原文行。"
	}
	return ""
}
