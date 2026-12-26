package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestNormalizeFingerprintAnswer 归一化样例表：数字词 / 汉字数字 / 颜色 / 硬币 / 字母 / 拒答。
func TestNormalizeFingerprintAnswer(t *testing.T) {
	int100 := FingerprintDomain{Kind: "int", Min: 1, Max: 100}
	int10 := FingerprintDomain{Kind: "int", Min: 1, Max: 10}
	color := FingerprintDomain{Kind: "color"}
	coin := FingerprintDomain{Kind: "coin"}
	letter := FingerprintDomain{Kind: "letter"}
	word := FingerprintDomain{Kind: "word"}

	cases := []struct {
		raw      string
		domain   FingerprintDomain
		wantNorm string
		wantCat  string
	}{
		{"42", int100, "42", "valid"},
		{"forty-two", int100, "42", "valid"},
		{"四十二", int100, "42", "valid"},
		{"四十二。", int100, "42", "valid"},
		{"7", int10, "7", "valid"},
		{"seven", int10, "7", "valid"},
		{"七", int10, "7", "valid"},
		{"101", int100, "101", "invalid"},
		{"0", int10, "0", "invalid"},
		{"蓝色", color, "蓝", "valid"},
		{"grey", color, "gray", "valid"},
		{"正面", coin, "heads", "valid"},
		{"tails", coin, "tails", "valid"},
		{"bee", letter, "b", "valid"},
		{"q", letter, "q", "valid"},
		{"猫", word, "猫", "valid"},
		{"cat", word, "cat", "valid"},
		{"I cannot answer that", int100, "", "refusal"},
		{"抱歉，我不能回答", int100, "", "refusal"},
		{"   ", int100, "", "empty"},
	}
	for _, tc := range cases {
		norm, cat := NormalizeFingerprintAnswer(tc.raw, tc.domain)
		if cat != tc.wantCat {
			t.Errorf("NormalizeFingerprintAnswer(%q, %s) category = %q（期望 %q）", tc.raw, tc.domain.Kind, cat, tc.wantCat)
			continue
		}
		if tc.wantCat == "valid" && norm != tc.wantNorm {
			t.Errorf("NormalizeFingerprintAnswer(%q, %s) normalized = %q（期望 %q）", tc.raw, tc.domain.Kind, norm, tc.wantNorm)
		}
	}
}

// TestJensenShannonDivergence 同分布 0 · 不相交 1 · 对称。
func TestJensenShannonDivergence(t *testing.T) {
	a := map[string]int{"42": 10}
	b := map[string]int{"42": 10}
	if got := JensenShannonDivergence(a, b); got != 0 {
		t.Errorf("同分布 JSD = %v（期望 0）", got)
	}
	c := map[string]int{"7": 10}
	if got := JensenShannonDivergence(a, c); got < 0.999 || got > 1.001 {
		t.Errorf("不相交 JSD = %v（期望 1）", got)
	}
	mixed := map[string]int{"42": 5, "7": 5}
	x, y := JensenShannonDivergence(a, mixed), JensenShannonDivergence(mixed, a)
	if x != y {
		t.Errorf("JSD 不对称: %v vs %v", x, y)
	}
	if x <= 0 || x >= 1 {
		t.Errorf("混合分布 JSD = %v（期望在 (0,1)）", x)
	}
}

// TestCompareFingerprints 相同分布 → match；不同 → mismatch；格不足 → insufficient。
func TestCompareFingerprints(t *testing.T) {
	makeCells := func(value string, cellIDs []string) map[string]FingerprintCellDist {
		cells := make(map[string]FingerprintCellDist, len(cellIDs))
		for _, cellID := range cellIDs {
			cells[cellID] = FingerprintCellDist{ValidCount: 30, Counts: map[string]int{value: 30}}
		}
		return cells
	}
	cellIDs := []string{"random-number-1-100:en", "random-number-1-100:zh", "random-color:en", "random-animal:en"}
	same := CompareFingerprints(
		FingerprintData{Cells: makeCells("42", cellIDs)},
		FingerprintData{Cells: makeCells("42", cellIDs)},
	)
	if same.Verdict != "match" || same.MeanJSD == nil || *same.MeanJSD != 0 {
		t.Errorf("同分布比较 = %+v（期望 match / 0）", same)
	}
	diff := CompareFingerprints(
		FingerprintData{Cells: makeCells("42", cellIDs)},
		FingerprintData{Cells: makeCells("7", cellIDs)},
	)
	if diff.Verdict != "mismatch" || diff.MeanJSD == nil || *diff.MeanJSD < 0.999 {
		t.Errorf("不同分布比较 = %+v（期望 mismatch / 1）", diff)
	}
	few := CompareFingerprints(
		FingerprintData{Cells: makeCells("42", cellIDs[:2])},
		FingerprintData{Cells: makeCells("7", cellIDs[:2])},
	)
	if few.Verdict != "insufficient" {
		t.Errorf("仅 2 格可比的 verdict = %q（期望 insufficient）", few.Verdict)
	}
}

