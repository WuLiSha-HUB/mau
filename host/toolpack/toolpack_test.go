package toolpack

import (
	"encoding/json"
	"strings"
	"testing"
)

// expectedCounts 是八家包的工具数基线（与 tools/toolpack/extract.py + 抓包对齐）。
var expectedCounts = []struct {
	id    string
	count int
}{
	{"claude-code", 15},
	{"codex-cli", 14},
	{"dsh", 24},
	{"workbuddy-cli", 23},
	{"workbuddy-desktop", 25},
	{"codex-app", 12},
	{"claude-desktop", 0},
	{"antigravity", 10},
}

// TestCatalog 校验八家包齐备、序与计数与抓包一致。
func TestCatalog(t *testing.T) {
	if err := LoadError(); err != "" {
		t.Fatalf("嵌入数据加载失败: %s", err)
	}
	packs := Packs()
	if len(packs) != len(expectedCounts) {
		t.Fatalf("包数 = %d，期望 %d", len(packs), len(expectedCounts))
	}
	for i, want := range expectedCounts {
		got := packs[i]
		if got.ID != want.id {
			t.Errorf("packs[%d].ID = %q，期望 %q", i, got.ID, want.id)
		}
		if got.ToolCount != want.count {
			t.Errorf("%s ToolCount = %d，期望 %d", got.ID, got.ToolCount, want.count)
		}
		if len(got.Tools) != want.count {
			t.Errorf("%s len(Tools) = %d，期望 %d", got.ID, len(got.Tools), want.count)
		}
		if got.Name == "" || got.Short == "" || got.Source == "" {
			t.Errorf("%s 元信息缺字段（name/short/source）", got.ID)
		}
	}
	if SHA256() == "" {
		t.Error("SHA256 为空")
	}
}

// TestToolsWellFormed 校验每个包的工具三字段齐全、包内不重名、parameters 为对象 schema。
func TestToolsWellFormed(t *testing.T) {
	for _, pack := range Packs() {
		seen := map[string]bool{}
		for _, tool := range pack.Tools {
			if tool.Name == "" {
				t.Errorf("%s 有空工具名", pack.ID)
				continue
			}
			if seen[tool.Name] {
				t.Errorf("%s 工具名重复: %s", pack.ID, tool.Name)
			}
			seen[tool.Name] = true
			if strings.ContainsAny(tool.Name, " .") {
				t.Errorf("%s 工具名含非法字符（空格 / 点）: %q", pack.ID, tool.Name)
			}
			if len(tool.Parameters) == 0 {
				t.Errorf("%s/%s parameters 为空", pack.ID, tool.Name)
				continue
			}
			var obj map[string]json.RawMessage
			if err := json.Unmarshal(tool.Parameters, &obj); err != nil {
				t.Errorf("%s/%s parameters 非对象 JSON: %v", pack.ID, tool.Name, err)
				continue
			}
			if _, ok := obj["type"]; !ok {
				t.Errorf("%s/%s parameters 缺 type", pack.ID, tool.Name)
			}
		}
	}
}

// TestPackKeysOnlySchemas 校验包只带 tools 声明——不含 system / 计费头 / 身份头等顶层字段。
func TestPackKeysOnlySchemas(t *testing.T) {
	load()
	var raw struct {
		Version int                          `json:"version"`
		Note    string                       `json:"note"`
		Packs   []map[string]json.RawMessage `json:"packs"`
	}
	if err := json.Unmarshal(embeddedJSON, &raw); err != nil {
		t.Fatalf("顶层解析失败: %v", err)
	}
	allowedPackKeys := map[string]bool{"id": true, "name": true, "short": true, "source": true, "note": true, "toolCount": true, "tools": true}
	allowedToolKeys := map[string]bool{"name": true, "description": true, "parameters": true}
	for _, pack := range raw.Packs {
		for key := range pack {
			if !allowedPackKeys[key] {
				t.Errorf("包出现未登记顶层键: %q", key)
			}
		}
		var tools []map[string]json.RawMessage
		if err := json.Unmarshal(pack["tools"], &tools); err != nil {
			t.Errorf("tools 解析失败: %v", err)
			continue
		}
		for _, tool := range tools {
			for key := range tool {
				if !allowedToolKeys[key] {
					t.Errorf("工具出现未登记键: %q", key)
				}
			}
		}
	}
}

// TestNormalizeKnownLookup 校验寻址语义——空 / mau = mau 模式；未知回落 mau（Effective）。
func TestNormalizeKnownLookup(t *testing.T) {
	if Normalize("") != MauID || Normalize("  MAU ") != MauID {
		t.Error("Normalize 空 / MAU 应归一到 mau")
	}
	if !Known("") || !Known("mau") || !Known("dsh") || !Known("claude-code") {
		t.Error("Known 对 mau / dsh / claude-code 应成立")
	}
	if Known("no-such-pack") {
		t.Error("Known 对未知包应不成立")
	}
	if Effective("no-such-pack") != MauID {
		t.Error("Effective 未知值应回落 mau")
	}
	if Effective("Dsh") != "dsh" {
		t.Errorf("Effective 大小写归一无生效: %q", Effective("Dsh"))
	}
	if _, ok := Lookup(MauID); ok {
		t.Error("Lookup(mau) 应不命中厂商包")
	}
	pack, ok := Lookup("antigravity")
	if !ok || pack.ToolCount != 10 {
		t.Error("Lookup(antigravity) 应命中 10 件包")
	}
	if names := pack.ToolNames(); len(names) != 10 || names[0] != "read_file" {
		t.Errorf("antigravity 工具名首项异常: %v", names)
	}
}
