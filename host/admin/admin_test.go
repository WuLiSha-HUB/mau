package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cathome5/host/config"
	"cathome5/host/session"
	"cathome5/host/toolpool"
)

// newTestDeps 造一套最小管理面数据源（临时数据根 + 两条工具声明）。
func newTestDeps(t *testing.T) (*Deps, string) {
	t.Helper()
	root := t.TempDir()
	configDir := filepath.Join(root, "config")
	if err := os.MkdirAll(filepath.Join(root, "sessions", "majordomo"), 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	cfg := &config.CatCfg{
		ID:          "majordomo",
		DisplayName: "主干",
		APIConfigID: config.ZeroGUIDText,
		Persona:     "旧人设",
		ToolNames:   "text-read",
		InjectList:  []string{"ccbp:AGENTS.md"},
	}
	if err := config.SaveCatCfg(filepath.Join(root, "sessions", "majordomo", "cat.cfg"), cfg); err != nil {
		t.Fatalf("写 cat.cfg 失败: %v", err)
	}
	tpl := &config.CatDefault{BaseRole: "基础", DefaultToolNames: "text-read"}
	if err := config.SaveCatDefault(filepath.Join(configDir, "cat-default.cfg"), tpl); err != nil {
		t.Fatalf("写 cat-default.cfg 失败: %v", err)
	}
	pool := filepath.Join(configDir, "packs.json")
	if err := os.WriteFile(pool, []byte(`{"packs":{"overwork":{"desc":"收工加载包","paths":["ccbp:L2"]}}}`), 0o644); err != nil {
		t.Fatalf("写 packs.json 失败: %v", err)
	}
	registry := toolpool.NewRegistry([]toolpool.Def{
		{Name: "text-read", Group: "TextCat"},
		{Name: "file-tree", Group: "FileCat"},
		{Name: "majordomo-cmd", Group: "Majordomo", Privileged: true},
	}, nil, map[string]bool{"majordomo-cmd": true})
	store := config.LoadStore(configDir)
	schema := &config.Schema{}
	deps := &Deps{
		DataRoot:    root,
		Schema:      schema,
		Store:       store,
		Workspace:   &config.WorkspaceConfig{Roots: []config.RootEntry{{ID: "workspace", Path: root, Writable: true}, {ID: "ccbp", Path: root, Writable: true}}},
		Registry:    registry,
		LLMStore:    config.LoadLlmAPIStore(filepath.Join(configDir, "llm-api.json"), filepath.Join(root, "secrets", "llm-api.cfg")),
		CatID:       "majordomo",
		DisplayName: "主干",
		Running:     true,
		Port:        8079,
	}
	return deps, root
}

// do 发一次请求（mux 装配同生产路径）。
func do(t *testing.T, deps *Deps, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	Register(mux, deps)
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// objectKeyOrder 取顶层对象的键序（保序判定用）。
func objectKeyOrder(t *testing.T, body []byte) []string {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(string(body)))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		t.Fatalf("响应不是 JSON 对象: %s", string(body))
	}
	keys := make([]string, 0, 32)
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			t.Fatalf("取键失败: %v", err)
		}
		key, _ := keyToken.(string)
		keys = append(keys, key)
		var skip json.RawMessage
		if err := decoder.Decode(&skip); err != nil {
			t.Fatalf("跳值失败: %v", err)
		}
	}
	return keys
}

// TestCatConfigGetKeyOrder 响应字段与顺序逐条对齐 C# HandleCatConfigGet。
func TestCatConfigGetKeyOrder(t *testing.T) {
	deps, _ := newTestDeps(t)
	rec := do(t, deps, http.MethodGet, "/api/v1/cat-config?cat=majordomo", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 %d", rec.Code)
	}
	expected := []string{
		"ok", "cat", "displayName", "type", "apiConfigId", "persona", "toolNames", "injectList",
		"projectMount", "projectMountExpert", "projectMountLevel", "packs", "dbLibs", "allLibs", "dbLibsAvailable",
		"allPacks", "userInjectIdleOnly", "reasoningEffort", "appearanceId", "themeColor",
		"cacheKey", "roundSummary", "defaultReasoningEffort", "enabledRoots", "rootsEffective", "allRoots", "allToolNames",
		"allTools", "defectGroups", "staleToolNames", "apiOptions", "appearanceOptions",
		"toolPack", "toolPacks",
	}
	keys := objectKeyOrder(t, rec.Body.Bytes())
	if strings.Join(keys, ",") != strings.Join(expected, ",") {
		t.Fatalf("字段序不符:\n实得 %v\n期望 %v", keys, expected)
	}
}

