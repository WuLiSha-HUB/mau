using System;
using System.Collections.Generic;
using System.IO;
using CatHome4.Admin;
using CatHome4.Contracts;
using CatHome4.Core;
using CatHome4.Http;
using CatHome4.Observe;
using Mau.Development;
using Mau.Providers;
using Mau.Runtime;

namespace CH4
{
    /// <summary>
    /// 启动段上下文——八段执行器之间传递的启动期状态（段间唯一数据通道）。
    /// 段失败后对应字段保持空值 / 默认值，后续段据 Ready 标志判断可用性并继续（设计 §2.2 纪律）。
    /// </summary>
    internal sealed class BootContext
    {
        /// <summary>语料生成物 dll 目录</summary>
        internal string DllDir = "";

        /// <summary>非交互模式（--run/--script/--selfcheck/--probe-llm）</summary>
        internal bool Headless = false;

        /// <summary>数据根绝对路径（S2 产物）</summary>
        internal string DataRoot = "";

        /// <summary>配置目录 Data/config（S2 产物）</summary>
        internal string ConfigDir = "";

        /// <summary>受控根配置（S2 产物；S2 失败保持 null）</summary>
        internal WorkspaceConfig Workspace = null;

        /// <summary>受控根对账是否存在同 path 多根（S2 产物）</summary>
        internal bool RootsConflict = false;

        /// <summary>受控根对账结论文本（S2 产物）</summary>
        internal string RootsNote = "";

        /// <summary>配置段注册结论（S1 产物）</summary>
        internal string SegmentNote = "";

        /// <summary>全局配置存储（S1 产物）</summary>
        internal ConfigStore LlmConfig = null;

        /// <summary>LLM 端点池（S1 产物）</summary>
        internal CH_LlmApiConfigStore ApiConfigStore = null;

        /// <summary>外观配置池（S1 产物）</summary>
        internal CH_AppearanceConfigStore AppearanceStore = null;

        /// <summary>网页资产下载服务（S1 构造 / S7 接线启动）</summary>
        internal WebFetchService WebFetchSvc = null;

        /// <summary>本次运行观测目录（S3 产物）</summary>
        internal string RunDir = "";

        /// <summary>工具组来源清单（S4 产物）</summary>
        internal List<ToolGroupSource> PoolGroups = new List<ToolGroupSource>();

        /// <summary>会话上下文（S5 产物）</summary>
        internal ChatContext ChatCtx = null;

        /// <summary>默认会话存储（S5 产物）</summary>
        internal SessionStore ChatStore = null;

        /// <summary>默认猫配置（S5 产物；缺失为 null）</summary>
        internal CatHostService.CatCfgData DefaultCfg = null;

        /// <summary>默认猫 API 配置引用（S5 产物）</summary>
        internal Guid DefaultApiConfigId = Guid.Empty;

        /// <summary>默认猫工具名原始串（S5 产物）</summary>
        internal string DefaultToolNames = "";

        /// <summary>默认会话标识（S5 产物）</summary>
        internal string DefaultSessionId = "";

        /// <summary>默认会话工具面（S5 产物）</summary>
        internal ToolSpec[] DefaultTools = new ToolSpec[0];

        /// <summary>默认会话视图存储（S5 产物）</summary>
        internal SessionViewStore ChatViewStore = null;

        /// <summary>受控根段是否就绪（S2 收尾置位）</summary>
        internal bool WorkspaceReady = false;

        /// <summary>配置面段是否就绪（S1 收尾置位）</summary>
        internal bool ConfigReady = false;

        /// <summary>会话段是否就绪（S5 收尾置位）</summary>
        internal bool SessionReady = false;
    }

    /// <summary>
    /// 启动段降级策略——每个 Step 必须显式声明，无默认值（设计 §2.2 纪律：未声明视为审查期缺陷）。
    /// </summary>
    internal enum BootDegradePolicy
    {
        /// <summary>失败登记后继续——后续段自行判断可用性</summary>
        Continue = 0,

        /// <summary>失败即置本段产物为空集——依赖本段产物的能力整体不可用</summary>
        EmptySet = 1,

        /// <summary>内部一致性缺陷——ERROR 级出声并计入需上报栏</summary>
        Internal = 2
    }

    /// <summary>
    /// Program 启动段执行器分部（A260）——八段 Extract Method 与段级降级。
    /// 规格：Project/CH4/design-ch4-host-bootstrap-resilience.md §2.2。
    /// 边界：本分部只做「按外部依赖边界切段 + 段失败登记后继续」，不含业务逻辑。
    /// 段序：S0 → S2 → S1 → S3 → S4 → S5 → S6 → S7（受控根先于配置面——WritableRootPaths 是配置面服务的构造入参）。
    /// </summary>
    public static partial class Program
    {
        /// <summary>
        /// 执行一个启动段——异常即登记降级并继续（R1：任何环境异常不得阻断启动）。
        /// </summary>
        /// <param name="ctx">启动段上下文</param>
        /// <param name="stage">段名（S0..S7）</param>
        /// <param name="ability">该段承载的能力名（进降级条目的 Ability 字段）</param>
        /// <param name="policy">降级策略（必填，无默认值）</param>
        /// <param name="action">段体</param>
        internal static void RunStep(BootContext ctx, string stage, string ability, BootDegradePolicy policy, Action<BootContext> action)
        {
            try
            {
                action(ctx);
            }
            catch (Exception ex)
            {
                string code = "STAGE_FAILED_" + stage;
                string kind = StartupDegradation.KindEnv;
                string state = StartupDegradation.StateUnavailable;
                string fix = "查看启动报告（startup_report.json）与运行日志 err_all.txt 定位该段失败点，修复后重启";
                int level = 2;
                if (policy == BootDegradePolicy.EmptySet)
                {
                    state = StartupDegradation.StateEmpty;
                    fix = "该段承载的能力整体不可用——按启动报告（startup_report.json）列出的原因修复后重启";
                }
                if (policy == BootDegradePolicy.Internal)
                {
                    kind = StartupDegradation.KindInternal;
                    fix = "内部一致性缺陷（需上报）——附启动报告（startup_report.json）与运行日志 err_all.txt 反馈";
                    level = 3;
                }
                // 启动期失败必须可见——S3（观测日志）之前的段失败时 LogStore 未就绪，Console 是唯一出口
                Console.WriteLine("[BOOT] 段失败 " + stage + " | " + ex.GetType().Name + " | " + ex.Message);
                StartupDegradation.Report(code, kind, ability, state, "启动段 " + stage + " 失败：" + ex.Message, fix, stage);
                BootLog.Add(stage, "段失败 | " + ex.GetType().Name + " | " + ex.Message);
                LogStore.Add("CatHome4", level, "boot.stage | " + stage + " | 失败：" + ex.Message, "BOOT");
            }
        }

        /// <summary>
        /// 登记「前置段未就绪 → 本段跳过」——避免级联异常刷屏，让缺口在启动健康面上一目了然。
        /// </summary>
        /// <param name="stage">本段名</param>
        /// <param name="ability">本段能力</param>
        /// <param name="missingStage">缺失的前置段名</param>
        internal static void SkipStage(string stage, string ability, string missingStage)
        {
            StartupDegradation.Report("STAGE_SKIPPED_" + stage, StartupDegradation.KindEnv, ability,
                StartupDegradation.StateUnavailable,
                "前置段 " + missingStage + " 未就绪，本段跳过",
                "按启动报告（startup_report.json）修复前置段 " + missingStage + " 的原因后重启", stage);
            BootLog.Add(stage, "跳过 | 前置段 " + missingStage + " 未就绪");
            LogStore.Add("CatHome4", 2, "boot.stage | " + stage + " | 跳过：前置段 " + missingStage + " 未就绪", "BOOT");
        }

        /// <summary>
        /// S0 机制服务——端口段解析 + 线程守卫 / OA / CommandBus / FlowRunner + DataBox 基础绑定。
        /// </summary>
        /// <param name="ctx">启动段上下文</param>
        internal static void StageS0(BootContext ctx)
        {
            // 端口段解析——机器级端口空间按区划分（开发区向下 / 部署区向上——A74：两区实例可同时运行）
            _portBand = ResolvePortBand();
            // 线程守卫 + 机制服务
            ThreadGuard guard = new ThreadGuard();
            _oa = new OA(guard);
            _bus = new CommandBus(guard);
            IdAllocator ids = new IdAllocator();
            _runner = new FlowRunner(guard, _oa, _bus, ids);
            // DataBox 服务绑定——积木 TryResolve 面（OA；ILlmRuntime 由 Providers 段绑定）
            DataBox.Bind<IOA>(_oa);
            // A283：CommandBus 不作服务绑定——语料 `⇚` 能力保留（FlowRunner 持有本体），宿主侧零投递、积木零引用
        }

