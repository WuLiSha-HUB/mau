package llm

import (
	"bufio"
	"encoding/json"
	"io"
	"strings"
	"sync/atomic"
	"time"
)

// EventKind 是流式事件类别——与 C# LlmStreamKind 一一对应。
type EventKind int

// 事件类别常量。
const (
	// EventReasoning 思考增量
	EventReasoning EventKind = iota
	// EventText 回复增量
	EventText
	// EventToolCallsStart 工具决策流首帧（每个请求一次）
	EventToolCallsStart
	// EventToolCalls 工具调用完整列表（流末一次）
	EventToolCalls
	// EventUsage token 统计（每请求一次）
	EventUsage
	// EventFinish finish_reason（流末一次）
	EventFinish
	// EventDone 正常结束
	EventDone
	// EventRetrying 传输层重试开始
	EventRetrying
	// EventRetryResume 退避结束、重发开始
	EventRetryResume
	// EventFailover 端点切换
	EventFailover
	// EventError 错误（ERR| 前缀）
	EventError
	// EventToolCallsDelta 工具决策流增量（tool_calls arguments 分片——每帧一条）
	//
	// 作用：① 静默监控的有效输出判据（长 arguments 流也能不断 touch）；② 会话层 toolcallsse live 投影数据源。
	EventToolCallsDelta
)

// Event 是一条流式事件。
type Event struct {
	// Kind 事件类别
	Kind EventKind
	// Text 载荷（错误原文 / 增量文本 / usage JSON / finish_reason）
	Text string
}

// SSEStats 是流读层的观测计数（含心跳注释行与原始字节）——供静默取消时的现场诊断读。
//
// 判据（streamIdleGuard 取消时读 Snapshot）：
//   - bytes == 0            → 上游一个字节都没发（真静默）
//   - comments > 0          → 收到的是 `:` 心跳注释行（不在有效事件白名单里）
//   - lastAgo ≈ 窗口+复核窗 → 静默窗内没有收到任何字节
type SSEStats struct {
	bytes    atomic.Int64
	lines    atomic.Int64
	comments atomic.Int64
	lastNano atomic.Int64
}

// Snapshot 读快照：字节数 / 行数 / 注释行数 / 距最后一次字节的时长（从未收到 = -1）。
func (s *SSEStats) Snapshot() (bytes, lines, comments int64, lastAgo time.Duration) {
	bytes = s.bytes.Load()
	lines = s.lines.Load()
	comments = s.comments.Load()
	last := s.lastNano.Load()
	if last == 0 {
		return bytes, lines, comments, -1
	}
	return bytes, lines, comments, time.Since(time.Unix(0, last))
}

// observeLine 记一行原始读入（注释行单独计数）。
func (s *SSEStats) observeLine(line string, comment bool) {
	if s == nil {
		return
	}
	s.bytes.Add(int64(len(line)))
	s.lines.Add(1)
	if comment {
		s.comments.Add(1)
	}
	s.lastNano.Store(time.Now().UnixNano())
}

// TranslateSSE 逐帧翻译 SSE 流——同 TranslateSSEStats，不记读层计数。
func TranslateSSE(r io.Reader, emit func(Event)) {
	translateSSE(r, emit, nil)
}

// TranslateSSEStats 同 TranslateSSE，同时把读层计数（字节 / 行 / 注释心跳 / 最后字节时刻）记入 stats。
func TranslateSSEStats(r io.Reader, emit func(Event), stats *SSEStats) {
	translateSSE(r, emit, stats)
}

