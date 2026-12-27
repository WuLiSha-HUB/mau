package bricks

// GoCat 读写面六件测试——go.info / go.list / go.read / go.findRef / go.patch / go.check。
//
// 全部走 Go 标准库 go/parser（不依赖 go 工具链）：go.info 的 go env / go version 段在 fake 工具链下
// 取空串（不阻断），因此单测用临时目录 + 合成 .go 文件即可覆盖语义面。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cathome5/mau/fs"
)

// goReadSample 是合成 Go 源文件——覆盖 func / method / type / const / var / doc 注释 / 引用。
const goReadSample = `package demo

import "fmt"

// Greet says hi.
func Greet(name string) string {
	return fmt.Sprintf("hi %s", name)
}

type Point struct {
	X int
	Y int
}

// Move moves the point.
func (p *Point) Move(dx int) int {
	p.X += dx
	return p.X
}

const Limit = 3

var counter = 0
`

// newGoReadFixture 造一个受控根 + 样品文件——返回 svc 与文件全路径。
func newGoReadFixture(t *testing.T) (*GoService, string, string) {
	t.Helper()
	root := t.TempDir()
	src := filepath.Join(root, "demo.go")
	if err := os.WriteFile(src, []byte(goReadSample), 0o644); err != nil {
		t.Fatalf("写样品文件: %v", err)
	}
	svc := NewGoService([]fs.Root{{ID: "ws", Path: root, Writable: true}}, goMapConfig{}.get, nil)
	return svc, root, src
}

// goReply 解析读写面 JSON 回执。
func goReply(t *testing.T, raw string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("回执不是 JSON: %v —— %s", err, raw)
	}
	return out
}

// TestGoReadBricksNoService 六件薄壳——服务未注入即报 GO_NO_SERVICE。
func TestGoReadBricksNoService(t *testing.T) {
	cases := []struct {
		name string
		fn   func(*GoService, string) (string, bool)
	}{
		{"go.info", GoInfo},
		{"go.list", GoList},
		{"go.read", GoRead},
		{"go.find-ref", GoFindRef},
		{"go.patch", GoPatch},
		{"go.check", GoCheck},
	}
	for _, c := range cases {
		if got, ok := c.fn(nil, "{}"); ok || got != "ERR|GO_NO_SERVICE|宿主未注入 GoService" {
			t.Fatalf("%s 未注入: %s ok=%v", c.name, got, ok)
		}
	}
}

// TestGoReadArgsValidation 参数面零容忍——缺必填 / 未知键 / kind 枚举非法。
func TestGoReadArgsValidation(t *testing.T) {
	svc, _, src := newGoReadFixture(t)
	if got := svc.List("{}"); !strings.HasPrefix(got, "ERR|BAD_ARGS|缺参数 path") {
		t.Fatalf("go-list 缺 path 应拦截: %s", got)
	}
	if got := svc.Info(`{"bogus":1}`); !strings.HasPrefix(got, "ERR|BAD_ARGS|未知参数: bogus") {
		t.Fatalf("go-info 未知键应拦截: %s", got)
	}
	if got := svc.List(`{"path":` + jsonString(src) + `,"kind":"class"}`); !strings.HasPrefix(got, "ERR|BAD_ARGS|kind 非法值: class") {
		t.Fatalf("go-list kind 枚举应拦截: %s", got)
	}
	if got := svc.Patch(`{"file":` + jsonString(src) + `}`); !strings.HasPrefix(got, "ERR|GO_BAD_ARGS|缺少替换参数") {
		t.Fatalf("go-patch 两模式都不给应拦截: %s", got)
	}
	if got := svc.Patch(`{"file":` + jsonString(src) + `,"symbol":"Greet","old":"x"}`); !strings.HasPrefix(got, "ERR|GO_BAD_ARGS|须二选一") {
		t.Fatalf("go-patch 两模式同时给应拦截: %s", got)
	}
	if got := svc.Check(`{"path":"D:\\Windows"}`); !strings.HasPrefix(got, "ERR|GO_OUT_OF_ROOT|") {
		t.Fatalf("越界应报 GO_OUT_OF_ROOT: %s", got)
	}
}

