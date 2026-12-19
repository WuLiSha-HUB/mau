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

	names := applySessionAuth(reg, sess, "cat-x", &config.CatCfg{ToolPack: "antigravity"})
	if len(names) != 10 || names[0] != "read_file" {
		t.Fatalf("工具包授权名不符: %v", names)
	}

	back := applySessionAuth(reg, sess, "cat-x", &config.CatCfg{ToolPack: "", ToolNames: "text-read"})
	if len(back) != 1 || back[0] != "text-read" {
		t.Fatalf("切回 mau 后授权名不符: %v", back)
	}
}
