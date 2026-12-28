package admin

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"cathome5/host/config"
	"cathome5/host/session"
)

// newChatFaceStore 构造带默认 + 备用两条端点的临时池。
func newChatFaceStore(t *testing.T) (*config.LlmAPIStore, string, string) {
	t.Helper()
	dir := t.TempDir()
	store := config.LoadLlmAPIStore(filepath.Join(dir, "llm-api.json"), filepath.Join(dir, "llm-api.cfg"))
	primaryID := "11111111-2222-3333-4444-555555555555"
	backupID := "66666666-7777-8888-9999-aaaaaaaaaaaa"
	if err := store.Save(config.LlmAPIConfig{SchemaVersion: 1, APIConfigID: primaryID, DisplayName: "主站", APIType: "openai", Endpoint: "https://primary.example.com/v1/chat/completions", DefaultModel: "m-primary"}, "sk-primary"); err != nil {
		t.Fatalf("主站写入失败：%v", err)
	}
	// 首条自动成默认
	if err := store.Save(config.LlmAPIConfig{SchemaVersion: 1, APIConfigID: backupID, DisplayName: "备站", APIType: "openai", Endpoint: "https://backup.example.com/v1/chat/completions", DefaultModel: "m-backup"}, "sk-backup"); err != nil {
		t.Fatalf("备站写入失败：%v", err)
	}
	if !store.SetBackup(backupID) {
		t.Fatalf("备站标记失败")
	}
	return store, primaryID, backupID
}

// testAPIRole 端点角色桩——admin 包测试不依赖 llm 包（只依赖 session.APIRole 接口）。
type testAPIRole struct {
	// backup 当前角色（true=备用）
	backup bool
}

// EffectiveUseBackup 生效角色。
func (r *testAPIRole) EffectiveUseBackup() bool { return r.backup }

// ToggleManual 手动对调。
func (r *testAPIRole) ToggleManual() bool {
	r.backup = !r.backup
	return r.backup
}

// newChatFaceModeStore 构造一条默认 + 一条备用运行模式的临时池。
func newChatFaceModeStore(t *testing.T) (*config.LlmModeStore, string, string) {
	t.Helper()
	store := config.LoadLlmModeStore(filepath.Join(t.TempDir(), "llm-modes.json"))
	defaultID := "11111111-aaaa-bbbb-cccc-dddddddddddd"
	backupID := "22222222-aaaa-bbbb-cccc-dddddddddddd"
	if err := store.Save(config.LlmModeConfig{SchemaVersion: 1, ModeID: defaultID, EndpointName: "主站", Model: "m-primary", Thinking: "high"}); err != nil {
		t.Fatalf("默认模式写入失败：%v", err)
	}
	if err := store.Save(config.LlmModeConfig{SchemaVersion: 1, ModeID: backupID, EndpointName: "备站", Model: "m-backup", Thinking: "max"}); err != nil {
		t.Fatalf("备用模式写入失败：%v", err)
	}
	if !store.SetBackup(backupID) {
		t.Fatalf("备用模式标记失败")
	}
	return store, defaultID, backupID
}

// TestBuildAPIRoleJSON 运行模式标签——主要 / 备用 / 会话级选定三态。
func TestBuildAPIRoleJSON(t *testing.T) {
	modeStore, defaultID, _ := newChatFaceModeStore(t)
	sess := session.NewSession("", session.NewContext(), nil, nil)
	sess.SetAPIRole(&testAPIRole{})

	payload := decodePayload(t, BuildAPIRoleJSON(sess, modeStore, nil, false))
	if payload["role"] != "主要" || payload["active"] != true || payload["modeLabel"] != "主站：m-primary：high" {
		t.Fatalf("主要态不符 %+v", payload)
	}
	if payload["endpointName"] != "主站" || payload["model"] != "m-primary" || payload["thinking"] != "high" {
		t.Fatalf("主要态生效面不符 %+v", payload)
	}
	if payload["catModel"] != "" || payload["catThinking"] != "" {
		t.Fatalf("未调整时 catModel / catThinking 应为空 %+v", payload)
	}
	if payload["independent"] != false || payload["catModeId"] != "" {
		t.Fatalf("未调整时应为跟随态 %+v", payload)
	}
	modes := payload["modes"].([]any)
	if len(modes) != 2 {
		t.Fatalf("下拉源应列 2 条模式: %+v", modes)
	}

	sess.ToggleAPIRole()
	payload = decodePayload(t, BuildAPIRoleJSON(sess, modeStore, nil, false))
	if payload["role"] != "备用" || payload["modeLabel"] != "备站：m-backup：max" {
		t.Fatalf("备用态不符 %+v", payload)
	}

	// 会话级选定模式（覆盖默认 / 备用角色）
	sess.SetRunModeOverride(defaultID)
	payload = decodePayload(t, BuildAPIRoleJSON(sess, modeStore, nil, false))
	if payload["override"] != defaultID || payload["modeLabel"] != "主站：m-primary：high" {
		t.Fatalf("会话级选定态不符 %+v", payload)
	}
	if payload["independent"] != true {
		t.Fatalf("会话级选定应计独立态 %+v", payload)
	}

	// 池未绑定——字段为空串 / active=false（前端回落占位符）
	payload = decodePayload(t, BuildAPIRoleJSON(nil, nil, nil, false))
	if payload["role"] != "主要" || payload["active"] != false || payload["modeLabel"] != "" {
		t.Fatalf("空池态不符 %+v", payload)
	}
}

