package admin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cathome5/host/config"
	"cathome5/host/session"
)

// writeTestFile 写一个测试文件（自动建父目录）。
func writeTestFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("建目录失败 %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatalf("写文件失败 %s: %v", path, err)
	}
}

// seedFullProject 造一个件齐的项目——档案四件 + Job 三件 + L3 段（readme + 一份专家段）。
func seedFullProject(t *testing.T, root, name string) {
	t.Helper()
	for _, doc := range []string{"design-status.md", "glossary.md", "project.md", "todo.md"} {
		writeTestFile(t, filepath.Join(root, "Project", name, doc), "# "+name+" "+doc)
	}
	for _, job := range []string{"exp.md", "skill.md", "tools.md"} {
		writeTestFile(t, filepath.Join(root, "L2", "Job", name, job), "# "+name+" "+job)
	}
	writeTestFile(t, filepath.Join(root, "L3", name, "readme.md"), "# "+name+" 现场手册")
	writeTestFile(t, filepath.Join(root, "L3", name, "A-域.md"), strings.Repeat("x", 2048))
}

// TestInjectProjectsScan 候选项目清单——CCBP 项目 + workspace 独立立项，按最后改动倒序。
func TestInjectProjectsScan(t *testing.T) {
	deps, root := newTestDeps(t)
	seedFullProject(t, root, "Demo")
	seedFullProject(t, root, "Other")
	// workspace 独立立项（根下带 project.md 的目录）+ 工具区工程（无 project.md 不参与）
	writeTestFile(t, filepath.Join(root, "BOSS直聘", "project.md"), "# BOSS直聘")
	writeTestFile(t, filepath.Join(root, "BOSS直聘", "todo.md"), "# todo")
	writeTestFile(t, filepath.Join(root, "tools", "SomeTool", "project.md"), "# 工具区")

	rec := do(t, deps, "GET", "/api/v1/inject/projects", "")
	if rec.Code != 200 {
		t.Fatalf("状态码 %d: %s", rec.Code, rec.Body.String())
	}
	order := objectKeyOrder(t, rec.Body.Bytes())
	if strings.Join(order, ",") != "ok,root,projects" {
		t.Fatalf("键序不符: %v", order)
	}
	var payload struct {
		OK       bool                `json:"ok"`
		Root     string              `json:"root"`
		Projects []injectProjectItem `json:"projects"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if !payload.OK || payload.Root == "" {
		t.Fatalf("回执异常: %+v", payload)
	}
	names := make([]string, 0, len(payload.Projects))
	for _, item := range payload.Projects {
		names = append(names, item.Name)
	}
	joined := strings.Join(names, ",")
	for _, want := range []string{"Demo", "Other", "BOSS直聘"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("清单缺 %s: %s", want, joined)
		}
	}
	if strings.Contains(joined, "SomeTool") {
		t.Fatalf("工具区工程不应进入候选清单: %s", joined)
	}
	// config / sessions / tools 这些非项目目录不得出现（无 project.md）
	if strings.Contains(joined, "config") || strings.Contains(joined, "sessions") {
		t.Fatalf("非项目目录混入: %s", joined)
	}
	// 文件数自证——Project/Demo 目录下 4 件档案（Job 三件在 L2/Job、L3 段在 L3，不在项目目录内）
	for _, item := range payload.Projects {
		if item.Name == "Demo" && item.Files != 4 {
			t.Fatalf("Demo 文件数 %d ≠ 4", item.Files)
		}
		if item.Name == "Demo" && len(item.LastWrite) != 19 {
			t.Fatalf("lastWrite 形态不符: %s", item.LastWrite)
		}
	}
	// 倒序：最新改动在前（BOSS直聘 最后写入，应排在前两名内）
	if len(names) >= 2 && names[0] != "BOSS直聘" && names[1] != "BOSS直聘" {
		t.Fatalf("倒序不符: %v", names)
	}
}

// TestBuildInjectListWithMount 清单重算——剥旧挂载条目 + 保序 + 追加 Job 三件 / L3 段 / 档案四件。
func TestBuildInjectListWithMount(t *testing.T) {
	deps, root := newTestDeps(t)
	seedFullProject(t, root, "Demo")
	seedFullProject(t, root, "Old")
	current := []string{
		"ccbp:AGENTS.md",
		"ccbp:Project/Old/project.md",
		"ccbp:L2/Job/Old/exp.md",
		"ccbp:L3/Old",
		"ccbp:L3/Old/readme.md",
		"ccbp:L2/SOUL.md",
	}
	// 专家组：旧挂载条目全剥，新项目四段按序追加
	next := deps.buildInjectListWithMount(current, "Demo", "Old", config.MountLevelExpert, "", nil)
	want := []string{
		"ccbp:AGENTS.md",
		"ccbp:L2/SOUL.md",
		"ccbp:L2/Job/Demo/exp.md",
		"ccbp:L2/Job/Demo/skill.md",
		"ccbp:L2/Job/Demo/tools.md",
		"ccbp:L3/Demo",
		"ccbp:Project/Demo/design-status.md",
		"ccbp:Project/Demo/glossary.md",
		"ccbp:Project/Demo/project.md",
		"ccbp:Project/Demo/todo.md",
	}
	if strings.Join(next, " | ") != strings.Join(want, " | ") {
		t.Fatalf("专家组清单不符:\n实际 %v\n期望 %v", next, want)
	}
	// 普通档：L3 只挂 readme.md 单件
	next = deps.buildInjectListWithMount(current, "Demo", "Old", config.MountLevelNormal, "", nil)
	if !contains(next, "ccbp:L3/Demo/readme.md") || contains(next, "ccbp:L3/Demo") {
		t.Fatalf("普通档 L3 段不符: %v", next)
	}
	// 取消挂载（project 空）：只剥旧条目，不追加
	next = deps.buildInjectListWithMount(current, "", "Old", config.MountLevelExpert, "", nil)
	if strings.Join(next, " | ") != "ccbp:AGENTS.md | ccbp:L2/SOUL.md" {
		t.Fatalf("取消挂载清单不符: %v", next)
	}
	// 模板勾选关掉的挂载段——off 命中即不追加（摘除照旧）
	next = deps.buildInjectListWithMount(current, "Demo", "Old", config.MountLevelExpert, "", map[string]bool{
		"job": true, "l3": true, "glossary": true,
	})
	wantOff := []string{
		"ccbp:AGENTS.md",
		"ccbp:L2/SOUL.md",
		"ccbp:Project/Demo/design-status.md",
		"ccbp:Project/Demo/project.md",
		"ccbp:Project/Demo/todo.md",
	}
	if strings.Join(next, " | ") != strings.Join(wantOff, " | ") {
		t.Fatalf("关段清单不符:\n实际 %v\n期望 %v", next, wantOff)
	}
}

// TestWorkspaceProjectDocShape workspace 独立立项的档案条目形态判定。
func TestWorkspaceProjectDocShape(t *testing.T) {
	cases := []struct {
		spec    string
		project string
		want    bool
	}{
		{"workspace:BOSS直聘/todo.md", "BOSS直聘", true},
		{"workspace:BOSS直聘/project.md", "BOSS直聘", true},
		{"workspace:tools/SomeTool/project.md", "SomeTool", false},
		{"workspace:BOSS直聘/other.md", "BOSS直聘", false},
		{"workspace:Other/todo.md", "BOSS直聘", false},
		{"ccbp:Project/BOSS直聘/todo.md", "BOSS直聘", false},
	}
	for _, item := range cases {
		if got := isWorkspaceProjectDoc(item.spec, item.project); got != item.want {
			t.Fatalf("isWorkspaceProjectDoc(%q, %q) = %v，期望 %v", item.spec, item.project, got, item.want)
		}
	}
}

// TestMountExpertText 专家段文案——有料给千 token 估值，缺位出声。
func TestMountExpertText(t *testing.T) {
	if got := mountExpertText(0); got != " · 专家 +0k(缺位)" {
		t.Fatalf("缺位文案不符: %q", got)
	}
	// 6288 字节 = 6.14 KB / 3.07 ≈ 2.0k
	if got := mountExpertText(6288); got != " · 专家 +2.0k" {
		t.Fatalf("有料文案不符: %q", got)
	}
}

// TestBuildJobList Job 清单提取——前缀匹配 + 首段目录 + 去重保序。
func TestBuildJobList(t *testing.T) {
	list := []string{"ccbp:AGENTS.md", "ccbp:L2/Job/Demo/exp.md", "ccbp:L2/Job/Demo/skill.md", "ccbp:L2/Job/Mau/tools.md"}
	if got := BuildJobList(list); got != "Demo,Mau" {
		t.Fatalf("Job 清单不符: %q", got)
	}
	if got := BuildJobList(nil); got != "" {
		t.Fatalf("空清单应为空串: %q", got)
	}
}

// TestApplyInjectProjectSyncsSelfTag 挂载 / 取消挂载刷新自报身份——项目 / 模式 / Job 清单三组。
func TestApplyInjectProjectSyncsSelfTag(t *testing.T) {
	deps, root := newTestDeps(t)
	seedFullProject(t, root, "Demo")
	deps.Session = session.NewSession("", session.NewContext(), nil, nil)
	deps.Session.CatKey = "majordomo"
	deps.Session.SetDisplayName("主干")

	deps.applyInjectProject("majordomo", "Demo", config.MountLevelExpert, true, false)
	tag := deps.Session.SelfTag()
	if tag.Project != "Demo" || tag.MountMode != "expert" || tag.Jobs != "Demo" {
		t.Fatalf("挂载后自报身份不符: %+v", tag)
	}
	if tag.CatID != "majordomo" || tag.CatName != "主干" {
		t.Fatalf("猫身份字段不符: %+v", tag)
	}
	// 切普通档——模式头随挂载面刷新
	deps.applyInjectProject("majordomo", "Demo", config.MountLevelNormal, true, false)
	if got := deps.Session.SelfTag(); got.MountMode != "normal" || got.Project != "Demo" {
		t.Fatalf("普通档模式头未刷新: %+v", got)
	}
	// 切精通档——模式头 master
	deps.applyInjectProject("majordomo", "Demo", config.MountLevelMaster, true, false)
	if got := deps.Session.SelfTag(); got.MountMode != "master" || got.Project != "Demo" {
		t.Fatalf("精通档模式头未刷新: %+v", got)
	}
	// 取消挂载——三项整组清空（适配层按空跳过）
	deps.applyInjectProject("majordomo", "", 0, false, false)
	if got := deps.Session.SelfTag(); got.Project != "" || got.MountMode != "" || got.Jobs != "" {
		t.Fatalf("取消挂载后应清空三项: %+v", got)
	}
}

// TestInjectAutoEndpoints 自动识别开关——读 / 写 / 错误面三态。
func TestInjectAutoEndpoints(t *testing.T) {
	deps, root := newTestDeps(t)
	// 读面：默认（cat 空 = 主干）
	rec := do(t, deps, "GET", "/api/v1/inject/auto", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"ok":true`) || !strings.Contains(rec.Body.String(), `"cat":"majordomo"`) {
		t.Fatalf("默认读面异常: %d %s", rec.Code, rec.Body.String())
	}
	order := objectKeyOrder(t, rec.Body.Bytes())
	if strings.Join(order, ",") != "ok,cat,on" {
		t.Fatalf("读面键序不符: %v", order)
	}
	// 读面：cat 非法（含分隔符）
	rec = do(t, deps, "GET", "/api/v1/inject/auto?cat=a/b", "")
	if !strings.Contains(rec.Body.String(), `"error":"cat 参数非法: a/b"`) {
		t.Fatalf("非法 cat 未出声: %s", rec.Body.String())
	}
	// 读面：cat.cfg 不存在
	rec = do(t, deps, "GET", "/api/v1/inject/auto?cat=nobody", "")
	if !strings.Contains(rec.Body.String(), `"error":"cat.cfg 不存在: nobody"`) {
		t.Fatalf("缺档未出声: %s", rec.Body.String())
	}
	// 写面：开 → 落盘 true
	rec = do(t, deps, "POST", "/api/v1/inject/auto", `{"on":true}`)
	if !strings.Contains(rec.Body.String(), `"on":true`) {
		t.Fatalf("写入失败: %s", rec.Body.String())
	}
	cfg, err := config.LoadCatCfg(filepath.Join(root, "sessions", "majordomo", "cat.cfg"))
	if err != nil || !cfg.MountAuto {
		t.Fatalf("mountAuto 未落盘: %+v %v", cfg, err)
	}
	// 写面：关 → 落盘 false；未提交字段保留（persona 不动）
	rec = do(t, deps, "POST", "/api/v1/inject/auto", `{"on":false}`)
	if !strings.Contains(rec.Body.String(), `"on":false`) {
		t.Fatalf("关闭失败: %s", rec.Body.String())
	}
	cfg, _ = config.LoadCatCfg(filepath.Join(root, "sessions", "majordomo", "cat.cfg"))
	if cfg.MountAuto || cfg.Persona != "旧人设" {
		t.Fatalf("落盘异常（mountAuto / persona）: %+v", cfg)
	}
	// 写面：cat 非法 → reason 键（C# 该面用 reason）
	rec = do(t, deps, "POST", "/api/v1/inject/auto", `{"cat":"a/b","on":true}`)
	if !strings.Contains(rec.Body.String(), `"reason":"cat 参数非法: a/b"`) {
		t.Fatalf("写面非法 cat 未出声: %s", rec.Body.String())
	}
	// 写面：非 majordomo 一律「未找到猫」（多猫面归 P5；C# POST 面只对主干报 cat.cfg 不存在）
	rec = do(t, deps, "POST", "/api/v1/inject/auto", `{"cat":"nobody","on":true}`)
	if !strings.Contains(rec.Body.String(), `"reason":"未找到猫：nobody"`) {
		t.Fatalf("写面未知猫未出声: %s", rec.Body.String())
	}
}

