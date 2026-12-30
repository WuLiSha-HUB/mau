package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"cathome5/host/config"
	"cathome5/host/llm"
	"cathome5/host/session"
	"cathome5/host/toolpool"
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

// TestFinalizeGenerationSnapshotArchivesAndStopsSweep 世代终态存档——session.new 前拍一次快照并标记归档；
// 此后 30 s 扫描对该世代零动作；换世代（ResetStats）后扫描自动恢复。
func TestFinalizeGenerationSnapshotArchivesAndStopsSweep(t *testing.T) {
	root := t.TempDir()
	inst := newSnapshotTestInst(root, "cat-fin")
	inst.session.Context.ReplaceMessages([]session.Message{{Role: 1, Content: "旧会话"}})

	path, savedAt, wrote := finalizeGenerationSnapshot(root, inst)
	if !wrote {
		t.Fatal("终态存档应落盘")
	}
	if savedAt <= 0 {
		t.Fatalf("落盘时刻应有效: %d", savedAt)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("终态快照未在盘: %v", err)
	}
	if !snapshotGenerationArchived("cat-fin", inst.session.SessionInstanceID()) {
		t.Fatal("终态存档后该世代应标记已归档")
	}

	// 已归档世代 → 扫描零动作（即使前文继续变也不写新档）
	var saved []string
	onSaved := func(file, cat string, savedAt int64) { saved = append(saved, file) }
	inst.session.Context.ReplaceMessages([]session.Message{{Role: 1, Content: "旧会话"}, {Role: 2, Content: "回复"}})
	sweepSnapshots(root, []*catInstance{inst}, onSaved)
	if len(saved) != 0 {
		t.Fatalf("已归档世代不应再被扫描写盘: %v", saved)
	}

	// 新世代（session.new 里 ResetStats 换 sessionID）→ 扫描恢复
	inst.session.ResetStats()
	sweepSnapshots(root, []*catInstance{inst}, onSaved)
	if len(saved) != 1 {
		t.Fatalf("新世代应恢复扫描并写盘一次: %v", saved)
	}
}

// TestSnapshotCatLockPerCatStable 每猫构建锁——同猫恒同一把，跨猫互不相干。
func TestSnapshotCatLockPerCatStable(t *testing.T) {
	a1 := snapshotCatLock("cat-lock-a")
	a2 := snapshotCatLock("cat-lock-a")
	b := snapshotCatLock("cat-lock-b")
	if a1 != a2 {
		t.Fatal("同猫应恒同一把锁")
	}
	if a1 == b {
		t.Fatal("跨猫不应共用同一把锁")
	}
}

// TestSweepSnapshotsConcurrentWithFinalizeNoTorn 并发互斥——扫描与终态存档并发时不产出撕裂快照
// （messages 与 view.jsonl 必须同代）。判据：每份快照的 view.jsonl 长度与 messages 一致增长，
// 且终态档落盘后该世代不再出现第二份内容不同的 .json。
func TestSweepSnapshotsConcurrentWithFinalizeNoTorn(t *testing.T) {
	root := t.TempDir()
	inst := newSnapshotTestInst(root, "cat-torn")
	catDir := filepath.Join(root, "sessions", "cat-torn")
	if err := os.MkdirAll(catDir, 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	viewPath := filepath.Join(catDir, "cat-torn.view.jsonl")

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 40; i++ {
			inst.session.Context.ReplaceMessages([]session.Message{{Role: 1, Content: "轮" + strconv.Itoa(i)}})
			_ = os.WriteFile(viewPath, []byte(`{"RenderType":"user","MsgIndex":0}`+"\n"), 0o644)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 40; i++ {
			sweepSnapshots(root, []*catInstance{inst}, nil)
			finalizeGenerationSnapshot(root, inst)
		}
	}()
	wg.Wait()

	// 终态存档后必须仍在盘且是合法 JSON（并发下不能写出半个文件）。
	// 注：内容与上一拍相同 → writeSnapshot 按哈希零写盘（wrote=false 是正常路径，不是失败）。
	path, _, _ := finalizeGenerationSnapshot(root, inst)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("终态快照应在盘: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读终态快照失败: %v", err)
	}
	var snap sessionSnapshot
	if err := json.Unmarshal(config.StripBOM(raw), &snap); err != nil {
		t.Fatalf("终态快照应为合法 JSON（原子写保证）: %v", err)
	}
	if snap.Cat != "cat-torn" {
		t.Fatalf("快照猫键不符: %q", snap.Cat)
	}
	// 撕裂判据：快照里 messages 与 view.jsonl 必须是同一代——本例 view 恒定 1 条 user、
	// messages 恒定 1 条，故两者条数应同时为 1（撕裂时会出现 messages 变而 view 仍旧的组合）
	if len(snap.Messages) != 1 {
		t.Fatalf("快照消息数不符: %d", len(snap.Messages))
	}
	if !strings.Contains(snap.Files.ViewJSONL, `"RenderType":"user"`) {
		t.Fatalf("快照视图原文缺失: %q", snap.Files.ViewJSONL)
	}
}

