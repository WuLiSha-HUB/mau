package session

// 空会话判定——配置改动后的「空会话就地换注入面」判据。
//
// 用户口径（2026-12-26）：「修改时如果会话实际没有开始（用户没有发言，会话也没有在调用）
// 完全是空会话的状态，可以自动帮我按一下新会话把那些修改切换过来」；
// 2026-12-28 改：空会话不再新建会话（session.new），改原会话就地换注入面（ReapplyInjection）。

// EmptyConversation 用户是否还没发过言——前文里没有任何 user 消息。
func (s *Session) EmptyConversation() bool {
	if s == nil || s.Context == nil {
		return false
	}
	for _, msg := range s.Context.Messages() {
		if msg.Role == RoleUser {
			return false
		}
	}
	return true
}

// CanAutoReapply 空会话且空闲——配置改动写面可就地换注入面（原会话切换，不新建会话）。
// 判据：用户没有发言（前文无 user 消息）+ 会话没有在调用（IsIdle：相位 Idle 且无排队）。
func (s *Session) CanAutoReapply() bool {
	return s != nil && s.EmptyConversation() && s.IsIdle()
}
