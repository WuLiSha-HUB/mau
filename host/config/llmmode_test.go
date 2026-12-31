package config

import (
	"os"
	"path/filepath"
	"testing"
)

// newTestModeStore 构造临时运行模式池（文件不存在——NeedsSeed 为真）。
func newTestModeStore(t *testing.T) (*LlmModeStore, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "llm-modes.json")
	return LoadLlmModeStore(path), path
}

// TestLlmModeEnsureSeed 默认模式计划生成——只在文件从未存在且池为空时生成一份（默认标记）。
//
// 判据：label = 端点名称：模型：思考；重复调用不重复生成；删空后不复活（文件已在）。
func TestLlmModeEnsureSeed(t *testing.T) {
	store, path := newTestModeStore(t)
	if !store.NeedsSeed() {
		t.Fatal("文件未存在时应 NeedsSeed")
	}
	if !store.EnsureSeed("Rushiera", "high", "max") {
		t.Fatal("默认模式计划应生成")
	}
	modes := store.Configs()
	if len(modes) != 1 {
		t.Fatalf("应生成 1 份默认模式，实际 %d", len(modes))
	}
	if modes[0].Label() != "Rushiera：high：max" {
		t.Fatalf("默认模式计划文本不符：%q", modes[0].Label())
	}
	if !modes[0].IsDefault || modes[0].IsBackup {
		t.Fatalf("默认模式标记不符：%+v", modes[0])
	}
	if store.NeedsSeed() {
		t.Fatal("已落盘后不应 NeedsSeed")
	}
	if store.EnsureSeed("Rushiera", "high", "max") {
		t.Fatal("非空池不应重复生成")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("模式文件应落盘：%v", err)
	}
	// 思考非法 → 回落 high
	store2, _ := newTestModeStore(t)
	if !store2.EnsureSeed("主站", "m1", "bogus") {
		t.Fatal("思考非法应回落 high 生成")
	}
	if got := store2.Configs()[0].Label(); got != "主站：m1：high" {
		t.Fatalf("非法思考应回落 high：%q", got)
	}
	// 端点为空的空池不生成（NeedsSeed 保留——待端点就绪再生成）
	store3, _ := newTestModeStore(t)
	if store3.EnsureSeed("", "", "max") {
		t.Fatal("缺端点 / 模型不应生成")
	}
	if !store3.NeedsSeed() {
		t.Fatal("生成失败应保留 NeedsSeed")
	}
}

// TestLlmModeDefaultBackupFlow 默认 / 备用互斥与切换 + 删除后默认补位。
func TestLlmModeDefaultBackupFlow(t *testing.T) {
	store, _ := newTestModeStore(t)
	a := LlmModeConfig{SchemaVersion: 1, ModeID: "11111111-1111-1111-1111-111111111111", EndpointName: "主站", Model: "m1", Thinking: "high"}
	b := LlmModeConfig{SchemaVersion: 1, ModeID: "22222222-2222-2222-2222-222222222222", EndpointName: "主站", Model: "m2", Thinking: "max"}
	if err := store.Save(a); err != nil {
		t.Fatalf("保存 a 失败：%v", err)
	}
	if err := store.Save(b); err != nil {
		t.Fatalf("保存 b 失败：%v", err)
	}
	if got, ok := store.ResolveDefault(); !ok || got.ModeID != a.ModeID {
		t.Fatalf("首条应自动成为默认：%+v", got)
	}
	if !store.SetBackup(b.ModeID) {
		t.Fatal("设备用失败")
	}
	if got, ok := store.ResolveBackup(); !ok || got.ModeID != b.ModeID {
		t.Fatalf("备用解析不符：%+v", got)
	}
	// 默认与备用互斥：默认模式不能被设为备用
	if store.SetBackup(a.ModeID) {
		t.Fatal("默认模式不应可设为备用")
	}
	// 设为默认 → 清目标备用 + 清其它默认
	if !store.SetDefault(b.ModeID) {
		t.Fatal("设默认失败")
	}
	gotDefault, _ := store.ResolveDefault()
	if gotDefault.ModeID != b.ModeID || gotDefault.IsBackup {
		t.Fatalf("设默认后标记不符：%+v", gotDefault)
	}
	if _, ok := store.ResolveBackup(); ok {
		t.Fatal("设默认后原备用应被清")
	}
	// 取消备用（空 id）——默认 b 不可装备用，改用 a
	if !store.SetBackup(a.ModeID) {
		t.Fatal("再次设备用失败")
	}
	if !store.SetBackup("") {
		t.Fatal("取消备用失败")
	}
	if _, ok := store.ResolveBackup(); ok {
		t.Fatal("取消备用后仍解析到备用")
	}
	// 删除默认 → 余项首条补为默认
	if !store.Delete(b.ModeID) {
		t.Fatal("删除失败")
	}
	nowDefault, ok := store.ResolveDefault()
	if !ok || nowDefault.ModeID != a.ModeID || !nowDefault.IsDefault {
		t.Fatalf("删默认后余项应补为默认：%+v", nowDefault)
	}
	// 删空后 NeedsSeed 为 false（文件已在——用户删空不复活）
	if !store.Delete(a.ModeID) {
		t.Fatal("删最后一条失败")
	}
	if store.NeedsSeed() {
		t.Fatal("文件已存在时删空不应 NeedsSeed（不复活）")
	}
}