// TestInjectAutoPerCat 多猫写面——按 CatLookup 寻址翻转落盘 / 回执键序 / 未命中文案（C# 逐字）。
//
// 寻址语义（id 精确 / 显示名 / 前缀唯一 / 不含 majordomo）归 cats.findCat（cats_test.go 覆盖）；
// 本测试守 Deps 层契约：命中即写该猫 cat.cfg.mountAuto、回执 cat 用请求键、日志用显示名、未命中具名拒绝。
func TestInjectAutoPerCat(t *testing.T) {
	deps, root := newTestDeps(t)
	seedCatSession(t, deps, "cat001", "测试猫", true, "")
	logs := captureLogs(deps)

	// 按 id 寻址：关 → 落盘 false + 键序 ok,cat,on
	rec := do(t, deps, "POST", "/api/v1/inject/auto", `{"cat":"cat001","on":false}`)
	if rec.Code != 200 {
		t.Fatalf("状态码 %d: %s", rec.Code, rec.Body.String())
	}
	order := objectKeyOrder(t, rec.Body.Bytes())
	if strings.Join(order, ",") != "ok,cat,on" {
		t.Fatalf("写面键序不符: %v", order)
	}
	if !strings.Contains(rec.Body.String(), `"cat":"cat001"`) || !strings.Contains(rec.Body.String(), `"on":false`) {
		t.Fatalf("回执不符: %s", rec.Body.String())
	}
	if cfg := loadCatCfgOf(t, deps, "cat001"); cfg.MountAuto {
		t.Fatalf("mountAuto 未落盘翻转: %+v", cfg)
	}
	if !hasLog(logs, "自动识别开关：cat=测试猫 on=false") {
		t.Fatalf("日志未用显示名: %v", *logs)
	}
	// GET 回读同值（按 id——读面直拼 cat.cfg 路径，C# 同口径）
	rec = do(t, deps, "GET", "/api/v1/inject/auto?cat=cat001", "")
	if !strings.Contains(rec.Body.String(), `"on":false`) {
		t.Fatalf("读面回读不一致: %s", rec.Body.String())
	}
	// 按显示名寻址：开 → 落盘 true；未提交字段保留
	rec = do(t, deps, "POST", "/api/v1/inject/auto", `{"cat":"测试猫","on":true}`)
	if !strings.Contains(rec.Body.String(), `"on":true`) {
		t.Fatalf("按显示名写入失败: %s", rec.Body.String())
	}
	if cfg := loadCatCfgOf(t, deps, "cat001"); !cfg.MountAuto || cfg.ToolNames != "text-read" {
		t.Fatalf("落盘异常（mountAuto / toolNames）: %+v", cfg)
	}
	// 未命中猫 → C# 逐字（reason 键 + 全角冒号）
	rec = do(t, deps, "POST", "/api/v1/inject/auto", `{"cat":"nobody","on":true}`)
	if !strings.Contains(rec.Body.String(), `"reason":"未找到猫：nobody"`) {
		t.Fatalf("未命中猫文案不符: %s", rec.Body.String())
	}
	// 主干分支不受影响（直拼路径 + 日志用 majordomo）
	rec = do(t, deps, "POST", "/api/v1/inject/auto", `{"cat":"majordomo","on":false}`)
	if !strings.Contains(rec.Body.String(), `"on":false`) {
		t.Fatalf("主干分支异常: %s", rec.Body.String())
	}
	cfg, err := config.LoadCatCfg(filepath.Join(root, "sessions", "majordomo", "cat.cfg"))
	if err != nil || cfg.MountAuto {
		t.Fatalf("主干 mountAuto 未落盘: %+v %v", cfg, err)
	}
}

