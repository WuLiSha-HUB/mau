package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMaterializeSessionImages 图片固化——源图复制进会话 images/ 副本，引用改指副本；幂等；URL 原样。
func TestMaterializeSessionImages(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.png")
	content := []byte("fake-png-bytes")
	if err := os.WriteFile(src, content, 0o644); err != nil {
		t.Fatal(err)
	}
	sessionDir := filepath.Join(dir, "sess")
	if err := os.MkdirAll(sessionDir, 0o755); err != nil {
		t.Fatal(err)
	}
	images := buildImagesJSON([]string{src, "https://example.com/a.png"})
	out := MaterializeSessionImages(images, sessionDir)
	if out == images {
		t.Fatalf("应改写本地引用: %s", out)
	}
	entries, err := os.ReadDir(filepath.Join(sessionDir, "images"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("images 目录应有 1 个副本: %v %v", entries, err)
	}
	copied, err := os.ReadFile(filepath.Join(sessionDir, "images", entries[0].Name()))
	if err != nil || string(copied) != string(content) {
		t.Fatalf("副本内容不符: %v", err)
	}
	if !strings.Contains(out, "images") {
		t.Fatalf("引用应指向副本: %s", out)
	}
	if !strings.Contains(out, "https://example.com/a.png") {
		t.Fatalf("URL 应原样保留: %s", out)
	}
	// 幂等——再固化一次不改写（已在缓存目录内）
	if again := MaterializeSessionImages(out, sessionDir); again != out {
		t.Fatalf("幂等失败: %s", again)
	}
	// 源图消失后副本仍在（固化意义）
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(sessionDir, "images", entries[0].Name())); err != nil {
		t.Fatalf("副本应独立存在: %v", err)
	}
	ClearSessionImages(sessionDir)
	if _, err := os.Stat(filepath.Join(sessionDir, "images")); !os.IsNotExist(err) {
		t.Fatalf("Clear 后 images 应删除: %v", err)
	}
}

// TestAppendInjectionMaterializesImages AppendInjection 入口固化——前文消息的图片引用改指副本；
// Rebuild（session.new）清会话 images 缓存。
func TestAppendInjectionMaterializesImages(t *testing.T) {
	dir := withSessionDirs(t)
	s := newTestSessionInSessions(t, dir, "cat-img-cache")
	src := filepath.Join(dir, "pic.png")
	if err := os.WriteFile(src, []byte("img"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.AppendInjection("看图", SysKindSystemAuto, buildImagesJSON([]string{src}), "")
	msgs := s.Context.Messages()
	if len(msgs) == 0 {
		t.Fatal("注入应落前文")
	}
	got := msgs[len(msgs)-1].ImagesJSON
	sessionDir := filepath.Join(dir, "sessions", "cat-img-cache")
	var paths []string
	if err := json.Unmarshal([]byte(got), &paths); err != nil || len(paths) != 1 {
		t.Fatalf("图片引用解析失败: %s", got)
	}
	if !strings.HasPrefix(paths[0], filepath.Join(sessionDir, "images")+string(filepath.Separator)) {
		t.Fatalf("图片引用应改指会话副本目录: %s", paths[0])
	}
	if _, err := os.Stat(filepath.Join(sessionDir, "images")); err != nil {
		t.Fatalf("会话 images 目录应存在: %v", err)
	}
	s.Rebuild(SessionNewOptions{})
	if _, err := os.Stat(filepath.Join(sessionDir, "images")); !os.IsNotExist(err) {
		t.Fatalf("Rebuild 后 images 应清空: %v", err)
	}
}
