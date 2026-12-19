package packexec

import (
	"strings"
	"sync"
)

// subagentEntry 是一条本包子代理记录（独立子会话的产物）。
type subagentEntry struct {
	// ID 子代理 id（agent-<n>）
	ID string
	// Name 可选短名（调用方给的 name / task_name）
	Name string
	// Prompt 任务原文
	Prompt string
	// Result 最终文本
	Result string
	// Status running / completed / closed
	Status string
}

// subagentBook 是本包子代理簿——一包一本（切包即换，不跨包共享）。
//
// 子代理执行面由宿主注入（cfg.Subagent：同一 LLM 端点的独立子会话 + 本包 tools 多轮工具循环）——
// 不用外部服务；未注入时具名 TOOLPACK_UNSUPPORTED（不伪装成功）。
type subagentBook struct {
	mu   sync.Mutex
	seq  int
	all  []*subagentEntry
	sub  func(prompt string) string
	pack string
}

// newSubagentBook 建本包子代理簿。
func newSubagentBook(pack string, sub func(prompt string) string) *subagentBook {
	return &subagentBook{pack: pack, sub: sub}
}

// spawn 起一个本地子代理——同步执行并登记结果。
func (b *subagentBook) spawn(prompt, wantName string) *subagentEntry {
	b.mu.Lock()
	b.seq++
	id := "agent-" + itoa(b.seq)
	b.mu.Unlock()
	name := strings.TrimSpace(wantName)
	if name == "" {
		name = id
	}
	entry := &subagentEntry{ID: id, Name: name, Prompt: prompt, Status: "completed"}
	switch {
	case strings.TrimSpace(prompt) == "":
		entry.Result = errText("BAD_ARGS", "缺少子代理任务 prompt")
		entry.Status = "failed"
	case b.sub == nil:
		entry.Result = unsupported(b.pack, "subagent", "宿主未注入本地子会话（子代理执行面未接入）")
		entry.Status = "failed"
	default:
		entry.Result = b.sub(prompt)
	}
	b.mu.Lock()
	b.all = append(b.all, entry)
	b.mu.Unlock()
	return entry
}

// find 按 id / name 查子代理。
func (b *subagentBook) find(key string) *subagentEntry {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, entry := range b.all {
		if entry.ID == key || entry.Name == key {
			return entry
		}
	}
	return nil
}

// listText 列本包子代理（id / 名 / 状态 / 描述）。
func (b *subagentBook) listText() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.all) == 0 {
		return "（本会话尚无子代理）"
	}
	var sb strings.Builder
	sb.WriteString("本会话子代理 " + itoa(len(b.all)) + " 个：\n")
	for _, entry := range b.all {
		sb.WriteString("- " + entry.ID)
		if entry.Name != entry.ID {
			sb.WriteString(" / " + entry.Name)
		}
		sb.WriteString(" [" + entry.Status + "] ")
		sb.WriteString(firstLine(entry.Prompt))
		sb.WriteString("\n")
	}
	return strings.TrimRight(sb.String(), "\n")
}

// spawnReply 把 spawn 结果变成回执文本（带子代理 id/名；失败返回具名 ERR）。
func spawnReply(entry *subagentEntry) string {
	if entry.Status == "failed" {
		return entry.Result
	}
	head := "子代理 " + entry.ID
	if entry.Name != entry.ID {
		head += "（" + entry.Name + "）"
	}
	return head + " 完成：\n" + entry.Result
}

// followup 给已有子代理再发一条消息（空闲即开新回合）——同步跑并更新结果。
func (b *subagentBook) followup(key, message string) string {
	entry := b.find(key)
	if entry == nil {
		return errText("AGENT_NOT_FOUND", "没有这个子代理: "+key)
	}
	if strings.TrimSpace(message) == "" {
		return errText("BAD_ARGS", "缺少参数 message")
	}
	if b.sub == nil {
		return unsupported(b.pack, "send_message", "宿主未注入本地子会话（子代理执行面未接入）")
	}
	reply := b.sub(message)
	b.mu.Lock()
	entry.Result = reply
	entry.Status = "completed"
	b.mu.Unlock()
	return reply
}

// close 关闭一个子代理（状态 closed）。
func (b *subagentBook) close(key string) string {
	entry := b.find(key)
	if entry == nil {
		return errText("AGENT_NOT_FOUND", "没有这个子代理: "+key)
	}
	b.mu.Lock()
	prev := entry.Status
	entry.Status = "closed"
	b.mu.Unlock()
	return "已关闭子代理 " + entry.ID + "（原状态 " + prev + "）"
}

// resume 恢复已关闭的子代理。
func (b *subagentBook) resume(key string) string {
	entry := b.find(key)
	if entry == nil {
		return errText("AGENT_NOT_FOUND", "没有这个子代理: "+key)
	}
	b.mu.Lock()
	entry.Status = "completed"
	b.mu.Unlock()
	return "已恢复子代理 " + entry.ID
}

// waitText 等待子代理到终态——本地子会话同步执行，调用时已是终态，直接回报。
func (b *subagentBook) waitText(keys []string) string {
	var targets []*subagentEntry
	if len(keys) == 0 {
		b.mu.Lock()
		targets = append(targets, b.all...)
		b.mu.Unlock()
	} else {
		for _, key := range keys {
			if entry := b.find(key); entry != nil {
				targets = append(targets, entry)
			}
		}
	}
	if len(targets) == 0 {
		return "（无子代理可等待）"
	}
	var sb strings.Builder
	sb.WriteString("子代理均已到终态（本地子会话同步执行）：\n")
	for _, entry := range targets {
		sb.WriteString("- " + entry.ID + " [" + entry.Status + "] " + firstLine(entry.Result))
		sb.WriteString("\n")
	}
	return strings.TrimRight(sb.String(), "\n")
}
