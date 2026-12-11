using System;
using System.Collections.Generic;
using System.Text;
using System.Text.Json;
using System.Threading;
using Mau.Runtime;
using Mau.Development;

namespace CH4
{
    /// <summary>
    /// Program 的工具执行面分部——工具声明表 + 名单管理 + 内置工具定义源（P8 工具组）。
    /// 归属：agent 循环基建（宿主侧）。工具执行双轨——OA 认领线（工具组 Flow）承载 OA 工具；内置工具（Note/time/random/info/host-*/pack/sleep/timer/timeback-*）宿主直执。
    /// </summary>
    public static partial class Program
    {
        /// <summary>
        /// 内置工具定义源——宿主内建小表（本质也是 BRIK，只是内置：Note/time/random/info/host-*/pack/sleep/timer/timeback-start/timeback-back）。
        /// 格式与 Flow.GetToolsJson 同构（{"group":"","tools":[...]}）——同一解析器，统一工具池。
        /// </summary>
        /// <returns>内置工具定义 JSON</returns>
        private static string BuildBuiltinToolsJson()
        {
            // 结构化构建——匿名对象树 → JsonSerializer（R6-P3-08：原手写字符串拼接易漏转义、难维护）
            object[] tools = new object[11];
            tools[0] = new
            {
                name = "Note",
                description = "轻量任务追踪器（内存存储，会话关闭即消失）。只记可自主执行的步骤——等确认 / 等回应的闸门项不写入（引擎对未完成项强制拉起）。无参数=推进到下一条；action='set'+content=[\"任务1\",\"任务2\"]=写入新计划（已有未完成需force=true强制覆盖）。返回当前第X/Y条 已完成Z 待完成W 任务目标：... 最后一条时追加提示（已是最后一条需求，完成后可结束本轮）。全部完成后自动清空。剩余1条时引擎不自动拉起。",
                parameters = new
                {
                    type = "object",
                    properties = new Dictionary<string, object>
                            {
                                { "action", new { type = "string", description = "set=写入新计划，不传=推进" } },
                                { "content", new { type = "array", items = new { type = "string" }, description = "action=set时必填——任务条目数组（每元素一条）" } },
                                { "force", new { type = "boolean", description = "覆盖已有未完成计划时传true" } }
                            },
                    required = new string[0]
                }
            };
            tools[1] = new
            {
                name = "time",
                description = "当前系统日期时间（yyyy-MM-dd HH:mm:ss）——会话内直执，无需 OA",
                parameters = new
                {
                    type = "object",
                    properties = new Dictionary<string, object>()
                }
            };
            tools[2] = new
            {
                name = "random",
                description = "生成 [min, max) 范围内的随机整数（min 含下限，max 不含上限，要求 min < max）——会话内直执，无需 OA",
                parameters = new
                {
                    type = "object",
                    properties = new Dictionary<string, object>
                            {
                                { "min", new { type = "integer", description = "随机范围下限（含）" } },
                                { "max", new { type = "integer", description = "随机范围上限（不含）" } }
                            },
                    required = new string[] { "min", "max" }
                }
            };
            tools[3] = new
            {
                name = "info",
                description = "本会话环境自省——返回分类 JSON 块：version（版本 + 编译时刻）/ os（运行操作系统与版本参数：description 系统名与版本 · arch 架构 · platform 平台 · osVersion 内核/系统版本 · dotnet 运行时版本 · framework 框架描述——Linux / Windows 一眼可辨）/ time（当前时间）/ llm（本猫生效端点）/ endpoint（本地端点：对话页 + 管理面板）/ roots（可见受控根 id/writable/note/path——绝对路径）/ tokens（前文长度 + 最近前文变动时刻）/ packs（挂载包）/ tools_drift（漂移——added 附用法摘要 name/desc/args（*=必填）· removed 给名字；仅不一致时输出——🔴 added 项是「已授权且可调」的确证，**直接用名调用即可**，不依赖工具声明面 / 不需要新会话；没见过的名字不构成不调的理由，能不能调只以调用回执为准，不试即违规）/ tools_defect（工具组定义缺陷——group/stage/reason；仅非空时输出）/ timeback（上下文作用域——active 活跃作用域 · recent 归档尾部 5 条 · archive 写面可用性；无数据时不出该键）/ groups（本猫所属组与角色——group 组名 · roles（member 成员 / admin 管理员 / subscriber 订阅者）· project 项目绑定 · enabled 落盘意图 / running 运行态；只列本猫参与的组，不列成员名单；无组为空数组）（agent 的眼睛；R1.2）",
                parameters = new
                {
                    type = "object",
                    properties = new Dictionary<string, object>()
                }
            };
            tools[4] = new
            {
                name = "host-reload",
                description = "热重载语料 dll（宿主级）——在 mau-proj 编译成功后单独调用（建议下一轮）；事务三段式：加载失败保留旧版本；cat=已加载 Flow 注册名（host-flows 查当前清单）",
                parameters = new
                {
                    type = "object",
                    properties = new Dictionary<string, object>
                            {
                                { "cat", new { type = "string", description = "Flow 注册名（host-flows 查当前全部）" } }
                            },
                    required = new string[] { "cat" }
                }
            };
            tools[5] = new
            {
                name = "host-flows",
                description = "查看当前运行 Flow 现状（宿主级）——Registry 动态面：每个已加载 Flow 的 Id/Name/Kind/句柄状态/dll 路径；新增/重载后查询目标清单用",
                parameters = new
                {
                    type = "object",
                    properties = new Dictionary<string, object>()
                }
            };
            tools[6] = new
            {
                name = "pack",
                description = "加载包注入——按 key 注入预设文件包（池 packs.json 定义 + 本猫挂载授权），一次调用完成加载；返回逐件明细（件数/字符数/失败原因）。收工/蒸馏/审查等跨身份动作的前置加载入口。",
                parameters = new
                {
                    type = "object",
                    properties = new Dictionary<string, object>
                            {
                                { "key", new { type = "string", description = "包 key（info 可见本猫已挂载包）" } }
                            },
                    required = new string[] { "key" }
                }
            };
            tools[7] = new
            {
                name = "sleep",
                description = "登记定时唤醒（时/分/秒 · 合计 1..99 秒）——等待语义：本轮同轮等待（不结束轮次、不注入新消息），到点即回本批继续；允许对话注入时不等到点——人工消息（含 Group 回执）到达即打断等待，随本批收口进入上下文。适合「等你回话 / 等外部条件」类需求；更长等待用 timer。",
                parameters = new
                {
                    type = "object",
                    properties = new Dictionary<string, object>
                            {
                                { "hours", new { type = "integer", description = "小时（可缺省=0）" } },
                                { "minutes", new { type = "integer", description = "分钟（可缺省=0）" } },
                                { "seconds", new { type = "integer", description = "秒（可缺省=0）" } }
                            },
                    required = new string[0]
                }
            };
            tools[8] = new
            {
                name = "timer",
                description = "登记延迟指令注入——两条路径（互斥）：① 相对时长 hours/minutes/seconds（合计 1..86400 秒；loop=true 触发后按周期重排）；② 绝对时刻 at（HH:mm=今日该时刻、已过顺延明日；yyyy-MM-dd HH:mm=指定日期，须为未来），配 repeat=daily 即按天循环（每天该时刻响）。到点把 content 原样注入本会话（闹钟必响，不因主干启动而销毁）；周期条目按时间轴相位推进——错过的点跳过不补。本轮正常继续，不影响收尾语义。适合「定点提醒 / 每日巡检 / 长任务中途自查」。",
                parameters = new
                {
                    type = "object",
                    properties = new Dictionary<string, object>
                            {
                                { "content", new { type = "string", description = "到点注入的指令文本（必填）" } },
                                { "at", new { type = "string", description = "绝对时刻（HH:mm 或 yyyy-MM-dd HH:mm，本机时区）——与 hours/minutes/seconds 互斥" } },
                                { "repeat", new { type = "string", description = "once（默认）| daily（每天同一时刻循环）——仅配合 at 使用" } },
                                { "hours", new { type = "integer", description = "小时（可缺省=0）" } },
                                { "minutes", new { type = "integer", description = "分钟（可缺省=0）" } },
                                { "seconds", new { type = "integer", description = "秒（可缺省=0）" } },
                                { "loop", new { type = "boolean", description = "true=相对时长按周期重排（可缺省=false；at 路径请用 repeat）" } }
                            },
                    required = new string[] { "content" }
                }
            };
            tools[9] = new
            {
                name = "timeback-start",
                description = "上下文作用域·开锚——type 选域类型（决定域内可用工具白名单 / 回执骨架 / 资源预热），purpose 记用途；过程在作用域内膨胀，回收时用 timeback-back 回卷（膨胀过程从上下文销毁，只把 findings 带回主干——下一轮首条可见）。域类型枚举：browser_vision（浏览网页取证：browser-* + 基础读面，**不含识图**）· image_vision（看图取证：image-* + 基础读面——回执给 ASCII 图证 + 结论）· text_search（文本与文档检索：文本读面 + 文件结构面——回执给「位置 + 原文摘录」，主干先核摘录，够则不必回读全文）· code_review（代码审查取证：基础读面 + cs 只读七件 + ts 只读六件 + py 只读七件——**支持 C# / TypeScript（TS）/ Python（py）三栈编码的取证**，不含写盘与跑测面）· code_write（代码实现：基础读面 + cs 全套十三件 + ts 全套九件 + py 全套九件 + 文本写面 + mau-verify——**支持 C# / TypeScript（TS）/ Python（py）三栈编码**，读 / 改 / 编译 / 跑测一域内完成；`py-run` 视为写面只在此域，py 异步三件 `py-run-async` / `py-run-list` / `py-run-get` 任何域都不给——投递即返的任务号与一次性回执跨域不可追）。🔴 域内只放行本类型白名单——名单外调用被拒（ERR|TIMEBACK_PROFILE，需用则先 back 回主干，不在域内换类型）；系统信息类工具（info / host-flows）不进任何域；域内不做计划、不调 Note / sleep / timer。热重载 / 重启 / 部署不在域内（进程中断即失域）。🔴 开域判据：本环节预期串接 ≥3 次工具调用才收口——单次 / 两次即得答案留主干。🔴 取证做完即调 timeback-back 收域；收域后主干先回读 findings，再决定要不要开下一个域。",
                parameters = new
                {
                    type = "object",
                    properties = new Dictionary<string, object>
                            {
                                { "type", new { type = "string", description = "域类型（必填）——browser_vision | image_vision | text_search | code_review | code_write" } },
                                { "purpose", new { type = "string", description = "用途标签（短）" } }
                            },
                    required = new string[] { "type", "purpose" }
                }
            };
            tools[10] = new
            {
                name = "timeback-back",
                description = "上下文作用域·回卷回收——findings 即本次调用的返回值，回卷后整段（start 声明 / 域内全部过程 / back 声明）离开前文，原位替换为一条系统摘要（含 findings 与回读规范）；视图层原样保留。findings 按 start 回执给出的骨架写（审查类给「成果位置」· 引用类（text_search）给「位置 + 原文摘录」· 实现类给「变更 + 可复跑跑测」· 识图类给「ASCII 图证 + 结论」）——只写「在哪 / 改了什么 / 看到了什么」不写无证据的结论；没读到的、凭印象复述的一律不写。回执另附宿主**工具台账**（域内用过的每个工具：工具名 · 目标 · 成败——含只读与被拒）。返回值尾附回读规范：回读完毕再开新域。",
                parameters = new
                {
                    type = "object",
                    properties = new Dictionary<string, object>
                            {
                                { "findings", new { type = "string", description = "带回载荷（骨架：成果 / 摘录 / 未竟 / 卡点 / 失败——只写位置、逐字原文摘录与简短描述，不写结论）" } }
                            },
                    required = new string[] { "findings" }
                }
            };
            // 统一序列化入口——中文与 < > 直显（JsonUtil=UnsafeRelaxedJsonEscaping 单一真相源）
            return JsonUtil.Serialize(new { group = "", tools = tools });
        }

