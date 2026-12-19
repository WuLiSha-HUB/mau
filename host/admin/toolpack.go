package admin

import (
	"encoding/json"
	"net/http"
	"strings"

	"cathome5/host/config"
	"cathome5/host/toolpack"
	"cathome5/host/toolpool"
)

// ToolPackOption 是工具包选择项（GET/POST /api/v1/toolpack 的 packs 数组元素）。
type ToolPackOption struct {
	// ID 包 id（"mau" = 当前默认工具面；其余 = 厂商包）
	ID string `json:"id"`
	// Name 展示名
	Name string `json:"name"`
	// Short 短标签（按钮 / 下拉用）
	Short string `json:"short"`
	// ToolCount 工具数（mau = 池全量；厂商包 = 包内声明数）
	ToolCount int `json:"toolCount"`
	// Source 样本出处（厂商包；mau 空）
	Source string `json:"source"`
	// Note 说明（归一备注 / mau 模式说明）
	Note string `json:"note"`
	// Tools 包内工具名清单（厂商包；mau 模式为空——配置页/模板面显示「具体工具」用）
	Tools []string `json:"tools,omitempty"`
}

// toolPackResponse 是 GET/POST /api/v1/toolpack 的响应体。
type toolPackResponse struct {
	// OK 受理标志
	OK bool `json:"ok"`
	// Cat 猫寻址键
	Cat string `json:"cat"`
	// ToolPack 本猫生效工具包（恒非空："mau" 或厂商包 id）
	ToolPack string `json:"toolPack"`
	// Packs 可选工具包（mau 在首位）
	Packs []ToolPackOption `json:"packs"`
	// AutoUnfollowed 因手工切换工具包而自动关闭的跟随位（tools）
	AutoUnfollowed []string `json:"autoUnfollowed,omitempty"`
}

// toolPackOptions 构建可选工具包清单——"mau 模式" 在首位，其后按文件序厂商包。
//
// mau 模式 toolCount = 本猫按 cat.cfg.toolNames / toolsEmpty 解析后的实际授权数
// （cfg == nil 时取空名单全量保底口径）；无 Registry 时回落池全量。
func (d *Deps) toolPackOptions(catKey string, cfg *config.CatCfg) []ToolPackOption {
	out := make([]ToolPackOption, 0, 1+len(toolpack.Packs()))
	out = append(out, ToolPackOption{
		ID:        toolpack.MauID,
		Name:      "mau 模式",
		Short:     "mau",
		ToolCount: d.mauToolCount(catKey, cfg),
		Note:      "当前默认工具面（本猫 toolNames 授权 → 池声明；空 = 全量保底）；切到厂商包 = 只发该家 tools 声明（不含 system）",
	})
	for _, pack := range toolpack.Packs() {
		out = append(out, ToolPackOption{
			ID:        pack.ID,
			Name:      pack.Name,
			Short:     pack.Short,
			ToolCount: pack.ToolCount,
			Source:    pack.Source,
			Note:      pack.Note,
			Tools:     pack.ToolNames(),
		})
	}
	return out
}

// mauToolCount mau 模式的实际工具数——与 applySessionAuth 同源解析（名单 + 特权并入）。
func (d *Deps) mauToolCount(catKey string, cfg *config.CatCfg) int {
	if d.Registry != nil {
		include := toolpool.IsDefaultCatKey(catKey)
		raw, explicitEmpty := "", false
		if cfg != nil {
			raw, explicitEmpty = cfg.ToolNames, cfg.ToolsEmpty
		}
		return len(d.Registry.ResolveToolNamesExplicit(raw, explicitEmpty, include))
	}
	if d.Pool != nil {
		return d.Pool.MemberCount()
	}
	return 0
}

// toolPackIDOf 读 cat.cfg 的生效工具包 id（空 → mau；未知值同样按 mau 读面）。
func toolPackIDOf(cfg *config.CatCfg) string {
	if cfg == nil {
		return toolpack.MauID
	}
	return toolpack.Effective(cfg.ToolPack)
}