// TestGoList 声明清单——五种声明 + kind 过滤 + count。
func TestGoList(t *testing.T) {
	svc, _, src := newGoReadFixture(t)
	raw := svc.List(`{"path":` + jsonString(src) + `}`)
	out := goReply(t, raw)
	if out["ok"] != true {
		t.Fatalf("go-list 应 ok: %s", raw)
	}
	if int(out["count"].(float64)) != 5 {
		t.Fatalf("go-list 应数 5 条声明（func/method/type/const/var）: %s", raw)
	}
	text, _ := out["text"].(string)
	for _, want := range []string{"func Greet", "method Point.Move", "type Point", "const Limit", "var counter", "package demo"} {
		if !strings.Contains(text, want) {
			t.Fatalf("go-list 缺 %q: %s", want, text)
		}
	}
	rawMethod := svc.List(`{"path":` + jsonString(src) + `,"kind":"method"}`)
	outMethod := goReply(t, rawMethod)
	if int(outMethod["count"].(float64)) != 1 {
		t.Fatalf("kind=method 应只 1 条: %s", rawMethod)
	}
}

// TestGoRead 符号源码——概览 / 带文档注释的符号 / 不存在 / 多处命中。
func TestGoRead(t *testing.T) {
	svc, _, src := newGoReadFixture(t)
	overview := goReply(t, svc.Read(`{"file":`+jsonString(src)+`}`))
	text, _ := overview["text"].(string)
	for _, want := range []string{"package demo", "imports:", `import "fmt"`, "decls:", "func Greet"} {
		if !strings.Contains(text, want) {
			t.Fatalf("go-read 概览缺 %q: %s", want, text)
		}
	}
	symRaw := svc.Read(`{"file":` + jsonString(src) + `,"symbol":"Greet"}`)
	sym := goReply(t, symRaw)
	symText, _ := sym["text"].(string)
	if !strings.Contains(symText, "// Greet says hi.") || !strings.Contains(symText, "func Greet(name string) string {") {
		t.Fatalf("go-read 符号应含文档注释与声明: %s", symText)
	}
	if !strings.Contains(symText, "1: ") && !strings.Contains(symText, ": // Greet") {
		t.Fatalf("go-read 符号应带行号: %s", symText)
	}
	if got := svc.Read(`{"file":` + jsonString(src) + `,"symbol":"Nope"}`); !strings.HasPrefix(got, "ERR|GO_SYMBOL_NOT_FOUND|符号不存在: Nope") {
		t.Fatalf("不存在的符号应报 GO_SYMBOL_NOT_FOUND: %s", got)
	}
	// 方法：Type.Method 形态
	method := goReply(t, svc.Read(`{"file":`+jsonString(src)+`,"symbol":"Point.Move"}`))
	if mt, _ := method["text"].(string); !strings.Contains(mt, "// Move moves the point.") {
		t.Fatalf("go-read Point.Move 应命中方法: %s", method["text"])
	}
}

// TestGoFindRef 引用查找——decl/ref 计数 + 零命中 GO_SYMBOL_NOT_FOUND + file 限定。
func TestGoFindRef(t *testing.T) {
	svc, root, src := newGoReadFixture(t)
	raw := svc.FindRef(`{"dir":` + jsonString(root) + `,"symbol":"Greet"}`)
	out := goReply(t, raw)
	if out["ok"] != true {
		t.Fatalf("go-find-ref 应 ok: %s", raw)
	}
	text, _ := out["text"].(string)
	if !strings.Contains(text, ": decl") {
		t.Fatalf("go-find-ref 应含 decl 命中: %s", text)
	}
	if int(out["count"].(float64)) < 1 {
		t.Fatalf("go-find-ref count 应 ≥1: %s", raw)
	}
	// 函数体内使用 fmt.Sprintf → fmt 引用（跨包 ident）
	refRaw := svc.FindRef(`{"dir":` + jsonString(root) + `,"symbol":"fmt"}`)
	if rt, _ := goReply(t, refRaw)["text"].(string); !strings.Contains(rt, ": ref") && !strings.Contains(rt, ": decl") {
		t.Fatalf("go-find-ref fmt 应命中: %s", refRaw)
	}
	// 零命中 → GO_SYMBOL_NOT_FOUND（A480）
	if got := svc.FindRef(`{"dir":` + jsonString(root) + `,"symbol":"NoSuchSymbol"}`); !strings.HasPrefix(got, "ERR|GO_SYMBOL_NOT_FOUND|") {
		t.Fatalf("零命中应报 GO_SYMBOL_NOT_FOUND: %s", got)
	}
	// file 限定——只扫该文件
	only := goReply(t, svc.FindRef(`{"dir":`+jsonString(root)+`,"symbol":"Point","file":`+jsonString(src)+`}`))
	if ot, _ := only["text"].(string); strings.Contains(ot, "|\n") {
		t.Fatalf("file 限定应只扫该文件: %s", only["text"])
	}
	// 短名取末段（Type.Method → Method）
	if got := svc.FindRef(`{"dir":` + jsonString(root) + `,"symbol":"Point.Move"}`); strings.HasPrefix(got, "ERR|") {
		t.Fatalf("Type.Method 应取末段 ident 命中: %s", got)
	}
}