// TestBuildAPIRoleJSONEndpoints 端点别名 → 测试绑定模型（运行模式模型下拉候选源）。
func TestBuildAPIRoleJSONEndpoints(t *testing.T) {
	modeStore, _, _ := newChatFaceModeStore(t)
	apiStore, primaryID, _ := newChatFaceStore(t)
	if !apiStore.SetModels(primaryID, []string{"m-primary", "m-extra"}) {
		t.Fatalf("绑定模型失败")
	}
	sess := session.NewSession("", session.NewContext(), nil, nil)
	payload := decodePayload(t, BuildAPIRoleJSON(sess, modeStore, apiStore, false))
	endpoints := payload["endpoints"].([]any)
	if len(endpoints) != 2 {
		t.Fatalf("endpoints 应列 2 个端点：%+v", endpoints)
	}
	first := endpoints[0].(map[string]any)
	if first["endpointName"] != "主站" {
		t.Fatalf("端点别名不符：%+v", first)
	}
	models := first["models"].([]any)
	if len(models) != 2 || models[0] != "m-primary" || models[1] != "m-extra" {
		t.Fatalf("绑定模型清单不符：%+v", models)
	}
}

// TestResolveActiveModeCatAdjust 本猫独立选定 / 调整——优先于角色（默认 / 备用）· 同 modeId 覆盖 模型 / 思考。
func TestResolveActiveModeCatAdjust(t *testing.T) {
	modeStore, defaultID, backupID := newChatFaceModeStore(t)
	sess := session.NewSession("", session.NewContext(), nil, nil)
	sess.SetAPIRole(&testAPIRole{})

	// 对默认模式调整模型 + 思考
	sess.SetCatRunModeAdjust(defaultID, "m-cat", "low")
	got, ok := ResolveActiveMode(sess, modeStore)
	if !ok || got.Model != "m-cat" || got.Thinking != "low" || got.EndpointName != "主站" || got.ModeID != defaultID {
		t.Fatalf("本猫调整未生效：%+v ok=%v", got, ok)
	}
	if got.Label() != "主站：m-cat：low" {
		t.Fatalf("标签应含本猫调整：%q", got.Label())
	}
	payload := decodePayload(t, BuildAPIRoleJSON(sess, modeStore, nil, false))
	if payload["catModel"] != "m-cat" || payload["catThinking"] != "low" || payload["model"] != "m-cat" {
		t.Fatalf("payload 本猫调整字段不符：%+v", payload)
	}
	if payload["catModeId"] != defaultID || payload["independent"] != true {
		t.Fatalf("独立态字段不符：%+v", payload)
	}

	// 本猫独立优先于备用角色（切角色仍停在独立模式）
	sess.ToggleAPIRole()
	got, ok = ResolveActiveMode(sess, modeStore)
	if !ok || got.ModeID != defaultID || got.Model != "m-cat" || got.Thinking != "low" {
		t.Fatalf("本猫独立应优先于备用角色：%+v ok=%v", got, ok)
	}

	// 清除本猫独立 → 回落备用角色（备用模式）· 状态回跟随
	sess.SetCatRunModeAdjust("", "", "")
	got, ok = ResolveActiveMode(sess, modeStore)
	if !ok || got.ModeID != backupID || got.Model != "m-backup" || got.Thinking != "max" {
		t.Fatalf("清除后应回落备用角色：%+v ok=%v", got, ok)
	}
	payload = decodePayload(t, BuildAPIRoleJSON(sess, modeStore, nil, false))
	if payload["catModeId"] != "" || payload["independent"] != false || payload["catModel"] != "" || payload["catThinking"] != "" {
		t.Fatalf("清除后应为跟随态：%+v", payload)
	}

	// 本猫独立选定另一条模式（modeId 非空、模型 / 思考空 = 用模式自身字段；角色回主要仍走该模式）
	sess.ToggleAPIRole()
	sess.SetCatRunModeAdjust(backupID, "", "")
	got, ok = ResolveActiveMode(sess, modeStore)
	if !ok || got.ModeID != backupID || got.Model != "m-backup" || got.Thinking != "max" {
		t.Fatalf("本猫独立选定未生效：%+v ok=%v", got, ok)
	}
	payload = decodePayload(t, BuildAPIRoleJSON(sess, modeStore, nil, false))
	if payload["catModeId"] != backupID || payload["independent"] != true || payload["catModel"] != "" || payload["catThinking"] != "" {
		t.Fatalf("本猫独立选定 payload 不符：%+v", payload)
	}
}

