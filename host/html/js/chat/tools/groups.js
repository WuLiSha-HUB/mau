// ═══════════════════════════════════════════
// chat/tools/groups.js —— 工具组能力表（注入报告「已启用工具」区的中文翻译层）
//
// 定位：把「组名 —— 工具名列表」换成**一句人话**——「这一组全开的话能做什么」。
//   全开   `<组中文名> —— <desc>`
//   非全开 `<组中文名> —— <desc>；缺：<没启用的能力…>（N/M）`
//   desc 一律按**该组全开**的能力写（不按当前启用面裁剪），且写成**连贯通顺的一句话**——
//   不堆顿号清单（「可以打开浏览器读正文和取值，并在需要登录或验证的时候打开窗口供人工登录」）。
//   缺什么由 tools 表算差集得出，不在 desc 里列举。
//
// 真源（改工具必须同步本表）：
//   组 → 全量工具   = `mau:Bricks/TOOLS/BRIK-TOOLS-*_tools.<组>.cs` 里 `{"group":…,"tools":[{"name":…}]}` 整包
//   「内置」11 件    = `mau:CatHome4/Program.Tools.cs::BuildBuiltinToolsJson`
//   运行时组名      = Flow 注册名（`public/src/<组>/` 目录名；本组 `Majordomo` 的积木自曝字段写作 MajordomoCat，以 Flow 名为准）+ 内置组的固定名 `内置`
//   本表只做展示翻译，**不参与授权**——某只猫实际能调什么，以宿主 toolNames 授权面为准
//
// 维护：新增 / 退役工具时同轮改本表；`tests/unit/tool-groups.test.mjs` 对账（desc 非空 · 工具名不跨组重复 · 三态行文案）
// 边界：零 DOM、零状态、零网络——纯数据表；未登记的组由渲染侧回落旧形态并出声，不静默丢
// ═══════════════════════════════════════════