// TestInjectPreview 挂载预览——只读，不落盘；cat 空按新猫模板算。
func TestInjectPreview(t *testing.T) {
	deps, root := newTestDeps(t)
	seedFullProject(t, root, "Demo")
	before, err := os.ReadFile(filepath.Join(root, "sessions", "majordomo", "cat.cfg"))
	if err != nil {
		t.Fatalf("读 cat.cfg 失败: %v", err)
	}
	rec := do(t, deps, "GET", "/api/v1/inject/preview?cat=majordomo&project=Demo&expert=true", "")
	if rec.Code != 200 {
		t.Fatalf("状态码 %d: %s", rec.Code, rec.Body.String())
	}
	order := objectKeyOrder(t, rec.Body.Bytes())
	if strings.Join(order, ",") != "ok,injectList,expert,mount,level" {
		t.Fatalf("键序不符: %v", order)
	}
	var payload injectPreviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if !payload.OK || !payload.Expert || payload.Mount != "Demo" || payload.Level != config.MountLevelExpert {
		t.Fatalf("回执异常: %+v", payload)
	}
	// injectList 是 JSON 数组文本（C# JsonUtil.Array 产出字符串值——前端按字符串再解析）
	list := decodeListJSON(t, payload.InjectList)
	for _, want := range []string{"ccbp:L2/Job/Demo/exp.md", "ccbp:L3/Demo", "ccbp:Project/Demo/todo.md", "ccbp:AGENTS.md"} {
		if !contains(list, want) {
			t.Fatalf("预览清单缺 %s: %v", want, list)
		}
	}
	after, err := os.ReadFile(filepath.Join(root, "sessions", "majordomo", "cat.cfg"))
	if err != nil {
		t.Fatalf("读 cat.cfg 失败: %v", err)
	}
	if string(before) != string(after) {
		t.Fatalf("预览改了落盘（必须只读）")
	}
	// expert=false → L3 只挂 readme 单件
	rec = do(t, deps, "GET", "/api/v1/inject/preview?cat=majordomo&project=Demo&expert=false", "")
	var readmePayload injectPreviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &readmePayload); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	readmeList := decodeListJSON(t, readmePayload.InjectList)
	if !contains(readmeList, "ccbp:L3/Demo/readme.md") || contains(readmeList, "ccbp:L3/Demo") {
		t.Fatalf("关模式预览不符: %v", readmeList)
	}
	// cat 空 → 模板清单（无 defaultInjectList → 空基底）
	rec = do(t, deps, "GET", "/api/v1/inject/preview?project=Demo", "")
	var tplPayload injectPreviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &tplPayload); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if !tplPayload.Expert {
		t.Fatalf("无猫时应沿用缺省专家模式 true: %+v", tplPayload)
	}
	if contains(decodeListJSON(t, tplPayload.InjectList), "ccbp:AGENTS.md") {
		t.Fatalf("模板基底不应含该猫条目: %s", tplPayload.InjectList)
	}
	// cat 空 → 模板「启用集」：未打勾（defaultInjectDisabled）的条目不进预览——
	// 预览清单会拼进派活提示词的「前文已挂载」栏，列出未注入的条目 = 告诉猫「已读」而实际没有。
	tplWithDisabled := &config.CatDefault{
		BaseRole:              "基础",
		DefaultToolNames:      "text-read",
		DefaultInjectList:     []string{"ccbp:AGENTS.md", "ccbp:L2/Worker/relic", "ccbp:L1"},
		DefaultInjectDisabled: []string{"ccbp:L2/Worker/relic"},
	}
	if err := config.SaveCatDefault(filepath.Join(root, "config", "cat-default.cfg"), tplWithDisabled); err != nil {
		t.Fatalf("写 cat-default.cfg 失败: %v", err)
	}
	rec = do(t, deps, "GET", "/api/v1/inject/preview?project=Demo", "")
	var enabledPayload injectPreviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &enabledPayload); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	enabledList := decodeListJSON(t, enabledPayload.InjectList)
	if !contains(enabledList, "ccbp:AGENTS.md") || !contains(enabledList, "ccbp:L1") {
		t.Fatalf("预览缺模板启用条目: %v", enabledList)
	}
	if contains(enabledList, "ccbp:L2/Worker/relic") {
		t.Fatalf("预览列了未打勾（disabled）的条目: %v", enabledList)
	}
	// @mount:l3@Demo —— 挂载段开关：勾掉后挂 Demo 不追加 L3 段（带项目名只对该项目生效）
	tplWithDisabled.DefaultInjectList = append(tplWithDisabled.DefaultInjectList, "@mount:l3@Demo")
	tplWithDisabled.DefaultInjectDisabled = append(tplWithDisabled.DefaultInjectDisabled, "@mount:l3@Demo")
	if err := config.SaveCatDefault(filepath.Join(root, "config", "cat-default.cfg"), tplWithDisabled); err != nil {
		t.Fatalf("写 cat-default.cfg 失败: %v", err)
	}
	rec = do(t, deps, "GET", "/api/v1/inject/preview?project=Demo&expert=true", "")
	var offPayload injectPreviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &offPayload); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	offList := decodeListJSON(t, offPayload.InjectList)
	if contains(offList, "ccbp:L3/Demo") {
		t.Fatalf("@mount:l3@Demo 未生效（L3 段仍追加）: %v", offList)
	}
	if !contains(offList, "ccbp:Project/Demo/todo.md") {
		t.Fatalf("关 L3 不应连带关档案四件: %v", offList)
	}
	if contains(offList, "@mount:l3@Demo") {
		t.Fatalf("挂载段开关位混进了前文清单: %v", offList)
	}
}