        /// <summary>
        /// 宿主内置工具参数面校验——薄封装：仅承接「空参数 = 通过」的宿主语义，校验本体归
        /// <see cref="JsonArgs.Validate"/>（单点真相源——与积木面同一实现，A228 档 1）。
        /// </summary>
        /// <param name="argsJson">参数 JSON（空=无参工具）</param>
        /// <param name="allowed">允许键（空格分隔；空=无参数）</param>
        /// <returns>错误文本（空=通过）</returns>
        private static string CheckHostArgs(string argsJson, string allowed)
        {
            if (argsJson == null || argsJson.Trim().Length == 0)
            {
                return "";
            }
            return JsonArgs.Validate(argsJson, allowed, "", "", "");
        }

        /// <summary>
        /// 工具组定义缺陷出声——池缺陷逐条落 L3 日志（A107：定义自曝失败不再静默丢组；design-ch4-tools §三·十三）。
        /// </summary>
        private static void LogToolPoolDefects()
        {
            ToolDefect[] defects = ToolPool.Defects();
            for (int i = 0; i < defects.Length; i = i + 1)
            {
                LogStore.Add("CatHome4", 3, "工具组定义缺陷 | " + defects[i].Group + " | " + defects[i].Stage + " | " + defects[i].Reason, "TOOL");
            }
        }