        /// <summary>
        /// S2 受控根——数据根锚定 + workspace.json 加载对账 + FileSystemService 绑定（先于配置面：WritableRootPaths 是其入参）。
        /// </summary>
        /// <param name="ctx">启动段上下文</param>
        internal static void StageS2(BootContext ctx)
        {
            // 文件系统服务——file.* 积木依赖（受控根 = workspace.json 配置 roots；回收站=可写根 CatTemp/fs_recycle——P8.5 配置群）
            string dataRoot = ResolveDataRoot();
            ctx.DataRoot = dataRoot;
            ctx.ConfigDir = Path.Combine(dataRoot, "Data", "config");
            WorkspaceConfig workspace = WorkspaceConfig.Load(Path.Combine(dataRoot, "Data", "config", "workspace.json"), dataRoot);
            // A266/A273 固定根校准——data / db 路径由系统计算（路径锁定），缺则补、偏差则写回；失败出声不阻断启动
            string dbRootNote = AdminService.EnsureFixedRoots(workspace, dataRoot);
            if (dbRootNote.Length > 0)
            {
                BootLog.Add("S2", "固定根 | " + dbRootNote);
            }
            ctx.Workspace = workspace;
            // 受控根配置绑定——file.* 积木 / Admin 工作区页签 / 根寻址服务的唯一数据源
            DataBox.Bind<WorkspaceConfig>(workspace);
            // A260 受控根降级登记——加载期已自动兜底的事实进启动健康面（不阻断启动）
            for (int i = 0; i < workspace.LoadDegrades.Count; i = i + 1)
            {
                ReportLoadDegrade(workspace.LoadDegrades[i], "文件工具（受控根）",
                    "管理面板 → 工作区 → 修正 workspace.json 根路径", "S2");
            }
            // A153 受控根启动对账——生效根回显 + 同 path 多根检出（文本在 LogStore 就绪后于段3b 落盘）
            bool rootsConflict = false;
            string rootsNote = RootsAuditNote(workspace, out rootsConflict);
            ctx.RootsConflict = rootsConflict;
            ctx.RootsNote = rootsNote;
            // mau 仓库根注入——受控根 id=mau → MauGroupBuilder/BrickIndex 静态入口（BRIK-MAU 工具 + 翻译器积木索引解析优先注入值）
            for (int i = 0; i < workspace.Roots.Length; i = i + 1)
            {
                if (string.Equals(workspace.Roots[i].Id, "mau", StringComparison.OrdinalIgnoreCase))
                {
                    Mau.Development.MauGroupBuilder.SetWorkspaceRoot(workspace.Roots[i].Path);
                    Mau.Translator.BrickIndex.SetWorkspaceRoot(workspace.Roots[i].Path);
                    break;
                }
            }
            // 兜底实例 = 常驻根子集（workspace/runtime）——猫级实例解析失败时只剩 workspace 可用（失败默认收紧，不回落全量）
            List<WorkspaceConfig.RootEntry> fallbackRoots = new List<WorkspaceConfig.RootEntry>();
            for (int i = 0; i < workspace.Roots.Length; i = i + 1)
            {
                WorkspaceConfig.RootEntry entry = workspace.Roots[i];
                if (string.Equals(entry.Id, "workspace", StringComparison.OrdinalIgnoreCase) || string.Equals(entry.Id, "runtime", StringComparison.OrdinalIgnoreCase))
                {
                    fallbackRoots.Add(entry);
                }
            }
            DataBox.Bind<FileSystemService>(new FileSystemService(fallbackRoots.ToArray(), Path.Combine(WorkspaceRecycleRoot(workspace, dataRoot), "CatTemp", "fs_recycle")));
            // A267 条目库服务——库根取受控根 db（A266 启动自愈保证存在）；DbCat 积木经 DataBox 取用
            string dbRoot = "";
            for (int i = 0; i < workspace.Roots.Length; i = i + 1)
            {
                if (string.Equals(workspace.Roots[i].Id, "db", StringComparison.OrdinalIgnoreCase))
                {
                    dbRoot = workspace.Roots[i].Path;
                    break;
                }
            }
            if (dbRoot.Length > 0)
            {
                EmbeddingService embedding = BindEmbeddingService(dataRoot);
                DataBox.Bind<DbService>(new DbService(dbRoot, embedding));
            }
            else
            {
                BootLog.Add("S2", "db 服务 | 未绑定：受控根 db 缺失");
            }
            ctx.WorkspaceReady = true;
        }

        /// <summary>
        /// 嵌入服务绑定——模型目录 Data/models/bge-small-zh-v1.5；缺件时从部署区 assets/models/ 播种（design-ch4-db.md §12.2）。
        /// </summary>
        /// <param name="dataRoot">数据根（Data 的父目录）</param>
        /// <returns>嵌入服务实例（模型缺失时 IsAvailable=false——调用方降级）</returns>
        private static EmbeddingService BindEmbeddingService(string dataRoot)
        {
            string modelId = EmbeddingService.DefaultModelId;
            string modelDir = Path.Combine(Path.Combine(Path.Combine(dataRoot, "Data"), "models"), modelId);
            string sourceDir = Path.Combine(Path.Combine(Path.Combine(AppContext.BaseDirectory, "assets"), "models"), modelId);
            string[] required = new string[] { "model.onnx", "tokenizer.json", "vocab.txt", "config.json" };
            bool missing = false;
            for (int i = 0; i < required.Length; i = i + 1)
            {
                if (!File.Exists(Path.Combine(modelDir, required[i])))
                {
                    missing = true;
                    break;
                }
            }
            if (missing)
            {
                if (Directory.Exists(sourceDir))
                {
                    try
                    {
                        Directory.CreateDirectory(modelDir);
                        for (int i = 0; i < required.Length; i = i + 1)
                        {
                            string src = Path.Combine(sourceDir, required[i]);
                            if (File.Exists(src))
                            {
                                File.Copy(src, Path.Combine(modelDir, required[i]), true);
                            }
                        }
                        BootLog.Add("S2", "嵌入模型 | 已从部署区播种: " + modelDir);
                    }
                    catch (Exception ex)
                    {
                        BootLog.Add("S2", "嵌入模型 | 播种失败: " + ex.Message);
                    }
                }
                else
                {
                    BootLog.Add("S2", "嵌入模型 | 源缺失（部署区 assets/models/" + modelId + "）——向量通道不可用");
                }
            }
            return new EmbeddingService(modelDir, modelId);
        }