// TestInjectProjectPost 挂载写面——成功路径落盘 + 会话重建投递 + 取消。
func TestInjectProjectPost(t *testing.T) {
	deps, root := newTestDeps(t)
	seedFullProject(t, root, "Demo")
	dispatched := []string{}
	deps.Dispatch = func(command string) bool {
		dispatched = append(dispatched, command)
		return true
	}
	rec := do(t, deps, "POST", "/api/v1/inject/project", `{"cat":"majordomo","project":"Demo","expert":false}`)
	if rec.Code != 200 {
		t.Fatalf("状态码 %d: %s", rec.Code, rec.Body.String())
	}
	order := objectKeyOrder(t, rec.Body.Bytes())
	if strings.Join(order, ",") != "ok,msg,injectList,rebuilt,level" {
		t.Fatalf("键序不符: %v", order)
	}
	var payload injectProjectWriteResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if !payload.OK || !strings.HasPrefix(payload.Msg, "已挂载 Demo——已就地生效（原会话）") {
		t.Fatalf("回执异常: %+v", payload)
	}
	if !payload.Rebuilt {
		t.Fatalf("rebuilt 应为 true（未开始对话 + 重建请求）: %+v", payload)
	}
	if !strings.HasSuffix(payload.Msg, " · 普通（L3 仅 readme）") {
		t.Fatalf("普通档文案不符: %s", payload.Msg)
	}
	if payload.Level != config.MountLevelNormal {
		t.Fatalf("回执 level 应为 1（普通），实际 %d", payload.Level)
	}
	if len(dispatched) != 1 || dispatched[0] != "session.reapply" {
		t.Fatalf("未投递会话重建: %v", dispatched)
	}
	cfg, err := config.LoadCatCfg(filepath.Join(root, "sessions", "majordomo", "cat.cfg"))
	if err != nil {
		t.Fatalf("读 cat.cfg 失败: %v", err)
	}
	if cfg.ProjectMount != "Demo" || cfg.ProjectMountExpert || cfg.ProjectMountAt <= 0 {
		t.Fatalf("挂载字段落盘异常: %+v", cfg)
	}
	if !contains(cfg.InjectList, "ccbp:L3/Demo/readme.md") || contains(cfg.InjectList, "ccbp:L3/Demo") {
		t.Fatalf("清单 L3 段不符: %v", cfg.InjectList)
	}
	// 取消挂载
	rec = do(t, deps, "POST", "/api/v1/inject/project", `{"cat":"majordomo","project":""}`)
	if !strings.Contains(rec.Body.String(), `"msg":"已取消 Project 挂载——已就地生效（原会话）"`) {
		t.Fatalf("取消文案不符: %s", rec.Body.String())
	}
	cfg, _ = config.LoadCatCfg(filepath.Join(root, "sessions", "majordomo", "cat.cfg"))
	if cfg.ProjectMount != "" {
		t.Fatalf("取消后 projectMount 未清: %+v", cfg)
	}
	for _, item := range cfg.InjectList {
		if strings.HasPrefix(item, "ccbp:L2/Job/Demo/") || strings.HasPrefix(item, "ccbp:Project/") {
			t.Fatalf("取消后残留挂载条目: %v", cfg.InjectList)
		}
	}
}

