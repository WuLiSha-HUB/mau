package packexec

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"cathome5/mau/fs"
)

// workflowTestExecutor 建一个 workflow 测试执行器（无 node 时跳过）。
func workflowTestExecutor(t *testing.T, pack string, sub func(string) string) *Executor {
	t.Helper()
	if nodeExe() == "" {
		t.Skip("node.exe 不在本机，跳过 workflow 测试")
	}
	return New(Config{Pack: pack, Subagent: sub, Base: t.TempDir()})
}

// TestWorkflowDSH 验证 dsh workflow 的钩子语义（agent / pipeline / parallel / args / 计数）。
func TestWorkflowDSH(t *testing.T) {
	ex := workflowTestExecutor(t, "dsh", func(prompt string) string { return "sub:" + prompt })
	args := `{"meta":{"name":"t1","description":"d"},"args":{"n":3},"script":"const a = await agent('hello', {label: 'x'}); log('did one'); const r = await pipeline([1,2,3], (v) => v * 2, (v) => { if (v === 4) throw new Error('drop'); return v + 1; }); const p = await parallel([async () => 'a', async () => { throw new Error('boom'); }, () => agent('second')]); return { a, r, p, n: args.n };"}`
	out, ok := ex.Exec("workflow", args)
	if !ok {
		t.Fatalf("workflow 未被识别")
	}
	for _, want := range []string{
		`workflow "t1" completed (2 agents).`,
		"Return value:",
		`"a": "sub:hello"`,
		`"n": 3`,
		`"sub:second"`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("结果缺少 %q\n%s", want, out)
		}
	}
	// pipeline 第 2 项应被丢成 null（throw → null 且后续 stage 跳过）
	if !strings.Contains(out, "null") {
		t.Fatalf("pipeline 失败项未落 null\n%s", out)
	}
}

// TestWorkflowSchema 验证 agent({schema}) 的结构化结果解析与校验。
func TestWorkflowSchema(t *testing.T) {
	ex := workflowTestExecutor(t, "dsh", func(prompt string) string {
		if prompt == "bad" {
			return "not json at all"
		}
		return "```json\n{\"ok\":true,\"count\":2}\n```"
	})
	args := `{"meta":{"name":"t2","description":"d"},"script":"const schema = { type:'object', properties:{ ok:{type:'boolean'}, count:{type:'integer'} }, required:['ok','count'], additionalProperties:false }; const good = await agent('good', {schema}); const bad = await agent('bad', {schema}); return { good, bad };"}`
	out, ok := ex.Exec("workflow", args)
	if !ok {
		t.Fatalf("workflow 未被识别")
	}
	if !strings.Contains(out, `"ok": true`) || !strings.Contains(out, `"count": 2`) {
		t.Fatalf("schema 结构化结果未解析出来\n%s", out)
	}
	if !strings.Contains(out, `"bad": null`) {
		t.Fatalf("非法结果应落 null\n%s", out)
	}
}

// TestWorkflowClaudeCode 验证 claude-code Workflow 的 export const meta 脚本形态
// （恒后台语义：立即回 task id + 完成经 Notify 发 <task-notification>）。
func TestWorkflowClaudeCode(t *testing.T) {
	if nodeExe() == "" {
		t.Skip("node.exe 不在本机，跳过 workflow 测试")
	}
	notes := make(chan string, 4)
	ex := New(Config{
		Pack:     "claude-code",
		Base:     t.TempDir(),
		Subagent: func(prompt string) string { return "sub:" + prompt },
		Notify:   func(text string) { notes <- text },
	})
	args := `{"script":"export const meta = { name: 'demo-flow', description: 'demo' };\nconst a = await agent('ping');\nreturn [a];"}`
	out, ok := ex.Exec("Workflow", args)
	if !ok {
		t.Fatalf("Workflow 未被识别")
	}
	if !strings.Contains(out, "started in background") || !strings.Contains(out, "task id: wf_") {
		t.Fatalf("应按客户端语义返回后台 task id: %s", out)
	}
	select {
	case note := <-notes:
		for _, want := range []string{`<task-notification>`, `Workflow "demo-flow" completed (1 agent).`, `"sub:ping"`} {
			if !strings.Contains(note, want) {
				t.Fatalf("完成通知缺少 %q\n%s", want, note)
			}
		}
	case <-time.After(60 * time.Second):
		t.Fatal("未收到后台 workflow 完成通知")
	}
}