        /// <summary>
        /// S1 配置面——配置群全目录装载（`*.cfg` → 段）+ 全局配置 + 三配置池 + 各服务绑定（LLM / Roslyn / 视觉 / Ps / py / 浏览器 / 下载 / 宿主指令 / 音频）。
        /// </summary>
        /// <param name="ctx">启动段上下文</param>
        internal static void StageS1(BootContext ctx)
        {
            if (!ctx.WorkspaceReady)
            {
                SkipStage("S1", "配置面", "S2");
                return;
            }
            string dataRoot = ctx.DataRoot;
            WorkspaceConfig workspace = ctx.Workspace;
            string configDir = ctx.ConfigDir;
            // A364 schema 播种退役——纯 KV：目录下全部 *.cfg 直接装入内存（文件名去后缀 = 键前缀段）
            // 无声明面 / 无模板 / 无白名单：未落盘的键由消费侧硬编码默认值兜底
            ConfigStore llmConfig = ConfigStore.LoadDir(configDir);
            string segmentNote = "config.seg | 目录扫描 " + configDir;
            DataBox.Bind<ConfigStore>(llmConfig);
            // M1a LLM API 配置池——llm-api.json 明文（零 key）+ Data/secrets 独立秘密文件（CH3 同构迁移；环境变量首次导入兜底）
            CH_LlmApiConfigStore apiConfigStore = new CH_LlmApiConfigStore(
                Path.Combine(dataRoot, "Data", "config"),
                Path.Combine(dataRoot, "Data", "secrets"));
            DataBox.Bind<CH_LlmApiConfigStore>(apiConfigStore);
            ReportStorageDegrade(apiConfigStore.StorageWritable, apiConfigStore.StorageError, "配置面（LLM 端点）");
            // A244 外观配置池——appearance.json 明文（无密钥面；每猫 appearanceId 引用 + 唯一默认项）
            CH_AppearanceConfigStore appearanceStore = new CH_AppearanceConfigStore(
                Path.Combine(dataRoot, "Data", "config"));
            DataBox.Bind<CH_AppearanceConfigStore>(appearanceStore);
            ReportStorageDegrade(appearanceStore.StorageWritable, appearanceStore.StorageError, "外观配置池");
            // A379 QQ 机器人配置池——qqbot.json 明文（零 secret）+ Data/secrets/qqbot.cfg 独立秘密文件
            CH_QqBotConfigStore qqBotStore = new CH_QqBotConfigStore(
                Path.Combine(dataRoot, "Data", "config"),
                Path.Combine(dataRoot, "Data", "secrets"));
            DataBox.Bind<CH_QqBotConfigStore>(qqBotStore);
            ReportStorageDegrade(qqBotStore.StorageWritable, qqBotStore.StorageError, "QQ 机器人配置池");
            // A405 HTTP 注入通道池——channels.json 明文（零 Key）+ Data/secrets/channels.cfg 独立秘密文件
            CH_ChannelConfigStore channelStore = new CH_ChannelConfigStore(
                Path.Combine(dataRoot, "Data", "config"),
                Path.Combine(dataRoot, "Data", "secrets"));
            DataBox.Bind<CH_ChannelConfigStore>(channelStore);
            ReportStorageDegrade(channelStore.StorageWritable, channelStore.StorageError, "HTTP 注入通道池");
            // M1 语料面 Runtime——默认端点语义（QuickCat 工单 llm.stream 消费面；Guid.Empty=每次调用实时解析默认配置）
            _llmRuntime = new DeepSeekLlmRuntime(apiConfigStore, Guid.Empty, llmConfig);
            DataBox.Bind<ILlmRuntime>(_llmRuntime);
            // P8 三期——Roslyn cs.* 编码工具域（MauRoslynBridge——受控根=可写根子集，只读知识根不参与项目扫描；磁盘权威快照 + 三态缓存）
            DataBox.Bind<ICSharpBridge>(new MauRoslynBridge(WritableRootPaths(workspace)));
            // R2.2 图像识别服务——DeepSeek vision 模型（vision.api_config_id 引用 LLM 池配置；未配置=不可用）
            DataBox.Bind<IVisionService>(new Mau.Providers.DeepSeekVisionService(apiConfigStore, llmConfig));
            // PsCat PowerShell 执行服务——EncodedCommand 免转义 + UTF-8 内建 + 写文件拦截 + 超时进程树杀（PsService）
            DataBox.Bind<IPsService>(new PsService());
            // ShCat Linux 命令行服务——bash 单行指令（解释器读配置 sh.shell_path；Windows 侧 Available=false）
            // 工具面按平台过滤（工具定义 platforms 字段）——Windows 侧 sh-exec 不入池，此处绑定只为让积木拿到具名不可用回执
            DataBox.Bind<Mau.Runtime.IShellService>(CatHome4.Platform.PlatformServices.CreateShell(llmConfig.Get("sh.shell_path", "")));
            // py 执行（异步任务面）——解释器读配置 py.python_path；任务句柄归基座持有（design-ch4-python-scripts §三）
            Mau.Runtime.PyService pySvc = new Mau.Runtime.PyService(WritableRootPaths(workspace));
            DataBox.Bind<IPyService>(pySvc);
            // py 常驻服务宿主——与 node 走同一条全局服务路径（共用 StdioServiceHost 内核 · design-ch4-py-tools §三）
            // 解释器读 py.python_path · 启动参数前缀 -u（无缓冲）· 锚文件 py_<服务名>.pid（与 node 锚分离，各自自愈）
            Mau.Runtime.PyHostService pyHostSvc = new Mau.Runtime.PyHostService(WritableRootPaths(workspace));
            pyHostSvc.Configure(System.IO.Path.Combine(dataRoot, "Data", "runtime"));
            DataBox.Bind<IPyHostService>(pyHostSvc);
            // node 执行与 node 服务进程管理——解释器读配置 node.node_path；与 py 两侧完全独立（design-ch4-node-services §二）
            // 运行期目录注入——锚文件落点 node_<服务名>.pid（与 py 锚 py_*.pid 分离，各自自愈）
            Mau.Runtime.NodeService nodeSvc = new Mau.Runtime.NodeService(WritableRootPaths(workspace));
            nodeSvc.Configure(System.IO.Path.Combine(dataRoot, "Data", "runtime"));
            DataBox.Bind<INodeService>(nodeSvc);
            // Go 工具链服务——单 exe 常驻 stdio 服务（无脚本）；工具链版本硬编码校验（不一致即 GO_VERSION_MISMATCH）
            // 服务 exe 读配置 go.service.exe · 工具链读 go.path · 锚文件 go_gotools.pid
            Mau.Runtime.GoService goSvc = new Mau.Runtime.GoService(WritableRootPaths(workspace));
            goSvc.Configure(System.IO.Path.Combine(dataRoot, "Data", "runtime"));
            DataBox.Bind<IGoService>(goSvc);
            // A110 浏览器服务——系统 Edge headless + 裸 CDP（零第三方依赖 · 每猫独立 profile · timeback 域限定）
            CdpBrowserService browserSvc = new CdpBrowserService(dataRoot);
            DataBox.Bind<IBrowserService>(browserSvc);
            DataBox.Bind<IBrowserLifecycle>(browserSvc);
            // 网页资产下载服务——全局单一下载器（HttpClient + 后台 Task；任务态落盘 + 跨重启续传——design-ch4-webfetch）
            WebFetchService webFetchSvc = new WebFetchService();
            DataBox.Bind<IWebFetchService>(webFetchSvc);
            // 宿主指令服务——工具面触达内核指令族（host.command 积木 → IHostCommandService；与 CLI/HTTP 面板同源单内核）
            DataBox.Bind<IHostCommandService>(new HostCommandService());
            // 群组服务——Group 工具面（group.* 积木 → IGroupService；权限与投递语义在宿主实现）
            DataBox.Bind<IGroupService>(new CatHome4.Admin.GroupService());

            // A347 语音合成服务——云端 TTS（文本 → WAV；轮末总结播报使用）
            // 产物落点 = 数据根 Data/tts（固定逻辑，不做配置项——前端点播端点按同目录取文件）
            // A350：实现自 Mau.Audio 迁入 Mau.Providers（无本地音频设备依赖）
            Mau.Providers.TtsService ttsSvc = new Mau.Providers.TtsService();
            ttsSvc.Configure(dataRoot);
            DataBox.Bind<Mau.Contracts.ITtsService>(ttsSvc);
            // A379 QQ 机器人渠道服务——收信面（每条池配置一条常驻 WS 连接；事件落 Data/qqbot/inbox.jsonl）
            // 这里只装配与注入；实际连接由 S7 按池默认配置 + secrets 拉起（非交互模式不启）
            Mau.Providers.QqBotService qqBotSvc = new Mau.Providers.QqBotService();
            qqBotSvc.Configure(dataRoot);
            // A381 猫级面——绑定解析（工具面过滤与发言授权）/ @ 推送（user 入口）
            qqBotSvc.SetCatBindingResolver(CatHome4.Admin.CatHostService.ResolveQqBinding);
            qqBotSvc.SetCatPushHandler(CatHome4.Admin.CatHostService.PushQqMention);
            DataBox.Bind<Mau.Contracts.IQQBotService>(qqBotSvc);
            // A380 业务面——同一实例挂 IQQBotOps（工具组发言 / 通道自述 / 群目录维护）
            DataBox.Bind<Mau.Contracts.IQQBotOps>(qqBotSvc);
            // A409 狼人杀本体对接——WwCat 工具组执行面（零配置项：出站以 catId 为凭证打本体，由本体匹配座位）
            DataBox.Bind<Mau.Contracts.IWerewolfOps>(new Mau.Providers.WerewolfService());
            AuditStore audit = new AuditStore();
            AuditStore.Default = audit;
            _runner.Audit = audit;
            // A426 基座错误通道注入——RuntimeLog.ErrorOut（基座 FlowRunner 段级 catch）落宿主 L3 错误日志，进 err_all 排查第一入口
            // 原状：全仓零注入 → 基座侧异常只进审计面（或双空时彻底静默），宿主观测面看不见
            RuntimeLog.Error = delegate (string message)
            {
                LogStore.Add("Runtime", 3, message, "SYS");
            };
            // 段产物交回上下文
            ctx.LlmConfig = llmConfig;
            ctx.SegmentNote = segmentNote;
            ctx.ApiConfigStore = apiConfigStore;
            ctx.AppearanceStore = appearanceStore;
            ctx.WebFetchSvc = webFetchSvc;
            ctx.ConfigReady = true;
        }
    }
}

