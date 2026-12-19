package main

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"cathome5/host/llm"
	"cathome5/host/session"
	"cathome5/host/toolpack"
)

// subToolCall 是一条 OpenAI wire 形态的工具调用（与 session.ToolCallsJSON 同形）。
type subToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// packSubagentLoop 本地子代理执行面（不用外部服务）：以同一 LLM 客户端开一段独立
// 子会话，用本包 tools 声明做多轮工具循环（上限 6 轮），返回最终文本。
//
// 每轮：Stream(messages, tools) → 收 text / tool_calls；无工具调用即返回文本；
// 有工具调用 → 逐个走本包 Executor.Exec → 结果作为 RoleTool 追加 → 下一轮。
func packSubagentLoop(client *llm.Client, packID string, exec func(name, argsJSON string) (string, bool)) func(prompt string) string {
	return func(prompt string) string {
		if client == nil {
			return "ERR|SUBAGENT_NO_LLM|宿主未配置 LLM 客户端"
		}
		pack, ok := toolpack.Lookup(packID)
		if !ok {
			return "ERR|SUBAGENT_NO_PACK|包 " + packID + " 不在 toolpacks.json"
		}
		specs := make([]session.ToolSpec, 0, len(pack.Tools))
		for _, t := range pack.Tools {
			specs = append(specs, session.ToolSpec{Name: t.Name, Description: t.Description, ParametersJSON: string(t.Parameters)})
		}
		msgs := []session.Message{{Role: session.RoleUser, Content: prompt}}
		const maxRounds = 6
		for round := 0; round < maxRounds; round++ {
			var text strings.Builder
			toolCalls := ""
			errText := ""
			ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
			client.Stream(ctx, msgs, specs, "", func(ev llm.Event) {
				switch ev.Kind {
				case llm.EventText:
					text.WriteString(ev.Text)
				case llm.EventToolCalls:
					toolCalls = ev.Text
				case llm.EventError:
					errText = ev.Text
				}
			})
			cancel()
			if strings.TrimSpace(toolCalls) == "" {
				if errText != "" && strings.TrimSpace(text.String()) == "" {
					return errText
				}
				return text.String()
			}
			var calls []subToolCall
			if err := json.Unmarshal([]byte(toolCalls), &calls); err != nil || len(calls) == 0 {
				if strings.TrimSpace(text.String()) != "" {
					return text.String()
				}
				return "ERR|SUBAGENT_BAD_TOOLCALLS|子代理工具调用不可解析"
			}
			msgs = append(msgs, session.Message{Role: session.RoleAssistant, Content: text.String(), ToolCallsJSON: toolCalls})
			for _, call := range calls {
				args := strings.TrimSpace(call.Function.Arguments)
				if args == "" {
					args = "{}"
				}
				result, handled := exec(call.Function.Name, args)
				if !handled {
					result = "ERR|TOOLPACK_UNSUPPORTED|子代理内未知工具: " + call.Function.Name
				}
				msgs = append(msgs, session.Message{
					Role: session.RoleTool, ToolCallID: call.ID, ToolName: call.Function.Name, Content: result,
				})
			}
		}
		return "ERR|SUBAGENT_MAX_ROUNDS|子代理工具循环超过 " + "6" + " 轮上限"
	}
}