// TestLlmModeNormalize 校验——缺字段 / 非法思考 / 非法身份均拒。
func TestLlmModeNormalize(t *testing.T) {
	store, _ := newTestModeStore(t)
	base := LlmModeConfig{SchemaVersion: 1, ModeID: "11111111-1111-1111-1111-111111111111", EndpointName: "主站", Model: "m1", Thinking: "high"}
	if err := store.Save(base); err != nil {
		t.Fatalf("合法模式保存失败：%v", err)
	}
	bad := []LlmModeConfig{
		{SchemaVersion: 2, ModeID: base.ModeID, EndpointName: "主站", Model: "m1", Thinking: "high"},
		{SchemaVersion: 1, ModeID: "bogus", EndpointName: "主站", Model: "m1", Thinking: "high"},
		{SchemaVersion: 1, ModeID: "33333333-3333-3333-3333-333333333333", EndpointName: "", Model: "m1", Thinking: "high"},
		{SchemaVersion: 1, ModeID: "33333333-3333-3333-3333-333333333333", EndpointName: "主站", Model: "", Thinking: "high"},
		{SchemaVersion: 1, ModeID: "33333333-3333-3333-3333-333333333333", EndpointName: "主站", Model: "m1", Thinking: "bogus"},
	}
	for i, cfg := range bad {
		if err := store.Save(cfg); err == nil {
			t.Fatalf("坏模式 #%d 应被拒：%+v", i, cfg)
		}
	}
}

// TestLlmAPIFindByDisplayName 按显示名查端点（运行模式解析单点）。
func TestLlmAPIFindByDisplayName(t *testing.T) {
	dir := t.TempDir()
	store := LoadLlmAPIStore(filepath.Join(dir, "llm-api.json"), filepath.Join(dir, "llm-api.cfg"))
	cfg := LlmAPIConfig{SchemaVersion: 1, APIConfigID: "11111111-2222-3333-4444-555555555555", DisplayName: "Rushiera:WBX", APIType: "dsf4.1", Endpoint: "http://127.0.0.1:18100/v1", DefaultModel: "high"}
	if err := store.Save(cfg, "sk"); err != nil {
		t.Fatalf("保存端点失败：%v", err)
	}
	got, ok := store.FindByDisplayName("Rushiera:WBX")
	if !ok || got.APIConfigID != cfg.APIConfigID {
		t.Fatalf("按显示名查端点不符：%+v ok=%v", got, ok)
	}
	if _, ok := store.FindByDisplayName("不存在的端点"); ok {
		t.Fatal("未命中应返回 false")
	}
}