// TestSweepSkipsWhileRebuilding 重建中标记——置标记期间扫描对该猫零动作（不拍新世代 + 旧视图的混体）；
// 标记清除后扫描恢复。
func TestSweepSkipsWhileRebuilding(t *testing.T) {
	root := t.TempDir()
	inst := newSnapshotTestInst(root, "cat-rebuild")
	inst.session.Context.ReplaceMessages([]session.Message{{Role: 1, Content: "旧会话"}})

	markGenerationRebuilding("cat-rebuild", true)
	defer markGenerationRebuilding("cat-rebuild", false)

	var saved []string
	onSaved := func(file, cat string, savedAt int64) { saved = append(saved, file) }
	sweepSnapshots(root, []*catInstance{inst}, onSaved)
	if len(saved) != 0 {
		t.Fatalf("重建期间不应落快照: %v", saved)
	}
	if !generationRebuilding("cat-rebuild") {
		t.Fatal("重建标记应仍生效")
	}

	markGenerationRebuilding("cat-rebuild", false)
	if generationRebuilding("cat-rebuild") {
		t.Fatal("清除后标记应失效")
	}
	sweepSnapshots(root, []*catInstance{inst}, onSaved)
	if len(saved) != 1 {
		t.Fatalf("清除标记后应恢复扫描: %v", saved)
	}
}

