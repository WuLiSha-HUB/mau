using System;
using System.Text;
using static CatHome4.Admin.AdminService;

namespace CatHome4.Admin
{
    /// <summary>
    /// cat.cfg 字段规格表（A466·方案 A）——字段知识唯一数据源（partial 分件）。
    /// 展示（FormatCatCfg）/ set 分派（HandleCatCfgSet）/ 可用字段清单（CatCfgFieldNamesText）全部由 CatCfgFields 派生；
    /// 新增字段 = 本表 +1 条 + CatCfgData 属性 +1（一致性哨兵 AdminCatCfgFieldSpecTests）。
    /// </summary>
    internal static partial class CatHostService
    {
        /// <summary>
        /// cat.cfg 字段写入委托——成功返回 applied 文本（error 为空）；失败写 error 并返回空串。
        /// </summary>
        /// <param name="cfg">配置数据（就地修改）</param>
        /// <param name="value">新值原文</param>
        /// <param name="id">猫 id（displayName 查重豁免自身）</param>
        /// <param name="error">输出：错误消息（空=通过）</param>
        /// <returns>applied 文本</returns>
        internal delegate string CatCfgFieldWriter(CatCfgData cfg, string value, string id, out string error);

        /// <summary>
        /// cat.cfg 字段规格——一条 = 一个可写字段（Name + 读展示 + 写校验）。
        /// </summary>
        internal sealed class CatCfgFieldSpec
        {
            /// <summary>字段名（cat.cfg 键名）</summary>
            public string Name;

            /// <summary>读→展示文本（FormatCatCfg 逐字段行）</summary>
            public Func<CatCfgData, string> Read;

            /// <summary>写——校验 + 就地写入（成功返 applied 文本）</summary>
            public CatCfgFieldWriter Write;

            /// <summary>写入后立即生效（apiConfigId——LLM 端点切换）</summary>
            public bool Immediate;
        }

        /// <summary>
        /// cat.cfg 字段规格表——21 字段，顺序即 FormatCatCfg 输出顺序（A466）。
        /// </summary>
        internal static readonly CatCfgFieldSpec[] CatCfgFields = new CatCfgFieldSpec[]
        {
            new CatCfgFieldSpec() { Name = "displayName", Read = ReadDisplayName, Write = WriteDisplayName },
            new CatCfgFieldSpec() { Name = "type", Read = ReadType, Write = WriteType },
            new CatCfgFieldSpec() { Name = "apiConfigId", Read = ReadApiConfigId, Write = WriteApiConfigId, Immediate = true },
            new CatCfgFieldSpec() { Name = "persona", Read = ReadPersona, Write = WritePersona },
            new CatCfgFieldSpec() { Name = "toolNames", Read = ReadToolNames, Write = WriteToolNames },
            new CatCfgFieldSpec() { Name = "injectList", Read = ReadInjectList, Write = WriteInjectList },
            new CatCfgFieldSpec() { Name = "insertList", Read = ReadInsertList, Write = WriteInsertList },
            new CatCfgFieldSpec() { Name = "initRequest", Read = ReadInitRequest, Write = WriteInitRequest },
            new CatCfgFieldSpec() { Name = "initRequestText", Read = ReadInitRequestText, Write = WriteInitRequestText },
            new CatCfgFieldSpec() { Name = "packs", Read = ReadPacks, Write = WritePacks },
            new CatCfgFieldSpec() { Name = "enabledRoots", Read = ReadEnabledRoots, Write = WriteEnabledRoots },
            new CatCfgFieldSpec() { Name = "dbLibs", Read = ReadDbLibs, Write = WriteDbLibs },
            new CatCfgFieldSpec() { Name = "userInjectIdleOnly", Read = ReadUserInjectIdleOnly, Write = WriteUserInjectIdleOnly },
            new CatCfgFieldSpec() { Name = "autoRetryOnError", Read = ReadAutoRetryOnError, Write = WriteAutoRetryOnError },
            new CatCfgFieldSpec() { Name = "appearanceId", Read = ReadAppearanceId, Write = WriteAppearanceId },
            new CatCfgFieldSpec() { Name = "reasoningEffort", Read = ReadReasoningEffort, Write = WriteReasoningEffort },
            new CatCfgFieldSpec() { Name = "themeColor", Read = ReadThemeColor, Write = WriteThemeColor },
            new CatCfgFieldSpec() { Name = "qqbotId", Read = ReadQqBotId, Write = WriteQqBotId },
            new CatCfgFieldSpec() { Name = "qqbotEnable", Read = ReadQqBotEnable, Write = WriteQqBotEnable },
            new CatCfgFieldSpec() { Name = "qqbotGroups", Read = ReadQqBotGroups, Write = WriteQqBotGroups },
            new CatCfgFieldSpec() { Name = "qqbotCanSend", Read = ReadQqBotCanSend, Write = WriteQqBotCanSend }
        };

