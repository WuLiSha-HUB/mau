package session

import "strconv"

// 原会话就地换注入面（2026-12-28）——空会话配置改动 / 「立刻生效」共用：
// 不新建会话（不换 session id / 不归档 / 不清前文 / 不清视图 / 不重置统计 / 不清会话级覆盖），
// 只把注入面三件就地整处替换：system 提示词 / 工具声明面 / 注入报告视图块。

// ReapplyOptions 是原会话就地换注入面的参数——注入面产物由调用方（宿主装配层）构建后传入。
type ReapplyOptions struct {
	// DisplayName 显示名（空 = 保持原值）
	DisplayName string
	// ToolSpecs 工具声明面
	ToolSpecs []ToolSpec
	// SystemPrompt 注入提示词全文（整处替换 system 消息）
	SystemPrompt string
	// InjectReportJSON 注入报告 JSON（视图块覆写）
	InjectReportJSON string
	// InjectCount 注入清单条数（日志摘要口径）
	InjectCount int
}

// ReapplyInjection 原会话就地换注入面——整处替换 system 提示词 + 工具声明面 + 注入报告视图块。
//
// 与 Rebuild（session.new）的差别：不清前文 / 不归档 / 不清视图 / 不重置统计 /
// 不清会话级覆盖（模型 / 运行模式选定）——原会话直接切到新设置。
// 视图推送置全量待发（前端重放新注入报告块）。
func (s *Session) ReapplyInjection(opts ReapplyOptions) string {
	if s == nil {
		return ""
	}
	s.SetToolSpecs(opts.ToolSpecs)
	if opts.DisplayName != "" {
		s.SetDisplayName(opts.DisplayName)
	}
	s.Context.SetSystemPrompt(opts.SystemPrompt)
	if s.Store != nil {
		s.Store.Rewrite(s.Context.Messages())
	}
	s.RewriteFullContextHead()
	s.SetInjectReport(opts.InjectReportJSON)
	if s.ViewBus != nil {
		s.ViewBus.ResetAll()
	}
	return "注入面已就地替换（原会话 · 未新建）：注入 " + strconv.Itoa(opts.InjectCount) + " 个知识文件"
}