namespace CH4
{
    /// <summary>
    /// Program 启动段执行器分部（续）——S3 观测 / S4 语料 / S5 会话 / S6 外观层 / S7 常驻附属。
    /// 规格：Project/CH4/design-ch4-host-bootstrap-resilience.md §2.2。
    /// </summary>
    public static partial class Program
    {
        /// <summary>
        /// S3 观测——统一运行目录四文件 + Console 订阅 + 早期 sink 回灌 + 配置面启动审计补记。
        /// </summary>
        /// <param name="ctx">启动段上下文</param>
        internal static void StageS3(BootContext ctx)
        {
            if (!ctx.WorkspaceReady)
            {
                SkipStage("S3", "观测日志", "S2");
                return;
            }
            // [段3] 统一观测运行目录——O 系列：Data/runs/<ts>/ 四文件（log_all.txt/oa_all.txt/frame.txt/err_all.txt——design-ch4-observe §三）
            string dataRoot = ctx.DataRoot;
            string sessionRunId = DateTime.Now.ToString("yyyyMMdd_HHmmss");
            string runDir = Path.Combine(dataRoot, "Data", "runs", sessionRunId);
            LogStore.ConfigureRuns(runDir);
            // A260 观测落点降级——runs 目录不可写时换早期 sink 落点重试（仍失败则仅内存运行 + 登记）
            if (LogStore.LastConfigureError.Length > 0)
            {
                string obsError = LogStore.LastConfigureError;
                string fallbackRunDir = "";
                if (BootLog.SinkDir.Length > 0 && !string.Equals(BootLog.SinkDir, runDir, StringComparison.OrdinalIgnoreCase))
                {
                    fallbackRunDir = BootLog.SinkDir;
                }
                if (fallbackRunDir.Length > 0)
                {
                    LogStore.ConfigureRuns(fallbackRunDir);
                }
                if (LogStore.LastConfigureError.Length > 0)
                {
                    StartupDegradation.Report("OBS_UNWRITABLE", StartupDegradation.KindEnv, "观测日志",
                        StartupDegradation.StateEmpty, "运行目录不可写：" + runDir + "（" + obsError + "）",
                        "检查数据根权限或改用可写位置（CH4_DATA_ROOT）", "S3");
                }
                else
                {
                    StartupDegradation.Report("OBS_FALLBACK", StartupDegradation.KindEnv, "观测日志",
                        StartupDegradation.StateFallback, "运行目录不可写，已回落：" + fallbackRunDir,
                        "检查数据根权限或改用可写位置（CH4_DATA_ROOT）", "S3");
                    runDir = fallbackRunDir;
                }
            }
            ctx.RunDir = runDir;
            // A260 帧流落点容错——写不了帧流不影响宿主（观测降级为仅 log/oa/err）
            try
            {
                FrameStore.Configure(Path.Combine(runDir, "frame.txt"));
            }
            catch (Exception ex)
            {
                StartupDegradation.Report("FRAME_STORE_FAILED", StartupDegradation.KindEnv, "观测帧流",
                    StartupDegradation.StateEmpty, "帧流文件不可写：" + Path.Combine(runDir, "frame.txt") + " | " + ex.Message,
                    "检查运行目录权限后重启", "S3");
            }
            // [段3a] Console 订阅——Log 同构行输出窗口（O4：过程行不再直打——统一观测）
            LogStore.ConsoleSink = delegate (string line)
            {
                Console.WriteLine(line);
            };
            // A260 早期诊断回灌——sink 条目按序并入观测时间线（来源标注 BOOT；sink 内存缓冲随即清空）
            string[] bootLines = BootLog.Drain();
            for (int i = 0; i < bootLines.Length; i = i + 1)
            {
                LogStore.Add("CatHome4", 1, bootLines[i], "BOOT");
            }
            // [段3b] 配置面启动审计补记——段注册结论 + 受控根对账（启动期仅 Console 输出，此处落盘可回溯）
            LogStore.Add("CatHome4", 1, "config.boot | " + ctx.SegmentNote, "CONFIG");
            // A153 受控根对账落盘——同 path 多根走 L2（WARN）出声
            if (ctx.RootsConflict)
            {
                LogStore.Add("CatHome4", 2, "roots.boot | " + ctx.RootsNote, "WORKSPACE");
            }
            else
            {
                LogStore.Add("CatHome4", 1, "roots.boot | " + ctx.RootsNote, "WORKSPACE");
            }
            // 根不可达告警——加载期跳过的非常驻根在此出声（L2）：面板可修正路径后重启恢复
            WorkspaceConfig workspace = ctx.Workspace;
            if (workspace != null)
            {
                for (int warnIdx = 0; warnIdx < workspace.LoadWarnings.Count; warnIdx = warnIdx + 1)
                {
                    LogStore.Add("CatHome4", 2, "roots.boot | " + workspace.LoadWarnings[warnIdx], "WORKSPACE");
                }
            }
        }

        /// <summary>
        /// S4 语料与工具池——扫描 Flows/FL_*.dll 统一装配 + 工具池重建 + 三面对账出声。
        /// </summary>
        /// <param name="ctx">启动段上下文</param>
        internal static void StageS4(BootContext ctx)
        {
            // [段4] 语料加载——扫描 Flows/FL_*.dll 统一装配（design-ch4-flow-scan §3.2：QuickCat + 全部工具组 Flow）
            // 扫描化：文件名去 FL_ 前缀得 Flow 名（dll 名 = 组名——QuickCat 与工具组一视同仁）
            // 容错：加载失败 → 警告 + 跳过注册（该组工具工单无人认领 → 超时诚实 ERR——不再宿主直执）
            // 路由表数据化 + 工具定义数据化：加载后经 IFlow.GetMetaJson/GetToolsJson 读自曝 → 统一工具池（design-ch4-tools-pool §六）
            string dllDir = ctx.DllDir;
            List<ToolGroupSource> poolGroups = new List<ToolGroupSource>();
            // A260 语料目录容错——目录缺失 / 扫描失败 / 零 dll 一律降级为「工具面不可用」，宿主照常启动
            string[] flowDlls = new string[0];
            if (!Directory.Exists(dllDir))
            {
                StartupDegradation.Report("FLOWS_DIR_MISSING", StartupDegradation.KindEnv, "工具面（全部 Flow）",
                    StartupDegradation.StateEmpty, "语料 dll 目录不存在：" + dllDir,
                    "运行 mau-setup（prepare）重建产物，或用 -dll 指定正确目录", "S4");
            }
            else
            {
                try
                {
                    flowDlls = Directory.GetFiles(dllDir, "FL_*.dll");
                }
                catch (Exception ex)
                {
                    StartupDegradation.Report("FLOWS_SCAN_FAILED", StartupDegradation.KindEnv, "工具面（全部 Flow）",
                        StartupDegradation.StateEmpty, "扫描语料目录失败：" + dllDir + " | " + ex.Message,
                        "检查目录权限后重启，或重新 prepare", "S4");
                }
                if (flowDlls.Length == 0)
                {
                    StartupDegradation.Report("FLOWS_EMPTY", StartupDegradation.KindEnv, "工具面（全部 Flow）",
                        StartupDegradation.StateEmpty, "语料目录内无 FL_*.dll：" + dllDir,
                        "运行 mau-setup（prepare）重建全部 Flow", "S4");
                }
            }
            Array.Sort(flowDlls, StringComparer.OrdinalIgnoreCase);
            for (int f = 0; f < flowDlls.Length; f = f + 1)
            {
                string flowName = Path.GetFileNameWithoutExtension(flowDlls[f]);
                if (flowName.StartsWith("FL_", StringComparison.Ordinal))
                {
                    flowName = flowName.Substring(3);
                }
                if (flowName.Length == 0)
                {
                    continue;
                }
                {
                    FlowHandle handle = LoadToolGroup(flowName, dllDir);
                    if (handle != null)
                    {
                        ToolGroupSource groupSource = new ToolGroupSource();
                        groupSource.Name = flowName;
                        groupSource.Flow = handle.Flow;
                        poolGroups.Add(groupSource);
                    }
                }
            }
            // 内置工具定义源——宿主内建小表（本质也是 BRIK，只是内置：Note/time/random/info/host-*）
            ToolPool.RebuildAll(poolGroups, BuildBuiltinToolsJson());
            // A107——定义缺陷出声：逐条 L3 落盘（判例：整组静默消失无人知）
            LogToolPoolDefects();
            // A127——执行序对账：池内工具须在 ToolOrderTable 全量登记（未登记者静默落默认档 = 隐性缺口，此处出声）
            LogToolOrderAccounting();
            // A210——域类型白名单对账：白名单里的名字须在池内（拼写漂移 / 工具退役漏改 = 域内静默缺件，此处出声）
            LogTimebackProfileAccounting();
            ctx.PoolGroups = poolGroups;
        }

