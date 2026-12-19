package session

import (
	"strings"
	"testing"
)

// TestPackToolNotice 工具包模式——包内工具只有声明没有执行面：批启动直接回具名 ERR，不进 OA（不等超时）。
func TestPackToolNotice(t *testing.T) {
	sess, _ := newRoundTestSession(t)
	office := &fakeOffice{}
	sess.SetToolOffice(office)
	sess.SetAuthorizer(func(name string) bool { return name == "Bash" })
	sess.SetPackToolNotice(func(name string) string {
		return "ERR|TOOLPACK_SCHEMA_ONLY|工具包 claude-code 的 " + name + " 只有声明（schema）、执行面未接入"
	})
	sess.SetStreamer(&fakeStreamer{scripts: [][]StreamEvent{
		{
			{Kind: StreamToolCalls, Text: `[{"id":"1","type":"function","function":{"name":"Bash","arguments":"{\"command\":\"ls\"}"}}]`},
			{Kind: StreamDone},
		},
		{
			{Kind: StreamText, Text: "完成"},
			{Kind: StreamDone},
		},
	}})
	if !sess.PostUser("看目录", "user", "", "") {
		t.Fatal("用户消息未受理")
	}
	pumpUntilIdle(t, sess)

	if len(office.posted) != 0 {
		t.Fatalf("工具包模式不应进 OA 工单: %+v", office.posted)
	}
	got := lastToolResult(sess)
	if !strings.HasPrefix(got, "ERR|TOOLPACK_SCHEMA_ONLY|") || !strings.Contains(got, " claude-code ") || !strings.Contains(got, " Bash ") {
		t.Fatalf("工具包回执不符: %q", got)
	}
}

// TestPackToolNoticeCleared 切回 mau——回执面置 nil 后回到 OA 路径（不残留工具包拦截）。
func TestPackToolNoticeCleared(t *testing.T) {
	sess, _ := newRoundTestSession(t)
	office := &fakeOffice{script: []ToolOfficeState{{Status: 2, ClaimFrame: 1, Result: "回执正文", HasResult: true}}}
	sess.SetToolOffice(office)
	sess.SetPackToolNotice(func(name string) string { return "ERR|TOOLPACK_SCHEMA_ONLY|x" })
	sess.SetPackToolNotice(nil)
	sess.SetStreamer(&fakeStreamer{scripts: [][]StreamEvent{
		{
			{Kind: StreamToolCalls, Text: `[{"id":"1","type":"function","function":{"name":"text-read","arguments":"{\"path\":\"a.txt\"}"}}]`},
			{Kind: StreamDone},
		},
		{
			{Kind: StreamText, Text: "完成"},
			{Kind: StreamDone},
		},
	}})
	if !sess.PostUser("读文件", "user", "", "") {
		t.Fatal("用户消息未受理")
	}
	pumpUntilIdle(t, sess)
	if len(office.posted) != 1 {
		t.Fatalf("清掉回执面后应回到 OA 工单: %+v", office.posted)
	}
	if got := lastToolResult(sess); got != "回执正文" {
		t.Fatalf("OA 回执应回填: %q", got)
	}
}

// TestPackToolExec 工具包原生执行面——包内工具直接取原生结果（不进 OA）；未处理的落回执兜底。
func TestPackToolExec(t *testing.T) {
	sess, _ := newRoundTestSession(t)
	office := &fakeOffice{}
	sess.SetToolOffice(office)
	sess.SetAuthorizer(func(name string) bool { return name == "Bash" || name == "Read" })
	sess.SetPackToolExec(func(name, argsJSON string) (string, bool) {
		if name == "Bash" {
			return "原生结果: " + argsJSON, true
		}
		return "", false
	})
	sess.SetPackToolNotice(func(name string) string { return "ERR|TOOLPACK_SCHEMA_ONLY|" + name })
	sess.SetStreamer(&fakeStreamer{scripts: [][]StreamEvent{
		{
			{Kind: StreamToolCalls, Text: `[{"id":"1","type":"function","function":{"name":"Bash","arguments":"{\"command\":\"echo hi\"}"}}]`},
			{Kind: StreamDone},
		},
		{
			{Kind: StreamToolCalls, Text: `[{"id":"2","type":"function","function":{"name":"Read","arguments":"{\"file_path\":\"x\"}"}}]`},
			{Kind: StreamDone},
		},
		{
			{Kind: StreamText, Text: "完成"},
			{Kind: StreamDone},
		},
	}})
	if !sess.PostUser("跑命令", "user", "", "") {
		t.Fatal("用户消息未受理")
	}
	pumpUntilIdle(t, sess)

	if len(office.posted) != 0 {
		t.Fatalf("工具包模式不应进 OA 工单: %+v", office.posted)
	}
	msgs := sess.Context.Messages()
	foundBash, foundRead := false, false
	for _, m := range msgs {
		if m.Role != RoleTool {
			continue
		}
		if strings.HasPrefix(m.Content, "原生结果: ") && strings.Contains(m.Content, "echo hi") {
			foundBash = true
		}
		if strings.HasPrefix(m.Content, "ERR|TOOLPACK_SCHEMA_ONLY|Read") {
			foundRead = true
		}
	}
	if !foundBash {
		t.Fatalf("原生执行结果未回填: %+v", msgs)
	}
	if !foundRead {
		t.Fatalf("未处理工具应落回执兜底: %+v", msgs)
	}
}