        /// <summary>
        /// 字段规格查表——名字精确匹配。
        /// </summary>
        /// <param name="name">字段名</param>
        /// <returns>规格（null=无此字段）</returns>
        internal static CatCfgFieldSpec FindCatCfgField(string name)
        {
            for (int i = 0; i < CatCfgFields.Length; i = i + 1)
            {
                if (string.Equals(CatCfgFields[i].Name, name, StringComparison.Ordinal))
                {
                    return CatCfgFields[i];
                }
            }
            return null;
        }

        /// <summary>
        /// 可用字段清单文本（/ 分隔）——set 非法字段回执用，由规格表派生。
        /// </summary>
        /// <returns>清单文本</returns>
        internal static string CatCfgFieldNamesText()
        {
            StringBuilder sb = new StringBuilder();
            for (int i = 0; i < CatCfgFields.Length; i = i + 1)
            {
                if (i > 0)
                {
                    sb.Append("/");
                }
                sb.Append(CatCfgFields[i].Name);
            }
            return sb.ToString();
        }

        /// <summary>布尔展示文本——true / false。</summary>
        /// <param name="value">布尔值</param>
        /// <returns>展示文本</returns>
        private static string CatCfgBoolText(bool value)
        {
            if (value)
            {
                return "true";
            }
            return "false";
        }

        /// <summary>displayName 展示。</summary>
        private static string ReadDisplayName(CatCfgData cfg)
        {
            return cfg.DisplayName;
        }

        /// <summary>type 展示（空 → （空））。</summary>
        private static string ReadType(CatCfgData cfg)
        {
            if (cfg.Type == null || cfg.Type.Length == 0)
            {
                return "（空）";
            }
            return cfg.Type;
        }

        /// <summary>apiConfigId 展示。</summary>
        private static string ReadApiConfigId(CatCfgData cfg)
        {
            return cfg.ApiConfigId;
        }

        /// <summary>persona 展示。</summary>
        private static string ReadPersona(CatCfgData cfg)
        {
            return cfg.Persona;
        }

        /// <summary>toolNames 展示。</summary>
        private static string ReadToolNames(CatCfgData cfg)
        {
            return cfg.ToolNames;
        }

        /// <summary>injectList 展示（逗号清单）。</summary>
        private static string ReadInjectList(CatCfgData cfg)
        {
            return JoinArray(cfg.InjectList);
        }

        /// <summary>insertList 展示（逗号清单）。</summary>
        private static string ReadInsertList(CatCfgData cfg)
        {
            return JoinArray(cfg.InsertList);
        }

        /// <summary>initRequest 展示。</summary>
        private static string ReadInitRequest(CatCfgData cfg)
        {
            return CatCfgBoolText(cfg.InitRequest);
        }

        /// <summary>initRequestText 展示（null → 空串）。</summary>
        private static string ReadInitRequestText(CatCfgData cfg)
        {
            if (cfg.InitRequestText == null)
            {
                return "";
            }
            return cfg.InitRequestText;
        }

        /// <summary>packs 展示（逗号清单）。</summary>
        private static string ReadPacks(CatCfgData cfg)
        {
            return JoinArray(cfg.Packs);
        }

        /// <summary>enabledRoots 展示（逗号清单）。</summary>
        private static string ReadEnabledRoots(CatCfgData cfg)
        {
            return JoinArray(cfg.EnabledRoots);
        }

        /// <summary>dbLibs 展示（逗号清单）。</summary>
        private static string ReadDbLibs(CatCfgData cfg)
        {
            return JoinArray(cfg.DbLibs);
        }

        /// <summary>userInjectIdleOnly 展示。</summary>
        private static string ReadUserInjectIdleOnly(CatCfgData cfg)
        {
            return CatCfgBoolText(cfg.UserInjectIdleOnly);
        }

        /// <summary>autoRetryOnError 展示。</summary>
        private static string ReadAutoRetryOnError(CatCfgData cfg)
        {
            return CatCfgBoolText(cfg.AutoRetryOnError);
        }

        /// <summary>appearanceId 展示。</summary>
        private static string ReadAppearanceId(CatCfgData cfg)
        {
            return cfg.AppearanceId;
        }