// TestGoCheck 语法诊断——合法文件 count=0 ok=true；坏文件有诊断行。
func TestGoCheck(t *testing.T) {
	svc, root, src := newGoReadFixture(t)
	okRaw := svc.Check(`{"path":` + jsonString(src) + `}`)
	okOut := goReply(t, okRaw)
	if okOut["ok"] != true || int(okOut["count"].(float64)) != 0 {
		t.Fatalf("合法文件应 ok=true count=0: %s", okRaw)
	}
	bad := filepath.Join(root, "bad.go")
	if err := os.WriteFile(bad, []byte("package demo\n\nfunc Broken( {\n"), 0o644); err != nil {
		t.Fatalf("写坏文件: %v", err)
	}
	badRaw := svc.Check(`{"path":` + jsonString(bad) + `}`)
	badOut := goReply(t, badRaw)
	if badOut["ok"] != false || int(badOut["count"].(float64)) < 1 {
		t.Fatalf("坏文件应 ok=false count≥1: %s", badRaw)
	}
	if bt, _ := badOut["text"].(string); !strings.Contains(bt, "bad.go:") || !strings.Contains(bt, ":") {
		t.Fatalf("诊断行应为 文件:行:列: 消息: %s", badOut["text"])
	}
}

// TestGoPatch 符号级替换——替换模式唯一锚点 / 符号模式整段替换 / 错误面。
func TestGoPatch(t *testing.T) {
	svc, _, src := newGoReadFixture(t)
	// 替换模式：唯一锚点
	repRaw := svc.Patch(`{"file":` + jsonString(src) + `,"old":"const Limit = 3","new":"const Limit = 9"}`)
	rep := goReply(t, repRaw)
	if rep["ok"] != true || int(rep["changedLines"].(float64)) < 1 {
		t.Fatalf("go-patch 替换模式应成功: %s", repRaw)
	}
	srcAfter, _ := os.ReadFile(src)
	if !strings.Contains(string(srcAfter), "const Limit = 9") {
		t.Fatalf("go-patch 替换未落盘")
	}
	// 锚点未命中 / 多处命中
	if got := svc.Patch(`{"file":` + jsonString(src) + `,"old":"no-such-anchor","new":"x"}`); !strings.HasPrefix(got, "ERR|GO_BAD_ARGS|old 未命中") {
		t.Fatalf("锚点未命中应报 GO_BAD_ARGS: %s", got)
	}
	if got := svc.Patch(`{"file":` + jsonString(src) + `,"old":"int","new":"int64"}`); !strings.HasPrefix(got, "ERR|GO_BAD_ARGS|old 多处命中") {
		t.Fatalf("锚点多处命中应报 GO_BAD_ARGS: %s", got)
	}
	// 符号模式：整段替换（含声明行）
	newBody := "func Greet(name string) string {\n\treturn \"hello \" + name\n}"
	symRaw := svc.Patch(`{"file":` + jsonString(src) + `,"symbol":"Greet","body":` + jsonString(newBody) + `}`)
	sym := goReply(t, symRaw)
	if sym["ok"] != true {
		t.Fatalf("go-patch 符号模式应成功: %s", symRaw)
	}
	srcAfter2, _ := os.ReadFile(src)
	if !strings.Contains(string(srcAfter2), newBody) {
		t.Fatalf("go-patch 符号替换未落盘: %s", string(srcAfter2))
	}
	if !strings.Contains(string(srcAfter2), "// Greet says hi.") {
		t.Fatalf("go-patch 符号模式不应吞掉声明前的文档注释")
	}
	if got := svc.Patch(`{"file":` + jsonString(src) + `,"symbol":"Nope","body":"func Nope() {}"}`); !strings.HasPrefix(got, "ERR|GO_SYMBOL_NOT_FOUND|") {
		t.Fatalf("符号不存在应报 GO_SYMBOL_NOT_FOUND: %s", got)
	}
}

