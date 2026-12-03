package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// newWerewolfTestService 用 httptest 起假本体——endpoint 指向测试服务器。
func newWerewolfTestService(t *testing.T, handler http.HandlerFunc) *werewolfService {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	svc := newWerewolfService()
	svc.endpoint = server.URL
	return svc
}

// TestWerewolfStateAndWhoAmI 牌面 / 身份——凭证头透传 + 200 直通响应体。
func TestWerewolfStateAndWhoAmI(t *testing.T) {
	var sawKey string
	svc := newWerewolfTestService(t, func(w http.ResponseWriter, r *http.Request) {
		sawKey = r.Header.Get("X-Werewolf-Key")
		w.Write([]byte(`{"phase":"night","seat":"甲"}`))
	})
	got := svc.State(`{"catId":"majordomo"}`)
	if got != `{"phase":"night","seat":"甲"}` {
		t.Fatalf("State 应直通响应体: %q", got)
	}
	if sawKey != "majordomo" {
		t.Fatalf("凭证头应为调用者 catId: %q", sawKey)
	}
}

// TestWerewolfNoCaller 缺 catId / 未知参数——具名错误。
func TestWerewolfNoCaller(t *testing.T) {
	svc := newWerewolfService()
	if got := svc.State(`{}`); got != "ERR|WW_NO_CALLER|调用者身份缺失（宿主未注入 catId）" {
		t.Fatalf("缺 catId 文案不符: %q", got)
	}
	if got := svc.WhoAmI(`{"foo":1}`); got != "ERR|BAD_ARGS|未知参数: foo（本工具零业务参数）" {
		t.Fatalf("未知参数文案不符: %q", got)
	}
}

// TestWerewolfEvents events 增量——after 透传 + 负值归零。
func TestWerewolfEvents(t *testing.T) {
	var gotQuery string
	svc := newWerewolfTestService(t, func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query().Get("after")
		w.Write([]byte(`[]`))
	})
	if got := svc.Events(`{"catId":"c1","after":7}`); got != `[]` {
		t.Fatalf("Events 应直通: %q", got)
	}
	if gotQuery != "7" {
		t.Fatalf("after 未透传: %q", gotQuery)
	}
	svc.Events(`{"catId":"c1","after":-3}`)
	if gotQuery != "0" {
		t.Fatalf("负 after 应归零: %q", gotQuery)
	}
}

// TestWerewolfErrorShape 错误体整形——错误码直通 + state 回显。
func TestWerewolfErrorShape(t *testing.T) {
	svc := newWerewolfTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		w.Write([]byte(`{"code":"PHASE_DENIED","message":"现在不是你的回合","state":{"phase":"day"}}`))
	})
	got := svc.Act(`{"catId":"c1","action":"speak","text":"大家好"}`)
	if !strings.HasPrefix(got, "ERR|WW_PHASE_DENIED|现在不是你的回合") {
		t.Fatalf("错误码未直通: %q", got)
	}
	if !strings.Contains(got, "当前牌面：{\"phase\":\"day\"}") {
		t.Fatalf("state 回显缺失: %q", got)
	}
}

// TestWerewolfEmptyOk 200 空体——WW_EMPTY（不伪装成功）。
func TestWerewolfEmptyOk(t *testing.T) {
	svc := newWerewolfTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	if got := svc.WhoAmI(`{"catId":"c1"}`); got != "ERR|WW_EMPTY|本体返回空响应（HTTP 200 但响应体为空）" {
		t.Fatalf("空体文案不符: %q", got)
	}
}

// TestWerewolfUnreachable 不可达——WW_UNREACHABLE。
func TestWerewolfUnreachable(t *testing.T) {
	svc := newWerewolfService()
	svc.endpoint = "http://127.0.0.1:1"
	if got := svc.State(`{"catId":"c1"}`); !strings.HasPrefix(got, "ERR|WW_UNREACHABLE|") {
		t.Fatalf("不可达文案不符: %q", got)
	}
}

// TestWerewolfActValidation Act 参数面——缺 action / 枚举非法 / target text 组装。
func TestWerewolfActValidation(t *testing.T) {
	var body string
	svc := newWerewolfTestService(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
		body = string(raw)
		w.Write([]byte(`{"ok":true}`))
	})
	if got := svc.Act(`{"catId":"c1"}`); got != "ERR|WW_BAD_ARGS|action 为空" {
		t.Fatalf("缺 action 文案不符: %q", got)
	}
	if got := svc.Act(`{"catId":"c1","action":"dance"}`); !strings.HasPrefix(got, "ERR|BAD_ARGS|action 枚举非法") {
		t.Fatalf("枚举文案不符: %q", got)
	}
	if got := svc.Act(`{"catId":"c1","action":"vote","target":"又又"}`); got != `{"ok":true}` {
		t.Fatalf("Act 应直通: %q", got)
	}
	if !strings.Contains(body, `"action":"vote"`) || !strings.Contains(body, `"target":"又又"`) || strings.Contains(body, `"text"`) {
		t.Fatalf("请求体组装不符: %s", body)
	}
}
