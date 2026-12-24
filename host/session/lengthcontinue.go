package session

import (
	"encoding/json"
	"strings"
)

// lengthContinueMaxAttempts 输出达上限续写的尝试上限——达上限即中止报错（不落坏前文）。
const lengthContinueMaxAttempts = 3

// lengthContinueMaxRounds 一轮内最多发起几次「截断→续写」（防同一轮无限截断）。
const lengthContinueMaxRounds = 4

// lengthContinueState 输出达上限（finish_reason=length）的 tool_calls 续写状态。
//
// 病根（2026-12-24 上工-11 判例）：单次回复输出 token 达上限（completion=32000）→
// tool_calls 的 arguments 被截成非法 JSON → 直接落前文会让上游 400（code 11133）把整只猫锁死。
// 做法：不落坏 tool_calls；把已输出的 arguments 作为临时 assistant 消息 + 一条续写 user 提示
// （只用于续写请求，不进 Context / 视图）再问模型一次——让它重新给出完整的 tool_calls。
type lengthContinueState struct {
	// id / name 被截断的 tool_call 身份（拼接合成 toolCallsJSON 用）
	id, name string
	// partialArgs 截断时已输出的 arguments 前缀
	partialArgs string
	// reasoning 截断轮的思考全文（正式 assistant tool_calls 消息带）
	reasoning string
	// attempts 已发出的续写请求次数
	attempts int
	// messages 本次续写请求的消息列表（launchLlm 取用；不落 Context）
	messages []Message
}

// toolCallsArgumentsValid 工具调用声明参数合法性——外层 JSON 数组可解析，且每个 function.arguments 是合法 JSON。
func toolCallsArgumentsValid(toolCallsJSON string) bool {
	if toolCallsJSON == "" {
		return false
	}
	var calls []struct {
		Function struct {
			Arguments string `json:"arguments"`
		} `json:"function"`
	}
	if err := json.Unmarshal([]byte(toolCallsJSON), &calls); err != nil || len(calls) == 0 {
		return false
	}
	for _, call := range calls {
		args := strings.TrimSpace(call.Function.Arguments)
		if args == "" || !json.Valid([]byte(args)) {
			return false
		}
	}
	return true
}

// lengthContinueTarget 取截断轮里最后一个 arguments 非法的 tool_call（流式截断只会落在末端）。
func lengthContinueTarget(toolCallsJSON string) (id, name, args string, ok bool) {
	var calls []struct {
		ID       string `json:"id"`
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	}
	if err := json.Unmarshal([]byte(toolCallsJSON), &calls); err != nil || len(calls) == 0 {
		return "", "", "", false
	}
	for i := len(calls) - 1; i >= 0; i-- {
		argsText := calls[i].Function.Arguments
		if !json.Valid([]byte(strings.TrimSpace(argsText))) {
			return calls[i].ID, calls[i].Function.Name, argsText, true
		}
	}
	return "", "", "", false
}

// buildLengthContinueToolCalls 用合成参数拼出 tool_calls JSON 数组（单调用）。
func buildLengthContinueToolCalls(id, name, fullArgs string) string {
	return `[{"id":` + jsonStr(id) + `,"type":"function","function":{"name":` + jsonStr(name) +
		`,"arguments":` + jsonStr(fullArgs) + `}}]`
}

// buildLengthContinueMessages 构造续写请求消息——Context 副本 + 临时 assistant（已输出片段）+ 续写 user 提示。
func (s *Session) buildLengthContinueMessages(lc *lengthContinueState) []Message {
	base := s.Context.Messages()
	msgs := make([]Message, 0, len(base)+2)
	msgs = append(msgs, base...)
	msgs = append(msgs, Message{
		Role:             RoleAssistant,
		Content:          lc.partialArgs,
		ReasoningContent: lc.reasoning,
	})
	prompt := "你上一条回复因达到单次输出上限被截断：工具调用 " + lc.name + " 的 arguments 只输出到一半（已输出 " +
		itoa(len([]rune(lc.partialArgs))) + " 字符）。\n请重新完整地发出这次工具调用——arguments 必须是完整合法的 JSON（与上面已输出的内容一致），不要省略、不要解释。"
	if lc.attempts > 0 {
		prompt += "\n注意：上一次续写的回复仍没有给出完整的 tool_calls；请直接调用 " + lc.name + " 工具，并在 arguments 中输出完整、合法的 JSON。"
	}
	msgs = append(msgs, Message{Role: RoleUser, Content: prompt})
	return msgs
}

// takeLengthContinueBudget 续写预算——一轮内超限则中止报错（防输出永远被截断的死循环）。
// 返回 false = 预算用尽（已设错并走 abortRoundError）。
func (s *Session) takeLengthContinueBudget() bool {
	r := s.roundState()
	r.mu.Lock()
	if r.lengthContinueCount >= lengthContinueMaxRounds {
		count := r.lengthContinueCount
		r.llmError = true
		r.llmErrorText = "ERR|LENGTH_TRUNCATED|输出连续达到上限（本轮已续写 " + itoa(count) + " 次仍被截断）——本轮中止"
		r.mu.Unlock()
		s.abortRoundError()
		return false
	}
	r.lengthContinueCount++
	r.mu.Unlock()
	return true
}