// TestGoInfo go.mod 摘要——module / go / require / replace / packages / text 多行。
func TestGoInfo(t *testing.T) {
	root := t.TempDir()
	mod := "module example.com/demo\n\ngo 1.24.0\n\nrequire (\n\tgithub.com/a/b v1.0.0\n\tgithub.com/c/d v2.0.0\n)\n\nreplace github.com/c/d => ../d\n"
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(mod), 0o644); err != nil {
		t.Fatalf("写 go.mod: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatalf("写 main.go: %v", err)
	}
	svc := NewGoService([]fs.Root{{ID: "ws", Path: root, Writable: true}}, goMapConfig{}.get, nil)
	raw := svc.Info(`{"dir":` + jsonString(root) + `}`)
	out := goReply(t, raw)
	if out["ok"] != true {
		t.Fatalf("go-info 应 ok: %s", raw)
	}
	text, _ := out["text"].(string)
	for _, want := range []string{"module: example.com/demo", "go: 1.24.0", "require: 2", "replace: 1", "packages: 1"} {
		if !strings.Contains(text, want) {
			t.Fatalf("go-info 缺 %q: %s", want, text)
		}
	}
	if int(out["count"].(float64)) != 1 {
		t.Fatalf("go-info count 应=包数 1: %s", raw)
	}
	noMod := filepath.Join(root, "nomod")
	if err := os.Mkdir(noMod, 0o755); err != nil {
		t.Fatalf("建无 go.mod 子目录: %v", err)
	}
	if got := svc.Info(`{"dir":` + jsonString(noMod) + `}`); !strings.HasPrefix(got, "ERR|GO_NOT_MODULE|") {
		t.Fatalf("缺 go.mod 应报 GO_NOT_MODULE: %s", got)
	}
}

// TestGoTestRaceCCGate go.cc 门禁——race=true 需 C 编译器；缺失 → GO_CC_MISSING；非法布尔 → GO_BAD_ARGS。
func TestGoTestRaceCCGate(t *testing.T) {
	root := t.TempDir()
	// go.cc 指向不存在的路径（带分隔符 → 按路径判存在）→ GO_CC_MISSING
	svc := NewGoService([]fs.Root{{ID: "ws", Path: root, Writable: true}},
		goMapConfig{"go.path": fakeToolchain(t), "go.cc": `X:\nowhere\gcc.exe`}.get, nil)
	if got := svc.Test(`{"dir":` + jsonString(root) + `,"race":true}`); !strings.HasPrefix(got, "ERR|GO_CC_MISSING|C 编译器不存在") {
		t.Fatalf("race 缺 C 编译器应报 GO_CC_MISSING: %s", got)
	}
	// 非法布尔值 → 参数面拦截
	if got := svc.Test(`{"race":"yes"}`); !strings.HasPrefix(got, "ERR|GO_BAD_ARGS|race 非法值: yes") {
		t.Fatalf("race 非布尔应拦在参数面: %s", got)
	}
	// 未开 race → 不碰 go.cc（fake go.exe 起不来 → GO_LAUNCH）
	if got := svc.Test(`{"dir":` + jsonString(root) + `}`); !strings.HasPrefix(got, "ERR|GO_LAUNCH|") {
		t.Fatalf("未开 race 不应触发 go.cc 门禁: %s", got)
	}
	// go.cc 为空 + fake go.exe（go env CC 取不到）→ GO_CC_MISSING（未配置口径）
	svc2 := NewGoService([]fs.Root{{ID: "ws", Path: root, Writable: true}},
		goMapConfig{"go.path": fakeToolchain(t)}.get, nil)
	if got := svc2.Test(`{"dir":` + jsonString(root) + `,"race":true}`); !strings.HasPrefix(got, "ERR|GO_CC_MISSING|") {
		t.Fatalf("go.cc 空且 go env CC 取不到应报 GO_CC_MISSING: %s", got)
	}
}
