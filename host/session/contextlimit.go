package session

import (
	"regexp"
	"strconv"
)

// G44 —— 注入面 / 前文超出端点上限时的前置告警。
//
// 端点用 400 报「prompt is too long: N tokens > M maximum」时把 M 学下来（contextLimit），
// 以后每次 launchLlm 前拿估算前文长度（EstimateContextTokens）与 M 比较：
//   - 超限 → 不发请求（避免每轮重复上传 4–6 MB 拿同一个 400），直接走错误收尾，
//     回执写明「预计 N tokens > 上限 M」+ 可执行动作（降 mount.level / 截断最旧工具结果 / 换端点）
//   - 同一会话连续超限 ≥2 次 → 即使上限未知也停止重发（失败可见，不空转）
//   - 一次成功 usage 回来即把连续计数清零

var (
	// 「prompt is too long: 1106916 tokens > 1048576 maximum」
	reContextOverMaximum = regexp.MustCompile(`(?i)tokens\s*>\s*(\d+)\s*maximum`)
	// 「maximum context length is 128000 tokens」
	reMaxContextLength = regexp.MustCompile(`(?i)maximum context length is\s*(\d+)`)
	// 「context window is 128000」「context length: 128000」
	reContextWindow = regexp.MustCompile(`(?i)context (?:window|length)[^0-9]{0,24}(\d{4,})`)
)

// parseContextLimitFromError 从端点报错文本解析上下文上限（tokens）。ok=false = 不是超限错。
func parseContextLimitFromError(text string) (int64, bool) {
	for _, re := range []*regexp.Regexp{reContextOverMaximum, reMaxContextLength, reContextWindow} {
		if m := re.FindStringSubmatch(text); len(m) >= 2 {
			if v, err := strconv.ParseInt(m[1], 10, 64); err == nil && v > 0 {
				return v, true
			}
		}
	}
	return 0, false
}

// ContextLimit 端点上下文上限（tokens；0 = 未知）。
func (s *Session) ContextLimit() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.contextLimit
}

// SetContextLimit 记下端点上下文上限（只接受更大的值或首个值—— learnt）。
func (s *Session) SetContextLimit(limit int64) {
	if limit <= 0 {
		return
	}
	s.mu.Lock()
	if s.contextLimit == 0 || limit < s.contextLimit {
		s.contextLimit = limit
	}
	s.mu.Unlock()
}

// ContextOverCount 连续超限次数。
func (s *Session) ContextOverCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.contextOverCount
}

// NoteContextOver 记一次超限（连续计数 +1），返回计数。
func (s *Session) NoteContextOver() int {
	s.mu.Lock()
	s.contextOverCount++
	n := s.contextOverCount
	s.mu.Unlock()
	return n
}

// EstimateContextTokens 估算本次请求的前文 token 数（G44 前置比较用）：
// 有请求级实测值（最近一次 usage.prompt）取之；没有则按前文字符 ÷ 实测比值折算。
func (s *Session) EstimateContextTokens() int64 {
	s.mu.Lock()
	tokens := s.contextTokens
	if tokens == 0 {
		tokens = s.persistedContextTokens
	}
	chars := int64(s.Context.Chars())
	ratio := s.ctxCharsPerToken
	s.mu.Unlock()
	if tokens > 0 {
		return tokens
	}
	if ratio <= 0 {
		ratio = defaultContextRatio
	}
	if chars > 0 && ratio > 0 {
		return int64(float64(chars) / ratio)
	}
	return 0
}

// contextOverLimitText 超限回执正文（G44：① 明确数字 ② 可执行动作）。
func contextOverLimitText(est, limit int64, count int) string {
	if limit > 0 && est > limit {
		return "ERR|CONTEXT_OVER_LIMIT|预计 " + itoa64(est) + " tokens > 端点上限 " + itoa64(limit) +
			"——请求未发出（同一会话连续第 " + itoa64(int64(count)) + " 次超限）。可执行动作：降 mount.level（少挂知识文件）/ 截断最旧工具结果 / 换端点。"
	}
	if limit > 0 {
		// 估算未超上限但仍被拒——「连续超限 ≥2 次」兜底生效（估算是低估值，上轮同估算撞过 400）
		return "ERR|CONTEXT_OVER_LIMIT|连续第 " + itoa64(int64(count)) + " 次超限——估算 " + itoa64(est) +
			" tokens 未超上限 " + itoa64(limit) + "，同会话连续超限已停止重发。可执行动作：回滚 / 截断最旧工具结果 / 换端点。"
	}
	return "ERR|CONTEXT_OVER_LIMIT|上下文超出端点上限（上限未识别，估算 " + itoa64(est) +
		" tokens）——连续第 " + itoa64(int64(count)) + " 次，已停止重发。可执行动作：降 mount.level / 截断最旧工具结果 / 换端点。"
}