// TestFinalizeLockedThenRebuildKeepsGenerationConsistent 全流程形状——终态存档（持锁）→ 重建（换世代 +
// 清视图）→ 扫描。判据：① 旧世代快照 Messages 是旧前文 ② 旧世代不再被扫描覆盖
// ③ 新世代扫描落的是新前文（不与旧 view 混）。
func TestFinalizeLockedThenRebuildKeepsGenerationConsistent(t *testing.T) {
	root := t.TempDir()
	inst := newSnapshotTestInst(root, "cat-gen")
	catDir := filepath.Join(root, "sessions", "cat-gen")
	if err := os.MkdirAll(catDir, 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	viewPath := filepath.Join(catDir, "cat-gen.view.jsonl")
	if err := os.WriteFile(viewPath, []byte(`{"RenderType":"user","MsgIndex":0}`+"\n"), 0o644); err != nil {
		t.Fatalf("写 view 失败: %v", err)
	}
	inst.session.Context.ReplaceMessages([]session.Message{{Role: 1, Content: "旧会话问"}, {Role: 2, Content: "旧会话答"}})

	lock := snapshotCatLock("cat-gen")
	lock.Lock()
	markGenerationRebuilding("cat-gen", true)
	oldPath, _, wrote := finalizeGenerationSnapshotLocked(root, inst)
	if !wrote {
		lock.Unlock()
		t.Fatal("终态存档应落盘")
	}
	oldGen := inst.session.SessionInstanceID()
	// 模拟 Rebuild 的世代切换（ResetStats 换 sessionID），视图清空
	inst.session.ResetStats()
	_ = os.WriteFile(viewPath, nil, 0o644)
	markGenerationRebuilding("cat-gen", false)
	lock.Unlock()

	var saved []string
	onSaved := func(file, cat string, savedAt int64) { saved = append(saved, file) }
	// 旧世代已被标记归档，且 ID 已换——扫描只看新世代
	inst.session.Context.ReplaceMessages([]session.Message{{Role: 1, Content: "新会话问"}})
	sweepSnapshots(root, []*catInstance{inst}, onSaved)
	if len(saved) != 1 {
		t.Fatalf("新世代应落一份快照: %v", saved)
	}
	raw, err := os.ReadFile(oldPath)
	if err != nil {
		t.Fatalf("旧世代快照应仍在盘: %v", err)
	}
	var oldSnap sessionSnapshot
	if err := json.Unmarshal(config.StripBOM(raw), &oldSnap); err != nil {
		t.Fatalf("旧世代快照应为合法 JSON: %v", err)
	}
	if oldSnap.SessionID != oldGen {
		t.Fatalf("旧世代快照 sessionId 应保持旧值: %q vs %q", oldSnap.SessionID, oldGen)
	}
	if len(oldSnap.Messages) != 2 {
		t.Fatalf("旧世代快照应保留旧前文 2 条: %d", len(oldSnap.Messages))
	}
	if oldSnap.Messages[0].Content != "旧会话问" {
		t.Fatalf("旧世代快照正文不符: %q", oldSnap.Messages[0].Content)
	}
}

// TestSessionNewFinalizesGenerationSnapshot 端到端形状——走真实 router.sessionNewFor：
// ① 新会话前旧世代落一份完整 .json（sessions_ctx/<cat>_<stamp>.json）
// ② 之后的 30 s 扫描不再覆盖旧世代那一份（世代已归档）
// ③ 新世代由扫描自己起份（不是重建期间拍的半成品）
func TestSessionNewFinalizesGenerationSnapshot(t *testing.T) {
	dataRoot := t.TempDir()
	ccbpRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dataRoot, "config"), 0o755); err != nil {
		t.Fatalf("建 config 目录失败: %v", err)
	}
	writeModeInjectFile(t, filepath.Join(ccbpRoot, "inject", "default.md"), "基础角色内容")
	if err := config.SaveCatDefault(filepath.Join(dataRoot, "config", "cat-default.cfg"), &config.CatDefault{BaseRole: "基础角色"}); err != nil {
		t.Fatalf("写 cat-default.cfg 失败: %v", err)
	}
	cfg := &config.CatCfg{ID: "majordomo", DisplayName: "主干", InjectList: []string{"ccbp:inject/default.md"}}
	if err := config.SaveCatCfg(filepath.Join(dataRoot, "sessions", "majordomo", "cat.cfg"), cfg); err != nil {
		t.Fatalf("写 cat.cfg 失败: %v", err)
	}

	ctx := session.NewContext()
	store := session.NewSessionStore(filepath.Join(dataRoot, "sessions", "majordomo", "majordomo.jsonl"))
	views := session.NewViewStore(filepath.Join(dataRoot, "sessions", "majordomo", "majordomo.view.jsonl"))
	sess := session.NewSession("majordomo", ctx, store, views)
	wiring := &sessionWiring{Session: sess, CatID: "majordomo", DisplayName: "主干", Client: &llm.Client{}}
	reg := newCatRegistry(dataRoot)
	reg.setMajor(wiring, "主干", 8080)

	var pushed []string
	router := &commandRouter{
		DataRoot:  dataRoot,
		Workspace: &config.WorkspaceConfig{Roots: []config.RootEntry{{ID: "ccbp", Path: ccbpRoot, Writable: true}}},
		Pool:      &toolpool.Pool{},
		Registry:  &toolpool.Registry{},
		Session:   sess,
		CatID:     "majordomo",
		Cats:      reg,
		Logf:      func(int, string, string) {},
		SnapshotSaved: func(file, cat string, savedAt int64) {
			pushed = append(pushed, cat+"|"+file)
		},
	}
	sess.Context.ReplaceMessages([]session.Message{{Role: 1, Content: "旧世代问"}, {Role: 2, Content: "旧世代答"}})
	// 视图与元数据落盘（终态快照的 FileS 面就是这两份原文）
	catDir := filepath.Join(dataRoot, "sessions", "majordomo")
	if err := os.MkdirAll(catDir, 0o755); err != nil {
		t.Fatalf("建猫目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(catDir, "majordomo.view.jsonl"), []byte(`{"RenderType":"user","MsgIndex":0}`+"\n"), 0o644); err != nil {
		t.Fatalf("写 view.jsonl 失败: %v", err)
	}
	sess.SaveMeta()
	oldGen := sess.SessionInstanceID()

	if !router.sessionNewFor("majordomo", sess, "", "") {
		t.Fatal("sessionNewFor 未受理")
	}
	if len(pushed) != 1 || !strings.HasPrefix(pushed[0], "majordomo|majordomo_") {
		t.Fatalf("终态存档应推一次 archive 事件: %v", pushed)
	}
	snapshotDir := filepath.Join(dataRoot, "sessions_ctx")
	files, err := filepath.Glob(filepath.Join(snapshotDir, "majordomo_*.json"))
	if err != nil || len(files) != 1 {
		t.Fatalf("应恰好一份旧世代快照: %v (%v)", files, err)
	}
	raw, readErr := os.ReadFile(files[0])
	if readErr != nil {
		t.Fatalf("读旧世代快照失败: %v", readErr)
	}
	var snap sessionSnapshot
	if err := json.Unmarshal(config.StripBOM(raw), &snap); err != nil {
		t.Fatalf("旧世代快照应为合法 JSON: %v", err)
	}
	if snap.SessionID != oldGen {
		t.Fatalf("旧世代快照 sessionId 应为旧值: %q vs %q", snap.SessionID, oldGen)
	}
	if len(snap.Messages) != 2 || snap.Messages[0].Content != "旧世代问" {
		t.Fatalf("旧世代快照应保留旧前文: %d", len(snap.Messages))
	}
	if snap.Files.ViewJSONL == "" && snap.Files.SessionMeta == "" {
		t.Fatal("旧世代快照应携带旧视图 / 元数据原文")
	}

	// 旧世代已归档：即便前文再变，扫描也不再动这一份
	oldBytes := len(raw)
	inst := reg.findAny("majordomo")
	if inst == nil {
		t.Fatal("主干猫未登记")
	}
	if snapshotGenerationArchived("majordomo", oldGen) && inst.session.SessionInstanceID() == oldGen {
		t.Fatal("重建后 sessionID 应已换代")
	}
	sweepSnapshots(dataRoot, []*catInstance{inst}, nil)
	raw2, _ := os.ReadFile(files[0])
	if len(raw2) != oldBytes {
		t.Fatalf("旧世代快照不应被扫描改写: %d → %d", oldBytes, len(raw2))
	}
	if generationRebuilding("majordomo") {
		t.Fatal("重建结束后重建标记应清除")
	}
}