// TestInjectProjectPostErrors 挂载写面错误面——未找到猫 / 项目不存在 / body 非 JSON。
func TestInjectProjectPostErrors(t *testing.T) {
	deps, root := newTestDeps(t)
	seedFullProject(t, root, "Demo")
	// cat 空 → 未找到猫
	rec := do(t, deps, "POST", "/api/v1/inject/project", `{"project":"Demo"}`)
	if !strings.Contains(rec.Body.String(), `"reason":"未找到猫："`) {
		t.Fatalf("空 cat 未出声: %s", rec.Body.String())
	}
	// 多猫 key（P5 前一律未找到）
	rec = do(t, deps, "POST", "/api/v1/inject/project", `{"cat":"nobody","project":"Demo"}`)
	if !strings.Contains(rec.Body.String(), `"reason":"未找到猫：nobody"`) {
		t.Fatalf("未知猫未出声: %s", rec.Body.String())
	}
	// 项目不存在
	rec = do(t, deps, "POST", "/api/v1/inject/project", `{"cat":"majordomo","project":"Nope"}`)
	if !strings.Contains(rec.Body.String(), `"reason":"项目不存在：Nope"`) {
		t.Fatalf("缺项目未出声: %s", rec.Body.String())
	}
	// body 非 JSON
	rec = do(t, deps, "POST", "/api/v1/inject/project", `not-json`)
	if !strings.Contains(rec.Body.String(), `"ok":false`) || !strings.Contains(rec.Body.String(), `"reason":"body 解析失败`) {
		t.Fatalf("非 JSON body 未出声: %s", rec.Body.String())
	}
}

// TestInjectMountSkeletons 挂载补件——缺件按模板生成（带 BOM），已有件一字不改。
func TestInjectMountSkeletons(t *testing.T) {
	deps, root := newTestDeps(t)
	writeTestFile(t, filepath.Join(root, "templates", "skeleton-design-status.md"), "# {pid} 兑现总账\n")
	writeTestFile(t, filepath.Join(root, "templates", "skeleton-glossary.md"), "# {pid} 术语\n")
	writeTestFile(t, filepath.Join(root, "templates", "skeleton-job-skill.md"), "# {job} 方法\n")
	writeTestFile(t, filepath.Join(root, "templates", "skeleton-job-exp.md"), "# {job} 语料\n")
	writeTestFile(t, filepath.Join(root, "templates", "skeleton-job-tools.md"), "# {job} 工具\n")
	writeTestFile(t, filepath.Join(root, "templates", "skeleton-l3-readme.md"), "# {pid} 现场手册\n")
	// 只有 project.md 的裸项目
	writeTestFile(t, filepath.Join(root, "Project", "Partial", "project.md"), "# Partial 原档")
	deps.Dispatch = func(command string) bool { return true }

	rec := do(t, deps, "POST", "/api/v1/inject/project", `{"cat":"majordomo","project":"Partial"}`)
	if !strings.Contains(rec.Body.String(), " · 补件 6 件") {
		t.Fatalf("补件计数不符: %s", rec.Body.String())
	}
	raw, err := os.ReadFile(filepath.Join(root, "Project", "Partial", "design-status.md"))
	if err != nil {
		t.Fatalf("补件未生成: %v", err)
	}
	if !strings.HasPrefix(string(raw), "\uFEFF# Partial 兑现总账") {
		t.Fatalf("骨架形态不符（BOM + 占位替换）: %q", string(raw))
	}
	// 已存在的 project.md 一字不改
	raw, err = os.ReadFile(filepath.Join(root, "Project", "Partial", "project.md"))
	if err != nil || string(raw) != "# Partial 原档" {
		t.Fatalf("已有件被改写: %q %v", string(raw), err)
	}
	// Job 三件 + L3 readme 一并补齐
	for _, path := range [][]string{
		{"L2", "Job", "Partial", "skill.md"},
		{"L2", "Job", "Partial", "exp.md"},
		{"L2", "Job", "Partial", "tools.md"},
		{"L3", "Partial", "readme.md"},
	} {
		if _, err := os.Stat(filepath.Join(append([]string{root}, path...)...)); err != nil {
			t.Fatalf("缺件未生成: %v（%v）", path, err)
		}
	}
}

