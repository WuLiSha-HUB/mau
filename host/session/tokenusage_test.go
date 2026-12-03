package session

// Token 用量流水单测（A388）——落盘契约 / 差分收口 / 负增量出声 / 真实轮链路。

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestAppendTokenUsage 落盘契约——一行一条 / 文件名按本地日期 / miss 夹 0 / 全零不落行 / 空目录不落。
func TestAppendTokenUsage(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tokennumber", "cat")
	ts := time.Date(2026, 12, 3, 18, 0, 0, 0, time.Local).UnixMilli()
	if fail := AppendTokenUsage(dir, 2, 3, 1000, 200, 300, ts); fail != "" {
		t.Fatalf("落盘失败: %s", fail)
	}
	path := filepath.Join(dir, "20261203.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("流水文件缺失: %v", err)
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("应恰一行: %q", string(data))
	}
	want := `{"ts":` + strconv.FormatInt(ts, 10) + `,"round":2,"req":3,"prompt":1000,"completion":200,"cacheHit":300,"miss":700}`
	if lines[0] != want {
		t.Fatalf("行内容不符:\n got %s\nwant %s", lines[0], want)
	}
	// 三项全零不落行（无用量帧）
	if fail := AppendTokenUsage(dir, 0, 4, 0, 0, 0, ts); fail != "" {
		t.Fatalf("全零跳过不应报错: %s", fail)
	}
	if data, _ = os.ReadFile(path); strings.Count(string(data), "\n") != 1 {
		t.Fatalf("全零不应落行: %q", string(data))
	}
	// miss 夹 0（cacheHit 大于 prompt）
	if fail := AppendTokenUsage(dir, 0, 5, 100, 0, 500, ts); fail != "" {
		t.Fatalf("落盘失败: %s", fail)
	}
	data, _ = os.ReadFile(path)
	if !strings.Contains(string(data), `"miss":0`) {
		t.Fatalf("miss 应夹 0: %s", string(data))
	}
	// 空目录 = 不落盘（测试环境同口径）
	if fail := AppendTokenUsage("", 1, 1, 10, 1, 0, ts); fail != "" {
		t.Fatalf("空目录应静默跳过: %s", fail)
	}
}

// TestSessionAppendTokenUsage 差分收口——基线差分落行 / 负增量 L2 出声且跳过。
func TestSessionAppendTokenUsage(t *testing.T) {
	sess, _ := newRoundTestSession(t)
	dir := t.TempDir()
	sess.SetTokenUsageDir(func(key string) string { return filepath.Join(dir, key) })
	r := sess.roundState()
	r.mu.Lock()
	r.usagePrompt = 500
	r.usageCompletion = 60
	r.usageCacheHit = 100
	r.reqBasePrompt = 200
	r.reqBaseCompletion = 10
	r.reqBaseCacheHit = 50
	r.round = 2
	r.requestCount = 4
	r.mu.Unlock()
	sess.appendTokenUsage()
	files, _ := filepath.Glob(filepath.Join(dir, "cat", "*.jsonl"))
	if len(files) != 1 {
		t.Fatalf("差分应落一行（文件数 %d）", len(files))
	}
	data, _ := os.ReadFile(files[0])
	for _, want := range []string{`"round":2`, `"req":4`, `"prompt":300`, `"completion":50`, `"cacheHit":50`, `"miss":250`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("差分行缺 %s: %s", want, string(data))
		}
	}

	// 负增量——基线被轮首复位扰乱：L2 出声后跳过，不静默
	logs := make([]string, 0, 4)
	saved := Logf
	Logf = func(module string, level int, message, category string) {
		logs = append(logs, module+"|"+strconv.Itoa(level)+"|"+category+"|"+message)
	}
	defer func() { Logf = saved }()
	r.mu.Lock()
	r.reqBasePrompt = 600
	r.mu.Unlock()
	sess.appendTokenUsage()
	if len(logs) != 1 || !strings.Contains(logs[0], "|TOKEN|") || !strings.Contains(logs[0], "负") {
		t.Fatalf("负增量应 L2 出声: %v", logs)
	}
	after, _ := os.ReadFile(files[0])
	if strings.Count(string(after), "\n") != strings.Count(string(data), "\n") {
		t.Fatalf("负增量不应落行: %q", string(after))
	}
}

// TestRound_TokenUsageWritten 真实轮链路——fake 流带 usage 帧，轮结束落一行。
func TestRound_TokenUsageWritten(t *testing.T) {
	sess, _ := newRoundTestSession(t)
	dir := t.TempDir()
	sess.SetTokenUsageDir(func(key string) string { return filepath.Join(dir, key) })
	sess.SetStreamer(&fakeStreamer{scripts: [][]StreamEvent{{
		{Kind: StreamText, Text: "你好"},
		{Kind: StreamUsage, Text: `{"prompt":10,"completion":3,"cacheHit":4}`},
		{Kind: StreamDone},
	}}})
	if !sess.PostUser("hi", "user", "", "") {
		t.Fatal("用户消息未受理")
	}
	pumpUntilIdle(t, sess)
	// 落盘在流 goroutine 的 defer 里——轮 Idle 与写盘之间留一点收口窗口
	deadline := time.Now().Add(2 * time.Second)
	var files []string
	for time.Now().Before(deadline) {
		files, _ = filepath.Glob(filepath.Join(dir, "cat", "*.jsonl"))
		if len(files) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(files) != 1 {
		t.Fatalf("用量流水应落一行（文件数 %d）", len(files))
	}
	data, _ := os.ReadFile(files[0])
	for _, want := range []string{`"prompt":10`, `"completion":3`, `"cacheHit":4`, `"req":1`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("用量行缺 %s: %s", want, string(data))
		}
	}
}
