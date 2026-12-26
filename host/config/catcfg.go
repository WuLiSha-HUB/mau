package config

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

// CatCfg 是每猫配置（sessions/<id>/cat.cfg）。
//
// 字段序对齐 C# CatCfgData 的落盘序（磁盘形态为单行紧凑 JSON）；running / port 属运行态
// （读容忍、写面排除——omitempty 保证零值不落盘，与 C# 一致）。
type CatCfg struct {
	// ID 会话 ID（目录名）
	ID string `json:"id"`
	// DisplayName 显示名
	DisplayName string `json:"displayName"`
	// Type 会话 Type 标签（空 = 默认组）
	Type string `json:"type"`
	// APIConfigID LLM API 配置身份（空 = 内置默认）
	APIConfigID string `json:"apiConfigId"`
	// Persona 角色段（system prompt 尾追加）
	Persona string `json:"persona"`
	// ToolNames 工具名单（逗号清单；空 = 全量保底）
	ToolNames string `json:"toolNames"`
	// ToolsEmpty 显式零工具标记——用户在配置面主动取消全部工具时置 true（true 时 ToolNames 为空串且
	// **不回落全量保底**：授权面 / 声明面 / LLM 请求 tools 数组全为空，注入报告不出现工具段）。
	// 用途：把「历史文件缺名单（= 全量保底）」与「显式取消全部（= 一件都不要）」区分开。
	ToolsEmpty bool `json:"toolsEmpty,omitempty"`
	// InjectList 前文注入清单（id:相对路径）
	InjectList []string `json:"injectList"`
	// ProjectMount 当前挂载项目名（空 = 未挂载）
	ProjectMount string `json:"projectMount"`
	// ProjectMountLevel 项目挂载档位（1=普通 2=专家 3=精通；0=未设置）。
	// 2026-12-26 起已退役：档位唯一归属「生效运行模式的 L3挂载」（LlmModeConfig.MountLevel），
	// 本字段只在无模式池时作 ResolveMountLevel 的旧链兜底（不再新写）；
	// 三档语义：普通=L3 仅 readme；专家=L3 整目录（一级 *.md）；
	// 精通=专家 + skill package 整目录 + L3/<项目> 递归全部文件。omitempty 保证 0 不落盘（旧 cat.cfg 字节形态不变）。
	ProjectMountLevel int `json:"projectMountLevel,omitempty"`
	// ProjectMountExpert 专家模式兼容位（缺省 true）——旧 cat.cfg / 旧 HTTP 调用方仍认它。
	// 读：Level 缺省时由它推导（true→专家 2，false→普通 1）；写：由 Level 派生同步（level>=2 → true）。
	ProjectMountExpert bool `json:"projectMountExpert"`
	// ProjectMountAt 挂载时刻（Unix 毫秒，0 = 不计时）
	ProjectMountAt int64 `json:"projectMountAt"`
	// MountAuto 自动识别开关（缺省 true）
	MountAuto bool `json:"mountAuto"`
	// EnabledRoots 启用根 id 清单（空 = 全量；workspace 强制）
	EnabledRoots []string `json:"enabledRoots"`
	// Packs 加载包挂载清单
	Packs []string `json:"packs"`
	// DBLibs 库白名单
	DBLibs []string `json:"dbLibs"`
	// UserInjectIdleOnly 人工输入仅 Idle 注入（缺省 false）
	UserInjectIdleOnly bool `json:"userInjectIdleOnly"`
	// AppearanceID 外观配置身份（空 = 默认外观）
	AppearanceID string `json:"appearanceId"`
	// ReasoningEffort 思考强度（空 = 跟随全局）
	ReasoningEffort string `json:"reasoningEffort"`
	// ThemeColor 主题色索引（0 = 默认白）
	ThemeColor int `json:"themeColor"`
	// CacheKey 缓存隔离键（空 = 用猫 id）——复活猫 B 方案：同项目猫写同一项目级键，
	// 删猫重建 / 新 catID 仍落回同一上游缓存域（出站 x-opencode-session 的来源）
	CacheKey string `json:"cacheKey,omitempty"`
	// FollowDefaultTools 跟随新猫默认模板的工具清单（true=模板改动广播到本猫）
	FollowDefaultTools bool `json:"followDefaultTools"`
	// FollowDefaultInject 跟随新猫默认模板的前文注入（true=模板改动广播到本猫）
	FollowDefaultInject bool `json:"followDefaultInject"`
	// FollowDefaultRoots 跟随新猫默认模板的受控根（true=模板改动广播到本猫）
	FollowDefaultRoots bool `json:"followDefaultRoots"`
	// ToolPack 工具包（空 = mau 模式——当前默认工具面；非空 = 厂商工具包 id，见 host/toolpack）。
	// 写面 GET/POST /api/v1/toolpack；新会话生效（toolNames 同口径）。
	ToolPack string `json:"toolPack,omitempty"`
	// RunModeAdjust 本猫运行模式调整——当前使用的运行模式的 模型 / 思考 本猫级覆盖（新会话保持）。
	// 只对同一 modeId 的模式生效（模型名按端点——不跨模式套用）；nil = 未调整。
	RunModeAdjust *RunModeAdjust `json:"runModeAdjust,omitempty"`
	// Running 运行态（读容忍，写面排除）
	Running bool `json:"running,omitempty"`
	// Port 监听端口（读容忍，写面排除；0 = 静默态）
	Port int `json:"port,omitempty"`
}

