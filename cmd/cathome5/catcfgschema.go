package main

import (
	"strconv"
	"strings"
	"unicode/utf16"

	"cathome5/host/config"
	"cathome5/host/toolpack"
	"cathome5/host/toolpool"
)

// ── cat.cfg 字段规格表（A466）──
//
// 字段知识唯一数据源——展示（formatCatCfg）/ set 分派（catCfgSet）/ 可用字段清单
// （catCfgFieldNamesText）全部由 catCfgFields 派生。新增字段 = 本表 +1 条 + config.CatCfg
// 字段 +1（一致性哨兵 TestCatCfgFieldsMatchStruct 对账）。

// catCfgFieldSpec 一条 = 一个可写字段（名字 + 读展示 + 写校验）。
type catCfgFieldSpec struct {
	// Name 字段名（cat.cfg 键名）
	Name string
	// Read 读→展示文本（formatCatCfg 逐字段行）
	Read func(cfg *config.CatCfg) string
	// Write 写——校验 + 就地写入（成功返 applied 文本；失败返错误文本）
	Write func(r *commandRouter, cfg *config.CatCfg, value, id string) (applied string, errText string)
	// Immediate 写入后立即生效（apiConfigId——LLM 端点切换）
	Immediate bool
}

// catCfgFields 字段规格表——顺序即 formatCatCfg 输出顺序。
var catCfgFields = []catCfgFieldSpec{
	{Name: "displayName", Read: readCatCfgDisplayName, Write: writeCatCfgDisplayName},
	{Name: "type", Read: readCatCfgType, Write: writeCatCfgType},
	{Name: "apiConfigId", Read: readCatCfgAPIConfigID, Write: writeCatCfgAPIConfigID, Immediate: true},
	{Name: "persona", Read: readCatCfgPersona, Write: writeCatCfgPersona},
	{Name: "toolNames", Read: readCatCfgToolNames, Write: writeCatCfgToolNames},
	{Name: "injectList", Read: readCatCfgInjectList, Write: writeCatCfgInjectList},
	{Name: "projectMount", Read: readCatCfgProjectMount, Write: writeCatCfgProjectMount},
	{Name: "projectMountExpert", Read: readCatCfgProjectMountExpert, Write: writeCatCfgProjectMountExpert},
	{Name: "projectMountAt", Read: readCatCfgProjectMountAt, Write: writeCatCfgProjectMountAt},
	{Name: "mountAuto", Read: readCatCfgMountAuto, Write: writeCatCfgMountAuto},
	{Name: "packs", Read: readCatCfgPacks, Write: writeCatCfgPacks},
	{Name: "enabledRoots", Read: readCatCfgEnabledRoots, Write: writeCatCfgEnabledRoots},
	{Name: "dbLibs", Read: readCatCfgDBLibs, Write: writeCatCfgDBLibs},
	{Name: "userInjectIdleOnly", Read: readCatCfgUserInjectIdleOnly, Write: writeCatCfgUserInjectIdleOnly},
	{Name: "appearanceId", Read: readCatCfgAppearanceID, Write: writeCatCfgAppearanceID},
	{Name: "reasoningEffort", Read: readCatCfgReasoningEffort, Write: writeCatCfgReasoningEffort},
	{Name: "cacheKey", Read: readCatCfgCacheKey, Write: writeCatCfgCacheKey},
	{Name: "followDefaultTools", Read: readCatCfgFollowDefaultTools, Write: writeCatCfgFollowDefaultTools},
	{Name: "followDefaultInject", Read: readCatCfgFollowDefaultInject, Write: writeCatCfgFollowDefaultInject},
	{Name: "followDefaultRoots", Read: readCatCfgFollowDefaultRoots, Write: writeCatCfgFollowDefaultRoots},
	{Name: "toolPack", Read: readCatCfgToolPack, Write: writeCatCfgToolPack},
	{Name: "themeColor", Read: readCatCfgThemeColor, Write: writeCatCfgThemeColor},
}

// findCatCfgField 字段规格查表——名字精确匹配（nil = 无此字段）。
func findCatCfgField(name string) *catCfgFieldSpec {
	for i := range catCfgFields {
		if catCfgFields[i].Name == name {
			return &catCfgFields[i]
		}
	}
	return nil
}