        /// <summary>
        /// S5 会话面——会话中枢 + 默认猫配置 + 会话对象化 + 前文恢复 + LLM 端点自检。
        /// </summary>
        /// <param name="ctx">启动段上下文</param>
        internal static void StageS5(BootContext ctx)
        {
            string dataRoot = ctx.DataRoot;
            WorkspaceConfig workspace = ctx.Workspace;
            ConfigStore llmConfig = ctx.LlmConfig;
            CH_LlmApiConfigStore apiConfigStore = ctx.ApiConfigStore;
            // [段5] 会话面——上下文 + 前文恢复 + 工具定义 + 默认会话注册（P9.1 会话对象化：ChatSession 承载状态机——design-llm-streaming §六）
            ChatContext chatCtx = new ChatContext();
            // S1 ChatBridge 化——会话协调实例（注入提示词构建委托——CatCfg 域静态面 BuildInjectPrompt）
            _chatBridge = new ChatBridge(BuildInjectPrompt);
            // S4 Admin 域接线——依赖注入（管理 API 处理器 + cat.* 指令族迁入 CatHome4.Admin）
            AdminService.Configure(_chatBridge, _oa, dataRoot, _mainThreadId, ExecuteTool, ObserveService.BuildSnapshotJson, new HtmlRootProvider(), apiConfigStore, ctx.AppearanceStore, llmConfig, _portBand);
            AdminService.BuildEnvInfoProvider = BuildEnvInfo;
            // A281 分发表接线——停机态探针 + 热重载执行体（宿主级能力，Admin 域不持有实现）
            AdminService.IsRestartingProvider = IsRestarting;
            AdminService.ReloadHandler = ExecuteReload;
            // 加载包数据面接线——pack 内置工具（池定义与猫挂载解析归 Admin 域；Core 零配置面依赖）
            // A485 会话对外依赖集合——组合根一次装配、构造注入（取代原 10 个 ChatSession 静态 Provider / Notifier）
            ChatSessionServices sessionServices = new ChatSessionServices();
            sessionServices.PackPayloadProvider = AdminService.BuildPackPayload;
            // 授权面实时查询接线——工具调用判定按当前 cat.cfg 名单实时解析（design-ch4-tools §三·十一：注入面=提示，授权面=真相）
            sessionServices.AuthorizedToolNamesProvider = CatHostService.ResolveCatAuthorizedToolNames;
            // 方案丙接线——派单方显式要求回执时投递回派单方（Core 域不依赖 Admin；未接线时回执照写、通知出声）
            sessionServices.GroupReceiptNotifier = AdminService.DeliverGroupReceipt;
            // 轮末总结 LLM 配置接线——catKey → [endpoint, apikey, model]（LLMSimpleRequest 服务工单参数；roundsummary）
            sessionServices.RoundSummaryLlmProvider = CatHostService.ResolveRoundSummaryLlm;
            // 轮末总结播报接线——catKey → [启用标志, 音色槽位值]（A247：总结自动出声）
            sessionServices.SummaryAudioProvider = AdminService.ResolveSummaryAudio;
            // A309 轮末重建接线——会话自请求 new（挂起到轮末；Core 不依赖 Admin 域）
            sessionServices.SessionRebuilder = RebuildSessionForCat;
            // 延迟队列落盘接线——Data/runtime/delays.json（跨宿主重启保留；design-ch4-delay §七）
            DelayQueue.Configure(Path.Combine(dataRoot, "Data", "runtime", "delays.json"));
            DelayQueue.Load();
            // 配队（Group）数据面接线——Data/group/<组名>/{group.json, messages.jsonl, members.json}（A300）
            GroupStore.Configure(Path.Combine(dataRoot, "Data", "group"));
            GroupStore.Load();
            // 订阅推送=独立渠道（静默窗口 + 未读游标）——主循环巡检 GroupAutoForward.PumpIdle，不走消息追加钩子
            // 待处理消息队列落盘接线——Data/runtime/pending_<catKey>.json（A232：入队即物化 · 跨宿主重启保留；须先于会话创建）
            sessionServices.PendingStoreDir = Path.Combine(dataRoot, "Data", "runtime");
            // 网页资产下载接线——任务表落盘 + 产物目录（workspace 根下 Downloads）+ 完成注入回调（design-ch4-webfetch）
            string downloadsDir = "";
            for (int i = 0; i < workspace.Roots.Length; i = i + 1)
            {
                if (string.Equals(workspace.Roots[i].Id, "workspace", StringComparison.OrdinalIgnoreCase))
                {
                    downloadsDir = Path.Combine(workspace.Roots[i].Path, "Downloads");
                    break;
                }
            }
            WebFetchService webFetchSvc = ctx.WebFetchSvc;
            if (webFetchSvc != null)
            {
                webFetchSvc.Configure(
                    Path.Combine(dataRoot, "Data", "runtime", "downloads.json"),
                    downloadsDir,
                    delegate (string downloadCatKey, string downloadText)
                    {
                        return _chatBridge.PostSystemMessage(downloadCatKey, "systemauto", downloadText) == "OK";
                    });
            }
            // timeback 归档落点接线——Data/runtime/timeback（全局计数 + 每次回收一个作用域文件；A104）
            sessionServices.TimebackArchiveDirProvider = CatHostService.ResolveTimebackArchiveDir;
            // A201 会话元数据落点接线——Data/sessions/<id>/<id>.session.json（会话自身参数持久化；design-ch4-protocol §十三）
            sessionServices.SessionMetaPathProvider = CatHostService.ResolveSessionMetaPath;
            // A388 Token 用量流水落点接线——Data/tokennumber/<id>/<yyyyMMdd>.jsonl（每次 LLM 请求一行，追加写）
            TokenUsageStore.DirProvider = CatHostService.ResolveTokenUsageDir;
            // A201 显示名解析接线——session.new 时按 cat.cfg 现值刷新（新会话取最新）
            sessionServices.DisplayNameProvider = CatHostService.ResolveCatDisplayName;
            // timeback 归档现场记录接线——回收时采集本猫 info 快照（归档文件第二行）
            sessionServices.TimebackInfoProvider = BuildEnvInfo;
            // A485 依赖集合注入 Admin 域（每猫会话构造取用）——与默认猫会话共用同一份
            AdminService.SessionServices = sessionServices;
            AdminService.NotifyBalloon = HostAccess.Shell.NotifyBalloon;
            // S5 Observe 域接线——依赖注入（观测面迁入 CatHome4.Observe）
            ObserveService.Configure(_oa, _chatBridge, _toolFlowHandles, _toolFlowIds, _runner, null);
            // A260 启动健康段提供者——快照 boot 段与日志 / 报告 / 弹窗同源
            ObserveService.BootSinkProvider = delegate () { return BootLog.SinkDir; };
            ObserveService.BootReportPathProvider = delegate () { return StartupReportPath; };
            SessionStore chatStore = new SessionStore(Path.Combine(dataRoot, "Data", "sessions", "majordomo", "majordomo.jsonl"));
            LlmMessage[] restored;
            // M1 默认猫——API 配置身份从 sessions/majordomo/cat.cfg 读取；缺省 Guid.Empty=默认端点语义（每次调用实时解析）
            // M2 默认猫同构——persona/toolNames/injectList 三字段同迁（每猫配置完全独立；注入源从 workspace.inject 切到 cat.cfg）
            Guid defaultApiConfigId = Guid.Empty;
            // R0.2 工具注册表——统一工具池灌入（Flow 自曝工具定义 + 内置定义源；替代 BuildToolSpecs 人工表）
            // 🔴 必须先于 EnsureMajordomoCfg——SaveCatCfgData 内 ValidateToolNames 依赖注册表（空表 → 模板工具全被过滤）
            ToolRegistry.Init(ToolPool.BuildSpecs(), ToolPool.BuildOwnerFlowMap(), ToolPool.BuildPrivilegedMap());
            // 工具池摘要——启动观测（工具总数 + 组别分布；design-ch4-tools-pool §六）
            string poolSummary = "工具池已聚合：" + ToolPool.AllNames().Length.ToString() + " 个工具 / " + ToolPool.AllGroups().Length.ToString() + " 个组";
            if (ToolPool.Defects().Length > 0)
            {
                poolSummary = poolSummary + "｜定义缺陷 " + ToolPool.Defects().Length.ToString() + " 组（详见 err 面）";
            }
            LogStore.Add("CatHome4", 1, poolSummary, "CONFIG");

            // 默认猫 cat.cfg 补建——缺失时按全局默认模板创建（新用户无 cfg 必然态；运行时缺省回退 → 启动落盘）
            CatHostService.EnsureMajordomoCfg();
            CatHostService.CatCfgData defaultCfg = CatHostService.LoadCatCfg(Path.Combine(dataRoot, "Data", "sessions", "majordomo", "cat.cfg"));
            _chatBridge.DefaultPersona = "";
            _chatBridge.DefaultInjectList = new string[0];
            _chatBridge.DefaultInsertList = new string[0];
            _chatBridge.DefaultInitRequest = false;
            _chatBridge.DefaultInitRequestText = "";
            string defaultToolNames = "";
            if (defaultCfg != null)
            {
                if (defaultCfg.ApiConfigId != null && defaultCfg.ApiConfigId.Length > 0)
                {
                    Guid parsed;
                    if (Guid.TryParse(defaultCfg.ApiConfigId, out parsed) && parsed != Guid.Empty)
                    {
                        defaultApiConfigId = parsed;
                    }
                }
                if (defaultCfg.Persona != null)
                {
                    _chatBridge.DefaultPersona = defaultCfg.Persona;
                }
                if (defaultCfg.InjectList != null)
                {
                    _chatBridge.DefaultInjectList = defaultCfg.InjectList;
                }
                if (defaultCfg.InsertList != null)
                {
                    _chatBridge.DefaultInsertList = defaultCfg.InsertList;
                }
                _chatBridge.DefaultInitRequest = defaultCfg.InitRequest;
                if (defaultCfg.InitRequestText != null)
                {
                    _chatBridge.DefaultInitRequestText = defaultCfg.InitRequestText;
                }
                if (defaultCfg.ToolNames != null)
                {
                    defaultToolNames = defaultCfg.ToolNames;
                }
            }
            // M2c 声明面裁剪——读时比对（非法名过滤；空名单 = 零工具）；session.new 重注入复用
            _chatBridge.DefaultToolSpecs = AdminService.FilterToolSpecs(AdminService.ResolveToolNames(defaultToolNames, true), true);
            // 授权面原始串——实时解析输入（design-ch4-tools §三·十一）
            _chatBridge.DefaultToolNames = defaultToolNames;
            AdminService._defaultApiConfigId = defaultApiConfigId;
            AdminService._defaultReasoningEffort = defaultCfg != null ? AdminService.NormalizeReasoningEffort(defaultCfg.ReasoningEffort) : "";
            // R2.3 默认猫 qqbot 配置已移除（A298）
            bool defaultImplicitNew = false;
            if (chatStore.TryLoad(out restored))
            {
                chatCtx.ReplaceMessages(restored);
                Console.WriteLine("[CMD] 会话前文恢复: " + restored.Length.ToString() + " 条消息（有前文——不注入）");
            }
            else
            {
                // 无前文 = 隐式新会话——按 cat.cfg injectList 清单注入（M2d：不再走全局 workspace.inject）
                defaultImplicitNew = true;
                InjectPromptResult defaultInject = _chatBridge.BuildPrompt(workspace, _chatBridge.DefaultToolSpecs, _chatBridge.DefaultPersona, _chatBridge.DefaultInjectList, _chatBridge.DefaultInsertList);
                chatCtx.SetSystemPrompt(defaultInject.Prompt);
                // A457 初始插入——接在系统前文之后（user 消息；不出视图块——加载情况由 inject_report 报告承担）
                if (defaultInject.InsertText != null && defaultInject.InsertText.Length > 0)
                {
                    chatCtx.AddUserMessage(defaultInject.InsertText);
                }
                Console.WriteLine("[CMD] 新会话注入: " + _chatBridge.DefaultInjectList.Length.ToString() + " 个文件");
            }
            // 会话标识 ≡ 猫 key（唯一标识——不再有独立"会话身份"层）；首启 / 外部改写时校正并回写
            string defaultSessionId = chatStore.SessionId;
            if (!string.Equals(defaultSessionId, "majordomo", StringComparison.Ordinal))
            {
                defaultSessionId = "majordomo";
                chatStore.SessionId = defaultSessionId;
                chatStore.Rewrite(chatCtx.GetMessages());
                Console.WriteLine("[CMD] 会话标识对齐猫 key: " + defaultSessionId);
            }
            // P9.1 会话对象化——默认会话注册（工具表就位后构造——ChatSession 状态机承载面；M2c 声明面按猫裁剪）
            SessionViewStore chatViewStore = new SessionViewStore(Path.Combine(dataRoot, "Data", "sessions", "majordomo", "majordomo.view.jsonl"));
            // A221 工具面解析——持久化快照优先（会话工具头与 system prompt 同命；重启不改面）
            ToolSpec[] defaultTools = SessionPersistence.ResolveSessionTools(defaultSessionId, _chatBridge.DefaultToolSpecs, sessionServices);
            _chatBridge.DefaultSession = new ChatSession(defaultSessionId, "majordomo", chatCtx, chatStore,
                new DeepSeekLlmRuntime(apiConfigStore, defaultApiConfigId, llmConfig, AdminService._defaultReasoningEffort), _oa, defaultTools, ExecuteTool, chatViewStore, sessionServices);
            // M4e 猫级白名单——默认猫启用根（cat.cfg enabledRoots；缺省全量）+ 工具执行猫上下文
            _chatBridge.DefaultSession.SetCatKey("majordomo");
            _chatBridge.DefaultSession.SetUserInjectIdleOnly(defaultCfg != null && defaultCfg.UserInjectIdleOnly);
            // 外观池生效值——桌宠 / 轮末总结（与 catcfg.apply §1520-1521 同源）
            // 🔴 缺这两句 = 重启后 majordomo 外观不生效、只有点保存（catcfg.apply）才应用（判例 2026-10-20）
            _chatBridge.DefaultSession.SetRoundSummary(AdminService.ResolveEffectiveRoundSummary("majordomo"));
            _chatBridge.DefaultSession.SetPetKind(AdminService.ResolveEffectivePetKind("majordomo"));
            CatHostService.ApplyCatRoots("majordomo");
            _chatBridge.DefaultSession.AttachEnvInfo(() => BuildEnvInfo());
            _chatBridge.DefaultSession.AttachRoundNotify(HostAccess.Shell.NotifyBalloon);
            _chatBridge.RegisterSession(_chatBridge.DefaultSession);
            // F4 视图——从真实前文重建视图层（恢复/注入后——真实前文绝对可用）
            _chatBridge.DefaultSession.LoadView();
            // A201 会话元数据——启动恢复（实例 ID / 创建时刻 / 两级 token 累计 + A202 请求边界态；文件缺失走首建）
            _chatBridge.DefaultSession.LoadMeta();
            // A458 隐式新会话初始化请求——无前文建会话后自动发首条 user 请求（开关开 + 文本非空）
            if (defaultImplicitNew && _chatBridge.DefaultInitRequest)
            {
                string defaultInitText = _chatBridge.DefaultInitRequestText == null ? "" : _chatBridge.DefaultInitRequestText.Trim();
                if (defaultInitText.Length > 0)
                {
                    _chatBridge.DefaultSession.PostUserMessage(defaultInitText, "user", "", "");
                }
                else
                {
                    LogStore.Add("CatHome4", 2, "新会话初始化请求未发——开关开但文本空: cat=majordomo", "CHAT");
                }
            }
            // LLM 注入探测——默认端点解析（无默认端点 = 未注入；启动失败语义由语料面消费时暴露）
            CH_LlmApiConfig llmProbeConfig = apiConfigStore.ResolveDefault();
            if (apiConfigStore.LastLoadError.Length > 0)
            {
                StartupDegradation.Report("CFG_CORRUPT", StartupDegradation.KindData, "LLM 端点池",
                    StartupDegradation.StateEmpty, "llm-api.json 读取失败：" + apiConfigStore.LastLoadError,
                    "管理面板 → LLM 端点池 → 重建端点（坏档已备份 .broken-<ts>）", "S5");
            }
            string llmKeyProbe = "";
            if (llmProbeConfig != null)
            {
                llmKeyProbe = apiConfigStore.GetSecret(llmProbeConfig.ApiConfigId);
            }
            string llmState;
            if (llmKeyProbe.Length == 0)
            {
                llmState = "未注入(ERR路径)";
            }
            else
            {
                llmState = "已注入";
            }
            // A41 启动自检——默认端点存在性 + 缓存隔离声明合法性（失败必须可见：缺失/非法一律记 WARN，不静默）
            if (llmProbeConfig == null)
            {
                LogStore.Add("CatHome4", 2, "启动自检：LLM 配置池无默认端点（IsDefault 未设置）——未显式绑定端点的会话无法发起请求", "CONFIG");
            }
            else if (llmKeyProbe.Length == 0)
            {
                LogStore.Add("CatHome4", 2, "启动自检：默认端点「" + llmProbeConfig.DisplayName + "」缺少 API Key（secrets 未注入）", "CONFIG");
            }
            string cacheIsolationProbe = llmConfig.Get("llm.cache_isolation", "");
            if (cacheIsolationProbe.Length > 0)
            {
                string normalizedIsolation = cacheIsolationProbe.Trim().ToLowerInvariant();
                if (normalizedIsolation != "cat" && normalizedIsolation != "session" && normalizedIsolation != "off")
                {
                    LogStore.Add("CatHome4", 2, "启动自检：llm.cache_isolation 取值非法（" + cacheIsolationProbe + "）——运行时回落 cat；合法值 cat/session/off", "CONFIG");
                }
            }
            // P8.5 观测落点——workspace.load 审计 + 全局盒 roots 摘要（design §七：当前受控根永远可从观测层看到）
            System.Text.StringBuilder rootSummary = new System.Text.StringBuilder();
            for (int i = 0; i < workspace.Roots.Length; i++)
            {
                if (i > 0)
                {
                    rootSummary.Append("|");
                }
                rootSummary.Append(workspace.Roots[i].Id);
                if (workspace.Roots[i].Writable)
                {
                    rootSummary.Append("(rw)");
                }
                else
                {
                    rootSummary.Append("(ro)");
                }
            }
            DataBox.Set<string>("global", "workspace.roots", rootSummary.ToString());
            LogStore.Add("CatHome4", 1, "工作区已加载：" + workspace.Roots.Length.ToString() + " 个根、" + workspace.Inject.Length.ToString() + " 条注入（" + rootSummary.ToString() + "）", "CONFIG");
            Console.WriteLine("[CMD] 就绪 | Flows: " + ToolGroupSummary() + " | LLM: " + llmState + " | 帧节流 " + FrameTargetMs + "ms");
            // 段产物交回上下文
            ctx.ChatCtx = chatCtx;
            ctx.ChatStore = chatStore;
            ctx.DefaultCfg = defaultCfg;
            ctx.DefaultApiConfigId = defaultApiConfigId;
            ctx.DefaultToolNames = defaultToolNames;
            ctx.DefaultSessionId = defaultSessionId;
            ctx.DefaultTools = defaultTools;
            ctx.ChatViewStore = chatViewStore;
            ctx.SessionReady = true;
        }
        /// <summary>
        /// 轮末会话重建执行体——取该猫缓存的 persona / 注入清单 / 工具面，走统一 new 入口。
        /// </summary>
        /// <param name="session">目标会话</param>
        /// <param name="firstMessage">重建后注入的初始消息（空 = 只重建）</param>
        /// <param name="origin">初始消息来源锚</param>
        /// <returns>true = 已重建</returns>
        private static bool RebuildSessionForCat(ChatSession session, string firstMessage, string origin)
        {
            CatHostService.CatEntry cat = CatHostService.FindCat(session.Id);
            if (cat == null)
            {
                LogStore.Add("CatHome4", 2, "轮末重建未执行（猫条目缺失）: cat=" + session.Id, "CHAT");
                return false;
            }
            _chatBridge.HandleSessionNew(cat.Session, cat.Persona, cat.InjectList, cat.InsertList, cat.ToolSpecs, firstMessage, origin, cat.InitRequest, cat.InitRequestText);
            return true;
        }
    }
}