// translateSSE 逐帧翻译 SSE 流——增量事件按到达序回调（流式语义，不缓存整段）。
//
// 语义与 C# TranslateSse 逐条对齐：
//   - [DONE] 为唯一可信终止（忽略余帧）
//   - usage 与 finish_reason 每帧尝试、流末各产一次（双发供应商以最后一份为准）
//   - 帧内产出序 Reasoning → Text；首个 tool_calls 增量帧产一次 ToolCallsStart
//   - 未以 [DONE] 结束 → STREAM_CLOSED 错误事件，且不再产 Finish/Usage/ToolCalls
//   - 正常结束：Finish（若有）→ Usage（若有）→ ToolCalls（若有）→ Done
func translateSSE(r io.Reader, emit func(Event), stats *SSEStats) {
	drain := newSSEDrainer(r, stats)
	done := false
	lastFinishReason := ""
	lastUsage := ""
	agg := newToolCallAggregator()
	for {
		data, ok := drain.next()
		if !ok {
			break
		}
		if data == "[DONE]" {
			done = true
			break
		}
		usageJSON := ""
		if parseUsage(data, &usageJSON) && usageJSON != "" {
			lastUsage = usageJSON
		}
		finishReason, hasFinish := parseFinishReason(data)
		if hasFinish && finishReason != "" {
			lastFinishReason = finishReason
		}
		text, reasoning, parsed := parseDelta(data)
		if parsed {
			if reasoning != "" {
				emit(Event{Kind: EventReasoning, Text: reasoning})
			}
			if text != "" {
				emit(Event{Kind: EventText, Text: text})
			}
			before := agg.count()
			deltas := agg.accumulate(data)
			if agg.count() > before {
				emit(Event{Kind: EventToolCallsStart, Text: ""})
			}
			if len(deltas) > 0 {
				emit(Event{Kind: EventToolCallsDelta, Text: encodeToolCallDeltas(deltas)})
			}
		}
	}
	if !done {
		if drain.readErr != nil {
			logAt(2, "SSE 流未以 [DONE] 结束（读错误: "+drain.readErr.Error()+"）")
		}
		emit(Event{Kind: EventError, Text: "ERR|STREAM_CLOSED|SSE 流未以 [DONE] 结束"})
		return
	}
	if lastFinishReason != "" {
		emit(Event{Kind: EventFinish, Text: lastFinishReason})
	}
	if lastUsage != "" {
		emit(Event{Kind: EventUsage, Text: lastUsage})
	}
	if calls := agg.build(); calls != "" {
		emit(Event{Kind: EventToolCalls, Text: calls})
	}
	emit(Event{Kind: EventDone, Text: ""})
}

// sseDrainer 是 SSE 行解析器——空行分隔帧、多行 data 以 "\n" 拼接、注释行忽略。
type sseDrainer struct {
	reader *bufio.Reader
	done   bool
	// readErr 底层读错误（EOF 除外）——流未以 [DONE] 结束时给出中断原因
	readErr error
	// stats 读层观测计数（可 nil）——每读一行（含注释）记一次
	stats *SSEStats
}

// newSSEDrainer 建立解析器（64 KiB 单行上限——工具参数分片可能较长）。
func newSSEDrainer(r io.Reader, stats *SSEStats) *sseDrainer {
	return &sseDrainer{reader: bufio.NewReaderSize(r, 64*1024), stats: stats}
}

// next 取下一帧 data 载荷——ok=false 表示流结束。
func (d *sseDrainer) next() (string, bool) {
	if d.done {
		return "", false
	}
	var data strings.Builder
	hasData := false
	for {
		line, err := d.reader.ReadString('\n')
		if len(line) > 0 {
			d.stats.observeLine(line, strings.HasPrefix(strings.TrimRight(line, "\r\n"), ":"))
		}
		if err != nil {
			d.done = true
			if err != io.EOF {
				d.readErr = err
			}
			if line == "" {
				if hasData {
					return data.String(), true
				}
				return "", false
			}
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			if hasData {
				return data.String(), true
			}
			if d.done {
				return "", false
			}
			continue
		}
		// 注释行（心跳）——忽略
		if strings.HasPrefix(line, ":") {
			continue
		}
		if strings.HasPrefix(line, "data:") {
			value := strings.TrimPrefix(line, "data:")
			value = strings.TrimPrefix(value, " ")
			if hasData {
				data.WriteString("\n")
			}
			data.WriteString(value)
			hasData = true
		}
		if d.done {
			if hasData {
				return data.String(), true
			}
			return "", false
		}
	}
}

