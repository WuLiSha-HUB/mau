package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestParseContextLimitFromError 解析端点 prompt-too-long 报错里的上下文上限。
func TestParseContextLimitFromError(t *testing.T) {
	cases := []struct {
		text string
		want int64
		ok   bool
	}{
		{"ERROR: prompt is too long: 1106916 tokens > 1048576 maximum", 1048576, true},
		{"maximum context length is 128000 tokens", 128000, true},
		{"This model's maximum context length is 8192 tokens", 8192, true},
		{"ERR|RATE_LIMIT|429 too many requests", 0, false},
	}
	for _, c := range cases {
		got, ok := parseContextLimitFromError(c.text)
		if ok != c.ok || got != c.want {
			t.Fatalf("parse(%q) = (%d,%v)，期望 (%d,%v)", c.text, got, ok, c.want, c.ok)
		}
	}
}

// TestContextOverLimitPreflight G44：学到上限后，估算超限的下一轮不再发请求（失败可见，0 上行）。
func TestContextOverLimitPreflight(t *testing.T) {
	sess, dir := newRoundTestSession(t)
	fs := &fakeStreamer{scripts: [][]StreamEvent{{
		{Kind: StreamError, Text: "ERROR: prompt is too long: 1106916 tokens > 1048576 maximum"},
	}}}
	sess.SetStreamer(fs)
	if !sess.PostUser("hi", "user", "", "") {
		t.Fatal("用户消息未受理")
	}
	pumpUntilIdle(t, sess)
	if got := sess.ContextLimit(); got != 1048576 {
		t.Fatalf("应从报错学到上限 1048576，得 %d", got)
	}
	if fs.calls != 1 {
		t.Fatalf("第一轮应发 1 次请求: %d", fs.calls)
	}
	// 估算超限（2,000,000 > 1,048,576）→ 下一轮不发请求
	sess.mu.Lock()
	sess.persistedContextTokens = 2000000
	sess.mu.Unlock()
	if !sess.PostUser("再试", "user", "", "") {
		t.Fatal("第二条用户消息未受理")
	}
	pumpUntilIdle(t, sess)
	if fs.calls != 1 {
		t.Fatalf("超限轮不应再发请求: calls=%d", fs.calls)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "cat.view.jsonl"))
	if err != nil {
		t.Fatalf("视图文件缺失: %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, "CONTEXT_OVER_LIMIT") || !strings.Contains(text, "端点上限 1048576") || !strings.Contains(text, "降 mount.level") {
		t.Fatalf("超限回执未落视图（含数字与可执行动作）: %s", text)
	}
	if sess.ContextOverCount() < 2 {
		t.Fatalf("连续超限计数应 ≥2: %d", sess.ContextOverCount())
	}
}