// TestWorkflowDSHBackground dsh run_in_background=true → 立即回 job id；job_output 取结果；job_list 列出。
func TestWorkflowDSHBackground(t *testing.T) {
	ex := workflowTestExecutor(t, "dsh", func(prompt string) string { return "sub:" + prompt })
	args := `{"run_in_background":true,"meta":{"name":"bg1","description":"d"},"script":"const a = await agent('x'); return {a};"}`
	out, ok := ex.Exec("workflow", args)
	if !ok {
		t.Fatalf("workflow 未被识别")
	}
	if !strings.Contains(out, "started in background") || !strings.Contains(out, "job 1") {
		t.Fatalf("应返回后台 job id: %s", out)
	}
	deadline := time.Now().Add(60 * time.Second)
	for {
		o, _ := ex.Exec("job_output", `{"job_id":"1","wait":true,"timeout_ms":2000}`)
		if strings.Contains(o, `completed (`) {
			if !strings.Contains(o, `workflow "bg1" completed (1 agent).`) || !strings.Contains(o, `"sub:x"`) {
				t.Fatalf("job 输出应含结果文本: %s", o)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待后台 workflow 超时: %s", o)
		}
	}
	list, _ := ex.Exec("job_list", `{}`)
	if !strings.Contains(list, "workflow (dsh)") || !strings.Contains(list, "completed") {
		t.Fatalf("job_list 应列出已完成的 workflow job: %s", list)
	}
}

// TestWorkflowErrors 验证脚本解析失败 / 预置库未命中 / resumeFromRunId 未接的具名回执。
func TestWorkflowErrors(t *testing.T) {
	ex := workflowTestExecutor(t, "dsh", func(prompt string) string { return "ok" })
	out, _ := ex.Exec("workflow", `{"meta":{"name":"t","description":"d"},"script":"return ("}`)
	if !strings.Contains(out, "workflow script does not parse") {
		t.Fatalf("语法错未报解析失败: %s", out)
	}
	cc := workflowTestExecutor(t, "claude-code", func(prompt string) string { return "ok" })
	out, _ = cc.Exec("Workflow", `{"name":"preset"}`)
	if !strings.Contains(out, "WORKFLOW_NOT_FOUND") {
		t.Fatalf("name 未命中应报 WORKFLOW_NOT_FOUND: %s", out)
	}
	out, _ = cc.Exec("Workflow", `{"resumeFromRunId":"wf_abc-123"}`)
	if !strings.Contains(out, "WORKFLOW_RESUME_NOT_FOUND") {
		t.Fatalf("不存在的 run id 应报 WORKFLOW_RESUME_NOT_FOUND: %s", out)
	}
}

// waitNote 从 Notify 通道收一条完成通知并断言包含的子串。
func waitNote(t *testing.T, notes chan string, wants []string) string {
	t.Helper()
	select {
	case note := <-notes:
		for _, want := range wants {
			if !strings.Contains(note, want) {
				t.Fatalf("完成通知缺少 %q\n%s", want, note)
			}
		}
		return note
	case <-time.After(60 * time.Second):
		t.Fatal("未收到后台 workflow 完成通知")
	}
	return ""
}

// scriptPathFromResult 从 Workflow 启动回执里取 「Script path: <路径>」 的路径。
func scriptPathFromResult(out string) string {
	const mark = "Script path: "
	i := strings.Index(out, mark)
	if i < 0 {
		return ""
	}
	rest := out[i+len(mark):]
	if j := strings.Index(rest, "（"); j >= 0 {
		rest = rest[:j]
	}
	return strings.TrimSpace(rest)
}

// TestWorkflowScriptPath 验证 claude-code Workflow 的 scriptPath（读文件 · 优先于 script）。
func TestWorkflowScriptPath(t *testing.T) {
	if nodeExe() == "" {
		t.Skip("node.exe 不在本机，跳过 workflow 测试")
	}
	base := t.TempDir()
	scriptFile := filepath.Join(base, "flow-from-file.js")
	if err := os.WriteFile(scriptFile, []byte("export const meta = { name: 'from-file', description: 'd' };\nconst a = await agent('file');\nreturn [a];"), 0o644); err != nil {
		t.Fatal(err)
	}
	notes := make(chan string, 4)
	ex := New(Config{
		Pack:     "claude-code",
		Base:     base,
		Subagent: func(prompt string) string { return "sub:" + prompt },
		Notify:   func(text string) { notes <- text },
	})
	args := map[string]string{
		"scriptPath": scriptFile,
		"script":     "export const meta = { name: 'inline', description: 'd' }; return 'inline';",
	}
	raw, _ := json.Marshal(args)
	out, ok := ex.Exec("Workflow", string(raw))
	if !ok {
		t.Fatalf("Workflow 未被识别")
	}
	if !strings.Contains(out, "started in background") || !strings.Contains(out, "Script path: "+scriptFile) {
		t.Fatalf("应按 scriptPath 文件路径返回: %s", out)
	}
	waitNote(t, notes, []string{`Workflow "from-file" completed (1 agent).`, `"sub:file"`})
}

// TestWorkflowInlineScriptPersist 验证内联 script 落盘副本并在结果报路径（scriptPath 回代可迭代）。
func TestWorkflowInlineScriptPersist(t *testing.T) {
	if nodeExe() == "" {
		t.Skip("node.exe 不在本机，跳过 workflow 测试")
	}
	base := t.TempDir()
	notes := make(chan string, 4)
	ex := New(Config{
		Pack:     "claude-code",
		Base:     base,
		Subagent: func(prompt string) string { return "sub:" + prompt },
		Notify:   func(text string) { notes <- text },
	})
	script := "export const meta = { name: 'persist', description: 'd' };\nconst a = await agent('p');\nreturn { a };"
	raw, _ := json.Marshal(map[string]string{"script": script})
	out, _ := ex.Exec("Workflow", string(raw))
	saved := scriptPathFromResult(out)
	if saved == "" {
		t.Fatalf("内联 script 应落盘副本并报路径: %s", out)
	}
	if !strings.Contains(saved, filepath.Join("tools", "workflows", ".runs")) {
		t.Fatalf("脚本副本应落 workspace:tools/workflows/.runs: %s", saved)
	}
	data, err := os.ReadFile(saved)
	if err != nil {
		t.Fatalf("脚本副本不存在: %v", err)
	}
	if string(data) != script {
		t.Fatalf("脚本副本内容不一致:\n%s", string(data))
	}
	waitNote(t, notes, []string{`Workflow "persist" completed (1 agent).`, `"sub:p"`})
	// scriptPath 回代同一条路径可再跑
	raw, _ = json.Marshal(map[string]string{"scriptPath": saved})
	out, _ = ex.Exec("Workflow", string(raw))
	if !strings.Contains(out, "Script path: "+saved) {
		t.Fatalf("scriptPath 回代应使用同一路径: %s", out)
	}
	waitNote(t, notes, []string{`Workflow "persist" completed (1 agent).`})
}

// TestWorkflowNameLibrary 验证 name 查预置库（workspace:tools/workflows/<name>.js）与未命中 / 非法名具名错误。
func TestWorkflowNameLibrary(t *testing.T) {
	if nodeExe() == "" {
		t.Skip("node.exe 不在本机，跳过 workflow 测试")
	}
	base := t.TempDir()
	lib := filepath.Join(base, "tools", "workflows")
	if err := os.MkdirAll(lib, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lib, "demo.js"), []byte("export const meta = { name: 'lib-demo', description: 'd' };\nconst a = await agent('lib');\nreturn [a];"), 0o644); err != nil {
		t.Fatal(err)
	}
	notes := make(chan string, 4)
	ex := New(Config{
		Pack:     "claude-code",
		Base:     base,
		Subagent: func(prompt string) string { return "sub:" + prompt },
		Notify:   func(text string) { notes <- text },
	})
	out, _ := ex.Exec("Workflow", `{"name":"demo"}`)
	if !strings.Contains(out, "Script path: "+filepath.Join(lib, "demo.js")) {
		t.Fatalf("name 应查库文件并报路径: %s", out)
	}
	waitNote(t, notes, []string{`Workflow "lib-demo" completed (1 agent).`, `"sub:lib"`})
	out, _ = ex.Exec("Workflow", `{"name":"missing"}`)
	if !strings.Contains(out, "WORKFLOW_NOT_FOUND") || !strings.Contains(out, "demo") {
		t.Fatalf("未命中应报 WORKFLOW_NOT_FOUND 并列出现有工作流: %s", out)
	}
	out, _ = ex.Exec("Workflow", `{"name":"../evil"}`)
	if !strings.Contains(out, "WORKFLOW_NAME_INVALID") {
		t.Fatalf("非法名应报 WORKFLOW_NAME_INVALID: %s", out)
	}
}

