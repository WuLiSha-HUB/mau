package admin

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"cathome5/host/config"
)

// toolPackBody 解析 /api/v1/toolpack 响应。
type toolPackBody struct {
	OK       bool             `json:"ok"`
	Cat      string           `json:"cat"`
	ToolPack string           `json:"toolPack"`
	Error    string           `json:"error"`
	Packs    []ToolPackOption `json:"packs"`
}

// TestToolPackGetPost 走一遍工具包读写：读 mau 默认 → 切 dsh → 再读 → 回 mau → 未知包拒绝。
func TestToolPackGetPost(t *testing.T) {
	deps, root := newTestDeps(t)
	cfgPath := filepath.Join(root, "sessions", "majordomo", "cat.cfg")

	// 1) 默认 = mau 模式；packs = mau + 八家
	rec := do(t, deps, http.MethodGet, "/api/v1/toolpack?cat=majordomo", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET 状态码 %d: %s", rec.Code, rec.Body.String())
	}
	var got toolPackBody
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("GET 解析失败: %v", err)
	}
	if !got.OK || got.ToolPack != "mau" || got.Cat != "majordomo" {
		t.Fatalf("GET 默认值不符: %+v", got)
	}
	if len(got.Packs) != 9 {
		t.Fatalf("packs 数 = %d（期望 9 = mau + 8 家）", len(got.Packs))
	}
	if got.Packs[0].ID != "mau" {
		t.Fatalf("packs[0] 应为 mau，实得 %q", got.Packs[0].ID)
	}
	if got.Packs[0].ToolCount != 2 {
		t.Errorf("mau 模式 toolCount = %d（期望 2 = 本猫 text-read + 特权 majordomo-cmd）", got.Packs[0].ToolCount)
	}
	found := false
	for _, option := range got.Packs {
		if option.ID == "dsh" {
			found = true
			if option.ToolCount != 24 {
				t.Errorf("dsh toolCount = %d（期望 24）", option.ToolCount)
			}
		}
	}
	if !found {
		t.Error("packs 缺 dsh")
	}

	// 2) 切 dsh——落盘 cat.cfg.toolPack = dsh
	rec = do(t, deps, http.MethodPost, "/api/v1/toolpack", `{"cat":"majordomo","pack":"dsh"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST 状态码 %d: %s", rec.Code, rec.Body.String())
	}
	got = toolPackBody{}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("POST 解析失败: %v", err)
	}
	if !got.OK || got.ToolPack != "dsh" {
		t.Fatalf("POST 回执不符: %+v", got)
	}
	cfg, err := config.LoadCatCfg(cfgPath)
	if err != nil {
		t.Fatalf("重读 cat.cfg 失败: %v", err)
	}
	if cfg.ToolPack != "dsh" {
		t.Fatalf("cat.cfg.toolPack = %q（期望 dsh）", cfg.ToolPack)
	}

	// 3) 再读 = dsh
	rec = do(t, deps, http.MethodGet, "/api/v1/toolpack?cat=majordomo", "")
	got = toolPackBody{}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got.ToolPack != "dsh" {
		t.Fatalf("GET 切后 = %q（期望 dsh）", got.ToolPack)
	}

	// 4) 切回 mau——落盘空串（旧 cat.cfg 字节形态不变）
	rec = do(t, deps, http.MethodPost, "/api/v1/toolpack", `{"cat":"majordomo","pack":"mau"}`)
	got = toolPackBody{}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if !got.OK || got.ToolPack != "mau" {
		t.Fatalf("切回 mau 回执不符: %+v", got)
	}
	cfg, _ = config.LoadCatCfg(cfgPath)
	if cfg.ToolPack != "" {
		t.Fatalf("切回 mau 后 cat.cfg.toolPack = %q（期望空串）", cfg.ToolPack)
	}

	// 5) 未知包拒绝且不改盘
	rec = do(t, deps, http.MethodPost, "/api/v1/toolpack", `{"cat":"majordomo","pack":"no-such"}`)
	got = toolPackBody{}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got.OK || got.Error == "" {
		t.Fatalf("未知包应具名拒绝: %s", rec.Body.String())
	}
	cfg, _ = config.LoadCatCfg(cfgPath)
	if cfg.ToolPack != "" {
		t.Fatalf("未知包不应改盘: %q", cfg.ToolPack)
	}
}

// TestCatConfigToolPackField cat-config 读写 toolPack 字段——穷举非法值拒绝。
func TestCatConfigToolPackField(t *testing.T) {
	deps, root := newTestDeps(t)
	cfgPath := filepath.Join(root, "sessions", "majordomo", "cat.cfg")

	rec := do(t, deps, http.MethodPost, "/api/v1/cat-config", `{"cat":"majordomo","toolPack":"antigravity"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST cat-config 状态码 %d: %s", rec.Code, rec.Body.String())
	}
	var write struct {
		OK       bool   `json:"ok"`
		ToolPack string `json:"toolPack"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &write)
	if !write.OK || write.ToolPack != "antigravity" {
		t.Fatalf("cat-config 写回执不符: %s", rec.Body.String())
	}
	cfg, _ := config.LoadCatCfg(cfgPath)
	if cfg.ToolPack != "antigravity" {
		t.Fatalf("cat.cfg.toolPack = %q（期望 antigravity）", cfg.ToolPack)
	}

	rec = do(t, deps, http.MethodPost, "/api/v1/cat-config", `{"cat":"majordomo","toolPack":"bogus-pack"}`)
	if rec.Code == http.StatusOK && !jsonHasOKFalse(rec.Body.Bytes()) {
		t.Fatalf("非法 toolPack 应拒绝: %s", rec.Body.String())
	}
	cfg, _ = config.LoadCatCfg(cfgPath)
	if cfg.ToolPack != "antigravity" {
		t.Fatalf("非法值不应改盘（应保持 antigravity）: %q", cfg.ToolPack)
	}

	// GET 回显 toolPack + toolPacks 清单
	rec = do(t, deps, http.MethodGet, "/api/v1/cat-config?cat=majordomo", "")
	var got struct {
		OK        bool             `json:"ok"`
		ToolPack  string           `json:"toolPack"`
		ToolPacks []ToolPackOption `json:"toolPacks"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if !got.OK || got.ToolPack != "antigravity" || len(got.ToolPacks) != 9 {
		t.Fatalf("GET cat-config toolPack 回显不符: %s", rec.Body.String())
	}
}

// jsonHasOKFalse 响应是否 ok:false。
func jsonHasOKFalse(body []byte) bool {
	var v struct {
		OK bool `json:"ok"`
	}
	if err := json.Unmarshal(body, &v); err != nil {
		return false
	}
	return !v.OK
}

// TestCatDefaultToolPack 模板默认工具包——POST 落盘 / GET 回显 / toolPacks 带工具名清单 / 非法值拒绝。
func TestCatDefaultToolPack(t *testing.T) {
	deps, root := newTestDeps(t)
	body := `{"baseRole":"基础","defaultToolNames":"text-read","defaultToolPack":"dsh","defaultInjectList":[],"defaultEnabledRoots":[],"defaultPacks":[]}`
	rec := do(t, deps, http.MethodPost, "/api/v1/cat-default", body)
	if !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("模板默认工具包写入失败: %s", rec.Body.String())
	}
	tpl, err := config.LoadCatDefault(filepath.Join(root, "config", "cat-default.cfg"))
	if err != nil || tpl.DefaultToolPack != "dsh" {
		t.Fatalf("defaultToolPack 落盘不符: %v / %+v", err, tpl)
	}

	// GET 回显 defaultToolPack + toolPacks（含 tools 名清单——模板面「具体工具」用）
	rec = do(t, deps, http.MethodGet, "/api/v1/cat-default", "")
	var got struct {
		OK              bool             `json:"ok"`
		DefaultToolPack string           `json:"defaultToolPack"`
		ToolPacks       []ToolPackOption `json:"toolPacks"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if !got.OK || got.DefaultToolPack != "dsh" || len(got.ToolPacks) != 9 {
		t.Fatalf("GET cat-default 回显不符: %s", rec.Body.String())
	}
	for _, option := range got.ToolPacks {
		if option.ID == "dsh" {
			if len(option.Tools) != 24 || option.Tools[0] != "create_goal" {
				t.Fatalf("dsh tools 名清单不符: %v", option.Tools)
			}
		}
		if option.ID == "mau" && len(option.Tools) != 0 {
			t.Fatalf("mau 模式不应带 tools 清单: %v", option.Tools)
		}
	}

	// 非法值拒绝
	rec = do(t, deps, http.MethodPost, "/api/v1/cat-default", `{"baseRole":"基础","defaultToolPack":"bogus"}`)
	if !jsonHasOKFalse(rec.Body.Bytes()) {
		t.Fatalf("非法 defaultToolPack 应拒绝: %s", rec.Body.String())
	}

	// 切回 mau —— 落盘空串
	rec = do(t, deps, http.MethodPost, "/api/v1/cat-default", `{"baseRole":"基础","defaultToolPack":"mau"}`)
	if !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("切回 mau 失败: %s", rec.Body.String())
	}
	tpl, _ = config.LoadCatDefault(filepath.Join(root, "config", "cat-default.cfg"))
	if tpl.DefaultToolPack != "" {
		t.Fatalf("切回 mau 后 defaultToolPack 应为空串: %q", tpl.DefaultToolPack)
	}
}

// TestCatConfigFollowSyncsToolPack 点亮跟随（followDefaultTools）——模板默认工具包同步到猫 cat.cfg。
func TestCatConfigFollowSyncsToolPack(t *testing.T) {
	deps, root := newTestDeps(t)
	tpl := &config.CatDefault{BaseRole: "基础", DefaultToolNames: "text-read", DefaultToolPack: "antigravity"}
	if err := config.SaveCatDefault(filepath.Join(root, "config", "cat-default.cfg"), tpl); err != nil {
		t.Fatalf("写模板失败: %v", err)
	}
	rec := do(t, deps, http.MethodPost, "/api/v1/cat-config", `{"cat":"majordomo","followDefaultTools":true}`)
	if !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("点亮跟随失败: %s", rec.Body.String())
	}
	cfg, _ := config.LoadCatCfg(filepath.Join(root, "sessions", "majordomo", "cat.cfg"))
	if cfg.ToolPack != "antigravity" {
		t.Fatalf("跟随点亮应同步模板工具包: %q", cfg.ToolPack)
	}
}

// TestToolPackPostAutoUnfollow 手工切工具包——值真变且在建跟随 → 自动关 followDefaultTools（与 toolNames 同口径）。
func TestToolPackPostAutoUnfollow(t *testing.T) {
	deps, root := newTestDeps(t)
	cfgPath := filepath.Join(root, "sessions", "majordomo", "cat.cfg")
	cfg, _ := config.LoadCatCfg(cfgPath)
	cfg.FollowDefaultTools = true
	if err := config.SaveCatCfg(cfgPath, cfg); err != nil {
		t.Fatalf("写 cat.cfg 失败: %v", err)
	}
	rec := do(t, deps, http.MethodPost, "/api/v1/toolpack", `{"cat":"majordomo","pack":"codex-cli"}`)
	var got struct {
		OK             bool     `json:"ok"`
		ToolPack       string   `json:"toolPack"`
		AutoUnfollowed []string `json:"autoUnfollowed"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if !got.OK || got.ToolPack != "codex-cli" || len(got.AutoUnfollowed) != 1 || got.AutoUnfollowed[0] != "tools" {
		t.Fatalf("自动独立回执不符: %s", rec.Body.String())
	}
	cfg, _ = config.LoadCatCfg(cfgPath)
	if cfg.FollowDefaultTools || cfg.ToolPack != "codex-cli" {
		t.Fatalf("应关 followDefaultTools 并落 toolPack: %+v", cfg)
	}
	// 值未变（重复提交同包）→ 不应出现 autoUnfollowed
	rec = do(t, deps, http.MethodPost, "/api/v1/toolpack", `{"cat":"majordomo","pack":"codex-cli"}`)
	got = struct {
		OK             bool     `json:"ok"`
		ToolPack       string   `json:"toolPack"`
		AutoUnfollowed []string `json:"autoUnfollowed"`
	}{}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if !got.OK || len(got.AutoUnfollowed) != 0 {
		t.Fatalf("同包重提交不应自动独立: %s", rec.Body.String())
	}
}