// TestCatConfigPostMerge 字段级合并写——缺省字段逐字保留，提交字段落盘。
func TestCatConfigPostMerge(t *testing.T) {
	deps, root := newTestDeps(t)
	rec := do(t, deps, http.MethodPost, "/api/v1/cat-config", `{"cat":"majordomo","persona":"新人设"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 %d: %s", rec.Code, rec.Body.String())
	}
	cfg, err := config.LoadCatCfg(filepath.Join(root, "sessions", "majordomo", "cat.cfg"))
	if err != nil {
		t.Fatalf("重读失败: %v", err)
	}
	if cfg.Persona != "新人设" {
		t.Fatalf("persona 未更新: %q", cfg.Persona)
	}
	if cfg.DisplayName != "主干" || cfg.ToolNames != "text-read" {
		t.Fatalf("未提交字段被改写: display=%q tools=%q", cfg.DisplayName, cfg.ToolNames)
	}
	if len(cfg.InjectList) != 1 || cfg.InjectList[0] != "ccbp:AGENTS.md" {
		t.Fatalf("injectList 未逐字保留: %v", cfg.InjectList)
	}
}

// TestCatConfigPostToolNameFilter 池外工具名剔除并随回执出声。
func TestCatConfigPostToolNameFilter(t *testing.T) {
	deps, root := newTestDeps(t)
	rec := do(t, deps, http.MethodPost, "/api/v1/cat-config", `{"cat":"majordomo","toolNames":"text-read,dragons"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 %d: %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		OK               bool     `json:"ok"`
		ToolNames        string   `json:"toolNames"`
		RemovedToolNames []string `json:"removedToolNames"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("解析回执失败: %v", err)
	}
	if payload.ToolNames != "text-read" {
		t.Fatalf("落盘名单不符: %q", payload.ToolNames)
	}
	if len(payload.RemovedToolNames) != 1 || payload.RemovedToolNames[0] != "dragons" {
		t.Fatalf("剔除明细不符: %v", payload.RemovedToolNames)
	}
	cfg, _ := config.LoadCatCfg(filepath.Join(root, "sessions", "majordomo", "cat.cfg"))
	if cfg.ToolNames != "text-read" {
		t.Fatalf("磁盘名单不符: %q", cfg.ToolNames)
	}
}

// TestCatConfigPostRejects 显式非法值一律拒绝（displayName 空 / reasoningEffort 非法 / cat 穿越）。
func TestCatConfigPostRejects(t *testing.T) {
	deps, _ := newTestDeps(t)
	cases := []struct{ name, body, want string }{
		{"displayName 空", `{"cat":"majordomo","displayName":"  "}`, "displayName 不能为空"},
		{"reasoningEffort 非法", `{"cat":"majordomo","reasoningEffort":"ultra"}`, "reasoningEffort 非法"},
		{"cat 穿越", `{"cat":"../etc","persona":"x"}`, "cat 参数非法"},
		{"themeColor 非法", `{"cat":"majordomo","themeColor":-1}`, "themeColor 非法"},
	}
	for _, item := range cases {
		rec := do(t, deps, http.MethodPost, "/api/v1/cat-config", item.body)
		var payload struct {
			OK    bool   `json:"ok"`
			Error string `json:"error"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("%s: 解析回执失败: %v", item.name, err)
		}
		if payload.OK || !strings.Contains(payload.Error, item.want) {
			t.Fatalf("%s: 期望拒绝（%s），实得 ok=%v error=%q", item.name, item.want, payload.OK, payload.Error)
		}
	}
}