// parseDelta 解析增量——choices[0].delta.content / reasoning_content。
//
// 畸形帧返回 false（跳过不产事件）；choices 空数组返回 false（usage-only 尾帧）。
func parseDelta(data string) (string, string, bool) {
	if data == "" {
		return "", "", false
	}
	var root struct {
		Choices []struct {
			Delta struct {
				Content          *string `json:"content"`
				ReasoningContent *string `json:"reasoning_content"`
			} `json:"delta"`
		} `json:"choices"`
	}
	if err := json.Unmarshal([]byte(data), &root); err != nil {
		return "", "", false
	}
	if len(root.Choices) == 0 {
		return "", "", false
	}
	text := ""
	reasoning := ""
	if root.Choices[0].Delta.Content != nil {
		text = *root.Choices[0].Delta.Content
	}
	if root.Choices[0].Delta.ReasoningContent != nil {
		reasoning = *root.Choices[0].Delta.ReasoningContent
	}
	return text, reasoning, true
}

// parseFinishReason 解析 finish_reason（早退：帧内无该字段直接跳过）。
func parseFinishReason(data string) (string, bool) {
	if data == "" || !strings.Contains(data, `"finish_reason"`) {
		return "", false
	}
	var root struct {
		Choices []struct {
			FinishReason *string `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := json.Unmarshal([]byte(data), &root); err != nil {
		return "", false
	}
	if len(root.Choices) == 0 || root.Choices[0].FinishReason == nil {
		return "", false
	}
	value := *root.Choices[0].FinishReason
	if value == "" {
		return "", false
	}
	return value, true
}

// parseUsage 解析 usage——prompt / completion / cacheHit 双格式兼容，全零不产事件。
func parseUsage(data string, out *string) bool {
	if data == "" || !strings.Contains(data, `"usage"`) {
		return false
	}
	var root struct {
		Usage *struct {
			PromptTokens        *int64 `json:"prompt_tokens"`
			CompletionTokens    *int64 `json:"completion_tokens"`
			PromptCacheHitToken *int64 `json:"prompt_cache_hit_tokens"`
			PromptTokensDetail  *struct {
				CachedTokens *int64 `json:"cached_tokens"`
			} `json:"prompt_tokens_details"`
		} `json:"usage"`
	}
	if err := json.Unmarshal([]byte(data), &root); err != nil || root.Usage == nil {
		return false
	}
	var prompt, completion, cacheHit int64
	if root.Usage.PromptTokens != nil {
		prompt = *root.Usage.PromptTokens
	}
	if root.Usage.CompletionTokens != nil {
		completion = *root.Usage.CompletionTokens
	}
	if root.Usage.PromptCacheHitToken != nil {
		cacheHit = *root.Usage.PromptCacheHitToken
	} else if root.Usage.PromptTokensDetail != nil && root.Usage.PromptTokensDetail.CachedTokens != nil {
		cacheHit = *root.Usage.PromptTokensDetail.CachedTokens
	}
	if prompt == 0 && completion == 0 && cacheHit == 0 {
		return false
	}
	*out = `{"prompt":` + itoa64(prompt) + `,"completion":` + itoa64(completion) + `,"cacheHit":` + itoa64(cacheHit) + `}`
	return true
}

// toolCallAggregator 按 index 聚合 tool_calls 增量（id/name 仅首帧；arguments 累积拼接）。
type toolCallAggregator struct {
	ids   map[int]string
	names map[int]string
	args  map[int]*strings.Builder
	order []int
}

// newToolCallAggregator 建立空聚合器。
func newToolCallAggregator() *toolCallAggregator {
	return &toolCallAggregator{
		ids:   map[int]string{},
		names: map[int]string{},
		args:  map[int]*strings.Builder{},
		order: make([]int, 0, 4),
	}
}

// count 聚合条目数。
func (a *toolCallAggregator) count() int { return len(a.order) }

// toolCallDelta 单帧 tool_calls 增量——index + name（首帧有）+ arguments 分片（EventToolCallsDelta 的载荷元素）。
type toolCallDelta struct {
	// Index tool_calls 数组下标
	Index int
	// Name 函数名（仅首帧非空）
	Name string
	// Arguments 参数分片
	Arguments string
}

// accumulate 吸收一帧的 tool_calls 增量（畸形帧跳过）；返回本帧增量（供 EventToolCallsDelta 下发）。
func (a *toolCallAggregator) accumulate(data string) []toolCallDelta {
	var root struct {
		Choices []struct {
			Delta struct {
				ToolCalls []struct {
					Index    *int   `json:"index"`
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"delta"`
		} `json:"choices"`
	}
	if err := json.Unmarshal([]byte(data), &root); err != nil {
		logAt(2, "SSE 畸形帧跳过: "+err.Error())
		return nil
	}
	if len(root.Choices) == 0 {
		return nil
	}
	var deltas []toolCallDelta
	for _, call := range root.Choices[0].Delta.ToolCalls {
		if call.Index == nil {
			continue
		}
		index := *call.Index
		builder, exists := a.args[index]
		if !exists {
			builder = &strings.Builder{}
			a.args[index] = builder
			a.ids[index] = ""
			a.names[index] = ""
			a.order = append(a.order, index)
		}
		if a.ids[index] == "" && call.ID != "" {
			a.ids[index] = call.ID
		}
		if a.names[index] == "" && call.Function.Name != "" {
			a.names[index] = call.Function.Name
		}
		if call.Function.Arguments != "" {
			builder.WriteString(call.Function.Arguments)
		}
		deltas = append(deltas, toolCallDelta{Index: index, Name: call.Function.Name, Arguments: call.Function.Arguments})
	}
	return deltas
}