        /// <summary>reasoningEffort 展示（空 → （跟随全局））。</summary>
        private static string ReadReasoningEffort(CatCfgData cfg)
        {
            if (cfg.ReasoningEffort == null || cfg.ReasoningEffort.Length == 0)
            {
                return "（跟随全局）";
            }
            return cfg.ReasoningEffort;
        }

        /// <summary>themeColor 展示。</summary>
        private static string ReadThemeColor(CatCfgData cfg)
        {
            return cfg.ThemeColor.ToString();
        }

        /// <summary>qqbotId 展示。</summary>
        private static string ReadQqBotId(CatCfgData cfg)
        {
            return cfg.QqBotId;
        }

        /// <summary>qqbotEnable 展示。</summary>
        private static string ReadQqBotEnable(CatCfgData cfg)
        {
            return CatCfgBoolText(cfg.QqBotEnable);
        }

        /// <summary>qqbotGroups 展示（逗号清单）。</summary>
        private static string ReadQqBotGroups(CatCfgData cfg)
        {
            return JoinArray(cfg.QqBotGroups);
        }

        /// <summary>qqbotCanSend 展示。</summary>
        private static string ReadQqBotCanSend(CatCfgData cfg)
        {
            return CatCfgBoolText(cfg.QqBotCanSend);
        }

        /// <summary>displayName 写——非空 + 显示名唯一性（A403；改名豁免自身 id）。</summary>
        private static string WriteDisplayName(CatCfgData cfg, string value, string id, out string error)
        {
            error = "";
            string trimmedName = value.Trim();
            if (trimmedName.Length == 0)
            {
                error = "displayName 不能为空";
                return "";
            }
            // A403——cat 名不可重复（改名豁免自身 id）
            string nameError = CheckDisplayNameTaken(trimmedName, id);
            if (nameError.Length > 0)
            {
                error = nameError;
                return "";
            }
            cfg.DisplayName = trimmedName;
            return "displayName=" + trimmedName;
        }

        /// <summary>apiConfigId 写——空/全零 = 默认端点；非空须 Guid。</summary>
        private static string WriteApiConfigId(CatCfgData cfg, string value, string id, out string error)
        {
            string normalized = NormalizeApiConfigId(value, out error);
            if (error.Length > 0)
            {
                return "";
            }
            cfg.ApiConfigId = normalized;
            return "apiConfigId=" + normalized;
        }

        /// <summary>type 写——Trim；空 = 清空。</summary>
        private static string WriteType(CatCfgData cfg, string value, string id, out string error)
        {
            error = "";
            cfg.Type = value.Trim();
            if (cfg.Type.Length > 0)
            {
                return "type=" + cfg.Type;
            }
            return "type=（已清空）";
        }

        /// <summary>persona 写——原文整段。</summary>
        private static string WritePersona(CatCfgData cfg, string value, string id, out string error)
        {
            error = "";
            cfg.Persona = value;
            return "persona（" + value.Length.ToString() + " 字符）";
        }

        /// <summary>toolNames 写——池外/受限名单剔除并出声（A132）。</summary>
        private static string WriteToolNames(CatCfgData cfg, string value, string id, out string error)
        {
            error = "";
            string[] removedNames;
            string[] blockedNames;
            string valid = ValidateToolNames(value, SplitToolNameList(cfg.ToolNames), out removedNames, out blockedNames);
            cfg.ToolNames = valid;
            string applied = "toolNames=" + valid;
            // A132 剔除出声——被剔名字随回执带回（调用方可见；明细已记日志，不静默）
            if (removedNames.Length > 0)
            {
                applied = applied + "｜⚠️ 已剔除池外工具名 " + removedNames.Length.ToString() + " 个：" + JoinArray(removedNames);
            }
            // 受限名单出声——硬编码名单只拦「新增」，现值已持有的保留
            if (blockedNames.Length > 0)
            {
                applied = applied + "｜⚠️ 已剔除受限工具名 " + blockedNames.Length.ToString() + " 个：" + JoinArray(blockedNames);
            }
            return applied;
        }

        /// <summary>injectList 写——路径合法性过滤（非法项剔除记 L2）。</summary>
        private static string WriteInjectList(CatCfgData cfg, string value, string id, out string error)
        {
            error = "";
            string[] paths = ParseInjectList(value);
            cfg.InjectList = paths;
            return "injectList=" + JoinArray(paths);
        }

        /// <summary>insertList 写——路径合法性过滤（非法项剔除记 L2）。</summary>
        private static string WriteInsertList(CatCfgData cfg, string value, string id, out string error)
        {
            error = "";
            string[] insertPaths = ParseInjectList(value);
            cfg.InsertList = insertPaths;
            return "insertList=" + JoinArray(insertPaths);
        }

