package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestApplyInjectRefresh 注入面热刷新——新 system 落前文 + 前文落盘重写 + 留档头改写 + 报告换新 + 巡检不回滚。
func TestApplyInjectRefresh(t *testing.T) {
	dir := t.TempDir()
	ctx := NewContext()
	store := NewSessionStore(filepath.Join(dir, "s.jsonl"))
	views := NewViewStore(filepath.Join(dir, "s.view.jsonl"))
	sess := NewSession("cat-r", ctx, store, views)
	full := NewFullContextStore(dir, "cat-r", ctx.Messages, func() int { return 3 }, func() float64 { return 0 })
	full.interval = 0
	sess.SetFullContext(full)
	sess.ctxPatrolInterval = 0

	// 旧注入面已在前文（system + 一条消息），留档已采集
	ctx.SetSystemPrompt("旧提示词")
	ctx.AddUserMessage("你好")
	full.Capture(true)

	// 注入刷新回调：新提示词 / 新报告 / 提示文案
	calls := 0
	old := InjectRefresher
	InjectRefresher = func(s *Session) (string, string, string) {
		calls++
		if calls == 1 {
			return "新提示词：Base 已更新", `{"total":1}`, "（系统自动 · 注入面实时刷新）测试提示"
		}
		return "", "", ""
	}
	defer func() { InjectRefresher = old }()

	sess.applyInjectRefresh()

	if got := ctx.SystemPrompt(); got != "新提示词：Base 已更新" {
		t.Fatalf("system 未替换: %q", got)
	}
	msgs := ctx.Messages()
	if len(msgs) != 2 || msgs[0].Role != RoleSystem || msgs[0].Content != "新提示词：Base 已更新" {
		t.Fatalf("前文首条 system 不符: %+v", msgs)
	}
	if got := views.GetInjectReport(); got != `{"total":1}` {
		t.Fatalf("注入报告未换新: %q", got)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "s.jsonl"))
	if err != nil {
		t.Fatalf("读前文落盘失败: %v", err)
	}
	if !strings.Contains(string(raw), "新提示词") {
		t.Fatalf("前文 jsonl 未重写: %s", raw)
	}
	if sess.Pending == nil {
		t.Fatal("待处理队列未就绪")
	}
	batch := sess.Pending.TakeAll(false)
	if len(batch) != 1 || !strings.Contains(batch[0].Content, "注入面实时刷新") {
		t.Fatalf("提示未入队: %+v", batch)
	}

	// 巡检按新头比对——不回滚成旧 system、不改前文条数
	after := sess.PatrolFullContext(ctx.Messages())
	if after[0].Content != "新提示词：Base 已更新" {
		t.Fatalf("巡检把新 system 打回了旧版: %q", after[0].Content)
	}
	if len(after) != 2 {
		t.Fatalf("巡检改动了前文条数: %d", len(after))
	}

	// 回调无新词 → 零动作
	sess.applyInjectRefresh()
	if got := ctx.SystemPrompt(); got != "新提示词：Base 已更新" {
		t.Fatalf("无变化时 system 不应改: %q", got)
	}
}

// TestApplyInjectRefreshSamePromptNoop 回调给的提示词与当前 system 相同 → 零动作（不重写不破缓存）。
func TestApplyInjectRefreshSamePromptNoop(t *testing.T) {
	dir := t.TempDir()
	ctx := NewContext()
	views := NewViewStore(filepath.Join(dir, "s.view.jsonl"))
	sess := NewSession("cat-n", ctx, nil, views)
	ctx.SetSystemPrompt("原样提示词")

	old := InjectRefresher
	InjectRefresher = func(s *Session) (string, string, string) {
		return "原样提示词", `{"total":9}`, "不应入队"
	}
	defer func() { InjectRefresher = old }()

	before := ctx.LastChangeAt()
	sess.applyInjectRefresh()
	if ctx.LastChangeAt() != before {
		t.Fatal("同词刷新不应触发前文变动")
	}
	if views.GetInjectReport() != "" {
		t.Fatalf("同词刷新不应换报告: %q", views.GetInjectReport())
	}
	if batch := sess.Pending.TakeAll(false); len(batch) != 0 {
		t.Fatalf("同词刷新不应入队: %+v", batch)
	}
}