// TestCatConfigMultiCat 多猫寻址（d-1c）——GET 回该猫 31 字段 / POST 落盘该猫并回调 Apply / 未命中拒绝。
func TestCatConfigMultiCat(t *testing.T) {
	deps, root := newTestDeps(t)
	multiID := "1750000000000000101"
	if err := os.MkdirAll(filepath.Join(root, "sessions", multiID), 0o755); err != nil {
		t.Fatalf("建多猫目录失败: %v", err)
	}
	cfg := &config.CatCfg{ID: multiID, DisplayName: "多猫甲", APIConfigID: config.ZeroGUIDText, ToolNames: "text-read"}
	if err := config.SaveCatCfg(filepath.Join(root, "sessions", multiID, "cat.cfg"), cfg); err != nil {
		t.Fatalf("写多猫 cat.cfg 失败: %v", err)
	}
	deps.CatLookup = func(catKey string) (string, string, bool, int, *session.Session, bool) {
		if catKey == multiID {
			return multiID, "多猫甲", true, 8078, nil, true
		}
		return "", "", false, 0, nil, false
	}
	applied := ""
	deps.Apply = func(catKey string, cfg *config.CatCfg) { applied = catKey }

	// GET——34 字段（projectMountLevel + toolPack / toolPacks）+ 该猫取值
	rec := do(t, deps, http.MethodGet, "/api/v1/cat-config?cat="+multiID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET 状态码 %d", rec.Code)
	}
	if keys := objectKeyOrder(t, rec.Body.Bytes()); len(keys) != 34 {
		t.Fatalf("GET 字段数 %d（期望 34）: %v", len(keys), keys)
	}
	var got struct {
		OK          bool   `json:"ok"`
		Cat         string `json:"cat"`
		DisplayName string `json:"displayName"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("GET 解析失败: %v", err)
	}
	if !got.OK || got.Cat != multiID || got.DisplayName != "多猫甲" {
		t.Fatalf("GET 多猫取值不符: %+v", got)
	}

	// POST——落盘该猫 + Apply 收到该猫 key
	rec = do(t, deps, http.MethodPost, "/api/v1/cat-config", `{"cat":"`+multiID+`","persona":"多猫人设"}`)
	var write struct {
		OK  bool   `json:"ok"`
		Cat string `json:"cat"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &write); err != nil {
		t.Fatalf("POST 解析失败: %v", err)
	}
	if !write.OK || write.Cat != multiID {
		t.Fatalf("POST 回执不符: %+v（body=%s）", write, rec.Body.String())
	}
	if applied != multiID {
		t.Fatalf("Apply 未按猫回调: %q", applied)
	}
	saved, err := config.LoadCatCfg(filepath.Join(root, "sessions", multiID, "cat.cfg"))
	if err != nil || saved.Persona != "多猫人设" {
		t.Fatalf("多猫 cat.cfg 未落盘: %v %+v", err, saved)
	}

	// 未命中——「猫不存在」
	rec = do(t, deps, http.MethodPost, "/api/v1/cat-config", `{"cat":"nobody","persona":"x"}`)
	var rejected struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rejected); err != nil {
		t.Fatalf("拒绝面解析失败: %v", err)
	}
	if rejected.OK || !strings.Contains(rejected.Error, "猫不存在") {
		t.Fatalf("未命中应拒绝: %+v", rejected)
	}
}