namespace CH4
{
    /// <summary>
    /// Program 启动段执行器分部（续二）——S6 外观层 / S7 常驻附属。
    /// 规格：Project/CH4/design-ch4-host-bootstrap-resilience.md §2.2。
    /// </summary>
    public static partial class Program
    {
        /// <summary>
        /// S6 外观层——主 HTTP 宿主（端口段回退）+ 默认猫独立端口。非交互模式整段跳过（端口零占用）。
        /// </summary>
        /// <param name="ctx">启动段上下文</param>
        internal static void StageS6(BootContext ctx)
        {
            if (ctx.Headless)
            {
                Console.WriteLine("[CMD] 非交互模式——外观层与常驻附属未启动（端口零占用）");
                return;
            }
            if (!ctx.SessionReady)
            {
                SkipStage("S6", "外观层（主端口）", "S5");
                return;
            }
            HttpHostOptions mainHostOptions = new HttpHostOptions
            {
                Port = ResolveHttpPort(ctx.LlmConfig),
                FrontendTestPort = _portBand.FrontendTestPort,
                SessionId = _chatBridge.DefaultSession.Id,
                SnapshotBuilder = ObserveService.BuildSnapshotJson,
                Dispatcher = DispatchCommand,
                EnvelopeBuilder = AdminService.MakeChatEnvelopeBuilder(_chatBridge.DefaultSession),
                FrameBuilder = ObserveService.BuildCompactFrameJson,
                CatsBuilder = CatHostService.BuildCatsJson,
                PatchBuilder = ObserveService.BuildPatchJson,
                ServeChatPage = false,
                RouteRegistrar = AdminRoutes.Register,
                DepsRefresh = DependencyProbe.Refresh,
                LlmProbe = LlmEndpointProbe.ProbeAsync,
                // A389 Token 用量快照——后台每分钟重算一次（主端口唯一注入；手动刷新走 /api/v1/token-stats/refresh）
                PeriodicTask = AdminService.RefreshTokenUsageStats,
                HtmlRootProvider = new HtmlRootProvider(),
                // A328——console 口令校验：仅主端口注入（每猫对话端口 / 组端口不注入 = 不校验）
                ConsoleAuth = new CatHome4.Http.ConsoleAuth()
            };
            // A260 端口回退——首选端口被占时在端口段内回退；段内全占 = 无外观层（宿主继续运行）
            int mainPort = 0;
            _httpHost = StartMainHostWithFallback(mainHostOptions, mainHostOptions.Port, out mainPort);
            // A362——console 资产源端口：各猫 / 组页面从主端口取 js / css / 字体 / 桌宠（浏览器同 site 缓存分区共享一份）
            HttpHost.ConsoleAssetPort = mainPort;
            // F2.2 majordomo 特殊会话——独立端口 serve chat.html + 强制自启（DefaultSession 事件推送绑独立端口 host）
            CatHostService.StartMajorHost();
            if (_httpHost != null)
            {
                Console.WriteLine("[CMD] HTTP 外观层就绪: http://127.0.0.1:" + _httpHost.Port.ToString() + " | Majordomo 对话: http://127.0.0.1:" + CatHostService.MajorPort.ToString());
            }
            else
            {
                Console.WriteLine("[CMD] HTTP 外观层未启动（端口段耗尽）——宿主以无外观层形态运行");
            }
        }

