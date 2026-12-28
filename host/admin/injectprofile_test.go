package admin

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cathome5/host/config"
	"cathome5/host/session"
)

// TestInjectProfilesHandlers 前文方案池三端点——GET 首项 Mau默认；POST 新建 / 更新 / 重名拒；
// delete 内置拒 / 自建删。
func TestInjectProfilesHandlers(t *testing.T) {
	deps, _ := newModeTestDeps(t)

	rec := do(t, deps, http.MethodGet, "/api/v1/inject-profiles", "")
	var listed struct {
		OK    bool                   `json:"ok"`
		Items []config.InjectProfile `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatalf("列表解析失败：%v (%s)", err, rec.Body.String())
	}
	if !listed.OK || len(listed.Items) != 1 || listed.Items[0].ID != config.MauDefaultProfileID || !listed.Items[0].Builtin {
		t.Fatalf("方案池应仅含内置 Mau默认：%s", rec.Body.String())
	}

	create := do(t, deps, http.MethodPost, "/api/v1/inject-profiles",
		`{"name":"写作方案","packs":["overwork"],"injectList":["ccbp:Base/L0","bad path"],"injectDisabled":["ccbp:Base/L0"]}`)
	var created struct {
		OK    bool   `json:"ok"`
		ID    string `json:"id"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil {
		t.Fatalf("新建回执解析失败：%v", err)
	}
	if !created.OK || created.ID == "" {
		t.Fatalf("新建方案应成功：%s", create.Body.String())
	}

	rec = do(t, deps, http.MethodGet, "/api/v1/inject-profiles", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatalf("列表解析失败：%v", err)
	}
	if len(listed.Items) != 2 || listed.Items[1].ID != created.ID || listed.Items[1].Name != "写作方案" {
		t.Fatalf("新建后方案池不符：%s", rec.Body.String())
	}
	if len(listed.Items[1].InjectList) != 1 || listed.Items[1].InjectList[0] != "ccbp:Base/L0" {
		t.Fatalf("非法注入路径应被过滤：%v", listed.Items[1].InjectList)
	}

	dup := do(t, deps, http.MethodPost, "/api/v1/inject-profiles", `{"name":"写作方案"}`)
	if strings.Contains(dup.Body.String(), `"ok":true`) || !strings.Contains(dup.Body.String(), "方案名已存在") {
		t.Fatalf("重名应被拒：%s", dup.Body.String())
	}

	upd := do(t, deps, http.MethodPost, "/api/v1/inject-profiles", `{"id":"`+created.ID+`","name":"写作方案2","packs":["overwork"],"injectList":["ccbp:Base/L0"]}`)
	if !strings.Contains(upd.Body.String(), `"ok":true`) {
		t.Fatalf("更新方案应成功：%s", upd.Body.String())
	}

	badBuiltin := do(t, deps, http.MethodPost, "/api/v1/inject-profiles/delete", `{"id":"`+config.MauDefaultProfileID+`"}`)
	if strings.Contains(badBuiltin.Body.String(), `"ok":true`) {
		t.Fatalf("内置 Mau默认 不可删：%s", badBuiltin.Body.String())
	}
	del := do(t, deps, http.MethodPost, "/api/v1/inject-profiles/delete", `{"id":"`+created.ID+`"}`)
	if !strings.Contains(del.Body.String(), `"ok":true`) {
		t.Fatalf("删除自建方案应成功：%s", del.Body.String())
	}
}

// TestLlmModesBaseMountId 运行模式的基础挂载（前文方案）——读写 / 校验 / 空提交克隆。
func TestLlmModesBaseMountId(t *testing.T) {
	deps, _ := newModeTestDeps(t)
	listLlmModes(t, deps) // 触发默认模式生成

	// 造一个自建方案
	create := do(t, deps, http.MethodPost, "/api/v1/inject-profiles", `{"name":"方案A","injectList":["ccbp:Base/L0"]}`)
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatalf("造方案失败：%s", create.Body.String())
	}

	bad := do(t, deps, http.MethodPost, "/api/v1/llm-modes", `{"endpointName":"Rushiera","model":"high","thinking":"max","baseMountId":"nope"}`)
	if strings.Contains(bad.Body.String(), `"ok":true`) {
		t.Fatalf("不存在的方案应被拒：%s", bad.Body.String())
	}

	rec := do(t, deps, http.MethodPost, "/api/v1/llm-modes", `{"endpointName":"Rushiera","model":"high","thinking":"max","baseMountId":"`+created.ID+`"}`)
	var modeCreated struct {
		OK     bool   `json:"ok"`
		ModeID string `json:"modeId"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &modeCreated); err != nil || !modeCreated.OK {
		t.Fatalf("带 baseMountId 新建应成功：%s", rec.Body.String())
	}
	items := listLlmModes(t, deps)
	found := false
	for _, item := range items {
		if item.ModeID == modeCreated.ModeID {
			found = true
			if item.BaseMountId != created.ID {
				t.Fatalf("baseMountId 应落盘为 %s，实际 %q", created.ID, item.BaseMountId)
			}
		}
	}
	if !found {
		t.Fatalf("新建模式未出现在列表：%+v", items)
	}

	// 编辑成内置 Mau默认 + 空提交克隆默认模式（带 baseMountId）
	var defID string
	for _, item := range items {
		if item.IsDefault {
			defID = item.ModeID
		}
	}
	editDef := do(t, deps, http.MethodPost, "/api/v1/llm-modes/edit", `{"modeId":"`+defID+`","endpointName":"Rushiera","model":"high","thinking":"high","mountLevel":2,"baseMountId":"`+config.MauDefaultProfileID+`"}`)
	if !strings.Contains(editDef.Body.String(), `"ok":true`) {
		t.Fatalf("编辑默认模式 baseMountId 应成功：%s", editDef.Body.String())
	}
	clone := do(t, deps, http.MethodPost, "/api/v1/llm-modes", `{}`)
	var cloneResp struct {
		OK     bool   `json:"ok"`
		ModeID string `json:"modeId"`
	}
	if err := json.Unmarshal(clone.Body.Bytes(), &cloneResp); err != nil || !cloneResp.OK {
		t.Fatalf("空提交复制默认模式应成功：%s", clone.Body.String())
	}
	for _, item := range listLlmModes(t, deps) {
		if item.ModeID == cloneResp.ModeID {
			if item.BaseMountId != config.MauDefaultProfileID || item.MountLevel != 2 {
				t.Fatalf("空提交克隆应带默认模式的 baseMountId / mountLevel：%+v", item)
			}
		}
	}
}

// TestInjectListMountLevelZero L3挂载 0 = 无：不携带——不追加 L3 段；Job 三件与档案四件照旧。
func TestInjectListMountLevelZero(t *testing.T) {
	deps, root := newTestDeps(t)
	seedFullProject(t, root, "Demo")
	got := deps.buildInjectListWithMount([]string{"ccbp:AGENTS.md"}, "Demo", "", 0, "", nil)
	for _, gone := range []string{"ccbp:L3/Demo", "ccbp:L3/Demo/readme.md"} {
		if contains(got, gone) {
			t.Fatalf("0 档不应挂 L3（%s）：%v", gone, got)
		}
	}
	for _, want := range []string{"ccbp:AGENTS.md", "ccbp:L2/Job/Demo/exp.md", "ccbp:Project/Demo/todo.md"} {
		if !contains(got, want) {
			t.Fatalf("0 档应保留 %s：%v", want, got)
		}
	}
	if deps.measureMountExtraBytes("Demo", 0) != 0 {
		t.Fatal("0 档额外语料应为 0")
	}
}

// TestInjectPreviewBaseMount 预览面——生效运行模式的基础挂载方案替换猫基础段；mountLevel=0 不挂 L3。
func TestInjectPreviewBaseMount(t *testing.T) {
	deps, root := newTestDeps(t)
	seedFullProject(t, root, "Demo")
	if err := config.SaveCustomInjectProfiles(root, []config.InjectProfile{
		{ID: "p-write", Name: "写作方案", InjectList: []string{"ccbp:NEWBASE.md"}},
	}); err != nil {
		t.Fatalf("写方案池失败：%v", err)
	}
	store := config.LoadLlmModeStore(filepath.Join(root, "config", "llm-modes.json"))
	mode := config.LlmModeConfig{
		SchemaVersion: 1,
		ModeID:        "11111111-1111-1111-1111-111111111111",
		EndpointName:  "主站",
		Model:         "m1",
		Thinking:      "high",
		MountLevel:    0,
		BaseMountId:   "p-write",
	}
	if err := store.Save(mode); err != nil {
		t.Fatalf("保存模式失败：%v", err)
	}
	config.SetActiveModeStore(store)
	defer config.SetActiveModeStore(nil)

	rec := do(t, deps, http.MethodGet, "/api/v1/inject/preview?cat=majordomo&project=Demo", "")
	var payload injectPreviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("预览解析失败：%v", err)
	}
	if payload.Level != 0 {
		t.Fatalf("默认模式 mountLevel=0 → 预览 level 应为 0，实际 %d", payload.Level)
	}
	list := decodeListJSON(t, payload.InjectList)
	if !contains(list, "ccbp:NEWBASE.md") {
		t.Fatalf("基础挂载方案未替换基础段：%v", list)
	}
	if contains(list, "ccbp:AGENTS.md") {
		t.Fatalf("方案替换后猫原基础段不应残留：%v", list)
	}
	if contains(list, "ccbp:L3/Demo") {
		t.Fatalf("level=0 预览不应挂 L3：%v", list)
	}
	if !contains(list, "ccbp:Project/Demo/todo.md") {
		t.Fatalf("档案四件应照旧：%v", list)
	}
	// 显式 level=2 → L3 主目录段回来
	rec = do(t, deps, http.MethodGet, "/api/v1/inject/preview?cat=majordomo&project=Demo&level=2", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("预览解析失败：%v", err)
	}
	if payload.Level != 2 {
		t.Fatalf("level=2 应生效，实际 %d", payload.Level)
	}
	if !contains(decodeListJSON(t, payload.InjectList), "ccbp:L3/Demo") {
		t.Fatalf("level=2 应挂 L3 主目录：%v", payload.InjectList)
	}
}

// TestInjectPreviewAndCatConfigFollowActiveMode 预览 / cat-config 读面按生效运行模式解析
// （会话级选定 → 本猫独立 → 备用角色 → 默认）——不再 cfg-only 只读默认模式。
func TestInjectPreviewAndCatConfigFollowActiveMode(t *testing.T) {
	deps, root := newTestDeps(t)
	seedFullProject(t, root, "Demo")
	if err := config.SaveCustomInjectProfiles(root, []config.InjectProfile{
		{ID: "p-backup", Name: "备用方案", InjectList: []string{"ccbp:NEWBASE.md"}},
	}); err != nil {
		t.Fatalf("写方案池失败：%v", err)
	}
	store := config.LoadLlmModeStore(filepath.Join(root, "config", "llm-modes.json"))
	def := config.LlmModeConfig{
		SchemaVersion: 1,
		ModeID:        "11111111-aaaa-bbbb-cccc-dddddddddddd",
		EndpointName:  "主站",
		Model:         "m1",
		Thinking:      "high",
		MountLevel:    config.MountLevelExpert,
		ProjectMount:  config.ProjectMountFull,
	}
	bak := config.LlmModeConfig{
		SchemaVersion: 1,
		ModeID:        "22222222-aaaa-bbbb-cccc-dddddddddddd",
		EndpointName:  "主站",
		Model:         "m2",
		Thinking:      "low",
		MountLevel:    config.MountLevelNormal,
		BaseMountId:   "p-backup",
		ProjectMount:  config.ProjectMountProject,
	}
	if err := store.Save(def); err != nil {
		t.Fatalf("保存默认模式失败：%v", err)
	}
	if err := store.Save(bak); err != nil {
		t.Fatalf("保存备用模式失败：%v", err)
	}
	if !store.SetBackup(bak.ModeID) {
		t.Fatal("设备用模式失败")
	}
	deps.LlmModeStore = store
	deps.Session = session.NewSession("majordomo", session.NewContext(), nil, nil)
	deps.Session.SetAPIRole(&testAPIRole{backup: true})

	rec := do(t, deps, http.MethodGet, "/api/v1/inject/preview?cat=majordomo&project=Demo", "")
	var preview injectPreviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &preview); err != nil {
		t.Fatalf("预览解析失败：%v (%s)", err, rec.Body.String())
	}
	if preview.Level != config.MountLevelNormal {
		t.Fatalf("备用角色激活 → 预览 level 应取备用模式 1，实际 %d", preview.Level)
	}
	list := decodeListJSON(t, preview.InjectList)
	if !contains(list, "ccbp:NEWBASE.md") {
		t.Fatalf("备用模式基础挂载方案应替换基础段：%v", list)
	}
	if !contains(list, "ccbp:Project/Demo/project.md") {
		t.Fatalf("备用模式 projectMount=project 应带 Project 档案四件：%v", list)
	}
	if contains(list, "ccbp:L2/Job/Demo/exp.md") {
		t.Fatalf("备用模式 projectMount=project 不应带 L2/Job 三件：%v", list)
	}
	if !contains(list, "ccbp:L3/Demo/readme.md") {
		t.Fatalf("备用模式 mountLevel=1 应带 L3 readme：%v", list)
	}

	var cfgPayload struct {
		ProjectMountLevel int `json:"projectMountLevel"`
	}
	rec = do(t, deps, http.MethodGet, "/api/v1/cat-config?cat=majordomo", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &cfgPayload); err != nil {
		t.Fatalf("cat-config 解析失败：%v", err)
	}
	if cfgPayload.ProjectMountLevel != config.MountLevelNormal {
		t.Fatalf("cat-config projectMountLevel 应取生效模式 1，实际 %d", cfgPayload.ProjectMountLevel)
	}

	// 会话级选定默认模式 → 优先于备用角色：预览切回 专家 / 完整 / 无基础方案
	deps.Session.SetRunModeOverride(def.ModeID)
	rec = do(t, deps, http.MethodGet, "/api/v1/inject/preview?cat=majordomo&project=Demo", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &preview); err != nil {
		t.Fatalf("预览解析失败：%v", err)
	}
	if preview.Level != config.MountLevelExpert {
		t.Fatalf("会话级选定默认模式 → 预览 level 应为 2，实际 %d", preview.Level)
	}
	list = decodeListJSON(t, preview.InjectList)
	if contains(list, "ccbp:NEWBASE.md") {
		t.Fatalf("会话级默认模式无基础方案——不应残留备用方案：%v", list)
	}
	for _, want := range []string{"ccbp:L3/Demo", "ccbp:L2/Job/Demo/exp.md", "ccbp:Project/Demo/project.md"} {
		if !contains(list, want) {
			t.Fatalf("会话级默认模式完整档缺 %s：%v", want, list)
		}
	}
}

// TestInjectProfilesSizeBytes GET /api/v1/inject-profiles 每项带 sizeBytes——方案启用集按注入展开
// （目录条目取一级 *.md，非 .md 不计）。
func TestInjectProfilesSizeBytes(t *testing.T) {
	deps, root := newTestDeps(t)
	docs := filepath.Join(root, "docs")
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatalf("建目录失败：%v", err)
	}
	if err := os.WriteFile(filepath.Join(docs, "a.md"), []byte(strings.Repeat("x", 100)), 0o644); err != nil {
		t.Fatalf("写文件失败：%v", err)
	}
	if err := os.WriteFile(filepath.Join(docs, "b.txt"), []byte(strings.Repeat("y", 50)), 0o644); err != nil {
		t.Fatalf("写文件失败：%v", err)
	}
	if err := config.SaveCustomInjectProfiles(root, []config.InjectProfile{
		{ID: "p-size", Name: "大小方案", InjectList: []string{"ccbp:docs/a.md"}},
		{ID: "p-dir", Name: "目录方案", InjectList: []string{"ccbp:docs"}},
	}); err != nil {
		t.Fatalf("写方案池失败：%v", err)
	}
	rec := do(t, deps, http.MethodGet, "/api/v1/inject-profiles", "")
	var listed struct {
		OK    bool                    `json:"ok"`
		Items []injectProfileListItem `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatalf("列表解析失败：%v (%s)", err, rec.Body.String())
	}
	byID := map[string]int64{}
	for _, item := range listed.Items {
		byID[item.ID] = item.SizeBytes
	}
	if byID["p-size"] != 100 {
		t.Fatalf("p-size sizeBytes 应为 100，实际 %d", byID["p-size"])
	}
	if byID["p-dir"] != 100 {
		t.Fatalf("p-dir sizeBytes 应为 100（目录一级 *.md；.txt 不计），实际 %d", byID["p-dir"])
	}
}
