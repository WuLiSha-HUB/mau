package admin

import (
	"testing"

	"cathome5/host/session"
)

// newEmptyTestSession 造一个空会话（只有 system 提示——用户没有发言）。
func newEmptyTestSession(catKey string) *session.Session {
	ctx := session.NewContext()
	ctx.SetSystemPrompt("sys")
	return session.NewSession(catKey, ctx, nil, nil)
}

// TestAutoNewSessionIfEmpty 空会话自动新会话——空会话（用户没有发言 + 空闲）命中；非空会话不触发。
func TestAutoNewSessionIfEmpty(t *testing.T) {
	deps := &Deps{CatID: "majordomo"}
	dispatched := []string{}
	deps.Dispatch = func(command string) bool {
		dispatched = append(dispatched, "default:"+command)
		return true
	}
	deps.DispatchForCat = func(catID, command string) bool {
		dispatched = append(dispatched, catID+":"+command)
		return true
	}
	// 空会话 → 触发（默认猫走 Dispatch）
	if !deps.AutoNewSessionIfEmpty("majordomo", newEmptyTestSession("majordomo")) {
		t.Fatal("空会话应自动新会话")
	}
	if len(dispatched) != 1 || dispatched[0] != "default:session.new" {
		t.Fatalf("默认猫应走 Dispatch(session.new)：%v", dispatched)
	}
	// 多猫 → 走 DispatchForCat
	if !deps.AutoNewSessionIfEmpty("639000001", newEmptyTestSession("639000001")) {
		t.Fatal("多猫空会话应自动新会话")
	}
	if len(dispatched) != 2 || dispatched[1] != "639000001:session.new" {
		t.Fatalf("多猫应走 DispatchForCat：%v", dispatched)
	}
	// 有 user 发言 → 不触发
	nonEmpty := newEmptyTestSession("majordomo")
	nonEmpty.Context.AddUserMessage("你好")
	if deps.AutoNewSessionIfEmpty("majordomo", nonEmpty) {
		t.Fatal("有 user 发言的会话不应自动新会话")
	}
	if len(dispatched) != 2 {
		t.Fatalf("非空会话不应投递：%v", dispatched)
	}
}

// TestAutoNewSessionEmptyCats 全猫空会话自动新会话——只命中空会话猫；静默猫（nil 会话）跳过。
func TestAutoNewSessionEmptyCats(t *testing.T) {
	deps := &Deps{CatID: "majordomo"}
	dispatched := []string{}
	deps.Dispatch = func(command string) bool {
		dispatched = append(dispatched, "default:"+command)
		return true
	}
	deps.DispatchForCat = func(catID, command string) bool {
		dispatched = append(dispatched, catID+":"+command)
		return true
	}
	nonEmpty := newEmptyTestSession("c2")
	nonEmpty.Context.AddUserMessage("在聊")
	deps.CatSessions = func() []CatSessionRef {
		return []CatSessionRef{
			{ID: "majordomo", Session: newEmptyTestSession("majordomo")},
			{ID: "c2", Session: nonEmpty},
			{ID: "c3", Session: nil},
			{ID: "c4", Session: newEmptyTestSession("c4")},
		}
	}
	if n := deps.AutoNewSessionEmptyCats(); n != 2 {
		t.Fatalf("应重建 2 只空会话猫，实际 %d（%v）", n, dispatched)
	}
	if len(dispatched) != 2 || dispatched[0] != "default:session.new" || dispatched[1] != "c4:session.new" {
		t.Fatalf("投递面不符：%v", dispatched)
	}
	// 无枚举回调 → 安全零动作
	empty := &Deps{}
	if n := empty.AutoNewSessionEmptyCats(); n != 0 {
		t.Fatalf("无 CatSessions 应返回 0：%d", n)
	}
}
