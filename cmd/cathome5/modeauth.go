package main

import (
	"cathome5/host/admin"
	"cathome5/host/session"
)

// 本文件：生效运行模式切换（端点角色 / 会话级选定 / 本猫选定）→ 授权面重算的接线单点。
//
// 背景（2026-12-28 判例 20261228_tool-forbidden-all）：生效运行模式决定生效 toolPack
// （mau ⇄ 厂商包）——切换后若不重算会话 authorizer，授权面会停留在上一模式的名单上
// （如在 codex-app 模式下 Apply 过 → 切回默认模式后所有 mau 工具 TOOL_FORBIDDEN）。
// 三个写面（api-role/toggle · api-mode · api-mode/cat）统一走这里：改完就 ReapplyCatCfg
// （Apply 链含 applySessionAuth + 工具包执行面刷新）。
// 两处接线共用：main.go（chat.html 单实例）与 hostinstance.go（每猫对话端口）。

// toggleAPIRoleFor 端点角色切换（主要 ⇄ 备用）——翻转 + 清本猫独立设置 + 授权面重算 + 空会话就地换注入面。
func toggleAPIRoleFor(deps *admin.Deps, catID string, sess *session.Session) string {
	role := sess.ToggleAPIRole()
	if deps != nil {
		// 切角色 = 回到「默认 ⇄ 备用」跟随态——清本猫独立设置（已是未调整时空操作）
		deps.SetCatRunModeAdjust(catID, "", "", "")
		// 角色切换 = 生效运行模式改变 → 授权面 / 工具包执行面重算。
		// 不能靠 SetCatRunModeAdjust：已是未调整时它幂等不落盘、不 Apply——那就漏了重算。
		deps.ReapplyCatCfg(catID)
		// 空会话就地换注入面——切备用 / 主要后注入面立即按新生效模式重建（原会话切换，不新建会话）
		deps.ReapplyInjectIfEmpty(catID, sess)
	}
	return `{"ok":true,"role":` + session.JSONString(role) + `}`
}

// setRunModeOverrideFor 会话级运行模式选定（空 = 清除）——生效运行模式随之改变 → 授权面重算。
func setRunModeOverrideFor(deps *admin.Deps, catID string, sess *session.Session, modeID string) string {
	value := sess.SetRunModeOverride(modeID)
	if deps != nil {
		deps.ReapplyCatCfg(catID)
	}
	return `{"ok":true,"modeId":` + session.JSONString(value) + `}`
}

// setCatRunModeAdjustFor 本猫运行模式调整（落 cat.cfg）——成功后清会话级选定并重算授权面。
func setCatRunModeAdjustFor(deps *admin.Deps, catID string, sess *session.Session, modeID, model, thinking string) string {
	reply := deps.SetCatRunModeAdjust(catID, modeID, model, thinking)
	if catRunModeReplyOK(reply) {
		sess.SetRunModeOverride("")
		// 清会话级选定也可能改生效模式（另有本猫调整 / 默认）→ 同口径重算
		deps.ReapplyCatCfg(catID)
	}
	return reply
}