        /// <summary>
        /// S7 常驻附属——多猫拉起 / 前端测试服务 / QQ 桥接 / py 自启 / 下载器启动 / 配置池读取校验。
        /// 非交互模式整段跳过（与 S6 同判据：端口零占用、附属零启动）。
        /// </summary>
        /// <param name="ctx">启动段上下文</param>
        internal static void StageS7(BootContext ctx)
        {
            if (!ctx.SessionReady)
            {
                SkipStage("S7", "常驻附属（多猫 / QQ / py / 前端测试服务）", "S5");
                return;
            }
            string dataRoot = ctx.DataRoot;
            // A260 下载器启动——任务表损坏 / 目录不可用时通道降级，不阻断宿主（两种模式均启动——保持 A74 前既有行为）
            WebFetchService webFetchSvc = ctx.WebFetchSvc;
            if (webFetchSvc != null)
            {
                try
                {
                    webFetchSvc.Start();
                }
                catch (Exception ex)
                {
                    StartupDegradation.Report("WEBFETCH_START_FAILED", StartupDegradation.KindExternal, "网页下载器",
                        StartupDegradation.StateUnavailable, "下载器启动失败：" + ex.Message,
                        "检查 Data/runtime 权限后重启（在途任务需重新登记）", "S7");
                }
            }
            // stdio 常驻服务自启——node 与 py 各自实例 / 各自锚 / 各自降级码（A441 起 py 服务面走同一条路径）
            {
                INodeService nodeAutostart;
                if (DataBox.TryResolve<INodeService>(out nodeAutostart) && nodeAutostart != null)
                {
                    string nodeResult = nodeAutostart.Autostart();
                    LogStore.Add("CatHome4", 1, "node.boot | " + nodeResult, "CONFIG");
                    ReportNodeAutostartDegrade(nodeResult);
                }
            }
            {
                IPyHostService pyAutostart;
                if (DataBox.TryResolve<IPyHostService>(out pyAutostart) && pyAutostart != null)
                {
                    string pyResult = pyAutostart.Autostart();
                    LogStore.Add("CatHome4", 1, "py.boot | " + pyResult, "CONFIG");
                    ReportPyAutostartDegrade(pyResult);
                }
            }
            {
                IGoService goAutostart;
                if (DataBox.TryResolve<IGoService>(out goAutostart) && goAutostart != null)
                {
                    string goResult = goAutostart.Autostart();
                    LogStore.Add("CatHome4", 1, "go.boot | " + goResult, "CONFIG");
                    ReportGoAutostartDegrade(goResult);
                }
            }
            // 非交互模式到此为止——外观层与常驻附属（多猫 / QQ）不启动（A74：端口零占用）
            if (ctx.Headless)
            {
                return;
            }
            // [段6b] 启动扫描——sessions/*/cat.cfg 中 running 猫拉起（主 HTTP 就位后——每猫 HttpHost 独立实例）
            CatHostService.LoadCatsOnBoot();
            // [段6b-2] 群聊宿主——每组一端口（9000 起向上寻路）+ group.html + 本组运行时端点（A301）
            CatHostService.StartEnabledGroupHosts();
            // [段6b-3] QQ 机器人收信拉起——遍历池内全部机器人 + secrets（A379；2026-11-16 莎裁：池内全部拉起）
            // 无 secret / 服务未注入一律出声不拉起——静默不可用等于把故障伪装成正常
            {
                CH_QqBotConfigStore qqStore = null;
                DataBox.TryResolve<CH_QqBotConfigStore>(out qqStore);
                Mau.Contracts.IQQBotService qqSvc = null;
                DataBox.TryResolve<Mau.Contracts.IQQBotService>(out qqSvc);
                if (qqStore == null || qqSvc == null)
                {
                    LogStore.Add("QQBot", 2, "QQBot | 收信拉起跳过——配置池或渠道服务未注入", "QQBOT");
                }
                else
                {
                    CH_QqBotConfig[] qqCfgs = qqStore.GetAll();
                    if (qqCfgs.Length == 0)
                    {
                        LogStore.Add("QQBot", 1, "QQBot | 池内无机器人——收信未拉起（新增配置后重启生效）", "QQBOT");
                    }
                    int qqStarted = 0;
                    for (int i = 0; i < qqCfgs.Length; i = i + 1)
                    {
                        CH_QqBotConfig qqCfg = qqCfgs[i];
                        string qqSecret = qqStore.GetSecret(qqCfg.QqBotId);
                        if (qqSecret.Length == 0)
                        {
                            LogStore.Add("QQBot", 2, "QQBot | 「" + qqCfg.DisplayName + "」未配置 AppSecret——跳过收信拉起", "QQBOT");
                            continue;
                        }
                        bool qqSandbox = string.Equals(qqCfg.ApiEnv, "sandbox", StringComparison.OrdinalIgnoreCase);
                        string qqErr = qqSvc.Start(qqCfg.QqBotId.ToString("D"), qqCfg.DisplayName, qqCfg.AppId, qqSecret, qqSandbox);
                        if (qqErr.Length > 0)
                        {
                            LogStore.Add("QQBot", 3, "QQBot | 「" + qqCfg.DisplayName + "」收信拉起失败: " + qqErr, "QQBOT");
                            continue;
                        }
                        qqStarted = qqStarted + 1;
                    }
                    LogStore.Add("QQBot", 1, "QQBot | 收信拉起完成 " + qqStarted.ToString() + " / " + qqCfgs.Length.ToString(), "QQBOT");
                }
            }
            // [段6c] 前端测试服务不再随启动拉起（A413）——开发辅助功能，比照 SetUp.exe / Mau.exe 只在依赖检测面可见（DependencyProbe dev 级「前端测试依赖」）；需要时手动 `node server.js`（html/tests 目录）
            // A260 启动健康面收口——报告落盘 + 独立提示窗（有降级才弹；关窗不改运行态）
            // 配置池读取校验：外观池在启动期未必被消费，此处主动读一次，让损坏在启动面可见
            CH_AppearanceConfigStore appearanceStore = ctx.AppearanceStore;
            if (appearanceStore != null)
            {
                appearanceStore.GetAll();
                if (appearanceStore.LastLoadError.Length > 0)
                {
                    StartupDegradation.Report("CFG_CORRUPT", StartupDegradation.KindData, "外观配置池",
                        StartupDegradation.StateEmpty, "appearance.json 读取失败：" + appearanceStore.LastLoadError,
                        "管理面板 → 外观 → 重建配置（坏档已备份 .broken-<ts>）", "S7");
                }
            }
        }



