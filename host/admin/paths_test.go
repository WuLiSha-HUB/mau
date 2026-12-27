package admin

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPathsRevealFlow 路径定位端点（A459）——根内文件 200 / 根外 403 / 不存在 404 / 缺参 400 / 平台失败 501。
func TestPathsRevealFlow(t *testing.T) {
	deps, root := newTestDeps(t)
	var revealed []string
	deps.RevealPath = func(path string) error {
		revealed = append(revealed, path)
		return nil
	}
	target := filepath.Join(root, "pic.png")
	if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"path": "workspace:pic.png"})
	rec := do(t, deps, http.MethodPost, "/api/v1/paths/reveal", string(body))
	if rec.Code != 200 {
		t.Fatalf("根内文件应 200: %d %s", rec.Code, rec.Body.String())
	}
	if len(revealed) != 1 || revealed[0] != target {
		t.Fatalf("定位路径不符: %v", revealed)
	}
	// 根外
	outside := filepath.Join(t.TempDir(), "x.txt")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	body, _ = json.Marshal(map[string]string{"path": outside})
	rec = do(t, deps, http.MethodPost, "/api/v1/paths/reveal", string(body))
	if rec.Code != 403 || !strings.Contains(rec.Body.String(), "OUT_OF_ROOT") {
		t.Fatalf("根外应 403 OUT_OF_ROOT: %d %s", rec.Code, rec.Body.String())
	}
	// 不存在
	rec = do(t, deps, http.MethodPost, "/api/v1/paths/reveal", `{"path":"workspace:nope.png"}`)
	if rec.Code != 404 || !strings.Contains(rec.Body.String(), "NOT_FOUND") {
		t.Fatalf("不存在应 404: %d %s", rec.Code, rec.Body.String())
	}
	// 缺参
	rec = do(t, deps, http.MethodPost, "/api/v1/paths/reveal", `{}`)
	if rec.Code != 400 {
		t.Fatalf("缺参应 400: %d", rec.Code)
	}
	// 平台不支持 / 定位失败
	deps.RevealPath = func(path string) error { return os.ErrInvalid }
	rec = do(t, deps, http.MethodPost, "/api/v1/paths/reveal", `{"path":"workspace:pic.png"}`)
	if rec.Code != 501 {
		t.Fatalf("定位失败应 501: %d", rec.Code)
	}
}
