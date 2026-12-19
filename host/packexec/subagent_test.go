package packexec

import (
	"strings"
	"testing"
)

// TestSubagentLocal 子代理本地子会话——注入 Subagent 回调后 spawn 回结果、清单可查；未注入具名未接。
func TestSubagentLocal(t *testing.T) {
	ex := New(Config{Pack: "claude-code", Subagent: func(prompt string) string { return "子会话回复: " + prompt }})
	out, ok := ex.Exec("Agent", `{"prompt":"查一下版本","description":"check"}`)
	if !ok || !strings.Contains(out, "子会话回复: 查一下版本") || !strings.Contains(out, "agent-1") {
		t.Fatalf("claude-code Agent 子代理回执不符: ok=%v out=%q", ok, out)
	}
	out, ok = ex.Exec("ListAgents", `{}`)
	if !ok || !strings.Contains(out, "agent-1") {
		t.Fatalf("ListAgents 应列出子代理: ok=%v out=%q", ok, out)
	}

	ex2 := New(Config{Pack: "dsh"})
	out, ok = ex2.Exec("subagent", `{"prompt":"x"}`)
	if !ok || !strings.HasPrefix(out, "ERR|TOOLPACK_UNSUPPORTED|") {
		t.Fatalf("未注入子会话应具名未接: ok=%v out=%q", ok, out)
	}

	ex3 := New(Config{Pack: "codex-cli", Subagent: func(prompt string) string { return "ok:" + prompt }})
	out, ok = ex3.Exec("multi_agent_v1__spawn_agent", `{"message":"查目录"}`)
	if !ok || !strings.Contains(out, "ok:查目录") {
		t.Fatalf("codex-cli spawn_agent 回执不符: ok=%v out=%q", ok, out)
	}
}
