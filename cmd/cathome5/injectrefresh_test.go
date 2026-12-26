package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cathome5/host/config"
	"cathome5/host/session"
	"cathome5/host/toolpool"
)

// TestRefreshInjectForWatchedOnly 注入面热刷新判据——只比对「确实进了前文」的 Base / Base_e 文件：
// 进了前文的改了 → 给新提示词；没进前文（未注入）的改了 → 零动作；未变 → 零动作。
func TestRefreshInjectForWatchedOnly(t *testing.T) {
	dataRoot := t.TempDir()
	ccbpRoot := t.TempDir()
	writeModeInjectFile(t, filepath.Join(ccbpRoot, "Base", "L0", "SOUL.md"), "基础词一")
	writeModeInjectFile(t, filepath.Join(ccbpRoot, "Base_e", "L0", "SOUL.md"), "英文层一")
	// 注入面只含 ccbp:Base/L0——Base_e 不在清单（没进前文）
	cfg := &config.CatCfg{ID: "majordomo", DisplayName: "主干", InjectList: []string{"ccbp:Base/L0"}}
	cfgPath := filepath.Join(dataRoot, "sessions", "majordomo", "cat.cfg")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	if err := config.SaveCatCfg(cfgPath, cfg); err != nil {
		t.Fatalf("写 cat.cfg 失败: %v", err)
	}

	sess := session.NewSession("majordomo", session.NewContext(), nil, nil)
	router := &commandRouter{
		DataRoot:  dataRoot,
		Workspace: &config.WorkspaceConfig{Roots: []config.RootEntry{{ID: "ccbp", Path: ccbpRoot, Writable: true}}},
		Pool:      &toolpool.Pool{},
		Registry:  &toolpool.Registry{},
		CatID:     "majordomo",
		Logf:      func(int, string, string) {},
	}

	// [1] 首次：建立指纹记录；当前 system 空 → 给出提示词
	prompt, _, _ := router.refreshInjectFor(sess)
	if !strings.Contains(prompt, "基础词一") {
		t.Fatalf("首次提示词应含注入内容: %q", prompt)
	}
	sess.Context.SetSystemPrompt(prompt) // 模拟 session.new 已落 system

	// [2] 未变 → 零动作
	if p, _, _ := router.refreshInjectFor(sess); p != "" {
		t.Fatalf("未变应零动作: %q", p)
	}

	// [3] 没进前文的 Base_e 改了 → 零动作（不比对）
	baseE := filepath.Join(ccbpRoot, "Base_e", "L0", "SOUL.md")
	writeModeInjectFile(t, baseE, "英文层二（改了，没进前文）")
	if err := os.Chtimes(baseE, time.Now().Add(time.Second), time.Now().Add(time.Second)); err != nil {
		t.Fatalf("改 mtime 失败: %v", err)
	}
	if p, _, _ := router.refreshInjectFor(sess); p != "" {
		t.Fatalf("未进前文的文件变动不应触发: %q", p)
	}

	// [4] 进前文的 Base/L0/SOUL.md 改了 → 给新提示词 + 提示点名变动文件
	soul := filepath.Join(ccbpRoot, "Base", "L0", "SOUL.md")
	writeModeInjectFile(t, soul, "基础词二（改写）")
	if err := os.Chtimes(soul, time.Now().Add(2*time.Second), time.Now().Add(2*time.Second)); err != nil {
		t.Fatalf("改 mtime 失败: %v", err)
	}
	p2, _, note := router.refreshInjectFor(sess)
	if !strings.Contains(p2, "基础词二") {
		t.Fatalf("改了应给新提示词: %q", p2)
	}
	if !strings.Contains(note, "Base/L0/SOUL.md") {
		t.Fatalf("提示应点名变动文件: %q", note)
	}
	sess.Context.SetSystemPrompt(p2)

	// [5] 刷新后再调 → 未变 → 零动作
	if p, _, _ := router.refreshInjectFor(sess); p != "" {
		t.Fatalf("刷新后应零动作: %q", p)
	}
}

// TestInInjectWatchTree 两棵树的路径判定——树内命中、树外不命中、前缀相似不算（BaseX 不是 Base）。
func TestInInjectWatchTree(t *testing.T) {
	root := t.TempDir()
	trees := []string{filepath.Join(root, "Base"), filepath.Join(root, "Base_e")}
	cases := map[string]bool{
		filepath.Join(root, "Base", "L0", "SOUL.md"):     true,
		filepath.Join(root, "Base_e", "L1", "30-ACT.md"): true,
		filepath.Join(root, "BaseX", "L0", "SOUL.md"):    false,
		filepath.Join(root, "L2", "mature", "heart.md"):  false,
		filepath.Join(root, "Base_e_SOUL.md"):            false,
	}
	for path, want := range cases {
		if got := inInjectWatchTree(trees, path); got != want {
			t.Fatalf("inInjectWatchTree(%q) 期望 %v，实际 %v", path, want, got)
		}
	}
}
