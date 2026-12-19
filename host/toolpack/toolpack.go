// Package toolpack —— 工具包（八家 tools schema 打包；mau 模式 = 当前默认工具面）。
//
// 数据：toolpacks.json（//go:embed）——从 ref-harness 抓包抽取（生成脚本 tools/toolpack/extract.py），
// 只含 tools 声明（name / description / parameters），**不含**各家 system / 计费头 / 身份头。
//
// 工具包 = LLM 请求体 tools 数组的更换面：某猫 cat.cfg.toolPack 选了厂商包 →
// 新会话的 ToolSpecs 直接取该包声明（mau 模式走原授权面 → 池声明）。
// 边界：本包只读数据 + 查询；选择落盘在 cat.cfg（host/config），应用在装配面（cmd/cathome5）。
package toolpack

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"strings"
	"sync"
)

// embeddedJSON 是 toolpacks.json 的嵌入副本（生成脚本 tools/toolpack/extract.py）。
//
//go:embed toolpacks.json
var embeddedJSON []byte

// MauID 是「mau 模式」的包名——当前默认工具面（池声明 / toolNames 授权），不是 json 里的厂商包。
const MauID = "mau"

// Tool 是包内单工具声明——与 session.ToolSpec 同构（name / description / parameters）。
type Tool struct {
	// Name 工具名（包内唯一）
	Name string `json:"name"`
	// Description 工具描述（供应商原文；Mau wire 的 function.description）
	Description string `json:"description"`
	// Parameters 参数 JSON Schema（Mau wire 的 function.parameters）
	Parameters json.RawMessage `json:"parameters"`
}

// Pack 是单个工具包——id / 展示名 / 样本出处 / 归一备注 / 工具清单。
type Pack struct {
	// ID 包 id（寻址键，如 claude-code / dsh）
	ID string `json:"id"`
	// Name 展示名
	Name string `json:"name"`
	// Short 短标签（按钮 / 菜单用）
	Short string `json:"short"`
	// Source 抓包样本出处（相对 raw/ref-harness/local/captures + 字节数）
	Source string `json:"source"`
	// Note 归一说明（拍平 / 数值化 / 未收入项）
	Note string `json:"note"`
	// ToolCount 工具数（与 len(Tools) 一致——自证）
	ToolCount int `json:"toolCount"`
	// Tools 工具声明（注册序）
	Tools []Tool `json:"tools"`
}

// ToolNames 返回包内工具名（注册序副本）。
func (p *Pack) ToolNames() []string {
	if p == nil {
		return nil
	}
	names := make([]string, len(p.Tools))
	for i, tool := range p.Tools {
		names[i] = tool.Name
	}
	return names
}

// catalog 是 toolpacks.json 的顶层形态。
type catalog struct {
	// Version 数据版本（当前 1）
	Version int `json:"version"`
	// Note 数据自述（只含 tools 声明）；保留字段——解出后不再使用
	Note string `json:"note"`
	// Packs 八个厂商包（文件序）
	Packs []Pack `json:"packs"`
}

var (
	// loadOnce 保证嵌入数据只解一次
	loadOnce sync.Once
	// loaded 解出的包清单（加载失败时为空）
	loaded []Pack
	// loadErr 加载失败原因（空 = 正常）
	loadErr string
	// digest 嵌入数据 SHA256（审计用）
	digest string
)

// load 解嵌入数据并做最低限度自检（解析失败 / 工具数不符即出声到 loadErr）。
func load() {
	loadOnce.Do(func() {
		sum := sha256.Sum256(embeddedJSON)
		digest = hex.EncodeToString(sum[:])
		var data catalog
		if err := json.Unmarshal(embeddedJSON, &data); err != nil {
			loadErr = "toolpacks.json 解析失败: " + err.Error()
			return
		}
		loaded = data.Packs
	})
}

// Packs 返回全量厂商工具包（注册序副本）。
func Packs() []Pack {
	load()
	out := make([]Pack, len(loaded))
	copy(out, loaded)
	return out
}

// Lookup 按 id 取厂商包——仅厂商包（mau 模式 / 空 → false）。
func Lookup(id string) (*Pack, bool) {
	load()
	key := Normalize(id)
	if key == MauID {
		return nil, false
	}
	for i := range loaded {
		if loaded[i].ID == key {
			pack := loaded[i]
			return &pack, true
		}
	}
	return nil, false
}

// Known 判定 id 是否可用——mau 模式（空或 mau）或任一已登记厂商包。
func Known(id string) bool {
	key := Normalize(id)
	if key == MauID {
		return true
	}
	_, ok := Lookup(key)
	return ok
}

// Normalize 归一 id——去空白 + 小写；空 → mau。
func Normalize(id string) string {
	value := strings.ToLower(strings.TrimSpace(id))
	if value == "" {
		return MauID
	}
	return value
}

// Effective 归一后判有效——未知值回落 mau（给读面用：坏值不阻断，不伪造未知态）。
func Effective(id string) string {
	key := Normalize(id)
	if key == MauID {
		return MauID
	}
	if _, ok := Lookup(key); ok {
		return key
	}
	return MauID
}

// SHA256 嵌入数据指纹（hex）——审计 / 对账用。
func SHA256() string {
	load()
	return digest
}

// LoadError 加载失败原因（空 = 正常）。
func LoadError() string {
	load()
	return loadErr
}
