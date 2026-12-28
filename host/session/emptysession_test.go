package session

import "testing"

// TestCanAutoReapply 空会话就地换注入面判据——用户没有发言（前文无 user 消息）+ 会话没有在调用（Idle）。
func TestCanAutoReapply(t *testing.T) {
	ctx := NewContext()
	ctx.SetSystemPrompt("sys")
	s := NewSession("catA", ctx, nil, nil)
	if !s.EmptyConversation() {
		t.Fatal("只有 system 提示时应为空会话（无 user 发言）")
	}
	if !s.CanAutoReapply() {
		t.Fatal("空会话且空闲 → CanAutoReapply 应为真")
	}
	ctx.AddUserMessage("你好")
	if s.EmptyConversation() {
		t.Fatal("有 user 发言后不再是空会话")
	}
	if s.CanAutoReapply() {
		t.Fatal("有 user 发言后不应自动就地换注入面")
	}

	// 空闲判据：忙（非 Idle）即便没有 user 发言也不能自动换
	ctx2 := NewContext()
	ctx2.SetSystemPrompt("sys")
	s2 := NewSession("catB", ctx2, nil, nil)
	r := s2.roundState()
	r.mu.Lock()
	r.phase = chatPhaseLlmRunning
	r.mu.Unlock()
	if s2.CanAutoReapply() {
		t.Fatal("会话在调用（非 Idle）时不应自动换注入面")
	}
	// 排队条目同样视为在调用
	ctx3 := NewContext()
	ctx3.SetSystemPrompt("sys")
	s3 := NewSession("catC", ctx3, nil, nil)
	s3.Pending = &PendingQueue{}
	s3.Pending.Post("排队", "", "", "")
	if s3.CanAutoReapply() {
		t.Fatal("有排队条目时不应自动换注入面")
	}
}