// catCfgFieldNamesText 可用字段清单文本（/ 分隔）——set 非法字段回执用，由规格表派生。
func catCfgFieldNamesText() string {
	names := make([]string, 0, len(catCfgFields))
	for i := range catCfgFields {
		names = append(names, catCfgFields[i].Name)
	}
	return strings.Join(names, "/")
}

// readCatCfgDisplayName displayName 展示。
func readCatCfgDisplayName(cfg *config.CatCfg) string { return cfg.DisplayName }

// readCatCfgType type 展示（空 → （空））。
func readCatCfgType(cfg *config.CatCfg) string {
	if cfg.Type == "" {
		return "（空）"
	}
	return cfg.Type
}

// readCatCfgAPIConfigID apiConfigId 展示。
func readCatCfgAPIConfigID(cfg *config.CatCfg) string { return cfg.APIConfigID }

// readCatCfgPersona persona 展示。
func readCatCfgPersona(cfg *config.CatCfg) string { return cfg.Persona }

// readCatCfgToolNames toolNames 展示。
func readCatCfgToolNames(cfg *config.CatCfg) string { return cfg.ToolNames }

// readCatCfgInjectList injectList 展示（逗号清单）。
func readCatCfgInjectList(cfg *config.CatCfg) string { return strings.Join(cfg.InjectList, ",") }

// readCatCfgProjectMount projectMount 展示（空 → （未挂载））。
func readCatCfgProjectMount(cfg *config.CatCfg) string {
	if cfg.ProjectMount == "" {
		return "（未挂载）"
	}
	return cfg.ProjectMount
}

// readCatCfgProjectMountExpert projectMountExpert 展示。
func readCatCfgProjectMountExpert(cfg *config.CatCfg) string {
	return boolText(cfg.ProjectMountExpert)
}

// readCatCfgProjectMountAt projectMountAt 展示（Unix 毫秒；0 = 不计时）。
func readCatCfgProjectMountAt(cfg *config.CatCfg) string {
	return strconv.FormatInt(cfg.ProjectMountAt, 10)
}

// readCatCfgMountAuto mountAuto 展示。
func readCatCfgMountAuto(cfg *config.CatCfg) string { return boolText(cfg.MountAuto) }

// readCatCfgPacks packs 展示（逗号清单）。
func readCatCfgPacks(cfg *config.CatCfg) string { return strings.Join(cfg.Packs, ",") }

// readCatCfgEnabledRoots enabledRoots 展示（逗号清单）。
func readCatCfgEnabledRoots(cfg *config.CatCfg) string { return strings.Join(cfg.EnabledRoots, ",") }

// readCatCfgDBLibs dbLibs 展示（逗号清单）。
func readCatCfgDBLibs(cfg *config.CatCfg) string { return strings.Join(cfg.DBLibs, ",") }

// readCatCfgUserInjectIdleOnly userInjectIdleOnly 展示。
func readCatCfgUserInjectIdleOnly(cfg *config.CatCfg) string {
	return boolText(cfg.UserInjectIdleOnly)
}

// readCatCfgAppearanceID appearanceId 展示。
func readCatCfgAppearanceID(cfg *config.CatCfg) string { return cfg.AppearanceID }

// readCatCfgReasoningEffort reasoningEffort 展示（空 → （跟随全局））。
func readCatCfgReasoningEffort(cfg *config.CatCfg) string {
	if cfg.ReasoningEffort == "" {
		return "（跟随全局）"
	}
	return cfg.ReasoningEffort
}

// readCatCfgCacheKey cacheKey 展示（空 → （空——用猫 id））。
func readCatCfgCacheKey(cfg *config.CatCfg) string { return cfg.CacheKey }

// readCatCfgFollowDefaultTools followDefaultTools 展示。
func readCatCfgFollowDefaultTools(cfg *config.CatCfg) string {
	return boolText(cfg.FollowDefaultTools)
}

// readCatCfgFollowDefaultInject followDefaultInject 展示。
func readCatCfgFollowDefaultInject(cfg *config.CatCfg) string {
	return boolText(cfg.FollowDefaultInject)
}