        /// <summary>
        /// 执行序对账出声——池内工具逐一比对 ToolOrderTable（A127）：未登记者静默落默认档，
        /// 此处出声 L2（新增工具忘记登记 = 隐性缺口，不静默）。
        /// </summary>
        private static void LogToolOrderAccounting()
        {
            string[] missing = ToolOrderTable.FindUnregistered(ToolPool.AllNames());
            if (missing.Length == 0)
            {
                return;
            }
            StringBuilder sb = new StringBuilder();
            for (int i = 0; i < missing.Length; i = i + 1)
            {
                if (i > 0)
                {
                    sb.Append(",");
                }
                sb.Append(missing[i]);
            }
            LogStore.Add("CatHome4", 2, "工具执行序未登记（落默认档 0）| " + sb.ToString(), "TOOL");
        }

        /// <summary>
        /// 域类型白名单对账出声——白名单里的名字必须在工具池内（拼写漂移 / 工具退役漏改的哨兵 ·
        /// design-ch4-timeback-type §十）：缺失即出声 L2，不静默（域内静默缺件 = 静默族）。
        /// </summary>
        private static void LogTimebackProfileAccounting()
        {
            string[] missing = TimebackProfile.Unknown(ToolPool.AllNames());
            if (missing.Length == 0)
            {
                return;
            }
            StringBuilder sb = new StringBuilder();
            for (int i = 0; i < missing.Length; i = i + 1)
            {
                if (i > 0)
                {
                    sb.Append(",");
                }
                sb.Append(missing[i]);
            }
            LogStore.Add("CatHome4", 2, "域类型白名单含池外工具名（拼写漂移 / 工具退役漏改）| " + sb.ToString(), "TIMEBACK");
        }

