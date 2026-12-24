package session

import (
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"
)

// toolCallsLiveTailRunes toolcallsse 实时上下文里每条工具调用保留的 arguments 尾巴长度（rune）。
//
// 全量 arguments 可到数百 KB（判例 2026-12-24：上工-11 每 attempt 750 KB / 60 s）、live 帧 250 ms 一推——
// 只送「总字符数 + 尾巴」，不送全量（否则每帧数百 KB 压给前端）。
const toolCallsLiveTailRunes = 2000

// toolCallLiveEntry 单条工具调用的实时累积（name / arguments 总字符数 / 尾巴）。
type toolCallLiveEntry struct {
	// name 工具名（首帧给出）
	name string
	// chars arguments 累计字符数（rune）
	chars int
	// tail arguments 尾部窗口（≤ toolCallsLiveTailRunes）
	tail []rune
}

// toolCallsLive 工具决策流实时累积器——按 index 聚合 arguments 分片（live toolcallsse 数据源）。
type toolCallsLive struct {
	// order 首见顺序（index）
	order []int
	// entries index → 累积条目
	entries map[int]*toolCallLiveEntry
}

// newToolCallsLive 建立空累积器。
func newToolCallsLive() *toolCallsLive {
	return &toolCallsLive{entries: map[int]*toolCallLiveEntry{}}
}

// apply 吸收一条 StreamToolCallsDelta 载荷（JSON 数组：[{index,name,arguments}]）；返回是否有变化。
func (l *toolCallsLive) apply(payload string) bool {
	var deltas []struct {
		Index     *int   `json:"index"`
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	}
	if err := json.Unmarshal([]byte(payload), &deltas); err != nil {
		return false
	}
	changed := false
	for _, d := range deltas {
		if d.Index == nil {
			continue
		}
		index := *d.Index
		entry, ok := l.entries[index]
		if !ok {
			entry = &toolCallLiveEntry{}
			l.entries[index] = entry
			l.order = append(l.order, index)
		}
		if entry.name == "" && d.Name != "" {
			entry.name = d.Name
		}
		if d.Arguments != "" {
			entry.chars += utf8.RuneCountInString(d.Arguments)
			entry.tail = append(entry.tail, []rune(d.Arguments)...)
			if len(entry.tail) > toolCallsLiveTailRunes {
				entry.tail = append([]rune(nil), entry.tail[len(entry.tail)-toolCallsLiveTailRunes:]...)
			}
		}
		changed = true
	}
	return changed
}

// contextJSON 对外 live 上下文——{"calls":[{"name":…,"chars":N,"tail":"…"}]}（前端 blocks/toolcalls-sse.js 消费）。
func (l *toolCallsLive) contextJSON() string {
	var b strings.Builder
	b.WriteString(`{"calls":[`)
	for i, index := range l.order {
		if i > 0 {
			b.WriteByte(',')
		}
		entry := l.entries[index]
		b.WriteString(`{"name":`)
		b.WriteString(jsonStr(entry.name))
		b.WriteString(`,"chars":`)
		b.WriteString(strconv.Itoa(entry.chars))
		b.WriteString(`,"tail":`)
		b.WriteString(jsonStr(string(entry.tail)))
		b.WriteByte('}')
	}
	b.WriteString(`]}`)
	return b.String()
}
