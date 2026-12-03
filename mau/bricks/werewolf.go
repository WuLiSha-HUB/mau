package bricks

import "strings"

// WEREWOLF 四件积木——WwCat 工具组执行面（对齐 C# Bricks/WEREWOLF/BRIK-WEREWOLF-001..004）。
//
// 零业务判断：动作合法性一律由本体裁决（错误码直通不吞）；本层只做「服务寻址 + 空回执保护」。
// 凭证铁律：工具参数面与回执面永不出现本体凭证——身份由宿主注入（catId 作为出站凭证），
// 猫拿不到任何 Key（参数面与回执面均无该字段）。
// 工具名映射：ww-state=State · ww-whoami=WhoAmI · ww-events=Events · ww-act=Act。

// WerewolfService 狼人杀本体对接面（对齐 C# Mau.Contracts.IWerewolfOps）。
//
// 宿主注入实现（cmd/cathome5 的 werewolfService）；nil = 未接线（四件积木一律 WW_NO_SERVICE）。
type WerewolfService interface {
	// State 当前牌面——按调用者座位裁剪的视图。
	State(argsJSON string) string
	// WhoAmI 我是谁——局号 / 座位 / 角色 / 存活。
	WhoAmI(argsJSON string) string
	// Events 增量事件流（after 不含边界；负值归零、缺失取 0）。
	Events(argsJSON string) string
	// Act 提交动作——合法性由本体裁决（PHASE_DENIED / ALREADY_ACTED / TARGET_INVALID 直通）。
	Act(argsJSON string) string
}

// werewolfShell 统一薄壳——服务寻址 + 空回执保护 + ERR| 判定（C# 四件逐字同构）。
func werewolfShell(svc WerewolfService, call func(WerewolfService, string) string, argsJSON string) (string, bool) {
	if svc == nil {
		return "ERR|WW_NO_SERVICE|宿主未注入 IWerewolfOps", false
	}
	reply := call(svc, argsJSON)
	if reply == "" {
		return "ERR|EMPTY_RESULT|狼人杀本体无回执", false
	}
	return reply, !strings.HasPrefix(reply, "ERR|")
}

// WerewolfState 执行 werewolf.state——当前牌面（BRIK-WEREWOLF-001）。
func WerewolfState(svc WerewolfService, argsJSON string) (string, bool) {
	return werewolfShell(svc, WerewolfService.State, argsJSON)
}

// WerewolfWhoAmI 执行 werewolf.whoami——身份自省（BRIK-WEREWOLF-002）。
func WerewolfWhoAmI(svc WerewolfService, argsJSON string) (string, bool) {
	return werewolfShell(svc, WerewolfService.WhoAmI, argsJSON)
}

// WerewolfEvents 执行 werewolf.events——增量事件（BRIK-WEREWOLF-003）。
func WerewolfEvents(svc WerewolfService, argsJSON string) (string, bool) {
	return werewolfShell(svc, WerewolfService.Events, argsJSON)
}

// WerewolfAct 执行 werewolf.act——动作提交（BRIK-WEREWOLF-004）。
func WerewolfAct(svc WerewolfService, argsJSON string) (string, bool) {
	return werewolfShell(svc, WerewolfService.Act, argsJSON)
}