// TestSetCatRunModeAdjust 本猫调整写面——落 cat.cfg + Apply 回调 + 清除 + 校验。
func TestSetCatRunModeAdjust(t *testing.T) {
	dir := t.TempDir()
	writeCatCfg(t, dir, "majordomo", "high")
	modeStore, defaultID, backupID := newChatFaceModeStore(t)
	applied := ""
	deps := &Deps{
		DataRoot:     dir,
		LlmModeStore: modeStore,
		Apply: func(catKey string, cfg *config.CatCfg) {
			if cfg.RunModeAdjust != nil {
				applied = catKey + "=" + cfg.RunModeAdjust.ModeID + "/" + cfg.RunModeAdjust.Model + "/" + cfg.RunModeAdjust.Thinking
			} else {
				applied = catKey + "=nil"
			}
		},
	}
	payload := decodePayload(t, deps.SetCatRunModeAdjust("majordomo", defaultID, "m-cat", "low"))
	if payload["ok"] != true || payload["model"] != "m-cat" || payload["thinking"] != "low" {
		t.Fatalf("写入回执不符：%+v", payload)
	}
	if applied != "majordomo="+defaultID+"/m-cat/low" {
		t.Fatalf("Apply 回调不符：%q", applied)
	}
	cfg, err := config.LoadCatCfg(filepath.Join(dir, "sessions", "majordomo", "cat.cfg"))
	if err != nil || cfg.RunModeAdjust == nil || cfg.RunModeAdjust.Model != "m-cat" || cfg.RunModeAdjust.Thinking != "low" || cfg.RunModeAdjust.ModeID != defaultID {
		t.Fatalf("cat.cfg 落盘不符：%+v err=%v", cfg, err)
	}

	// 非法：thinking 非法 / modeId 不存在
	bad := decodePayload(t, deps.SetCatRunModeAdjust("majordomo", defaultID, "m-cat", "bogus"))
	if bad["ok"] != false || !strings.Contains(bad["error"].(string), "thinking 非法") {
		t.Fatalf("非法 thinking 应被拒：%+v", bad)
	}
	missing := decodePayload(t, deps.SetCatRunModeAdjust("majordomo", "33333333-3333-3333-3333-333333333333", "m", "high"))
	if missing["ok"] != false || !strings.Contains(missing["error"].(string), "模式不存在") {
		t.Fatalf("不存在的模式应被拒：%+v", missing)
	}

	// 清除（全空）
	cleared := decodePayload(t, deps.SetCatRunModeAdjust("majordomo", "", "", ""))
	if cleared["ok"] != true {
		t.Fatalf("清除应成功：%+v", cleared)
	}
	if applied != "majordomo=nil" {
		t.Fatalf("清除后 Apply 应为 nil：%q", applied)
	}
	cfg, _ = config.LoadCatCfg(filepath.Join(dir, "sessions", "majordomo", "cat.cfg"))
	if cfg.RunModeAdjust != nil {
		t.Fatalf("清除后 cat.cfg 应无 runModeAdjust：%+v", cfg.RunModeAdjust)
	}

	// 已是未调整→再次清除为幂等空操作（不重复写盘 / Apply）
	dir2 := t.TempDir()
	writeCatCfg(t, dir2, "majordomo", "high")
	idempotent := &Deps{DataRoot: dir2, LlmModeStore: modeStore}
	again := decodePayload(t, idempotent.SetCatRunModeAdjust("majordomo", "", "", ""))
	if again["ok"] != true {
		t.Fatalf("空操作清除应成功：%+v", again)
	}

	// 仅 modeId（本猫独立选定方案——模型 / 思考空 = 用模式自身字段）
	applied = ""
	sel := decodePayload(t, deps.SetCatRunModeAdjust("majordomo", backupID, "", ""))
	if sel["ok"] != true || sel["modeId"] != backupID {
		t.Fatalf("本猫独立选定回执不符：%+v", sel)
	}
	if applied != "majordomo="+backupID+"//" {
		t.Fatalf("本猫独立选定 Apply 不符：%q", applied)
	}
	cfg, _ = config.LoadCatCfg(filepath.Join(dir, "sessions", "majordomo", "cat.cfg"))
	if cfg.RunModeAdjust == nil || cfg.RunModeAdjust.ModeID != backupID || cfg.RunModeAdjust.Model != "" || cfg.RunModeAdjust.Thinking != "" {
		t.Fatalf("本猫独立选定 cat.cfg 不符：%+v", cfg.RunModeAdjust)
	}
}

