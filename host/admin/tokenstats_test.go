package admin

// Token 用量统计面单测（A389）——按猫按日聚合 / 坏行计数 / 显示名 / 读端点缓存与手动重算。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"cathome5/host/config"
)

// writeFileUnder 在 root 下建目录并写文件（测试脚手架）。
func writeFileUnder(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写文件失败: %v", err)
	}
}

// TestBuildTokenStatsJSON 聚合——两猫两日 + 坏行 + 显示名 + 合计。
func TestBuildTokenStatsJSON(t *testing.T) {
	root := t.TempDir()
	writeFileUnder(t, root, filepath.Join("tokennumber", "cat-a", "20261201.jsonl"),
		`{"ts":100,"round":0,"req":1,"prompt":10,"completion":2,"cacheHit":3,"miss":7}`+"\n"+
			`{"ts":200,"round":0,"req":2,"prompt":20,"completion":4,"cacheHit":0,"miss":20}`+"\n")
	writeFileUnder(t, root, filepath.Join("tokennumber", "cat-a", "20261202.jsonl"),
		`{"ts":300,"round":1,"req":1,"prompt":5,"completion":1,"cacheHit":0,"miss":5}`+"\n")
	writeFileUnder(t, root, filepath.Join("tokennumber", "cat-b", "20261202.jsonl"),
		"坏行\n"+`{"ts":400,"round":0,"req":1,"prompt":8,"completion":2,"cacheHit":1,"miss":7}`+"\n")
	if err := config.SaveCatCfg(filepath.Join(root, "sessions", "cat-a", "cat.cfg"),
		&config.CatCfg{ID: "cat-a", DisplayName: "猫甲"}); err != nil {
		t.Fatalf("写 cat.cfg 失败: %v", err)
	}

	var result tokenStatsResult
	if err := json.Unmarshal([]byte(BuildTokenStatsJSON(root)), &result); err != nil {
		t.Fatalf("快照 JSON 解析失败: %v", err)
	}
	if !result.OK {
		t.Fatalf("ok 应为 true: %+v", result)
	}
	if result.BadLines != 1 {
		t.Fatalf("坏行应计 1: %d", result.BadLines)
	}
	if len(result.Cats) != 2 || result.Cats[0].CatKey != "cat-a" || result.Cats[1].CatKey != "cat-b" {
		t.Fatalf("cats 不符: %+v", result.Cats)
	}
	catA := result.Cats[0]
	if catA.DisplayName != "猫甲" {
		t.Fatalf("显示名不符: %q", catA.DisplayName)
	}
	if catA.Requests != 3 || catA.Prompt != 35 || catA.Completion != 7 || catA.CacheHit != 3 || catA.Miss != 32 {
		t.Fatalf("cat-a 聚合不符: %+v", catA)
	}
	if len(catA.Days) != 2 || catA.Days[0].Day != "20261201" || catA.Days[0].Requests != 2 || catA.Days[0].LastTs != 200 {
		t.Fatalf("cat-a 按日不符: %+v", catA.Days)
	}
	catB := result.Cats[1]
	if catB.Requests != 1 || catB.DisplayName != "" {
		t.Fatalf("cat-b 不符: %+v", catB)
	}
	if result.Totals.Requests != 4 || result.Totals.Prompt != 43 || result.Totals.Completion != 9 ||
		result.Totals.CacheHit != 4 || result.Totals.Miss != 39 {
		t.Fatalf("totals 不符: %+v", result.Totals)
	}
	// 目录缺失 = 空快照（首启无用量）
	var empty tokenStatsResult
	if err := json.Unmarshal([]byte(BuildTokenStatsJSON(filepath.Join(root, "nope"))), &empty); err != nil {
		t.Fatalf("空快照解析失败: %v", err)
	}
	if !empty.OK || len(empty.Cats) != 0 || empty.Totals.Requests != 0 {
		t.Fatalf("空快照不符: %+v", empty)
	}
}

// TestTokenStatsHandlers 读端点与手动重算——先重算锁定本测试数据根（包级缓存 TTL 60 s 跨测试共享）。
func TestTokenStatsHandlers(t *testing.T) {
	deps, root := newTestDeps(t)
	writeFileUnder(t, root, filepath.Join("tokennumber", "majordomo", "20261203.jsonl"),
		`{"ts":1,"round":0,"req":1,"prompt":9,"completion":2,"cacheHit":1,"miss":8}`+"\n")

	rec := do(t, deps, "POST", "/api/v1/token-stats/refresh", "")
	if rec.Code != 200 {
		t.Fatalf("重算状态码 = %d", rec.Code)
	}
	var refreshed tokenStatsResult
	if err := json.Unmarshal(rec.Body.Bytes(), &refreshed); err != nil {
		t.Fatalf("重算响应解析失败: %v: %s", err, rec.Body.String())
	}
	if !refreshed.OK || refreshed.Totals.Requests != 1 || len(refreshed.Cats) != 1 {
		t.Fatalf("重算快照不符: %+v", refreshed)
	}
	if refreshed.Cats[0].DisplayName != "主干" {
		t.Fatalf("显示名应读 cat.cfg（主干）: %q", refreshed.Cats[0].DisplayName)
	}

	rec = do(t, deps, "GET", "/api/v1/token-stats", "")
	if rec.Code != 200 {
		t.Fatalf("读取状态码 = %d", rec.Code)
	}
	var cached tokenStatsResult
	if err := json.Unmarshal(rec.Body.Bytes(), &cached); err != nil {
		t.Fatalf("读取响应解析失败: %v", err)
	}
	if cached.Totals.Prompt != 9 || cached.Totals.Miss != 8 {
		t.Fatalf("读取快照不符: %+v", cached.Totals)
	}
}
