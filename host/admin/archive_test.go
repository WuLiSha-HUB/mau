package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeArchiveFixture 写一份快照 JSON 到 <dataRoot>/sessions_ctx。
func writeArchiveFixture(t *testing.T, root, name, content string) {
	t.Helper()
	dir := filepath.Join(root, "sessions_ctx")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("建快照目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("写快照失败: %v", err)
	}
}

const archiveSnapA = `{"v":1,"savedAt":1798345242568,"cat":"639338960408893981","displayName":"Mau上工-6","sessionId":"639339417188948846","createdAt":1798344918894,"messages":[{"Role":1,"Content":"a"},{"Role":2,"Content":"b"}],"tools":[{"Name":"info"}]}`
const archiveSnapB = `{"v":1,"savedAt":1798345000000,"cat":"639337193250002787","displayName":"Kotonoha上工-15","sessionId":"639337193250358665","createdAt":1798122525035,"messages":[],"tools":[]}`

// TestArchiveList 列表——只列 <cat>_<时戳>.json（排除 .snapshot.json / 非 JSON / 子目录）；
// 按 savedAt 降序；每行给 messages / tools 计数与文件字节。
func TestArchiveList(t *testing.T) {
	deps, root := newTestDeps(t)
	writeArchiveFixture(t, root, "639338960408893981_20261227_114257.json", archiveSnapA)
	writeArchiveFixture(t, root, "639337193250002787_20261224_222845.json", archiveSnapB)
	writeArchiveFixture(t, root, "639339401997505785_639337193250358665.snapshot.json", archiveSnapA) // 旧命名排除
	writeArchiveFixture(t, root, "notes.txt", "not json")
	if err := os.MkdirAll(filepath.Join(root, "sessions_ctx", "sub.json"), 0o755); err != nil {
		t.Fatalf("建子目录失败: %v", err)
	}
	rec := do(t, deps, http.MethodGet, "/api/v1/archive/list", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		OK    bool `json:"ok"`
		Count int  `json:"count"`
		Items []struct {
			File        string `json:"file"`
			Cat         string `json:"cat"`
			DisplayName string `json:"displayName"`
			SessionID   string `json:"sessionId"`
			SavedAt     int64  `json:"savedAt"`
			Messages    int    `json:"messages"`
			Requests    int    `json:"requests"`
			Tools       int    `json:"tools"`
			Bytes       int64  `json:"bytes"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("列表响应非法 JSON: %v", err)
	}
	if !out.OK || out.Count != 2 || len(out.Items) != 2 {
		t.Fatalf("应 2 条（排除旧命名 / 非 JSON / 子目录）: %+v", out)
	}
	if out.Items[0].File != "639338960408893981_20261227_114257.json" || out.Items[1].File != "639337193250002787_20261224_222845.json" {
		t.Fatalf("应按 savedAt 降序: %+v", out.Items)
	}
	first := out.Items[0]
	if first.Cat != "639338960408893981" || first.DisplayName != "Mau上工-6" || first.SessionID != "639339417188948846" {
		t.Fatalf("摘要素不符: %+v", first)
	}
	if first.Messages != 2 || first.Tools != 1 || first.Bytes != int64(len(archiveSnapA)) {
		t.Fatalf("计数 / 字节不符: %+v", first)
	}
	if first.Requests != 1 || out.Items[1].Requests != 0 {
		t.Fatalf("requests 不符（无 view 回落末条 user 起数 assistant）: %+v", out.Items)
	}
}

// TestArchiveListRequests 列表 requests 口径——view.jsonl 末条 RenderType=user 的 MsgIndex 起数 assistant；
// 回落末条非 [systemauto] 的 Role=1 → 末条 Role=1 → 0（与前端 calls 档头行同源）。
func TestArchiveListRequests(t *testing.T) {
	deps, root := newTestDeps(t)
	viewSnap := `{"v":1,"savedAt":1798345243000,"cat":"c1","displayName":"视图起点","sessionId":"s1","createdAt":1,` +
		`"messages":[{"Role":1,"Content":"旧输入"},{"Role":2,"Content":"旧回复"},{"Role":1,"Content":"本轮输入"},` +
		`{"Role":2,"Content":"","ToolCallsJSON":"[{}]"},{"Role":3,"Content":"回执"},{"Role":2,"Content":"最终回复"}],` +
		`"tools":[],"files":{"viewJsonl":"{\"Timestamp\":1,\"RenderType\":\"reason\",\"Payload\":\"{}\",\"MsgIndex\":1,\"Round\":0,\"t\":\"b\"}\n` +
		`{\"Timestamp\":2,\"RenderType\":\"user\",\"Payload\":\"{}\",\"MsgIndex\":2,\"Round\":0,\"t\":\"b\"}\n"}}`
	fallbackSnap := `{"v":1,"savedAt":1798345242000,"cat":"c2","displayName":"回落起点","sessionId":"s2","createdAt":1,` +
		`"messages":[{"Role":1,"Content":"[systemauto] 提示"},{"Role":1,"Content":"真输入"},{"Role":2,"Content":"r1"},` +
		`{"Role":3,"Content":"t"},{"Role":2,"Content":"r2"}],"tools":[]}`
	outOfRangeSnap := `{"v":1,"savedAt":1798345241000,"cat":"c3","displayName":"越界回落","sessionId":"s3","createdAt":1,` +
		`"messages":[{"Role":1,"Content":"u"},{"Role":2,"Content":"a"},{"Role":2,"Content":"b"}],"tools":[],` +
		`"files":{"viewJsonl":"{\"Timestamp\":1,\"RenderType\":\"user\",\"Payload\":\"{}\",\"MsgIndex\":99,\"Round\":0,\"t\":\"b\"}\n"}}`
	writeArchiveFixture(t, root, "c1_20261227_131000.json", viewSnap)
	writeArchiveFixture(t, root, "c2_20261227_131001.json", fallbackSnap)
	writeArchiveFixture(t, root, "c3_20261227_131002.json", outOfRangeSnap)
	rec := do(t, deps, http.MethodGet, "/api/v1/archive/list", "")
	var out struct {
		OK    bool `json:"ok"`
		Items []struct {
			Cat      string `json:"cat"`
			Messages int    `json:"messages"`
			Requests int    `json:"requests"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("列表响应非法 JSON: %v", err)
	}
	if !out.OK || len(out.Items) != 3 {
		t.Fatalf("应 3 条: %+v", out)
	}
	got := map[string][2]int{}
	for _, it := range out.Items {
		got[it.Cat] = [2]int{it.Messages, it.Requests}
	}
	if got["c1"] != [2]int{6, 2} {
		t.Fatalf("view 起点应为 idx2 起 2 个 assistant: %v", got["c1"])
	}
	if got["c2"] != [2]int{5, 2} {
		t.Fatalf("无 view 应回落非 systemauto 的末条 user 起 2 个 assistant: %v", got["c2"])
	}
	if got["c3"] != [2]int{3, 2} {
		t.Fatalf("view MsgIndex 越界应回落末条 user（idx0）起 2 个 assistant: %v", got["c3"])
	}
}

// TestArchiveListRequestsSameGeneration 起点同代校验——视图块 Timestamp 与消息 CreatedAt 不同拍
// 说明该块属另一世代（索引可索引 ≠ 指向同一条消息）：不采信视图，改走 messages 回落链。
func TestArchiveListRequestsSameGeneration(t *testing.T) {
	deps, root := newTestDeps(t)
	// 三条 user；视图块指向 idx0（很旧），但 Timestamp=999999 与 idx0.CreatedAt=1000 差 998999 ms
	staleSnap := `{"v":1,"savedAt":1798345244000,"cat":"g1","displayName":"世代错位","sessionId":"s1","createdAt":1,` +
		`"messages":[{"Role":1,"Content":"很旧的输入","CreatedAt":1000},{"Role":2,"Content":"旧回复","CreatedAt":2000},` +
		`{"Role":1,"Content":"本轮输入","CreatedAt":80000},{"Role":2,"Content":"本轮回复","CreatedAt":90000}],` +
		`"tools":[],"files":{"viewJsonl":"{\"Timestamp\":999999,\"RenderType\":\"user\",\"Payload\":\"{}\",\"MsgIndex\":0,\"Round\":0,\"t\":\"b\"}\n"}}`
	// 同拍（差 1 ms）→ 采信视图 idx0，但此例同时验证「采信也不影响回落等价性」
	freshSnap := `{"v":1,"savedAt":1798345245000,"cat":"g2","displayName":"同代","sessionId":"s2","createdAt":1,` +
		`"messages":[{"Role":1,"Content":"输入","CreatedAt":1000},{"Role":2,"Content":"回复","CreatedAt":2000}],` +
		`"tools":[],"files":{"viewJsonl":"{\"Timestamp\":1001,\"RenderType\":\"user\",\"Payload\":\"{}\",\"MsgIndex\":0,\"Round\":0,\"t\":\"b\"}\n"}}`
	writeArchiveFixture(t, root, "g1_20261227_131100.json", staleSnap)
	writeArchiveFixture(t, root, "g2_20261227_131101.json", freshSnap)
	rec := do(t, deps, http.MethodGet, "/api/v1/archive/list", "")
	var out struct {
		OK    bool `json:"ok"`
		Items []struct {
			Cat        string `json:"cat"`
			Requests   int    `json:"requests"`
			RoundStart int    `json:"roundStart"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("列表响应非法 JSON: %v", err)
	}
	got := map[string][2]int{}
	for _, it := range out.Items {
		got[it.Cat] = [2]int{it.Requests, it.RoundStart}
	}
	// 世代错位：不采信视图 idx0，回落末条 user（idx2）→ 本回合 1 个 assistant
	if got["g1"] != [2]int{1, 2} {
		t.Fatalf("视图块不同拍应回落末条 user（idx2 → 1 次）: %v", got["g1"])
	}
	if got["g2"] != [2]int{1, 0} {
		t.Fatalf("同拍视图块应被采信（idx0 → 1 次）: %v", got["g2"])
	}
}

// TestArchiveListNoRound 无本回合——快照里只有系统消息（新会话刚重建）时 roundStart=-1、
// requests=0；不得回落 0 把全快照算成本回合。
func TestArchiveListNoRound(t *testing.T) {
	deps, root := newTestDeps(t)
	emptySnap := `{"v":1,"savedAt":1798345246000,"cat":"n1","displayName":"空会话","sessionId":"s1","createdAt":1,` +
		`"messages":[{"Role":0,"Content":"system","CreatedAt":5}],"tools":[]}`
	writeArchiveFixture(t, root, "n1_20261227_131200.json", emptySnap)
	rec := do(t, deps, http.MethodGet, "/api/v1/archive/list", "")
	var out struct {
		OK    bool `json:"ok"`
		Items []struct {
			Ca    string `json:"cat"`
			Msg   int    `json:"messages"`
			Req   int    `json:"requests"`
			Start int    `json:"roundStart"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("列表响应非法 JSON: %v", err)
	}
	if len(out.Items) != 1 {
		t.Fatalf("应 1 条: %+v", out)
	}
	if out.Items[0].Req != 0 || out.Items[0].Start != -1 {
		t.Fatalf("无本回合应 requests=0 / roundStart=-1: %+v", out.Items[0])
	}
}

// TestArchiveRoundStartUnit archiveRoundStart 直接口径——无 user 消息返回 -1；
// 有视图块但缺 Timestamp 不采信；[systemauto] 不当作起点。
func TestArchiveRoundStartUnit(t *testing.T) {
	msgs := []archiveListMessage{
		{Role: 0, Content: "system", CreatedAt: 10},
		{Role: 1, Content: "[systemauto] 注入", CreatedAt: 20},
		{Role: 2, Content: "回复", CreatedAt: 30},
	}
	if got := archiveRoundStart("", []archiveListMessage{
		{Role: 0, Content: "system", CreatedAt: 10},
		{Role: 2, Content: "回复", CreatedAt: 30},
	}); got != -1 {
		t.Fatalf("无 user 消息应 -1: %d", got)
	}
	if got := archiveRoundStart("", msgs); got != 1 {
		t.Fatalf("只有 [systemauto] 时走末条 Role=1 兜底（保持既有行为）: %d", got)
	}
	if got := archiveRoundStart(`{"RenderType":"user","MsgIndex":1}`+"\n", msgs); got != 1 {
		t.Fatalf("视图块缺 Timestamp 不采信 → 回落：无非 systemauto 的 Role=1 → 末条 Role=1（idx1）: %d", got)
	}
	// [systemauto] 不应被选为「本回合起点」
	if got := archiveRoundStart("", []archiveListMessage{
		{Role: 1, Content: "真输入", CreatedAt: 20},
		{Role: 1, Content: "[systemauto] 注入", CreatedAt: 30},
	}); got != 0 {
		t.Fatalf("应跳过 [systemauto] 选真输入 idx0: %d", got)
	}
	if archiveRequestCount(msgs, -1) != 0 {
		t.Fatal("from=-1 时 requests 必须为 0")
	}
}

// TestArchiveDetail 详情——原样返回快照原文；非法文件名 / 缺失 / 非合法 JSON 均具名拒绝。
func TestArchiveDetail(t *testing.T) {
	deps, root := newTestDeps(t)
	writeArchiveFixture(t, root, "cat-a_20261227_114257.json", archiveSnapA)
	writeArchiveFixture(t, root, "cat-b_20261227_114257.json", "{not json")
	writeArchiveFixture(t, root, "cat-c_639337193250358665.snapshot.json", archiveSnapA)

	rec := do(t, deps, http.MethodGet, "/api/v1/archive/detail?file=cat-a_20261227_114257.json", "")
	if rec.Code != http.StatusOK || rec.Body.String() != archiveSnapA {
		t.Fatalf("详情应原样返回快照原文: code=%d body=%s", rec.Code, rec.Body.String())
	}
	for _, bad := range []string{
		"../secret.json",
		"sub%2Ffile.json",
		"cat-c_639337193250358665.snapshot.json",
		"missing.json",
		"cat-b_20261227_114257.json",
	} {
		rec := do(t, deps, http.MethodGet, "/api/v1/archive/detail?file="+bad, "")
		var out struct {
			OK    bool   `json:"ok"`
			Error string `json:"error"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s: 响应应为 JSON: %s", bad, rec.Body.String())
		}
		if out.OK || out.Error == "" {
			t.Fatalf("%s: 应具名拒绝: %+v", bad, out)
		}
	}
}

// TestArchiveFork 端点——POST /api/v1/archive/fork 转交 ArchiveFork 回调；
// 未接线 / 回调失败 / 坏请求体均 ok:false 带 error。
func TestArchiveFork(t *testing.T) {
	deps, _ := newTestDeps(t)
	// 未接线
	rec := do(t, deps, http.MethodPost, "/api/v1/archive/fork", `{"file":"a_20261227_114257.json","name":"x"}`)
	if !strings.Contains(rec.Body.String(), "fork 未接线") {
		t.Fatalf("未接线应明示: %s", rec.Body.String())
	}
	// 接线成功
	var gotFile, gotName string
	deps.ArchiveFork = func(file, name string) (string, string) {
		gotFile, gotName = file, name
		return "639339417188999999", ""
	}
	rec = do(t, deps, http.MethodPost, "/api/v1/archive/fork", `{"file":"a_20261227_114257.json","name":"fork测试"}`)
	var out struct {
		OK    bool   `json:"ok"`
		Cat   string `json:"cat"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("fork 响应非法 JSON: %v", err)
	}
	if !out.OK || out.Cat != "639339417188999999" {
		t.Fatalf("fork 成功回执不符: %+v", out)
	}
	if gotFile != "a_20261227_114257.json" || gotName != "fork测试" {
		t.Fatalf("回调参数不符: %q / %q", gotFile, gotName)
	}
	// 回调失败
	deps.ArchiveFork = func(file, name string) (string, string) { return "", "快照缺 sessionId" }
	rec = do(t, deps, http.MethodPost, "/api/v1/archive/fork", `{"file":"a.json"}`)
	if !strings.Contains(rec.Body.String(), "快照缺 sessionId") {
		t.Fatalf("回调失败应回 error: %s", rec.Body.String())
	}
	// 坏请求体（缺 file）
	rec = httptest.NewRecorder()
	mux := http.NewServeMux()
	Register(mux, deps)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/archive/fork", strings.NewReader(`{"name":"x"}`))
	mux.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "请求体需") {
		t.Fatalf("缺 file 应拒: %s", rec.Body.String())
	}
}
