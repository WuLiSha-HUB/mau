package llm

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"cathome5/host/config"
	"cathome5/host/session"
)

// newTestClient 建立指向测试服务器的客户端（端点经环境变量注入）。
func newTestClient(t *testing.T, server *httptest.Server) *Client {
	t.Helper()
	t.Setenv("MAU_LLM_BASE_URL", server.URL+"/v1")
	t.Setenv("MAU_LLM_API_KEY", "sk-test")
	client := &Client{Settings: func(string) string { return "" }, HTTP: server.Client()}
	return client
}

// collectClient 跑一次流并收集事件。
func collectClient(client *Client) []Event {
	var events []Event
	client.Stream(context.Background(), []session.Message{{Role: session.RoleUser, Content: "hi"}}, nil, "cat", func(ev Event) {
		events = append(events, ev)
	})
	return events
}

// TestClient_Success 成功流——请求头与流翻译。
func TestClient_Success(t *testing.T) {
	var gotAuth, gotSession, gotAccept string
	var gotBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotSession = r.Header.Get("x-opencode-session")
		gotAccept = r.Header.Get("Accept")
		builder := &strings.Builder{}
		buf := make([]byte, 4096)
		for {
			n, err := r.Body.Read(buf)
			builder.Write(buf[:n])
			if err != nil {
				break
			}
		}
		gotBody = builder.String()
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()
	client := newTestClient(t, server)
	events := collectClient(client)
	if got := kinds(events); got != "text,done" {
		t.Fatalf("事件序列: %s", got)
	}
	if gotAuth != "Bearer sk-test" {
		t.Fatalf("Authorization 头: %s", gotAuth)
	}
	if gotSession != "cat-home4-cat" {
		t.Fatalf("x-opencode-session 头: %s", gotSession)
	}
	if gotAccept != "text/event-stream" {
		t.Fatalf("Accept 头: %s", gotAccept)
	}
	if !strings.Contains(gotBody, `"stream":true`) || !strings.Contains(gotBody, `"stream_options":{"include_usage":true}`) {
		t.Fatalf("请求体缺少流式参数: %s", gotBody)
	}
}

// TestClient_HTTP400NoRetry 4xx 不重试——单次请求 + 具名错误。
func TestClient_HTTP400NoRetry(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"error":{"type":"invalid_request_error","message":"bad"}}`))
	}))
	defer server.Close()
	client := newTestClient(t, server)
	events := collectClient(client)
	if atomic.LoadInt32(&calls) != 1 {
		t.Fatalf("4xx 不应重试，实际请求 %d 次", calls)
	}
	if kinds(events) != "error" || events[0].Text != "ERR|invalid_request_error|bad" {
		t.Fatalf("错误事件: %+v", events)
	}
}

// TestClient_HTTP400ErrorBodyFullyReadable 4xx 错误体必须在取消请求上下文之前读完。
//
// 回归（2026-12-20 G44 真链路）：曾先 attemptCancel() 再 io.ReadAll(response.Body)——大请求体
// （365 KB 级）时 400 响应体读回 "context canceled"，报错正文（prompt is too long: N tokens > M maximum）
// 丢失 → G44 学端点上限失效。本例让服务端分两段写响应体（写一半 flush + 间隔），复现「非一次性缓冲」。
func TestClient_HTTP400ErrorBodyFullyReadable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"error":{"type":"invalid_request_error","message":"prompt is too long: `))
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		time.Sleep(30 * time.Millisecond)
		_, _ = w.Write([]byte(`12345 tokens > 500 maximum"}}`))
	}))
	defer server.Close()
	client := newTestClient(t, server)
	events := collectClient(client)
	if len(events) != 1 || events[0].Kind != EventError {
		t.Fatalf("应只有一个错误事件: %+v", events)
	}
	if !strings.Contains(events[0].Text, "tokens > 500 maximum") {
		t.Fatalf("400 错误体正文丢失: %s", events[0].Text)
	}
}

// TestClient_HTTP500Retries 5xx 重试至上限——3 次重试 + 最终错误。
func TestClient_HTTP500Retries(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(500)
		_, _ = w.Write([]byte(`oops`))
	}))
	defer server.Close()
	client := newTestClient(t, server)
	events := collectClient(client)
	if atomic.LoadInt32(&calls) != 4 {
		t.Fatalf("5xx 应重试 3 次（共 4 次），实际 %d 次", calls)
	}
	sequence := kinds(events)
	want := "retrying,retryresume,retrying,retryresume,retrying,retryresume,error"
	if sequence != want {
		t.Fatalf("重试事件序列: %s", sequence)
	}
	if !strings.HasPrefix(events[len(events)-1].Text, "ERR|HTTP_500") {
		t.Fatalf("最终错误文本: %s", events[len(events)-1].Text)
	}
}

