// Package packexec —— 工具包（八家 tools schema）的原生执行面。
//
// 设计：**每个工具包一个独立执行器**（自己的状态、自己的语义、自己的输出形状），
// 不做名称映射——包内工具按对侧客户端的行为在 Go 里原生实现。换一套工具包 = 换一个
// 执行器实例（会话新建时装配），状态互不可见：切到 claude-code 时看到的是 Claude Code
// 的读写/编辑/终端语义，切到 antigravity 时是它的 camelCase 参数 / 字节偏移读取 /
// Overwrite·Append 写入规则——像在用那个客户端。
// 边界：路径仍走 Mau 猫级 fs.Service（受控根 + 写权限）；未实现的面给具名
// ERR|TOOLPACK_UNSUPPORTED（失败可见，不静默空转）。
package packexec

import (
	"encoding/json"
	"strings"
	"time"

	"cathome5/host/toolpack"
	"cathome5/mau/fs"
)

// Config 是一个包执行器的装配依赖。
type Config struct {
	// Pack 包 id（claude-code / codex-cli / dsh / workbuddy-cli / workbuddy-desktop / codex-app / antigravity）
	Pack string
	// FS 猫级文件服务（受控根 + 写权限；nil = 文件类工具报服务缺失）
	FS *fs.Service
	// Base 默认工作目录（相对路径基准 / 壳命令 cwd）
	Base string
	// Pwsh 读 ps.pwsh_path（powershell7 路径；nil / 空 → 回落 powershell.exe）
	Pwsh func() string
	// Search 网页搜索（注入宿主执行体；nil = 报未配置）
	Search func(query string) string
	// Subagent 本地子代理执行面——入参任务 prompt → 最终文本；由宿主注入
	//（同一 LLM 端点的独立子会话 + 本包 tools 多轮工具循环）。nil = 报 TOOLPACK_UNSUPPORTED
	Subagent func(prompt string) string
	// Log 日志出口（nil = 静默）
	Log func(level int, message string)
	// Notify 系统消息出口（后台任务完成通知等）——nil = 不通知
	Notify func(text string)
	// CatID 猫 key（会话态键）
	CatID string
}

// packImpl 是一个工具包的独立执行面（状态自持、互不共享）。
type packImpl interface {
	// exec 执行包内工具——返回 (结果文本, 是否已处理)；未知工具名返回 false。
	exec(name, argsJSON string) (string, bool)
}

// Executor 是会话持有的包执行器门面——只路由到本包的执行面。
type Executor struct {
	cfg  Config
	impl packImpl
}

// New 按包 id 构造执行器（一包一个独立执行面）。
func New(cfg Config) *Executor {
	ex := &Executor{cfg: cfg}
	switch cfg.Pack {
	case "claude-code":
		ex.impl = newClaudePack(cfg)
	case "codex-cli":
		ex.impl = newCodexCLIPack(cfg)
	case "dsh":
		ex.impl = newDSHPack(cfg)
	case "workbuddy-cli":
		ex.impl = newWorkBuddyPack(cfg, false)
	case "workbuddy-desktop":
		ex.impl = newWorkBuddyPack(cfg, true)
	case "codex-app":
		ex.impl = newCodexAppPack(cfg)
	case "antigravity":
		ex.impl = newAntigravityPack(cfg)
	}
	return ex
}

// Pack 返回执行器所属包 id。
func (e *Executor) Pack() string { return e.cfg.Pack }

// Exec 原生执行包内一个工具——返回 (结果文本, 是否已处理)。
// 未知工具名返回 ("", false)，由调用方走兜底回执。
func (e *Executor) Exec(name, argsJSON string) (string, bool) {
	if e == nil || e.impl == nil {
		return "", false
	}
	if strings.TrimSpace(argsJSON) == "" {
		argsJSON = "{}"
	}
	return e.impl.exec(name, argsJSON)
}

// ---------- 参数面 ----------

// argsObj 是 JSON 对象参数的原始字段表（键保持原样）。
type argsObj map[string]json.RawMessage

// parseArgs 解析参数 JSON——空 / 非对象 → 空表（缺参由各工具自行报）。
func parseArgs(s string) argsObj {
	out := argsObj{}
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || trimmed[0] != '{' {
		return out
	}
	_ = json.Unmarshal([]byte(trimmed), &out)
	return out
}