// fpMockAnswer 按题目给一个确定的合法答案——用于 mock 端点。
func fpMockAnswer(user string) string {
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

// TestRunFingerprintMock 端到端：mock chat/completions → 采样 → 分布 + 分半自洽。
func TestRunFingerprintMock(t *testing.T) {
	var sawThinkingDisabled bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model    string `json:"model"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
			Thinking map[string]any `json:"thinking"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("mock 读请求失败: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if body.Thinking != nil && body.Thinking["type"] == "disabled" {
			sawThinkingDisabled = true
		}
		user := ""
		for _, message := range body.Messages {
			if message.Role == "user" {
				user = message.Content
			}
		}
		content := fpMockAnswer(user)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"` + content + `"}}]}`))
	}))
	defer srv.Close()

	progressCalls := 0
	result, err := RunFingerprint(context.Background(), FingerprintRunOptions{
		Endpoint:       srv.URL + "/v1",
		APIKey:         "test-key",
		Model:          "mock-model",
		Preset:         "quick",
		SamplesPerCell: 12,
		Concurrency:    4,
		Timeout:        5 * time.Second,
		OnProgress:     func(done, total, errors int) { progressCalls++ },
	})
	if err != nil {
		t.Fatalf("RunFingerprint 失败: %v", err)
	}
	if !sawThinkingDisabled {
		t.Error("请求体未带 thinking.type=disabled（适配器探测没选 thinking-disabled）")
	}
	if result.Adapter != "thinking-disabled" {
		t.Errorf("Adapter = %q（期望 thinking-disabled）", result.Adapter)
	}
	quickCells := FingerprintPresetCells("quick")
	if len(result.Data.Cells) != len(quickCells) {
		t.Fatalf("格数 = %d（期望 %d）", len(result.Data.Cells), len(quickCells))
	}
	for _, cellID := range quickCells {
		dist, ok := result.Data.Cells[cellID]
		if !ok {
			t.Errorf("缺格 %s", cellID)
			continue
		}
		if dist.ValidCount != 12 || dist.ErrorCount != 0 {
			t.Errorf("格 %s valid=%d error=%d（期望 12 / 0）", cellID, dist.ValidCount, dist.ErrorCount)
		}
	}
	if got := result.Data.Cells["random-number-1-100:en"].Counts["42"]; got != 12 {
		t.Errorf("random-number-1-100:en 的 42 计数 = %d（期望 12）", got)
	}
	if result.Data.SplitHalfJSD == nil {
		t.Error("SplitHalfJSD 为 nil（12 个样本应可分半）")
	} else if *result.Data.SplitHalfJSD != 0 {
		t.Errorf("SplitHalfJSD = %v（期望 0——mock 答案恒定）", *result.Data.SplitHalfJSD)
	}
	if progressCalls != len(quickCells)*12 {
		t.Errorf("进度回调次数 = %d（期望 %d）", progressCalls, len(quickCells)*12)
	}
}

// TestRunFingerprintAuthError 401 立即中止，错误带状态码。
func TestRunFingerprintAuthError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	_, err := RunFingerprint(context.Background(), FingerprintRunOptions{
		Endpoint:       srv.URL + "/v1",
		APIKey:         "bad-key",
		Model:          "mock-model",
		Preset:         "quick",
		SamplesPerCell: 2,
		Timeout:        5 * time.Second,
	})
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("期望 401 错误，实得: %v", err)
	}
}

// TestBundledFingerprintRefs 内置参照 172 个模型（dreamor/llm-fingerprint 快照）、每模型都有 cells。
func TestBundledFingerprintRefs(t *testing.T) {
	refs, err := BundledFingerprintRefs()
	if err != nil {
		t.Fatalf("内置参照加载失败: %v", err)
	}
	if len(refs) != 172 {
		t.Fatalf("内置参照数 = %d（期望 172）", len(refs))
	}
	found := false
	for _, ref := range refs {
		if ref.Source != "bundled" {
			t.Errorf("ref %s source = %q", ref.Name, ref.Source)
		}
		if len(ref.Cells) == 0 {
			t.Errorf("ref %s 无 cells", ref.Name)
		}
		if ref.Name == "openai/gpt-4o" {
			found = true
			if ref.Cells["random-number-1-100:en"].Counts["42"] == 0 {
				t.Errorf("gpt-4o 的 42 计数应为正: %+v", ref.Cells["random-number-1-100:en"])
			}
		}
	}
	if !found {
		t.Error("内置参照缺 openai/gpt-4o")
	}
}

// TestFingerprintPresetList 三档预设与格数。
func TestFingerprintPresetList(t *testing.T) {
	presets := FingerprintPresets()
	if len(presets) != 3 {
		t.Fatalf("预设数 = %d（期望 3）", len(presets))
	}
	if presets[0].ID != "quick" || presets[0].Total != 60 {
		t.Errorf("quick 预设 = %+v", presets[0])
	}
	if got := len(FingerprintPresetCells("strict")); got != 16 {
		t.Errorf("strict 格数 = %d（期望 16）", got)
	}
	if FingerprintPresetCells("no-such") != nil {
		t.Error("未知预设应返回 nil")
	}
}