// readCatCfgFollowDefaultRoots followDefaultRoots 展示。
func readCatCfgFollowDefaultRoots(cfg *config.CatCfg) string {
	return boolText(cfg.FollowDefaultRoots)
}

// readCatCfgToolPack toolPack 展示（空 → mau 模式；未知值同样按 mau 读面）。
func readCatCfgToolPack(cfg *config.CatCfg) string { return toolpack.Effective(cfg.ToolPack) }

// readCatCfgThemeColor themeColor 展示。
func readCatCfgThemeColor(cfg *config.CatCfg) string { return strconv.Itoa(cfg.ThemeColor) }

// writeCatCfgDisplayName displayName 写——非空。
func writeCatCfgDisplayName(r *commandRouter, cfg *config.CatCfg, value, id string) (string, string) {
	if value == "" {
		return "", "displayName 不能为空"
	}
	cfg.DisplayName = value
	return "displayName=" + value, ""
}

// writeCatCfgType type 写——Trim；空 = 清空。
func writeCatCfgType(r *commandRouter, cfg *config.CatCfg, value, id string) (string, string) {
	cfg.Type = strings.TrimSpace(value)
	if cfg.Type != "" {
		return "type=" + cfg.Type, ""
	}
	return "type=（已清空）", ""
}

// writeCatCfgAPIConfigID apiConfigId 写——空 / 全零 = 默认端点；非空须 GUID。
func writeCatCfgAPIConfigID(r *commandRouter, cfg *config.CatCfg, value, id string) (string, string) {
	trimmed := strings.TrimSpace(value)
	normalized := config.ZeroGUIDText
	if trimmed != "" && !config.IsZeroGUID(trimmed) {
		parsed := config.ParseGUID(trimmed)
		if parsed == "" {
			return "", "apiConfigId 非法: " + trimmed + "（空=默认端点）"
		}
		normalized = parsed
	}
	cfg.APIConfigID = normalized
	return "apiConfigId=" + normalized, ""
}

// writeCatCfgPersona persona 写——原文整段。
func writeCatCfgPersona(r *commandRouter, cfg *config.CatCfg, value, id string) (string, string) {
	cfg.Persona = value
	return "persona（" + strconv.Itoa(len(utf16.Encode([]rune(value)))) + " 字符）", ""
}

// writeCatCfgToolNames toolNames 写——池外 / 受限名单剔除并出声；显式空置 toolsEmpty。
func writeCatCfgToolNames(r *commandRouter, cfg *config.CatCfg, value, id string) (string, string) {
	old := map[string]bool{}
	for _, name := range toolpool.SplitToolNameList(cfg.ToolNames) {
		old[name] = true
	}
	valid := value
	removed := []string{}
	if r.ValidateToolNames != nil {
		valid, removed = r.ValidateToolNames(value)
	}
	kept := make([]string, 0, 8)
	blocked := []string{}
	for _, name := range toolpool.SplitToolNameList(valid) {
		// 受限名单只拦新增（现值已持有的保留——一次无关字段保存不静默夺权）
		if toolpool.IsBlockedToolName(name) && !old[name] {
			blocked = append(blocked, name)
			continue
		}
		kept = append(kept, name)
	}
	prevToolNames := cfg.ToolNames
	prevToolsEmpty := cfg.ToolsEmpty
	cfg.ToolNames = strings.Join(kept, ",")
	// 显式空 = 一件工具都不要（不回落全量保底）；非空清标记
	cfg.ToolsEmpty = cfg.ToolNames == ""
	applied := "toolNames=" + cfg.ToolNames
	if cfg.ToolsEmpty {
		applied += "（空——本猫不含任何可配置工具）"
	}
	// 自动独立——清单真的变了即视为本猫独立意图，关闭跟随位（防下一次模板广播覆盖回去）
	if (cfg.ToolNames != prevToolNames || cfg.ToolsEmpty != prevToolsEmpty) && cfg.FollowDefaultTools {
		cfg.FollowDefaultTools = false
		applied += "｜已自动切独立（followDefaultTools=false——清单被显式改写）"
	}
	if len(removed) > 0 {
		applied += "｜⚠️ 已剔除池外工具名 " + strconv.Itoa(len(removed)) + " 个：" + strings.Join(removed, ",")
	}
	if len(blocked) > 0 {
		applied += "｜⚠️ 已剔除受限工具名 " + strconv.Itoa(len(blocked)) + " 个：" + strings.Join(blocked, ",")
	}
	return applied, ""
}

