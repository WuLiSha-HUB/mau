package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"cathome5/host/config"
)

// newModeTestDeps 构造带端点池 + 空运行模式池的管理面依赖（模式文件不存在 → NeedsSeed 为真）。
func newModeTestDeps(t *testing.T) (*Deps, string) {
	t.Helper()
	deps, root := newTestDeps(t)
	deps.LlmModeStore = config.LoadLlmModeStore(filepath.Join(root, "config", "llm-modes.json"))
	cfg := config.LlmAPIConfig{
		SchemaVersion: 1,
		APIConfigID:   "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
		DisplayName:   "Rushiera",
		APIType:       "dsf4.1",
		Endpoint:      "http://127.0.0.1:18100/v1",
		DefaultModel:  "high",
	}
	if err := deps.LLMStore.Save(cfg, "sk-test"); err != nil {
		t.Fatalf("端点写入失败：%v", err)
	}
	return deps, root
}

// listLlmModes 读 GET /api/v1/llm-modes 并解析。
func listLlmModes(t *testing.T, deps *Deps) []llmModeItem {
	t.Helper()
	rec := do(t, deps, http.MethodGet, "/api/v1/llm-modes", "")
	var listed struct {
		Version int           `json:"version"`
		Items   []llmModeItem `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatalf("列表解析失败：%v (%s)", err, rec.Body.String())
	}
	if listed.Version != 1 {
		t.Fatalf("version 应为 1：%s", rec.Body.String())
	}
	return listed.Items
}

// TestLlmModesAutoSeed 首个 GET 自动生成默认模式计划——默认端点 + 其模型 + 全局思考（缺省 high）。
func TestLlmModesAutoSeed(t *testing.T) {
	deps, _ := newModeTestDeps(t)
	items := listLlmModes(t, deps)
	if len(items) != 1 {
		t.Fatalf("应自动生成 1 份默认模式，实际 %d", len(items))
	}
	item := items[0]
	if item.Label != "Rushiera：high：high" {
		t.Fatalf("默认模式计划文本不符：%q", item.Label)
	}
	if !item.IsDefault || item.IsBackup {
		t.Fatalf("默认模式标记不符：%+v", item)
	}
}

// TestLlmModesPostEmptyCloneDefault 空提交 = 复制默认模式（三字段与默认模式一模一样）。
func TestLlmModesPostEmptyCloneDefault(t *testing.T) {
	deps, _ := newModeTestDeps(t)
	seeded := listLlmModes(t, deps)
	if len(seeded) != 1 {
		t.Fatalf("应自动生成 1 份默认模式，实际 %d", len(seeded))
	}
	def := seeded[0]
	rec := do(t, deps, http.MethodPost, "/api/v1/llm-modes", `{"endpointName":"","model":"","thinking":"high"}`)
	var created struct {
		OK     bool   `json:"ok"`
		ModeID string `json:"modeId"`
		Error  string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("空提交回执解析失败：%v", err)
	}
	if !created.OK || created.ModeID == "" {
		t.Fatalf("空提交应成功（复制默认模式）：%s", rec.Body.String())
	}
	items := listLlmModes(t, deps)
	if len(items) != 2 {
		t.Fatalf("应 2 条模式，实际 %d", len(items))
	}
	var cloned llmModeItem
	for _, item := range items {
		if item.ModeID == created.ModeID {
			cloned = item
		}
	}
	if cloned.EndpointName != def.EndpointName || cloned.Model != def.Model || cloned.Thinking != def.Thinking || cloned.Label != def.Label {
		t.Fatalf("复制条目应与默认模式三字段一致：%+v vs %+v", cloned, def)
	}
	if cloned.IsDefault || cloned.IsBackup {
		t.Fatalf("复制条目不应带默认 / 备用标记：%+v", cloned)
	}
}

// TestLlmModesCRUDFlow 运行模式池——新建 / 列表 / 编辑 / 默认 / 备用 / 取消备用 / 删除 / 校验 / 删空不复活。
func TestLlmModesCRUDFlow(t *testing.T) {
	deps, _ := newModeTestDeps(t)
	listLlmModes(t, deps) // 触发默认模式生成

	add := do(t, deps, http.MethodPost, "/api/v1/llm-modes", `{"endpointName":"Rushiera","model":"high","thinking":"max"}`)
	var created struct {
		OK     bool   `json:"ok"`
		ModeID string `json:"modeId"`
		Error  string `json:"error"`
	}
	if err := json.Unmarshal(add.Body.Bytes(), &created); err != nil {
		t.Fatalf("新建回执解析失败：%v", err)
	}
	if !created.OK || created.ModeID == "" {
		t.Fatalf("新建失败：%s", add.Body.String())
	}

	items := listLlmModes(t, deps)
	if len(items) != 2 {
		t.Fatalf("应 2 条模式，实际 %d", len(items))
	}
	var seeded llmModeItem
	for _, item := range items {
		if item.ModeID != created.ModeID {
			seeded = item
		}
	}

	edit := do(t, deps, http.MethodPost, "/api/v1/llm-modes/edit",
		`{"modeId":"`+created.ModeID+`","endpointName":"Rushiera","model":"low-model","thinking":"low"}`)
	if !strings.Contains(edit.Body.String(), `"ok":true`) {
		t.Fatalf("编辑失败：%s", edit.Body.String())
	}
	items = listLlmModes(t, deps)
	foundEdited := false
	for _, item := range items {
		if item.ModeID == created.ModeID && item.Label == "Rushiera：low-model：low" {
			foundEdited = true
		}
	}
	if !foundEdited {
		t.Fatalf("编辑后标签未更新：%+v", items)
	}

	// 设为默认 → 原默认被清
	def := do(t, deps, http.MethodPost, "/api/v1/llm-modes/default", `{"modeId":"`+created.ModeID+`"}`)
	if !strings.Contains(def.Body.String(), `"ok":true`) {
		t.Fatalf("设默认失败：%s", def.Body.String())
	}
	items = listLlmModes(t, deps)
	for _, item := range items {
		if item.ModeID == created.ModeID && !item.IsDefault {
			t.Fatalf("新默认未置位：%+v", item)
		}
		if item.ModeID == seeded.ModeID && item.IsDefault {
			t.Fatalf("旧默认未清除：%+v", item)
		}
	}

	// 备用 → 唯一备用；空 id 取消备用
	backup := do(t, deps, http.MethodPost, "/api/v1/llm-modes/backup", `{"modeId":"`+seeded.ModeID+`"}`)
	if !strings.Contains(backup.Body.String(), `"ok":true`) {
		t.Fatalf("设备用失败：%s", backup.Body.String())
	}
	clearBackup := do(t, deps, http.MethodPost, "/api/v1/llm-modes/backup", `{"modeId":""}`)
	if !strings.Contains(clearBackup.Body.String(), `"ok":true`) {
		t.Fatalf("取消备用失败：%s", clearBackup.Body.String())
	}

	// 非法：端点名称不存在 / thinking 非法
	badEndpoint := do(t, deps, http.MethodPost, "/api/v1/llm-modes", `{"endpointName":"不存在","model":"m","thinking":"high"}`)
	if !strings.Contains(badEndpoint.Body.String(), "端点名称不存在于 LLM API 池") {
		t.Fatalf("未知端点应被拒：%s", badEndpoint.Body.String())
	}
	badThinking := do(t, deps, http.MethodPost, "/api/v1/llm-modes", `{"endpointName":"Rushiera","model":"m","thinking":"bogus"}`)
	if !strings.Contains(badThinking.Body.String(), "thinking 非法") {
		t.Fatalf("非法思考应被拒：%s", badThinking.Body.String())
	}

	// 删除 → 剩 1；删空后 GET 不再自动复活
	del := do(t, deps, http.MethodPost, "/api/v1/llm-modes/delete", `{"modeId":"`+created.ModeID+`"}`)
	if !strings.Contains(del.Body.String(), `"ok":true`) {
		t.Fatalf("删除失败：%s", del.Body.String())
	}
	delLast := do(t, deps, http.MethodPost, "/api/v1/llm-modes/delete", `{"modeId":"`+seeded.ModeID+`"}`)
	if !strings.Contains(delLast.Body.String(), `"ok":true`) {
		t.Fatalf("删除最后一条失败：%s", delLast.Body.String())
	}
	if items = listLlmModes(t, deps); len(items) != 0 {
		t.Fatalf("删空后不应自动复活：%+v", items)
	}
}

// TestRegisterChatPageRoutesLlmModes 对话页端口——运行模式 编辑 / 默认 / 备用 三路由已注册（非 404）。
func TestRegisterChatPageRoutesLlmModes(t *testing.T) {
	deps, _ := newModeTestDeps(t)
	listLlmModes(t, deps) // 触发默认模式生成
	mux := http.NewServeMux()
	RegisterChatPageRoutes(mux, deps)
	cases := []struct {
		path string
		body string
	}{
		{"/api/v1/llm-modes/default", `{"modeId":""}`},
		{"/api/v1/llm-modes/backup", `{"modeId":""}`},
		{"/api/v1/llm-modes/edit", `{"modeId":"","endpointName":"","model":"","thinking":""}`},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s 应已注册（200），实际 %d（%s）", tc.path, rec.Code, rec.Body.String())
		}
	}
}

// TestLlmModesMountLevel mount.level 打包进运行模式——新增 / 编辑 / 越界校验。
func TestLlmModesMountLevel(t *testing.T) {
	deps, _ := newModeTestDeps(t)
	listLlmModes(t, deps) // 触发默认模式生成

	rec := do(t, deps, http.MethodPost, "/api/v1/llm-modes", `{"endpointName":"Rushiera","model":"high","thinking":"max","mountLevel":2}`)
	var created struct {
		OK     bool   `json:"ok"`
		ModeID string `json:"modeId"`
		Error  string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("回执解析失败：%v", err)
	}
	if !created.OK || created.ModeID == "" {
		t.Fatalf("带 mountLevel 新建应成功：%s", rec.Body.String())
	}
	items := listLlmModes(t, deps)
	var got llmModeItem
	for _, item := range items {
		if item.ModeID == created.ModeID {
			got = item
		}
	}
	if got.MountLevel != 2 {
		t.Fatalf("mountLevel 应落盘为 2，实际 %d", got.MountLevel)
	}
	edit := do(t, deps, http.MethodPost, "/api/v1/llm-modes/edit", `{"modeId":"`+created.ModeID+`","endpointName":"Rushiera","model":"high","thinking":"max","mountLevel":3}`)
	if !strings.Contains(edit.Body.String(), `"ok":true`) {
		t.Fatalf("编辑 mountLevel 应成功：%s", edit.Body.String())
	}
	items = listLlmModes(t, deps)
	for _, item := range items {
		if item.ModeID == created.ModeID && item.MountLevel != 3 {
			t.Fatalf("编辑后 mountLevel 应为 3，实际 %d", item.MountLevel)
		}
	}
	bad := do(t, deps, http.MethodPost, "/api/v1/llm-modes", `{"endpointName":"Rushiera","model":"high","thinking":"max","mountLevel":4}`)
	if strings.Contains(bad.Body.String(), `"ok":true`) {
		t.Fatalf("mountLevel 越界应被拒：%s", bad.Body.String())
	}
}

// TestLlmModesToolPack 工具包进入运行模式（2026-12-27）——POST/edit 带 toolPack 落盘并回显；
// GET 带 toolPacks 选项清单（首项 "" 跟随本猫 + mau + 厂商包）；非法值被拒。
func TestLlmModesToolPack(t *testing.T) {
	deps, _ := newModeTestDeps(t)
	items := listLlmModes(t, deps) // 触发默认模式 seed
	if len(items) != 1 {
		t.Fatalf("应 1 条默认模式，实际 %d", len(items))
	}
	if items[0].ToolPack != "" {
		t.Fatalf("默认模式 toolPack 应为空（跟随本猫），实际 %q", items[0].ToolPack)
	}
	rec := do(t, deps, http.MethodGet, "/api/v1/llm-modes", "")
	var listed struct {
		ToolPacks []toolPackChoice `json:"toolPacks"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatalf("toolPacks 解析失败：%v", err)
	}
	if len(listed.ToolPacks) < 2 || listed.ToolPacks[0].ID != "" || listed.ToolPacks[1].ID != "mau" {
		t.Fatalf("toolPacks 头两项应为 跟随本猫(空) / mau：%+v", listed.ToolPacks)
	}
	add := do(t, deps, http.MethodPost, "/api/v1/llm-modes", `{"endpointName":"Rushiera","model":"high","thinking":"max","toolPack":"dsh"}`)
	var created struct {
		OK     bool   `json:"ok"`
		ModeID string `json:"modeId"`
		Error  string `json:"error"`
	}
	if err := json.Unmarshal(add.Body.Bytes(), &created); err != nil {
		t.Fatalf("新建回执解析失败：%v", err)
	}
	if !created.OK {
		t.Fatalf("新建带 toolPack 失败：%s", add.Body.String())
	}
	items = listLlmModes(t, deps)
	for _, it := range items {
		if it.ModeID == created.ModeID && it.ToolPack != "dsh" {
			t.Fatalf("toolPack 落盘不符：%q", it.ToolPack)
		}
	}
	edit := do(t, deps, http.MethodPost, "/api/v1/llm-modes/edit",
		`{"modeId":"`+created.ModeID+`","endpointName":"Rushiera","model":"high","thinking":"max","toolPack":"mau"}`)
	if !strings.Contains(edit.Body.String(), `"ok":true`) {
		t.Fatalf("编辑 toolPack 失败：%s", edit.Body.String())
	}
	bad := do(t, deps, http.MethodPost, "/api/v1/llm-modes/edit",
		`{"modeId":"`+created.ModeID+`","endpointName":"Rushiera","model":"high","thinking":"max","toolPack":"bogus"}`)
	if strings.Contains(bad.Body.String(), `"ok":true`) {
		t.Fatalf("非法 toolPack 应被拒：%s", bad.Body.String())
	}
}