// TestDbEndpointsPlaceholder 段 11 五端点——服务未接入按 DB_SERVICE_UNAVAILABLE 如实回执。
func TestDbEndpointsPlaceholder(t *testing.T) {
	deps, _ := newTestDeps(t)
	cases := []struct {
		method string
		target string
	}{
		{"GET", "/api/v1/db/libs"},
		{"POST", "/api/v1/db/libs"},
		{"POST", "/api/v1/db/libs/delete"},
		{"GET", "/api/v1/db/libs/demo/entries"},
		{"GET", "/api/v1/db/libs/demo/entries/1"},
	}
	for _, item := range cases {
		rec := do(t, deps, item.method, item.target, `{"id":"demo"}`)
		if rec.Code != 200 {
			t.Fatalf("%s %s 状态码 %d", item.method, item.target, rec.Code)
		}
		order := objectKeyOrder(t, rec.Body.Bytes())
		if strings.Join(order, ",") != "ok,code,message" {
			t.Fatalf("%s 键序不符: %v", item.target, order)
		}
		if !strings.Contains(rec.Body.String(), `"code":"DB_SERVICE_UNAVAILABLE"`) {
			t.Fatalf("%s 占位回执不符: %s", item.target, rec.Body.String())
		}
	}
}

// decodeListJSON 解码「JSON 数组文本」字段——C# 回执该字段是字符串值（不是数组），前端再解析。
func decodeListJSON(t *testing.T, text string) []string {
	t.Helper()
	var list []string
	if err := json.Unmarshal([]byte(text), &list); err != nil {
		t.Fatalf("清单不是 JSON 数组文本: %q（%v）", text, err)
	}
	return list
}

// TestBuildInjectListMasterLevel 精通档——L3 递归全文件（含子目录附件）+ skill package 仅本目录展开（不递归子目录），
// 基线里的 skill package/_index.md 去重不重复挂；切回普通/专家或取消挂载时精通增强条目全摘且保护基线索引。
func TestBuildInjectListMasterLevel(t *testing.T) {
	deps, root := newTestDeps(t)
	seedFullProject(t, root, "Demo")
	// L3 子目录附件（递归标志物）
	writeTestFile(t, filepath.Join(root, "L3", "Demo", "F-推理现场", "rec.md"), "# record")
	// skill package 目录：基线索引单件 + 两个整目录件（含子目录）
	writeTestFile(t, filepath.Join(root, "templates", "skill package", "_index.md"), "# index")
	writeTestFile(t, filepath.Join(root, "templates", "skill package", "ACS.md"), "# ACS")
	writeTestFile(t, filepath.Join(root, "templates", "skill package", "sub", "X.md"), "# X")

	base := []string{
		"ccbp:L1",
		"ccbp:templates/skill package/_index.md", // 基线已挂的索引单件
	}
	master := deps.buildInjectListWithMount(base, "Demo", "", config.MountLevelMaster, "", nil)
	// L3 递归：readme + A-域 + 子目录 rec 都要在（逐条 spec，非整目录条目）
	for _, want := range []string{"ccbp:L3/Demo/readme.md", "ccbp:L3/Demo/A-域.md", "ccbp:L3/Demo/F-推理现场/rec.md"} {
		if !contains(master, want) {
			t.Fatalf("精通档 L3 递归缺 %s：%v", want, master)
		}
	}
	if contains(master, "ccbp:L3/Demo") {
		t.Fatalf("精通档不应出现整目录条目：%v", master)
	}
	// skill package 仅本目录：ACS 要在、子目录 sub/X 不挂；基线 _index.md 只出现一次（不去重会变成两条）
	if !contains(master, "ccbp:templates/skill package/ACS.md") {
		t.Fatalf("精通档 skill package 本目录件缺失：%v", master)
	}
	if contains(master, "ccbp:templates/skill package/sub/X.md") {
		t.Fatalf("精通档 skill package 不应递归子目录：%v", master)
	}
	idxCount := 0
	for _, item := range master {
		if item == "ccbp:templates/skill package/_index.md" {
			idxCount++
		}
	}
	if idxCount != 1 {
		t.Fatalf("基线索引应恰好 1 条（不去重则重复）：%d · %v", idxCount, master)
	}
	// 专家档不含递归附件与 skill 展开
	expert := deps.buildInjectListWithMount(base, "Demo", "", config.MountLevelExpert, "", nil)
	if contains(expert, "ccbp:L3/Demo/F-推理现场/rec.md") || contains(expert, "ccbp:templates/skill package/ACS.md") {
		t.Fatalf("专家档不应含精通增强：%v", expert)
	}
	// 从精通取消挂载：L3 递归件与 skill 展开件全摘，基线索引保留
	cleared := deps.buildInjectListWithMount(master, "", "Demo", config.MountLevelMaster, "", nil)
	if !contains(cleared, "ccbp:templates/skill package/_index.md") || !contains(cleared, "ccbp:L1") {
		t.Fatalf("取消挂载应保留基线：%v", cleared)
	}
	for _, gone := range []string{"ccbp:L3/Demo/readme.md", "ccbp:L3/Demo/F-推理现场/rec.md", "ccbp:templates/skill package/ACS.md", "ccbp:templates/skill package/sub/X.md"} {
		if contains(cleared, gone) {
			t.Fatalf("取消挂载残留 %s：%v", gone, cleared)
		}
	}
}

