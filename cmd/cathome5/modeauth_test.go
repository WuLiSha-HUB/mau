package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"cathome5/host/admin"
	"cathome5/host/config"
	"cathome5/host/llm"
	"cathome5/host/session"
	"cathome5/host/toolpool"
)

// modeAuthFixture 生效运行模式切换 → 授权面重算的测试夹具。
//
// 运行模式池：默认模式 toolPack=mau · 备用模式 toolPack=antigravity（厂商包）；
// fake Apply = main.Apply 的授权面段（同源 applySessionAuth + SetCatRunModeAdjust 回写）。
type modeAuthFixture struct {
	deps  *admin.Deps
	cfg   *config.CatCfg
	sess  *session.Session
	store *config.LlmModeStore
}

func newModeAuthFixture(t *testing.T) *modeAuthFixture {
	t.Helper()
	dir := t.TempDir()
	modes := []config.LlmModeConfig{
		{SchemaVersion: 1, ModeID: "11111111-1111-1111-1111-111111111111", EndpointName: "e", Model: "m", Thinking: "high", ToolPack: "mau", IsDefault: true},
		{SchemaVersion: 1, ModeID: "22222222-2222-2222-2222-222222222222", EndpointName: "e", Model: "m", Thinking: "high", ToolPack: "antigravity", IsBackup: true},
	}
	raw, err := json.Marshal(modes)
	if err != nil {
		t.Fatalf("序列化模式池失败: %v", err)
	}
	writeModeInjectFile(t, filepath.Join(dir, "config", "llm-modes.json"), string(raw))
	modeStore := config.LoadLlmModeStore(filepath.Join(dir, "config", "llm-modes.json"))
	if modeStore.LastError() != "" {
		t.Fatalf("模式池加载失败: %s", modeStore.LastError())
	}
	cfg := &config.CatCfg{
		ID: "cat-x", DisplayName: "cat-x", ToolNames: "text-read",
		RunModeAdjust: &config.RunModeAdjust{ModeID: "11111111-1111-1111-1111-111111111111"},
	}
	if err := config.SaveCatCfg(filepath.Join(dir, "sessions", "cat-x", "cat.cfg"), cfg); err != nil {
		t.Fatalf("写 cat.cfg 失败: %v", err)
	}
	reg := toolpool.NewRegistry([]toolpool.Def{{Name: "text-read", Group: "TextCat"}}, nil, nil)
	sess := session.NewSession("cat-x", session.NewContext(), nil, nil)
	sess.SetAPIRole(&llm.EndpointRole{})
	sess.SetCatRunModeAdjust(cfg.RunModeAdjust.ModeID, "", "")
	deps := &admin.Deps{
		DataRoot:     dir,
		LlmModeStore: modeStore,
		Apply: func(catKey string, c *config.CatCfg) {
			if c.RunModeAdjust != nil {
				sess.SetCatRunModeAdjust(c.RunModeAdjust.ModeID, c.RunModeAdjust.Model, c.RunModeAdjust.Thinking)
			} else {
				sess.SetCatRunModeAdjust("", "", "")
			}
			applySessionAuth(reg, sess, catKey, c, activeModePtr(sess, modeStore))
		},
	}
	return &modeAuthFixture{deps: deps, cfg: cfg, sess: sess, store: modeStore}
}

