package bricks

import (
	"runtime"
	"strings"
	"testing"
)

// stubWerewolfService 是 WerewolfService 的测试桩——记录调用方法 / 参数并回预设文本。
type stubWerewolfService struct {
	// reply 预设回执
	reply string
	// method 最近一次调用的方法名
	method string
}

// State 记录 werewolf.state 调用。
func (s *stubWerewolfService) State(argsJSON string) string {
	s.method = "State"
	return s.reply
}

// WhoAmI 记录 werewolf.whoami 调用。
func (s *stubWerewolfService) WhoAmI(argsJSON string) string {
	s.method = "WhoAmI"
	return s.reply
}

// Events 记录 werewolf.events 调用。
func (s *stubWerewolfService) Events(argsJSON string) string {
	s.method = "Events"
	return s.reply
}

// Act 记录 werewolf.act 调用。
func (s *stubWerewolfService) Act(argsJSON string) string {
	s.method = "Act"
	return s.reply
}

// TestWerewolfBricksNoService WEREWOLF 四件——服务未注入一律 WW_NO_SERVICE（C# 同字面量）。
func TestWerewolfBricksNoService(t *testing.T) {
	cases := []struct {
		name string
		call func(string) (string, bool)
	}{
		{"werewolf.state", func(a string) (string, bool) { return WerewolfState(nil, a) }},
		{"werewolf.whoami", func(a string) (string, bool) { return WerewolfWhoAmI(nil, a) }},
		{"werewolf.events", func(a string) (string, bool) { return WerewolfEvents(nil, a) }},
		{"werewolf.act", func(a string) (string, bool) { return WerewolfAct(nil, a) }},
	}
	for _, tc := range cases {
		reply, ok := tc.call(`{"catId":"majordomo"}`)
		if ok || reply != "ERR|WW_NO_SERVICE|宿主未注入 IWerewolfOps" {
			t.Fatalf("%s 未注入服务应报 WW_NO_SERVICE：%q/%v", tc.name, reply, ok)
		}
	}
}

// TestWerewolfBricksEmptyResult WEREWOLF 四件——空回执一律 EMPTY_RESULT（不静默当成功）。
func TestWerewolfBricksEmptyResult(t *testing.T) {
	svc := &stubWerewolfService{reply: ""}
	if reply, ok := WerewolfState(svc, `{}`); ok || reply != "ERR|EMPTY_RESULT|狼人杀本体无回执" {
		t.Fatalf("空回执应报 EMPTY_RESULT：%q/%v", reply, ok)
	}
}

// TestWerewolfBricksRouting WEREWOLF 四件——积木名到服务方法的映射（BRIK-WEREWOLF-001..004 逐件）。
func TestWerewolfBricksRouting(t *testing.T) {
	cases := []struct {
		want string
		call func(*stubWerewolfService) (string, bool)
	}{
		{"State", func(s *stubWerewolfService) (string, bool) { return WerewolfState(s, "{}") }},
		{"WhoAmI", func(s *stubWerewolfService) (string, bool) { return WerewolfWhoAmI(s, "{}") }},
		{"Events", func(s *stubWerewolfService) (string, bool) { return WerewolfEvents(s, "{}") }},
		{"Act", func(s *stubWerewolfService) (string, bool) { return WerewolfAct(s, "{}") }},
	}
	for _, tc := range cases {
		svc := &stubWerewolfService{reply: `{"ok":true}`}
		reply, ok := tc.call(svc)
		if !ok || reply != `{"ok":true}` {
			t.Fatalf("成功回执应 ok=true：%q/%v", reply, ok)
		}
		if svc.method != tc.want {
			t.Fatalf("积木应调 %s，实调 %s", tc.want, svc.method)
		}
	}
}

// TestShellExecValidation sh.exec 参数面——平台判定前先做参数校验；非 Linux 平台具名不可用。
func TestShellExecValidation(t *testing.T) {
	if reply, ok := ShellExec(`{}`); ok || reply != "ERR|SH_BAD_ARGS|缺少参数 command" {
		t.Fatalf("缺 command 文案不符：%q/%v", reply, ok)
	}
	if reply, ok := ShellExec(`{"command":"ls","foo":1}`); ok || !strings.HasPrefix(reply, "ERR|SH_BAD_ARGS|未知参数: foo") {
		t.Fatalf("未知参数文案不符：%q/%v", reply, ok)
	}
	if runtime.GOOS != "linux" {
		reply, ok := ShellExec(`{"command":"ls"}`)
		if ok || reply != "ERR|SH_NOT_AVAILABLE|当前平台不提供 sh-exec（Linux 专用）——请改用 powershell / powershell7" {
			t.Fatalf("非 Linux 应报 SH_NOT_AVAILABLE：%q/%v", reply, ok)
		}
	}
}