// TestClient_LargeTextBodyNotRejected 纯文本请求体超 3 MB 仍照发（2026-11-18 口径修正）：
// 3 MB 只约束图片预算，不再本地拒发纯文本；本例构造 ~3.1 MB 文本，断言无 CONTEXT_TOO_LARGE 事件且服务端收到请求。
func TestClient_LargeTextBodyNotRejected(t *testing.T) {
	var gotBytes int64
	var gotErr error
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotBytes, gotErr = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()
	client := newTestClient(t, server)
	big := strings.Repeat("x", 3150614) // 用户实测触发值：3150614 字节超 3 MB 4886 字节
	var events []Event
	client.Stream(context.Background(), []session.Message{{Role: session.RoleUser, Content: big}}, nil, "cat", func(ev Event) {
		events = append(events, ev)
	})
	// 断言 1：不再产生 CONTEXT_TOO_LARGE 本地错误
	for _, ev := range events {
		if ev.Kind == EventError && strings.Contains(ev.Text, "CONTEXT_TOO_LARGE") {
			t.Fatalf("纯文本 3 MB+ 不应本地拒发: %s", ev.Text)
		}
	}
	// 断言 2：服务端确实收到请求体（不是本地拦下）
	if gotErr != nil || gotBytes == 0 {
		t.Fatalf("服务端未收到请求: bytes=%d err=%v", gotBytes, gotErr)
	}
}

// TestClient_MaxTokensUnbounded 输出上限不设本地硬上界（改判 2026-11-18）：
// 填多大就传多大，131072 只是空值兜底默认，不是天花板。
func TestClient_MaxTokensUnbounded(t *testing.T) {
	t.Setenv("MAU_LLM_MAX_TOKENS", "")
	cases := []struct {
		name string
		set  string
		want int
	}{
		{"超大值原样透传", "999999", 999999},
		{"默认值可用", "131072", 131072},
		{"小于默认值可用", "100", 100},
		{"非数字回落默认", "abc", defaultMaxTokens},
		{"负数回落默认", "-1", defaultMaxTokens},
		{"零回落默认", "0", defaultMaxTokens},
	}
	for _, testCase := range cases {
		c := &Client{Settings: func(string) string { return testCase.set }}
		if got := c.maxTokens(); got != testCase.want {
			t.Fatalf("%s：maxTokens = %d，期望 %d", testCase.name, got, testCase.want)
		}
	}
}

// TestClient_MaxTokensEndpointOverride 端点级单次输出上限——端点池 MaxOutputToken 优先于全局 llm.max_tokens；
// 端点未设置（0）回落全局；全局非法回落默认。
func TestClient_MaxTokensEndpointOverride(t *testing.T) {
	dir := t.TempDir()
	store := config.LoadLlmAPIStore(filepath.Join(dir, "llm-api.json"), filepath.Join(dir, "secrets", "llm-api.cfg"))
	cfg := config.LlmAPIConfig{SchemaVersion: 1, APIConfigID: "11111111-1111-1111-1111-111111111111", DisplayName: "甲", APIType: "deepseek", Endpoint: "https://a.example.com/v1", DefaultModel: "m1", MaxOutputToken: 4096}
	if err := store.Save(cfg, ""); err != nil {
		t.Fatalf("保存端点失败: %v", err)
	}
	pool := NewPoolFromStore(store)
	c := &Client{Pool: pool, Settings: func(string) string { return "999999" }}
	if got := c.maxTokens(); got != 4096 {
		t.Fatalf("端点 MaxOutputToken 应优先: got %d, want 4096", got)
	}
	cfg.MaxOutputToken = 0
	if err := store.Save(cfg, ""); err != nil {
		t.Fatalf("保存端点失败: %v", err)
	}
	if got := c.maxTokens(); got != 999999 {
		t.Fatalf("端点未设置应回落全局 llm.max_tokens: got %d, want 999999", got)
	}
	c2 := &Client{Pool: pool, Settings: func(string) string { return "abc" }}
	if got := c2.maxTokens(); got != defaultMaxTokens {
		t.Fatalf("全局非法应回落默认: got %d, want %d", got, defaultMaxTokens)
	}
}