// TestCatDetailMultiCat 多猫详情（d-1c）——按猫取显示名 / 运行态 / 端口；未命中拒绝。
func TestCatDetailMultiCat(t *testing.T) {
	deps, _ := newTestDeps(t)
	multiID := "1750000000000000102"
	deps.CatLookup = func(catKey string) (string, string, bool, int, *session.Session, bool) {
		if catKey == multiID {
			return multiID, "多猫乙", true, 8078, nil, true
		}
		return "", "", false, 0, nil, false
	}
	rec := do(t, deps, http.MethodGet, "/api/v1/cat-detail?cat="+multiID, "")
	var got struct {
		OK      bool   `json:"ok"`
		ID      string `json:"id"`
		Name    string `json:"name"`
		Cat     string `json:"cat"`
		Running bool   `json:"running"`
		Port    int    `json:"port"`
		IsIdle  bool   `json:"isIdle"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if !got.OK || got.ID != multiID || got.Name != "多猫乙" || !got.Running || got.Port != 8078 || !got.IsIdle {
		t.Fatalf("多猫详情不符: %+v", got)
	}
	if got.Cat != multiID {
		t.Fatalf("cat 字段应为寻址归一 id: %+v", got)
	}
	// 未命中
	rec = do(t, deps, http.MethodGet, "/api/v1/cat-detail?cat=nobody", "")
	var rejected struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rejected); err != nil {
		t.Fatalf("拒绝面解析失败: %v", err)
	}
	if rejected.OK || !strings.Contains(rejected.Error, "未找到猫") {
		t.Fatalf("未命中应拒绝: %+v", rejected)
	}
}

// TestLlmApisCRUDFlow 端点池新建 → 列表 → 设默认 → 删除 的实机链路。
func TestLlmApisCRUDFlow(t *testing.T) {
	deps, root := newTestDeps(t)
	rec := do(t, deps, http.MethodPost, "/api/v1/llm-apis", `{"displayName":"甲","endpoint":"https://a.example.com/v1","defaultModel":"m1","apiKey":"sk-1234567890"}`)
	var created struct {
		OK          bool   `json:"ok"`
		APIConfigID string `json:"apiConfigId"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("解析新建回执失败: %v (%s)", err, rec.Body.String())
	}
	if !created.OK || created.APIConfigID == "" {
		t.Fatalf("新建失败: %s", rec.Body.String())
	}

	list := do(t, deps, http.MethodGet, "/api/v1/llm-apis", "")
	var listed struct {
		Version int `json:"version"`
		Items   []struct {
			APIConfigID string `json:"apiConfigId"`
			APIKey      string `json:"apiKey"`
			HasKey      bool   `json:"hasKey"`
			IsDefault   bool   `json:"isDefault"`
		} `json:"items"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &listed); err != nil {
		t.Fatalf("解析列表失败: %v", err)
	}
	if listed.Version != 1 || len(listed.Items) != 1 {
		t.Fatalf("列表条数不符: %s", list.Body.String())
	}
	if !listed.Items[0].HasKey || listed.Items[0].APIKey != "sk-1****7890" {
		t.Fatalf("密钥掩码不符: %s", list.Body.String())
	}
	if !listed.Items[0].IsDefault {
		t.Fatal("池内首条配置应为默认端点")
	}

	def := do(t, deps, http.MethodPost, "/api/v1/llm-apis/default", `{"apiConfigId":"`+created.APIConfigID+`"}`)
	if !strings.Contains(def.Body.String(), `"ok":true`) {
		t.Fatalf("设默认失败: %s", def.Body.String())
	}

	del := do(t, deps, http.MethodPost, "/api/v1/llm-apis/delete", `{"apiConfigId":"`+created.APIConfigID+`"}`)
	if !strings.Contains(del.Body.String(), `"ok":true`) {
		t.Fatalf("删除失败: %s", del.Body.String())
	}
	if _, err := os.Stat(filepath.Join(root, "config", "llm-api.json")); err != nil {
		t.Fatalf("删除后配置文件不应消失: %v", err)
	}
}

// TestLlmApisDefaultNameAndEditPreserve 空名新建落默认端点别名；编辑缺省字段保留原类型 / 模型 / 绑定。
func TestLlmApisDefaultNameAndEditPreserve(t *testing.T) {
	deps, _ := newTestDeps(t)
	rec := do(t, deps, http.MethodPost, "/api/v1/llm-apis", `{"displayName":"甲","apiType":"dsf4.1","endpoint":"https://a.example.com/v1","defaultModel":"m1"}`)
	var created struct {
		OK          bool   `json:"ok"`
		APIConfigID string `json:"apiConfigId"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("解析新建回执失败：%v", err)
	}
	if !created.OK || created.APIConfigID == "" {
		t.Fatalf("新建失败：%s", rec.Body.String())
	}
	if !deps.LLMStore.SetModels(created.APIConfigID, []string{"m1", "m2"}) {
		t.Fatal("绑定模型失败")
	}
	// 编辑不传 apiType / defaultModel / models → 三者均保留原值
	edit := do(t, deps, http.MethodPost, "/api/v1/llm-apis/edit", `{"apiConfigId":"`+created.APIConfigID+`","displayName":"甲改","endpoint":"https://a2.example.com/v1"}`)
	if !strings.Contains(edit.Body.String(), `"ok":true`) {
		t.Fatalf("编辑失败：%s", edit.Body.String())
	}
	cfg, ok := deps.LLMStore.TryGet(created.APIConfigID)
	if !ok || cfg.DisplayName != "甲改" || cfg.APIType != "dsf4.1" || cfg.DefaultModel != "m1" {
		t.Fatalf("编辑缺省字段应保留原值：%+v", cfg)
	}
	if len(cfg.Models) != 2 || cfg.Models[0] != "m1" || cfg.Models[1] != "m2" {
		t.Fatalf("编辑应保留模型绑定：%+v", cfg.Models)
	}

	// 空名新建 → 默认端点；第二条 → 默认端点(1)
	r1 := do(t, deps, http.MethodPost, "/api/v1/llm-apis", `{"endpoint":"https://b.example.com/v1"}`)
	if !strings.Contains(r1.Body.String(), `"ok":true`) {
		t.Fatalf("空名新建失败：%s", r1.Body.String())
	}
	if _, ok := deps.LLMStore.FindByDisplayName("默认端点"); !ok {
		t.Fatal("空名新建应落默认端点")
	}
	r2 := do(t, deps, http.MethodPost, "/api/v1/llm-apis", `{"endpoint":"https://c.example.com/v1"}`)
	if !strings.Contains(r2.Body.String(), `"ok":true`) {
		t.Fatalf("第二条空名新建失败：%s", r2.Body.String())
	}
	if _, ok := deps.LLMStore.FindByDisplayName("默认端点(1)"); !ok {
		t.Fatal("第二条空名应落默认端点(1)")
	}

	// 列表带出绑定模型（运行模式模型下拉候选源）
	list := do(t, deps, http.MethodGet, "/api/v1/llm-apis", "")
	if !strings.Contains(list.Body.String(), `"models":["m1","m2"]`) {
		t.Fatalf("列表应带 models：%s", list.Body.String())
	}
}