        /// <summary>
        /// 工具执行器路由——按工具名调度（宿主直执面：仅 host-* 宿主级工具；其余工具一律 OA 认领）
        /// </summary>
        /// <param name="name">工具名</param>
        /// <param name="argsJson">参数 JSON（展平）</param>
        /// <returns>执行结果（失败 ERR| 前缀——错误可见性）</returns>
        private static string ExecuteTool(string name, string argsJson)
        {
            if (name == "host-reload")
            {
                return ExecHostReload(argsJson);
            }
            if (name == "host-flows")
            {
                return ExecHostFlows(argsJson);
            }
            return "ERR|UNKNOWN_TOOL|未知工具: " + name;
        }
        /// <summary>
        /// 工具用法摘要——漂移新增工具（info tools_drift.added 条目；design-ch4-tools §三·十一）。
        /// 数据源 = 注册表声明（ToolRegistry.Find(name).Spec）：描述首句 + 参数键（必填标 *）。
        /// 注册表缺失 / 参数 JSON 不可析 → 退化为仅名字（未知工具仍可见，不静默丢条目）。
        /// </summary>
        /// <param name="name">工具名</param>
        /// <returns>摘要字典（name / desc / args）</returns>
        private static Dictionary<string, object> BuildToolBrief(string name)
        {
            Dictionary<string, object> brief = new Dictionary<string, object>();
            brief["name"] = name;
            brief["desc"] = "";
            brief["args"] = "";
            ToolRegistryEntry entry = ToolRegistry.Find(name);
            if (entry == null || entry.Spec == null)
            {
                return brief;
            }
            brief["desc"] = FirstSentence(entry.Spec.Description, 60);
            brief["args"] = BuildArgKeys(entry.Spec.ParametersJson);
            return brief;
        }
        /// <summary>
        /// 描述首句——截到首个句读（。；换行）；超出上限按字符截断加省略号。
        /// </summary>
        /// <param name="text">完整描述</param>
        /// <param name="max">字符上限</param>
        /// <returns>首句文本（无描述 = 空串）</returns>
        private static string FirstSentence(string text, int max)
        {
            if (text == null)
            {
                return "";
            }
            string line = text.Trim();
            // [段1] 取最早句读——多个标点命中时取位置最小者
            string[] stops = new string[] { "。", "；", "\n", ". " };
            int cut = -1;
            for (int i = 0; i < stops.Length; i = i + 1)
            {
                int idx = line.IndexOf(stops[i], StringComparison.Ordinal);
                if (idx >= 0 && (cut < 0 || idx < cut))
                {
                    cut = idx;
                }
            }
            if (cut >= 0)
            {
                line = line.Substring(0, cut);
            }
            line = line.Trim();
            // [段2] 超长截断——字符上限 + 省略号
            if (line.Length > max)
            {
                line = line.Substring(0, max) + "…";
            }
            return line;
        }
        /// <summary>
        /// 参数键摘要——从工具声明 parameters JSON 提取属性名（required 成员标 *）。
        /// </summary>
        /// <param name="parametersJson">参数 JSON Schema（空 = 无参数工具）</param>
        /// <returns>键摘要（如 "path*、start"；无参 / 不可析 = 空串）</returns>
        private static string BuildArgKeys(string parametersJson)
        {
            if (parametersJson == null || parametersJson.Length == 0)
            {
                return "";
            }
            try
            {
                // [段1] 必填清单——required 数组成员
                using (JsonDocument doc = JsonUtil.ParseStrict(parametersJson))
                {
                    JsonElement root = doc.RootElement;
                    List<string> required = new List<string>();
                    JsonElement requiredEl;
                    if (root.TryGetProperty("required", out requiredEl) && requiredEl.ValueKind == JsonValueKind.Array)
                    {
                        for (int i = 0; i < requiredEl.GetArrayLength(); i = i + 1)
                        {
                            JsonElement item = requiredEl[i];
                            if (item.ValueKind == JsonValueKind.String)
                            {
                                required.Add(item.GetString() ?? "");
                            }
                        }
                    }
                    // [段2] 属性名清单——按声明序拼接，必填标 *
                    JsonElement propertiesEl;
                    if (!root.TryGetProperty("properties", out propertiesEl) || propertiesEl.ValueKind != JsonValueKind.Object)
                    {
                        return "";
                    }
                    StringBuilder keys = new StringBuilder();
                    foreach (JsonProperty property in propertiesEl.EnumerateObject())
                    {
                        if (keys.Length > 0)
                        {
                            keys.Append("、");
                        }
                        keys.Append(property.Name);
                        if (required.Contains(property.Name))
                        {
                            keys.Append("*");
                        }
                    }
                    return keys.ToString();
                }
            }
            catch (Exception ex)
            {
                // 声明面 JSON 不可析——摘要退化（工具名仍可见；不阻断 info）
                LogStore.Add("CatHome4", 2, "工具参数摘要解析失败: " + ex.Message, "TOOLBRIEF");
                return "";
            }
        }

    }
}