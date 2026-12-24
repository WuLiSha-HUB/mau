package llm

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// withIdleGuard 缩短流内静默监控阈值（测试用）——t.Cleanup 自动恢复。
func withIdleGuard(t *testing.T, window, probe time.Duration) {
	t.Helper()
	oldWindow, oldProbe := streamIdleWindow, streamIdleProbe
	streamIdleWindow, streamIdleProbe = window, probe
	t.Cleanup(func() {
		streamIdleWindow, streamIdleProbe = oldWindow, oldProbe
	})
}

// newDefaultStreamClient 走默认流式客户端（HTTP == nil → streamTransport）。
func newDefaultStreamClient(t *testing.T, server *httptest.Server) *Client {
	t.Helper()
	t.Setenv("MAU_LLM_BASE_URL", server.URL+"/v1")
	t.Setenv("MAU_LLM_API_KEY", "sk-test")
	return &Client{Settings: func(string) string { return "" }}
}

// TestHTTPClientNoTotalTimeout 默认流式客户端不设总时长上限——
// Go 的 http.Client.Timeout 涵盖读响应体，60 秒会掐断长输出（2026-12-17 判例）。
func TestHTTPClientNoTotalTimeout(t *testing.T) {
	client := &Client{}
	hc := client.httpClient()
	if hc.Timeout != 0 {
		t.Fatalf("流式客户端不应设总时长 Timeout，实际 %s", hc.Timeout)
	}
	tr, ok := hc.Transport.(*http.Transport)
	if !ok || tr.ResponseHeaderTimeout != noReplyTimeout {
		t.Fatalf("默认传输层应带响应头等待 %s", noReplyTimeout)
	}
}

// TestStream_LongRunningOutputNotInterrupted 慢流持续有有效输出——超过静默窗照样完整读完。
func TestStream_LongRunningOutputNotInterrupted(t *testing.T) {
	withIdleGuard(t, 120*time.Millisecond, 40*time.Millisecond)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		for i := 0; i < 8; i++ {
			fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":\"x%d\"}}]}\n\n", i)
			if flusher != nil {
				flusher.Flush()
			}
			time.Sleep(30 * time.Millisecond)
		}
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()
	start := time.Now()
	events := collectClient(newDefaultStreamClient(t, server))
	if got := kinds(events); !strings.Contains(got, "done") || strings.Contains(got, "error") {
		t.Fatalf("持续输出的慢流不应被中断: %s", got)
	}
	if time.Since(start) < 200*time.Millisecond {
		t.Fatalf("慢流测试未跑够时长（%s）", time.Since(start))
	}
}

// TestStream_SilentStreamCancelledAfterProbe 无有效输出——window + probe 后取消（按 STREAM_CLOSED）。
func TestStream_SilentStreamCancelledAfterProbe(t *testing.T) {
	withIdleGuard(t, 80*time.Millisecond, 50*time.Millisecond)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"开头\"}}]}\n\n"))
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer server.Close()
	start := time.Now()
	events := collectClient(newDefaultStreamClient(t, server))
	elapsed := time.Since(start)
	if elapsed > 1500*time.Millisecond {
		t.Fatalf("静默流应在 window+probe 后取消，实际耗时 %s", elapsed)
	}
	found := false
	for _, ev := range events {
		if ev.Kind == EventError && strings.HasPrefix(ev.Text, "ERR|STREAM_CLOSED") {
			found = true
		}
	}
	if !found {
		t.Fatalf("应产出 STREAM_CLOSED 错误: %+v", events)
	}
}

// TestStream_IdleProbeResumes 静默到窗口但在复核窗内恢复输出——不中断，继续读完。
func TestStream_IdleProbeResumes(t *testing.T) {
	withIdleGuard(t, 100*time.Millisecond, 300*time.Millisecond)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"一\"}}]}\n\n"))
		if flusher != nil {
			flusher.Flush()
		}
		time.Sleep(140 * time.Millisecond) // 超过 window（进入复核窗）但没到 window+probe
		for i := 0; i < 5; i++ {
			fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":\"二%d\"}}]}\n\n", i)
			if flusher != nil {
				flusher.Flush()
			}
			time.Sleep(30 * time.Millisecond)
		}
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()
	events := collectClient(newDefaultStreamClient(t, server))
	if got := kinds(events); !strings.Contains(got, "done") || strings.Contains(got, "error") {
		t.Fatalf("复核窗内恢复输出应继续读完: %s", got)
	}
}

// TestStream_ResponseHeaderTimeout 响应头无回应——ERR|TRANSPORT|Timeout（不重试）。
func TestStream_ResponseHeaderTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(250 * time.Millisecond)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()
	t.Setenv("MAU_LLM_BASE_URL", server.URL+"/v1")
	t.Setenv("MAU_LLM_API_KEY", "sk-test")
	client := &Client{
		Settings: func(string) string { return "" },
		HTTP:     &http.Client{Transport: &http.Transport{ResponseHeaderTimeout: 40 * time.Millisecond}},
	}
	events := collectClient(client)
	if len(events) == 0 {
		t.Fatal("无事件")
	}
	last := events[len(events)-1]
	if last.Kind != EventError || !strings.HasPrefix(last.Text, "ERR|TRANSPORT|Timeout") {
		t.Fatalf("响应头超时错误文本不符: %+v", last)
	}
	if !strings.Contains(last.Text, "请求发出后 60 秒无回应") {
		t.Fatalf("超时文案应保持「请求发出后 60 秒无回应」: %s", last.Text)
	}
}

// TestStream_ToolCallsArgumentsDeltaKeepsAlive 工具决策流 arguments 增量算有效输出——
// 长 arguments 流（每帧只发 tool_calls 增量、无 text / reasoning）不应被静默监控取消。
// 判例 2026-12-24：上工-11 每 attempt 750 KB / 60 s 的 tool_calls arguments 流被判「静默」→ 无限续传。
func TestStream_ToolCallsArgumentsDeltaKeepsAlive(t *testing.T) {
	withIdleGuard(t, 80*time.Millisecond, 50*time.Millisecond)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		// 20 帧 × 20 ms = 400 ms（> window + probe = 130 ms）——只发 tool_calls arguments 增量
		for i := 0; i < 20; i++ {
			fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"c1\",\"function\":{\"name\":\"text-write\",\"arguments\":\"x%02d\"}}]}}]}\n\n", i)
			if flusher != nil {
				flusher.Flush()
			}
			time.Sleep(20 * time.Millisecond)
		}
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()
	events := collectClient(newDefaultStreamClient(t, server))
	if got := kinds(events); strings.Contains(got, "error") || !strings.Contains(got, "done") {
		t.Fatalf("tool_calls arguments 流不应被静默取消: %s", got)
	}
	deltaCount := 0
	for _, ev := range events {
		if ev.Kind == EventToolCallsDelta {
			deltaCount++
		}
	}
	if deltaCount != 20 {
		t.Fatalf("每帧 tool_calls 增量应各产一条 toolcallsdelta，实际 %d", deltaCount)
	}
}

// TestIsEffectiveOutput_ToolCallsDelta 有效输出判据覆盖工具决策流增量。
func TestIsEffectiveOutput_ToolCallsDelta(t *testing.T) {
	if !isEffectiveOutput(Event{Kind: EventToolCallsDelta}) {
		t.Fatal("EventToolCallsDelta 应算有效输出（否则长 arguments 流期间 60+5 秒被取消）")
	}
	if isEffectiveOutput(Event{Kind: EventError}) {
		t.Fatal("EventError 不应算有效输出")
	}
}