// storedToolPack 写面归一——mau 落空串（omitempty：旧 cat.cfg 字节形态不变）。
func storedToolPack(id string) string {
	if id == toolpack.MauID {
		return ""
	}
	return id
}

// handleToolPackGet 服务 GET /api/v1/toolpack?cat=<key>——读本猫工具包 + 可选清单。
func (d *Deps) handleToolPackGet(w http.ResponseWriter, r *http.Request) {
	catKey := strings.TrimSpace(r.URL.Query().Get("cat"))
	if catKey == "" {
		catKey = "majordomo"
	}
	if !config.IsSafeCatKey(catKey) {
		writeErr(w, "cat 参数非法: "+catKey)
		return
	}
	cfg, err := config.LoadCatCfg(d.catCfgPath(catKey))
	if err != nil {
		writeErr(w, "cat.cfg 不存在: "+catKey)
		return
	}
	writeJSON(w, toolPackResponse{
		OK:       true,
		Cat:      catKey,
		ToolPack: toolPackIDOf(cfg),
		Packs:    d.toolPackOptions(catKey, cfg),
	})
}

// handleToolPackPost 服务 POST /api/v1/toolpack——body {cat, pack}；pack = "mau" 或厂商包 id。
//
// 字段级落盘：只改 cat.cfg.toolPack；新会话生效（同 toolNames 语义）。未知包名具名拒绝。
func (d *Deps) handleToolPackPost(w http.ResponseWriter, r *http.Request) {
	fields, ok := readBodyFields(r)
	if !ok {
		writeErr(w, "body 非 JSON")
		return
	}
	catKey := strings.TrimSpace(fieldString(fields, "cat"))
	if catKey == "" {
		catKey = "majordomo"
	}
	if !config.IsSafeCatKey(catKey) {
		writeErr(w, "cat 参数非法: "+catKey)
		return
	}
	raw, present := fields["pack"]
	if !present {
		writeErr(w, "缺少 pack 参数")
		return
	}
	var packRaw string
	if err := json.Unmarshal(raw, &packRaw); err != nil {
		writeErr(w, "pack 参数非字符串")
		return
	}
	packID := toolpack.Normalize(packRaw)
	if !toolpack.Known(packID) {
		writeErr(w, "未知工具包: "+strings.TrimSpace(packRaw))
		return
	}
	cfg, err := config.LoadCatCfg(d.catCfgPath(catKey))
	if err != nil {
		writeErr(w, "cat.cfg 不存在: "+catKey)
		return
	}
	oldID := toolPackIDOf(cfg)
	cfg.ToolPack = storedToolPack(packID)
	// 自动独立——手工改工具包且值真变时关掉「跟随默认模板·工具」跟随位（与 cat-config 改 toolNames 同口径）
	autoUnfollowed := []string{}
	if packID != oldID && cfg.FollowDefaultTools {
		cfg.FollowDefaultTools = false
		autoUnfollowed = append(autoUnfollowed, "tools")
	}
	if err := config.SaveCatCfg(d.catCfgPath(catKey), cfg); err != nil {
		writeErr(w, "cat.cfg 写入失败: "+err.Error())
		return
	}
	if d.Apply != nil {
		d.Apply(catKey, cfg)
	}
	if len(autoUnfollowed) > 0 {
		d.log(1, "猫配置自动切独立："+catKey+"（已关闭跟随位 tools——工具包被手工切换为 "+packID+"）")
	}
	d.log(1, "猫工具包切换："+catKey+" → "+packID)
	writeJSON(w, toolPackResponse{
		OK:             true,
		Cat:            catKey,
		ToolPack:       packID,
		Packs:          d.toolPackOptions(catKey, cfg),
		AutoUnfollowed: autoUnfollowed,
	})
}