// RunModeAdjust 本猫运行模式调整——针对某条模式的 模型 / 思考 本猫覆盖（落 cat.cfg，新会话保持）。
type RunModeAdjust struct {
	// ModeID 调整针对的运行模式身份
	ModeID string `json:"modeId"`
	// Model 本猫模型（空 = 跟随模式的模型）
	Model string `json:"model,omitempty"`
	// Thinking 本猫思考（空 = 跟随模式的思考；low / high / max）
	Thinking string `json:"thinking,omitempty"`
}

// LoadCatCfg 读取每猫配置；文件缺失或 JSON 损坏返回错误。
//
// 缺省值预置与 C# CatCfgData 字段初始化器同口径：mountAuto / projectMountExpert 缺省 true
// （文件未写该键 = 取缺省；显式 false 照实覆盖——json.Unmarshal 只覆盖出现过的键）。
func LoadCatCfg(path string) (*CatCfg, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cfg := CatCfg{MountAuto: true, ProjectMountExpert: true}
	if err := json.Unmarshal(StripBOM(raw), &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// 项目挂载档位——普通 / 专家 / 精通。三档语义（唯一真相源）：
//
//	普通(1)：L3 仅 readme.md；专家(2)：L3 整目录（一级 *.md）；
//	精通(3)：专家基础 + skill package 整目录（放开仅 _index.md）+ L3/<项目> 递归全部文件。
const (
	MountLevelNormal int = 1
	MountLevelExpert int = 2
	MountLevelMaster int = 3
)

// NormalizeMountLevel 归一档位——非法值（含 0 / 负 / >3）回落到专家（历史缺省）。
func NormalizeMountLevel(level int) int {
	if level >= MountLevelNormal && level <= MountLevelMaster {
		return level
	}
	return MountLevelExpert
}

// MountLevelFromExpert 兼容推导——旧 cat.cfg 无 projectMountLevel 时按 expert 位推：
// true → 专家(2)，false → 普通(1)。
func MountLevelFromExpert(expert bool) int {
	if expert {
		return MountLevelExpert
	}
	return MountLevelNormal
}

// activeModeStore 生效运行模式池引用（装配期由 SetActiveModeStore 注入）——
// 供 ResolveMountLevel 读「运行模式挂载档位」（mount.level 打包进运行模式）。nil = 未装配。
var activeModeStore atomic.Pointer[LlmModeStore]

// SetActiveModeStore 注入生效运行模式池（main 装配期一次；nil = 清除）。
func SetActiveModeStore(s *LlmModeStore) { activeModeStore.Store(s) }

// modeMountLevelFor 解析某猫生效运行模式的 L3挂载档位（0=无：不携带 / 1..3）——
// 本猫独立选定（cat.cfg runModeAdjust.modeId）的模式优先，否则默认模式；ok=false = 无模式池。
func modeMountLevelFor(cfg *CatCfg) (int, bool) {
	s := activeModeStore.Load()
	if s == nil {
		return 0, false
	}
	if cfg != nil && cfg.RunModeAdjust != nil && cfg.RunModeAdjust.ModeID != "" {
		if picked, ok := s.TryGet(cfg.RunModeAdjust.ModeID); ok {
			return picked.MountLevel, true
		}
	}
	if def, ok := s.ResolveDefault(); ok {
		return def.MountLevel, true
	}
	return 0, false
}

// ResolveMountLevel 解析猫的 L3 挂载档位（0 无：不携带 / 1 普通：仅readme / 2 专家：L3主目录 /
// 3 精通：L3全目录+skill）。
// 读面单点：挂载清单、注入报告、自报头、前端按钮态全部经本函数，禁第二份推导。
//
// 优先级：① 生效运行模式的 L3挂载（本猫独立选定模式 → 默认模式；**0 = 无：不携带直接生效——
// 不设「跟随」档**）→ ② 无模式池时兜底：每猫显式 projectMountLevel（已退役、不再新写）
// → ③ 旧全局 mount.level → ④ 每猫 projectMountExpert 兼容位 → ⑤ 硬默认专家。
//
// 2026-12-26：档位唯一归属运行模式——每猫显式档不再压制模式档（旧「显式档优先」曾把模式里选的
// 专家压成普通：注入报告 / 挂载沿用旧显式档）。
func ResolveMountLevel(cfg *CatCfg) int {
	if level, ok := modeMountLevelFor(cfg); ok {
		return level
	}
	if cfg != nil && cfg.ProjectMountLevel != 0 {
		return NormalizeMountLevel(cfg.ProjectMountLevel)
	}
	if global := DefaultMountLevel(); global != 0 {
		return NormalizeMountLevel(global)
	}
	if cfg == nil {
		return MountLevelExpert
	}
	return MountLevelFromExpert(cfg.ProjectMountExpert)
}

// modeBaseMountIdFor 生效运行模式的基础挂载方案 id（"" = 未设）——本猫独立选定模式优先，否则默认模式。
func modeBaseMountIdFor(cfg *CatCfg) string {
	s := activeModeStore.Load()
	if s == nil {
		return ""
	}
	if cfg != nil && cfg.RunModeAdjust != nil && cfg.RunModeAdjust.ModeID != "" {
		if picked, ok := s.TryGet(cfg.RunModeAdjust.ModeID); ok {
			return strings.TrimSpace(picked.BaseMountId)
		}
	}
	if def, ok := s.ResolveDefault(); ok {
		return strings.TrimSpace(def.BaseMountId)
	}
	return ""
}

// ResolveBaseMountId 猫的生效基础挂载方案 id（前文方案）——"" = 未设（沿用猫自身前文清单）；
// 非空 = 方案池身份（"mau-default" = 内置 Mau默认 / 自建方案 id）——注入面按该方案启用集替换基础前文。
func ResolveBaseMountId(cfg *CatCfg) string { return modeBaseMountIdFor(cfg) }

// ResolveMountLevelForMode 以「已解析的生效运行模式」算 L3 挂载档位——
// 生效模式（会话级选定 → 本猫独立选定 → 备用角色 → 默认）由调用方经 admin.ResolveActiveMode 解析后传入；
// active 直接生效（含 0 档——2026-12-26 起档位唯一归属运行模式，每猫显式档不再压制）；
// active=nil 回落 ResolveMountLevel(cfg)（旧行为）。
func ResolveMountLevelForMode(cfg *CatCfg, active *LlmModeConfig) int {
	if active != nil {
		return active.MountLevel
	}
	return ResolveMountLevel(cfg)
}

// ResolveBaseMountIdForMode 以「已解析的生效运行模式」取基础挂载方案 id（"" = 未设）。
//
// 与 ResolveBaseMountId(cfg) 的差别：后者只认 cat.cfg 里的本猫独立选定 / 默认模式，
// 看不到会话级选定与会话端点角色（备用）——注入面要用前者。
func ResolveBaseMountIdForMode(active *LlmModeConfig) string {
	if active == nil {
		return ""
	}
	return strings.TrimSpace(active.BaseMountId)
}

// modeProjectMountFor 生效运行模式的项目挂载范围（none / project / l2job / full；"" = 完整缺省）——
// 本猫独立选定模式优先，否则默认模式；ok=false = 无模式池。
func modeProjectMountFor(cfg *CatCfg) (string, bool) {
	s := activeModeStore.Load()
	if s == nil {
		return "", false
	}
	if cfg != nil && cfg.RunModeAdjust != nil && cfg.RunModeAdjust.ModeID != "" {
		if picked, ok := s.TryGet(cfg.RunModeAdjust.ModeID); ok {
			return picked.ProjectMount, true
		}
	}
	if def, ok := s.ResolveDefault(); ok {
		return def.ProjectMount, true
	}
	return "", false
}

// ResolveProjectMount 猫的生效项目挂载范围（挂载项目时带哪些项目面：none / project / l2job / full）——
// 读面单点：挂载清单 / 预览共用；无模式池回落 ""（完整，历史行为）。
func ResolveProjectMount(cfg *CatCfg) string {
	if pm, ok := modeProjectMountFor(cfg); ok {
		return pm
	}
	return ""
}

// ResolveProjectMountForMode 以「已解析的生效运行模式」取项目挂载范围（"" = 完整缺省）。
//
// 与 ResolveProjectMount(cfg) 的差别同 ResolveBaseMountIdForMode：后者只认 cat.cfg 的本猫独立 / 默认模式，
// 看不到会话级选定与备用角色——注入面 / 挂载执行体用前者。
func ResolveProjectMountForMode(cfg *CatCfg, active *LlmModeConfig) string {
	if active != nil {
		return active.ProjectMount
	}
	return ResolveProjectMount(cfg)
}

// SaveCatCfg 原子写每猫配置——紧凑单行 JSON（中文直出，与 C# JsonUtil.Serialize 同字节形态）。
func SaveCatCfg(path string, cfg *CatCfg) error {
	body, err := marshalCompact(cfg)
	if err != nil {
		return err
	}
	return writeAtomic(path, body)
}

// FallbackBaseRole 内置基础角色段——模板缺失时回退（行为不倒退；逐字对齐 C# CatHostService.FallbackBaseRole）。
const FallbackBaseRole = "你是 MajorDomoCat——CH4 自举宿主的管理员对话中枢（P8.5 会话配置化）。"

// CatDefault 是新猫默认模板（config/cat-default.cfg）。
type CatDefault struct {
	// BaseRole 基础角色段
	BaseRole string `json:"baseRole"`
	// DefaultPersona 默认角色设定
	DefaultPersona string `json:"defaultPersona"`
	// DefaultToolNames 默认工具名单
	DefaultToolNames string `json:"defaultToolNames"`
	// DefaultToolPack 默认工具包（空 = mau 模式——当前默认工具面；非空 = 厂商工具包 id，见 host/toolpack）。
	// 新猫创建继承 → cat.cfg.toolPack；模板广播随 FollowDefaultTools 维度同走。
	DefaultToolPack string `json:"defaultToolPack,omitempty"`
	// DefaultInjectList 默认注入清单
	DefaultInjectList []string `json:"defaultInjectList"`
	// DefaultPacks 默认加载包
	DefaultPacks []string `json:"defaultPacks"`
	// DefaultEnabledRoots 默认根白名单（null = 未配置，与空数组区分）
	DefaultEnabledRoots []string `json:"defaultEnabledRoots"`
	// DefaultUserInjectIdleOnly 默认人工输入仅 Idle 注入
	DefaultUserInjectIdleOnly bool `json:"defaultUserInjectIdleOnly"`
	// DefaultInjectDisabled 默认注入禁用清单（条目留在池里可再勾回，但不注入）
	DefaultInjectDisabled []string `json:"defaultInjectDisabled"`
}

// MountSwitchPrefix 模板前文清单里的「项目挂载段开关」前缀。
//
// 形态 `@mount:<段>[@<项目名>]`，段 = job / l3 / design-status / glossary / project / todo。
// 只作勾选位——不进新猫继承集（见 ResolveTplEnabledInject）；挂载时按勾选状态决定该段挂不挂
// （不带项目名 = 对所有项目生效，带 @项目名 = 只对该项目生效）。
const MountSwitchPrefix = "@mount:"

// ResolveTplEnabledInject 默认前文「启用集」——DefaultInjectList 排除 DefaultInjectDisabled，
// 并剔除挂载段开关位（MountSwitchPrefix）。
//
// 新猫继承、跟随广播、点亮即同步三处共用本出口（单点真相源，对齐 C# ResolveTplEnabledInject）。
func ResolveTplEnabledInject(tpl *CatDefault) []string {
	if tpl == nil {
		return []string{}
	}
	return enabledInjectList(tpl.DefaultInjectList, tpl.DefaultInjectDisabled)
}

// LoadCatDefault 读取新猫默认模板；文件缺失或 JSON 损坏返回错误。
func LoadCatDefault(path string) (*CatDefault, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg CatDefault
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// SaveCatDefault 原子写新猫默认模板——紧凑单行 JSON。
func SaveCatDefault(path string, cfg *CatDefault) error {
	body, err := marshalCompact(cfg)
	if err != nil {
		return err
	}
	return writeAtomic(path, body)
}

// IsSafeCatKey 判定 catKey 可安全拼入 sessions 目录——单层目录名，不承载任何路径语义。
func IsSafeCatKey(key string) bool {
	if key == "" || len(key) > 128 || key == "." || key == ".." {
		return false
	}
	for i := 0; i < len(key); i++ {
		ch := key[i]
		if ch < ' ' {
			return false
		}
		switch ch {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return false
		}
	}
	return true
}

// IsValidInjectPath 注入路径合法性——只接受完整路径（绝对路径 / id: 命名空间）。
//
// 相对路径、空 id、非法字符一律拒绝（不录入；调用方出声）。
func IsValidInjectPath(path string) bool {
	if path == "" {
		return false
	}
	if isRootedPath(path) {
		return true
	}
	colon := strings.Index(path, ":")
	if colon <= 0 || colon >= len(path)-1 {
		return false
	}
	for i := 0; i < colon; i++ {
		ch := path[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_' {
			continue
		}
		return false
	}
	return true
}

// isRootedPath 绝对路径判定（盘符 / UNC / 根斜杠——对齐 Windows Path.IsPathRooted）。
func isRootedPath(path string) bool {
	if len(path) >= 3 {
		if isASCIIAlpha(path[0]) && path[1] == ':' && (path[2] == '\\' || path[2] == '/') {
			return true
		}
	}
	if path[0] == '\\' || path[0] == '/' {
		return true
	}
	return false
}

// isASCIIAlpha ASCII 字母判定。
func isASCIIAlpha(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
}

// NormalizeReasoningEffort 思考强度归一——low / high / max 之外一律空（跟随全局）。
func NormalizeReasoningEffort(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))
	switch normalized {
	case "low", "high", "max":
		return normalized
	}
	return ""
}

// marshalCompact 序列化为紧凑 JSON（中文直出——关闭 HTML 转义，无尾换行）。
func marshalCompact(value any) ([]byte, error) {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// writeAtomic 原子写文件（同目录临时文件 + 替换）。
func writeAtomic(path string, body []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temp := path + ".tmp"
	if err := os.WriteFile(temp, body, 0o644); err != nil {
		return err
	}
	return os.Rename(temp, path)
}
