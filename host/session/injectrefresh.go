package session

import "strconv"

// 注入面热刷新——宿主装配注入回调（ccbp:Base / Base_e 规矩层文件变动 → 下一次请求立即生效）。
//
// 触发点：launchLlm 发请求前（先刷新、再前文巡检）。判据归宿主：只有「确实进了前文」的
// 加载文件有变才返回新提示词；未变返回空串 = 零动作（不破前缀缓存）。
// 刷新就地替换 system 并同步三处留痕：前文 jsonl 重写 / 完整前文留档头重写 / 注入报告视图块换新。

// InjectRefresher 注入面热刷新回调——由宿主装配层接线（cmd/cathome5 main [段12a]）。nil = 不刷新。
//
// 返回 (prompt, report, note)：prompt 非空且与当前 system 不同时替换；report = 新注入报告 JSON；
// note = 会话内可见提示文案（经系统注入队列，下一轮边界落前文；空 = 不出声）。
var InjectRefresher func(s *Session) (prompt, report, note string)

// applyInjectRefresh 请求前注入面热刷新——宿主回调判定加载文件变动后调用。
//
// 判据：prompt 空或与当前 system 逐字相同 → 零动作（不重写前文、不破缓存）。
func (s *Session) applyInjectRefresh() {
	fn := InjectRefresher
	if fn == nil || s == nil || s.Context == nil {
		return
	}
	prompt, report, note := fn(s)
	if prompt == "" || prompt == s.Context.SystemPrompt() {
		return
	}
	s.Context.SetSystemPrompt(prompt)
	if s.Store != nil {
		s.Store.Rewrite(s.Context.Messages())
	}
	s.RewriteFullContextHead()
	if report != "" {
		s.SetInjectReport(report)
	}
	if note != "" && s.Pending != nil {
		s.Pending.PostSystem(SysKindSystemAuto, note, "")
	}
	logAt(LogModuleHost, 1, "注入面热刷新：system 提示词已按最新加载文件替换（"+strconv.Itoa(len([]rune(prompt)))+" 字）", LogCategoryChat)
}
