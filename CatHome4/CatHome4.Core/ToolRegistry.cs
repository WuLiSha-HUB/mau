using System;
using System.Collections.Generic;
using Mau.Runtime;

namespace CH4
{
    /// <summary>
    /// 工具注册表条目——工具名 → 归属 + 声明 + 状态（R0.2 动态注册面；CH4 基座维护）
    /// </summary>
    public sealed class ToolRegistryEntry
    {
        /// <summary>工具名（text-read 等——唯一键）</summary>
        public string Name;

        /// <summary>工具声明（Name/Description/Schema——OpenAI 兼容 function 定义）</summary>
        public ToolSpec Spec;

        /// <summary>归属 Flow 名——OA 工具 = 工具组 Flow（TextCat 等）；内置 = ""（会话内/宿主直执）</summary>
        public string OwnerFlow;

        /// <summary>是否内置——true=不走 OA（Note/host-* 会话内或宿主直执）；false=走 OA 工单由工具组 Flow 认领</summary>
        public bool IsBuiltin;

        /// <summary>是否启用——热重载注销/停用标记（false=从声明面剔除）</summary>
        public bool Enabled;
        /// <summary>是否特权——true=仅主干会话（catKey=majordomo）可见可调（组级声明派生：工具定义 JSON 根级 privileged）</summary>
        public bool Privileged;
    }

    /// <summary>运行时工具注册表——工具名 → 条目（CH4 基座单一真相源；内置 + OA 双轨）。
    /// 消费面：BuildSpecs/GetAllNames 派生（声明表唯一来源）→ M2c 名单/裁剪/注入六处跟随。
    /// 初始数据源：Program.BuildToolSpecs 静态表（Init 时灌入）；动态登记接口 Register/Unregister 预留——自举新工具组（R3）接入点（当前无生产调用点，Init 为唯一真实写入口）。
    /// 分层铁律：内置（无需 OA——会话内直执）vs OA 工具（按工具组独立 Flow 认领）——双轨并存不走同一执行面。
    /// 🔴 并发契约：写侧整表替换（局部构建 → 原子换引用；Register/Unregister 写时复制）——读侧先取局部快照再遍历，无锁并发安全；Init 全量重建，被删工具随旧表淘汰（无陈旧残留）。</summary>
    public static class ToolRegistry
    {
        /// <summary>注册表字典——工具名 → 条目（写侧整表替换：局部构建 → 原子换引用；读侧先取局部快照再遍历——无锁并发安全，无陈旧残留）</summary>
        private static Dictionary<string, ToolRegistryEntry> _entries = new Dictionary<string, ToolRegistryEntry>(StringComparer.Ordinal);
        /// <summary>不可用工具组——reload 事务全败后登记（组名 → 原因）；工具派发据此快速失败，不在 OA 队列里等超时（A428）</summary>
        private static readonly Dictionary<string, string> _brokenGroups = new Dictionary<string, string>(StringComparer.Ordinal);
        /// <summary>不可用组表锁——写侧 reload 事务、读侧工具派发，跨会话共享故加锁</summary>
        private static readonly object _brokenGate = new object();