var TOOL_GROUP_DECL = {
    // 内置——宿主内建小表（不是 Flow 自曝），组名固定「内置」
    '内置': {
        name: '会话基础',
        desc: '能报当前时间、给随机数、记下待办并逐条推进，随时自查运行环境和受控根，也能开合上下文域、给自己定时唤醒',
        tools: {
            'Note': '计划追踪',
            'time': '当前时间',
            'random': '随机数',
            'info': '环境自省',
            'host-reload': '热重载',
            'host-flows': 'Flow 清单',
            'pack': '加载包',
            'sleep': '定时等待',
            'timer': '定时注入',
            'timeback-start': '开上下文域',
            'timeback-back': '收上下文域'
        }
    },
    'TextCat': {
        name: '文本读写',
        desc: '能整篇读也能按行读或按锚点截一段，改一处、文末追加、整篇重写都行，还能在目录里全文搜关键词',
        tools: {
            'text-read': '读全文',
            'text-write': '覆写整文件',
            'text-append': '文末追加',
            'text-replace': '锚点替换',
            'text-read_lines': '按行读',
            'text-read_between': '锚点取段',
            'text-grep': '关键词搜索'
        }
    },
    'MauCat': {
        name: '自举链',
        desc: '能先检查语料，再把它翻成 C# 并编译，最后一条命令部署上线',
        tools: {
            'mau-verify': '语料检查',
            'mau-gen': '组翻译',
            'mau-proj': '组翻译并编译',
            'mau-setup': '一键部署'
        }
    },
    'CsCat': {
        name: 'C# 语法树',
        desc: '能看清一份 C# 工程有哪些类与成员，按成员读源码、查引用，改方法体或增删成员，编译跑测，还能顺手清死码、补注释、规整格式',
        tools: {
            'cs-check': '语法检查',
            'cs-build': '实机编译',
            'cs-test': '跑测',
            'cs-list': '列签名',
            'cs-read': '读成员源码',
            'cs-find_ref': '查引用',
            'cs-find': '查符号定义',
            'cs-patch': '改方法体',
            'cs-member': '增删改成员',
            'cs-comment': '注释增改',
            'cs-dead': '零引用扫描',
            'cs-comment_check': '缺注释扫描',
            'cs-format': '格式规整'
        }
    },
    'ConfigCat': {
        name: '配置面',
        desc: '能看也能改全局配置，还能逐只猫读写它自己的那份配置',
        tools: {
            'config-list': '配置全览',
            'config-get': '读全局配置',
            'config-set': '写全局配置',
            'config-reset': '还原默认值',
            'config-cat-get': '读单猫配置',
            'config-cat-set': '写单猫配置'
        }
    },
    'VisionCat': {
        name: '视觉',
        desc: '能把图里的内容识成文字交回来，也能把原图直接塞进前文让自己看',
        tools: {
            'image-analyze': '识图转文字',
            'image-inject': '直读原图'
        }
    },
    'TempToolCat': {
        name: '临时工具',
        desc: '能列出并执行临时工具——自举用的万能入口，换一块积木就换一套能力',
        tools: {
            'temp-info': '临时工具清单',
            'temp-exec': '临时工具执行'
        }
    },
    'PsCat': {
        name: '命令行',
        desc: '能在本机跑一条 PowerShell（5.1 或 7）命令，去取工具面拿不到的外部事实，比如进程、端口、依赖版本',
        tools: {
            'powershell': 'PS 5.1 命令',
            'powershell7': 'PS 7 命令'
        }
    },
    // 组名取 Flow 注册名——本组 Flow 名是 `Majordomo`（工具定义积木里自曝的 group 字段写作 MajordomoCat，
    // 组归属以 ToolDef.Group 为准 = Flow 名）
    'Majordomo': {
        name: '宿主管理',
        desc: '能重启宿主、启停其他猫、替它们传话或中止回合，也能一次看清全部猫的运行状态',
        tools: {
            'restart-full': '全链重启',
            'restart-incr': '增量重启',
            'restart-host': '原地重启',
            'majordomo-cmd': '猫管理指令',
            'majordomo-catinfo': '全猫状态'
        }
    },
    'FileCat': {
        name: '文件管理',
        desc: '能看目录树、按名字找文件，移动、复制、软删除，读 exe / dll 的版本与修改时间，查路径大小与时间、算 SHA256 摘要，还能对比两个文件或两个目录',
        tools: {
            'file-tree': '目录树',
            'file-find': '文件名搜索',
            'file-move': '移动或改名',
            'file-delete': '软删除',
            'file-copy': '复制',
            'file-version': '版本信息',
            'file-stat': '路径状态',
            'file-hash': 'SHA256 摘要',
            'file-diff': '对比'
        }
    },
    'BrowserCat': {
        name: '浏览器',
        desc: '可以打开浏览器读正文和取值，并在需要登录或验证的时候打开窗口供人工登录',
        tools: {
            'browser-open': '打开页面',
            'browser-read': '读页面',
            'browser-eval': '页面内取值',
            'browser-shot': '截图',
            'browser-tabs': '页签管理',
            'browser-headful': '有头窗口登录'
        }
    },
    'WebCat': {
        name: '联网',
        desc: '能联网搜索，把网页资产下载到本地，并在下载过程中查看任务进度；也能直接发 HTTP 请求（GET / POST / 可达性探测）',
        tools: {
            'web-search': '联网搜索',
            'web-ds-search': '深度检索',
            'web-fetch': '下载文件',
            'web-fetch-jobs': '下载任务管理',
            'http-get': 'HTTP GET',
            'http-post': 'HTTP POST',
            'http-probe': '可达性探测'
        }
    },
    // 空组声明——组在但零工具（显式空组，非缺陷）
    'LLMSimpleRequest': {
        name: '直连模型',
        desc: '能对模型端点发一次性请求（当前是零工具的空组声明）',
        tools: {}
    },
    'PyCat': {
        name: 'Python',
        desc: '能跑一次性 Python 脚本，起停常驻服务，也能先看看有哪些脚本可用',
        tools: {
            'py-run': '跑脚本',
            'py-list': '脚本清单',
            'py-service': '常驻服务'
        }
    },
    'DbCat': {
        name: '条目库',
        desc: '能在条目库里写新条目，按关键词组打分检索，并按 ID 读出全文',
        tools: {
            'db-put': '新增条目',
            'db-search': '检索条目',
            'db-get': '读条目全文'
        }
    },
    'DbAdmin': {
        name: '库管理',
        desc: '能看有哪些库、每个库的统计，按 ID 改或删条目，也能重建向量表',
        tools: {
            'dbAdmin-libs': '库级明细',
            'dbAdmin-stats': '库统计',
            'dbAdmin-update': '改条目',
            'dbAdmin-delete': '删条目',
            'dbAdmin-reindex': '重建向量表'
        }
    },
    'TsCat': {
        name: 'TypeScript',
        desc: '能按 tsconfig 查类型错误、看文件结构，按符号读源码和查引用，也能整段替换一个符号',
        tools: {
            'ts-check': '类型检查',
            'ts-list': '结构清单',
            'ts-read': '读符号源码',
            'ts-find-ref': '查引用',
            'ts-patch': '改符号'
        }
    },
    'GroupCat': {
        name: '群组协作',
        desc: '能看清组里有哪些成员、消息与派单记录，在组里发讨论，把一件活派给指定成员并收它回执，必要时重建成员的会话或清空组消息流（旧流归档可恢复）',
        tools: {
            'group-info': '组信息',
            'group-inbox': '拉消息流',
            'group-post': '组内发言',
            'group-delegate': '派活唤醒',
            'group-newsession': '重建会话',
            'group-clear': '清空消息流'
        }
    },
    'ProcCat': {
        name: '进程槽',
        desc: '能把受控根里的 exe 同步跑到退出、拿回退出码与输出，也能脱手起一个常驻进程、按需停掉，并列出全部起过的进程台账',
        tools: {
            'proc-run': '同步执行',
            'proc-start': '脱手起进程',
            'proc-stop': '停进程',
            'proc-list': '进程台账'
        }
    },
    'GitCat': {
        name: '版本仓库',
        desc: '能看仓库的分支与变更、翻提交历史与单次提交详情、对比工作区差异，也能把显式路径或全仓改动提交并推送',
        tools: {
            'git-status': '工作区状态',
            'git-log': '提交历史',
            'git-diff': '工作区差异',
            'git-show': '提交详情',
            'git-commit': '提交',
            'git-push': '推送'
        }
    },
    'ShCat': {
        name: 'Shell（Linux）',
        desc: '能在 Linux 上用 bash 执行单行指令，拿回退出码与输出（Windows 侧不提供本工具）',
        tools: {
            'sh-exec': 'bash 单行'
        }
    },
    'WwCat': {
        name: '狼人杀',
        desc: '能看自己视角的牌面与增量事件、核对身份，并按 legalActions 提交动作——合法性由本体裁决，指人一律用座位名',
        tools: {
            'ww-state': '看牌面',
            'ww-whoami': '我是谁',
            'ww-events': '拉事件',
            'ww-act': '提交动作'
        }
    }
};

