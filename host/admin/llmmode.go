package admin

import (
	"encoding/json"
	"net/http"
	"strings"

	"cathome5/host/config"
	"cathome5/host/toolpack"
)

// 运行模式（Run Mode）管理面——端点名称 + 模型 + 思考 的打包配置池。
//
// 默认 / 备用标记在模式上（原 LLM API 池的默认 / 备用列迁入）；
// 猫会话页顶栏「现用的运行模式」即本池的生效项（默认 / 备用 / 会话级选定）。

// llmModeItem 是运行模式列表项。
type llmModeItem struct {
	// ModeID 模式身份
	ModeID string `json:"modeId"`
	// EndpointName 端点名称（LLM API 池的 displayName）
	EndpointName string `json:"endpointName"`
	// Model 模型名
	Model string `json:"model"`
	// Thinking 思考强度（low / high / max）
	Thinking string `json:"thinking"`
	// MountLevel L3挂载档位（0=无：不携带 / 1=普通：仅readme / 2=专家：L3主目录 / 3=精通：L3全目录+skill）
	MountLevel int `json:"mountLevel"`
	// BaseMountId 基础挂载（前文方案身份；"" = 未设——沿用猫自身前文）
	BaseMountId string `json:"baseMountId"`
	// ProjectMount 项目挂载范围（none / project / l2job / full；"" = 完整缺省）
	ProjectMount string `json:"projectMount"`
	// ToolPack 工具包（"" = 跟随本猫 cat.cfg.toolPack；"mau" = Mau CLI；其余 = 厂商包 id）
	ToolPack string `json:"toolPack"`
	// Label 模式计划文本（端点名称：模型：思考）
	Label string `json:"label"`
	// IsDefault 默认模式标记
	IsDefault bool `json:"isDefault"`
	// IsBackup 备用模式标记
	IsBackup bool `json:"isBackup"`
}

// toolPackChoice 工具包选项（llm-modes 响应 toolPacks / 会话页小窗共用）——
// "" = 跟随本猫 cat.cfg.toolPack；"mau" = Mau CLI；其余 = 厂商包 id。
type toolPackChoice struct {
	// ID 工具包 id（"" = 跟随本猫）
	ID string `json:"id"`
	// Name 展示名
	Name string `json:"name"`
}

// toolPackChoices 工具包可选清单——首项「跟随本猫」("")，其后 Mau CLI + 各厂商包（文件序）。
func toolPackChoices() []toolPackChoice {
	packs := toolpack.Packs()
	out := make([]toolPackChoice, 0, 2+len(packs))
	out = append(out, toolPackChoice{ID: "", Name: "跟随本猫"})
	out = append(out, toolPackChoice{ID: toolpack.MauID, Name: "Mau CLI"})
	for _, p := range packs {
		out = append(out, toolPackChoice{ID: p.ID, Name: p.Name})
	}
	return out
}

// llmModeListResponse 是 GET /api/v1/llm-modes 的响应体。
type llmModeListResponse struct {
	// Version 协议版本（恒 1）
	Version int `json:"version"`
	// Items 模式列表
	Items []llmModeItem `json:"items"`
	// ToolPacks 工具包选项（配置页「工具包」列 + 添加表单下拉数据源）
	ToolPacks []toolPackChoice `json:"toolPacks"`
}

// llmModeSaveResponse 是新建 / 编辑 / 删除 / 默认 / 备用的回执。
type llmModeSaveResponse struct {
	// OK 受理标志
	OK bool `json:"ok"`
	// ModeID 目标模式身份
	ModeID string `json:"modeId"`
}

// modeItemOf 把模式配置转成列表项。
func modeItemOf(mode config.LlmModeConfig) llmModeItem {
	return llmModeItem{
		ModeID:       mode.ModeID,
		EndpointName: mode.EndpointName,
		Model:        mode.Model,
		Thinking:     mode.Thinking,
		MountLevel:   mode.MountLevel,
		BaseMountId:  mode.BaseMountId,
		ProjectMount: mode.ProjectMount,
		ToolPack:     mode.ToolPack,
		Label:        mode.Label(),
		IsDefault:    mode.IsDefault,
		IsBackup:     mode.IsBackup,
	}
}

// EnsureDefaultMode 生成默认模式计划（只在模式文件从未存在过且池为空时）——
// 默认端点名称 + 其 defaultModel + 全局思考强度（空 / 非法回落 high）。
// 返回是否真的生成并落盘。
func (d *Deps) EnsureDefaultMode() bool {
	if d == nil || d.LlmModeStore == nil || !d.LlmModeStore.NeedsSeed() {
		return false
	}
	endpointName := ""
	model := ""
	if d.LLMStore != nil {
		if cfg, ok := d.LLMStore.ResolveDefault(); ok {
			endpointName = cfg.DisplayName
			model = cfg.DefaultModel
		}
	}
	// 思考强度由运行模式自身承载（全局 llm.reasoning_effort 已退役）——默认模式 seed 固定 high。
	effort := "high"
	if !d.LlmModeStore.EnsureSeed(endpointName, model, effort) {
		return false
	}
	d.log(1, "运行模式已生成默认模式计划："+endpointName+"："+model+"："+effort)
	return true
}