// TestWorkflowNameLibraryViaFS 验证受控根地址 workspace:tools/workflows 经 fs.Service 解析（生产路径）。
func TestWorkflowNameLibraryViaFS(t *testing.T) {
	if nodeExe() == "" {
		t.Skip("node.exe 不在本机，跳过 workflow 测试")
	}
	base := t.TempDir()
	lib := filepath.Join(base, "tools", "workflows")
	if err := os.MkdirAll(lib, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lib, "fsdemo.js"), []byte("export const meta = { name: 'fs-demo', description: 'd' };\nreturn 1;"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := &fs.Service{Roots: []fs.Root{{ID: "workspace", Path: base, Writable: true}}}
	notes := make(chan string, 4)
	ex := New(Config{
		Pack:     "claude-code",
		FS:       svc,
		Base:     base,
		Subagent: func(prompt string) string { return "sub:" + prompt },
		Notify:   func(text string) { notes <- text },
	})
	out, _ := ex.Exec("Workflow", `{"name":"fsdemo"}`)
	if !strings.Contains(out, "Script path: "+filepath.Join(lib, "fsdemo.js")) {
		t.Fatalf("经 fs.Service 的 name 查库应命中: %s", out)
	}
	waitNote(t, notes, []string{`Workflow "fs-demo" completed (0 agents).`})
}

// taskIDFromResult 从 Workflow 启动回执里取「task id: wf_…」的 id（到右括号止）。
func taskIDFromResult(out string) string {
	const mark = "task id: "
	i := strings.Index(out, mark)
	if i < 0 {
		return ""
	}
	rest := out[i+len(mark):]
	if j := strings.IndexAny(rest, ")）"); j >= 0 {
		rest = rest[:j]
	}
	return strings.TrimSpace(rest)
}

// TestWorkflowResumeFromRunId 验证 resumeFromRunId：journal 按位置重放（命中缓存的 agent 不再调子代理），
// 脚本变化处起全部实测并续写 journal。
func TestWorkflowResumeFromRunId(t *testing.T) {
	if nodeExe() == "" {
		t.Skip("node.exe 不在本机，跳过 workflow 测试")
	}
	base := t.TempDir()
	notes := make(chan string, 8)
	calls := 0
	ex := New(Config{
		Pack:     "claude-code",
		Base:     base,
		Subagent: func(prompt string) string { calls++; return "sub:" + prompt },
		Notify:   func(text string) { notes <- text },
	})
	script := "export const meta = { name: 'resume-demo', description: 'd' };\nconst a = await agent('one');\nconst b = await agent('two');\nreturn [a, b];"
	raw, _ := json.Marshal(map[string]string{"script": script})
	out, _ := ex.Exec("Workflow", string(raw))
	taskID := taskIDFromResult(out)
	if taskID == "" {
		t.Fatalf("未取到 task id: %s", out)
	}
	waitNote(t, notes, []string{`Workflow "resume-demo" completed (2 agents).`, `"sub:one"`, `"sub:two"`})
	if calls != 2 {
		t.Fatalf("首跑应调用子代理 2 次: %d", calls)
	}
	// resume：两个 agent 都命中 journal → 不再调子代理
	raw, _ = json.Marshal(map[string]string{"resumeFromRunId": taskID})
	out, _ = ex.Exec("Workflow", string(raw))
	if !strings.Contains(out, "started in background") {
		t.Fatalf("resume 应起后台任务: %s", out)
	}
	waitNote(t, notes, []string{`Workflow "resume-demo" completed (2 agents).`, `"sub:one"`, `"sub:two"`})
	if calls != 2 {
		t.Fatalf("resume 命中缓存不应再调子代理: %d", calls)
	}
	// 改脚本第二个 prompt → 重放到第一个变化处：第一调用仍走缓存，第二调用起实测
	jpath := filepath.Join(base, "tools", "workflows", ".runs", taskID+".journal.json")
	jdata, err := os.ReadFile(jpath)
	if err != nil {
		t.Fatalf("journal 不存在: %v", err)
	}
	var j struct {
		ScriptPath string `json:"scriptPath"`
	}
	if json.Unmarshal(jdata, &j) != nil || j.ScriptPath == "" {
		t.Fatalf("journal 无 scriptPath: %s", string(jdata))
	}
	changed := strings.Replace(script, "agent('two')", "agent('two-changed')", 1)
	if err := os.WriteFile(j.ScriptPath, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(map[string]string{"resumeFromRunId": taskID})
	out, _ = ex.Exec("Workflow", string(raw))
	waitNote(t, notes, []string{`Workflow "resume-demo" completed (2 agents).`, `"sub:one"`, `"sub:two-changed"`})
	if calls != 3 {
		t.Fatalf("变化处起应实测 1 次（总 3）: %d", calls)
	}
}

// TestWorkflowAgentConcurrency 验证 agent() 并发（parallel 的多个 agent 同时跑，不是串行）。
func TestWorkflowAgentConcurrency(t *testing.T) {
	if nodeExe() == "" {
		t.Skip("node.exe 不在本机，跳过 workflow 测试")
	}
	var mu sync.Mutex
	cur, peak := 0, 0
	ex := workflowTestExecutor(t, "dsh", func(prompt string) string {
		mu.Lock()
		cur++
		if cur > peak {
			peak = cur
		}
		mu.Unlock()
		time.Sleep(300 * time.Millisecond)
		mu.Lock()
		cur--
		mu.Unlock()
		return "sub:" + prompt
	})
	args := `{"meta":{"name":"par","description":"d"},"script":"const r = await parallel([async () => agent('a'), async () => agent('b'), async () => agent('c')]); return r;"}`
	out, _ := ex.Exec("workflow", args)
	if !strings.Contains(out, `workflow "par" completed (3 agents).`) {
		t.Fatalf("并发 workflow 未完成: %s", out)
	}
	if peak < 2 {
		t.Fatalf("agent 未并发（peak=%d）: %s", peak, out)
	}
}