// startToolCallLengthContinue 输出达上限截断的 tool_calls 续写——落状态 + 发续写请求。
func (s *Session) startToolCallLengthContinue(toolCalls, reasoning, gapText string) {
	if !s.takeLengthContinueBudget() {
		return
	}
	r := s.roundState()

	id, name, args, ok := lengthContinueTarget(toolCalls)
	if !ok {
		r.mu.Lock()
		r.llmError = true
		r.llmErrorText = "ERR|TOOLCALL_ARGS_INVALID|工具调用参数不是合法 JSON——不落前文，本轮中止"
		r.mu.Unlock()
		s.abortRoundError()
		return
	}
	lc := &lengthContinueState{id: id, name: name, partialArgs: args, reasoning: reasoning}
	lc.messages = s.buildLengthContinueMessages(lc)
	r.mu.Lock()
	r.lengthContinue = lc
	r.mu.Unlock()
	// 截断轮正文（工具轮间隙文本）落视图——同正常工具轮 seal（空不写）
	if s.Views != nil && gapText != "" {
		s.Views.AppendGapText(gapText, s.ViewTimestamp())
	}
	logAt(LogModuleHost, 2, "输出达上限截断（finish_reason=length）——工具 "+name+" arguments 已输出 "+
		itoa(len([]rune(args)))+" 字符；不落前文，改发续写请求", LogCategoryLLM)
	s.retryEmptyReply("输出达上限截断（finish_reason=length）——保留已生成内容，续写剩余")
}

// pumpLengthContinue 续写响应收口——成功（合法 tool_calls / 可拼成合法参数）则按正常工具决策进入工具批；
// 否则再续一次（attempts 达上限 → 中止报错，不落坏前文）。
func (s *Session) pumpLengthContinue(lc *lengthContinueState, resultText, toolCalls string) {
	r := s.roundState()
	// 1) 模型重新给出了合法 tool_calls —— 续写成功
	if toolCalls != "" && toolCallsArgumentsValid(toolCalls) {
		r.mu.Lock()
		r.lengthContinue = nil
		r.mu.Unlock()
		s.commitToolCallDecision(toolCalls, lc.reasoning, "", true)
		return
	}
	// 2) 文本续写——前缀 + 续写拼成合法 JSON 时合成 tool_call
	if toolCalls == "" && strings.TrimSpace(resultText) != "" {
		merged := strings.TrimSpace(lc.partialArgs + resultText)
		if json.Valid([]byte(merged)) {
			r.mu.Lock()
			r.lengthContinue = nil
			r.mu.Unlock()
			s.commitToolCallDecision(buildLengthContinueToolCalls(lc.id, lc.name, merged), lc.reasoning, "", true)
			return
		}
	}
	// 3) 仍未得到完整工具调用——再续一次（达上限即中止）
	lc.attempts++
	if lc.attempts >= lengthContinueMaxAttempts {
		r.mu.Lock()
		r.lengthContinue = nil
		r.llmError = true
		r.llmErrorText = "ERR|LENGTH_TRUNCATED|输出达上限截断后续写 " + itoa(lc.attempts) +
			" 次仍无完整工具调用（工具 " + lc.name + "）——本轮中止"
		r.mu.Unlock()
		s.abortRoundError()
		return
	}
	lc.messages = s.buildLengthContinueMessages(lc)
	s.retryEmptyReply("输出达上限截断——续写第 " + itoa(lc.attempts+1) + " 次")
}

// commitToolCallDecision 工具决策落前文并进入工具批——正常路径与截断续写成功路径共用。
//
// reasoning / gapText 显式传入（续写成功时用截断轮原文；正常路径传本轮累计）。
func (s *Session) commitToolCallDecision(toolCalls, reasoning, gapText string, reasonPersisted bool) {
	// 停机态——工具决策不再发出（本次决策丢弃：不落 assistant(tool_calls)，续跑重新决策；
	// 落进去会留孤儿 tool_calls——部分端点对无结果的工具声明直接报错）
	if s.freezeForRestart("工具决策处冻结（不启动新工具批，本次决策丢弃）") {
		return
	}
	r := s.roundState()
	msg := s.Context.AddAssistantToolCalls(toolCalls, reasoning)
	if msg != nil {
		s.appendStoredMessage(*msg)
		if s.Views != nil {
			s.Views.OnAssistantToolCallsWith(*msg, s.Context.Count()-1, s.takeReasonDuration(), reasonPersisted)
		}
		r.mu.Lock()
		r.contentSealed = true
		r.mu.Unlock()
	}
	s.Timeback.NoteEvent()
	// 工具轮 seal——视图层补 gap text 块（全量外观真源：前端历史 / QQBot 转发消费）；空文本不写
	// 口径对齐 C# ChatSession.cs:2888-2892（先于 SealReasonStream——实时序：间隙文本在思考块收口前落盘）
	if s.Views != nil && gapText != "" {
		s.Views.AppendGapText(gapText, s.ViewTimestamp())
	}
	// 思考段整块——工具轮 seal：离开 think 态（内容由持久区 reason 块承载）；临时区留给 toolrun 覆盖
	s.sealReasonStream()
	// 工具决策流整块——工具决策收口（live toolcallsse → 持久 toolcalls 块）；同刻临时区归空
	s.sealToolCallsLive()
	s.enterPhase(PhaseRun)
	s.enterToolBatch(toolCalls)
	// A196 临时区——工具运行态：未完成工具卡数组入 context（派发即写；完成即减）
	s.refreshToolLive()
}
