package admin

import (
	"strconv"
	"strings"

	"cathome5/host/session"
)

// 空会话就地换注入面（2026-12-26 起为「空会话自动新会话」；2026-12-28 改原会话切换）——
// 配置改动写面成功后，若目标猫会话完全是空会话（用户没有发言 + 会话没有在调用），
// 直接就地重算注入面（session.reapply——原会话切换，不新建会话）；
// 非空会话保持「新会话生效」不动（前端「已修改，新会话生效」+「立刻生效」按钮）。

// CatSessionRef 全猫枚举条目（id + 会话）——空会话就地换注入面的目标面。
type CatSessionRef struct {
	// ID 猫 id
	ID string
	// Session 会话实体（nil = 静默猫）
	Session *session.Session
}

// ReapplyInjectIfEmpty 空会话就地换注入面——配置写面成功后调用：目标猫会话若是空会话
// （session.CanAutoReapply：用户没有发言 + 空闲），直接就地重算注入面（session.reapply）。
//
// 默认猫（d.CatID / majordomo）走 d.Dispatch；其余猫走 d.DispatchForCat。
func (d *Deps) ReapplyInjectIfEmpty(catID string, sess *session.Session) bool {
	if d == nil || sess == nil || !sess.CanAutoReapply() {
		return false
	}
	if catID == "" {
		catID = d.CatID
	}
	if catID == d.CatID || catID == "majordomo" {
		if d.Dispatch == nil || !d.Dispatch("session.reapply") {
			return false
		}
	} else {
		if d.DispatchForCat == nil || !d.DispatchForCat(catID, "session.reapply") {
			return false
		}
	}
	d.log(1, "空会话就地换注入面："+catID+"（配置改动原会话生效）")
	return true
}

// activeModeSignature 生效运行模式快照签名（空串 = 无运行模式）——判定一次共享模式池改动是否真的影响该猫。
func (d *Deps) activeModeSignature(sess *session.Session) string {
	if d == nil || d.LlmModeStore == nil {
		return ""
	}
	mode, ok := ResolveActiveMode(sess, d.LlmModeStore)
	if !ok {
		return ""
	}
	return strings.Join([]string{
		mode.ModeID, mode.EndpointName, mode.Model, mode.Thinking,
		strconv.Itoa(mode.MountLevel), mode.BaseMountId, mode.ProjectMount, mode.ToolPack,
	}, "\x00")
}

// SnapshotActiveModes 共享模式池改动前拍全猫生效运行模式签名——改后用差异过滤受影响猫。
func (d *Deps) SnapshotActiveModes() map[string]string {
	out := map[string]string{}
	if d == nil || d.CatSessions == nil {
		return out
	}
	for _, ref := range d.CatSessions() {
		out[ref.ID] = d.activeModeSignature(ref.Session)
	}
	return out
}

// ReapplyInjectEmptyCatsChanged 模式池改动后——只对「生效运行模式快照变化」的空会话猫就地换注入面；
// 未受影响的猫（用别的模式 / 会话级选定未落在此模式）保持不动。
func (d *Deps) ReapplyInjectEmptyCatsChanged(before map[string]string) int {
	if d == nil || d.CatSessions == nil {
		return 0
	}
	count := 0
	for _, ref := range d.CatSessions() {
		prev, exists := before[ref.ID]
		if !exists {
			continue
		}
		if d.activeModeSignature(ref.Session) == prev {
			continue
		}
		if d.ReapplyInjectIfEmpty(ref.ID, ref.Session) {
			count++
		}
	}
	return count
}

// ReapplyInjectEmptyCatsForProfile 前文方案保存 / 删除后——只对「生效模式基础挂载引用该方案」的空会话猫就地换注入面。
func (d *Deps) ReapplyInjectEmptyCatsForProfile(profileID string) int {
	if d == nil || d.CatSessions == nil || d.LlmModeStore == nil || profileID == "" {
		return 0
	}
	count := 0
	for _, ref := range d.CatSessions() {
		mode, ok := ResolveActiveMode(ref.Session, d.LlmModeStore)
		if !ok || strings.TrimSpace(mode.BaseMountId) != profileID {
			continue
		}
		if d.ReapplyInjectIfEmpty(ref.ID, ref.Session) {
			count++
		}
	}
	return count
}

// ReapplyInjectEmptyCats 全猫空会话就地换注入面——不看影响面的全量入口（保留；共享池写面优先用上面两个过滤版）。
func (d *Deps) ReapplyInjectEmptyCats() int {
	if d == nil || d.CatSessions == nil {
		return 0
	}
	count := 0
	for _, ref := range d.CatSessions() {
		if d.ReapplyInjectIfEmpty(ref.ID, ref.Session) {
			count++
		}
	}
	return count
}