// TestBuildEffortJSON 思考强度读面——本猫覆盖 + 全局值。
func TestBuildEffortJSON(t *testing.T) {
	dir := t.TempDir()
	writeCatCfg(t, dir, "majordomo", "high")
	deps := &Deps{DataRoot: dir}
	payload := decodePayload(t, deps.BuildEffortJSON("majordomo"))
	if payload["effort"] != "high" || payload["global"] == "" {
		t.Fatalf("读面不符 %+v", payload)
	}
	// 非法 cat / 空覆盖
	payload = decodePayload(t, deps.BuildEffortJSON("bad/key"))
	if payload["effort"] != "" {
		t.Fatalf("非法 cat 期望空 effort，实际 %+v", payload)
	}
}

// TestSetEffortJSON 思考强度写面——合法 / 非法 / 清空 / Apply 生效回调。
func TestSetEffortJSON(t *testing.T) {
	dir := t.TempDir()
	writeCatCfg(t, dir, "majordomo", "")
	applied := ""
	deps := &Deps{DataRoot: dir, Apply: func(catKey string, cfg *config.CatCfg) {
		applied = catKey + "=" + cfg.ReasoningEffort
	}}
	payload := decodePayload(t, deps.SetEffortJSON("majordomo", "low"))
	if payload["ok"] != true || payload["effort"] != "low" || applied != "majordomo=low" {
		t.Fatalf("写面不符 %+v（applied=%q）", payload, applied)
	}
	payload = decodePayload(t, deps.SetEffortJSON("majordomo", "bogus"))
	if payload["ok"] != false || !strings.Contains(payload["error"].(string), "reasoningEffort 非法") {
		t.Fatalf("非法值回执不符 %+v", payload)
	}
	payload = decodePayload(t, deps.SetEffortJSON("majordomo", ""))
	if payload["ok"] != true || payload["effort"] != "" {
		t.Fatalf("清空回执不符 %+v", payload)
	}
	payload = decodePayload(t, deps.SetEffortJSON("bad/key", "low"))
	if payload["ok"] != false {
		t.Fatalf("非法 cat 期望失败，实际 %+v", payload)
	}
}

