package bricks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cathome5/mau/fs"
)

// TestServiceSetRootsLive 执行服务根表热更新——新根立即生效、旧根失效（Py / Go / Git 抽验）。
func TestServiceSetRootsLive(t *testing.T) {
	base := t.TempDir()
	rootA := filepath.Join(base, "a")
	rootB := filepath.Join(base, "b")
	if err := os.MkdirAll(filepath.Join(rootA, "tools"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(rootB, "tools"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootB, "s.py"), []byte("print(1)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootB, "go.mod"), []byte("module x\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// PyService：SetRoots 后新根脚本可解析 + 默认扫描目录跟随 mau 根
	py := NewPyService([]fs.Root{{ID: "mau", Path: rootA, Writable: true}}, func(string) string { return "" }, nil, nil)
	if _, msg := py.resolveRunScript(filepath.Join(rootB, "s.py")); !strings.Contains(msg, "PY_OUT_OF_ROOT") {
		t.Fatalf("未加入前应判越界: %q", msg)
	}
	py.SetRoots([]fs.Root{{ID: "mau", Path: rootB, Writable: true}})
	if _, msg := py.resolveRunScript(filepath.Join(rootB, "s.py")); msg != "" {
		t.Fatalf("热更新后脚本应可解析: %q", msg)
	}

	// GoService：SetRoots 后默认工作目录跟随含 go.mod 的可写根
	gs := NewGoService([]fs.Root{{ID: "mau", Path: rootA, Writable: true}}, func(string) string { return "" }, nil)
	if gs.defaultDir() != "" {
		t.Fatalf("rootA 无 go.mod，默认目录应为空: %q", gs.defaultDir())
	}
	gs.SetRoots([]fs.Root{{ID: "mau", Path: rootB, Writable: true}})
	if !strings.EqualFold(gs.defaultDir(), rootB) {
		t.Fatalf("Go 默认工作目录未跟随: %q", gs.defaultDir())
	}

	// GitService：SetRoots 后新根可写、旧根越界
	git := NewGitService([]fs.Root{{ID: "mau", Path: rootA, Writable: true}}, "")
	if _, msg := git.ResolveRepo(rootB, false); !strings.Contains(msg, "GIT_BAD_PATH") {
		t.Fatalf("未加入前应判路径非法: %q", msg)
	}
	git.SetRoots([]fs.Root{{ID: "mau", Path: rootB, Writable: true}})
	if full, msg := git.ResolveRepo(rootB, true); msg != "" || !strings.EqualFold(full, rootB) {
		t.Fatalf("热更新后仓库目录应可解析: full=%q msg=%q", full, msg)
	}
	if _, msg := git.ResolveRepo(rootA, false); !strings.Contains(msg, "GIT_BAD_PATH") {
		t.Fatalf("移除根后应判路径非法: %q", msg)
	}
}
