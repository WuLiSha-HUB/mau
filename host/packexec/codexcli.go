package packexec

import (
	"strings"
	"time"
)

// codexCLIPack 是 codex-cli 工具包的独立执行面：
//   - exec_command（PTY 语义 → 原生进程会话；yield_time_ms 内完成直接回输出+退出码，
//     否则回 session_id，用 write_stdin 继续读/写）
//   - goals__create_goal / get_goal / update_goal（本包单目标状态）
//   - view_image / list_agent_models / web_search
//   - multi_agent_v1__* / message_user__request_user_input：具名未接 / 需要用户交互
type codexCLIPack struct {
	*core
	goal   *codexGoal
	agents *subagentBook
}

type codexGoal struct {
	Objective string
	Status    string
	Tokens    int
}

func newCodexCLIPack(cfg Config) *codexCLIPack {
	return &codexCLIPack{core: newCore(cfg), agents: newSubagentBook("codex-cli", cfg.Subagent)}
}

func (p *codexCLIPack) exec(name, argsJSON string) (string, bool) {
	a := parseArgs(argsJSON)
	switch name {
	case "exec_command":
		return p.execCommand(a), true
	case "write_stdin":
		return p.writeStdin(a), true
	case "view_image":
		return p.readImageInfo(a.str("path")), true
	case "goals__create_goal":
		return p.createGoal(a), true
	case "goals__get_goal":
		return p.getGoal(), true
	case "goals__update_goal":
		return p.updateGoal(a), true
	case "list_agent_models":
		return "（无子代理模型清单——Mau 侧未接入子代理执行面）", true
	case "web_search":
		if q := strings.TrimSpace(a.str("query")); q != "" && p.cfg.Search != nil {
			return p.cfg.Search(q), true
		}
		return errText("BAD_ARGS", "codex-cli 的 web_search 是无参数的 server-side 工具——Mau 原生执行需要 query 文本"), true
	case "message_user__request_user_input":
		return needsUserInput(strings.TrimSpace(argsJSON)), true
	case "multi_agent_v1__spawn_agent":
		return spawnReply(p.agents.spawn(a.str("message"), "")), true
	case "multi_agent_v1__wait_agent":
		return p.agents.waitText(a.strSlice("targets")), true
	case "multi_agent_v1__send_input":
		return p.agents.followup(a.str("target"), a.str("message")), true
	case "multi_agent_v1__close_agent":
		return p.agents.close(a.str("target")), true
	case "multi_agent_v1__resume_agent":
		return p.agents.resume(a.str("id")), true
	}
	return "", false
}

// execCommand 执行 exec_command——起进程会话，yield_time_ms 内完成直接回输出。
func (p *codexCLIPack) execCommand(a argsObj) string {
	command := a.str("cmd")
	if strings.TrimSpace(command) == "" {
		return errText("BAD_ARGS", "缺少参数 cmd")
	}
	cwd := p.getCwd()
	if wd := strings.TrimSpace(a.str("workdir")); wd != "" {
		if abs, etext := p.resolvePath(wd, false); etext == "" {
			cwd = abs
		} else {
			return etext
		}
	}
	kind := shellPowerShell
	switch strings.ToLower(strings.TrimSpace(a.str("shell"))) {
	case "bash", "sh", "gitbash":
		kind = shellBash
	case "cmd", "cmd.exe":
		kind = shellCmd
	}
	yieldMs := a.intv("yield_time_ms", 10000)
	if yieldMs < 0 {
		yieldMs = 0
	}
	if yieldMs > 30000 {
		yieldMs = 30000
	}
	id, etext := p.startJob(kind, command, cwd, firstLine(command))
	if etext != "" {
		return etext
	}
	job := p.getJob(id)
	if job == nil {
		return errText("JOB_NOT_FOUND", "会话启动失败: "+id)
	}
	deadline := time.Now().Add(time.Duration(yieldMs) * time.Millisecond)
	for {
		out, done, code := job.snapshot()
		if done {
			text := strings.TrimRight(capText(out, 24000), "\n")
			if text == "" {
				text = "（无输出）"
			}
			return "exit code: " + itoa(code) + "\n" + text
		}
		if !time.Now().Before(deadline) {
			text := strings.TrimRight(capText(out, 24000), "\n")
			if text == "" {
				text = "（暂无输出）"
			}
			return "session_id: " + id + "\n" + text + "\n（进程仍在运行——用 write_stdin 轮询输出或写入 stdin）"
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// writeStdin 向已有会话写 chars 并取输出。
func (p *codexCLIPack) writeStdin(a argsObj) string {
	id := ""
	if v, ok := a.num("session_id"); ok {
		id = itoa(int(v))
	} else if s := strings.TrimSpace(a.str("session_id")); s != "" {
		id = s
	}
	if id == "" {
		return errText("BAD_ARGS", "缺少参数 session_id")
	}
	chars := a.str("chars")
	yieldMs := a.intv("yield_time_ms", 0)
	if yieldMs <= 0 {
		if chars != "" {
			yieldMs = 250
		} else {
			yieldMs = 5000
		}
	}
	if yieldMs > 300000 {
		yieldMs = 300000
	}
	job := p.getJob(id)
	if job == nil {
		return errText("JOB_NOT_FOUND", "没有这个会话: "+id)
	}
	if chars != "" && job.stdin != nil {
		if _, err := job.stdin.Write([]byte(chars)); err != nil {
			return errText("JOB_STDIN", "写入 stdin 失败: "+err.Error())
		}
	}
	deadline := time.Now().Add(time.Duration(yieldMs) * time.Millisecond)
	for {
		out, done, code := job.snapshot()
		if done || !time.Now().Before(deadline) {
			text := strings.TrimRight(capText(out, 24000), "\n")
			if text == "" {
				text = "（暂无输出）"
			}
			if done {
				return "exit code: " + itoa(code) + "\n" + text
			}
			return "session_id: " + id + "（仍在运行）\n" + text
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// createGoal 新建目标（未完成目标存在时失败）。
func (p *codexCLIPack) createGoal(a argsObj) string {
	obj := strings.TrimSpace(a.str("objective"))
	if obj == "" {
		return errText("BAD_ARGS", "缺少参数 objective")
	}
	if p.goal != nil && p.goal.Status == "active" {
		return errText("GOAL_EXISTS", "已有未完成目标（先用 goals__update_goal 结掉）: "+p.goal.Objective)
	}
	p.goal = &codexGoal{Objective: obj, Status: "active"}
	if budget, ok := a.num("token_budget"); ok {
		p.goal.Tokens = int(budget)
	}
	return p.getGoal()
}

// getGoal 读当前目标。
func (p *codexCLIPack) getGoal() string {
	if p.goal == nil {
		return "（无目标）"
	}
	g := p.goal
	return "goal | status=" + g.Status + "\nobjective: " + g.Objective
}

// updateGoal 更新目标状态（complete / blocked / paused）。
func (p *codexCLIPack) updateGoal(a argsObj) string {
	if p.goal == nil {
		return errText("GOAL_NOT_FOUND", "没有目标（先 goals__create_goal）")
	}
	status := strings.TrimSpace(a.str("status"))
	switch status {
	case "complete", "blocked", "paused":
		p.goal.Status = status
	default:
		return errText("BAD_ARGS", "status 需为 complete / blocked / paused: "+status)
	}
	return p.getGoal()
}