// writeCatCfgInjectList injectList 写——路径合法性过滤（非法项剔除记 L2）。
func writeCatCfgInjectList(r *commandRouter, cfg *config.CatCfg, value, id string) (string, string) {
	paths := splitInjectList(value)
	if r.FilterInjectPaths != nil {
		paths = r.FilterInjectPaths(paths)
	} else {
		kept := make([]string, 0, len(paths))
		for _, path := range paths {
			if config.IsValidInjectPath(path) {
				kept = append(kept, path)
			}
		}
		paths = kept
	}
	prevInject := cfg.InjectList
	cfg.InjectList = paths
	applied := "injectList=" + strings.Join(paths, ",")
	// 自动独立——注入清单真的变了即关闭跟随位（防模板广播覆盖）
	if !sameStringArray(paths, prevInject) && cfg.FollowDefaultInject {
		cfg.FollowDefaultInject = false
		applied += "｜已自动切独立（followDefaultInject=false——清单被显式改写）"
	}
	return applied, ""
}

// writeCatCfgProjectMount projectMount 写——当前挂载项目名（空 = 取消挂载；挂载期清单由挂载面重建）。
func writeCatCfgProjectMount(r *commandRouter, cfg *config.CatCfg, value, id string) (string, string) {
	mount := strings.TrimSpace(value)
	cfg.ProjectMount = mount
	if mount == "" {
		return "projectMount=（已取消挂载）", ""
	}
	return "projectMount=" + mount, ""
}

// writeCatCfgProjectMountExpert projectMountExpert 写——true / false（专家模式兼容位）。
func writeCatCfgProjectMountExpert(r *commandRouter, cfg *config.CatCfg, value, id string) (string, string) {
	on, errText := parseCfgBool("projectMountExpert", value)
	if errText != "" {
		return "", errText
	}
	cfg.ProjectMountExpert = on
	return "projectMountExpert=" + boolText(on), ""
}

// writeCatCfgProjectMountAt projectMountAt 写——Unix 毫秒（非负整数）。
func writeCatCfgProjectMountAt(r *commandRouter, cfg *config.CatCfg, value, id string) (string, string) {
	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || parsed < 0 {
		return "", "projectMountAt 非法值: " + value + "（非负整数毫秒）"
	}
	cfg.ProjectMountAt = parsed
	return "projectMountAt=" + strconv.FormatInt(parsed, 10), ""
}

// writeCatCfgMountAuto mountAuto 写——true / false（自动识别开关）。
func writeCatCfgMountAuto(r *commandRouter, cfg *config.CatCfg, value, id string) (string, string) {
	on, errText := parseCfgBool("mountAuto", value)
	if errText != "" {
		return "", errText
	}
	cfg.MountAuto = on
	return "mountAuto=" + boolText(on), ""
}

// writeCatCfgPacks packs 写——逗号清单。
func writeCatCfgPacks(r *commandRouter, cfg *config.CatCfg, value, id string) (string, string) {
	cfg.Packs = splitCfgList(value)
	return "packs=" + strings.Join(cfg.Packs, ","), ""
}

// writeCatCfgEnabledRoots enabledRoots 写——根池白名单（池外剔除出声）。
func writeCatCfgEnabledRoots(r *commandRouter, cfg *config.CatCfg, value, id string) (string, string) {
	ids := splitCfgList(value)
	kept := []string{}
	removed := []string{}
	poolUnavailable := false
	if r.ValidateEnabledRoots != nil {
		kept, removed, poolUnavailable = r.ValidateEnabledRoots(ids)
	} else {
		kept = append(kept, ids...)
	}
	prevRoots := cfg.EnabledRoots
	cfg.EnabledRoots = kept
	applied := "enabledRoots=" + strings.Join(kept, ",")
	// 自动独立——受控根真的变了即关闭跟随位（防模板广播覆盖）
	if !sameStringArray(kept, prevRoots) && cfg.FollowDefaultRoots {
		cfg.FollowDefaultRoots = false
		applied += "｜已自动切独立（followDefaultRoots=false——根清单被显式改写）"
	}
	if len(removed) > 0 {
		applied += "｜⚠️ 已剔除池外根 id " + strconv.Itoa(len(removed)) + " 个：" + strings.Join(removed, ",")
	}
	if poolUnavailable {
		applied += "｜⚠️ 全局根池不可用——白名单按空处理（仅常驻根可用）"
	}
	return applied, ""
}

