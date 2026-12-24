package session

import (
	"strings"
	"testing"
)

// TestToolCallsArgumentsValid 工具调用参数字面量合法性校验。
func TestToolCallsArgumentsValid(t *testing.T) {
	valid := `[{"id":"c1","type":"function","function":{"name":"time","arguments":"{}"}}]`
	if !toolCallsArgumentsValid(valid) {
		t.Fatal("合法参数被误判")
	}
	bad := `[{"id":"c1","type":"function","function":{"name":"text-write","arguments":"{\"content\": \"abc"}}]`
	if toolCallsArgumentsValid(bad) {
		t.Fatal("截断参数应判非法")
	}
	if toolCallsArgumentsValid("") || toolCallsArgumentsValid("not-json") {
		t.Fatal("空 / 非 JSON 应判非法")
	}
}

// lengthContinueBadToolCalls 截断的 tool_calls 声明（time 的 arguments 是半个对象 {"a":）。
const lengthContinueBadToolCalls = `[{"id":"c1","type":"function","function":{"name":"time","arguments":"{\"a\":"}}]`

// lengthContinueCutScript 截断轮脚本——决策流增量 + 非法 tool_calls + finish_reason=length。
func lengthContinueCutScript() []StreamEvent {
	return []StreamEvent{
		{Kind: StreamToolCallsStart},
		{Kind: StreamToolCallsDelta, Text: `[{"index":0,"name":"time","arguments":"{\"a\":"}]`},
		{Kind: StreamToolCalls, Text: lengthContinueBadToolCalls},
		{Kind: StreamFinish, Text: "length"},
		{Kind: StreamDone},
	}
}

// TestLengthContinueToolCallsSuccess 输出达上限截断 → 不落坏 tool_calls → 续写得到合法 tool_calls → 工具批 → 收尾。
func TestLengthContinueToolCallsSuccess(t *testing.T) {
	sess, _ := newRoundTestSession(t)
	sess.AttachView()
	streamer := &fakeStreamer{scripts: [][]StreamEvent{
		lengthContinueCutScript(),
		{
			{Kind: StreamToolCallsStart},
			{Kind: StreamToolCallsDelta, Text: `[{"index":0,"name":"time","arguments":"{}"}]`},
			{Kind: StreamToolCalls, Text: `[{"id":"c2","type":"function","function":{"name":"time","arguments":"{}"}}]`},
			{Kind: StreamFinish, Text: "tool_calls"},
			{Kind: StreamDone},
		},
		{
			{Kind: StreamText, Text: "完成"},
			{Kind: StreamDone},
		},
	}}
	sess.SetStreamer(streamer)
	sess.PostUser("hi", "user", "", "")
	pumpUntilIdle(t, sess)

	if streamer.calls != 3 {
		t.Fatalf("应发 3 次请求（截断轮 + 续写轮 + 最终轮），实际 %d", streamer.calls)
	}
	if len(streamer.contexts) < 2 {
		t.Fatalf("续写请求未捕获: %d", len(streamer.contexts))
	}
	cont := streamer.contexts[1]
	if len(cont) < 2 {
		t.Fatalf("续写消息过短: %d", len(cont))
	}
	// 续写请求末尾 = 临时 assistant（已输出片段）+ 续写 user 提示
	asst := cont[len(cont)-2]
	usr := cont[len(cont)-1]
	if asst.Role != RoleAssistant || asst.Content != `{"a":` {
		t.Fatalf("临时 assistant 片段不符: role=%d content=%q", asst.Role, asst.Content)
	}
	if usr.Role != RoleUser || !strings.Contains(usr.Content, "输出上限") || !strings.Contains(usr.Content, "time") {
		t.Fatalf("续写提示不符: %q", usr.Content)
	}
	// 坏 tool_calls 不得进前文；合法 tool_calls 应进前文
	for _, msg := range sess.Context.Messages() {
		if strings.Contains(msg.ToolCallsJSON, `"c1"`) {
			t.Fatalf("截断轮 tool_calls 进了前文: %s", msg.ToolCallsJSON)
		}
		if msg.ToolCallsJSON != "" && !toolCallsArgumentsValid(msg.ToolCallsJSON) {
			t.Fatalf("非法 tool_calls 进了前文: %s", msg.ToolCallsJSON)
		}
	}
	found := false
	for _, msg := range sess.Context.Messages() {
		if msg.Role == RoleAssistant && strings.Contains(msg.ToolCallsJSON, `"c2"`) {
			found = true
		}
	}
	if !found {
		t.Fatal("续写后的合法 tool_calls 未进前文")
	}
	// 工具已执行（time 内置）→ 最终回复
	msgs := sess.Context.Messages()
	last := msgs[len(msgs)-1]
	if last.Role != RoleAssistant || last.Content != "完成" {
		t.Fatalf("最终回复不符: %+v", last)
	}
	if count := countToolCallsBlocks(sess); count != 1 {
		t.Fatalf("视图 toolcalls 块数不符（续写成功后的工具决策）: %d", count)
	}
}

