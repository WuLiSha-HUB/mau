package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestStreamClosedPreservesContentAndRetries STREAM_CLOSED 续传——已生成内容保留（不回滚）后再续发。
func TestStreamClosedPreservesContentAndRetries(t *testing.T) {
	sess, _ := newRoundTestSession(t)
	streamer := &fakeStreamer{scripts: [][]StreamEvent{
		{
			{Kind: StreamReasoning, Text: "想一半"},
			{Kind: StreamText, Text: "前半段"},
			{Kind: StreamError, Text: "ERR|STREAM_CLOSED|SSE 流未以 [DONE] 结束"},
		},
		{
			{Kind: StreamText, Text: "后半段"},
			{Kind: StreamDone},
		},
	}}
	sess.SetStreamer(streamer)
	if !sess.PostUser("写一篇长文", "user", "", "") {
		t.Fatal("用户消息未受理")
	}
	pumpUntilIdle(t, sess)

	if streamer.calls != 2 {
		t.Fatalf("应续传一次（共 2 次请求），实际 %d 次", streamer.calls)
	}
	msgs := sess.Context.Messages()
	kept := false
	for _, msg := range msgs {
		if msg.Role == RoleAssistant && msg.Content == "前半段" && msg.ReasoningContent == "想一半" {
			kept = true
		}
	}
	if !kept {
		t.Fatalf("已生成内容应落前文保留（不回滚）: %+v", msgs)
	}
	// 续传请求的消息序列必须带着已保留的 assistant 段（模型看得到自己写到哪）
	if len(streamer.contexts) < 2 {
		t.Fatalf("未记录第二轮请求上下文: %d", len(streamer.contexts))
	}
	carried := false
	for _, msg := range streamer.contexts[1] {
		if msg.Role == RoleAssistant && msg.Content == "前半段" && msg.ReasoningContent == "想一半" {
			carried = true
		}
	}
	if !carried {
		t.Fatalf("续传请求未带已保留内容: %+v", streamer.contexts[1])
	}
	last := msgs[len(msgs)-1]
	if last.Role != RoleAssistant || last.Content != "后半段" {
		t.Fatalf("末条消息应为续传后的后半段: %+v", last)
	}
}

// TestStreamClosedNoProgressCaps STREAM_CLOSED 无内容可保——连续空中断封顶中止，不 ∞ 重发。
func TestStreamClosedNoProgressCaps(t *testing.T) {
	sess, dir := newRoundTestSession(t)
	scripts := make([][]StreamEvent, 0, streamClosedMaxNoProgress+3)
	for i := 0; i < streamClosedMaxNoProgress+3; i++ {
		scripts = append(scripts, []StreamEvent{
			{Kind: StreamError, Text: "ERR|STREAM_CLOSED|SSE 流未以 [DONE] 结束"},
		})
	}
	streamer := &fakeStreamer{scripts: scripts}
	sess.SetStreamer(streamer)
	if !sess.PostUser("hi", "user", "", "") {
		t.Fatal("用户消息未受理")
	}
	pumpUntilIdle(t, sess)

	if streamer.calls != streamClosedMaxNoProgress {
		t.Fatalf("无进展续传应封顶 %d 次，实际请求 %d 次", streamClosedMaxNoProgress, streamer.calls)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "cat.view.jsonl"))
	if err != nil {
		t.Fatalf("视图文件缺失: %v", err)
	}
	if !strings.Contains(string(raw), `"RenderType":"error"`) {
		t.Fatalf("封顶后应落错误块: %s", string(raw))
	}
	if !strings.Contains(string(raw), "反复中断") {
		t.Fatalf("错误文本应说明反复中断: %s", string(raw))
	}
}