/// 组声明取值口——未登记返回 null（渲染侧据此回落旧形态并出声）
function toolGroupDeclOf(group) {
    var d = TOOL_GROUP_DECL[group];
    return (d && typeof d === 'object') ? d : null;
}

// ═══════════════════════════════════════════
// 工具包能力表（2026-12-19）——「工具包 <名>」组的中文翻译层
//
// 定位：厂商工具包（八家 tools schema 包）里每个工具「干什么」的中文说明——与 TOOL_GROUP_DECL 同族：
//   mau 模式的组能力表管 mau 工具；本表管工具包模式的包内工具。
//   包级 desc = 一句人话（这一包全开能做什么）；tools = 工具名 → 中文一句说明。
// 真源：`mau:host/toolpack/toolpacks.json`（name / description 原文，抓包抽取，不可改）；
//   本表只做展示翻译（注入报告的「工具包 <名>」行），**不改 schema**——发给模型的仍是原文 description。
// 维护：工具包增删工具时同轮改本表；tests/unit/tool-groups.test.mjs 对账（结构与渲染）。
// 边界：零 DOM、零状态、零网络——纯数据表；未登记的包由渲染侧回落旧形态（列工具名），不静默丢。
// ═══════════════════════════════════════════

var TOOL_PACK_DECL = {
    'claude-code': {
        name: 'Claude Code CLI',
        desc: '能读 / 写 / 改文件、跑 bash、搜文件与内容，还能起子代理、调技能、跑工作流、搜延迟工具',
        tools: {
            'Agent': '子代理：派独立代理干复杂多步任务（fork 继承本对话上下文）',
            'AskUserQuestion': '问用户：卡在只有用户能定的事上时出选项提问（可多选）',
            'Bash': '跑 bash 命令（Git Bash）并返回输出，可后台跑',
            'Edit': '改文件：按精确文本替换（须先 Read，可全部替换）',
            'Glob': '按 glob 模式找文件（按修改时间排序）',
            'Grep': '按内容搜索：ripgrep 正则，可按 glob / 类型过滤',
            'ListAgents': '列出可发消息的代理（子代理 / 队友 / 其它会话）',
            'Read': '读本地文件（文本带行号 / 图片 / PDF / ipynb）',
            'ReportFindings': '上报代码审查发现：typed 列表，交宿主 UI 渲染',
            'ScheduleWakeup': '排下次唤醒：/loop 动态模式下自定节奏继续干活',
            'Skill': '调技能：加载一份打包的指令（步骤 / 检查单 / 流程）',
            'ToolSearch': '加载延迟工具的完整 schema（之后才可调用）',
            'Workflow': '跑工作流脚本：用 JS 脚本编排多个子代理（须用户明示）',
            'DeferredToolPlaceholder': '占位符——维持延迟工具加载用，不要调用',
            'Write': '写文件：新建或整份覆盖（覆盖前须 Read 过）'
        }
    },
    'codex-cli': {
        name: 'Codex CLI',
        desc: '能跑命令并续写输入、看图片、联网搜索，还能管子代理（起 / 等 / 发消息 / 关 / 恢复）与持久目标',
        tools: {
            'exec_command': '跑命令（PTY 会话），返回输出或会话 id 可续交互',
            'write_stdin': '往已有命令会话写字符并取回最近输出',
            'message_user__request_user_input': '问用户 1–3 个短问题并等回答（仅 Plan 模式）',
            'view_image': '看本地图片（需要目视检查时）',
            'list_agent_models': '列出可用子代理模型（描述 / 推理档 / 默认值）',
            'multi_agent_v1__close_agent': '关闭子代理及其后代（释放并发额度）',
            'multi_agent_v1__resume_agent': '按 id 恢复已关闭的子代理',
            'multi_agent_v1__send_input': '给已有子代理发消息（interrupt=true 立即改向）',
            'multi_agent_v1__spawn_agent': '起一个子代理（继承当前模型，返回 id 与昵称）',
            'multi_agent_v1__wait_agent': '等子代理到终态（可能带最终消息）',
            'goals__create_goal': '建目标（仅用户 / 系统明确要求时）',
            'goals__get_goal': '读当前目标（状态 / 预算 / 已用 token 与时间）',
            'goals__update_goal': '更新目标状态（paused / complete / blocked）',
            'web_search': '联网搜索（Responses 原生工具）'
        }
    },
    'dsh': {
        name: 'deepseek-harness',
        desc: '能读写改文件、跑 PowerShell、搜文件与内容、管后台任务，还能起子代理与工作流、记待办、管目标、联网',
        tools: {
            'create_goal': '建持久目标：让本会话跨自动续跑轮继续干',
            'edit': '改文件：按字面文本替换（UTF-8）',
            'get_goal': '读当前目标（含 update_goal 要的 id / revision）',
            'glob': '按 glob 找文件（含隐藏文件，≤100 条按修改时间）',
            'grep': '按内容搜索：ripgrep 正则带行号（≤250 条）',
            'job_kill': '取消一个运行中的后台任务',
            'job_list': '列后台任务（id / 类型 / 状态）',
            'job_output': '读后台任务：新输出或已完结任务的最终结果',
            'list_agents': '列整棵子代理树（名字 / 描述 / 状态）',
            'pwsh': '跑 PowerShell 命令（新进程，可传 workdir）',
            'read': '读 UTF-8 文本（带行号）',
            'read_image': '读图片（PNG / JPEG / WebP / GIF，大图自动缩）',
            'send_message': '给代理发消息（工作中下一步收到，空闲则开新回合）',
            'skill': '加载技能的完整指令',
            'subagent': '子代理：把独立子任务派给独立上下文的代理',
            'subagent_fork': '子代理（继承本对话已完成的轮次）',
            'todo_write': '记待办清单：规划多步工作并展示进度',
            'update_goal': '更新当前目标',
            'wait_agent': '等下一步输入（代理消息 / 完成通知 / 用户插话）',
            'web_fetch': '抓 URL 内容并解码成文本',
            'web_search': '联网搜索（摘要 + 来源 URL 列表）',
            'workflow': '跑 JS 工作流脚本：批量编排子代理（agent / pipeline / parallel）',
            'working_directory': '读或改当前工作目录',
            'write': '写文件：新建或整份替换（UTF-8）'
        }
    },
    'workbuddy-cli': {
        name: 'WorkBuddy CLI',
        desc: '能读写改文件、跑 bash 与 PowerShell、搜文件与内容、抓网页与搜索，还能管任务、组队、调技能、起子代理',
        tools: {
            'Read': '读文件（默认前 2000 行，可指定 offset / limit）',
            'Write': '写文件（覆盖；已有文件须先 Read）',
            'Edit': '改文件：精确字符串替换（不要求先 Read）',
            'Bash': '跑 bash 命令（Windows 上走 Git Bash）',
            'Glob': '按 glob 找文件（可按 limit / offset 分页）',
            'Grep': '按内容搜索：ripgrep 正则，可按 glob / 类型过滤',
            'PowerShell': '跑 PowerShell 命令（Windows 终端操作）',
            'TaskCreate': '建任务：多步任务的结构化任务清单',
            'TaskGet': '读单个任务详情（依赖 / 状态）',
            'TaskUpdate': '更新任务（状态 / 负责人等）',
            'WebFetch': '抓 URL 内容并提取（含微信视频号链接）',
            'WebSearch': '联网搜索（含公众号 / 视频号来源）',
            'TaskOutput': '取后台任务的输出与状态（可按 task_id 等）',
            'DeferExecuteTool': '执行延迟工具（先用 ToolSearch 载入 schema）',
            'SendMessage': '给队友发消息（团队协议）',
            'TeamCreate': '建团队：多个代理协作',
            'TeamDelete': '删团队及其任务目录（成员需先清完）',
            'ViewImage': '看本地图片（大图自动缩）',
            'LibraryUpload': '把本地文件上传进用户资料库（可被搜索 / 引用）',
            'Agent': '起子代理（独立上下文）',
            'TaskList': '列全部任务（可挑未认领 / 未阻塞的）',
            'Skill': '调技能（slash command 同源）',
            'ToolSearch': '加载延迟工具的 schema（之后用 DeferExecuteTool 调）'
        }
    },
    'workbuddy-desktop': {
        name: 'WorkBuddy 桌面端',
        desc: '同 WorkBuddy CLI 面，另加桌面端专属：问用户、定时自动化、展示文件、内联组件、HTML 预览截图',
        tools: {
            'Read': '读文件（默认前 2000 行，可指定 offset / limit）',
            'ViewImage': '看本地图片（大图自动缩）',
            'Write': '写文件（覆盖；已有文件须先 Read）',
            'Edit': '改文件：精确字符串替换（不要求先 Read）',
            'Glob': '按 glob 找文件（可按 limit / offset 分页）',
            'Grep': '按内容搜索：ripgrep 正则，可按 glob / 类型过滤',
            'Bash': '跑 bash 命令（Windows 上走 Git Bash）',
            'PowerShell': '跑 PowerShell 命令（Windows 终端操作）',
            'TaskCreate': '建任务：多步任务的结构化任务清单',
            'TaskGet': '读单个任务详情（依赖 / 状态）',
            'TaskUpdate': '更新任务（状态 / 负责人等）',
            'TaskOutput': '取后台任务的输出与状态（可按 task_id 等）',
            'WebFetch': '抓 URL 内容并提取（含微信视频号链接）',
            'WebSearch': '联网搜索（含公众号 / 视频号来源）',
            'AskUserQuestion': '问用户：执行中提问（偏好 / 澄清 / 拍板 / 选方向）',
            'DeferExecuteTool': '执行延迟工具（先用 ToolSearch 载入 schema）',
            'automation_update': '管理定时自动化（一次 / 周期，按 mode 字段传参）',
            'present_files': '展示文件：把成果文件 / 预览给用户（最终交付单入口）',
            'show_widget': '内联展示组件：SVG 图形 / 图表 / 交互 HTML',
            'widget_guidelines': '取 show_widget 的设计指引（CSS 变量 / 配色 / 版式）',
            'screenshot_file_preview': '给本地 HTML / SVG 预览页截图（目视检查版式）',
            'TaskList': '列全部任务（可挑未认领 / 未阻塞的）',
            'Skill': '调技能（slash command 同源）',
            'Agent': '起子代理（独立上下文）',
            'ToolSearch': '加载延迟工具的 schema（之后用 DeferExecuteTool 调）'
        }
    },
    'codex-app': {
        name: 'Codex app',
        desc: '能用 JS 脚本编排工具调用、管子代理（起 / 等 / 发消息 / 打断 / 派后续任务）、异步问用户与通知、更新计划、联网搜索',
        tools: {
            'functions__exec': '跑 JS 代码编排工具调用（V8 isolate，tools.* 调嵌套工具）',
            'functions__wait': '等 exec 单元的新输出或完成（按 cell_id）',
            'functions__request_user_input_async': '异步问用户（立即返回，回复随后到）',
            'functions__send_message_to_user_async': '异步给用户发消息（阻塞 / 发现 / 答复）',
            'functions__list_agent_models': '列出可用子代理模型',
            'clock__sleep': '睡指定时长（有新输入提前醒）',
            'collaboration__followup_task': '给已有代理派后续任务（空闲则触发回合）',
            'collaboration__interrupt_agent': '打断代理当前回合',
            'collaboration__list_agents': '列当前线程树里的活代理（可按路径前缀过滤）',
            'collaboration__send_message': '给已有代理发消息（不触发新回合）',
            'collaboration__spawn_agent': '起代理（规范任务名 /root/task1/task_3）',
            'collaboration__wait_agent': '等代理邮箱更新（消息 / 终态通知）',
            'update_plan': '更新任务计划（步骤 + 状态：pending / in_progress / completed；至多一个 in_progress）',
            'web_search': '联网搜索（query → 摘要 + 引用）'
        }
    },
    'claude-desktop': {
        name: 'Claude Desktop（无工具面）',
        desc: '无工具模式——本地 claude.ai 代面页没有工具面，这一包不带任何工具（留着用来「不带工具跑」）',
        tools: {}
    },
    'antigravity': {
        name: 'Antigravity',
        desc: '能读 / 写 / 改文件、跑 PowerShell、管后台任务、联网搜索、生成图片、问用户、排定时、给代理发消息',
        tools: {
            'read_file': '读文本或图片（每次 ≤800 行或 46080 字节）',
            'run_command': '跑 PowerShell 命令（每条新会话）',
            'manage_task': '管后台任务：list / status / send_input / kill',
            'send_message': '给另一个代理（父 / 子 / 同级）发消息',
            'schedule': '排一次性定时器或周期 cron（到点提示）',
            'write_file': '写文件：新建 / 追加 / 覆盖（自动建父目录）',
            'edit_file': '改文件：Target → Replacement（可多处 Edits）',
            'generate_image': '按文字提示生成或编辑图片',
            'search_web': '联网搜索（摘要 + URL 引用）',
            'ask_question': '向用户出选择题并等回答'
        }
    }
};

/// 工具包声明取值口——key 可传包 id（claude-code）或「工具包 <名>」的展示名（Claude Code CLI）；
/// 未登记返回 null（渲染侧据此回落旧形态：工具名直列）
function toolPackDeclOf(key) {
    if (!key) { return null; }
    if (Object.prototype.hasOwnProperty.call(TOOL_PACK_DECL, key)) { return TOOL_PACK_DECL[key]; }
    for (var id in TOOL_PACK_DECL) {
        if (Object.prototype.hasOwnProperty.call(TOOL_PACK_DECL, id) && TOOL_PACK_DECL[id].name === key) {
            return TOOL_PACK_DECL[id];
        }
    }
    return null;
}