        /// <summary>注册表初始化——静态表灌入（R0.2：声明单一真相源 = 注册表；静态表仅作初始数据）。
        /// OwnerFlow 优先从 Flow 自曝元数据映射（design-ch4-flow-scan §3.3——宿主扫描 dll 后传入）；
        /// 映射缺失回退前缀映射 OwnerFlowFor；Note/host-* 标记内置（不走 OA）；
        /// 特权标记从组级声明映射灌入（工具定义 JSON 根级 privileged——ToolPool.BuildPrivilegedMap）。
        /// 🔴 写侧：局部构建新表 → 原子换引用——并发初始化 / 热重载各建各的互不干扰；被删工具随旧表淘汰（无陈旧残留）。</summary>
        /// <param name="specs">初始工具声明表（Program.BuildToolSpecs 产物）</param>
        /// <param name="ownerFlowMap">工具名 → 归属 Flow 名映射（null=回退前缀映射）</param>
        /// <param name="privilegedMap">工具名 → 特权标记映射（null=无特权项；显式传参——漏传即编译期报错，不静默失权）</param>
        public static void Init(ToolSpec[] specs, Dictionary<string, string> ownerFlowMap, Dictionary<string, bool> privilegedMap)
        {
            // [段1] 局部构建新表——并发初始化 / 热重载各建各的，互不干扰（旧表只读）
            Dictionary<string, ToolRegistryEntry> next = new Dictionary<string, ToolRegistryEntry>(StringComparer.Ordinal);
            for (int i = 0; i < specs.Length; i = i + 1)
            {
                ToolSpec s = specs[i];
                bool builtin = s.Name == "Note" || s.Name == "time" || s.Name == "random" || s.Name == "info" || s.Name == "pack" || s.Name == "sleep" || s.Name == "timer" || s.Name == "timeback-start" || s.Name == "timeback-back" || s.Name.StartsWith("host-", StringComparison.Ordinal);
                string ownerFlow = "";
                if (ownerFlowMap != null && ownerFlowMap.TryGetValue(s.Name, out ownerFlow))
                {
                    // 路由表数据化——Flow 自曝元数据（design-ch4-flow-scan §3.3）
                }
                else
                {
                    ownerFlow = OwnerFlowFor(s.Name);
                }
                bool privileged = false;
                if (privilegedMap != null && privilegedMap.TryGetValue(s.Name, out privileged))
                {
                    // 特权标记数据化——组级声明派生（工具定义 JSON 根级 privileged）
                }
                next[s.Name] = BuildEntry(s.Name, s, ownerFlow, builtin, privileged);
            }
            // [段2] 原子换引用——读者要么全旧要么全新；不在新表里的工具随旧表淘汰（无陈旧残留）
            _entries = next;
        }
        /// <summary>
        /// 构建注册条目——写侧共用出口（Init 局部构建 / Register 写时复制同源；Enabled 恒 true）。
        /// </summary>
        /// <param name="name">工具名</param>
        /// <param name="spec">工具声明</param>
        /// <param name="ownerFlow">归属 Flow 名（内置 = ""）</param>
        /// <param name="isBuiltin">是否内置</param>
        /// <param name="privileged">是否特权</param>
        /// <returns>注册表条目</returns>
        private static ToolRegistryEntry BuildEntry(string name, ToolSpec spec, string ownerFlow, bool isBuiltin, bool privileged)
        {
            ToolRegistryEntry entry = new ToolRegistryEntry();
            entry.Name = name;
            entry.Spec = spec;
            entry.OwnerFlow = ownerFlow;
            entry.IsBuiltin = isBuiltin;
            entry.Privileged = privileged;
            entry.Enabled = true;
            return entry;
        }

        /// <summary>
        /// 注册工具——动态登记接口（R0.2 预留：自举新工具组接入点；内置/OA 双轨统一入口；重复名覆盖）
        /// </summary>
        /// <param name="name">工具名</param>
        /// <param name="spec">工具声明</param>
        /// <param name="ownerFlow">归属 Flow 名（内置 = ""）</param>
        /// <param name="isBuiltin">是否内置（不走 OA）</param>
        /// <param name="privileged">是否特权（仅主干会话可见可调——组级声明派生）</param>
        public static void Register(string name, ToolSpec spec, string ownerFlow, bool isBuiltin, bool privileged)
        {
            // 写时复制——复制当前表后替换引用（读者持旧快照不受影响；R3 低频登记面，复制代价可接受）
            Dictionary<string, ToolRegistryEntry> next = new Dictionary<string, ToolRegistryEntry>(_entries, StringComparer.Ordinal);
            next[name] = BuildEntry(name, spec, ownerFlow, isBuiltin, privileged);
            _entries = next;
        }

        /// <summary>
        /// 注销工具——热重载/退役同步（从声明面剔除；不存在静默）
        /// </summary>
        /// <param name="name">工具名</param>
        public static void Unregister(string name)
        {
            // 写时复制——同上（读者持旧快照不受影响）；不存在静默
            Dictionary<string, ToolRegistryEntry> next = new Dictionary<string, ToolRegistryEntry>(_entries, StringComparer.Ordinal);
            next.Remove(name);
            _entries = next;
        }