// TestLlmModeMountLevelResolve 运行模式挂载档位——mount.level 打包进运行模式。
// 判据：本猫独立选定模式（runModeAdjust.modeId）的 mountLevel 优先于默认模式；
// 每猫显式 projectMountLevel 不再压制模式档（2026-12-26 退役）；
// 非法 mountLevel 被归一校验拒绝。
func TestLlmModeMountLevelResolve(t *testing.T) {
	store, _ := newTestModeStore(t)
	def := LlmModeConfig{SchemaVersion: 1, ModeID: "11111111-1111-1111-1111-111111111111", EndpointName: "主站", Model: "m1", Thinking: "high", MountLevel: 2}
	alt := LlmModeConfig{SchemaVersion: 1, ModeID: "22222222-2222-2222-2222-222222222222", EndpointName: "主站", Model: "m2", Thinking: "high", MountLevel: 1}
	if err := store.Save(def); err != nil {
		t.Fatalf("保存默认模式失败：%v", err)
	}
	if err := store.Save(alt); err != nil {
		t.Fatalf("保存第二模式失败：%v", err)
	}
	SetActiveModeStore(store)
	defer SetActiveModeStore(nil)
	if got := ResolveMountLevel(nil); got != MountLevelExpert {
		t.Fatalf("默认模式 mountLevel=2 → 专家，实际 %d", got)
	}
	cfg := &CatCfg{RunModeAdjust: &RunModeAdjust{ModeID: alt.ModeID}}
	if got := ResolveMountLevel(cfg); got != MountLevelNormal {
		t.Fatalf("本猫独立选定模式 mountLevel=1 → 普通，实际 %d", got)
	}
	cfg.ProjectMountLevel = MountLevelMaster
	if got := ResolveMountLevel(cfg); got != MountLevelNormal {
		t.Fatalf("每猫显式档不再压制模式档（应=普通 1），实际 %d", got)
	}
	bad := def
	bad.ModeID = "33333333-3333-3333-3333-333333333333"
	bad.MountLevel = 4
	if err := store.Save(bad); err == nil {
		t.Fatal("mountLevel=4 应被拒")
	}
}

// TestLlmModeProjectMountNormalize 项目挂载范围校验——非法值被拒；合法值归一（大写转小写）。
func TestLlmModeProjectMountNormalize(t *testing.T) {
	store, _ := newTestModeStore(t)
	base := LlmModeConfig{SchemaVersion: 1, ModeID: "11111111-1111-1111-1111-111111111111", EndpointName: "主站", Model: "m1", Thinking: "high"}
	for _, v := range []string{ProjectMountNone, ProjectMountReadme, ProjectMountProject, ProjectMountJob, ProjectMountFull, ""} {
		cfg := base
		cfg.ProjectMount = v
		if err := store.Save(cfg); err != nil {
			t.Fatalf("合法 projectMount %q 应可保存：%v", v, err)
		}
		got, _ := store.TryGet(cfg.ModeID)
		if got.ProjectMount != v {
			t.Fatalf("projectMount 落盘不符：期望 %q 实际 %q", v, got.ProjectMount)
		}
	}
	bad := base
	bad.ProjectMount = "everything"
	if err := store.Save(bad); err == nil {
		t.Fatal("projectMount 非法值应被拒")
	}
	if NormalizeProjectMount("") != ProjectMountFull || NormalizeProjectMount("FULL") != ProjectMountFull {
		t.Fatal("空 / full 应归一为 full")
	}
	if NormalizeProjectMount("bogus") != "" {
		t.Fatal("非法值应归一为空")
	}
	if !ProjectMountHasProject("") || !ProjectMountHasJob("") {
		t.Fatal("缺省（完整）应含 Project 与 Job")
	}
	if ProjectMountHasProject(ProjectMountJob) || ProjectMountHasJob(ProjectMountProject) {
		t.Fatal("l2job 不含 Project / project 不含 Job")
	}
	if ProjectMountHasProject(ProjectMountNone) || ProjectMountHasJob(ProjectMountNone) {
		t.Fatal("none 两者都不含")
	}
	if ProjectMountHasProject(ProjectMountReadme) || ProjectMountHasJob(ProjectMountReadme) {
		t.Fatal("readme 档不含 Project 四件也不含 Job 三件（仅项目 readme 单件）")
	}
	if !ProjectMountReadmeOnly(ProjectMountReadme) || ProjectMountReadmeOnly(ProjectMountProject) || ProjectMountReadmeOnly("") {
		t.Fatal("ProjectMountReadmeOnly 只对 readme 档成立")
	}
	if NormalizeProjectMount("README") != ProjectMountReadme {
		t.Fatal("readme 大写应归一为 readme")
	}
}

