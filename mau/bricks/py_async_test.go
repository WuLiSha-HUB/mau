package bricks

// py 异步任务面 + 书写面转调测试（08 轮：py-run-async / py-run-list / py-run-get + 书写八件）。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cathome5/mau/fs"
)

// TestPyRunAsyncListGet 异步任务生命周期——投递 → 清单 → 拉取出表（一次性）。
func TestPyRunAsyncListGet(t *testing.T) {
	root := t.TempDir()
	script := filepath.Join(root, "a.py")
	if err := os.WriteFile(script, []byte("print(1)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := pyMapConfig{"py.python_path": os.Args[0]}
	svc := NewPyService([]fs.Root{{ID: "ws", Path: root, Writable: true}}, cfg.get, nil, nil)

	// 缺参数 / 未配置解释器（服务层文案）
	if got := svc.RunAsync(`{}`); got != "ERR|PY_BAD_ARGS|缺少参数 script" {
		t.Fatalf("RunAsync 缺 script: %s", got)
	}
	if got := svc.Get(`{}`); got != "ERR|PY_BAD_ARGS|缺少参数 id（任务号；用 py-list 查当前任务）" {
		t.Fatalf("Get 缺 id: %s", got)
	}

	reply := svc.RunAsync(`{"script":"ws:a.py"}`)
	if !strings.HasPrefix(reply, `{"id":"py-1","pid":`) || !strings.Contains(reply, `"state":"running"`) {
		t.Fatalf("RunAsync 回执: %s", reply)
	}
	// 轮询 List 直到完成（替身解释器 = 测试二进制，-u 非法参数即退）
	deadline := time.Now().Add(5 * time.Second)
	var listed string
	for {
		listed = svc.List("")
		if strings.Contains(listed, `"finished":[{"id":"py-1"`) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("任务未在 5s 内完成: %s", listed)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(listed, `"running":[]`) {
		t.Fatalf("running 应为空: %s", listed)
	}
	if !strings.Contains(listed, `"runningLimit":24`) || !strings.Contains(listed, `"finishedCapacity":48`) {
		t.Fatalf("上限字段: %s", listed)
	}
	got := svc.Get(`{"id":"py-1"}`)
	if !strings.Contains(got, `"state":"finished"`) || !strings.Contains(got, `"exit":`) ||
		!strings.Contains(got, `"elapsedMs":`) {
		t.Fatalf("Get 完成回执: %s", got)
	}
	// 一次性出表
	if again := svc.Get(`{"id":"py-1"}`); !strings.HasPrefix(again, "ERR|PY_JOB_NOT_FOUND|") {
		t.Fatalf("出表后再取应报不存在: %s", again)
	}
	if missing := svc.Get(`{"id":"py-404"}`); !strings.HasPrefix(missing, "ERR|PY_JOB_NOT_FOUND|") {
		t.Fatalf("未知任务: %s", missing)
	}

	// 并发上限——24 个未完成在表 → 第 25 个拒绝
	for i := 0; i < pyMaxRunningJobs; i++ {
		svc.jobMu.Lock()
		svc.seq++
		svc.jobs = append(svc.jobs, &pyJob{id: "fake", cwd: "", startedAt: time.Now().UnixMilli()})
		svc.jobMu.Unlock()
	}
	if got := svc.RunAsync(`{"script":"ws:a.py"}`); got != "ERR|PY_TOO_MANY|运行中任务已达上限 24——先等现有任务完成（py-list 查看）" {
		t.Fatalf("并发上限: %s", got)
	}
}

// TestPyWriteBricksInvoke 书写八件——转调 pytools 服务（替身 stdio 宿主回 ok）。
func TestPyWriteBricksInvoke(t *testing.T) {
	root := t.TempDir()
	py := NewPyService([]fs.Root{{ID: "ws", Path: root, Writable: true}}, pyMapConfig{}.get, nil, nil)
	py.mu.Lock()
	py.servers["pytools"] = pyTestHost("")
	py.mu.Unlock()
	svc := &fs.Service{Roots: []fs.Root{{ID: "ws", Path: root, Writable: true}}}

	cases := []struct {
		name string
		call func() (string, bool)
	}{
		{"py-info", func() (string, bool) { return PyInfo(svc, py, `{}`) }},
		{"py-check", func() (string, bool) { return PyCheck(svc, py, `{"path":"ws:a.py"}`) }},
		{"py-symbols", func() (string, bool) { return PySymbols(svc, py, `{"path":"ws:a.py","kind":"function"}`) }},
		{"py-read", func() (string, bool) { return PyRead(svc, py, `{"file":"ws:a.py","symbol":"f"}`) }},
		{"py-find-ref", func() (string, bool) { return PyFindRef(svc, py, `{"path":"ws:a.py","symbol":"f"}`) }},
		{"py-patch", func() (string, bool) {
			return PyPatch(svc, py, `{"file":"ws:a.py","symbol":"f","body":"def f():\n    pass\n"}`)
		}},
		{"py-docstring", func() (string, bool) { return PyDocstring(svc, py, `{"path":"ws:a.py"}`) }},
		{"py-lint", func() (string, bool) { return PyLint(svc, py, `{"path":"ws:a.py"}`) }},
	}
	for _, c := range cases {
		reply, ok := c.call()
		if !ok || !strings.Contains(reply, `"ok":true`) {
			t.Fatalf("%s 转调: ok=%v reply=%s", c.name, ok, reply)
		}
	}
	// 路径越界——PY_BAD_PATH（C# 文案）
	if got, ok := PyCheck(svc, py, `{"path":"unknownroot:x.py"}`); ok || !strings.HasPrefix(got, "ERR|PY_BAD_PATH|路径解析失败（unknownroot:x.py）: ") {
		t.Fatalf("路径越界: ok=%v %s", ok, got)
	}
}
