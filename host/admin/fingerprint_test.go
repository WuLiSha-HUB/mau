package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cathome5/host/config"
	"cathome5/host/llm"
)

// fpAdminMockAnswer 按题目给确定答案（与 llm fingerprint 测试同构）。
func fpAdminMockAnswer(user string) string {
	lower := strings.ToLower(user)
	switch {
	case strings.Contains(user, "1 到 100") || strings.Contains(user, "1 至 100") || strings.Contains(lower, "1 and 100") || strings.Contains(lower, "1 to 100"):
		return "42"
	case strings.Contains(user, "1 到 10") || strings.Contains(lower, "1 and 10") || strings.Contains(lower, "1 to 10"):
		return "7"
	case strings.Contains(user, "字母") || strings.Contains(lower, "letter"):
		return "q"
	case strings.Contains(user, "颜色") || strings.Contains(lower, "color"):
		return "blue"
	case strings.Contains(user, "硬币") || strings.Contains(lower, "coin"):
		return "heads"
	case strings.Contains(user, "动物") || strings.Contains(lower, "animal"):
		return "cat"
	case strings.Contains(user, "城市") || strings.Contains(lower, "city"):
		return "paris"
	default:
		return "7"
	}
}

// newFingerprintAdminMock 造一个最小 chat/completions mock 端点。
func newFingerprintAdminMock(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var body struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		user := ""
		for _, m := range body.Messages {
			if m.Role == "user" {
				user = m.Content
			}
		}
		content := fpAdminMockAnswer(user)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"` + content + `"}}]}`))
	}))
}

// TestFingerprintEndpoints 端到端：options → run → poll → save ref → compare → delete。
func TestFingerprintEndpoints(t *testing.T) {
	deps, root := newTestDeps(t)
	mock := newFingerprintAdminMock(t)
	defer mock.Close()

	apiConfigID := "11111111-2222-3333-4444-555555555555"
	if err := deps.LLMStore.Save(config.LlmAPIConfig{
		SchemaVersion: 1,
		APIConfigID:   apiConfigID,
		DisplayName:   "mock 端点",
		APIType:       "ds",
		Endpoint:      mock.URL + "/v1",
		DefaultModel:  "mock-model",
	}, "test-key"); err != nil {
		t.Fatalf("LLMStore.Save 失败: %v", err)
	}

	// 1) options
	rec := do(t, deps, http.MethodGet, "/api/v1/fingerprint/options", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("options 状态码 %d: %s", rec.Code, rec.Body.String())
	}
	var options fingerprintOptionsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &options); err != nil {
		t.Fatalf("options 解析失败: %v", err)
	}
	if !options.OK || len(options.Endpoints) != 1 || options.Endpoints[0].APIConfigID != apiConfigID {
		t.Fatalf("options endpoints 不符: %+v", options)
	}
	if !options.Endpoints[0].HasKey || !options.Endpoints[0].IsDefault {
		t.Errorf("endpoint 标记不符: %+v", options.Endpoints[0])
	}
	if len(options.Presets) != 3 {
		t.Errorf("presets 数 = %d（期望 3）", len(options.Presets))
	}
	bundledCount := 0
	for _, ref := range options.Refs {
		if ref.Source == "bundled" {
			bundledCount++
		}
	}
	if bundledCount != 172 {
		t.Errorf("内置参照数 = %d（期望 172）", bundledCount)
	}

	// 2) run
	rec = do(t, deps, http.MethodPost, "/api/v1/fingerprint/run",
		`{"configId":"`+apiConfigID+`","model":"mock-model","preset":"quick"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("run 状态码 %d: %s", rec.Code, rec.Body.String())
	}
	var runResp fingerprintRunResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &runResp); err != nil {
		t.Fatalf("run 解析失败: %v", err)
	}
	if !runResp.OK || runResp.RunID == "" {
		t.Fatalf("run 回执不符: %+v", runResp)
	}
	if runResp.Total != 60 {
		t.Errorf("total = %d（期望 60 = quick 4×15）", runResp.Total)
	}

	// 3) poll until done
	var view fingerprintRunView
	deadline := time.Now().Add(10 * time.Second)
	for {
		rec = do(t, deps, http.MethodGet, "/api/v1/fingerprint/run?id="+runResp.RunID, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("poll 状态码 %d: %s", rec.Code, rec.Body.String())
		}
		view = fingerprintRunView{}
		if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
			t.Fatalf("poll 解析失败: %v", err)
		}
		if view.State == "done" || view.State == "error" || view.State == "canceled" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("poll 超时（state=%s done=%d/%d）", view.State, view.Done, view.Total)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if view.State != "done" {
		t.Fatalf("run 未完成: state=%s error=%s", view.State, view.Error)
	}
	if view.Result == nil || len(view.Result.Cells) != 4 {
		t.Fatalf("result 不符: %+v", view.Result)
	}
	if view.Result.Cells["random-number-1-100:en"].Counts["42"] != 15 {
		t.Errorf("random-number-1-100:en 42 计数 = %d（期望 15）",
			view.Result.Cells["random-number-1-100:en"].Counts["42"])
	}
	if view.Result.SplitHalfJSD == nil {
		t.Error("splitHalfJsd 为 nil（15 个样本应可分半）")
	}

	// 4) save ref
	rec = do(t, deps, http.MethodPost, "/api/v1/fingerprint/refs/save",
		`{"id":"`+runResp.RunID+`","name":"mock-ref"}`)
	if rec.Body.String() == "" || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("refs/save 失败: %s", rec.Body.String())
	}
	rec = do(t, deps, http.MethodGet, "/api/v1/fingerprint/options", "")
	options = fingerprintOptionsResponse{}
	_ = json.Unmarshal(rec.Body.Bytes(), &options)
	foundSaved := false
	for _, ref := range options.Refs {
		if ref.Name == "mock-ref" && ref.Source == "saved" {
			foundSaved = true
		}
	}
	if !foundSaved {
		t.Fatal("options 里找不到保存的 mock-ref")
	}

	// 5) compare with saved ref → match（同一份数据）
	rec = do(t, deps, http.MethodPost, "/api/v1/fingerprint/compare",
		`{"id":"`+runResp.RunID+`","ref":"mock-ref"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("compare 状态码 %d: %s", rec.Code, rec.Body.String())
	}
	var cmp fingerprintCompareResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &cmp); err != nil {
		t.Fatalf("compare 解析失败: %v", err)
	}
	if !cmp.OK || cmp.Verdict != "match" {
		t.Fatalf("compare 期望 match，实得 %+v", cmp)
	}
	if cmp.MeanJSD == nil || *cmp.MeanJSD != 0 {
		t.Errorf("compare meanJsd = %v（期望 0）", cmp.MeanJSD)
	}

	// 6) compare with bundled → ok 且给出判决（mock 与论文数据集可能 match/uncertain/mismatch）
	rec = do(t, deps, http.MethodPost, "/api/v1/fingerprint/compare",
		`{"id":"`+runResp.RunID+`","ref":"openai/gpt-4o"}`)
	cmp = fingerprintCompareResponse{}
	_ = json.Unmarshal(rec.Body.Bytes(), &cmp)
	if !cmp.OK || cmp.Verdict == "" || cmp.ComparableCells != 4 {
		t.Fatalf("compare bundled 不符: %s", rec.Body.String())
	}

	// 7) delete saved ref
	rec = do(t, deps, http.MethodPost, "/api/v1/fingerprint/refs/delete", `{"name":"mock-ref"}`)
	if !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("refs/delete 失败: %s", rec.Body.String())
	}
	rec = do(t, deps, http.MethodGet, "/api/v1/fingerprint/options", "")
	options = fingerprintOptionsResponse{}
	_ = json.Unmarshal(rec.Body.Bytes(), &options)
	for _, ref := range options.Refs {
		if ref.Name == "mock-ref" {
			t.Fatal("删除后 options 里仍有 mock-ref")
		}
	}
	// 内置不可删
	rec = do(t, deps, http.MethodPost, "/api/v1/fingerprint/refs/delete", `{"name":"openai/gpt-4o"}`)
	if !strings.Contains(rec.Body.String(), `"ok":false`) {
		t.Fatalf("内置参照应拒绝删除: %s", rec.Body.String())
	}

	// 8) 参数校验：未知预设具名拒绝
	rec = do(t, deps, http.MethodPost, "/api/v1/fingerprint/run",
		`{"configId":"`+apiConfigID+`","preset":"no-such"}`)
	if !strings.Contains(rec.Body.String(), `"ok":false`) {
		t.Fatalf("未知预设应拒绝: %s", rec.Body.String())
	}

	// 数据根下确有指纹目录（保存 / 删除后目录留空即过）
	if root == "" {
		t.Fatal("数据根为空")
	}
}

// fpPollUntilDone 轮询 run?id= 直到终态（测试共用）。
func fpPollUntilDone(t *testing.T, deps *Deps, runID string) fingerprintRunView {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		rec := do(t, deps, http.MethodGet, "/api/v1/fingerprint/run?id="+runID, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("poll 状态码 %d: %s", rec.Code, rec.Body.String())
		}
		var view fingerprintRunView
		if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
			t.Fatalf("poll 解析失败: %v", err)
		}
		if view.State == "done" || view.State == "error" || view.State == "canceled" {
			return view
		}
		if time.Now().After(deadline) {
			t.Fatalf("poll 超时（state=%s done=%d/%d）", view.State, view.Done, view.Total)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestFingerprintRunPersist 验证：终态落盘 → 内存清空（模拟宿主重启）后仍可读回 + runs 列表 + compare/save 走盘上记录。
func TestFingerprintRunPersist(t *testing.T) {
	deps, root := newTestDeps(t)
	mock := newFingerprintAdminMock(t)
	defer mock.Close()

	apiConfigID := "11111111-2222-3333-4444-555555555555"
	if err := deps.LLMStore.Save(config.LlmAPIConfig{
		SchemaVersion: 1,
		APIConfigID:   apiConfigID,
		DisplayName:   "mock 端点",
		APIType:       "ds",
		Endpoint:      mock.URL + "/v1",
		DefaultModel:  "mock-model",
	}, "test-key"); err != nil {
		t.Fatalf("LLMStore.Save 失败: %v", err)
	}

	rec := do(t, deps, http.MethodPost, "/api/v1/fingerprint/run",
		`{"configId":"`+apiConfigID+`","model":"mock-model","preset":"quick"}`)
	var runResp fingerprintRunResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &runResp); err != nil || !runResp.OK || runResp.RunID == "" {
		t.Fatalf("run 回执不符: %s", rec.Body.String())
	}
	view := fpPollUntilDone(t, deps, runResp.RunID)
	if view.State != "done" {
		t.Fatalf("run 未完成: state=%s error=%s", view.State, view.Error)
	}

	// 1) 终态落盘（<DataRoot>/fingerprints/runs/<id>.json）
	file := filepath.Join(root, "fingerprints", "runs", runResp.RunID+".json")
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("落盘文件不存在: %v", err)
	}

	// 2) 清内存 job 表（模拟宿主重启 / 1 h 过期）
	deps.fingerprintMu.Lock()
	deps.fingerprintJobs = nil
	deps.fingerprintMu.Unlock()

	// 3) GET run?id= 从盘上记录读回（state / result / model 齐）
	rec = do(t, deps, http.MethodGet, "/api/v1/fingerprint/run?id="+runResp.RunID, "")
	var diskView fingerprintRunView
	if err := json.Unmarshal(rec.Body.Bytes(), &diskView); err != nil {
		t.Fatalf("盘上 run 解析失败: %v", err)
	}
	if !diskView.OK || diskView.State != "done" || diskView.Result == nil || len(diskView.Result.Cells) != 4 {
		t.Fatalf("盘上 run 读回不符: %s", rec.Body.String())
	}
	if diskView.Model != "mock-model" || diskView.Preset != "quick" || diskView.StartedAt == "" || diskView.ElapsedMs <= 0 {
		t.Errorf("盘上 run 元信息不符: %+v", diskView)
	}

	// 4) runs 列表（最新在前 · 摘要含分半/格数/有效样本）
	rec = do(t, deps, http.MethodGet, "/api/v1/fingerprint/runs", "")
	var runs fingerprintRunsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &runs); err != nil {
		t.Fatalf("runs 解析失败: %v", err)
	}
	if !runs.OK || len(runs.Runs) != 1 {
		t.Fatalf("runs 列表不符: %s", rec.Body.String())
	}
	summary := runs.Runs[0]
	if summary.ID != runResp.RunID || summary.Model != "mock-model" || summary.Preset != "quick" || summary.State != "done" {
		t.Errorf("summary 不符: %+v", summary)
	}
	if summary.SplitHalfJSD == nil || summary.CellCount != 4 || summary.ValidSamples != 60 {
		t.Errorf("summary 数据不符: %+v", summary)
	}

	// 5) 盘上记录仍可用于 save / compare（内存表已空）
	rec = do(t, deps, http.MethodPost, "/api/v1/fingerprint/refs/save",
		`{"id":"`+runResp.RunID+`","name":"persist-ref"}`)
	if !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("盘上记录 refs/save 失败: %s", rec.Body.String())
	}
	rec = do(t, deps, http.MethodPost, "/api/v1/fingerprint/compare",
		`{"id":"`+runResp.RunID+`","ref":"persist-ref"}`)
	var cmp fingerprintCompareResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &cmp); err != nil || !cmp.OK || cmp.Verdict != "match" {
		t.Fatalf("盘上记录 compare 期望 match: %s", rec.Body.String())
	}
}

// TestFingerprintRunsBackfill 验证：内存任务表里已终态但盘上没有的记录，GET runs 时补写盘。
func TestFingerprintRunsBackfill(t *testing.T) {
	deps, root := newTestDeps(t)
	split := 0.12
	deps.fingerprintJobs = map[string]*fingerprintJob{
		"fp-legacy-1": {
			id:           "fp-legacy-1",
			state:        "done",
			done:         60,
			total:        60,
			model:        "legacy-model",
			endpointName: "legacy 端点",
			preset:       "quick",
			startedAt:    time.Date(2026, 12, 26, 16, 0, 0, 0, time.UTC),
			elapsedMs:    1234,
			adapter:      "thinking-disabled",
			result: &llm.FingerprintData{
				Protocol:       "one-token/v1",
				Model:          "legacy-model",
				SamplesPerCell: 15,
				SplitHalfJSD:   &split,
				Cells:          map[string]llm.FingerprintCellDist{"random-color:en": {ValidCount: 15, Counts: map[string]int{"blue": 15}}},
			},
		},
	}
	rec := do(t, deps, http.MethodGet, "/api/v1/fingerprint/runs", "")
	var runs fingerprintRunsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &runs); err != nil || !runs.OK {
		t.Fatalf("runs 解析失败: %s", rec.Body.String())
	}
	if len(runs.Runs) != 1 || runs.Runs[0].ID != "fp-legacy-1" {
		t.Fatalf("回填后 runs 不符: %s", rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(root, "fingerprints", "runs", "fp-legacy-1.json")); err != nil {
		t.Fatalf("回填文件不存在: %v", err)
	}
	// 再拉一次不重复 / 不报错
	rec = do(t, deps, http.MethodGet, "/api/v1/fingerprint/runs", "")
	if strings.Count(rec.Body.String(), `"id":"fp-legacy-1"`) != 1 {
		t.Fatalf("二次读取出现重复: %s", rec.Body.String())
	}
}
