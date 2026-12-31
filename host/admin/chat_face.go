package admin

// 对话页面数据源三件——端点角色 / 模型清单 / 思考强度（主端口条件注册版与 C# Admin 域同源）。
//
// 对齐 C#：BuildApiRoleJson（AdminService.Handlers.cs:303）· BuildApiModelsJsonAsync
// （AdminService.ApiModel.cs:31）· BuildEffortJson / SetEffortJson（AdminService.Handlers.cs:310 / 331）。
// 端点池未绑定 / 无备用端点时对应字段为空串（前端回落占位符——不静默显示假值）。

import (
	"encoding/json"
	"strings"

	"cathome5/host/config"
	"cathome5/host/session"
)

// apiRoleModeItem 运行模式下拉项。
type apiRoleModeItem struct {
	// ModeID 模式身份
	ModeID string `json:"modeId"`
	// EndpointName 端点名称
	EndpointName string `json:"endpointName"`
	// Model 模型名
	Model string `json:"model"`
	// Thinking 思考强度
	Thinking string `json:"thinking"`
	// MountLevel L3挂载档位（0=无：不携带 / 1=普通：仅readme / 2=专家：L3主目录 / 3=精通：L3全目录+skill）
	MountLevel int `json:"mountLevel"`
	// BaseMountId 基础挂载（前文方案身份；"" = 未设——沿用猫自身前文）
	BaseMountId string `json:"baseMountId"`
	// ProjectMount 项目挂载范围（none / readme / project / l2job / full；"" = 完整缺省）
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

// apiRoleEndpointItem 端点别名 → 测试绑定模型清单（运行模式模型下拉候选源）。
type apiRoleEndpointItem struct {
	// EndpointName 端点别名（LLM API 池 displayName）
	EndpointName string `json:"endpointName"`
	// Models 测试绑定模型清单（空数组 = 未绑定）
	Models []string `json:"models"`
}

// apiRolePayload 运行模式标签信息（GET /api/v1/api-role 数据源）。
type apiRolePayload struct {
	// Role 当前角色（主要 / 备用）
	Role string `json:"role"`
	// Active 是否解析到运行模式（false = 无模式，前端回落占位）
	Active bool `json:"active"`
	// ModeID 当前生效模式身份
	ModeID string `json:"modeId"`
	// ModeLabel 当前生效模式计划文本（端点名称：模型：思考——已含本猫调整覆盖）
	ModeLabel string `json:"modeLabel"`
	// EndpointName 当前生效模式端点名称
	EndpointName string `json:"endpointName"`
	// Model 当前生效模型名（已含本猫调整覆盖）
	Model string `json:"model"`
	// Thinking 当前生效思考强度（已含本猫调整覆盖）
	Thinking string `json:"thinking"`
	// MountLevel 当前生效模式 L3挂载档位（0=无：不携带 / 1=普通：仅readme / 2=专家：L3主目录 / 3=精通：L3全目录+skill）
	MountLevel int `json:"mountLevel"`
	// BaseMountId 当前生效模式基础挂载（前文方案身份；"" = 未设）
	BaseMountId string `json:"baseMountId"`
	// ProjectMount 当前生效模式项目挂载范围（none / readme / project / l2job / full；"" = 完整缺省）
	ProjectMount string `json:"projectMount"`
	// ToolPack 当前生效模式工具包（"" = 跟随本猫 cat.cfg.toolPack；"mau" = Mau CLI；其余 = 厂商包 id）
	ToolPack string `json:"toolPack"`
	// ToolPacks 工具包选项（会话页运行模式小窗「工具包」下拉数据源——"" 跟随本猫 + mau + 厂商包）
	ToolPacks []toolPackChoice `json:"toolPacks"`
	// Override 会话级选定模式（modeId；空 = 跟随默认 / 备用角色）
	Override string `json:"override"`
	// CatModeId 本猫独立选定的模式身份（cat.cfg runModeAdjust.ModeID；空 = 未独立）
	CatModeId string `json:"catModeId"`
	// Independent 独立态（true = 本猫有调整或会话级选定；false = 跟随默认 / 备用角色）
	Independent bool `json:"independent"`
	// CatModel 本猫调整模型（对当前生效模式；空 = 未调整）
	CatModel string `json:"catModel"`
	// CatThinking 本猫调整思考（对当前生效模式；空 = 未调整）
	CatThinking string `json:"catThinking"`
	// Modes 运行模式下拉源（全量）
	Modes []apiRoleModeItem `json:"modes"`
	// Endpoints 端点别名 + 测试绑定模型（运行模式模型下拉候选源）
	Endpoints []apiRoleEndpointItem `json:"endpoints"`
	// InjectDirty 生效注入面落后于生效运行模式（前文挂载类字段改了但本会话还是旧注入）——
	// 「已修改，新会话生效」提示 + 「立刻生效」按钮的判据（2026-12-28）
	InjectDirty bool `json:"injectDirty"`
}

// ResolveActiveMode 解析会话当前生效的运行模式——无模式返回 false（调用方回落既有解析）。
//
// 优先级：会话级选定（RunModeOverride）→ 本猫独立选定（cat.cfg → runModeAdjust.ModeID）→ 备用角色
// （EndpointRole 生效且备用模式存在）→ 默认模式；末了按本猫调整（同 modeId 的 模型 / 思考）覆盖（新会话保持）。
func ResolveActiveMode(sess *session.Session, modeStore *config.LlmModeStore) (config.LlmModeConfig, bool) {
	if modeStore == nil {
		return config.LlmModeConfig{}, false
	}
	mode := config.LlmModeConfig{}
	found := false
	if sess != nil {
		if id := sess.RunModeOverride(); id != "" {
			if picked, ok := modeStore.TryGet(id); ok {
				mode, found = picked, true
			}
		}
		if !found {
			if adjustModeID, _, _ := sess.CatRunModeAdjust(); adjustModeID != "" {
				if picked, ok := modeStore.TryGet(adjustModeID); ok {
					mode, found = picked, true
				}
			}
		}
		if !found && sess.APIRoleBackup() {
			if picked, ok := modeStore.ResolveBackup(); ok {
				mode, found = picked, true
			}
		}
	}
	if !found {
		if picked, ok := modeStore.ResolveDefault(); ok {
			mode, found = picked, true
		}
	}
	if !found {
		return config.LlmModeConfig{}, false
	}
	if sess != nil {
		if adjustModeID, adjustModel, adjustThinking := sess.CatRunModeAdjust(); adjustModeID != "" && adjustModeID == mode.ModeID {
			if adjustModel != "" {
				mode.Model = adjustModel
			}
			if normalized := config.NormalizeReasoningEffort(adjustThinking); normalized != "" {
				mode.Thinking = normalized
			}
		}
	}
	return mode, true
}

// BuildAPIRoleJSON 运行模式标签 JSON——GET /api/v1/api-role 数据源（对话页顶栏「现用的运行模式」标签）。
//
// llmStore 可空：非空时附 endpoints（端点别名 → 测试绑定模型），供运行模式模型下拉快速选。
func BuildAPIRoleJSON(sess *session.Session, modeStore *config.LlmModeStore, llmStore *config.LlmAPIStore, injectDirty bool) string {
	role := "主要"
	override := ""
	catModeID := ""
	if sess != nil {
		role = sess.APIRoleText()
		override = sess.RunModeOverride()
		if adjustModeID, _, _ := sess.CatRunModeAdjust(); adjustModeID != "" {
			catModeID = adjustModeID
		}
	}
	payload := apiRolePayload{
		Role:        role,
		Override:    override,
		CatModeId:   catModeID,
		Independent: override != "" || catModeID != "",
		Modes:       []apiRoleModeItem{},
		Endpoints:   []apiRoleEndpointItem{},
		ToolPacks:   toolPackChoices(),
		InjectDirty: injectDirty,
	}
	if modeStore != nil {
		for _, mode := range modeStore.Configs() {
			payload.Modes = append(payload.Modes, apiRoleModeItem{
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
			})
		}
		if active, ok := ResolveActiveMode(sess, modeStore); ok {
			payload.Active = true
			payload.ModeID = active.ModeID
			payload.ModeLabel = active.Label()
			payload.EndpointName = active.EndpointName
			payload.Model = active.Model
			payload.Thinking = active.Thinking
			payload.MountLevel = active.MountLevel
			payload.BaseMountId = active.BaseMountId
			payload.ProjectMount = active.ProjectMount
			payload.ToolPack = active.ToolPack
			if sess != nil {
				if adjustModeID, adjustModel, adjustThinking := sess.CatRunModeAdjust(); adjustModeID != "" && adjustModeID == active.ModeID {
					payload.CatModel = adjustModel
					payload.CatThinking = adjustThinking
				}
			}
		}
	}
	if llmStore != nil {
		for _, cfg := range llmStore.Configs() {
			models := cfg.Models
			if models == nil {
				models = []string{}
			}
			payload.Endpoints = append(payload.Endpoints, apiRoleEndpointItem{EndpointName: cfg.DisplayName, Models: models})
		}
	}
	return jsonText(payload)
}

// InjectDirtyFor 判定「生效注入面落后于当前生效运行模式」——前文挂载类四字段：
// L3挂载 mountLevel / 基础挂载 baseMountId / 项目挂载 projectMount / 工具包 toolPack。
//
// 视图里落盘的注入报告是上次注入时的快照（buildInjectSurfaceEx 产物）；与现在生效模式解析值不一致
// = 已修改未生效（前端「已修改，新会话生效」提示 + 「立刻生效」按钮的判据）。
// 读不到注入报告 / 无生效模式 / 字段缺失（旧报告兼容）→ false（不误报）。
func (d *Deps) InjectDirtyFor(catKey string, sess *session.Session) bool {
	if d == nil || sess == nil || d.LlmModeStore == nil || sess.Views == nil {
		return false
	}
	report := sess.Views.GetInjectReport()
	if report == "" {
		return false
	}
	var rep struct {
		MountLevel   *int    `json:"mountLevel"`
		BaseMountId  *string `json:"baseMountId"`
		ProjectMount *string `json:"projectMount"`
		ToolPack     *string `json:"toolPack"`
	}
	if err := json.Unmarshal([]byte(report), &rep); err != nil {
		return false
	}
	active, ok := ResolveActiveMode(sess, d.LlmModeStore)
	if !ok {
		return false
	}
	cfg, err := config.LoadCatCfg(d.catCfgPath(catKey))
	if err != nil || cfg == nil {
		return false
	}
	if rep.MountLevel != nil && *rep.MountLevel != config.ResolveMountLevelForMode(cfg, &active) {
		return true
	}
	if rep.BaseMountId != nil && strings.TrimSpace(*rep.BaseMountId) != config.ResolveBaseMountIdForMode(&active) {
		return true
	}
	if rep.ProjectMount != nil && *rep.ProjectMount != config.ResolveProjectMountForMode(cfg, &active) {
		return true
	}
	if rep.ToolPack != nil && *rep.ToolPack != config.ResolveToolPackForMode(cfg, &active) {
		return true
	}
	return false
}

// catRunModeAdjustResult 是本猫运行模式调整的写入回执。
type catRunModeAdjustResult struct {
	// OK 受理标志
	OK bool `json:"ok"`
	// ModeID 落盘后的目标模式身份（空 = 已清除调整）
	ModeID string `json:"modeId,omitempty"`
	// Model 落盘后的本猫模型（空 = 跟随模式）
	Model string `json:"model,omitempty"`
	// Thinking 落盘后的本猫思考（空 = 跟随模式）
	Thinking string `json:"thinking,omitempty"`
	// Error 失败原因
	Error string `json:"error,omitempty"`
}

// SetCatRunModeAdjust 写入本猫运行模式调整（对话页右键小窗「本猫调整」/ 下栏「本猫用此方案」）——
// 落 cat.cfg + Apply 实时生效。
//
// modeId 非空 = 本猫独立选定该模式（模型 / 思考可空 = 用模式自身字段）；三字段全空 = 清除本猫独立设置
// （RunModeAdjust=nil，回到跟随）；已是未调整时清除为幂等空操作（不落盘）。
// 新会话保持（cat.cfg 持久；与 session.new 会清掉的会话级选定相反）。
func (d *Deps) SetCatRunModeAdjust(catKey, modeID, model, thinking string) string {
	if catKey == "" || !config.IsSafeCatKey(catKey) {
		return jsonText(catRunModeAdjustResult{OK: false, Error: "cat 参数非法"})
	}
	rawThinking := strings.TrimSpace(thinking)
	normalizedThinking := config.NormalizeReasoningEffort(rawThinking)
	if normalizedThinking == "" && rawThinking != "" {
		return jsonText(catRunModeAdjustResult{OK: false, Error: "thinking 非法（low / high / max / 空）"})
	}
	trimmedModel := strings.TrimSpace(model)
	trimmedModeID := strings.TrimSpace(modeID)
	var adjust *config.RunModeAdjust
	if trimmedModeID != "" || trimmedModel != "" || normalizedThinking != "" {
		parsed := config.ParseGUID(trimmedModeID)
		if parsed == "" || config.IsZeroGUID(parsed) {
			return jsonText(catRunModeAdjustResult{OK: false, Error: "modeId 非法"})
		}
		if d.LlmModeStore == nil {
			return jsonText(catRunModeAdjustResult{OK: false, Error: "模式池未绑定"})
		}
		if _, exists := d.LlmModeStore.TryGet(parsed); !exists {
			return jsonText(catRunModeAdjustResult{OK: false, Error: "模式不存在"})
		}
		adjust = &config.RunModeAdjust{ModeID: parsed, Model: trimmedModel, Thinking: normalizedThinking}
	}
	path := d.catCfgPath(catKey)
	cfg, err := config.LoadCatCfg(path)
	if err != nil || cfg == nil {
		return jsonText(catRunModeAdjustResult{OK: false, Error: "cat.cfg 不存在: " + catKey})
	}
	if adjust == nil && cfg.RunModeAdjust == nil {
		// 已是「未调整」——幂等清除（不重复写盘 / Apply）
		return jsonText(catRunModeAdjustResult{OK: true})
	}
	cfg.RunModeAdjust = adjust
	if err := config.SaveCatCfg(path, cfg); err != nil {
		return jsonText(catRunModeAdjustResult{OK: false, Error: "cat.cfg 写入失败: " + err.Error()})
	}
	if d.Apply != nil {
		d.Apply(catKey, cfg)
	}
	if adjust == nil {
		d.log(1, "本猫运行模式调整已清除："+catKey)
		return jsonText(catRunModeAdjustResult{OK: true})
	}
	d.log(1, "本猫运行模式调整已受理："+catKey+"（"+adjust.ModeID+" 模型="+adjust.Model+" 思考="+adjust.Thinking+"）")
	return jsonText(catRunModeAdjustResult{OK: true, ModeID: adjust.ModeID, Model: adjust.Model, Thinking: adjust.Thinking})
}

// apiModelsPayload 模型清单（字段序对齐 C# BuildApiModelsJsonAsync）。
type apiModelsPayload struct {
	// OK 探取成功
	OK bool `json:"ok"`
	// APIConfigID 目标端点身份
	APIConfigID string `json:"apiConfigId,omitempty"`
	// EndpointName 端点显示名
	EndpointName string `json:"endpointName,omitempty"`
	// Current 端点默认模型
	Current string `json:"current,omitempty"`
	// Models 模型名清单（沿用上游顺序——不排序）
	Models []string `json:"models,omitempty"`
	// Error 失败原因
	Error string `json:"error,omitempty"`
}

// BuildAPIModelsJSON 对话页模型清单 JSON——GET /api/v1/api-models 数据源。
//
// 目标站 = 当前生效端点（角色决定：备用态走备用站）；清单由上游 GET /models 实时探得。
func BuildAPIModelsJSON(store *config.LlmAPIStore, apiConfigID string, roleBackup bool, modelOverride string) string {
	if store == nil {
		return jsonText(apiModelsPayload{OK: false, Error: "配置池未绑定"})
	}
	id := resolveEffectiveConfigID(store, apiConfigID, roleBackup)
	if id == "" {
		return jsonText(apiModelsPayload{OK: false, Error: "当前生效端点未解析（池未绑定或无端点）"})
	}
	cfg, ok := store.TryGet(id)
	if !ok {
		return jsonText(apiModelsPayload{OK: false, Error: "端点配置不存在"})
	}
	modelsURL, _ := deriveProbeURLs(cfg.Endpoint)
	models := probeModelIDs(modelsURL, store.Secret(id))
	if models == nil {
		return jsonText(apiModelsPayload{OK: false, Error: "模型清单探取失败（上游无响应或格式不符）"})
	}
	return jsonText(apiModelsPayload{
		OK:           true,
		APIConfigID:  id,
		EndpointName: cfg.DisplayName,
		Current:      cfg.DefaultModel,
		Models:       models,
	})
}

// probeModelIDs 模型名清单探针——GET {base}/models（带 Bearer Key）；失败返回 nil（不抛）。
func probeModelIDs(url, apiKey string) []string {
	if url == "" {
		return nil
	}
	response := probeGET(url, apiKey)
	if response.Error != "" || response.HTTPStatus != 200 {
		return nil
	}
	var doc any
	if err := json.Unmarshal([]byte(response.Body), &doc); err != nil {
		return nil
	}
	root, isObject := doc.(map[string]any)
	if !isObject {
		return nil
	}
	data, isArray := root["data"].([]any)
	if !isArray {
		return nil
	}
	names := make([]string, 0, len(data))
	for _, raw := range data {
		item, _ := raw.(map[string]any)
		if name := getProbeString(item, "id"); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// effortPayload 思考强度信息（{effort, global}）。
type effortPayload struct {
	// Effort 本猫覆盖（空 = 跟随全局）
	Effort string `json:"effort"`
	// Global 全局值
	Global string `json:"global"`
}

// effortSetPayload 思考强度写入回执（{ok, effort}）。
type effortSetPayload struct {
	// OK 受理标志
	OK bool `json:"ok"`
	// Effort 归一后的覆盖值（空 = 跟随全局）
	Effort string `json:"effort"`
}

// effortFailPayload 思考强度失败回执。
type effortFailPayload struct {
	// OK 恒 false
	OK bool `json:"ok"`
	// Error 失败原因
	Error string `json:"error"`
}

// BuildEffortJSON 思考强度信息 JSON——GET /api/v1/effort 数据源（本猫覆盖 + 全局值）。
func (d *Deps) BuildEffortJSON(catKey string) string {
	effort := ""
	if catKey != "" && config.IsSafeCatKey(catKey) {
		if cfg, err := config.LoadCatCfg(d.catCfgPath(catKey)); err == nil && cfg != nil {
			effort = config.NormalizeReasoningEffort(cfg.ReasoningEffort)
		}
	}
	return jsonText(effortPayload{Effort: effort, Global: d.defaultReasoningEffort()})
}

// SetEffortJSON 思考强度写入——POST /api/v1/effort 数据源（仅本猫覆盖，空 = 清空跟随全局）。
//
// 落盘原子写；运行时生效走既有 Apply 回调（与管理面 cat-config 同通道，不造第二份生效逻辑）。
func (d *Deps) SetEffortJSON(catKey, value string) string {
	if catKey == "" || !config.IsSafeCatKey(catKey) {
		return jsonText(effortFailPayload{OK: false, Error: "cat 参数非法"})
	}
	raw := strings.TrimSpace(value)
	normalized := config.NormalizeReasoningEffort(raw)
	if normalized == "" && raw != "" {
		return jsonText(effortFailPayload{OK: false, Error: "reasoningEffort 非法（low/high/max/空）"})
	}
	path := d.catCfgPath(catKey)
	cfg, err := config.LoadCatCfg(path)
	if err != nil || cfg == nil {
		return jsonText(effortFailPayload{OK: false, Error: "cat.cfg 不存在: " + catKey})
	}
	cfg.ReasoningEffort = normalized
	if err := config.SaveCatCfg(path, cfg); err != nil {
		return jsonText(effortFailPayload{OK: false, Error: "cat.cfg 写入失败: " + err.Error()})
	}
	if d.Apply != nil {
		d.Apply(catKey, cfg)
	}
	note := normalized
	if note == "" {
		note = "跟随全局"
	}
	d.log(1, "思考强度已受理："+catKey+"（"+note+"）")
	return jsonText(effortSetPayload{OK: true, Effort: normalized})
}

// resolvePrimaryConfig 解析主要站配置——猫绑定身份（空 = 默认端点语义；不受会话角色影响）。
func resolvePrimaryConfig(store *config.LlmAPIStore, apiConfigID string) *config.LlmAPIConfig {
	if store == nil {
		return nil
	}
	if config.IsZeroGUID(apiConfigID) {
		return resolveDefaultConfig(store)
	}
	if cfg, ok := store.TryGet(apiConfigID); ok {
		return &cfg
	}
	return nil
}

// resolveDefaultConfig 默认端点（IsDefault 标记）。
func resolveDefaultConfig(store *config.LlmAPIStore) *config.LlmAPIConfig {
	for _, cfg := range store.Configs() {
		if cfg.IsDefault {
			out := cfg
			return &out
		}
	}
	return nil
}

// resolveBackupConfig 备用端点（IsBackup 标记）。
func resolveBackupConfig(store *config.LlmAPIStore) *config.LlmAPIConfig {
	for _, cfg := range store.Configs() {
		if cfg.IsBackup {
			out := cfg
			return &out
		}
	}
	return nil
}

// resolveEffectiveConfigID 当前生效端点的配置身份——角色决定（备用态走备用站；无备用回落主要站）。
func resolveEffectiveConfigID(store *config.LlmAPIStore, apiConfigID string, roleBackup bool) string {
	if store == nil {
		return ""
	}
	if roleBackup {
		if backup := resolveBackupConfig(store); backup != nil {
			return backup.APIConfigID
		}
	}
	if primary := resolvePrimaryConfig(store, apiConfigID); primary != nil {
		return primary.APIConfigID
	}
	return ""
}