// TestToggleAPIRoleReappliesAuth 端点角色切换后授权面重算——复现 2026-12-28 TOOL_FORBIDDEN：
// 「备用模式 → 默认模式」切回后 authorizer 停在 codex-app（包内）名单 → 所有 mau 工具全拒。
// 修后：切角色 → ReapplyCatCfg → 授权面随生效 toolPack 走（包内名 ⇄ mau 名单）。
func TestToggleAPIRoleReappliesAuth(t *testing.T) {
	f := newModeAuthFixture(t)
	// 初始（主要 + 默认模式 mau）：授权面 = mau 名单
	f.deps.Apply("cat-x", f.cfg)
	if !f.sess.ToolAuthorized("text-read") || f.sess.ToolAuthorized("read_file") {
		t.Fatal("初始（默认模式 mau）授权面应为 mau 名单：text-read 可调 / read_file 不可调")
	}

	// 切备用 → 生效模式 antigravity（toolPack）→ 授权面 = 包内名
	if got := toggleAPIRoleFor(f.deps, "cat-x", f.sess); !strings.Contains(got, `"role":"备用"`) {
		t.Fatalf("切备用回执不符: %s", got)
	}
	if !f.sess.ToolAuthorized("read_file") || f.sess.ToolAuthorized("text-read") {
		t.Fatal("切备用（toolPack=antigravity）后授权面应为包内名")
	}

	// 切回主要 → 授权面必须回到 mau 名单（旧实现停在包内名单 → 全禁）
	if got := toggleAPIRoleFor(f.deps, "cat-x", f.sess); !strings.Contains(got, `"role":"主要"`) {
		t.Fatalf("切回主要回执不符: %s", got)
	}
	if !f.sess.ToolAuthorized("text-read") {
		t.Fatal("切回主要后 text-read 应恢复可调（授权面没随生效模式重算）")
	}
	if f.sess.ToolAuthorized("read_file") {
		t.Fatal("切回主要后包内名 read_file 不应仍放行")
	}
}

// TestRunModeOverrideReappliesAuth 会话级运行模式选定 / 清除同样重算授权面。
func TestRunModeOverrideReappliesAuth(t *testing.T) {
	f := newModeAuthFixture(t)
	f.deps.Apply("cat-x", f.cfg)

	// 会话级选定备用模式（toolPack=antigravity）→ 授权面跟到包内名
	setRunModeOverrideFor(f.deps, "cat-x", f.sess, "22222222-2222-2222-2222-222222222222")
	if !f.sess.ToolAuthorized("read_file") || f.sess.ToolAuthorized("text-read") {
		t.Fatal("会话级选定备用模式后授权面应为包内名")
	}
	// 清除选定（modeId 空）→ 回默认模式 → 授权面回 mau 名单
	setRunModeOverrideFor(f.deps, "cat-x", f.sess, "")
	if !f.sess.ToolAuthorized("text-read") || f.sess.ToolAuthorized("read_file") {
		t.Fatal("清除会话级选定后授权面应回 mau 名单")
	}
}

// TestRebuildSpecsForPackBranchRecomputesAuth session.new 的声明面重建在包分支也要重算授权面
// （旧实现包分支提前 return 跳过 applySessionAuth → 授权面停留旧名单）。
func TestRebuildSpecsForPackBranchRecomputesAuth(t *testing.T) {
	reg := toolpool.NewRegistry([]toolpool.Def{{Name: "text-read", Group: "TextCat"}}, nil, nil)
	sess := session.NewSession("cat-x", session.NewContext(), nil, nil)
	router := &commandRouter{Registry: reg}

	// mau 模式重建：授权面 = mau 名单
	router.rebuildSpecsFor("cat-x", sess, &config.CatCfg{ToolNames: "text-read"})
	if !sess.ToolAuthorized("text-read") {
		t.Fatal("mau 模式重建后应放行 text-read")
	}

	// 工具包模式重建（本猫 toolPack=antigravity）→ 声明面 = 包内 tools，授权面 = 包内名
	specs := router.rebuildSpecsFor("cat-x", sess, &config.CatCfg{ToolNames: "text-read", ToolPack: "antigravity"})
	if len(specs) != 10 || specs[0].Name != "read_file" {
		t.Fatalf("工具包声明面不符: n=%d", len(specs))
	}
	if !sess.ToolAuthorized("read_file") {
		t.Fatal("包模式重建后包内名 read_file 应放行（包分支没重算授权面）")
	}
	if sess.ToolAuthorized("text-read") {
		t.Fatal("包模式重建后旧 mau 名 text-read 不应仍放行")
	}
}