// handleLlmModesGet 服务 GET /api/v1/llm-modes——模式池列表。
func (d *Deps) handleLlmModesGet(w http.ResponseWriter, r *http.Request) {
	d.EnsureDefaultMode()
	items := make([]llmModeItem, 0, 4)
	if d.LlmModeStore != nil {
		for _, mode := range d.LlmModeStore.Configs() {
			items = append(items, modeItemOf(mode))
		}
	}
	writeJSON(w, llmModeListResponse{Version: 1, Items: items, ToolPacks: toolPackChoices()})
}

// parseModeFields 从请求体解析三字段并校验——端点名称须存在于 LLM API 池、模型非空、思考合法。
func (d *Deps) parseModeFields(fields map[string]json.RawMessage) (config.LlmModeConfig, string) {
	endpointName := strings.TrimSpace(fieldString(fields, "endpointName"))
	model := strings.TrimSpace(fieldString(fields, "model"))
	thinking := config.NormalizeReasoningEffort(fieldString(fields, "thinking"))
	if endpointName == "" {
		return config.LlmModeConfig{}, "endpointName 为空"
	}
	if model == "" {
		return config.LlmModeConfig{}, "model 为空"
	}
	if thinking == "" {
		return config.LlmModeConfig{}, "thinking 非法（low / high / max）"
	}
	if d.LLMStore != nil {
		if _, ok := d.LLMStore.FindByDisplayName(endpointName); !ok {
			return config.LlmModeConfig{}, "端点名称不存在于 LLM API 池：" + endpointName
		}
	}
	mountLevel := 0
	if raw, present := fields["mountLevel"]; present && len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &mountLevel); err != nil || mountLevel < 0 || mountLevel > config.MountLevelMaster {
			return config.LlmModeConfig{}, "mountLevel 非法（0 无 / 1 普通 / 2 专家 / 3 精通）"
		}
	}
	baseMountId := strings.TrimSpace(fieldString(fields, "baseMountId"))
	if baseMountId != "" {
		if _, ok := config.FindInjectProfile(d.DataRoot, baseMountId); !ok {
			return config.LlmModeConfig{}, "基础挂载方案不存在：" + baseMountId
		}
	}
	projectMount := strings.ToLower(strings.TrimSpace(fieldString(fields, "projectMount")))
	if projectMount != "" {
		if config.NormalizeProjectMount(projectMount) == "" {
			return config.LlmModeConfig{}, "projectMount 非法（none / readme / project / l2job / full）"
		}
	}
	toolPack := strings.ToLower(strings.TrimSpace(fieldString(fields, "toolPack")))
	if toolPack != "" && !toolpack.Known(toolPack) {
		return config.LlmModeConfig{}, "toolPack 非法（mau 或已登记厂商包）"
	}
	return config.LlmModeConfig{
		SchemaVersion: 1,
		EndpointName:  endpointName,
		Model:         model,
		Thinking:      thinking,
		MountLevel:    mountLevel,
		BaseMountId:   baseMountId,
		ProjectMount:  projectMount,
		ToolPack:      toolPack,
	}, ""
}

// handleLlmModesPost 服务 POST /api/v1/llm-modes——新增模式。
//
// 空提交（endpointName / model 皆空）= 复制默认模式（三字段与默认模式一模一样）。
func (d *Deps) handleLlmModesPost(w http.ResponseWriter, r *http.Request) {
	fields, ok := readBodyFields(r)
	if !ok {
		writeErr(w, "body 非 JSON")
		return
	}
	rawEndpoint := strings.TrimSpace(fieldString(fields, "endpointName"))
	rawModel := strings.TrimSpace(fieldString(fields, "model"))
	if rawEndpoint == "" && rawModel == "" {
		if d.LlmModeStore == nil {
			writeErr(w, "模式池未绑定")
			return
		}
		def, hasDefault := d.LlmModeStore.ResolveDefault()
		if !hasDefault {
			writeErr(w, "运行模式池为空——无可复制的默认模式")
			return
		}
		cfg := config.LlmModeConfig{
			SchemaVersion: 1,
			ModeID:        newGUID(),
			EndpointName:  def.EndpointName,
			Model:         def.Model,
			Thinking:      def.Thinking,
			MountLevel:    def.MountLevel,
			BaseMountId:   def.BaseMountId,
			ProjectMount:  def.ProjectMount,
			ToolPack:      def.ToolPack,
		}
		if err := d.LlmModeStore.Save(cfg); err != nil {
			writeErr(w, err.Error())
			return
		}
		d.log(1, "运行模式新增（复制默认模式）："+cfg.Label()+"（"+cfg.ModeID+"）")
		writeJSON(w, llmModeSaveResponse{OK: true, ModeID: cfg.ModeID})
		return
	}
	cfg, errMsg := d.parseModeFields(fields)
	if errMsg != "" {
		writeErr(w, errMsg)
		return
	}
	if d.LlmModeStore == nil {
		writeErr(w, "模式池未绑定")
		return
	}
	cfg.ModeID = newGUID()
	if err := d.LlmModeStore.Save(cfg); err != nil {
		writeErr(w, err.Error())
		return
	}
	d.log(1, "运行模式新增："+cfg.Label()+"（"+cfg.ModeID+"）")
	writeJSON(w, llmModeSaveResponse{OK: true, ModeID: cfg.ModeID})
}