// TestLlmApisMaxOutputTokenFlow 端点单次输出上限（A482）——新建（数字字符串）/ 列表带出 / 编辑改值 / 非法拒绝。
func TestLlmApisMaxOutputTokenFlow(t *testing.T) {
	deps, _ := newTestDeps(t)
	rec := do(t, deps, http.MethodPost, "/api/v1/llm-apis", `{"displayName":"甲","endpoint":"https://a.example.com/v1","maxOutputToken":"4096"}`)
	var created struct {
		OK          bool   `json:"ok"`
		APIConfigID string `json:"apiConfigId"`
		Error       string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || !created.OK {
		t.Fatalf("新建失败: %s", rec.Body.String())
	}
	if cfg, ok := deps.LLMStore.TryGet(created.APIConfigID); !ok || cfg.MaxOutputToken != 4096 {
		t.Fatalf("maxOutputToken 未落盘: %+v", cfg)
	}
	list := do(t, deps, http.MethodGet, "/api/v1/llm-apis", "")
	if !strings.Contains(list.Body.String(), `"maxOutputToken":4096`) {
		t.Fatalf("列表应带 maxOutputToken: %s", list.Body.String())
	}
	edit := do(t, deps, http.MethodPost, "/api/v1/llm-apis/edit", `{"apiConfigId":"`+created.APIConfigID+`","displayName":"甲","endpoint":"https://a.example.com/v1","maxOutputToken":8192}`)
	if !strings.Contains(edit.Body.String(), `"ok":true`) {
		t.Fatalf("编辑失败: %s", edit.Body.String())
	}
	if cfg, _ := deps.LLMStore.TryGet(created.APIConfigID); cfg.MaxOutputToken != 8192 {
		t.Fatalf("编辑后 maxOutputToken 不符: %d", cfg.MaxOutputToken)
	}
	if bad := do(t, deps, http.MethodPost, "/api/v1/llm-apis", `{"displayName":"乙","endpoint":"https://b.example.com/v1","maxOutputToken":-1}`); !strings.Contains(bad.Body.String(), `"ok":false`) || !strings.Contains(bad.Body.String(), "负数") {
		t.Fatalf("负数应拒绝: %s", bad.Body.String())
	}
	if bad := do(t, deps, http.MethodPost, "/api/v1/llm-apis", `{"displayName":"丙","endpoint":"https://c.example.com/v1","maxOutputToken":"abc"}`); !strings.Contains(bad.Body.String(), `"ok":false`) || !strings.Contains(bad.Body.String(), "非整数") {
		t.Fatalf("非整数应拒绝: %s", bad.Body.String())
	}
}

// TestCatDefaultGetKeyOrder 默认模板读面字段序（对齐 C# HandleCatDefaultGet）。
func TestCatDefaultGetKeyOrder(t *testing.T) {
	deps, _ := newTestDeps(t)
	rec := do(t, deps, http.MethodGet, "/api/v1/cat-default", "")
	expected := []string{
		"ok", "baseRole", "defaultPersona", "defaultToolNames", "defaultToolPack", "defaultInjectList",
		"defaultInjectDisabled", "defaultPacks", "defaultEnabledRoots",
		"defaultUserInjectIdleOnly", "allToolNames", "allTools",
		"defectGroups", "staleToolNames", "allPacks", "allRoots", "toolPacks",
	}
	keys := objectKeyOrder(t, rec.Body.Bytes())
	if strings.Join(keys, ",") != strings.Join(expected, ",") {
		t.Fatalf("字段序不符:\n实得 %v\n期望 %v", keys, expected)
	}
}

// TestCatDetailHeadKeys 详情读面头部键序（状态段随会话投影，只校验头部与尾部）。
func TestCatDetailHeadKeys(t *testing.T) {
	deps, _ := newTestDeps(t)
	rec := do(t, deps, http.MethodGet, "/api/v1/cat-detail?cat=majordomo", "")
	keys := objectKeyOrder(t, rec.Body.Bytes())
	head := []string{"id", "name", "type", "special", "running", "port"}
	for i, key := range head {
		if keys[i] != key {
			t.Fatalf("头部位 %d 期望 %s 实得 %s（全序 %v）", i, key, keys[i], keys)
		}
	}
	tail := []string{"ok", "cat", "rootsEffective", "isIdle", "lastUser", "lastReply"}
	if len(keys) < len(head)+len(tail) {
		t.Fatalf("键数不足: %v", keys)
	}
	for i, key := range tail {
		if got := keys[len(keys)-len(tail)+i]; got != key {
			t.Fatalf("尾部位 %d 期望 %s 实得 %s（全序 %v）", i, key, got, keys)
		}
	}
}

// TestCatConfigFollowDefaultsSync 全跟随开关——点亮即同步模板现值（工具 / 前文启用集 / 受控根）。
func TestCatConfigFollowDefaultsSync(t *testing.T) {
	deps, root := newTestDeps(t)
	tpl := &config.CatDefault{
		BaseRole:              "基础",
		DefaultToolNames:      "text-read",
		DefaultInjectList:     []string{"ccbp:A.md", "ccbp:B.md"},
		DefaultInjectDisabled: []string{"ccbp:B.md"},
		DefaultEnabledRoots:   []string{"ccbp"},
	}
	if err := config.SaveCatDefault(filepath.Join(root, "config", "cat-default.cfg"), tpl); err != nil {
		t.Fatalf("写模板失败: %v", err)
	}
	rec := do(t, deps, http.MethodPost, "/api/v1/cat-config",
		`{"cat":"majordomo","followDefaultTools":true,"followDefaultInject":true,"followDefaultRoots":true}`)
	if !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("全跟随写入失败: %s", rec.Body.String())
	}
	cfg, err := config.LoadCatCfg(filepath.Join(root, "sessions", "majordomo", "cat.cfg"))
	if err != nil {
		t.Fatalf("读回 cat.cfg 失败: %v", err)
	}
	if !cfg.FollowDefaultTools || !cfg.FollowDefaultInject || !cfg.FollowDefaultRoots {
		t.Fatalf("follow 开关未落盘: %+v", cfg)
	}
	if cfg.ToolNames != "text-read" {
		t.Fatalf("工具清单未同步模板: %q", cfg.ToolNames)
	}
	if strings.Join(cfg.InjectList, ",") != "ccbp:A.md" {
		t.Fatalf("前文启用集未排除 disabled: %v", cfg.InjectList)
	}
	if strings.Join(cfg.EnabledRoots, ",") != "workspace,ccbp" {
		t.Fatalf("受控根未同步（workspace 强制 + ccbp）: %v", cfg.EnabledRoots)
	}
	get := do(t, deps, http.MethodGet, "/api/v1/cat-config?cat=majordomo", "")
	if !strings.Contains(get.Body.String(), `"toolNames":"text-read"`) {
		t.Fatalf("读面未反映同步结果: %s", get.Body.String())
	}
	// 熄灭只改开关——现值保持
	off := do(t, deps, http.MethodPost, "/api/v1/cat-config", `{"cat":"majordomo","followDefaultTools":false}`)
	if !strings.Contains(off.Body.String(), `"ok":true`) {
		t.Fatalf("熄灭失败: %s", off.Body.String())
	}
	cfgOff, _ := config.LoadCatCfg(filepath.Join(root, "sessions", "majordomo", "cat.cfg"))
	if cfgOff.FollowDefaultTools || cfgOff.ToolNames != "text-read" {
		t.Fatalf("熄灭应只改开关、保持现值: %+v", cfgOff)
	}
}