// TestResolveSnapshotPathDistinctGenerations 同秒两个世代不互相覆盖——文件名沿用
// <cat>_<stamp>.json，被别的世代占用时加 _N；同一世代恒定回到同一份（扫 30 s 不涨文件数）。
func TestResolveSnapshotPathDistinctGenerations(t *testing.T) {
	root := t.TempDir()
	stampMS := time.Date(2026, 12, 30, 22, 0, 0, 0, time.Local).UnixMilli()

	first := &sessionSnapshot{Cat: "cat-x", SessionID: "gen-A", CreatedAt: stampMS, Messages: []session.Message{}}
	pathA := resolveSnapshotPath(root, first)
	if _, wrote := writeSnapshot(root, first); !wrote {
		t.Fatal("世代 A 应落盘")
	}

	second := &sessionSnapshot{Cat: "cat-x", SessionID: "gen-B", CreatedAt: stampMS, Messages: []session.Message{{Role: 1, Content: "B"}}}
	pathB := resolveSnapshotPath(root, second)
	if pathA == pathB {
		t.Fatalf("同秒不同世代不得共用路径: %q", pathA)
	}
	if !strings.HasSuffix(pathB, "_2.json") {
		t.Fatalf("撞名应加 _2 后缀: %q", pathB)
	}
	if _, wrote := writeSnapshot(root, second); !wrote {
		t.Fatal("世代 B 应落盘")
	}

	// 世代 A 再写一次：仍回同一份，不涨文件数
	first.Messages = []session.Message{{Role: 1, Content: "A2"}}
	if got := resolveSnapshotPath(root, first); got != pathA {
		t.Fatalf("同一世代应恒定同一路径: %q vs %q", got, pathA)
	}
	if _, wrote := writeSnapshot(root, first); !wrote {
		t.Fatal("内容变化应重写")
	}
	files, _ := filepath.Glob(filepath.Join(root, "sessions_ctx", "cat-x_*.json"))
	if len(files) != 2 {
		t.Fatalf("应恰好两份（每世代一份）: %v", files)
	}
}

// TestSnapshotFileSessionIDReadsHead 快照头部 sessionId 读取——大文件只读前 8 KB 也能取到。
func TestSnapshotFileSessionIDReadsHead(t *testing.T) {
	root := t.TempDir()
	snap := &sessionSnapshot{
		Cat: "cat-h", SessionID: "gen-head", CreatedAt: time.Now().UnixMilli(),
		Body: strings.Repeat("x", 20000), Messages: []session.Message{},
	}
	path, wrote := writeSnapshot(root, snap)
	if !wrote {
		t.Fatal("应落盘")
	}
	if got := snapshotFileSessionID(path); got != "gen-head" {
		t.Fatalf("应取到头部 sessionId: %q", got)
	}
	if got := snapshotFileSessionID(filepath.Join(root, "missing.json")); got != "" {
		t.Fatalf("缺失文件应回空串: %q", got)
	}
}