// TestParseMountLevel 档位解析——level 优先，回落 expert 布尔，非法/缺失 = 未指定。
func TestParseMountLevel(t *testing.T) {
	if lvl, set := parseMountLevel("3", ""); !set || lvl != config.MountLevelMaster {
		t.Fatalf("level=3 应为精通：%d/%v", lvl, set)
	}
	if lvl, set := parseMountLevel("", "false"); !set || lvl != config.MountLevelNormal {
		t.Fatalf("expert=false 应为普通：%d/%v", lvl, set)
	}
	if lvl, set := parseMountLevel("", "true"); !set || lvl != config.MountLevelExpert {
		t.Fatalf("expert=true 应为专家：%d/%v", lvl, set)
	}
	if _, set := parseMountLevel("9", "maybe"); set {
		t.Fatal("非法 level 与非布尔 expert 应判未指定")
	}
	// level 优先于 expert
	if lvl, _ := parseMountLevel("1", "true"); lvl != config.MountLevelNormal {
		t.Fatalf("level 应优先于 expert：%d", lvl)
	}
	// level=0 = 清除每猫显式档（跟随全局），不是「未指定」
	if lvl, set := parseMountLevel("0", ""); !set || lvl != 0 {
		t.Fatalf("level=0 应为清除显式档：%d/%v", lvl, set)
	}
}

// TestApplyMountLevelWritesActiveMode 显式切档写进「生效运行模式」的 L3挂载（2026-12-26 档位唯一归属运行模式）——
// 与现行档不同才写；同档不写；取消挂载不写；level=0 = 四档之「无：不携带」照写（挂载场景）。
func TestApplyMountLevelWritesActiveMode(t *testing.T) {
	modeStore, defaultID, _ := newChatFaceModeStore(t)
	deps := &Deps{LlmModeStore: modeStore}
	sess := session.NewSession("", session.NewContext(), nil, nil)
	sess.SetCatRunModeAdjust(defaultID, "m-cat", "low") // 本猫模型/思考调整——写档不得把它写回模式
	// newChatFaceModeStore 默认模式 MountLevel=0 → 切到专家（2）
	if got := deps.applyMountLevel(&config.CatCfg{}, sess, config.MountLevelExpert, true, "Mau"); got != config.MountLevelExpert {
		t.Fatalf("切档后生效档位 = %d，期望 %d", got, config.MountLevelExpert)
	}
	if mode, ok := modeStore.TryGet(defaultID); !ok || mode.MountLevel != config.MountLevelExpert {
		t.Fatalf("模式池 mountLevel 未写入：%+v ok=%v", mode, ok)
	}
	if mode, _ := modeStore.TryGet(defaultID); mode.Model != "m-primary" || mode.Thinking != "high" {
		t.Fatalf("写档不应把本猫模型/思考调整写回模式：%+v", mode)
	}
	// 挂载带当前档 = 同档不写（档位保持）
	if got := deps.applyMountLevel(&config.CatCfg{}, sess, config.MountLevelExpert, true, "Mau"); got != config.MountLevelExpert {
		t.Fatalf("同档挂载应保持 %d，实际 %d", config.MountLevelExpert, got)
	}
	// 取消挂载（project 空）不切档
	if got := deps.applyMountLevel(&config.CatCfg{}, sess, config.MountLevelNormal, true, ""); got != config.MountLevelExpert {
		t.Fatalf("取消挂载不应切档，实际 %d", got)
	}
	if mode, _ := modeStore.TryGet(defaultID); mode.MountLevel != config.MountLevelExpert {
		t.Fatalf("取消挂载改到了模式档位：%d", mode.MountLevel)
	}
	// level=0（无：不携带）挂载场景照写
	if got := deps.applyMountLevel(&config.CatCfg{}, sess, 0, true, "Mau"); got != 0 {
		t.Fatalf("level=0 应写无档，实际 %d", got)
	}
	if mode, _ := modeStore.TryGet(defaultID); mode.MountLevel != 0 {
		t.Fatalf("模式 mountLevel 应=0，实际 %d", mode.MountLevel)
	}
}

// TestApplyMountLevelFallbackWithoutModeStore 无模式池（未装配）→ 旧口径兜底（写每猫显式档）。
func TestApplyMountLevelFallbackWithoutModeStore(t *testing.T) {
	config.SetDefaultMountLevel(config.MountLevelExpert)
	defer config.SetDefaultMountLevel(0)
	deps := &Deps{}
	cfg := &config.CatCfg{ProjectMountExpert: true}
	if got := deps.applyMountLevel(cfg, nil, config.MountLevelMaster, true, "Mau"); got != config.MountLevelMaster {
		t.Fatalf("兜底切档 = %d，期望 %d", got, config.MountLevelMaster)
	}
	if cfg.ProjectMountLevel != config.MountLevelMaster || !cfg.ProjectMountExpert {
		t.Fatalf("兜底显式档未写: level=%d expert=%v", cfg.ProjectMountLevel, cfg.ProjectMountExpert)
	}
	// level=0 清显式档 → 回全局兜底
	if got := deps.applyMountLevel(cfg, nil, 0, true, "Mau"); got != config.MountLevelExpert {
		t.Fatalf("清除后兜底档位 = %d，期望全局 %d", got, config.MountLevelExpert)
	}
	if cfg.ProjectMountLevel != 0 {
		t.Fatalf("兜底显式档未清: %d", cfg.ProjectMountLevel)
	}
}