        /// <summary>
        /// 查询工具——按名
        /// </summary>
        /// <param name="name">工具名</param>
        /// <returns>条目（不存在 = null）</returns>
        public static ToolRegistryEntry Find(string name)
        {
            // 读侧局部快照——遍历期间写侧换引用不影响本次读取
            Dictionary<string, ToolRegistryEntry> snapshot = _entries;
            ToolRegistryEntry entry;
            if (snapshot.TryGetValue(name, out entry))
            {
                return entry;
            }
            return null;
        }

        /// <summary>
        /// 全量声明表——按注册序构建（声明面唯一数据源；禁用的剔除）
        /// </summary>
        /// <returns>启用工具声明数组</returns>
        public static ToolSpec[] BuildSpecs()
        {
            // 读侧局部快照——写侧换引用不影响本次遍历（并发读安全）
            Dictionary<string, ToolRegistryEntry> snapshot = _entries;
            List<ToolSpec> list = new List<ToolSpec>();
            foreach (KeyValuePair<string, ToolRegistryEntry> kv in snapshot)
            {
                if (kv.Value.Enabled)
                {
                    list.Add(kv.Value.Spec);
                }
            }
            return list.ToArray();
        }

        /// <summary>
        /// 全量工具名——声明表派生（M2c 名单比对基准）
        /// </summary>
        /// <returns>启用工具名数组</returns>
        public static string[] GetAllNames()
        {
            ToolSpec[] specs = BuildSpecs();
            string[] names = new string[specs.Length];
            for (int i = 0; i < specs.Length; i = i + 1)
            {
                names[i] = specs[i].Name;
            }
            return names;
        }

        /// <summary>
        /// 工具名前缀 → 归属工具组 Flow 名映射（R0.2 工具组拆分同源；未知 = 内置空归属）
        /// </summary>
        /// <param name="name">工具名</param>
        /// <returns>Flow 名（内置 = ""）</returns>
        private static string OwnerFlowFor(string name)
        {
            if (name.StartsWith("text-", StringComparison.Ordinal))
            {
                return "TextCat";
            }
            if (name.StartsWith("mau-", StringComparison.Ordinal))
            {
                return "MauCat";
            }
            if (name.StartsWith("cs-", StringComparison.Ordinal))
            {
                return "CsCat";
            }
            if (name.StartsWith("config-", StringComparison.Ordinal))
            {
                return "ConfigCat";
            }
            if (name.StartsWith("web-", StringComparison.Ordinal))
            {
                return "SearchCat";
            }
            if (name.StartsWith("image-", StringComparison.Ordinal))
            {
                return "VisionCat";
            }
            if (name.StartsWith("temp-", StringComparison.Ordinal))
            {
                return "TempToolCat";
            }
            if (name == "powershell")
            {
                return "PsCat";
            }
            return "";
        }
        /// <summary>
        /// 登记工具组不可用——reload 事务回滚亦失败时调用（A428）：组内工具派发即快速失败，不再等 OA 超时。
        /// </summary>
        /// <param name="group">工具组 Flow 名</param>
        /// <param name="reason">不可用原因</param>
        public static void MarkGroupBroken(string group, string reason)
        {
            if (group == null || group.Length == 0)
            {
                return;
            }
            lock (_brokenGate)
            {
                _brokenGroups[group] = reason == null ? "" : reason;
            }
        }
        /// <summary>
        /// 清除不可用标记——该组 reload 成功后调用（A428）。
        /// </summary>
        /// <param name="group">工具组 Flow 名</param>
        public static void ClearGroupBroken(string group)
        {
            if (group == null || group.Length == 0)
            {
                return;
            }
            lock (_brokenGate)
            {
                _brokenGroups.Remove(group);
            }
        }
        /// <summary>
        /// 查询不可用组——工具派发前判定（A428）。
        /// </summary>
        /// <param name="group">工具组 Flow 名（空 = 内置工具，可用）</param>
        /// <param name="reason">不可用原因（输出；可用时为空串）</param>
        /// <returns>true = 该组不可用</returns>
        public static bool TryGetBrokenGroup(string group, out string reason)
        {
            reason = "";
            if (group == null || group.Length == 0)
            {
                return false;
            }
            lock (_brokenGate)
            {
                string got;
                if (_brokenGroups.TryGetValue(group, out got))
                {
                    reason = got;
                    return true;
                }
            }
            return false;
        }
    }
}