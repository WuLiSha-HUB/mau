// Command cathome5 是 CatHome5 宿主进程入口——复现 CatHome4 的启动链与主端口外观层。
//
// P3-a 范围：数据根 → schema 同步 → 配置加载 → workspace.json → 路由装配 → 起服 → 250ms Pump。
// 会话 / 工具池 / LLM 面归 P3-b / P3-c；管理面板写面归 P3-d。
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"cathome5/host/admin"
	"cathome5/host/config"
	"cathome5/host/fetest"
	"cathome5/host/group"
	cathomehttp "cathome5/host/http"
	"cathome5/host/llm"
	"cathome5/host/observe"
	"cathome5/host/session"
	"cathome5/host/toolpool"
	"cathome5/mau/db"
	"cathome5/mau/fs"
)

// version 是宿主版本（前端 __V__ cache-busting 用；C# 侧取程序集版本三段的等价物）。
//
// 版本单点 = 仓库根 version.txt（构建时经 -ldflags "-X main.version=<版本>" 注入；
// 不带 ldflags 时用本默认值——源码直跑与 CHANGELOG 对齐）。
var version = "0.36.2"

func main() {
	// [段0] 部署链子命令分派（cathome5 deploy prepare|deploy|relaunch）——不进宿主启动链
	if len(os.Args) > 1 && os.Args[1] == "deploy" {
		os.Exit(runDeploy(os.Args[2:]))
	}
	dataRootFlag := flag.String("data-root", "", "数据根覆盖（等价 CH4_DATA_ROOT）")
	htmlRootFlag := flag.String("html-root", "", "静态页根覆盖（等价 CAT5_HTML_ROOT）")
	bricksFlag := flag.String("bricks", "", "Bricks/index.json 路径覆盖（缺省从 workspace 的 mau 根推导）")
	portFlag := flag.Int("port", 0, "监听端口（0 = 按端口段解析）")
	areaFlag := flag.String("area", "", "区覆盖（dev / deploy）")
	pageFlag := flag.String("page", "", "页面覆盖（chat.html = 对话页实例）")
	corpusFlag := flag.String("corpus", "", "语料根覆盖（等价 CAT5_CORPUS；缺省从 exe 目录 / workspace 的 mau 根推导）")
	pushFlag := flag.String("majordomopush", "", "宿主启动回执注入串（重启链 T6——一次性 system 消息投给 Majordomo 会话）")
	versionFlag := flag.Bool("version", false, "打印版本后退出")
	runFlag := flag.String("run", "", "单指令模式：执行一条指令后退出（非交互——不监听端口）")
	flag.Parse()
	if *versionFlag {
		fmt.Println("cathome5 " + version)
		return
	}
	// [段0b] 参数面校验——非交互模式零容忍（调用方是程序，必须拿到失败退出码；对齐 C# ValidateHostArgs）
	runProvided := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "run" {
			runProvided = true
		}
	})
	if runProvided && strings.TrimSpace(*runFlag) == "" {
		fmt.Println("参数错误：--run 缺值（需指令）。")
		os.Exit(1)
	}
	if runProvided && strings.TrimSpace(*pushFlag) != "" {
		fmt.Println("参数错误：--majordomopush 仅用于常驻交互启动（不可与 --run 同用）。")
		os.Exit(1)
	}
	nonInteractive := runProvided

	// [段1] 区与端口段——显式覆盖优先
	if *areaFlag != "" {
		_ = os.Setenv("CAT5_AREA", *areaFlag)
	}
	band := config.ResolvePortBand(config.ResolveArea())

	// [段2] 数据根——flag 覆盖 > 环境变量 > 仓库根 > %LOCALAPPDATA%
	if *dataRootFlag != "" {
		_ = os.Setenv("CH4_DATA_ROOT", *dataRootFlag)
	}
	dataRoot, rootDegrades := config.ResolveDataRoot()
	configDir := filepath.Join(dataRoot, "config")
	// 非交互模式输出双写落盘（外壳件 3——对齐 C# EnableCmdCapture）：保留 stdout，增落盘副本
	var cmdCaptureFile *cmdCapture
	if nonInteractive {
		cmdCaptureFile = enableCmdCapture(dataRoot)
	}

	// [段3] 早期诊断 sink（配置与观测就绪前的基础落点）
	sink := newBootSink()
	sink.Init(dataRoot)
	sink.Add("S0", "数据根 | "+dataRoot)
	for _, d := range rootDegrades {
		sink.Add("S2", d.Code+" | "+d.Detail)
	}

	// [段4] 目录结构 + schema 同步 + 配置加载
	mustMkdir(configDir)
	syncResult := config.SyncSchema(configDir)
	sink.Add("S1", "schema | "+syncResult.Outcome+" | "+syncResult.Detail)
	schema, schemaErr := config.LoadSchema(filepath.Join(configDir, "schema.json"))
	if schemaErr != nil {
		sink.Add("S1", "schema 加载失败 | "+schemaErr.Error())
		schema = &config.Schema{}
	}
	// 声明通道锚点（config-set declare=true）：运行副本写回位置 + 模板双写位置
	if schema.SourcePath == "" {
		schema.SourcePath = filepath.Join(configDir, "schema.json")
	}
	schema.TemplatePath = syncResult.Template
	store := config.LoadStore(configDir)
	// schema 驱动段注册——键前缀段 → 文件归属（对齐 C# RegisterSchemaSegments；
	// 写面据此落对文件，未注册的段按 <前缀>.cfg 派生不出正确归属）
	if segmentNote := store.RegisterSchema(schema); segmentNote != "" {
		sink.Add("S1", segmentNote)
	}
	// mount.level 全局回落档位——配置灌入进程内投影（「立即生效」链的启动侧；
	// 运行侧在 config.SetChecked 单点同步）。未配置时清 0，回落每猫兼容位，行为同加项前。
	config.SyncDefaultMountLevelFromStore(store, schema)
	sink.Add("S1", "配置 | "+itoa(len(store.All()))+" 项落盘显式值")

	// [段5] workspace.json——受控根 + 注入清单
	workspace := config.LoadWorkspace(filepath.Join(configDir, "workspace.json"), dataRoot)
	sink.Add("S2", "受控根 | "+itoa(len(workspace.RootsSnapshot()))+" 根 / 注入 "+itoa(len(workspace.Inject))+" 条")
	// 受控根热更新扇出面（保存 / 受控根外地址登记后广播给各执行面——立即生效不重启）
	rootsLive := &rootsLive{}

	// [段6] 日志存储——运行目录四文件的三件（log_all / oa_all / err_all）
	runDir := filepath.Join(dataRoot, "runs", time.Now().Format("20060102_150405"))
	logs := observe.NewLogStore(observe.DefaultLogCapacity)
	boot := observe.NewBootRegistry()
	if errText := logs.ConfigureRuns(runDir); errText != "" {
		// 运行目录不可写——回落早期 sink 落点重试（仍失败则仅内存 + 降级）
		fallback := sink.Dir()
		if fallback != "" && !strings.EqualFold(fallback, runDir) {
			if retryErr := logs.ConfigureRuns(fallback); retryErr == "" {
				runDir = fallback
				boot.Report("OBS_FALLBACK", observe.KindEnv, "观测日志", observe.StateFallback,
					"运行目录不可写，已回落："+fallback, "检查数据根权限或改用可写位置（CH4_DATA_ROOT）", "S3")
			}
		}
		if logs.LastConfigureError() != "" {
			boot.Report("OBS_UNWRITABLE", observe.KindEnv, "观测日志", observe.StateEmpty,
				"运行目录不可写："+runDir+"（"+errText+"）", "检查数据根权限或改用可写位置（CH4_DATA_ROOT）", "S3")
		}
	}
	logs.SetConsoleSink(func(line string) { outln(line) })
	sink.Add("S3", "运行目录 | "+runDir)

	// [段7] 降级登记——数据根 / schema / 受控根
	boot.SetSink(sink.Dir())
	for _, d := range rootDegrades {
		boot.Report(d.Code, observe.KindEnv, "数据根", mapDegradeState(d.State), d.Detail,
			"设置 CH4_DATA_ROOT 指向可写目录，或修正 %LOCALAPPDATA% 权限", "S2")
	}
	if syncResult.Outcome == "failed" {
		boot.Report("SCHEMA_SYNC_FAILED", observe.KindConfig, "配置面（schema）", observe.StateFallback,
			"schema 同步失败："+syncResult.Detail, "检查 config/schema.json.example 与运行区写权限", "S1")
	}
	if syncResult.Outcome == "template-missing" {
		boot.Report("SCHEMA_TEMPLATE_MISSING", observe.KindConfig, "配置面（schema）", observe.StateReadonly,
			syncResult.Detail, "在运行区或仓库根放置 config/schema.json.example", "S1")
	}
	if schemaErr != nil {
		boot.Report("SCHEMA_LOAD_FAILED", observe.KindConfig, "配置面（schema）", observe.StateEmpty,
			"schema 读取失败："+schemaErr.Error(), "检查 Data/config/schema.json（坏档备份后重新同步）", "S1")
	}
	for _, d := range workspace.LoadDegrades {
		if code, state, detail, ok := splitDegrade(d); ok {
			boot.Report(code, observe.KindEnv, "文件工具（受控根）", mapDegradeState(state), detail,
				"管理面板 → 工作区 → 修正 workspace.json 根路径", "S2")
		}
	}
	for _, w := range workspace.LoadWarnings {
		logs.Add("CatHome5", observe.LevelWarn, w, "WORKSPACE", "", "", 0, 0, false)
	}

	// [段8] 早期诊断回灌（sink 行按序并入观测时间线）
	for _, line := range sink.Drain() {
		logs.Add("CatHome5", observe.LevelInfo, line, "BOOT", "", "", 0, 0, false)
	}
	logs.Add("CatHome5", observe.LevelInfo, "config.boot | schema="+syncResult.Outcome+" | 受控根 "+itoa(len(workspace.RootsSnapshot()))+" 根", "CONFIG", "", "", 0, 0, false)
	logs.Add("CatHome5", observe.LevelInfo, "roots.boot | "+rootsAuditNote(workspace), "WORKSPACE", "", "", 0, 0, false)
	// [段8b] 会话层接线——日志出口 + pending 落盘目录（Data/runtime；与 C# ConfigurePendingStore 同址）
	session.Logf = func(module string, level int, message, category string) {
		logs.Add(module, level, message, category, "", "", 0, 0, false)
	}
	session.ConfigurePendingStore(filepath.Join(dataRoot, "runtime"))

	// [段8c] 组数据面接线——Data/group/<组名>/{group.json, messages.jsonl}
	// 对齐 C# Program.BootSteps：GroupStore.Configure(dataRoot/group) → Load()（重启扫描续接）
	groups := group.New(filepath.Join(dataRoot, "group"), func(level int, message, category string) {
		logs.Add("CatHome5", level, message, category, "", "", 0, 0, false)
	})
	groups.Load()

	// [段9] 观测面装配——帧号 / 快照 / 依赖探测
	frame := &observe.FrameCounter{}
	env := observe.DepEnv{
		ConfigGet: func(key string) string { return store.Resolve(schema, key).Value },
		Roots:     toRootPaths(workspace),
		RootsFn:   func() []observe.RootPath { return toRootPaths(workspace) },
		RepoRoot:  repoRootOf(workspace),
		Log: func(module string, level int, message, category string) {
			logs.Add(module, level, message, category, "", "", 0, frame.Current(), false)
		},
	}
	deps := observe.NewDepProbe(env)
	deps.Start()
	builder := &observe.Builder{
		Logs:  logs,
		Boot:  boot,
		Deps:  deps,
		Frame: frame.Current,
	}

	// [段9b] 工具面装配——定义聚合（Bricks/TOOLS 源码常量 + 内置定义源）→ 池 → 注册表
	bricksIndex := resolveBricksIndex(*bricksFlag, workspace)
	toolsResult := toolpool.Build(bricksIndex)
	builder.Tools = func() []observe.Tool { return snapshotTools(toolsResult.Registry) }
	if toolsResult.BrickError != "" {
		boot.Report("TOOLS_BRICKS_MISSING", observe.KindConfig, "工具面（定义聚合）", observe.StateFallback,
			toolsResult.BrickError, "确认 workspace.json 的 mau 根可达且 Bricks/index.json 存在，或用 --bricks 指定索引路径", "S2")
	}
	logs.Add("CatHome5", observe.LevelInfo, "tools.boot | 组 "+itoa(toolsResult.BrickGroups)+" | 池 "+itoa(toolsResult.Pool.MemberCount())+" 件 | 注册表 "+itoa(len(toolsResult.Registry.GetAllNames()))+" 件 | 缺陷 "+itoa(len(toolsResult.Pool.Defects())), "TOOL", "", "", 0, frame.Current(), false)

	// [段9c] 会话装配——cat.cfg + 前文 + 视图 + 工具面 + LLM 客户端（P3-c）
	// 多猫面（d-1）：端点池与延迟队列共享单实例（管理面写入即时可见 / 单文件单写面）。
	llmStore := config.LoadLlmAPIStore(
		filepath.Join(dataRoot, "config", "llm-api.json"),
		filepath.Join(dataRoot, "secrets", "llm-api.cfg"),
	)
	// 运行模式池（端点名称 + 模型 + 思考 打包配置）——文件从未存在且池为空时生成一份默认模式计划
	modeStore := config.LoadLlmModeStore(filepath.Join(dataRoot, "config", "llm-modes.json"))
	if modeStore.NeedsSeed() {
		effort := "high"
		if normalized := config.NormalizeReasoningEffort(store.Resolve(schema, "llm.reasoning_effort").Value); normalized != "" {
			effort = normalized
		}
		if defaultEndpoint, ok := llmStore.ResolveDefault(); ok {
			if modeStore.EnsureSeed(defaultEndpoint.DisplayName, defaultEndpoint.DefaultModel, effort) {
				logs.Add("CatHome5", observe.LevelInfo,
					"运行模式已生成默认模式计划："+defaultEndpoint.DisplayName+"："+defaultEndpoint.DefaultModel+"："+effort,
					"CHAT", "", "", 0, frame.Current(), false)
			}
		}
	}
	// 运行模式挂载档位（mount.level 打包进运行模式）——装配期注入生效模式池引用
	config.SetActiveModeStore(modeStore)
	delays := session.NewDelayQueue(filepath.Join(dataRoot, "runtime", "delays.json"))
	delays.Load()
	wiring := wireCatSession(dataRoot, workspace, toolsResult, schema, store, llmStore, modeStore, delays, rootsLive, "majordomo")
	if llmStore.LastError() != "" {
		wiring.Err = llmStore.LastError()
	}
	if wiring.Err != "" {
		boot.Report("SESSION_DEGRADED", observe.KindConfig, "会话层", observe.StateFallback,
			wiring.Err, "检查 sessions/<id>/cat.cfg 是否存在且为合法 JSON", "S4")
	}
	logs.Add("CatHome5", observe.LevelInfo, "session.boot | cat="+wiring.CatID+" | 前文 "+itoa(wiring.Session.Context.Count())+" 条 | 工具面 "+itoa(len(wiring.Authorized))+" 件 | 视图 "+itoa(len(wiring.Session.Views.Blocks()))+" 块", "CHAT", "", "", 0, frame.Current(), false)

	// [段9d] 机制面装配——DataBox / OA / 帧序 Runner / 积木表 / 工具组注册（P4 c-1）
	visionSvc := llm.NewVisionService(store, schema, wiring.LLMStore, func(level int, message string) {
		logs.Add("VISION", level, message, "TOOL", "", "", 0, frame.Current(), false)
	})
	// 宿主指令服务（catcfg.bridge 的执行底座）——router 在 [段12a] 构造，用晚绑定闭包占位
	var commandRouterRef *commandRouter
	hostCommand := func(line string) string {
		if commandRouterRef == nil {
			return "ERR|HOSTCMD_NO_SERVICE|宿主指令服务未就绪"
		}
		return commandRouterRef.Execute(line)
	}
	configSvc := &configServiceAdapter{store: store, schema: schema}
	// 群组服务面——GroupCat 八件积木的执行底座（组数据面 + 会话指令路由晚绑定：router 在 [段12a] 构造）
	groupSvc := &hostGroupService{
		Store:  groups,
		Router: func() *commandRouter { return commandRouterRef },
		Logf: func(level int, message, category string) {
			logs.Add("CatHome5", level, message, category, "", "", 0, frame.Current(), false)
		},
	}
	catFS := newCatFSRegistry(workspace, func(level int, message, category string) {
		logs.Add("CatHome5", level, message, category, "", "", 0, frame.Current(), false)
	})
	toolRT := buildToolRuntime(workspace, bricksIndex, resolveCorpusDir(*corpusFlag, workspace), dataRoot, &webConfigAdapter{store: store, schema: schema, llm: wiring.LLMStore}, visionSvc, func(key string) string {
		return store.Resolve(schema, key).Value
	}, configSvc, hostCommand, func(level int, message, category string) {
		logs.Add("CatHome5", level, message, category, "", "", 0, frame.Current(), false)
	}, &llmStreamAdapter{client: wiring.Client}, groupSvc, catFS)
	logs.Add("CatHome5", observe.LevelInfo,
		"toolset.boot | 组 "+itoa(len(toolRT.Groups))+" | 跳过 "+itoa(len(toolRT.Skipped)), "TOOL", "", "", 0, frame.Current(), false)
	// [段9d-1b] 受控根热更新扇出登记——受控根保存 / 受控根外地址登记后广播全部持根表快照的执行面（立即生效）
	if toolRT.FileService != nil {
		rootsLive.Add(toolRT.FileService.SetRoots)
	}
	rootsLive.Add(func(roots []fs.Root) {
		if toolRT.Git != nil {
			toolRT.Git.SetRoots(roots)
		}
		if toolRT.Ts != nil {
			toolRT.Ts.SetRoots(roots)
		}
		if toolRT.Proc != nil {
			toolRT.Proc.SetRoots(roots)
		}
		if toolRT.Py != nil {
			toolRT.Py.SetRoots(roots)
		}
		if toolRT.Go != nil {
			toolRT.Go.SetRoots(roots)
		}
		if toolRT.Cs != nil {
			toolRT.Cs.SetRoots(roots)
		}
		if toolRT.Mau != nil {
			toolRT.Mau.SetRoots(roots)
		}
		if toolRT.WebFetch != nil && toolRT.FileService != nil && toolRT.FileService.BasePath() != "" {
			toolRT.WebFetch.SetDownloadsDir(filepath.Join(toolRT.FileService.BasePath(), "tools", "Downloads"))
		}
		if toolRT.DBSvc != nil {
			for _, root := range roots {
				if strings.EqualFold(root.ID, "db") && root.Path != "" {
					if err := toolRT.DBSvc.SetRoot(root.Path); err != nil {
						logs.Add("CatHome5", observe.LevelWarn, "db 库根热更新失败："+err.Error(), "DB", "", "", 0, frame.Current(), false)
					}
					break
				}
			}
		}
		catFS.RebuildAll()
		deps.Refresh()
	})
	// [段9d-0] 会话运行时后置接线——info db 段回填 / 工单面 / 轮末总结 / 播报 / 浏览器 / 图片注入路径
	// （机制面先于会话可用；每猫装配共用同一接线函数——cat.start / 启动扫描补建会话时同样调用）
	attachSessionRuntime(wiring, toolRT, store, schema, logs, frame)
	// 默认猫根表服务——cat.cfg enabledRoots 裁根（空白名单 = 仅常驻根；来源 / 声明 / 实际落审计行）
	catFS.Rebuild(wiring.CatID, wiring.CatCfg)
	if toolRT.DBSvc != nil {
		dbLibs := []string{}
		if wiring.CatCfg != nil {
			dbLibs = wiring.CatCfg.DBLibs
		}
		logs.Add("CatHome5", observe.LevelInfo,
			"db.boot | cat="+wiring.CatID+" | 库根 "+toolRT.DBSvc.Root()+" | dbLibs="+itoa(len(dbLibs)), "DB", "", "", 0, frame.Current(), false)
	}

	// [段9d-1] 多猫注册表（d-1）——majordomo 注册 + 启动扫描（sessions/*/cat.cfg → 注册表；running 猫补建会话）
	cats := newCatRegistry(dataRoot)
	cats.logf = func(level int, message, category string) {
		logs.Add("CatHome5", level, message, category, "", "", 0, frame.Current(), false)
	}
	cats.assemble = func(catID string) *sessionWiring {
		catWiring := wireCatSession(dataRoot, workspace, toolsResult, schema, store, llmStore, modeStore, delays, rootsLive, catID)
		if catWiring == nil || catWiring.Session == nil {
			return catWiring
		}
		attachSessionRuntime(catWiring, toolRT, store, schema, logs, frame)
		catFS.Rebuild(catWiring.CatID, catWiring.CatCfg)
		return catWiring
	}
	cats.loadOnBoot()

	// [段9e] 可观测面接线——cats 段（Flow 注册表 + self_desc 自述）/ boxes 段（DataBox 截面）/ sessions 段（全部已建会话）
	builder.Cats = func() []observe.Cat { return snapshotCats(toolRT.Runner, toolRT.DB) }
	builder.Boxes = func() []observe.Box { return snapshotBoxes(toolRT.DB) }
	builder.Sessions = func() []any {
		entries := []any{}
		for _, inst := range cats.entries() {
			if inst.session == nil {
				continue
			}
			entry := inst.session.StateEntry()
			entry["id"] = inst.id
			entry["name"] = inst.displayName
			entry["lastContextChangeAt"] = inst.session.Context.LastChangeAt()
			entries = append(entries, entry)
		}
		return entries
	}

	// [段10] 端口解析——flag > http.port 配置 > 端口段主端口
	listenPort := band.MainPort
	if configured := store.Resolve(schema, "http.port").Value; configured != "" {
		if parsed, err := strconv.Atoi(configured); err == nil && parsed > 0 {
			listenPort = parsed
		}
	}
	if *portFlag > 0 {
		listenPort = *portFlag
	}

	// [段11] 静态页根
	htmlRoot := resolveHTMLRoot(*htmlRootFlag, workspace)
	// [段11b] 默认猫注册——majordomo 恒运行。
	// 对话面端口按形态定：`--page chat.html`（主端口即对话页）/ `--run`（headless，端口为配置推导值）
	// 指向主端口；管理面板形态主端口是 index.html → 对话面由 [段12b-4] 的独立对话端口承载。
	// （C# 同形：majordomo 对话端口恒独立于管理端口；面板「打开对话」按该端口拼 URL。）
	majorPort := listenPort
	if !nonInteractive && *pageFlag != "chat.html" {
		majorPort = 0
	}
	cats.setMajor(wiring, wiring.DisplayName, majorPort)

	// [段12] HTTP 外观层——路由装配 → 起服 → 250ms Pump
	server := cathomehttp.New(cathomehttp.Options{
		Port:      listenPort,
		DataRoot:  dataRoot,
		ConfigDir: configDir,
		HTMLRoot:  htmlRoot,
		Version:   version,
		ChatPage:  *pageFlag,
		Area:      band.Area,
		// FrontendTestPort 区段值——GET /api/v1/frontend-test 转发目标（P3-e 最后一块）
		FrontendTestPort: band.FrontendTestPort,
	})
	server.BindConfig(schema, store)
	server.BindSnapshot(builder.Build)
	server.BindLogs(logs.LogsArrayJSON, logs.LogsResponseJSON)
	server.BindLogIncrement(logs.IncrementArrayJSON)
	server.BindPatch(builder.BuildPatch)
	server.BindDepsRefresh(deps.Refresh)
	server.BindTick(func() { frame.Next() })
	// [段12a] 指令路由——Chat 投递 / session.new 重建（P3-d d3；与 C# InputRoutes 前缀分派同形）
	router := &commandRouter{
		DataRoot:    dataRoot,
		Workspace:   workspace,
		Registry:    toolsResult.Registry,
		Pool:        toolsResult.Pool,
		ModeStore:   modeStore,
		Session:     wiring.Session,
		CatID:       wiring.CatID,
		DisplayName: wiring.DisplayName,
		Running:     true,
		Port:        listenPort,
		Cats:        cats,
		Logf: func(level int, message, category string) {
			logs.Add("CatHome5", level, message, category, "", "", 0, frame.Current(), false)
		},
	}
	// 注入面实时刷新——ccbp:Base / Base_e 加载文件变动 → 下一请求立即生效（不点新会话）。
	// 判据只认「确实进了前文」的受监视文件；未变零动作（不破前缀缓存）。
	session.InjectRefresher = router.refreshInjectFor
	server.BindCommand(router.HandleResult)
	// 附件包裹组装——指令载荷带 images / files 时在 `Chat ` 行前拼 `[image-open]` / `[file-open]` 包裹
	// （编号取当前前文条数真值；A65 / design-ch4-chat-images §五；文件契约同构）
	server.BindEnvelope(func(text string, images, files []string) string {
		line := session.ApplyImageEnvelopeToLine(text, images, wiring.Session.Context.Count())
		return session.ApplyFileEnvelopeToLine(line, files, wiring.Session.Context.Count())
	})
	server.BindCats(router.catsJSON)
	server.BindFrame(frame.Current)
	// [段12d] 语料热重载 HTTP 入口——与 host-reload 工具同一执行体（toolRuntime.ReloadFlow）
	if toolRT.Reloader != nil {
		server.BindFlowReloader(toolRT.ReloadFlow)
	}
	// [段12c] 视图推送面——chat 页唯一数据通道（P3-e）：首帧全量（连接建立补发）+ 每帧增量（无变化零字节）。
	// 同一会话被两个以上实例共享时增量只能有一个取帧者：`--page chat.html` 形态主端口即对话页（取帧）；
	// 管理面板形态增量归 [段12b-4] 的默认猫对话端口实例，主端口首帧走只读构建器
	// （不消耗待推标记——管理面板不订阅 view，但观测连接不得吃掉对话页尚未取走的块）。
	if *pageFlag == "chat.html" {
		server.BindView(wiring.Session.BuildViewFullJSON)
		server.BindViewFrame(wiring.Session.TakeViewFrameJSON)
	} else {
		server.BindView(wiring.Session.BuildViewFullJSONReadOnly)
	}
	wiring.Session.AttachView()
	wiring.Session.AttachConnInfo(server.ClientCount)

	// [段12b] 管理端路由（P3-d 段 1/2/4）——与请求面共用端点池存储（写入即时可见）
	// 宿主重启登记面——构造即把停机态接到会话层钩子（新需求 / 视图推送据此拒收）
	restartState := admin.NewRestartState(func(level int, message string) {
		logs.Add("CatHome5", level, message, "CONFIG", "", "", 0, frame.Current(), false)
	})
	// [段12b-1] 重启盘上现场——登记 / 接力 / 结算三阶段落 data:runtime/restart-intent.json。
	// 与 --majordomopush 的分工：push = 一次性会话注入（收件人看得见）；现场 = 事后可审计的盘上足迹
	// （下一次启动据此结算 done/stale，也是「受控重启才续跑」的判据来源）。
	restartIntent := admin.NewRestartIntentStore(filepath.Join(dataRoot, "runtime", "restart-intent.json"))
	restartState.SetIntentStore(restartIntent)
	// [段12b-2] 重启链会话侧钩子——T1 请求载荷（DataBox 全局盒）与登记面（置停机态）
	session.RestartRequestPayload = func() string {
		return toolRT.DB.GetString("global", "host_restart_request")
	}
	session.RestartRequestRegister = func(payload string) { restartState.RequestFromPayload(payload) }
	adminDeps := &admin.Deps{
		DataRoot:     dataRoot,
		Schema:       schema,
		Store:        store,
		Workspace:    workspace,
		Registry:     toolsResult.Registry,
		Pool:         toolsResult.Pool,
		Groups:       groups,
		LLMStore:     wiring.LLMStore,
		LlmModeStore: modeStore,
		Session:      wiring.Session,
		CatID:        wiring.CatID,
		DisplayName:  wiring.DisplayName,
		Running:      true,
		Port:         listenPort,
		DB:           toolRT.DBSvc,
		Logf: func(category string, level int, message string) {
			logs.Add("CatHome5", level, message, category, "", "", 0, frame.Current(), false)
		},
		Apply: func(catKey string, cfg *config.CatCfg) {
			// 按猫寻址（多猫面）——目标会话未装配（静默）时只落盘不生效
			inst := cats.findAny(catKey)
			catID := catKey
			if inst != nil && inst.id != "" {
				catID = inst.id
			}
			// 根表服务按配置重建（静默猫同样重建——一旦启动即按新白名单）
			catFS.Rebuild(catID, cfg)
			if inst == nil || inst.session == nil || inst.wiring == nil {
				return
			}
			// 本猫运行模式调整实时——cat.cfg runModeAdjust 落盘即改本猫覆盖（新会话保持）
			// 必须先于生效运行模式解析——api-mode/cat 的清空 / 改选经 Apply 进来，activeMode 要看到新值
			if cfg.RunModeAdjust != nil {
				inst.session.SetCatRunModeAdjust(cfg.RunModeAdjust.ModeID, cfg.RunModeAdjust.Model, cfg.RunModeAdjust.Thinking)
			} else {
				inst.session.SetCatRunModeAdjust("", "", "")
			}
			// 生效运行模式——模式级 toolPack 优先 → 本猫 cat.cfg.toolPack
			activeMode := activeModePtr(inst.session, modeStore)
			// 授权面实时——名单落盘即改本次运行的可调工具集（注入面仍新会话刷新）
			applySessionAuth(toolsResult.Registry, inst.session, inst.id, cfg, activeMode)
			// 工具包原生执行面——随 toolPack 切换换一套（新包独立状态；mau → nil）；生效工具包 = 模式级优先 → 本猫
			inst.session.SetPackToolExec(makePackToolExecFor(config.ResolveToolPackForMode(cfg, activeMode), workspace, cfg, store, schema, llmStore, inst.id, inst.wiring.Client, func(text string) {
				if inst.session.Pending != nil {
					inst.session.Pending.PostSystem(session.SysKindSystemAuto, text, "")
				}
			}, rootsLive))
			// 端点面实时——apiConfigId / reasoningEffort 经同步访问器切换（猫级覆盖，不改端点池）
			if inst.wiring.Client != nil {
				inst.wiring.Client.SetBinding(cfg.APIConfigID, cfg.ReasoningEffort)
			}
			// 缓存隔离键实时——cacheKey 落盘即改本猫出站 x-opencode-session（复活猫 B：
			// 面板建猫后补写项目级键，不必等下一次会话装配才生效）
			inst.session.SetCacheUserID(resolveCacheIsolationKey(store, schema, inst.id, cfg.CacheKey))
			// 库白名单实时——dbLibs 落盘即改本猫可访问库集合
			db.RegisterCat(inst.id, strings.EqualFold(inst.id, "majordomo"), cfg.DBLibs)
			cats.refreshCfg(inst.id, cfg)
			// 空会话自动新会话——配置改动落盘后，空会话（用户没有发言 + 空闲）直接重建注入面
			// （非空会话保持「新会话生效」不动）
			if inst.session != nil && inst.session.CanAutoNewSession() {
				router.HandleFor(inst.id, inst.session, "session.new")
			}
		},
		Restart: restartState,
		Dispatch: func(command string) bool {
			return router.Handle(command)
		},
	}
	// 受控根热更新回调——workspace 保存 / 受控根外地址申请登记后立即生效（不等重启）
	adminDeps.ApplyWorkspace = func(entries []config.RootEntry) {
		rootsLive.Apply(workspace.FSRoots())
		logs.Add("CatHome5", observe.LevelInfo,
			"roots.apply | 受控根热更新（立即生效，不重启）| "+rootsAuditNote(workspace), "WORKSPACE", "", "", 0, frame.Current(), false)
	}
	// 多猫寻址钩子（d-1c）——管理面 cat-config / cat-detail / 组列表成员面按 cat 取会话与运行态
	adminDeps.SessionFor = cats.sessionByKey
	// 默认猫对话端口读面（段12b-4 拉起后回写）——cat-detail 与面板「打开对话」同源
	adminDeps.MajorPort = cats.majorPort
	adminDeps.CatLookup = func(catKey string) (string, string, bool, int, *session.Session, bool) {
		inst := cats.findCat(catKey)
		if inst == nil {
			return "", "", false, 0, nil, false
		}
		name := inst.displayName
		if name == "" {
			name = inst.id
		}
		return inst.id, name, inst.running, inst.port, inst.session, true
	}
	// 多猫挂载重建投递口——cat 目标前文 ≤1 条时由管理面回调触发该猫 session.new
	// （对齐 C# DispatchInput(CatInputTarget(cat), "session.new")）
	adminDeps.DispatchForCat = func(catID, command string) bool {
		inst := cats.findCat(catID)
		if inst == nil || inst.session == nil {
			return false
		}
		return router.HandleFor(inst.id, inst.session, command)
	}
	// 归档 fork——从会话快照起一个新猫（上游身份原样）
	adminDeps.ArchiveFork = func(file, name string) (string, string) {
		return archiveForkFromSnapshot(dataRoot, cats, file, name)
	}
	// 全猫枚举（共享配置池改动后的空会话自动新会话——运行模式 / 前文方案池写面）
	adminDeps.CatSessions = func() []admin.CatSessionRef {
		entries := cats.entries()
		out := make([]admin.CatSessionRef, 0, len(entries))
		for _, inst := range entries {
			out = append(out, admin.CatSessionRef{ID: inst.id, Session: inst.session})
		}
		return out
	}
	// [段12b-3] 附属宿主实例装配（d-1a 组轻宿主 / d-1b 每猫独立对话端口）——
	// 端口即身份：猫实例闭包绑定本猫会话，组实例闭包绑定组名（C# StartCatHost / StartGroupHost 同构）。
	hostDeps := &hostInstanceDeps{
		DataRoot:         dataRoot,
		ConfigDir:        configDir,
		HTMLRoot:         htmlRoot,
		Version:          version,
		Area:             band.Area,
		FrontendTestPort: band.FrontendTestPort,
		Band:             band,
		Admin:            adminDeps,
		Snapshot:         builder.Build,
		DispatchCat: func(catID string, sess *session.Session, text string) bool {
			return router.HandleFor(catID, sess, text)
		},
		Logf: func(level int, message, category string) {
			logs.Add("CatHome5", level, message, category, "", "", 0, frame.Current(), false)
		},
	}
	catHosts := newCatHostManager(hostDeps)
	groupHosts := newGroupHostManager(hostDeps, groups)
	// 猫端口面——cat.start / cat.stop / cat.delete / 启动扫描共用同一实例表（单一端口真相源）
	cats.startHost = catHosts.start
	cats.stopHost = catHosts.stop
	// [段12b-4] 默认猫对话端口（d-1b 补齐）——管理面板形态下 majordomo 与多猫一样走端口族：
	// 面板「打开对话」按 GET /api/v1/cats 的 port 拼 URL，主端口是管理面板（index.html）时
	// 必须指向独立对话端口（C# 同形：majordomo 对话页独立于管理端口，`cat.start majordomo` 仍不支持——
	// 对齐 C# _cats 不含主干，本实例由启动链独占拉起，cat.stop / cat.delete 同样禁）。
	if !nonInteractive && *pageFlag != "chat.html" {
		if majorChatPort, err := catHosts.start(cats.major, 0); err == nil {
			cats.setMajorPort(majorChatPort)
			logs.Add("CatHome5", observe.LevelInfo, "默认猫对话端口已启动：majordomo | 端口 "+strconv.Itoa(majorChatPort), "CHAT", "", "", 0, frame.Current(), false)
		} else {
			logs.Add("CatHome5", observe.LevelWarn, "默认猫对话端口启动失败（面板「打开对话」暂不可用）："+err.Error(), "CHAT", "", "", 0, frame.Current(), false)
		}
	}
	// 组宿主面——管理端端口 / 运行态读面与起停钩子（组行 port / running 的真实数据源）
	adminDeps.GroupHostPort = groupHosts.port
	adminDeps.GroupHostRunning = groupHosts.running
	adminDeps.GroupHostStart = groupHosts.start
	adminDeps.GroupHostStop = groupHosts.stop
	// 组投递面——多猫注册表优先（目标猫可达判定 + 投递），未命中按「目标猫未运行」出声
	adminDeps.CatKnown = func(key string) bool {
		inst := cats.findDeliveryCat(key)
		return inst != nil && inst.session != nil
	}
	adminDeps.CatDeliver = func(key, content, origin string) bool {
		inst := cats.findDeliveryCat(key)
		if inst == nil || inst.session == nil {
			return false
		}
		return inst.session.PostUser(content, "user", "", origin)
	}
	server.BindAdmin(func(mux *http.ServeMux) { admin.Register(mux, adminDeps) })
	// [段12d] 对话页条件面（d-2）——按 C# HttpHostOptions 构造期条件注册：
	// 仅对话页实例（--page chat.html）注入；管理面板实例（index.html）保持 404（与 C# 管理端口同构）。
	if *pageFlag == "chat.html" {
		server.BindContext(wiring.Session.BuildContextView)
		server.BindKeyInfo(wiring.Session.BuildKeyInfoView)
		server.BindFullContext(wiring.Session.BuildFullContextView)
		server.BindEffort(
			func() string { return adminDeps.BuildEffortJSON(wiring.CatID) },
			func(value string) string { return adminDeps.SetEffortJSON(wiring.CatID, value) },
		)
		server.BindAPIRole(func() string {
			return admin.BuildAPIRoleJSON(wiring.Session, modeStore, wiring.LLMStore)
		})
		server.BindAPIRoleToggle(func() string {
			// 角色状态只有一份（Session 与 Client 共享 EndpointRole）——切换即全链生效
			role := wiring.Session.ToggleAPIRole()
			// 切角色 = 回到「默认 ⇄ 备用」跟随态——清本猫独立设置（已是未调整时空操作）
			adminDeps.SetCatRunModeAdjust(wiring.CatID, "", "", "")
			// 空会话自动新会话——切备用 / 主要后注入面立即按新生效模式重建
			adminDeps.AutoNewSessionIfEmpty(wiring.CatID, wiring.Session)
			return `{"ok":true,"role":` + session.JSONString(role) + `}`
		})
		server.BindAPIMode(func(modeID string) string {
			// 会话级运行模式选定（空 = 清除选定，跟随默认 / 备用角色）
			value := wiring.Session.SetRunModeOverride(modeID)
			return `{"ok":true,"modeId":` + session.JSONString(value) + `}`
		})
		server.BindAPIModeCat(func(modeID, model, thinking string) string {
			// 本猫运行模式调整 / 独立选定（落 cat.cfg，新会话保持）——生效即清会话级临时选定
			reply := adminDeps.SetCatRunModeAdjust(wiring.CatID, modeID, model, thinking)
			if catRunModeReplyOK(reply) {
				wiring.Session.SetRunModeOverride("")
			}
			return reply
		})
		server.BindAPIModels(func() string {
			return admin.BuildAPIModelsJSON(wiring.LLMStore, wiring.CatCfg.APIConfigID, wiring.Session.APIRoleBackup(), wiring.Session.ModelOverride())
		})
		server.BindAPIModel(func(model string) string {
			// 写面唯一入口——请求面副本由 SetModelOverrideHook 同步（见下方钩子接线）
			value := wiring.Session.SetModelOverride(model)
			return `{"ok":true,"model":` + session.JSONString(value) + `}`
		})
		// 会话级临时模型的请求面同步——选模型与 session.new 重建重置同经此钩子，
		// 两处副本（Session 展示面 / Client 请求面）不各自为政。
		if wiring.Client != nil {
			wiring.Session.SetModelOverrideHook(func(value string) { wiring.Client.SetModelOverride(value) })
		}
		server.BindInject(
			adminDeps.InjectProjectsJSON,
			adminDeps.InjectProjectJSON,
			adminDeps.InjectAutoJSON,
			adminDeps.InjectAutoSetJSON,
		)
	}
	// [段12e] mountAuto 消费面——消息里「上工/开工 <项目>」即时挂载（复用管理面挂载执行体，
	// 清单装配仍是 buildInjectListWithMount 单点；禁第二份规则）
	// 同段接线：catcfg.bridge 的宿主指令服务 + cat.cfg.set 的生效 / 校验面（与管理面写面同一实现）
	commandRouterRef = router
	router.Apply = adminDeps.Apply
	router.ValidateToolNames = adminDeps.ValidateToolNames
	router.ValidateEnabledRoots = adminDeps.ValidateEnabledRoots
	router.FilterInjectPaths = adminDeps.FilterInjectPaths
	router.AutoMount = adminDeps.TryAutoMountOnMessage
	// 每猫端口 Chat / cat.chat 的「上工/开工 <项目>」自动挂载（d-1 遗留收口）——
	// 每猫端口按 C# RouteChat → TryAutoMountOnMessage 按猫目标版（前文 ≤1 条带消息重建）；
	// cat.chat 按 C# Cats.cs:383 → AutoMountForCat（只落盘不重建）
	router.AutoMountForCat = adminDeps.TryAutoMountForCat
	router.AutoMountOnCatChat = adminDeps.AutoMountForCat
	// 多猫注册表后置校验面——新猫继承 defaultEnabledRoots 时过滤池外根（与 cat-config 写面同源）
	cats.validateRoots = adminDeps.ValidateEnabledRoots

	// [段12e-2] 启动期端口面拉起（交互模式专属——`--run` headless 不监听任何端口）
	// 猫：启动扫描标记 running 的猫各起一个独立对话端口（端口族分配，沿用上次端口优先）；
	// 组：enabled 组各起一个轻宿主（9000-9099 向上寻路）——对齐 C# StartEnabledGroupHosts。
	if !nonInteractive {
		cats.startHostsOnBoot()
		groupHosts.startEnabled()
	}

	if htmlRoot == "" {
		boot.Report("HTML_ROOT_MISSING", observe.KindEnv, "外观层（静态页）", observe.StateEmpty,
			"未定位 html 根（源码区 CatHome4/html 或 --html-root）", "用 --html-root 指定静态页目录，或确认 workspace.json 的 mau 根可达", "S6")
	}

	// 组订阅巡检（p4-3）——静默窗口到期且订阅者有未读时汇总推送（主循环每帧调用，内部 1 秒节流；对应 C# GroupAutoForward.PumpIdle）
	groupForward := &groupForwarder{svc: groupSvc}
	// [段12f] 机制 ticker——100ms 帧序（对齐 C# 主循环）：组 Flow 驱动 → OA 结算 → 会话推进 → 重启闸门。
	// 快照 / SSE 仍走 250ms Pump（观测面节拍与机制节拍分离）。
	gate := newRestartGate(restartState, wiring.Session, toolRT.Runner, toolRT.OA, workspace,
		dataRoot, listenPort, band.Area, *pageFlag, func(level int, message, category string) {
			logs.Add("CatHome5", level, message, category, "", "", 0, frame.Current(), false)
		})
	// 多会话 Idle 判据——全局闸门等全部已建会话（多猫面；majordomo 恒在列）
	gate.setSessionsProvider(cats.sessions)
	// 重启盘上现场——接力拉起即写 launching（登记面 registered 已在 restartState.Request 写）
	gate.setIntentStore(restartIntent)
	// 自启面（外壳件 2）——仅交互模式启用（非交互探针不得改写 HKCU Run）；托盘切换经 channel 回主线程执行
	var autoStart autoStartPoller
	var trayToggle chan struct{}
	if !nonInteractive {
		if note := autoStart.init(store, schema); note != "" {
			level := observe.LevelInfo
			if strings.Contains(note, "失败") {
				level = observe.LevelWarn
			}
			logs.Add("CatHome5", level, note, "AUTOSTART", "", "", 0, frame.Current(), false)
		}
		trayToggle = make(chan struct{}, 1)
	}
	restartCh := make(chan struct{}, 1)
	tickStop := make(chan struct{})
	tickerDone := make(chan struct{})
	if nonInteractive {
		// --run 模式不启 ticker——单指令驱动在主 goroutine 串行推进（见 [段12g-1]）
		close(tickerDone)
	} else {
		// [段12h] 开发态语料监听（L4）——CAT5_DEV=1 才启用（生产态静默重载是灾难）。
		// 变化经 PostToMain 投递到主循环执行（换图必须与 Tick 串行）；进程退出即随宿主结束。
		if os.Getenv("CAT5_DEV") == "1" && toolRT.Reloader != nil {
			toolRT.StartCorpusWatcher(500 * time.Millisecond)
			logs.Add("CatHome5", observe.LevelInfo, "语料监听已启用（CAT5_DEV=1 · 500ms 轮询 · 变化即 fresh 重载）", "TOOL", "", "", 0, frame.Current(), false)
		}
		go func() {
			defer close(tickerDone)
			ticker := time.NewTicker(100 * time.Millisecond)
			defer ticker.Stop()
			ticks := 0
			for {
				select {
				case <-tickStop:
					return
				case <-trayToggle:
					handleAutoStartToggle(store, schema, logs)
				case <-ticker.C:
					toolRT.Runner.Tick()
					// 语料热重载收尾——drain 的 pending 换图必须与 Tick 串行（换图读旧图内部 map）
					if toolRT.Reloader != nil {
						toolRT.Reloader.TickPending()
					}
					// 全部会话推进（多猫面——majordomo 与已启动猫逐条 Pump）
					cats.pumpAll()
					// 延迟队列泵（c-2）——共享队列到点条目按 catKey 分发（停机态保留；对齐 C# ChatBridge.PumpDelays）
					cats.pumpDelays(delays)
					// 组订阅巡检（p4-3）——静默窗口到期且订阅者有未读时汇总推送（对齐 C# RunInteractive 的 PumpIdle 位点）
					groupForward.Pump()
					// 按猫新会话请求（cat.new-session）——仅 Idle 时执行（轮内不重建）
					router.ConsumePendingNewSession()
					// 重启闸门（T3/T4）——通过后接力已拉起，主循环走退出通道
					if gate.Tick() {
						restartCh <- struct{}{}
					}
					// 自启配置轮询（5 s 粒度——覆盖 config-* / 前端写路径；C# CheckAutoStartPoll 同义）
					ticks++
					if ticks%300 == 0 {
						sweepSnapshots(dataRoot, cats.entries(), func(file, cat string, savedAt int64) {
							server.Broadcast("archive", archiveEventPayload(file, cat, savedAt))
						})
					}
					if ticks%50 == 0 {
						if note := autoStart.poll(store, schema); note != "" {
							level := observe.LevelInfo
							if strings.Contains(note, "失败") {
								level = observe.LevelWarn
							}
							logs.Add("CatHome5", level, note, "AUTOSTART", "", "", 0, frame.Current(), false)
						}
					}
				}
			}
		}()
	}

	// [段12g] 重启回执注入（T6）——上一宿主经 --majordomopush 传来的部署结论（一次性 system 消息）
	if push := strings.TrimSpace(*pushFlag); push != "" {
		if reply := wiring.Session.PostSystemMessage(session.SysKindRestart, push, ""); reply != "OK" {
			logs.Add("CatHome5", observe.LevelWarn, "宿主启动回执注入未受理："+reply, "RESTART", "", "", 0, frame.Current(), false)
		} else {
			logs.Add("CatHome5", observe.LevelInfo, "宿主启动回执已登记（重启链 T6——注入 Majordomo 会话）", "RESTART", "", "", 0, frame.Current(), false)
		}
	}
	// [段12g-2] 重启现场结算 + 轮级续跑（G9 / G10）——只有接力回执拉起的实例才续跑：
	//   controlled = 本次启动带 --majordomopush（relay 拉起的受控重启实锤），崩溃 / 人工启动不带；
	//   现场停在 registered / launching：带 push → done；不带 → stale 并出声（重启链未完成）。
	pushText := strings.TrimSpace(*pushFlag)
	if settled, changed := settleRestartIntent(restartIntent, pushText, version, os.Getpid()); changed {
		level := observe.LevelInfo
		if settled.Phase != admin.RestartPhaseDone || (settled.DeployReported && settled.DeployExit != 0) {
			level = observe.LevelWarn
		}
		logs.Add("CatHome5", level, restartIntentSummary(settled), "RESTART", "", "", 0, frame.Current(), false)
	}
	if !nonInteractive {
		resumed, skipped := resumePendingRounds(cats, pushText != "", func(level int, message string) {
			logs.Add("CatHome5", level, message, "RESTART", "", "", 0, frame.Current(), false)
		})
		if resumed+skipped > 0 {
			logs.Add("CatHome5", observe.LevelInfo, "轮级续跑结算：续跑 "+strconv.Itoa(resumed)+" / 跳过 "+strconv.Itoa(skipped), "RESTART", "", "", 0, frame.Current(), false)
		}
	}

	// [段12g-1] 单指令模式（--run）——非交互：不监听端口 / 不拉前端测试 / 不起托盘；
	// 投递一条指令 → 单 goroutine 驱动至全局 Idle → 输出 → 收尾退出（对齐 C# RunSingle）
	if nonInteractive {
		driver := runDriver{
			router: router,
			gate:   gate,
			tick: func() {
				toolRT.Runner.Tick()
				if toolRT.Reloader != nil {
					toolRT.Reloader.TickPending()
				}
				cats.pumpAll()
				cats.pumpDelays(delays)
				router.ConsumePendingNewSession()
			},
			state: func() (string, int, int) {
				runState, _, _ := wiring.Session.GetRunState()
				return runState, wiring.Session.Context.Count(), len(wiring.Session.Views.Blocks())
			},
		}
		exitCode := runSingleCommand(driver, *runFlag)
		if cmdCaptureFile != nil {
			outln("[CMD] 输出已落盘: " + cmdCaptureFile.Path())
		}
		// 收尾——不启 HTTP server / 前端测试服务（headless），只关外部子服务与观测写者
		close(tickStop)
		<-tickerDone
		shutdownHost(toolRT, logs)
		if cmdCaptureFile != nil {
			cmdCaptureFile.Close()
		}
		os.Exit(exitCode)
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		server.Pump()
	}()
	errCh := make(chan error, 1)
	go func() { errCh <- server.Start() }()

	startLine := fmt.Sprintf("CatHome5 宿主 | version=%s | area=%s | port=%d | dataRoot=%s | html=%s",
		version, band.Area, listenPort, dataRoot, htmlRoot)
	outln(startLine)
	logs.Add("CatHome5", observe.LevelInfo, startLine, "SYS", "", "", 0, 0, false)
	// [段12d-2] 托盘常驻（外壳件 1）——交互模式专属；失败记降级、宿主继续跑（托盘不可用不拖垮服务）
	var tray *trayController
	if !nonInteractive {
		tray = &trayController{
			exitCh:      make(chan struct{}, 1),
			toggleCh:    trayToggle,
			version:     version,
			area:        band.Area,
			dataRoot:    dataRoot,
			panelURL:    "http://127.0.0.1:" + strconv.Itoa(listenPort) + "/",
			autoStartOn: func() bool { return autoStartOn(store, schema) },
			logf: func(level int, message, category string) {
				logs.Add("CatHome5", level, message, category, "", "", 0, frame.Current(), false)
			},
		}
		if started, err := startTray(tray); err != nil {
			tray = nil
			logs.Add("CatHome5", observe.LevelWarn, "托盘未启用："+err.Error(), "TRAY", "", "", 0, frame.Current(), false)
			boot.Report("TRAY_UNAVAILABLE", observe.KindEnv, "外壳（托盘）", observe.StateUnavailable,
				"托盘初始化失败："+err.Error(), "重启宿主重试；不影响宿主服务", "S6")
		} else {
			tray = started
			logs.Add("CatHome5", observe.LevelInfo, "托盘已就绪（左键开面板 / 右键菜单）", "TRAY", "", "", 0, frame.Current(), false)
		}
	}
	// [段12d] 前端测试服务附属——本区段端口未监听则拉起 html/tests/server.js（P3-e 最后一块）
	// 对齐 C# StageS7「前端测试服务拉起」：已监听跳过（多实例保护）；依赖缺失 / 拉起失败记降级。
	feResult := fetest.Ensure(fetest.Config{
		Port:    band.FrontendTestPort,
		Root:    os.Getenv("CAT5_FE_TEST_ROOT"),
		MauRoot: repoRootOf(workspace),
		ExeDir:  config.ExeDir(),
	})
	if feResult.Service != nil {
		defer feResult.Service.Stop()
	}
	switch feResult.State {
	case fetest.StateStarted:
		logs.Add("CatHome5", observe.LevelInfo, "前端测试服务已启动："+feResult.Detail+"（cwd="+os.TempDir()+"）", "CONFIG", "", "", 0, frame.Current(), false)
	case fetest.StateListening:
		logs.Add("CatHome5", observe.LevelInfo, "前端测试服务已在监听，跳过拉起："+feResult.Detail, "CONFIG", "", "", 0, frame.Current(), false)
	case fetest.StateNoDir:
		logs.Add("CatHome5", observe.LevelWarn, "前端测试服务未拉起：未找到含 server.js 的测试目录（可用 CAT5_FE_TEST_ROOT 指定）", "CONFIG", "", "", 0, frame.Current(), false)
	case fetest.StateMissingDeps:
		logs.Add("CatHome5", observe.LevelWarn, "前端测试服务未拉起："+feResult.Detail+"——请在该目录执行 npm install 后重启", "CONFIG", "", "", 0, frame.Current(), false)
		boot.Report("FE_TEST_SERVICE_FAILED", observe.KindEnv, "前端测试服务", observe.StateUnavailable,
			"前端测试服务依赖缺失："+feResult.Detail, "在测试目录执行 npm install 后重启宿主", "S7")
	case fetest.StateFailed:
		logs.Add("CatHome5", observe.LevelErr, "前端测试服务拉起失败："+feResult.Detail, "CONFIG", "", "", 0, frame.Current(), false)
		boot.Report("FE_TEST_SERVICE_FAILED", observe.KindEnv, "前端测试服务", observe.StateUnavailable,
			"前端测试服务拉起失败："+feResult.Detail, "开发期手动执行 node server.js（html/tests 目录）后重启", "S7")
	}
	if boot.HasAny() {
		logs.Add("CatHome5", observe.LevelWarn, boot.BuildSummaryLine(), "SYS", "", "", 0, 0, false)
	}

	// [段13] 退出——信号 / 托盘退出 / 重启交接 / HTTP 异常 → 优雅关闭
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	var trayExitCh <-chan struct{}
	if tray != nil {
		trayExitCh = tray.exitCh
	}
	select {
	case sig := <-sigCh:
		logs.Add("CatHome5", observe.LevelInfo, "收到退出信号："+sig.String(), "SYS", "", "", 0, 0, false)
	case <-trayExitCh:
		logs.Add("CatHome5", observe.LevelInfo, "收到托盘退出请求——优雅收尾", "TRAY", "", "", 0, frame.Current(), false)
	case <-restartCh:
		logs.Add("CatHome5", observe.LevelInfo, "重启交接完成——宿主收尾退出（接力者已接管部署）", "RESTART", "", "", 0, frame.Current(), false)
	case err := <-errCh:
		if err != nil {
			logs.Add("CatHome5", observe.LevelErr, "HTTP 服务异常退出："+err.Error(), "SYS", "", "", 0, 0, false)
			fmt.Fprintln(os.Stderr, "HTTP 服务异常退出: "+err.Error())
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = server.Shutdown(ctx)
	// 附属宿主实例收尾——每猫独立对话端口 + 组轻宿主（先停实例，再停共享子服务）
	catHosts.stopAll()
	groupHosts.stopAll()
	close(tickStop)
	<-tickerDone
	wg.Wait()
	shutdownHost(toolRT, logs)
}

// shutdownHost 宿主退出收尾——外部子服务关停 + 观测写者关闭（--run 与常驻共用）。
func shutdownHost(toolRT *toolRuntime, logs *observe.LogStore) {
	// 浏览器实例收尾——有头实例保活（人工登录窗口等待人的动作），其余 CDP Browser.close 清理
	if toolRT.Browser != nil {
		toolRT.Browser.Shutdown()
	}
	// ts 服务收尾——关 stdin 让 node 退出（超时强杀进程树），不留孤儿
	if toolRT.Ts != nil {
		toolRT.Ts.Shutdown()
	}
	// cs 桥收尾——关停自管 MauCsBridge 子进程（复用到的外部实例不动）
	if toolRT.Cs != nil {
		toolRT.Cs.Shutdown()
	}
	// py 服务收尾——停止全部已拉起服务进程（stdio 服务池），不留孤儿
	if toolRT.Py != nil {
		toolRT.Py.Shutdown()
	}
	logs.Close()
}

// bootSink 是启动早期诊断 sink——三级落点：数据根 runs/<ts> → %TEMP%/CatHome5/runs/<ts> → 仅内存。
type bootSink struct {
	mu     sync.Mutex
	lines  []string
	dir    string
	mode   string
	failed bool
}

// newBootSink 创建空 sink。
func newBootSink() *bootSink { return &bootSink{mode: "memory"} }

// Init 解析落点并写一行头部（幂等）。
func (b *bootSink) Init(dataRoot string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.dir != "" || b.mode != "memory" {
		return
	}
	stamp := time.Now().Format("20060102_150405")
	if dataRoot != "" {
		normal := filepath.Join(dataRoot, "runs", stamp)
		if tryOpenDir(normal) {
			b.dir = normal
			b.mode = "normal"
			b.appendHeadLocked(stamp, "normal")
			return
		}
	}
	temp := filepath.Join(os.TempDir(), "CatHome5", "runs", stamp)
	if tryOpenDir(temp) {
		b.dir = temp
		b.mode = "temp"
		b.appendHeadLocked(stamp, "temp")
		return
	}
	b.lines = append(b.lines, "==== CatHome5 启动诊断 | "+stamp+" | sink=memory | version="+version+" ====")
}

// Add 记一条早期诊断——内存必留，磁盘尽力写（失败置标志，不抛）。
func (b *bootSink) Add(stage, message string) {
	line := time.Now().Format("2006-01-02 15:04:05.000") + " | " + stage + " | " + message
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lines = append(b.lines, line)
	if b.dir == "" {
		return
	}
	f, err := os.OpenFile(filepath.Join(b.dir, "startup.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		b.failed = true
		return
	}
	_, writeErr := f.WriteString(line + "\r\n")
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		b.failed = true
	}
}

// Drain 取走全部缓冲行并清空内存（回灌日志总账用）。
func (b *bootSink) Drain() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]string, len(b.lines))
	copy(out, b.lines)
	b.lines = nil
	return out
}