// str 取字符串参数（缺失 / 非串 → 空）。
func (a argsObj) str(key string) string {
	raw, ok := a[key]
	if !ok {
		return ""
	}
	var v string
	if err := json.Unmarshal(raw, &v); err != nil {
		return ""
	}
	return v
}

// has 参数键是否存在。
func (a argsObj) has(key string) bool {
	_, ok := a[key]
	return ok
}

// boolv 取布尔参数——ok=false 表示缺失 / 非布尔。
func (a argsObj) boolv(key string) (bool, bool) {
	raw, ok := a[key]
	if !ok {
		return false, false
	}
	var v bool
	if err := json.Unmarshal(raw, &v); err != nil {
		return false, false
	}
	return v, true
}

// num 取数值参数——ok=false 表示缺失 / 非数值。
func (a argsObj) num(key string) (float64, bool) {
	raw, ok := a[key]
	if !ok {
		return 0, false
	}
	var v float64
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, false
	}
	return v, true
}

// intv 取整数参数（缺省 → def）。
func (a argsObj) intv(key string, def int) int {
	if v, ok := a.num(key); ok {
		return int(v)
	}
	return def
}

// arr 取数组参数（缺失 / 非数组 → nil）。
func (a argsObj) arr(key string) []json.RawMessage {
	raw, ok := a[key]
	if !ok {
		return nil
	}
	var out []json.RawMessage
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

// strSlice 取字符串数组参数。
func (a argsObj) strSlice(key string) []string {
	items := a.arr(key)
	if items == nil {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		var v string
		if err := json.Unmarshal(item, &v); err == nil {
			out = append(out, v)
		}
	}
	return out
}

// obj 取嵌套对象参数（缺失 / 非对象 → nil）。
func (a argsObj) obj(key string) argsObj {
	raw, ok := a[key]
	if !ok {
		return nil
	}
	var v argsObj
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	return v
}

// errText 造一个具名 ERR 回执（单行）。
func errText(code, msg string) string {
	return "ERR|" + code + "|" + msg
}

// unsupported 造「原生执行面未接」回执——具名 + 缺什么，不伪装成功。
func unsupported(pack, name, why string) string {
	return "ERR|TOOLPACK_UNSUPPORTED|工具包 " + pack + " 的 " + name + " 原生执行面未接：" + why
}

// toolSearch 在包内工具声明里按关键词找工具（ToolSearch 类工具的共享实现，只读数据无状态）。
func toolSearch(packID, query string, limit int) string {
	pack, ok := toolpack.Lookup(packID)
	if !ok {
		return errText("TOOLPACK_NO_PACK", "包 "+packID+" 不在 toolpacks.json")
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if limit <= 0 {
		limit = 20
	}
	matched := make([]string, 0)
	for _, t := range pack.Tools {
		if q == "" || strings.Contains(strings.ToLower(t.Name), q) ||
			strings.Contains(strings.ToLower(t.Description), q) {
			desc := strings.SplitN(strings.TrimSpace(t.Description), "\n", 2)[0]
			matched = append(matched, t.Name+" —— "+desc)
			if len(matched) >= limit {
				break
			}
		}
	}
	if len(matched) == 0 {
		return "无匹配工具（包 " + packID + " 共 " + itoa(len(pack.Tools)) + " 件；query=" + query + "）"
	}
	return "匹配 " + itoa(len(matched)) + " 件（包 " + packID + "）：\n" + strings.Join(matched, "\n")
}

// needsUserInput 用户交互类工具的共享回执——会话内没有阻塞等用户回答的通道，
// 把问题原文回给模型，由模型在回复里向用户提问（失败可见，不假装已答）。
func needsUserInput(questions string) string {
	return "ERR|NEEDS_USER_INPUT|该工具需要用户交互，当前会话无阻塞问答通道——请在回复里直接向用户提出以下问题，等用户下一条消息再继续：\n" + questions
}

// itoa 整数转十进制（小助手，免得各处 strconv）。
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// nowMs 当前毫秒时间戳。
func nowMs() int64 { return time.Now().UnixMilli() }

// sleepMs 睡眠毫秒（带上限保护）。
func sleepMs(ms int) {
	if ms <= 0 {
		return
	}
	if ms > 60000 {
		ms = 60000
	}
	time.Sleep(time.Duration(ms) * time.Millisecond)
}

// mustJSON 把对象编码回 JSON（失败 → "{}"）。
func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("{}")
	}
	return b
}