// TestResolveProjectMountForMode 项目挂载范围解析——默认模式 / 本猫独立选定 / active 覆盖 / 无模式池回落。
func TestResolveProjectMountForMode(t *testing.T) {
	store, _ := newTestModeStore(t)
	def := LlmModeConfig{SchemaVersion: 1, ModeID: "11111111-1111-1111-1111-111111111111", EndpointName: "主站", Model: "m1", Thinking: "high", ProjectMount: ProjectMountNone}
	alt := LlmModeConfig{SchemaVersion: 1, ModeID: "22222222-2222-2222-2222-222222222222", EndpointName: "主站", Model: "m2", Thinking: "high", ProjectMount: ProjectMountJob}
	if err := store.Save(def); err != nil {
		t.Fatalf("保存默认模式失败：%v", err)
	}
	if err := store.Save(alt); err != nil {
		t.Fatalf("保存第二模式失败：%v", err)
	}
	SetActiveModeStore(store)
	defer SetActiveModeStore(nil)
	if got := ResolveProjectMount(nil); got != ProjectMountNone {
		t.Fatalf("默认模式 projectMount=none，实际 %q", got)
	}
	cfg := &CatCfg{RunModeAdjust: &RunModeAdjust{ModeID: alt.ModeID}}
	if got := ResolveProjectMount(cfg); got != ProjectMountJob {
		t.Fatalf("本猫独立选定模式 projectMount=l2job，实际 %q", got)
	}
	active := LlmModeConfig{ProjectMount: ProjectMountProject}
	if got := ResolveProjectMountForMode(cfg, &active); got != ProjectMountProject {
		t.Fatalf("active 应直接生效（project），实际 %q", got)
	}
	if got := ResolveProjectMountForMode(cfg, nil); got != ProjectMountJob {
		t.Fatalf("active=nil 应回落 ResolveProjectMount（l2job），实际 %q", got)
	}
	SetActiveModeStore(nil)
	if got := ResolveProjectMount(nil); got != "" {
		t.Fatalf("无模式池应回落缺省空串（完整），实际 %q", got)
	}
}

// TestLlmModeToolPackNormalize 工具包校验（2026-12-27）——空 / mau / 厂商包合法；非法值被拒；大写归一。
func TestLlmModeToolPackNormalize(t *testing.T) {
	store, _ := newTestModeStore(t)
	base := LlmModeConfig{SchemaVersion: 1, ModeID: "11111111-1111-1111-1111-111111111111", EndpointName: "主站", Model: "m1", Thinking: "high"}
	for _, v := range []string{"", "mau", "dsh", "claude-code"} {
		cfg := base
		cfg.ToolPack = v
		if err := store.Save(cfg); err != nil {
			t.Fatalf("合法 toolPack %q 应可保存：%v", v, err)
		}
		got, _ := store.TryGet(cfg.ModeID)
		if got.ToolPack != v {
			t.Fatalf("toolPack 落盘不符：期望 %q 实际 %q", v, got.ToolPack)
		}
	}
	up := base
	up.ToolPack = "DSH"
	if err := store.Save(up); err != nil {
		t.Fatalf("大写 toolPack 应归一后可保存：%v", err)
	}
	if got, _ := store.TryGet(up.ModeID); got.ToolPack != "dsh" {
		t.Fatalf("toolPack 应归一为小写 dsh，实际 %q", got.ToolPack)
	}
	bad := base
	bad.ToolPack = "bogus-pack"
	if err := store.Save(bad); err == nil {
		t.Fatal("toolPack 非法值应被拒")
	}
}

// TestResolveToolPackForMode 生效工具包——模式级非空优先，空回落本猫 cat.cfg.toolPack，空/未知 → mau。
func TestResolveToolPackForMode(t *testing.T) {
	cfg := &CatCfg{ToolPack: "claude-code"}
	if got := ResolveToolPackForMode(cfg, &LlmModeConfig{ToolPack: "dsh"}); got != "dsh" {
		t.Fatalf("模式级 toolPack 应优先（dsh），实际 %q", got)
	}
	if got := ResolveToolPackForMode(cfg, &LlmModeConfig{}); got != "claude-code" {
		t.Fatalf("模式级空串应回落本猫（claude-code），实际 %q", got)
	}
	if got := ResolveToolPackForMode(cfg, &LlmModeConfig{ToolPack: "mau"}); got != "mau" {
		t.Fatalf("模式级 mau 应强制 mau 模式，实际 %q", got)
	}
	if got := ResolveToolPackForMode(nil, nil); got != "mau" {
		t.Fatalf("无 cat.cfg / 无模式 → mau，实际 %q", got)
	}
	if got := ResolveToolPackForMode(&CatCfg{ToolPack: "bogus"}, nil); got != "mau" {
		t.Fatalf("未知 cat 级工具包 → mau，实际 %q", got)
	}
}