// TestCatConfigAutoUnfollow 自动独立——显式改写清单（且值真变）自动关闭对应跟随位；值未变不动开关。
func TestCatConfigAutoUnfollow(t *testing.T) {
	deps, root := newTestDeps(t)
	tpl := &config.CatDefault{
		BaseRole:            "基础",
		DefaultToolNames:    "text-read,file-tree",
		DefaultInjectList:   []string{"ccbp:A.md"},
		DefaultEnabledRoots: []string{"ccbp"},
	}
	if err := config.SaveCatDefault(filepath.Join(root, "config", "cat-default.cfg"), tpl); err != nil {
		t.Fatalf("写模板失败: %v", err)
	}
	// 先全跟随（同步模板现值）
	on := do(t, deps, http.MethodPost, "/api/v1/cat-config",
		`{"cat":"majordomo","followDefaultTools":true,"followDefaultInject":true,"followDefaultRoots":true}`)
	if !strings.Contains(on.Body.String(), `"ok":true`) {
		t.Fatalf("全跟随写入失败: %s", on.Body.String())
	}
	// 值未变（提交与现值相同）——不应关掉 follow
	same := do(t, deps, http.MethodPost, "/api/v1/cat-config", `{"cat":"majordomo","toolNames":"text-read,file-tree"}`)
	if !strings.Contains(same.Body.String(), `"ok":true`) {
		t.Fatalf("同值写入失败: %s", same.Body.String())
	}
	cfgSame, _ := config.LoadCatCfg(filepath.Join(root, "sessions", "majordomo", "cat.cfg"))
	if !cfgSame.FollowDefaultTools {
		t.Fatalf("清单未变不应关闭跟随: %+v", cfgSame)
	}
	// 值真变——自动切独立并出声
	changed := do(t, deps, http.MethodPost, "/api/v1/cat-config", `{"cat":"majordomo","toolNames":"text-read"}`)
	if !strings.Contains(changed.Body.String(), `"ok":true`) {
		t.Fatalf("清单改写失败: %s", changed.Body.String())
	}
	if !strings.Contains(changed.Body.String(), `"autoUnfollowed":["tools"]`) {
		t.Fatalf("回执未标自动独立: %s", changed.Body.String())
	}
	cfgChanged, _ := config.LoadCatCfg(filepath.Join(root, "sessions", "majordomo", "cat.cfg"))
	if cfgChanged.FollowDefaultTools || cfgChanged.ToolNames != "text-read" {
		t.Fatalf("改写后应自动独立且保持新清单: %+v", cfgChanged)
	}
	if !cfgChanged.FollowDefaultInject || !cfgChanged.FollowDefaultRoots {
		t.Fatalf("其它两维跟随不应被连带关闭: %+v", cfgChanged)
	}
	// 显式 follow=true 同请求优先——不触发自动独立，并按跟随同步模板清单
	explicit := do(t, deps, http.MethodPost, "/api/v1/cat-config",
		`{"cat":"majordomo","followDefaultTools":true,"toolNames":"text-read"}`)
	if !strings.Contains(explicit.Body.String(), `"autoUnfollowed":[]`) {
		t.Fatalf("显式 follow 不应记自动独立: %s", explicit.Body.String())
	}
	cfgExplicit, _ := config.LoadCatCfg(filepath.Join(root, "sessions", "majordomo", "cat.cfg"))
	if !cfgExplicit.FollowDefaultTools || cfgExplicit.ToolNames != "text-read,file-tree" {
		t.Fatalf("显式全跟随应按模板同步清单: %+v", cfgExplicit)
	}
}