// writeCatCfgDBLibs dbLibs 写——库白名单（逗号清单）。
func writeCatCfgDBLibs(r *commandRouter, cfg *config.CatCfg, value, id string) (string, string) {
	cfg.DBLibs = splitCfgList(value)
	return "dbLibs=" + strings.Join(cfg.DBLibs, ","), ""
}

// writeCatCfgUserInjectIdleOnly userInjectIdleOnly 写——true / false。
func writeCatCfgUserInjectIdleOnly(r *commandRouter, cfg *config.CatCfg, value, id string) (string, string) {
	on, errText := parseCfgBool("userInjectIdleOnly", value)
	if errText != "" {
		return "", errText
	}
	cfg.UserInjectIdleOnly = on
	return "userInjectIdleOnly=" + boolText(on), ""
}

// writeCatCfgAppearanceID appearanceId 写——空 / 全零 = 跟随默认外观；非零须 GUID。
func writeCatCfgAppearanceID(r *commandRouter, cfg *config.CatCfg, value, id string) (string, string) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || config.IsZeroGUID(trimmed) {
		cfg.AppearanceID = config.ZeroGUIDText
		return "appearanceId=（跟随默认外观）", ""
	}
	parsed := config.ParseGUID(trimmed)
	if parsed == "" {
		return "", "appearanceId 非法值: " + value + "（GUID 或空）"
	}
	cfg.AppearanceID = parsed
	return "appearanceId=" + parsed, ""
}

// writeCatCfgReasoningEffort reasoningEffort 写——空=跟随全局；白名单 low / high / max。
func writeCatCfgReasoningEffort(r *commandRouter, cfg *config.CatCfg, value, id string) (string, string) {
	raw := strings.TrimSpace(value)
	normalized := config.NormalizeReasoningEffort(raw)
	if normalized == "" && raw != "" {
		return "", "reasoningEffort 非法值: " + value + "（low/high/max/空）"
	}
	cfg.ReasoningEffort = normalized
	applied := "reasoningEffort=（跟随全局）"
	if normalized != "" {
		applied = "reasoningEffort=" + normalized
	}
	return applied, ""
}

// writeCatCfgCacheKey cacheKey 写——空 = 用猫 id；非法字符拒绝。
func writeCatCfgCacheKey(r *commandRouter, cfg *config.CatCfg, value, id string) (string, string) {
	trimmed := strings.TrimSpace(value)
	if trimmed != "" && !config.IsSafeCatKey(trimmed) {
		return "", "cacheKey 非法: " + trimmed + "（空 = 用猫 id）"
	}
	cfg.CacheKey = trimmed
	applied := "cacheKey=（空——用猫 id）"
	if trimmed != "" {
		applied = "cacheKey=" + trimmed
	}
	return applied, ""
}

// writeCatCfgFollowDefaultTools followDefaultTools 写——点亮即同步模板工具清单；熄灭只改开关。
func writeCatCfgFollowDefaultTools(r *commandRouter, cfg *config.CatCfg, value, id string) (string, string) {
	on, errText := parseCfgBool("followDefaultTools", value)
	if errText != "" {
		return "", errText
	}
	cfg.FollowDefaultTools = on
	applied := "followDefaultTools=" + boolText(on)
	if on {
		tpl, tplErr := r.loadCatDefaultTemplate()
		if tplErr != nil {
			applied += "｜⚠️ 默认模板不存在——开关已置，工具清单未同步"
		} else {
			valid := tpl.DefaultToolNames
			removed := []string{}
			if r.ValidateToolNames != nil {
				valid, removed = r.ValidateToolNames(valid)
			}
			cfg.ToolNames = valid
			cfg.ToolsEmpty = strings.TrimSpace(cfg.ToolNames) == ""
			applied += "｜工具清单已同步模板（" + strconv.Itoa(len(toolpool.SplitToolNameList(cfg.ToolNames))) + " 件）"
			if len(removed) > 0 {
				applied += "｜⚠️ 已剔除池外工具名 " + strconv.Itoa(len(removed)) + " 个：" + strings.Join(removed, ",")
			}
		}
	}
	return applied, ""
}