// TestBuildAPIModelsJSON 模型清单——成功 / 无端点 / 上游失败三态。
func TestBuildAPIModelsJSON(t *testing.T) {
	base := newProbeServer(`{"data":[{"id":"m1"},{"id":"m2"}]}`, 200)
	store, primaryID, _ := newChatFaceStore(t)
	// 把主站端点指到 mock（直接改池文件再重载）
	cfg := config.LlmAPIConfig{SchemaVersion: 1, APIConfigID: primaryID, DisplayName: "主站", APIType: "openai", Endpoint: base + "/v1/chat/completions", DefaultModel: "m1"}
	if err := store.Save(cfg, ""); err != nil {
		t.Fatalf("主站改写失败：%v", err)
	}
	payload := decodePayload(t, BuildAPIModelsJSON(store, primaryID, false, ""))
	if payload["ok"] != true || payload["current"] != "m1" {
		t.Fatalf("成功态不符 %+v", payload)
	}
	models := payload["models"].([]any)
	if len(models) != 2 || models[0] != "m1" || models[1] != "m2" {
		t.Fatalf("模型清单不符 %+v", models)
	}

	// 空池——当前生效端点未解析
	empty := config.LoadLlmAPIStore(filepath.Join(t.TempDir(), "llm-api.json"), filepath.Join(t.TempDir(), "llm-api.cfg"))
	payload = decodePayload(t, BuildAPIModelsJSON(empty, "", false, ""))
	if payload["ok"] != false || !strings.Contains(payload["error"].(string), "当前生效端点未解析") {
		t.Fatalf("空池回执不符 %+v", payload)
	}

	// 上游 500——探取失败
	failBase := newProbeServer(`{"error":"boom"}`, 500)
	if err := store.Save(config.LlmAPIConfig{SchemaVersion: 1, APIConfigID: primaryID, DisplayName: "主站", APIType: "openai", Endpoint: failBase + "/v1/chat/completions", DefaultModel: "m1"}, ""); err != nil {
		t.Fatalf("主站改写失败：%v", err)
	}
	payload = decodePayload(t, BuildAPIModelsJSON(store, primaryID, false, ""))
	if payload["ok"] != false || !strings.Contains(payload["error"].(string), "模型清单探取失败") {
		t.Fatalf("上游失败回执不符 %+v", payload)
	}
}

// writeCatCfg 写一份最小 cat.cfg（思考强度字段）。
func writeCatCfg(t *testing.T, dataRoot, catKey, effort string) {
	t.Helper()
	path := filepath.Join(dataRoot, "sessions", catKey, "cat.cfg")
	cfg := &config.CatCfg{ID: catKey, DisplayName: catKey, ReasoningEffort: effort}
	if err := config.SaveCatCfg(path, cfg); err != nil {
		t.Fatalf("cat.cfg 写入失败：%v", err)
	}
}

// TestInjectDirtyFor 生效注入面落后判定——视图注入报告快照 vs 生效模式解析值（前文挂载类四字段）。
func TestInjectDirtyFor(t *testing.T) {
	dir := t.TempDir()
	writeCatCfg(t, dir, "majordomo", "high")
	modeStore, defaultID, _ := newChatFaceModeStore(t)
	sess := session.NewSession("majordomo", session.NewContext(), nil, session.NewViewStore(filepath.Join(dir, "view.jsonl")))
	deps := &Deps{DataRoot: dir, LlmModeStore: modeStore}

	// 无注入报告 → 不 dirty
	if deps.InjectDirtyFor("majordomo", sess) {
		t.Fatal("无注入报告时不应判 dirty")
	}
	// 报告与生效模式一致 → 不 dirty
	sess.SetInjectReport(`{"mountLevel":0,"baseMountId":"","projectMount":"","toolPack":"mau"}`)
	if deps.InjectDirtyFor("majordomo", sess) {
		t.Fatal("注入报告与生效模式一致时不应判 dirty")
	}
	// 模式改 L3挂载（0→2）→ dirty
	cfg, ok := modeStore.TryGet(defaultID)
	if !ok {
		t.Fatal("默认模式缺失")
	}
	cfg.MountLevel = 2
	if err := modeStore.Save(cfg); err != nil {
		t.Fatalf("保存模式失败：%v", err)
	}
	if !deps.InjectDirtyFor("majordomo", sess) {
		t.Fatal("mountLevel 已改未生效 → 应判 dirty")
	}
	// 报告更新（就地生效后）→ 回不 dirty
	sess.SetInjectReport(`{"mountLevel":2,"baseMountId":"","projectMount":"","toolPack":"mau"}`)
	if deps.InjectDirtyFor("majordomo", sess) {
		t.Fatal("注入报告更新后应回不 dirty")
	}
	// 模式改 toolPack → dirty（报告 toolPack=mau）
	cfg.ToolPack = "codex-app"
	if err := modeStore.Save(cfg); err != nil {
		t.Fatalf("保存模式失败：%v", err)
	}
	if !deps.InjectDirtyFor("majordomo", sess) {
		t.Fatal("toolPack 已改未生效 → 应判 dirty")
	}
	// 旧报告缺字段（无 projectMount 等键）→ 不误报
	sess.SetInjectReport(`{"mountLevel":2}`)
	if deps.InjectDirtyFor("majordomo", sess) {
		t.Fatal("旧报告缺字段不应误报 dirty")
	}
}

// decodePayload 解析 JSON 回执为 map。
func decodePayload(t *testing.T, raw string) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatalf("回执非 JSON：%v（%s）", err, raw)
	}
	return payload
}
