package packexec

import (
	"strings"
	"testing"
	"time"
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

// TestWorkflowErrors 验证脚本解析失败 / 预置工作流未接的具名回执。
func TestWorkflowErrors(t *testing.T) {
	ex := workflowTestExecutor(t, "dsh", func(prompt string) string { return "ok" })
	out, _ := ex.Exec("workflow", `{"meta":{"name":"t","description":"d"},"script":"return ("}`)
	if !strings.Contains(out, "workflow script does not parse") {
		t.Fatalf("语法错未报解析失败: %s", out)
	}
	cc := workflowTestExecutor(t, "claude-code", func(prompt string) string { return "ok" })
	out, _ = cc.Exec("Workflow", `{"name":"preset"}`)
	if !strings.Contains(out, "TOOLPACK_UNSUPPORTED") {
		t.Fatalf("name 预置工作流应给具名 unsupported: %s", out)
	}
}