// handleLlmModesEdit 服务 POST /api/v1/llm-modes/edit——编辑模式（默认 / 备用标记保留）。
func (d *Deps) handleLlmModesEdit(w http.ResponseWriter, r *http.Request) {
	fields, ok := readBodyFields(r)
	if !ok {
		writeErr(w, "body 非 JSON")
		return
	}
	parsed := config.ParseGUID(fieldString(fields, "modeId"))
	if parsed == "" || config.IsZeroGUID(parsed) {
		writeErr(w, "modeId 非法")
		return
	}
	cfg, errMsg := d.parseModeFields(fields)
	if errMsg != "" {
		writeErr(w, errMsg)
		return
	}
	if d.LlmModeStore == nil {
		writeErr(w, "模式池未绑定")
		return
	}
	if _, exists := d.LlmModeStore.TryGet(parsed); !exists {
		writeErr(w, "模式不存在")
		return
	}
	cfg.ModeID = parsed
	before := d.SnapshotActiveModes()
	if err := d.LlmModeStore.Save(cfg); err != nil {
		writeErr(w, err.Error())
		return
	}
	d.log(1, "运行模式已更新："+cfg.Label()+"（"+parsed+"）")
	d.ReapplyInjectEmptyCatsChanged(before)
	writeJSON(w, llmModeSaveResponse{OK: true, ModeID: parsed})
}

// handleLlmModesDelete 服务 POST /api/v1/llm-modes/delete——删除模式。
func (d *Deps) handleLlmModesDelete(w http.ResponseWriter, r *http.Request) {
	fields, ok := readBodyFields(r)
	if !ok {
		writeErr(w, "body 非 JSON")
		return
	}
	parsed := config.ParseGUID(fieldString(fields, "modeId"))
	if parsed == "" || config.IsZeroGUID(parsed) {
		writeErr(w, "modeId 非法")
		return
	}
	if d.LlmModeStore == nil {
		writeErr(w, "模式池未绑定")
		return
	}
	before := d.SnapshotActiveModes()
	if !d.LlmModeStore.Delete(parsed) {
		writeErr(w, "模式不存在")
		return
	}
	d.log(1, "运行模式已删除："+parsed)
	d.ReapplyInjectEmptyCatsChanged(before)
	writeJSON(w, llmModeSaveResponse{OK: true, ModeID: parsed})
}

// handleLlmModesDefault 服务 POST /api/v1/llm-modes/default——设为默认模式（唯一默认）。
func (d *Deps) handleLlmModesDefault(w http.ResponseWriter, r *http.Request) {
	fields, ok := readBodyFields(r)
	if !ok {
		writeErr(w, "body 非 JSON")
		return
	}
	parsed := config.ParseGUID(fieldString(fields, "modeId"))
	if parsed == "" || config.IsZeroGUID(parsed) {
		writeErr(w, "modeId 非法")
		return
	}
	if d.LlmModeStore == nil {
		writeErr(w, "模式池未绑定")
		return
	}
	before := d.SnapshotActiveModes()
	if !d.LlmModeStore.SetDefault(parsed) {
		writeErr(w, "模式不存在")
		return
	}
	d.log(1, "运行模式已设为默认："+parsed)
	d.ReapplyInjectEmptyCatsChanged(before)
	writeJSON(w, okResponse{OK: true})
}

// handleLlmModesBackup 服务 POST /api/v1/llm-modes/backup——设为 / 取消备用模式（唯一备用）。
func (d *Deps) handleLlmModesBackup(w http.ResponseWriter, r *http.Request) {
	fields, ok := readBodyFields(r)
	if !ok {
		writeErr(w, "body 非 JSON")
		return
	}
	raw := fieldString(fields, "modeId")
	parsed := ""
	if raw != "" {
		parsed = config.ParseGUID(raw)
		if parsed == "" {
			writeErr(w, "modeId 非法")
			return
		}
	}
	if d.LlmModeStore == nil {
		writeErr(w, "模式池未绑定")
		return
	}
	before := d.SnapshotActiveModes()
	if !d.LlmModeStore.SetBackup(parsed) {
		writeErr(w, "模式不存在或已是默认模式（默认与备用互斥）")
		return
	}
	if parsed == "" {
		d.log(1, "运行模式已取消备用")
	} else {
		d.log(1, "运行模式已设为备用："+parsed)
	}
	d.ReapplyInjectEmptyCatsChanged(before)
	writeJSON(w, okResponse{OK: true})
}