// Dir 返回实际落点目录（空 = 仅内存）。
func (b *bootSink) Dir() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.dir
}

// appendHeadLocked 写头部行（调用方持锁）。
func (b *bootSink) appendHeadLocked(stamp, mode string) {
	head := "==== CatHome5 启动诊断 | " + stamp + " | sink=" + mode + " | version=" + version + " ===="
	b.lines = append(b.lines, head)
	f, err := os.OpenFile(filepath.Join(b.dir, "startup.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		b.failed = true
		return
	}
	_, _ = f.WriteString(head + "\r\n")
	_ = f.Close()
}

// tryOpenDir 目录可用性探测——建目录 + 试写一行探针。
func tryOpenDir(dir string) bool {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false
	}
	f, err := os.OpenFile(filepath.Join(dir, "startup.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

// mustMkdir 建目录（失败不阻断——后续写面各自降级出声）。
func mustMkdir(dir string) {
	_ = os.MkdirAll(dir, 0o755)
}

// resolveHTMLRoot 解析静态页根：flag > 环境变量 > workspace 的 mau 根 > 可执行目录。
func resolveHTMLRoot(flagValue string, workspace *config.WorkspaceConfig) string {
	candidates := make([]string, 0, 4)
	if flagValue != "" {
		candidates = append(candidates, flagValue)
	}
	if env := os.Getenv("CAT5_HTML_ROOT"); env != "" {
		candidates = append(candidates, env)
	}
	if root := repoRootOf(workspace); root != "" {
		candidates = append(candidates, filepath.Join(root, "CatHome4", "html"))
	}
	candidates = append(candidates, filepath.Join(config.ExeDir(), "html"))
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(candidate, "index.html")); err == nil {
			if abs, absErr := filepath.Abs(candidate); absErr == nil {
				return abs
			}
			return candidate
		}
	}
	return ""
}

// repoRootOf 取 workspace 里 id=mau 的根路径（空 = 未配置）。
func repoRootOf(workspace *config.WorkspaceConfig) string {
	if workspace == nil {
		return ""
	}
	for _, root := range workspace.RootsSnapshot() {
		if strings.EqualFold(root.ID, "mau") {
			return root.Path
		}
	}
	return ""
}

// resolveBricksIndex 解析 Bricks 索引路径：flag > 环境变量 CAT5_BRICKS > workspace 的 mau 根。
func resolveBricksIndex(flagValue string, workspace *config.WorkspaceConfig) string {
	if flagValue != "" {
		return flagValue
	}
	if env := os.Getenv("CAT5_BRICKS"); env != "" {
		return env
	}
	if dir := config.ExeDir(); dir != "" {
		candidate := filepath.Join(dir, "Bricks", "index.json")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	if root := repoRootOf(workspace); root != "" {
		return filepath.Join(root, "Bricks", "index.json")
	}
	return ""
}

// resolveCorpusDir 解析语料根：flag > 环境变量 CAT5_CORPUS > <exeDir>/corpus/ch4 > workspace 的 mau 根。
//
// 显式 flag 原样返回（不可读由 LoadGroups 出声）；其余候选按目录存在判定——
// 部署实例自持 corpus/ch4，施工仓实例回落 mau 仓。
func resolveCorpusDir(flagValue string, workspace *config.WorkspaceConfig) string {
	if flagValue != "" {
		return flagValue
	}
	if env := os.Getenv("CAT5_CORPUS"); env != "" {
		return env
	}
	if dir := config.ExeDir(); dir != "" {
		candidate := filepath.Join(dir, "corpus", "ch4")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	if root := repoRootOf(workspace); root != "" {
		candidate := filepath.Join(root, "corpus", "ch4")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	return ""
}

// snapshotTools 把注册表投影为快照 tools 段（C# BuildToolsJson 同口径：name / group / builtin）。
func snapshotTools(reg *toolpool.Registry) []observe.Tool {
	entries := reg.All()
	out := make([]observe.Tool, 0, len(entries))
	for _, entry := range entries {
		out = append(out, observe.Tool{Name: entry.Name, Group: entry.OwnerFlow, Builtin: entry.IsBuiltin})
	}
	return out
}

// toRootPaths 转观测面根表视图。
func toRootPaths(workspace *config.WorkspaceConfig) []observe.RootPath {
	if workspace == nil {
		return nil
	}
	snapshot := workspace.RootsSnapshot()
	out := make([]observe.RootPath, 0, len(snapshot))
	for _, root := range snapshot {
		out = append(out, observe.RootPath{ID: root.ID, Path: root.Path, Writable: root.Writable})
	}
	return out
}

// rootsAuditNote 受控根对账文本——生效根 + 同 path 多根检出。
func rootsAuditNote(workspace *config.WorkspaceConfig) string {
	if workspace == nil {
		return "无受控根"
	}
	entries := workspace.RootsSnapshot()
	if len(entries) == 0 {
		return "无受控根"
	}
	var ids []string
	seen := make(map[string]bool)
	var conflicts []string
	for _, root := range entries {
		ids = append(ids, root.ID+"="+root.Path)
		key := strings.ToLower(root.Path)
		if seen[key] {
			conflicts = append(conflicts, root.ID)
		}
		seen[key] = true
	}
	note := "生效 " + itoa(len(entries)) + " 根：" + strings.Join(ids, " · ")
	if len(conflicts) > 0 {
		note += " | 同 path 多根：" + strings.Join(conflicts, ", ")
	}
	return note
}

// splitDegrade 拆分 `CODE|state|detail` 形态的降级行。
func splitDegrade(raw string) (code, state, detail string, ok bool) {
	parts := strings.SplitN(raw, "|", 3)
	if len(parts) != 3 {
		return "", "", "", false
	}
	return parts[0], parts[1], parts[2], true
}

// mapDegradeState 把配置面降级状态映射为 boot 形态词。
func mapDegradeState(state string) string {
	switch state {
	case "fallback", "use-subdir", "rebuilt", "unavailable", "empty", "readonly":
		return state
	default:
		return observe.StateFallback
	}
}

// itoa 整数转字符串。
func itoa(v int) string { return strconv.Itoa(v) }
