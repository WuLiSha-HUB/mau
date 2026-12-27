package main

import (
	"encoding/json"
	"testing"

	"cathome5/host/config"
	"cathome5/host/session"
	"cathome5/host/toolpool"
)

// TestPackToolSpecs 工具包 → 会话声明面：空 / mau → nil；厂商包 = 包内 tools（三字段齐全）。
func TestPackToolSpecs(t *testing.T) {
	if specs, names, pack := packToolSpecs(&config.CatCfg{ToolPack: ""}); pack != nil || specs != nil || names != nil {
		t.Fatal("空 toolPack 应回落 mau 模式（零产出）")
	}
	if _, _, pack := packToolSpecs(&config.CatCfg{ToolPack: "mau"}); pack != nil {
		t.Fatal("toolPack=mau 应回落 mau 模式")
	}

	for _, tc := range []struct {
		id    string
		count int
		first string
	}{
		{"claude-code", 15, "Agent"},
		{"dsh", 24, "create_goal"},
		{"codex-cli", 14, "exec_command"},
		{"antigravity", 10, "read_file"},
	} {
		specs, names, pack := packToolSpecs(&config.CatCfg{ToolPack: tc.id})
		if pack == nil || pack.ID != tc.id {
			t.Fatalf("%s 未命中包: %+v", tc.id, pack)
		}
		if len(specs) != tc.count || len(names) != tc.count {
			t.Fatalf("%s 件数 = %d/%d（期望 %d）", tc.id, len(specs), len(names), tc.count)
		}
		if specs[0].Name != tc.first || names[0] != tc.first {
			t.Fatalf("%s 首件 = %q（期望 %q）", tc.id, specs[0].Name, tc.first)
		}
		if specs[0].Description == "" {
			t.Fatalf("%s 首件缺描述", tc.id)
		}
		var probe struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal([]byte(specs[0].ParametersJSON), &probe); err != nil || probe.Type != "object" {
			t.Fatalf("%s 首件 parameters 非对象 schema: %v", tc.id, err)
		}
	}
}

// TestApplySessionAuthPack 工具包模式授权面——只放行包内名（不查注册表）；切回 mau 走注册表名单。
func TestApplySessionAuthPack(t *testing.T) {
	reg := toolpool.NewRegistry([]toolpool.Def{
		{Name: "text-read", Group: "TextCat"},
		{Name: "file-tree", Group: "FileCat"},
	}, nil, nil)
	sess := session.NewSession("cat-x", session.NewContext(), nil, nil)

	names := applySessionAuth(reg, sess, "cat-x", &config.CatCfg{ToolPack: "antigravity"}, nil)
	if len(names) != 10 || names[0] != "read_file" {
		t.Fatalf("工具包授权名不符: %v", names)
	}

	back := applySessionAuth(reg, sess, "cat-x", &config.CatCfg{ToolPack: "", ToolNames: "text-read"}, nil)
	if len(back) != 1 || back[0] != "text-read" {
		t.Fatalf("切回 mau 后授权名不符: %v", back)
	}
}

// TestPackToolSpecsModeToolPackOverridesCat 运行模式级 toolPack（2026-12-27）——
// 生效模式 ToolPack 非空时压过本猫 cat.cfg.toolPack；空串回落本猫；"mau" 强制 mau 模式。
func TestPackToolSpecsModeToolPackOverridesCat(t *testing.T) {
	cfg := &config.CatCfg{ToolPack: "claude-code"}
	// 模式级 = dsh → 取 dsh 包（24 件），不是 cat 级 claude-code
	active := &config.LlmModeConfig{ToolPack: "dsh"}
	specs, names, pack := packToolSpecsFor(cfg, active)
	if pack == nil || pack.ID != "dsh" || len(specs) != 24 || names[0] != "create_goal" {
		t.Fatalf("模式级 toolPack=dsh 应压过 cat 级 claude-code: pack=%+v n=%d", pack, len(specs))
	}
	// 模式级空串 → 回落本猫 cat.cfg.toolPack（claude-code）
	specs, _, pack = packToolSpecsFor(cfg, &config.LlmModeConfig{})
	if pack == nil || pack.ID != "claude-code" || len(specs) != 15 {
		t.Fatalf("模式级 toolPack 空应回落本猫 claude-code: %+v", pack)
	}
	// 模式级 = mau → 强制 mau 模式（nil，即便 cat 级是厂商包）
	if _, _, pack := packToolSpecsFor(cfg, &config.LlmModeConfig{ToolPack: "mau"}); pack != nil {
		t.Fatalf("模式级 toolPack=mau 应强制 mau 模式: %+v", pack)
	}
	// 无 active → 本猫口径（兼容旧行为）
	if _, _, pack := packToolSpecsFor(cfg, nil); pack == nil || pack.ID != "claude-code" {
		t.Fatalf("active=nil 应回落本猫 claude-code: %+v", pack)
	}
}