// encodeToolCallDeltas tool_calls 增量数组 → JSON 文本（EventToolCallsDelta 载荷）。
func encodeToolCallDeltas(deltas []toolCallDelta) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, d := range deltas {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`{"index":`)
		b.WriteString(itoa(d.Index))
		b.WriteString(`,"name":`)
		b.WriteString(JSONString(d.Name))
		b.WriteString(`,"arguments":`)
		b.WriteString(JSONString(d.Arguments))
		b.WriteByte('}')
	}
	b.WriteByte(']')
	return b.String()
}

// build 聚合结果 → tool_calls JSON 数组（arguments 空串补 "{}"）。
func (a *toolCallAggregator) build() string {
	if len(a.order) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("[")
	for i, index := range a.order {
		if i > 0 {
			b.WriteByte(',')
		}
		argsText := a.args[index].String()
		if argsText == "" {
			argsText = "{}"
		}
		b.WriteString(`{"id":`)
		b.WriteString(JSONString(a.ids[index]))
		b.WriteString(`,"type":"function","function":{"name":`)
		b.WriteString(JSONString(a.names[index]))
		b.WriteString(`,"arguments":`)
		b.WriteString(JSONString(argsText))
		b.WriteString("}}")
	}
	b.WriteString("]")
	return b.String()
}

// itoa64 长整数转字符串。
func itoa64(v int64) string {
	if v == 0 {
		return "0"
	}
	negative := v < 0
	if negative {
		v = -v
	}
	var digits [20]byte
	pos := len(digits)
	for v > 0 {
		pos--
		digits[pos] = byte('0' + v%10)
		v /= 10
	}
	if negative {
		pos--
		digits[pos] = '-'
	}
	return string(digits[pos:])
}