// writeCatCfgFollowDefaultInject followDefaultInject 写——点亮即同步模板「启用集」；熄灭只改开关。
func writeCatCfgFollowDefaultInject(r *commandRouter, cfg *config.CatCfg, value, id string) (string, string) {
	on, errText := parseCfgBool("followDefaultInject", value)
	if errText != "" {
		return "", errText
	}
	cfg.FollowDefaultInject = on
	applied := "followDefaultInject=" + boolText(on)
	if on {
		tpl, tplErr := r.loadCatDefaultTemplate()
		if tplErr != nil {
			applied += "｜⚠️ 默认模板不存在——开关已置，前文注入未同步"
		} else {
			cfg.InjectList = config.ResolveTplEnabledInject(tpl)
			applied += "｜前文注入已同步模板启用集（" + strconv.Itoa(len(cfg.InjectList)) + " 行）"
		}
	}
	return applied, ""
}

// writeCatCfgFollowDefaultRoots followDefaultRoots 写——点亮即同步模板受控根集；熄灭只改开关。
func writeCatCfgFollowDefaultRoots(r *commandRouter, cfg *config.CatCfg, value, id string) (string, string) {
	on, errText := parseCfgBool("followDefaultRoots", value)
	if errText != "" {
		return "", errText
	}
	cfg.FollowDefaultRoots = on
	applied := "followDefaultRoots=" + boolText(on)
	if on {
		tpl, tplErr := r.loadCatDefaultTemplate()
		if tplErr != nil {
			applied += "｜⚠️ 默认模板不存在——开关已置，受控根未同步"
		} else {
			kept, removed, poolUnavailable := r.resolveTplEnabledRoots(tpl)
			cfg.EnabledRoots = kept
			applied += "｜受控根已同步模板（" + strconv.Itoa(len(kept)) + " 项）"
			if len(removed) > 0 {
				applied += "｜⚠️ 已剔除池外根 id " + strconv.Itoa(len(removed)) + " 个：" + strings.Join(removed, ",")
			}
			if poolUnavailable {
				applied += "｜⚠️ 全局根池不可用——白名单按空处理（仅常驻根可用）"
			}
		}
	}
	return applied, ""
}

// writeCatCfgToolPack toolPack 写——mau 或已登记厂商工具包 id；存储归一（mau 落空串）。
// 属「工具」维度显式改写：工具包真的变了即自动切独立（followDefaultTools=false）。
func writeCatCfgToolPack(r *commandRouter, cfg *config.CatCfg, value, id string) (string, string) {
	raw := strings.TrimSpace(value)
	packID := toolpack.Normalize(raw)
	if !toolpack.Known(packID) {
		return "", "toolPack 非法（mau 或已登记工具包 id）: " + raw
	}
	prev := cfg.ToolPack
	cfg.ToolPack = storedToolPack(packID)
	applied := "toolPack=" + packID
	if cfg.ToolPack != prev && cfg.FollowDefaultTools {
		cfg.FollowDefaultTools = false
		applied += "｜已自动切独立（followDefaultTools=false——工具包被显式改写）"
	}
	return applied, ""
}

// writeCatCfgThemeColor themeColor 写——只收非负整数。
func writeCatCfgThemeColor(r *commandRouter, cfg *config.CatCfg, value, id string) (string, string) {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed < 0 {
		return "", "themeColor 非法值: " + value + "（非负整数）"
	}
	cfg.ThemeColor = parsed
	return "themeColor=" + strconv.Itoa(parsed), ""
}