// TestCatConfigEmptyTools 显式零工具——空清单落盘 toolsEmpty=true（不回落全量），回执空清单；再加回即清标记。
func TestCatConfigEmptyTools(t *testing.T) {
	deps, root := newTestDeps(t)
	rec := do(t, deps, http.MethodPost, "/api/v1/cat-config", `{"cat":"majordomo","toolNames":""}`)
	if !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("零工具写入失败: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"toolNames":""`) {
		t.Fatalf("回执应回空清单: %s", rec.Body.String())
	}
	cfg, _ := config.LoadCatCfg(filepath.Join(root, "sessions", "majordomo", "cat.cfg"))
	if cfg.ToolNames != "" || !cfg.ToolsEmpty {
		t.Fatalf("零工具应落盘 toolsEmpty=true: %+v", cfg)
	}
	// 再加回一件——标记清除（回到普通名单语义）
	back := do(t, deps, http.MethodPost, "/api/v1/cat-config", `{"cat":"majordomo","toolNames":"text-read"}`)
	if !strings.Contains(back.Body.String(), `"ok":true`) {
		t.Fatalf("恢复写入失败: %s", back.Body.String())
	}
	cfgBack, _ := config.LoadCatCfg(filepath.Join(root, "sessions", "majordomo", "cat.cfg"))
	if cfgBack.ToolNames != "text-read" || cfgBack.ToolsEmpty {
		t.Fatalf("恢复后应清空 toolsEmpty: %+v", cfgBack)
	}
}