// TestClient_ImagePromptTooLongDowngrade 带图请求 400 prompt_too_long → 摘图重发一次（图片通道自动回避②）。
//
// 判例（2026-12-24 上工-15）：视觉模型上下文上限 100000，带图请求撞 400 后 session 学了 limit
// → 整条会话（无图 182859 也能过）被前置检查永久拒死。降级 = 摘图重发、不学 limit。
func TestClient_ImagePromptTooLongDowngrade(t *testing.T) {
	dir := t.TempDir()
	path := writeSizedPNG(t, dir, "a.png", 20, 20)
	var calls int32
	var secondBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		builder := &strings.Builder{}
		buf := make([]byte, 4096)
		for {
			n, err := r.Body.Read(buf)
			builder.Write(buf[:n])
			if err != nil {
				break
			}
		}
		body := builder.String()
		if atomic.AddInt32(&calls, 1) == 1 {
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"error":{"type":"invalid_request_error","message":"upstream prompt_too_long (http 400): prompt is too long: 100001 tokens > 100000 maximum（code 11115）"}}`))
			return
		}
		secondBody = body
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()
	defer ImageChannelState.Reset()
	client := newTestClient(t, server)
	messages := []session.Message{{Role: session.RoleUser, Content: "看图", ImagesJSON: "[" + session.JSONString(path) + "]"}}
	var events []Event
	client.Stream(context.Background(), messages, nil, "cat", func(ev Event) {
		events = append(events, ev)
	})
	if atomic.LoadInt32(&calls) != 2 {
		t.Fatalf("带图 400 应摘图重发一次（共 2 次请求），实际 %d 次", calls)
	}
	if strings.Contains(secondBody, `"type":"image_url"`) {
		t.Fatalf("重发请求不应再带图")
	}
	if got := kinds(events); got != "text,done" {
		t.Fatalf("摘图重发应成功: %s", got)
	}
}

// TestClient_RunModeOverridesEndpointModelEffort 运行模式优先级——端点 / 模型 / 思考三件都来自模式。
//
// 判据：① 请求打到模式端点（而非默认端点）· ② 请求体 model = 模式模型 · ③ reasoning_effort = 模式思考；
// ④ Provider 返回 Active=false 时回落默认端点 / 模型 / 设置思考；⑤ 模式端点未解析到时端点回落、模型 / 思考仍用模式。
func TestClient_RunModeOverridesEndpointModelEffort(t *testing.T) {
	dir := t.TempDir()
	store := config.LoadLlmAPIStore(filepath.Join(dir, "llm-api.json"), filepath.Join(dir, "llm-api.cfg"))
	defaultID := "11111111-1111-1111-1111-111111111111"
	otherID := "22222222-2222-2222-2222-222222222222"
	var gotPath, gotBody, gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		builder := &strings.Builder{}
		buf := make([]byte, 4096)
		for {
			n, err := r.Body.Read(buf)
			builder.Write(buf[:n])
			if err != nil {
				break
			}
		}
		gotBody = builder.String()
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()
	if err := store.Save(config.LlmAPIConfig{SchemaVersion: 1, APIConfigID: defaultID, DisplayName: "默认站", APIType: "openai", Endpoint: server.URL + "/default/v1", DefaultModel: "m-default"}, "sk-default"); err != nil {
		t.Fatalf("默认端点写入失败：%v", err)
	}
	if err := store.Save(config.LlmAPIConfig{SchemaVersion: 1, APIConfigID: otherID, DisplayName: "模式站", APIType: "openai", Endpoint: server.URL + "/mode/v1", DefaultModel: "m-endpoint"}, "sk-mode"); err != nil {
		t.Fatalf("模式端点写入失败：%v", err)
	}
	client := &Client{
		Pool: NewPoolFromStore(store),
		Settings: func(key string) string {
			if key == "llm.reasoning_effort" {
				return "max" // 已退役：即使在配置里存在也应被忽略
			}
			return ""
		},
		HTTP: server.Client(),
	}
	runOnce := func() {
		client.Stream(context.Background(), []session.Message{{Role: session.RoleUser, Content: "hi"}}, nil, "cat", func(Event) {})
	}

	// 无模式——默认端点 + 端点默认模型 + 默认思考 high（全局 llm.reasoning_effort 已退役：max 被忽略）
	runOnce()
	if gotPath != "/default/v1/chat/completions" || !strings.Contains(gotBody, `"model":"m-default"`) || !strings.Contains(gotBody, `"reasoning_effort":"high"`) {
		t.Fatalf("无模式回落不符：path=%s body=%s", gotPath, gotBody)
	}

	// 运行模式生效——模式端点 + 模式模型 + 模式思考
	client.RunModeProvider = func() RunMode {
		return RunMode{Active: true, EndpointID: otherID, Model: "m-mode", Thinking: "max"}
	}
	runOnce()
	if gotPath != "/mode/v1/chat/completions" {
		t.Fatalf("运行模式端点未生效：path=%s", gotPath)
	}
	if !strings.Contains(gotBody, `"model":"m-mode"`) || !strings.Contains(gotBody, `"reasoning_effort":"max"`) {
		t.Fatalf("运行模式模型 / 思考未生效：%s", gotBody)
	}
	if gotAuth != "Bearer sk-mode" {
		t.Fatalf("运行模式端点密钥未生效：%s", gotAuth)
	}

	// 模式端点未解析到（EndpointID 空）——端点回落默认，模型 / 思考仍用模式
	client.RunModeProvider = func() RunMode {
		return RunMode{Active: true, Model: "m-mode", Thinking: "low"}
	}
	runOnce()
	if gotPath != "/default/v1/chat/completions" {
		t.Fatalf("模式端点缺失应回落默认端点：path=%s", gotPath)
	}
	if !strings.Contains(gotBody, `"model":"m-mode"`) || !strings.Contains(gotBody, `"reasoning_effort":"low"`) {
		t.Fatalf("模式缺端点时模型 / 思考应仍来自模式：%s", gotBody)
	}
}