        /// <summary>initRequest 写——true / false。</summary>
        private static string WriteInitRequest(CatCfgData cfg, string value, string id, out string error)
        {
            error = "";
            if (string.Equals(value, "true", StringComparison.OrdinalIgnoreCase))
            {
                cfg.InitRequest = true;
                return "initRequest=true";
            }
            if (string.Equals(value, "false", StringComparison.OrdinalIgnoreCase))
            {
                cfg.InitRequest = false;
                return "initRequest=false";
            }
            error = "initRequest 非法值: " + value + "（true/false）";
            return "";
        }

        /// <summary>initRequestText 写——原文整段。</summary>
        private static string WriteInitRequestText(CatCfgData cfg, string value, string id, out string error)
        {
            error = "";
            cfg.InitRequestText = value;
            return "initRequestText（" + value.Length.ToString() + " 字符）";
        }

        /// <summary>packs 写——逗号清单。</summary>
        private static string WritePacks(CatCfgData cfg, string value, string id, out string error)
        {
            error = "";
            string[] packKeys = SplitList(value);
            cfg.Packs = packKeys;
            return "packs=" + JoinArray(packKeys);
        }

        /// <summary>enabledRoots 写——根池白名单（池外剔除出声 A261）。</summary>
        private static string WriteEnabledRoots(CatCfgData cfg, string value, string id, out string error)
        {
            error = "";
            string[] removedRoots;
            bool poolUnavailable;
            string[] roots = ValidateEnabledRoots(SplitList(value), out removedRoots, out poolUnavailable);
            cfg.EnabledRoots = roots;
            string applied = "enabledRoots=" + JoinArray(roots);
            // A261 剔除出声——被剔根 id 随回执带回（调用方可见；明细已记日志，不静默）
            if (removedRoots.Length > 0)
            {
                applied = applied + "｜⚠️ 已剔除池外根 id " + removedRoots.Length.ToString() + " 个：" + JoinArray(removedRoots);
            }
            if (poolUnavailable)
            {
                applied = applied + "｜⚠️ 全局根池不可用——白名单按空处理（仅常驻根可用）";
            }
            return applied;
        }

        /// <summary>dbLibs 写——库白名单（A266）。</summary>
        private static string WriteDbLibs(CatCfgData cfg, string value, string id, out string error)
        {
            error = "";
            // A266——库白名单（库 ID 清单；空=清空授权；库存在性校验后置到工具面）
            string[] libIds = SplitList(value);
            cfg.DbLibs = libIds;
            return "dbLibs=" + JoinArray(libIds);
        }

        /// <summary>userInjectIdleOnly 写——true / false。</summary>
        private static string WriteUserInjectIdleOnly(CatCfgData cfg, string value, string id, out string error)
        {
            error = "";
            if (string.Equals(value, "true", StringComparison.OrdinalIgnoreCase))
            {
                cfg.UserInjectIdleOnly = true;
                return "userInjectIdleOnly=true";
            }
            if (string.Equals(value, "false", StringComparison.OrdinalIgnoreCase))
            {
                cfg.UserInjectIdleOnly = false;
                return "userInjectIdleOnly=false";
            }
            error = "userInjectIdleOnly 非法值: " + value + "（true/false）";
            return "";
        }

        /// <summary>autoRetryOnError 写——true / false（A418）。</summary>
        private static string WriteAutoRetryOnError(CatCfgData cfg, string value, string id, out string error)
        {
            error = "";
            // A418——错误态自动重连（true=LLM 错误中止后每 5 分钟自动续推，不限次）
            if (string.Equals(value, "true", StringComparison.OrdinalIgnoreCase))
            {
                cfg.AutoRetryOnError = true;
                return "autoRetryOnError=true";
            }
            if (string.Equals(value, "false", StringComparison.OrdinalIgnoreCase))
            {
                cfg.AutoRetryOnError = false;
                return "autoRetryOnError=false";
            }
            error = "autoRetryOnError 非法值: " + value + "（true/false）";
            return "";
        }

        /// <summary>appearanceId 写——空/全零 = 跟随默认外观；非零须 GUID。</summary>
        private static string WriteAppearanceId(CatCfgData cfg, string value, string id, out string error)
        {
            error = "";
            // 外观配置身份（A244）；空/全零=跟随默认外观；非零须 GUID
            string trimmedAppearance = "";
            if (value != null)
            {
                trimmedAppearance = value.Trim();
            }
            if (trimmedAppearance.Length == 0 || trimmedAppearance == Guid.Empty.ToString("D"))
            {
                cfg.AppearanceId = Guid.Empty.ToString("D");
                return "appearanceId=（跟随默认外观）";
            }
            Guid parsedAppearance;
            if (!Guid.TryParse(trimmedAppearance, out parsedAppearance) || parsedAppearance == Guid.Empty)
            {
                error = "appearanceId 非法值: " + value + "（GUID 或空）";
                return "";
            }
            cfg.AppearanceId = parsedAppearance.ToString("D");
            return "appearanceId=" + parsedAppearance.ToString("D");
        }