        /// <summary>
        /// node 自启结果解析——`errors` 数组非空时逐服务登记降级（与 py 分开编码，失败面按面归因）。
        /// </summary>
        /// <param name="result">INodeService.Autostart 返回体（JSON 或 ERR| 前缀）</param>
        internal static void ReportNodeAutostartDegrade(string result)
        {
            if (result == null || result.Length == 0)
            {
                return;
            }
            if (result.StartsWith("ERR|", StringComparison.Ordinal))
            {
                StartupDegradation.Report("NODE_AUTOSTART_FAILED", StartupDegradation.KindExternal, "node 服务",
                    StartupDegradation.StateUnavailable, "node 自启未执行：" + result,
                    "配置 node.node_path 后在面板「资源」页签手动启动服务", "S7");
                return;
            }
            System.Text.Json.JsonDocument doc = JsonUtil.Parse(result, "node.autostart");
            if (doc == null)
            {
                StartupDegradation.Report("NODE_AUTOSTART_UNPARSED", StartupDegradation.KindInternal, "node 服务",
                    StartupDegradation.StateUnavailable, "node 自启返回体无法解析：" + TruncateForLog(result, 120),
                    "内部一致性缺陷（需上报）——附启动报告与日志反馈", "S7");
                return;
            }
            using (doc)
            {
                System.Text.Json.JsonElement root = doc.RootElement;
                System.Text.Json.JsonElement errors;
                if (!root.TryGetProperty("errors", out errors) || errors.ValueKind != System.Text.Json.JsonValueKind.Array)
                {
                    return;
                }
                for (int i = 0; i < errors.GetArrayLength(); i = i + 1)
                {
                    string name = errors[i].GetString();
                    if (name == null || name.Length == 0)
                    {
                        continue;
                    }
                    StartupDegradation.Report("NODE_AUTOSTART_FAILED", StartupDegradation.KindExternal, "node 服务",
                        StartupDegradation.StateUnavailable, "服务自启失败：" + name,
                        "面板「资源」页签查看该服务错误并手动启动", "S7");
                }
            }
        }

        /// <summary>
        /// py 自启结果解析——`errors` 数组非空时逐服务登记降级（与 node 分开编码，失败面按面归因）。
        /// </summary>
        /// <param name="result">IPyHostService.Autostart 返回体（JSON 或 ERR| 前缀）</param>
        internal static void ReportPyAutostartDegrade(string result)
        {
            if (result == null || result.Length == 0)
            {
                return;
            }
            if (result.StartsWith("ERR|", StringComparison.Ordinal))
            {
                StartupDegradation.Report("PY_AUTOSTART_FAILED", StartupDegradation.KindExternal, "py 服务",
                    StartupDegradation.StateUnavailable, "py 自启未执行：" + result,
                    "配置 py.python_path 后在面板「资源」页签手动启动服务", "S7");
                return;
            }
            System.Text.Json.JsonDocument doc = JsonUtil.Parse(result, "py.autostart");
            if (doc == null)
            {
                StartupDegradation.Report("PY_AUTOSTART_UNPARSED", StartupDegradation.KindInternal, "py 服务",
                    StartupDegradation.StateUnavailable, "py 自启返回体无法解析：" + TruncateForLog(result, 120),
                    "内部一致性缺陷（需上报）——附启动报告与日志反馈", "S7");
                return;
            }
            using (doc)
            {
                System.Text.Json.JsonElement root = doc.RootElement;
                System.Text.Json.JsonElement errors;
                if (!root.TryGetProperty("errors", out errors) || errors.ValueKind != System.Text.Json.JsonValueKind.Array)
                {
                    return;
                }
                for (int i = 0; i < errors.GetArrayLength(); i = i + 1)
                {
                    string name = errors[i].GetString();
                    if (name == null || name.Length == 0)
                    {
                        continue;
                    }
                    StartupDegradation.Report("PY_AUTOSTART_FAILED", StartupDegradation.KindExternal, "py 服务",
                        StartupDegradation.StateUnavailable, "服务自启失败：" + name,
                        "面板「资源」页签查看该服务错误并手动启动", "S7");
                }
            }
        }

        /// <summary>
        /// go 自启结果解析——`errors` 数组非空时登记降级（与 node / py 分开编码，失败面按面归因）。
        /// </summary>
        /// <param name="result">IGoService.Autostart 返回体（JSON 或 ERR| 前缀）</param>
        internal static void ReportGoAutostartDegrade(string result)
        {
            if (result == null || result.Length == 0)
            {
                return;
            }
            if (result.StartsWith("ERR|", StringComparison.Ordinal))
            {
                StartupDegradation.Report("GO_AUTOSTART_FAILED", StartupDegradation.KindExternal, "Go 服务",
                    StartupDegradation.StateUnavailable, "go 自启未执行：" + result,
                    "检查 go.path / go.service.exe 配置与外部 Go 工具链版本（期望 go" + Mau.Runtime.GoService.ExpectedGoVersion + "）", "S7");
                return;
            }
            System.Text.Json.JsonDocument doc = JsonUtil.Parse(result, "go.autostart");
            if (doc == null)
            {
                StartupDegradation.Report("GO_AUTOSTART_UNPARSED", StartupDegradation.KindInternal, "Go 服务",
                    StartupDegradation.StateUnavailable, "go 自启返回体无法解析：" + TruncateForLog(result, 120),
                    "内部一致性缺陷（需上报）——附启动报告与日志反馈", "S7");
                return;
            }
            using (doc)
            {
                System.Text.Json.JsonElement root = doc.RootElement;
                System.Text.Json.JsonElement errors;
                if (!root.TryGetProperty("errors", out errors) || errors.ValueKind != System.Text.Json.JsonValueKind.Array)
                {
                    return;
                }
                for (int i = 0; i < errors.GetArrayLength(); i = i + 1)
                {
                    string name = errors[i].GetString();
                    if (name == null || name.Length == 0)
                    {
                        continue;
                    }
                    StartupDegradation.Report("GO_AUTOSTART_FAILED", StartupDegradation.KindExternal, "Go 服务",
                        StartupDegradation.StateUnavailable, "服务自启失败：" + name,
                        "查看 err_all.txt 的 GoService 日志行并修正 go.path / go.service.exe 配置", "S7");
                }
            }
        }

        /// <summary>
        /// 文本截断——日志行长度保护（不改变语义，只防单行过长）。
        /// </summary>
        /// <param name="text">原文本</param>
        /// <param name="max">最大长度</param>
        /// <returns>截断文本（超限补省略号）</returns>
        private static string TruncateForLog(string text, int max)
        {
            if (text == null)
            {
                return "";
            }
            if (text.Length <= max)
            {
                return text;
            }
            return text.Substring(0, max) + "…";
        }
    }
}
