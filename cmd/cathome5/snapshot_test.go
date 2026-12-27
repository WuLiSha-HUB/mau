package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cathome5/host/llm"
	"cathome5/host/session"
)

// newSnapshotTestInst 构造一只最小可快照的猫（内存会话 + 空 LLM 客户端——Params 全默认）。
func newSnapshotTestInst(dataRoot, cat string) *catInstance {
	ctx := session.NewContext()
	sess := session.NewSession(cat, ctx, nil, nil)
	sess.SetDisplayName(cat)
	wiring := &sessionWiring{Session: sess, CatID: cat, DisplayName: cat, Client: &llm.Client{}}
	return &catInstance{id: cat, displayName: cat, session: sess, wiring: wiring}
}

// TestSnapshotStampAndPath 快照文件名——时戳取会话创建时刻（yyyyMMdd_HHmmss），
// 落 sessions_ctx/<cat>_<stamp>.json；旧命名 <cat>_<sessionId>.snapshot.json 另给路径。
func TestSnapshotStampAndPath(t *testing.T) {
	root := t.TempDir()
	snap := &sessionSnapshot{
		Cat:       "cat-a",
		CreatedAt: time.Date(2026, 12, 27, 12, 56, 1, 0, time.Local).UnixMilli(),
		SavedAt:   time.Date(2026, 12, 27, 13, 0, 0, 0, time.Local).UnixMilli(),
	}
	if got := snapshotStamp(snap); got != "20261227_125601" {
		t.Fatalf("stamp 应取 CreatedAt: %q", got)
	}
	want := filepath.Join(root, "sessions_ctx", "cat-a_20261227_125601.json")
	if got := snapshotPath(root, "cat-a", "20261227_125601"); got != want {
		t.Fatalf("路径不符: %q", got)
	}
	// CreatedAt 缺失 → 回落 SavedAt
	if got := snapshotStamp(&sessionSnapshot{SavedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.Local).UnixMilli()}); got != "20260102_030405" {
		t.Fatalf("CreatedAt 缺失应回落 SavedAt: %q", got)
	}
	if got := legacySnapshotPath(root, "cat-a", "639339417188948846"); got != filepath.Join(root, "sessions_ctx", "cat-a_639339417188948846.snapshot.json") {
		t.Fatalf("旧命名路径不符: %q", got)
	}
}