// TestLengthContinueTextMerge 续写返回的是文本——与前缀拼成合法 JSON 时合成 tool_call 进入工具批。
func TestLengthContinueTextMerge(t *testing.T) {
	sess, _ := newRoundTestSession(t)
	sess.AttachView()
	streamer := &fakeStreamer{scripts: [][]StreamEvent{
		lengthContinueCutScript(),
		{
			{Kind: StreamText, Text: `1}`},
			{Kind: StreamFinish, Text: "stop"},
			{Kind: StreamDone},
		},
		{
			{Kind: StreamText, Text: "完成"},
			{Kind: StreamDone},
		},
	}}
	sess.SetStreamer(streamer)
	sess.PostUser("hi", "user", "", "")
	pumpUntilIdle(t, sess)

	found := false
	for _, msg := range sess.Context.Messages() {
		if msg.Role == RoleAssistant && strings.Contains(msg.ToolCallsJSON, `"arguments":"{\"a\":1}"`) {
			found = true
		}
	}
	if !found {
		t.Fatal("文本续写拼接后的 tool_calls 未进前文")
	}
	msgs := sess.Context.Messages()
	if last := msgs[len(msgs)-1]; last.Role != RoleAssistant || last.Content != "完成" {
		t.Fatalf("最终回复不符: %+v", last)
	}
}

// TestLengthContinueExhaustedAborts 续写多次仍拿不到完整工具调用 → 中止报错，不落坏前文。
func TestLengthContinueExhaustedAborts(t *testing.T) {
	sess, _ := newRoundTestSession(t)
	sess.AttachView()
	stuck := []StreamEvent{
		{Kind: StreamText, Text: "x"},
		{Kind: StreamFinish, Text: "stop"},
		{Kind: StreamDone},
	}
	streamer := &fakeStreamer{scripts: [][]StreamEvent{
		lengthContinueCutScript(),
		stuck,
		stuck,
		stuck,
		stuck,
	}}
	sess.SetStreamer(streamer)
	sess.PostUser("hi", "user", "", "")
	pumpUntilIdle(t, sess)

	for _, msg := range sess.Context.Messages() {
		if msg.ToolCallsJSON != "" {
			t.Fatalf("中止后前文不应有 tool_calls: %s", msg.ToolCallsJSON)
		}
	}
	foundErr := false
	for _, block := range sess.Views.Blocks() {
		if block.RenderType == TypeError && strings.Contains(block.Payload, "LENGTH_TRUNCATED") {
			foundErr = true
		}
	}
	if !foundErr {
		t.Fatal("未落 LENGTH_TRUNCATED 错误块")
	}
	if sess.roundState().lengthContinue != nil {
		t.Fatal("lengthContinue 未清")
	}
}

// TestInvalidToolCallsAbortsWithoutLength 非 length 截断的非法 tool_calls——不落前文直接中止报错。
func TestInvalidToolCallsAbortsWithoutLength(t *testing.T) {
	sess, _ := newRoundTestSession(t)
	sess.AttachView()
	sess.SetStreamer(&fakeStreamer{scripts: [][]StreamEvent{{
		{Kind: StreamToolCalls, Text: lengthContinueBadToolCalls},
		{Kind: StreamFinish, Text: "stop"},
		{Kind: StreamDone},
	}}})
	sess.PostUser("hi", "user", "", "")
	pumpUntilIdle(t, sess)

	for _, msg := range sess.Context.Messages() {
		if msg.ToolCallsJSON != "" {
			t.Fatalf("非法 tool_calls 进了前文: %s", msg.ToolCallsJSON)
		}
	}
	foundErr := false
	for _, block := range sess.Views.Blocks() {
		if block.RenderType == TypeError && strings.Contains(block.Payload, "TOOLCALL_ARGS_INVALID") {
			foundErr = true
		}
	}
	if !foundErr {
		t.Fatal("未落 TOOLCALL_ARGS_INVALID 错误块")
	}
}

// TestLengthContinueTextPreservesAndResumes 正文被输出上限截断——保留已生成正文（同 STREAM_CLOSED 口径），
// 同上下文续写剩余（前文末尾 assistant 段 = 断点）。
func TestLengthContinueTextPreservesAndResumes(t *testing.T) {
	sess, _ := newRoundTestSession(t)
	sess.AttachView()
	streamer := &fakeStreamer{scripts: [][]StreamEvent{
		{
			{Kind: StreamReasoning, Text: "想"},
			{Kind: StreamText, Text: "前半"},
			{Kind: StreamFinish, Text: "length"},
			{Kind: StreamDone},
		},
		{
			{Kind: StreamText, Text: "后半"},
			{Kind: StreamFinish, Text: "stop"},
			{Kind: StreamDone},
		},
	}}
	sess.SetStreamer(streamer)
	sess.PostUser("hi", "user", "", "")
	pumpUntilIdle(t, sess)

	if streamer.calls != 2 {
		t.Fatalf("应发 2 次请求（截断轮 + 续写轮），实际 %d", streamer.calls)
	}
	if len(streamer.contexts) < 2 {
		t.Fatalf("续写请求未捕获: %d", len(streamer.contexts))
	}
	cont := streamer.contexts[1]
	lastCtx := cont[len(cont)-1]
	if lastCtx.Role != RoleAssistant || lastCtx.Content != "前半" {
		t.Fatalf("续写请求前文末尾应为已生成正文: role=%d content=%q", lastCtx.Role, lastCtx.Content)
	}
	var texts []string
	for _, msg := range sess.Context.Messages() {
		if msg.Role == RoleAssistant && msg.Content != "" {
			texts = append(texts, msg.Content)
		}
	}
	if strings.Join(texts, "|") != "前半|后半" {
		t.Fatalf("前文正文分段不符: %v", texts)
	}
}
