package session

import (
	"encoding/json"
	"strings"
	"testing"
)

// toolCallsLiveEnvelope 解析 live 帧 → live 段结构。
type toolCallsLiveEnvelope struct {
	Live struct {
		Type    string `json:"type"`
		Context string `json:"context"`
	} `json:"live"`
}

// parseToolCallsLiveContext 解析 toolcallsse 的 context JSON。
func parseToolCallsLiveContext(t *testing.T, context string) []struct {
	Name  string `json:"name"`
	Chars int    `json:"chars"`
	Tail  string `json:"tail"`
} {
	t.Helper()
	var parsed struct {
		Calls []struct {
			Name  string `json:"name"`
			Chars int    `json:"chars"`
			Tail  string `json:"tail"`
		} `json:"calls"`
	}
	if err := json.Unmarshal([]byte(context), &parsed); err != nil {
		t.Fatalf("toolcallsse context 不是合法 JSON: %v（%s）", err, context)
	}
	return parsed.Calls
}

// TestConsumeStreamEventToolCallsLive 工具决策流增量 → live toolcallsse（name / 总字符数 / 尾巴累计）。
func TestConsumeStreamEventToolCallsLive(t *testing.T) {
	sess, _ := newRoundTestSession(t)
	sess.AttachView()
	sess.consumeStreamEvent(StreamEvent{Kind: StreamToolCallsStart})
	if frame := sess.TakeViewFrameJSON(); frame != "" {
		// StreamToolCallsStart 只推进相位（工具决策流），不产 live
		if strings.Contains(frame, `"live":{"type":"toolcallsse"`) {
			t.Fatalf("首帧（无增量）不应产 toolcallsse: %s", frame)
		}
	}
	sess.consumeStreamEvent(StreamEvent{Kind: StreamToolCallsDelta, Text: `[{"index":0,"name":"text-write","arguments":"abc"}]`})
	frame := sess.TakeViewFrameJSON()
	if !strings.Contains(frame, `"type":"toolcallsse"`) {
		t.Fatalf("工具决策增量应投影 toolcallsse: %s", frame)
	}
	var env toolCallsLiveEnvelope
	if err := json.Unmarshal([]byte(frame), &env); err != nil {
		t.Fatalf("帧解析失败: %v", err)
	}
	calls := parseToolCallsLiveContext(t, env.Live.Context)
	if len(calls) != 1 || calls[0].Name != "text-write" || calls[0].Chars != 3 || calls[0].Tail != "abc" {
		t.Fatalf("首条增量投影不符: %+v", calls)
	}
	// 续帧——name 空（首帧才有），arguments 拼接
	sess.consumeStreamEvent(StreamEvent{Kind: StreamToolCallsDelta, Text: `[{"index":0,"name":"","arguments":"def"}]`})
	frame = sess.TakeViewFrameJSON()
	if err := json.Unmarshal([]byte(frame), &env); err != nil {
		t.Fatalf("帧解析失败: %v", err)
	}
	calls = parseToolCallsLiveContext(t, env.Live.Context)
	if calls[0].Name != "text-write" || calls[0].Chars != 6 || calls[0].Tail != "abcdef" {
		t.Fatalf("续帧累计不符: %+v", calls)
	}
}

// TestToolCallsLiveTailCapped 尾巴窗口封顶——总字符数照累计，tail 只留末 toolCallsLiveTailRunes 个字符。
func TestToolCallsLiveTailCapped(t *testing.T) {
	live := newToolCallsLive()
	total := toolCallsLiveTailRunes + 321
	remaining := total
	for remaining > 0 {
		n := 100
		if n > remaining {
			n = remaining
		}
		live.apply(`[{"index":0,"name":"text-write","arguments":"` + strings.Repeat("字", n) + `"}]`)
		remaining -= n
	}
	context := live.contextJSON()
	calls := parseToolCallsLiveContext(t, context)
	if len(calls) != 1 {
		t.Fatalf("调用条数不符: %d", len(calls))
	}
	if calls[0].Chars != total {
		t.Fatalf("总字符数应累计 %d，实际 %d", total, calls[0].Chars)
	}
	if got := len([]rune(calls[0].Tail)); got != toolCallsLiveTailRunes {
		t.Fatalf("尾巴应截到 %d 字符，实际 %d", toolCallsLiveTailRunes, got)
	}
}

// TestToolCallsLiveMultiCall 多个 tool_call 并行流——按 index 各自累计（order 保留首见序）。
func TestToolCallsLiveMultiCall(t *testing.T) {
	live := newToolCallsLive()
	live.apply(`[{"index":0,"name":"time","arguments":"{}"},{"index":1,"name":"random","arguments":"{\"min\":"}]`)
	live.apply(`[{"index":1,"name":"","arguments":"1}"}]`)
	calls := parseToolCallsLiveContext(t, live.contextJSON())
	if len(calls) != 2 {
		t.Fatalf("应聚合 2 条调用: %+v", calls)
	}
	if calls[0].Name != "time" || calls[0].Chars != 2 {
		t.Fatalf("首条不符: %+v", calls[0])
	}
	if calls[1].Name != "random" || calls[1].Chars != 9 || calls[1].Tail != `{"min":1}` {
		t.Fatalf("次条不符: %+v", calls[1])
	}
}
