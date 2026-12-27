package main

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"cathome5/host/config"
)

// TestCatCfgFieldsMatchStruct cat.cfg 字段规格表一致性哨兵（A466）——
// 表 ↔ config.CatCfg 字段一一对应（排除列取值带理由：身份 / 运行态 / 内部派生 / 退役 / 结构化独立面）。
func TestCatCfgFieldsMatchStruct(t *testing.T) {
	excluded := map[string]string{
		"id":                "身份（不是可写字段）",
		"running":           "运行态",
		"port":              "运行态",
		"toolsEmpty":        "内部派生（由 toolNames 写派生）",
		"projectMountLevel": "退役兜底（档位唯一归属运行模式）",
		"runModeAdjust":     "结构化本猫调整（独立写面）",
	}
	typ := reflect.TypeOf(config.CatCfg{})
	names := map[string]bool{}
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		name := strings.Split(field.Tag.Get("json"), ",")[0]
		if name == "" || name == "-" {
			name = field.Name
		}
		if _, skip := excluded[name]; skip {
			continue
		}
		names[name] = true
	}
	if len(names) != len(catCfgFields) {
		t.Fatalf("字段规格表 ↔ CatCfg 字段数不一致：表 %d / 结构 %d（新增字段忘了进表？）", len(catCfgFields), len(names))
	}
	for _, spec := range catCfgFields {
		if !names[spec.Name] {
			t.Fatalf("规格表字段在 CatCfg 无对应字段: %s", spec.Name)
		}
	}
}

// TestFormatCatCfgListsAllFieldSpecs FormatCatCfg 输出覆盖表内全部字段。
func TestFormatCatCfgListsAllFieldSpecs(t *testing.T) {
	cfg := &config.CatCfg{ID: "t1"}
	text := formatCatCfg("t1", cfg)
	for _, spec := range catCfgFields {
		if !strings.Contains(text, "\r\n  "+spec.Name+"=") {
			t.Fatalf("formatCatCfg 缺字段行: %s", spec.Name)
		}
	}
	if !strings.Contains(text, "\r\n  toolPack=mau") {
		t.Fatalf("读面应显示有效工具包（空 = mau）: %s", text)
	}
}

// TestCatCfgFieldNamesTextDerived 可用字段清单 = 规格表字段名 / 连接（派生一致）。
func TestCatCfgFieldNamesTextDerived(t *testing.T) {
	expected := ""
	for i := range catCfgFields {
		if i > 0 {
			expected += "/"
		}
		expected += catCfgFields[i].Name
	}
	if got := catCfgFieldNamesText(); got != expected {
		t.Fatalf("可用字段清单未由规格表派生:\ngot  %s\nwant %s", got, expected)
	}
	if !strings.Contains(catCfgFieldNamesText(), "toolPack") {
		t.Fatalf("清单应含新字段 toolPack: %s", catCfgFieldNamesText())
	}
}

// TestCatCfgFieldsAllHaveDelegates 每条规格的读 / 写委托非空 + 字段名不重复。
func TestCatCfgFieldsAllHaveDelegates(t *testing.T) {
	seen := map[string]bool{}
	for _, spec := range catCfgFields {
		if spec.Name == "" || spec.Read == nil || spec.Write == nil {
			t.Fatalf("规格不完整（Name/Read/Write 有一项为空）: %+v", spec)
		}
		if seen[spec.Name] {
			t.Fatalf("字段名重复: %s", spec.Name)
		}
		seen[spec.Name] = true
	}
}

// TestFindCatCfgFieldWriteApplies set 分派——规格表 Write 委托就地写入并回 applied 文本。
func TestFindCatCfgFieldWriteApplies(t *testing.T) {
	spec := findCatCfgField("themeColor")
	if spec == nil {
		t.Fatal("缺 themeColor 规格")
	}
	cfg := &config.CatCfg{}
	applied, errText := spec.Write(&commandRouter{}, cfg, "3", "t1")
	if errText != "" {
		t.Fatalf("themeColor 写入报错: %s", errText)
	}
	if cfg.ThemeColor != 3 || applied != "themeColor=3" {
		t.Fatalf("themeColor 写入结果不符: %d / %q", cfg.ThemeColor, applied)
	}
	if spec.Immediate {
		t.Fatal("themeColor 不该是立即生效字段")
	}
	apiSpec := findCatCfgField("apiConfigId")
	if apiSpec == nil || !apiSpec.Immediate {
		t.Fatal("apiConfigId 应立即生效（Immediate=true）")
	}
	packSpec := findCatCfgField("toolPack")
	if packSpec == nil {
		t.Fatal("缺 toolPack 规格")
	}
	packCfg := &config.CatCfg{ToolPack: "codex-app"}
	applied, errText = packSpec.Write(&commandRouter{}, packCfg, "mau", "t1")
	if errText != "" {
		t.Fatalf("toolPack 写 mau 报错: %s", errText)
	}
	if packCfg.ToolPack != "" || applied != "toolPack=mau" {
		t.Fatalf("toolPack=mau 应落空串（omitempty 字节形态不变）: %q / %q", packCfg.ToolPack, applied)
	}
	if _, errText = packSpec.Write(&commandRouter{}, packCfg, "no-such-pack", "t1"); !strings.Contains(errText, "toolPack 非法") {
		t.Fatalf("非法工具包应被拒绝: %s", errText)
	}
}

// TestCatCfgSetUnknownFieldListsSpecNames 非法字段回执的可用清单由规格表派生。
func TestCatCfgSetUnknownFieldListsSpecNames(t *testing.T) {
	router, _, _ := newCommandRouter(t)
	cfgPath := filepath.Join(router.DataRoot, "sessions", "majordomo", "cat.cfg")
	if err := config.SaveCatCfg(cfgPath, &config.CatCfg{ID: "majordomo", DisplayName: "majordomo"}); err != nil {
		t.Fatalf("写 cat.cfg 失败: %v", err)
	}
	got := router.catCfgSet("majordomo no-such-field x")
	if !strings.Contains(got, "非法字段: no-such-field") || !strings.Contains(got, "可用: "+catCfgFieldNamesText()) {
		t.Fatalf("非法字段回执未由规格表派生: %s", got)
	}
}