// TestWriteSnapshotHashSkipAndLegacyCleanup 写快照——内容不变不重写（mtime 不动），
// 内容一变即写；写新名顺手清旧命名（<cat>_<sessionId>.snapshot.json）。
func TestWriteSnapshotHashSkipAndLegacyCleanup(t *testing.T) {
	root := t.TempDir()
	snap := &sessionSnapshot{
		V: 1, SavedAt: time.Date(2026, 12, 27, 13, 0, 0, 0, time.Local).UnixMilli(),
		Cat: "cat-w", DisplayName: "快照猫", SessionID: "639339417188948846",
		CreatedAt: time.Date(2026, 12, 27, 12, 56, 1, 0, time.Local).UnixMilli(),
		Body:      `{"model":"high"}`,
		Messages:  []session.Message{},
		Tools:     []session.ToolSpec{},
	}
	legacy := legacySnapshotPath(root, snap.Cat, snap.SessionID)
	if err := os.MkdirAll(filepath.Dir(legacy), 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	if err := os.WriteFile(legacy, []byte(`{"v":0}`), 0o644); err != nil {
		t.Fatalf("写旧命名失败: %v", err)
	}

	path, wrote := writeSnapshot(root, snap)
	if !wrote {
		t.Fatal("首次写盘应落盘")
	}
	if path != snapshotPath(root, snap.Cat, snapshotStamp(snap)) {
		t.Fatalf("落盘名不符: %q", path)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("快照文件未在盘: %v", err)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("旧命名应被清掉: %v", err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}

	// 内容不变 → 不重写（mtime 不变）
	time.Sleep(20 * time.Millisecond)
	if _, wrote2 := writeSnapshot(root, snap); wrote2 {
		t.Fatal("内容未变不应重写")
	}
	after, _ := os.Stat(path)
	if !after.ModTime().Equal(before.ModTime()) {
		t.Fatalf("内容未变不应改 mtime: %v → %v", before.ModTime(), after.ModTime())
	}

	// 内容变 → 重写
	snap.Body = `{"model":"low"}`
	if _, wrote3 := writeSnapshot(root, snap); !wrote3 {
		t.Fatal("内容变化应重写")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读回失败: %v", err)
	}
	var round sessionSnapshot
	if err := json.Unmarshal(raw, &round); err != nil {
		t.Fatalf("快照应为合法 JSON: %v", err)
	}
	if round.Body != `{"model":"low"}` {
		t.Fatalf("新内容未落盘: %q", round.Body)
	}
	if round.Cat != "cat-w" || round.SessionID != "639339417188948846" {
		t.Fatalf("快照字段未保留: %+v", round)
	}
}

// TestSnapshotSignatureChangesOnlyOnRealChange 便宜指纹——未变同签名；本地件改 / 前文改 → 签名变。
func TestSnapshotSignatureChangesOnlyOnRealChange(t *testing.T) {
	root := t.TempDir()
	inst := newSnapshotTestInst(root, "cat-sig")
	catDir := filepath.Join(root, "sessions", "cat-sig")
	if err := os.MkdirAll(catDir, 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	cfgPath := filepath.Join(catDir, "cat.cfg")
	if err := os.WriteFile(cfgPath, []byte("a=1\n"), 0o644); err != nil {
		t.Fatalf("写 cat.cfg 失败: %v", err)
	}
	first := snapshotSignature(root, inst)
	if second := snapshotSignature(root, inst); second != first {
		t.Fatalf("未变应同签名:\n%q\n%q", first, second)
	}
	// 本地件变 → 签名变
	if err := os.WriteFile(cfgPath, []byte("a=1\nb=2\n"), 0o644); err != nil {
		t.Fatalf("改 cat.cfg 失败: %v", err)
	}
	if got := snapshotSignature(root, inst); got == first {
		t.Fatal("本地件变动应改签名")
	}
	// 前文变 → 签名变
	inst2 := newSnapshotTestInst(root, "cat-sig2")
	before := snapshotSignature(root, inst2)
	inst2.session.Context.ReplaceMessages([]session.Message{{Role: 1, Content: "你好"}})
	if got := snapshotSignature(root, inst2); got == before {
		t.Fatal("前文变动应改签名")
	}
}

// TestArchiveEventPayload SSE archive 事件载荷——file / cat / savedAt 三字段 JSON。
func TestArchiveEventPayload(t *testing.T) {
	raw := archiveEventPayload("cat-a_20261227_125601.json", "cat-a", 1798345787417)
	var out struct {
		File    string `json:"file"`
		Cat     string `json:"cat"`
		SavedAt int64  `json:"savedAt"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("载荷应为合法 JSON: %v (%s)", err, raw)
	}
	if out.File != "cat-a_20261227_125601.json" || out.Cat != "cat-a" || out.SavedAt != 1798345787417 {
		t.Fatalf("载荷不符: %+v", out)
	}
}

// TestSweepSnapshotsWritesAndSkipsUnchanged 扫一轮——写盘成功回调一次；无变化跳过不写不回调；前文变再写。
func TestSweepSnapshotsWritesAndSkipsUnchanged(t *testing.T) {
	root := t.TempDir()
	inst := newSnapshotTestInst(root, "cat-sweep")
	var saved []string
	onSaved := func(file, cat string, savedAt int64) {
		saved = append(saved, file)
	}
	// 空猫 / 无接线猫一律跳过（不 panic、不回调）
	sweepSnapshots(root, []*catInstance{nil, {id: "no-session"}, inst}, onSaved)
	if len(saved) != 1 {
		t.Fatalf("应回调 1 次: %v", saved)
	}
	if !strings.HasPrefix(saved[0], "cat-sweep_") || !strings.HasSuffix(saved[0], ".json") {
		t.Fatalf("落盘名不符: %q", saved[0])
	}
	if _, err := os.Stat(filepath.Join(root, "sessions_ctx", saved[0])); err != nil {
		t.Fatalf("快照文件未在盘: %v", err)
	}
	// 第二拍：无变化 → 跳过（不写、不回调）
	sweepSnapshots(root, []*catInstance{inst}, onSaved)
	if len(saved) != 1 {
		t.Fatalf("无变化不应再回调: %v", saved)
	}
	// 前文变 → 再写一次（同一文件覆盖）
	inst.session.Context.ReplaceMessages([]session.Message{{Role: 1, Content: "hi"}})
	sweepSnapshots(root, []*catInstance{inst}, onSaved)
	if len(saved) != 2 {
		t.Fatalf("前文变应再写一次: %v", saved)
	}
	if saved[0] != saved[1] {
		t.Fatalf("同一会话应覆盖同一文件: %v", saved)
	}
}
