package packexec

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cathome5/mau/fs"
)

// newTestExecutor 构造一个以临时目录为受控根的包执行器。
func newTestExecutor(t *testing.T, pack string) (*Executor, string) {
	t.Helper()
	dir := t.TempDir()
	svc := &fs.Service{Roots: []fs.Root{{ID: "workspace", Path: dir, Writable: true}}, Base: dir}
	ex := New(Config{Pack: pack, FS: svc, Base: dir, CatID: "test-cat"})
	return ex, dir
}

func writeTemp(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestUnknownTool 未知工具名不处理（返回 false）。
func TestUnknownTool(t *testing.T) {
	ex, _ := newTestExecutor(t, "claude-code")
	if _, ok := ex.Exec("text-read", `{"path":"x"}`); ok {
		t.Fatal("claude-code 不应处理 mau 工具名 text-read")
	}
	if _, ok := ex.Exec("NotATool", `{}`); ok {
		t.Fatal("未知工具应返回 false")
	}
}

// TestClaudeReadBeforeEditWrite claude-code 的 Read-before-Edit/Write 语义。
func TestClaudeReadBeforeEditWrite(t *testing.T) {
	ex, dir := newTestExecutor(t, "claude-code")
	p := writeTemp(t, dir, "a.txt", "line1\nline2\nline3\n")

	out, ok := ex.Exec("Edit", `{"file_path":"`+escp(p)+`","old_string":"line2","new_string":"LINE2"}`)
	if !ok || !strings.Contains(out, "NOT_READ") {
		t.Fatalf("未 Read 就 Edit 应返回 NOT_READ，得 %q", out)
	}
	out, _ = ex.Exec("Read", `{"file_path":"`+escp(p)+`"}`)
	if !strings.Contains(out, "1→line1") || !strings.Contains(out, "3→line3") || !strings.Contains(out, "共 3 行") {
		t.Fatalf("Read 输出不符: %q", out)
	}
	out, _ = ex.Exec("Edit", `{"file_path":"`+escp(p)+`","old_string":"line2","new_string":"LINE2"}`)
	if !strings.Contains(out, "替换 1 处") {
		t.Fatalf("Read 后 Edit 应成功: %q", out)
	}
	raw, _ := os.ReadFile(p)
	if string(raw) != "line1\nLINE2\nline3\n" {
		t.Fatalf("文件内容未改: %q", string(raw))
	}
	// 已 Read 过的文件可 Write
	out, _ = ex.Exec("Write", `{"file_path":"`+escp(p)+`","content":"new\n"}`)
	if !strings.Contains(out, "已写入") {
		t.Fatalf("已读文件 Write 应成功: %q", out)
	}
	// 未读的新文件可 Write
	p2 := filepath.Join(dir, "b.txt")
	if out, _ = ex.Exec("Write", `{"file_path":"`+escp(p2)+`","content":"x"}`); !strings.Contains(out, "已写入") {
		t.Fatalf("新文件 Write 应成功: %q", out)
	}
}

// TestGlobGrep 文件匹配 / 内容搜索。
func TestGlobGrep(t *testing.T) {
	ex, dir := newTestExecutor(t, "dsh")
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTemp(t, dir, "one.go", "package main\n// hit word\n")
	writeTemp(t, sub, "two.go", "package sub\n// hit word too\n")
	writeTemp(t, dir, "three.txt", "hit word in text\n")

	out, _ := ex.Exec("glob", `{"pattern":"**/*.go"}`)
	if !strings.Contains(out, "one.go") || !strings.Contains(out, "two.go") || strings.Contains(out, "three.txt") {
		t.Fatalf("glob 结果不符: %q", out)
	}
	out, _ = ex.Exec("grep", `{"pattern":"hit word"}`)
	if !strings.Contains(out, "Found 3 matches") || !strings.Contains(out, "one.go") ||
		!strings.Contains(out, "Line 2: // hit word") || !strings.Contains(out, "three.txt") {
		t.Fatalf("grep 结果不符: %q", out)
	}
	out, _ = ex.Exec("grep", `{"pattern":"hit","include":"*.txt"}`)
	if !strings.Contains(out, "Found 1 match") || !strings.Contains(out, "three.txt") || strings.Contains(out, "one.go") {
		t.Fatalf("grep include 过滤不符: %q", out)
	}
}

// TestAntigravityRules antigravity 写入规则 / 多编辑 / 行范围读取。
func TestAntigravityRules(t *testing.T) {
	ex, dir := newTestExecutor(t, "antigravity")
	p := filepath.Join(dir, "x.txt")
	out, _ := ex.Exec("write_file", `{"Path":"`+escp(p)+`","Content":"a\nb\na\n"}`)
	if !strings.Contains(out, "已写入") {
		t.Fatalf("新文件 write_file 应成功: %q", out)
	}
	out, _ = ex.Exec("write_file", `{"Path":"`+escp(p)+`","Content":"z"}`)
	if !strings.Contains(out, "FILE_EXISTS") {
		t.Fatalf("已存在未 Overwrite 应拒: %q", out)
	}
	out, _ = ex.Exec("write_file", `{"Path":"`+escp(p)+`","Content":"z","Append":true}`)
	if !strings.Contains(out, "已追加") {
		t.Fatalf("Append 应成功: %q", out)
	}
	raw, _ := os.ReadFile(p)
	if string(raw) != "a\nb\na\nz" {
		t.Fatalf("Append 后内容不符: %q", string(raw))
	}
	// edit_file：Target 出现多次 → 全替换
	out, _ = ex.Exec("edit_file", `{"Path":"`+escp(p)+`","Target":"a","Replacement":"A"}`)
	if !strings.Contains(out, "2 处") {
		t.Fatalf("edit_file 应替换全部出现: %q", out)
	}
	raw, _ = os.ReadFile(p)
	if string(raw) != "A\nb\nA\nz" {
		t.Fatalf("edit_file 后内容不符: %q", string(raw))
	}
	// Edits 多编辑
	out, _ = ex.Exec("edit_file", `{"Path":"`+escp(p)+`","Edits":[{"Target":"A","Replacement":"1"},{"Target":"b","Replacement":"2"}]}`)
	if strings.HasPrefix(out, "ERR|") {
		t.Fatalf("Edits 多编辑失败: %q", out)
	}
	raw, _ = os.ReadFile(p)
	if string(raw) != "1\n2\n1\nz" {
		t.Fatalf("Edits 后内容不符: %q", string(raw))
	}
	// read_file 行范围
	out, _ = ex.Exec("read_file", `{"Path":"`+escp(p)+`","StartLine":2,"EndLine":2}`)
	if !strings.Contains(out, "2→2") || strings.Contains(out, "1→1") {
		t.Fatalf("read_file 范围不符: %q", out)
	}
}

// TestPackIsolation 各包状态隔离：一个包的 cwd / 已读集 / 任务不影响另一个包。
func TestPackIsolation(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	svc := &fs.Service{Roots: []fs.Root{{ID: "workspace", Path: dir, Writable: true}}, Base: dir}
	claude := New(Config{Pack: "claude-code", FS: svc, Base: dir})
	dsh := New(Config{Pack: "dsh", FS: svc, Base: dir})

	// dsh 切 cwd；claude 不受影响
	if out, ok := dsh.Exec("working_directory", `{"cd":"sub"}`); !ok || !strings.Contains(out, "sub") {
		t.Fatalf("dsh working_directory 失败: %q", out)
	}
	if out, _ := dsh.Exec("working_directory", `{}`); !strings.Contains(out, "sub") {
		t.Fatalf("dsh cwd 未变: %q", out)
	}
	// 受控根地址写法（workspace:sub）也可切 cwd——与 resolvePath 的其它 dsh 文件工具同口径
	if out, _ := dsh.Exec("working_directory", `{"cd":"workspace:sub"}`); strings.HasPrefix(out, "ERR") || !strings.Contains(out, "sub") {
		t.Fatalf("dsh working_directory 受控根地址失败: %q", out)
	}
	if out, _ := claude.Exec("Glob", `{"pattern":"*"}`); strings.Contains(out, "sub") && strings.Count(out, "\n") > 3 {
		t.Fatalf("claude 的 cwd 不应跟随 dsh: %q", out)
	}

	// claude 读过文件后，workbuddy 的 Edit 不应因此免 Read（workbuddy 本身不设门槛）… 用 claude 对照 claude 第二实例
	p := writeTemp(t, dir, "c.txt", "x\n")
	if out, _ := claude.Exec("Read", `{"file_path":"`+escp(p)+`"}`); strings.HasPrefix(out, "ERR|") {
		t.Fatalf("claude Read 失败: %q", out)
	}
	claude2 := New(Config{Pack: "claude-code", FS: svc, Base: dir})
	if out, _ := claude2.Exec("Edit", `{"file_path":"`+escp(p)+`","old_string":"x","new_string":"y"}`); !strings.Contains(out, "NOT_READ") {
		t.Fatalf("新实例不应共享已读集: %q", out)
	}
	// dsh 的 todo / goal 状态不串包
	if out, _ := dsh.Exec("todo_write", `{"todos":[{"content":"a","status":"pending"}]}`); !strings.Contains(out, "1 条") {
		t.Fatalf("dsh todo_write 失败: %q", out)
	}
	if out, _ := claude.Exec("Todo", `{}`); out != "" {
		t.Fatalf("claude 不应有 Todo 工具: %q", out)
	}
}

// TestDSHState dsh 工作目录 / 待办 / 目标。
func TestDSHState(t *testing.T) {
	ex, _ := newTestExecutor(t, "dsh")
	if out, _ := ex.Exec("create_goal", `{"objective":"完成 X"}`); !strings.Contains(out, "goal-1") {
		t.Fatalf("create_goal 失败: %q", out)
	}
	if out, _ := ex.Exec("update_goal", `{"goal_id":"goal-1","revision":1,"action":"complete"}`); !strings.Contains(out, "status=completed") {
		t.Fatalf("update_goal 失败: %q", out)
	}
	if out, _ := ex.Exec("get_goal", `{}`); !strings.Contains(out, "status=completed") {
		t.Fatalf("get_goal 失败: %q", out)
	}
	if out, _ := ex.Exec("update_goal", `{"goal_id":"goal-1","revision":1,"action":"pause"}`); !strings.Contains(out, "GOAL_REVISION") {
		t.Fatalf("revision 不匹配应拒: %q", out)
	}
}

// TestShellPowerShell dsh pwsh 真跑一条命令。
func TestShellPowerShell(t *testing.T) {
	ex, _ := newTestExecutor(t, "dsh")
	out, ok := ex.Exec("pwsh", `{"command":"Write-Output 'packexec-hi'; exit 3","description":"probe"}`)
	if !ok || !strings.Contains(out, "packexec-hi") || !strings.Contains(out, "exit 3") {
		t.Fatalf("pwsh 执行结果不符: %q", out)
	}
}

// TestCodexCLIExecCommand exec_command 同步完成应回 exit code 与输出（不带 session_id）。
func TestCodexCLIExecCommand(t *testing.T) {
	ex, _ := newTestExecutor(t, "codex-cli")
	out, ok := ex.Exec("exec_command", `{"cmd":"Write-Output 'cx-ok'","yield_time_ms":10000}`)
	if !ok || !strings.Contains(out, "exit code: 0") || !strings.Contains(out, "cx-ok") || strings.Contains(out, "session_id") {
		t.Fatalf("exec_command 结果不符: %q", out)
	}
	if out, _ := ex.Exec("goals__create_goal", `{"objective":"g"}`); !strings.Contains(out, "active") {
		t.Fatalf("goals__create_goal 失败: %q", out)
	}
	if out, _ := ex.Exec("goals__create_goal", `{"objective":"g2"}`); !strings.Contains(out, "GOAL_EXISTS") {
		t.Fatalf("未完成目标重复创建应拒: %q", out)
	}
}

// escp 转义 JSON 字符串里的反斜杠（Windows 路径）。
func escp(s string) string {
	return strings.ReplaceAll(s, `\`, `\\`)
}

// TestDSHFileFormats dsh 的文件工具输出对齐对侧客户端（read-render / write / edit 文案）。
func TestDSHFileFormats(t *testing.T) {
	ex, dir := newTestExecutor(t, "dsh")
	p := writeTemp(t, dir, "d.txt", "alpha\nbeta\n")

	out, _ := ex.Exec("read", `{"file_path":"`+escp(p)+`","limit":1}`)
	if !strings.Contains(out, "<path>") || !strings.Contains(out, "1: alpha") ||
		!strings.Contains(out, "(Showing lines 1-1 of 2. Use offset=2 to continue.)") {
		t.Fatalf("dsh read 信封不符: %q", out)
	}
	out, _ = ex.Exec("read", `{"file_path":"`+escp(p)+`","offset":2}`)
	if !strings.Contains(out, "2: beta") || !strings.Contains(out, "(End of file - total 2 lines)") {
		t.Fatalf("dsh read 尾页不符: %q", out)
	}
	// read 后 edit 才被允许（观察策略）
	out, _ = ex.Exec("edit", `{"file_path":"`+escp(p)+`","old_string":"beta","new_string":"BETA"}`)
	if !strings.Contains(out, "has been updated successfully") {
		t.Fatalf("dsh edit 应成功: %q", out)
	}
	// 新文件未读 → edit 拒
	p2 := writeTemp(t, dir, "e.txt", "x\n")
	out, _ = ex.Exec("edit", `{"file_path":"`+escp(p2)+`","old_string":"x","new_string":"y"}`)
	if !strings.Contains(out, "FS_NOT_OBSERVED") {
		t.Fatalf("dsh 未读 edit 应拒: %q", out)
	}
	// write 信封：Created / Updated
	p3 := filepath.Join(dir, "w.txt")
	out, _ = ex.Exec("write", `{"file_path":"`+escp(p3)+`","content":"hi\n"}`)
	if !strings.Contains(out, "Created file") {
		t.Fatalf("dsh write 新建应回 Created file: %q", out)
	}
	out, _ = ex.Exec("write", `{"file_path":"`+escp(p3)+`","content":"hi2\n"}`)
	if !strings.Contains(out, "Updated file") {
		t.Fatalf("dsh write 覆盖应回 Updated file: %q", out)
	}
}

// TestDSHGlobGrepAlign 对齐 dsh-tool-fs-search 的 glob/grep 输出形态（空态 / 截断脚注 / 行预览）。
func TestDSHGlobGrepAlign(t *testing.T) {
	ex, dir := newTestExecutor(t, "dsh")
	if out, _ := ex.Exec("glob", `{"pattern":"*.nope"}`); out != "No files found" {
		t.Fatalf("glob 空态应为 No files found: %q", out)
	}
	if out, _ := ex.Exec("grep", `{"pattern":"zzz-nope"}`); out != "No matches found" {
		t.Fatalf("grep 空态应为 No matches found: %q", out)
	}
	for i := 0; i < 105; i++ {
		writeTemp(t, dir, fmt.Sprintf("f%03d.txt", i), "x\n")
	}
	out, _ := ex.Exec("glob", `{"pattern":"*.txt"}`)
	if !strings.Contains(out, "(Showing 100 of 105 paths. The complete result could not be saved; narrow pattern or path to see more.)") {
		t.Fatalf("glob 截断脚注不符: %q", out)
	}
	// grep 行预览：超 2000 字节截断 + ` (line truncated)`
	big := strings.Repeat("a", 2500)
	writeTemp(t, dir, "big.txt", big+"\n")
	out, _ = ex.Exec("grep", `{"pattern":"^a+$","include":"big.txt"}`)
	if !strings.Contains(out, " (line truncated)") || strings.Contains(out, strings.Repeat("a", 2300)) {
		t.Fatalf("grep 行预览未截断: %d", len(out))
	}
	// include 校验
	if out, _ := ex.Exec("grep", `{"pattern":"x","include":"!*.txt"}`); !strings.Contains(out, "BAD_ARGS") {
		t.Fatalf("include 否定模式应拒: %q", out)
	}
}

// TestDSHReadUTF16 dsh read 按 UTF-16 码元截行（JS String.length 口径：emoji 算 2）。
func TestDSHReadUTF16(t *testing.T) {
	ex, dir := newTestExecutor(t, "dsh")
	emoji := strings.Repeat("😀", 1200) // 2400 UTF-16 码元
	writeTemp(t, dir, "u.txt", emoji+"\n")
	out, _ := ex.Exec("read", `{"file_path":"`+escp(filepath.Join(dir, "u.txt"))+`"}`)
	if !strings.Contains(out, "... (line truncated to 2000 chars)") {
		t.Fatalf("dsh read 应截行: %q", out[:200])
	}
	// 前缀 = 1000 个 emoji（2000 码元）——rune 口径会截成 2000 个（4000 码元）
	if !strings.Contains(out, "1: "+strings.Repeat("😀", 1000)+"... (line truncated to 2000 chars)") {
		t.Fatalf("dsh read 截断按 UTF-16 码元不对")
	}
}

// TestDSHRelativePathFollowsCwd dsh 相对路径跟着 working_directory 的 cwd 走（不是 FS 根）。
//
// 回归（2026-12-20 真链路）：dshRead / dshEdit / 各 readText 曾把原始相对路径交给
// FS.ReadTextAuto —— 它按 FS.Base 解析，切过 cwd 后相对路径读不到文件。
func TestDSHRelativePathFollowsCwd(t *testing.T) {
	ex, dir := newTestExecutor(t, "dsh")
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTemp(t, sub, "rel.txt", "hello\n")
	if out, _ := ex.Exec("working_directory", `{"cd":"sub"}`); strings.HasPrefix(out, "ERR") {
		t.Fatalf("cd 失败: %q", out)
	}
	out, _ := ex.Exec("read", `{"file_path":"rel.txt"}`)
	if strings.Contains(out, "ERR|") || !strings.Contains(out, "1: hello") {
		t.Fatalf("dsh read 相对路径应按 cwd 解析: %q", out)
	}
	out, _ = ex.Exec("edit", `{"file_path":"rel.txt","old_string":"hello","new_string":"HELLO"}`)
	if strings.Contains(out, "ERR|") {
		t.Fatalf("dsh edit 相对路径应按 cwd 解析: %q", out)
	}
	// 受控根地址也可切 cwd
	if out, _ := ex.Exec("working_directory", `{"cd":"workspace:sub"}`); strings.HasPrefix(out, "ERR") {
		t.Fatalf("受控根地址 cd 失败: %q", out)
	}
}

// TestCodexAppExecGlobals functions__exec 壳的全局面（text / ALL_TOOLS / store-load / exit / clock）。
func TestCodexAppExecGlobals(t *testing.T) {
	if nodeExe() == "" {
		t.Skip("node.exe 不在本机，跳过 codex-app 测试")
	}
	ex, _ := newTestExecutor(t, "codex-app")
	code := `text('hi');
store('k', 41);
text('load=' + (load('k') + 1));
var names = ALL_TOOLS.map(function (x) { return x.name; });
text('has_exec=' + names.indexOf('exec_command'));
var c = await tools.clock__curr_time();
text('utc=' + (typeof c.current_time));
exit();
text('after-exit');`
	raw, _ := json.Marshal(map[string]string{"input": code})
	out, _ := ex.Exec("functions__exec", string(raw))
	for _, want := range []string{"hi", "load=42", "has_exec=0", "utc=string"} {
		if !strings.Contains(out, want) {
			t.Fatalf("functions__exec 壳缺 %q: %s", want, out)
		}
	}
	if strings.Contains(out, "after-exit") {
		t.Fatalf("exit() 应停在原地: %s", out)
	}
}

// TestCodexAppUpdatePlan update_plan：计划态 + 校验（status 枚举 / 至多一个 in_progress / 缺参）。
func TestCodexAppUpdatePlan(t *testing.T) {
	ex, _ := newTestExecutor(t, "codex-app")
	out, ok := ex.Exec("update_plan",
		`{"explanation":"先读后改","plan":[{"step":"读码","status":"completed"},{"step":"改码","status":"in_progress"},{"step":"跑测","status":"pending"}]}`)
	if !ok || !strings.Contains(out, "计划已更新（3 步") || !strings.Contains(out, "1. [completed] 读码") ||
		!strings.Contains(out, "2. [in_progress] 改码") || !strings.Contains(out, "说明：先读后改") {
		t.Fatalf("update_plan 回执不符: %q", out)
	}
	if out, _ := ex.Exec("update_plan", `{"plan":[{"step":"a","status":"in_progress"},{"step":"b","status":"in_progress"}]}`); !strings.Contains(out, "BAD_ARGS") || !strings.Contains(out, "至多一个") {
		t.Fatalf("两个 in_progress 应拒: %q", out)
	}
	if out, _ := ex.Exec("update_plan", `{"plan":[{"step":"a","status":"done"}]}`); !strings.Contains(out, "BAD_ARGS") {
		t.Fatalf("非法 status 应拒: %q", out)
	}
	if out, _ := ex.Exec("update_plan", `{}`); !strings.Contains(out, "BAD_ARGS") {
		t.Fatalf("缺 plan 应拒: %q", out)
	}
}

// TestCodexAppWebSearch web_search：走注入的 Search 面；缺 query / 未注入都具名报错。
func TestCodexAppWebSearch(t *testing.T) {
	ex := New(Config{Pack: "codex-app", CatID: "test-cat", Search: func(q string) string { return "结果:" + q }})
	out, ok := ex.Exec("web_search", `{"query":"codex multi agent"}`)
	if !ok || out != "结果:codex multi agent" {
		t.Fatalf("web_search 应走 Search 面: %q", out)
	}
	if out, _ := ex.Exec("web_search", `{}`); !strings.Contains(out, "BAD_ARGS") {
		t.Fatalf("缺 query 应拒: %q", out)
	}
	noSearch, _ := newTestExecutor(t, "codex-app")
	if out, _ := noSearch.Exec("web_search", `{"query":"x"}`); !strings.Contains(out, "SEARCH_NOT_CONFIGURED") {
		t.Fatalf("未注入 Search 应报 SEARCH_NOT_CONFIGURED: %q", out)
	}
}

// TestCodexAppExecBridge functions__exec 里的 tools.update_plan / tools.web_search 经本地回调桥回本执行面。
func TestCodexAppExecBridge(t *testing.T) {
	if nodeExe() == "" {
		t.Skip("node.exe 不在本机，跳过 codex-app 测试")
	}
	ex := New(Config{Pack: "codex-app", CatID: "test-cat", Search: func(q string) string { return "搜索:" + q }})
	code := `const p = await tools.update_plan({explanation:'b', plan:[{step:'a', status:'in_progress'},{step:'b', status:'pending'}]});
text('plan_type=' + (typeof p));
text(p);
const s = await tools.web_search({query:'codex'});
text('search=' + s);
var names = ALL_TOOLS.map(function (x) { return x.name; });
text('has=' + (names.indexOf('update_plan') >= 0) + ',' + (names.indexOf('web_search') >= 0));`
	raw, _ := json.Marshal(map[string]string{"input": code})
	out, _ := ex.Exec("functions__exec", string(raw))
	for _, want := range []string{"plan_type=string", "计划已更新（2 步", "2. [pending] b", "search=搜索:codex", "has=true,true"} {
		if !strings.Contains(out, want) {
			t.Fatalf("functions__exec 桥缺 %q: %s", want, out)
		}
	}
}
