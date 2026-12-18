package fs

import (
	"os"
	"path/filepath"
	"testing"
)

// writeFile 在根内落一个文件（自动建父目录）。
func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestGrepFacts 覆盖命中 / 忽略目录 / 上下文 / 截断自证。
func TestGrepFacts(t *testing.T) {
	svc, root, _ := newService(t)
	writeFile(t, root, "a.txt", "0123456789hello0123456789\nno hit\n")
	writeFile(t, root, "sub/b.txt", "hello\n")
	writeFile(t, root, "node_modules/c.txt", "hello\n")
	writeFile(t, root, "bin/d.txt", "hello\n")

	facts, err := svc.Grep("w:", "hello", "*", 200)
	if err != nil {
		t.Fatalf("Grep 失败: %v", err)
	}
	if facts.HitTotal != 2 {
		t.Fatalf("HitTotal = %d，期望 2", facts.HitTotal)
	}
	if len(facts.Hits) != 2 {
		t.Fatalf("Hits = %d，期望 2", len(facts.Hits))
	}
	if facts.IgnoredDirs != 2 {
		t.Fatalf("IgnoredDirs = %d，期望 2", facts.IgnoredDirs)
	}
	if got := facts.Hits[0].Context; got != "0123456789hello0123456789" {
		t.Fatalf("上下文 = %q", got)
	}
	if facts.Hits[0].Line != 1 || facts.Hits[0].RelativePath != "a.txt" {
		t.Fatalf("首条 = %+v", facts.Hits[0])
	}

	facts, err = svc.Grep("w:", "hello", "*", 1)
	if err != nil {
		t.Fatalf("Grep 失败: %v", err)
	}
	if len(facts.Hits) != 1 || facts.HitTotal != 2 {
		t.Fatalf("截断口径 = Hits %d / HitTotal %d，期望 1 / 2", len(facts.Hits), facts.HitTotal)
	}
}

// TestGrepCJKContext 中文上下文按 rune 切——不切坏 UTF-8。
func TestGrepCJKContext(t *testing.T) {
	svc, root, _ := newService(t)
	content := "一二三四五六七八九十关键词甲乙丙丁戊己庚辛壬癸"
	writeFile(t, root, "zh.txt", content)

	facts, err := svc.Grep("w:", "关键词", "*", 200)
	if err != nil {
		t.Fatalf("Grep 失败: %v", err)
	}
	if len(facts.Hits) != 1 {
		t.Fatalf("Hits = %d，期望 1", len(facts.Hits))
	}
	if got := facts.Hits[0].Context; got != content {
		t.Fatalf("上下文 = %q，期望 %q", got, content)
	}
}

// TestGrepPatternFilter 文件名过滤生效——只扫 *.txt。
func TestGrepPatternFilter(t *testing.T) {
	svc, root, _ := newService(t)
	writeFile(t, root, "a.txt", "needle\n")
	writeFile(t, root, "b.md", "needle\n")

	facts, err := svc.Grep("w:", "needle", "*.txt", 200)
	if err != nil {
		t.Fatalf("Grep 失败: %v", err)
	}
	if facts.HitTotal != 1 || len(facts.Hits) != 1 || facts.Hits[0].RelativePath != "a.txt" {
		t.Fatalf("过滤结果 = %+v", facts)
	}
}

// TestGrepBadParams 参数面拒绝——空关键词 / limit 越界。
func TestGrepBadParams(t *testing.T) {
	svc, _, _ := newService(t)
	if _, err := svc.Grep("w:", "", "*", 200); err == nil {
		t.Fatal("空关键词应报错")
	}
	if _, err := svc.Grep("w:", "x", "*", 0); err == nil {
		t.Fatal("limit=0 应报错")
	}
}

// TestGrepJobProgress 进度登记——扫完可查 total / scanned / hits / finished（超时回执的「扫到哪了」）。
func TestGrepJobProgress(t *testing.T) {
	svc, root, _ := newService(t)
	writeFile(t, root, "a.txt", "needle\n")
	writeFile(t, root, "sub/b.txt", "needle\nneedle\n")
	key := "job-progress"
	job := BeginGrepJob(key, "w:", "needle")
	facts, err := svc.GrepWithJob(job, "w:", "needle", "*", 200)
	if err != nil {
		t.Fatalf("GrepWithJob 失败: %v", err)
	}
	if facts.HitTotal != 3 {
		t.Fatalf("HitTotal = %d，期望 3", facts.HitTotal)
	}
	p, ok := GrepProgressOf(key)
	if !ok {
		t.Fatal("进度未登记")
	}
	if p.Total != 2 || p.Scanned != 2 || p.Hits != 3 || !p.Finished || p.Aborted {
		t.Fatalf("进度不符: %+v", p)
	}
	if got := p.Summary(); got != "已扫描 2/2 个文件（当前 sub"+string(os.PathSeparator)+"b.txt），已命中 3 条" {
		t.Fatalf("摘要 = %q", got)
	}
}

// TestGrepJobAbort 超时中止——已下发中止时扫描立即返回 ErrGrepAborted（带中止摘要）。
func TestGrepJobAbort(t *testing.T) {
	svc, root, _ := newService(t)
	writeFile(t, root, "a.txt", "needle\n")
	writeFile(t, root, "b.txt", "needle\n")
	key := "job-abort"
	job := BeginGrepJob(key, "w:", "needle")
	if !AbortGrep(key) {
		t.Fatal("AbortGrep 未命中登记")
	}
	facts, err := svc.GrepWithJob(job, "w:", "needle", "*", 200)
	if err != ErrGrepAborted {
		t.Fatalf("err = %v，期望 ErrGrepAborted", err)
	}
	if len(facts.Hits) != 0 || facts.HitTotal != 0 {
		t.Fatalf("中止后不应有命中: %+v", facts)
	}
	p, ok := GrepProgressOf(key)
	if !ok || !p.Aborted || !p.Finished {
		t.Fatalf("进度未标中止/结束: %+v", p)
	}
	if got := p.Summary(); got != "已扫描 0/2 个文件，已命中 0 条——已按超时中止" {
		t.Fatalf("摘要 = %q", got)
	}
	if AbortGrep("不存在的键") {
		t.Fatal("未登记的键 AbortGrep 应返回 false")
	}
}