        /// <summary>reasoningEffort 写——空=跟随全局；白名单 low/high/max（A234）。</summary>
        private static string WriteReasoningEffort(CatCfgData cfg, string value, string id, out string error)
        {
            error = "";
            // A234——思考强度覆盖（空=跟随全局）；白名单 low/high/max
            string norm = value.Trim().ToLowerInvariant();
            if (norm.Length == 0)
            {
                cfg.ReasoningEffort = "";
                return "reasoningEffort=（跟随全局）";
            }
            if (norm == "low" || norm == "high" || norm == "max")
            {
                cfg.ReasoningEffort = norm;
                return "reasoningEffort=" + norm;
            }
            error = "reasoningEffort 非法值: " + value + "（low/high/max/空）";
            return "";
        }

        /// <summary>themeColor 写——只收非负整数（A320）。</summary>
        private static string WriteThemeColor(CatCfgData cfg, string value, string id, out string error)
        {
            error = "";
            // A320——主题色索引（0=默认白；>0=预设色板序号）；只收非负整数
            int parsedThemeColor;
            if (!int.TryParse(value.Trim(), out parsedThemeColor) || parsedThemeColor < 0)
            {
                error = "themeColor 非法值: " + value + "（非负整数）";
                return "";
            }
            cfg.ThemeColor = parsedThemeColor;
            return "themeColor=" + parsedThemeColor.ToString();
        }

        /// <summary>qqbotId 写——空=解绑；非空须 Guid（A381）。</summary>
        private static string WriteQqBotId(CatCfgData cfg, string value, string id, out string error)
        {
            error = "";
            // A381——绑定机器人配置身份（空=解绑）；非空须 Guid
            string trimmedBot = "";
            if (value != null)
            {
                trimmedBot = value.Trim();
            }
            if (trimmedBot.Length == 0)
            {
                cfg.QqBotId = "";
                return "qqbotId=（已解绑）";
            }
            Guid parsedBot;
            if (!Guid.TryParse(trimmedBot, out parsedBot) || parsedBot == Guid.Empty)
            {
                error = "qqbotId 非法值: " + value + "（配置池机器人 ID 或空）";
                return "";
            }
            cfg.QqBotId = parsedBot.ToString("D");
            return "qqbotId=" + parsedBot.ToString("D");
        }

        /// <summary>qqbotEnable 写——true / false（A381）。</summary>
        private static string WriteQqBotEnable(CatCfgData cfg, string value, string id, out string error)
        {
            error = "";
            if (string.Equals(value, "true", StringComparison.OrdinalIgnoreCase))
            {
                cfg.QqBotEnable = true;
                return "qqbotEnable=true";
            }
            if (string.Equals(value, "false", StringComparison.OrdinalIgnoreCase))
            {
                cfg.QqBotEnable = false;
                return "qqbotEnable=false";
            }
            error = "qqbotEnable 非法值: " + value + "（true/false）";
            return "";
        }

        /// <summary>qqbotGroups 写——渠道白名单（A381；空=目录内全部群）。</summary>
        private static string WriteQqBotGroups(CatCfgData cfg, string value, string id, out string error)
        {
            error = "";
            // A381——QQ 渠道白名单（群别名 / 群名 / OpenID；空=机器人目录内全部群）
            string[] qqGroups = SplitList(value);
            cfg.QqBotGroups = qqGroups;
            if (qqGroups.Length == 0)
            {
                return "qqbotGroups=（不限制——目录内全部群）";
            }
            return "qqbotGroups=" + JoinArray(qqGroups);
        }

        /// <summary>qqbotCanSend 写——true / false（A381）。</summary>
        private static string WriteQqBotCanSend(CatCfgData cfg, string value, string id, out string error)
        {
            error = "";
            if (string.Equals(value, "true", StringComparison.OrdinalIgnoreCase))
            {
                cfg.QqBotCanSend = true;
                return "qqbotCanSend=true";
            }
            if (string.Equals(value, "false", StringComparison.OrdinalIgnoreCase))
            {
                cfg.QqBotCanSend = false;
                return "qqbotCanSend=false";
            }
            error = "qqbotCanSend 非法值: " + value + "（true/false）";
            return "";
        }
    }
}
