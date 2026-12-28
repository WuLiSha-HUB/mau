package admin

import (
	"testing"

	"cathome5/host/config"
	"cathome5/host/session"
)

// newEmptyTestSession 造一个空会话（只有 system 提示——用户没有发言）。
func newEmptyTestSession(catKey string) *session.Session {
	ctx := session.NewContext()
	ctx.SetSystemPrompt("sys")
	return session.NewSession(catKey, ctx, nil, nil)
}

// TestReapplyInjectIfEmpty 空会话就地换注入面——空会话（用户没有发言 + 空闲）命中；非空会话不触发。
func TestReapplyInjectIfEmpty(t *testing.T) {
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
	if !deps.ReapplyInjectIfEmpty("majordomo", newEmptyTestSession("majordomo")) {
		t.Fatal("空会话应自动就地换注入面")
	}
	if len(dispatched) != 1 || dispatched[0] != "default:session.reapply" {
		t.Fatalf("默认猫应走 Dispatch(session.reapply)：%v", dispatched)
	}
	// 多猫 → 走 DispatchForCat
	if !deps.ReapplyInjectIfEmpty("639000001", newEmptyTestSession("639000001")) {
		t.Fatal("多猫空会话应自动就地换注入面")
	}
	if len(dispatched) != 2 || dispatched[1] != "639000001:session.reapply" {
		t.Fatalf("多猫应走 DispatchForCat：%v", dispatched)
	}
	// 有 user 发言 → 不触发
	nonEmpty := newEmptyTestSession("majordomo")
	nonEmpty.Context.AddUserMessage("你好")
	if deps.ReapplyInjectIfEmpty("majordomo", nonEmpty) {
		t.Fatal("有 user 发言的会话不应自动换注入面")
	}
	if len(dispatched) != 2 {
		t.Fatalf("非空会话不应投递：%v", dispatched)
	}
}

// TestReapplyInjectEmptyCats 全猫空会话就地换注入面——只命中空会话猫；静默猫（nil 会话）跳过。
func TestReapplyInjectEmptyCats(t *testing.T) {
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
	if n := deps.ReapplyInjectEmptyCats(); n != 2 {
		t.Fatalf("应就地换 2 只空会话猫，实际 %d（%v）", n, dispatched)
	}
	if len(dispatched) != 2 || dispatched[0] != "default:session.reapply" || dispatched[1] != "c4:session.reapply" {
		t.Fatalf("投递面不符：%v", dispatched)
	}
	// 无枚举回调 → 安全零动作
	empty := &Deps{}
	if n := empty.ReapplyInjectEmptyCats(); n != 0 {
		t.Fatalf("无 CatSessions 应返回 0：%d", n)
	}
}

// TestReapplyInjectEmptyCatsFiltered 模式池 / 前文方案改动按受影响猫过滤——
// 只换「生效运行模式快照变化」或「生效模式基础挂载引用该方案」的空会话猫。
func TestReapplyInjectEmptyCatsFiltered(t *testing.T) {
	store, defaultID, backupID := newChatFaceModeStore(t)
	otherID := "33333333-aaaa-bbbb-cccc-dddddddddddd"
	if err := store.Save(config.LlmModeConfig{
		SchemaVersion: 1, ModeID: otherID, EndpointName: "主站", Model: "m-other", Thinking: "high",
	}); err != nil {
		t.Fatalf("保存第三模式失败：%v", err)
	}
	deps := &Deps{LlmModeStore: store}
	dispatched := []string{}
	deps.DispatchForCat = func(catID, command string) bool {
		dispatched = append(dispatched, catID+":"+command)
		return true
	}
	c1 := newEmptyTestSession("c1") // 跟随默认模式
	c1.SetAPIRole(&testAPIRole{})
	c2 := newEmptyTestSession("c2") // 备用角色 → 备用模式
	c2.SetAPIRole(&testAPIRole{backup: true})
	c3 := newEmptyTestSession("c3") // 本猫独立选定第三模式 → 不受默认 / 备用改动影响
	c3.SetCatRunModeAdjust(otherID, "", "")
	nonEmpty := newEmptyTestSession("c4")
	nonEmpty.Context.AddUserMessage("在聊")
	nonEmpty.SetAPIRole(&testAPIRole{})
	deps.CatSessions = func() []CatSessionRef {
		return []CatSessionRef{
			{ID: "c1", Session: c1},
			{ID: "c2", Session: c2},
			{ID: "c3", Session: c3},
			{ID: "c4", Session: nonEmpty},
		}
	}

	before := deps.SnapshotActiveModes()
	cfg, ok := store.TryGet(defaultID)
	if !ok {
		t.Fatal("默认模式缺失")
	}
	cfg.Model = "m-changed"
	if err := store.Save(cfg); err != nil {
		t.Fatalf("保存默认模式失败：%v", err)
	}
	if n := deps.ReapplyInjectEmptyCatsChanged(before); n != 1 {
		t.Fatalf("默认模式改动应只换跟随默认的 c1，实际 %d（%v）", n, dispatched)
	}
	if len(dispatched) != 1 || dispatched[0] != "c1:session.reapply" {
		t.Fatalf("投递面应仅 c1：%v", dispatched)
	}

	// 前文方案改动：备用模式 baseMountId=p-1 → 只影响备用角色猫 c2
	backupCfg, ok := store.TryGet(backupID)
	if !ok {
		t.Fatal("备用模式缺失")
	}
	backupCfg.BaseMountId = "p-1"
	if err := store.Save(backupCfg); err != nil {
		t.Fatalf("保存备用模式失败：%v", err)
	}
	if n := deps.ReapplyInjectEmptyCatsForProfile("p-1"); n != 1 {
		t.Fatalf("应只换引用该方案的备用猫 c2，实际 %d（%v）", n, dispatched)
	}
	if len(dispatched) != 2 || dispatched[1] != "c2:session.reapply" {
		t.Fatalf("投递面应追加 c2：%v", dispatched)
	}
	if n := deps.ReapplyInjectEmptyCatsForProfile("p-other"); n != 0 {
		t.Fatalf("未被引用的方案不应触发，实际 %d", n)
	}
	if len(dispatched) != 2 {
		t.Fatalf("未被引用方案不应投递：%v", dispatched)
	}
}