// TestCatDefaultUnchangedSkipsBroadcast 模板内容未变（自动保存重复回传全量）不触发跟随广播。
func TestCatDefaultUnchangedSkipsBroadcast(t *testing.T) {
	deps, _ := newTestDeps(t)
	count := 0
	deps.Dispatch = func(command string) bool {
		if command == "catcfg.tplbroadcast" {
			count++
		}
		return true
	}
	body := `{"baseRole":"基础","defaultToolNames":"text-read","defaultInjectList":["ccbp:A.md"],"defaultEnabledRoots":["ccbp"],"defaultPacks":[]}`
	first := do(t, deps, http.MethodPost, "/api/v1/cat-default", body)
	if !strings.Contains(first.Body.String(), `"templateUnchanged":false`) {
		t.Fatalf("首次保存应触发广播标记: %s", first.Body.String())
	}
	if count != 1 {
		t.Fatalf("首次保存应广播一次，实得 %d", count)
	}
	second := do(t, deps, http.MethodPost, "/api/v1/cat-default", body)
	if !strings.Contains(second.Body.String(), `"templateUnchanged":true`) {
		t.Fatalf("重复保存应标未变: %s", second.Body.String())
	}
	if count != 1 {
		t.Fatalf("内容未变不应再广播，实得 %d 次", count)
	}
}

// TestCatDefaultPostTemplateFields 模板写面——defaultInjectDisabled / defaultEnabledRoots / allRoots + 广播入队。
func TestCatDefaultPostTemplateFields(t *testing.T) {
	deps, root := newTestDeps(t)
	dispatched := ""
	deps.Dispatch = func(command string) bool {
		dispatched = command
		return true
	}
	rec := do(t, deps, http.MethodPost, "/api/v1/cat-default", `{
		"baseRole":"基础",
		"defaultToolNames":"text-read",
		"defaultInjectList":["ccbp:A.md","ccbp:B.md"],
		"defaultInjectDisabled":["ccbp:B.md"],
		"defaultEnabledRoots":["ccbp","bad-root"],
		"defaultPacks":[]
	}`)
	if !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("模板写入失败: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"removedRoots":["bad-root"]`) {
		t.Fatalf("池外根未剔除出声: %s", rec.Body.String())
	}
	tpl, err := config.LoadCatDefault(filepath.Join(root, "config", "cat-default.cfg"))
	if err != nil {
		t.Fatalf("读回模板失败: %v", err)
	}
	if strings.Join(tpl.DefaultInjectDisabled, ",") != "ccbp:B.md" {
		t.Fatalf("禁用清单未落盘: %v", tpl.DefaultInjectDisabled)
	}
	if strings.Join(tpl.DefaultEnabledRoots, ",") != "workspace,ccbp" {
		t.Fatalf("默认受控根未校验落盘: %v", tpl.DefaultEnabledRoots)
	}
	if dispatched != "catcfg.tplbroadcast" {
		t.Fatalf("保存后应入队模板广播，实得 %q", dispatched)
	}
}

// TestCatConfigPostCacheKey 缓存隔离键（复活猫 B）——落盘 + 回执实况；非法字符拒绝。
func TestCatConfigPostCacheKey(t *testing.T) {
	deps, root := newTestDeps(t)
	rec := do(t, deps, http.MethodPost, "/api/v1/cat-config", `{"cat":"majordomo","cacheKey":"proj-Mau"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 %d: %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		OK       bool   `json:"ok"`
		CacheKey string `json:"cacheKey"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("解析回执失败: %v", err)
	}
	if !payload.OK || payload.CacheKey != "proj-Mau" {
		t.Fatalf("回执 cacheKey 不符: %+v", payload)
	}
	cfg, err := config.LoadCatCfg(filepath.Join(root, "sessions", "majordomo", "cat.cfg"))
	if err != nil || cfg.CacheKey != "proj-Mau" {
		t.Fatalf("落盘 cacheKey 不符: %v / %+v", err, cfg)
	}
	// 非法字符拒绝（与 cat.cfg.set 同判据——单层目录名）
	rec = do(t, deps, http.MethodPost, "/api/v1/cat-config", `{"cat":"majordomo","cacheKey":"../x"}`)
	var rejected struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rejected); err != nil {
		t.Fatalf("解析拒绝回执失败: %v", err)
	}
	if rejected.OK || !strings.Contains(rejected.Error, "cacheKey 非法") {
		t.Fatalf("非法 cacheKey 应拒绝: %+v", rejected)
	}
}
