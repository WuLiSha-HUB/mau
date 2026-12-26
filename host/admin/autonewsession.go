package admin

import "cathome5/host/session"

// 空会话自动新会话（2026-12-26）——配置改动写面成功后，若目标猫会话完全是空会话
// （用户没有发言 + 会话没有在调用），直接按一次新会话让修改立即切进注入面；
// 非空会话保持「新会话生效」不动。

// CatSessionRef 全猫枚举条目（id + 会话）——空会话自动新会话的目标面。
type CatSessionRef struct {
	// ID 猫 id
	ID string
	// Session 会话实体（nil = 静默猫）
	Session *session.Session
}

// AutoNewSessionIfEmpty 空会话自动新会话——配置写面成功后调用：目标猫会话若是空会话
// （session.CanAutoNewSession：用户没有发言 + 空闲），直接按一次新会话（session.new）。
//
// 默认猫（d.CatID / majordomo）走 d.Dispatch；其余猫走 d.DispatchForCat。
func (d *Deps) AutoNewSessionIfEmpty(catID string, sess *session.Session) bool {
	if d == nil || sess == nil || !sess.CanAutoNewSession() {
		return false
	}
	if catID == "" {
		catID = d.CatID
	}
	if catID == d.CatID || catID == "majordomo" {
		if d.Dispatch == nil || !d.Dispatch("session.new") {
			return false
		}
	} else {
		if d.DispatchForCat == nil || !d.DispatchForCat(catID, "session.new") {
			return false
		}
	}
	d.log(1, "空会话自动新会话："+catID+"（配置改动即时生效）")
	return true
}

// AutoNewSessionEmptyCats 全猫空会话自动新会话——共享配置池（运行模式 / 前文方案）改动后调用：
// 遍历全部猫会话，空会话（用户没有发言 + 空闲）立刻按一次新会话；返回重建只数。
func (d *Deps) AutoNewSessionEmptyCats() int {
	if d == nil || d.CatSessions == nil {
		return 0
	}
	count := 0
	for _, ref := range d.CatSessions() {
		if d.AutoNewSessionIfEmpty(ref.ID, ref.Session) {
			count++
		}
	}
	return count
}