// TestInjectProjectFollowsModeMountLevel 挂载动作跟随生效运行模式档位（2026-12-26 bug② 回归）——
// 每猫显式 projectMountLevel=1 的旧猫 + 默认模式 mountLevel=2 → 挂载走专家档。
func TestInjectProjectFollowsModeMountLevel(t *testing.T) {
	deps, root := newTestDeps(t)
	seedFullProject(t, root, "Demo")
	modeStore, defaultID, _ := newChatFaceModeStore(t)
	def, _ := modeStore.TryGet(defaultID)
	def.MountLevel = config.MountLevelExpert
	if err := modeStore.Save(def); err != nil {
		t.Fatalf("写模式档失败: %v", err)
	}
	deps.LlmModeStore = modeStore
	config.SetActiveModeStore(modeStore)
	defer config.SetActiveModeStore(nil)
	// 旧猫显式档 1（历史遗留）——不再压制模式档
	cfgPath := filepath.Join(root, "sessions", "majordomo", "cat.cfg")
	cfg, err := config.LoadCatCfg(cfgPath)
	if err != nil {
		t.Fatalf("读 cat.cfg 失败: %v", err)
	}
	cfg.ProjectMountLevel = config.MountLevelNormal
	if err := config.SaveCatCfg(cfgPath, cfg); err != nil {
		t.Fatalf("写 cat.cfg 失败: %v", err)
	}
	if got := config.ResolveMountLevel(cfg); got != config.MountLevelExpert {
		t.Fatalf("模式档应压制每猫显式档，实际 %d", got)
	}
	rec := do(t, deps, "POST", "/api/v1/inject/project", `{"cat":"majordomo","project":"Demo"}`)
	if rec.Code != 200 {
		t.Fatalf("状态码 %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "专家") {
		t.Fatalf("挂载文案应为专家档: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"level":2`) {
		t.Fatalf("回执 level 应为 2（专家档）: %s", rec.Body.String())
	}
	cfg, _ = config.LoadCatCfg(cfgPath)
	if cfg.ProjectMountLevel != config.MountLevelNormal {
		t.Fatalf("挂载不应改写旧显式档: %d", cfg.ProjectMountLevel)
	}
	if !contains(cfg.InjectList, "ccbp:L3/Demo") || contains(cfg.InjectList, "ccbp:L3/Demo/readme.md") {
		t.Fatalf("专家档清单应为 L3 整目录条目（非 readme 单件）: %v", cfg.InjectList)
	}
}

// TestBuildInjectListProjectMountScope 项目挂载范围五档——控制 Project 档案四件 / L2/Job 三件的取舍
// （L3 段由 level 独立控制）；readme 档带项目 readme.md + L2/Job/Demo/readme.md 两件；缺省 "" = 完整（历史行为不变）。
func TestBuildInjectListProjectMountScope(t *testing.T) {
	deps, root := newTestDeps(t)
	seedFullProject(t, root, "Demo")
	writeTestFile(t, filepath.Join(root, "Project", "Demo", "readme.md"), "# Demo 入口索引")
	writeTestFile(t, filepath.Join(root, "L2", "Job", "Demo", "readme.md"), "# Demo Job 入口索引")
	base := []string{"ccbp:AGENTS.md"}
	check := func(pm string, wantJob, wantDocs bool) {
		t.Helper()
		got := deps.buildInjectListWithMount(base, "Demo", "Demo", config.MountLevelExpert, pm, nil)
		if gotJob := contains(got, "ccbp:L2/Job/Demo/exp.md"); gotJob != wantJob {
			t.Fatalf("projectMount=%q Job 三件应=%v：%v", pm, wantJob, got)
		}
		if gotDocs := contains(got, "ccbp:Project/Demo/project.md"); gotDocs != wantDocs {
			t.Fatalf("projectMount=%q Project 四件应=%v：%v", pm, wantDocs, got)
		}
		if !contains(got, "ccbp:L3/Demo") {
			t.Fatalf("projectMount=%q 不应影响 L3 段：%v", pm, got)
		}
	}
	check(config.ProjectMountNone, false, false)
	check(config.ProjectMountProject, false, true)
	check(config.ProjectMountJob, true, false)
	check(config.ProjectMountFull, true, true)
	check("", true, true)
	// readme 档：项目 readme + L2/Job 对应 readme 两件（不带四件与 Job 三件）
	got := deps.buildInjectListWithMount(base, "Demo", "Demo", config.MountLevelExpert, config.ProjectMountReadme, nil)
	if !contains(got, "ccbp:Project/Demo/readme.md") {
		t.Fatalf("projectMount=readme 应带项目 readme：%v", got)
	}
	if !contains(got, "ccbp:L2/Job/Demo/readme.md") {
		t.Fatalf("projectMount=readme 应带 Job readme：%v", got)
	}
	if contains(got, "ccbp:Project/Demo/project.md") || contains(got, "ccbp:L2/Job/Demo/exp.md") {
		t.Fatalf("projectMount=readme 不应带四件与 Job 三件：%v", got)
	}
	// readme 档 + 挂载段开关 @mount:readme 关闭 → 两件都不追加
	gotOff := deps.buildInjectListWithMount(base, "Demo", "Demo", config.MountLevelExpert, config.ProjectMountReadme, map[string]bool{"readme": true})
	if contains(gotOff, "ccbp:Project/Demo/readme.md") || contains(gotOff, "ccbp:L2/Job/Demo/readme.md") {
		t.Fatalf("off[readme] 时不应追加 readme：%v", gotOff)
	}
	// readme 档 + 项目无 readme → Job readme 仍在、项目 readme 与四件不加
	if err := os.Remove(filepath.Join(root, "Project", "Demo", "readme.md")); err != nil {
		t.Fatalf("清理 readme 失败: %v", err)
	}
	gotNoReadme := deps.buildInjectListWithMount(base, "Demo", "Demo", config.MountLevelExpert, config.ProjectMountReadme, nil)
	if contains(gotNoReadme, "ccbp:Project/Demo/readme.md") || contains(gotNoReadme, "ccbp:Project/Demo/project.md") {
		t.Fatalf("无项目 readme 时不应带项目 readme 与四件：%v", gotNoReadme)
	}
	if !contains(gotNoReadme, "ccbp:L2/Job/Demo/readme.md") {
		t.Fatalf("无项目 readme 时 Job readme 仍应带：%v", gotNoReadme)
	}
	// readme 档 + Job 无 readme → 静默不加（不加 Job 三件）
	if err := os.Remove(filepath.Join(root, "L2", "Job", "Demo", "readme.md")); err != nil {
		t.Fatalf("清理 Job readme 失败: %v", err)
	}
	gotNoJobReadme := deps.buildInjectListWithMount(base, "Demo", "Demo", config.MountLevelExpert, config.ProjectMountReadme, nil)
	if contains(gotNoJobReadme, "ccbp:L2/Job/Demo/readme.md") || contains(gotNoJobReadme, "ccbp:L2/Job/Demo/exp.md") {
		t.Fatalf("无 Job readme 时不应带 Job 段：%v", gotNoJobReadme)
	}
}
