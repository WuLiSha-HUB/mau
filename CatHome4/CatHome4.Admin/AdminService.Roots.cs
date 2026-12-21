using System;
using System.Collections.Generic;
using System.IO;
using System.Text.Json;
using CH4;
using Mau.Runtime;

namespace CatHome4.Admin
{
    /// <summary>
    /// Program 管理端点面分部——受控根固定命名表与写入校验（design-ch4-workspace §三 / design-ch4-cat-admin §十）。
    /// 固定命名根（5 个）：id + note + writable 由系统固定，管理员面只能改 path；其余根自由增删改。
    /// 判定三处同源——服务读面 fixed 标记 / 写入校验 / 前端渲染。
    /// </summary>
    internal static partial class AdminService
    {
        /// <summary>
        /// 固定命名根定义——id / note / writable 三列固定（note ≤20 字）。
        /// </summary>
        internal sealed class FixedRootDef
        {
            /// <summary>根标识（小写）</summary>
            public string Id;

            /// <summary>固定认路注释（≤20 字）</summary>
            public string Note;

            /// <summary>固定读写标志</summary>
            public bool Writable;
        }

        /// <summary>
        /// 固定命名根表——单一真相源（读面标记 / 写面校验 / 前端渲染同源）。
        /// </summary>
        internal static readonly FixedRootDef[] FixedRoots = new FixedRootDef[]
        {
            new FixedRootDef() { Id = "workspace", Note = "系统工作区（必选）", Writable = true },
            new FixedRootDef() { Id = "mau", Note = "Mau 仓库（工具组仓库根）", Writable = true },
            new FixedRootDef() { Id = "mauout", Note = "运行实例部署区（重启目标）", Writable = true },
            new FixedRootDef() { Id = "data", Note = "CH4 应用数据（appdata）", Writable = false },
            new FixedRootDef() { Id = "db", Note = "数据库（Smriti 条目库）", Writable = false }
        };

        // [段1] 归一与判定
        /// <summary>
        /// 根 id 归一——去空白 + 大写转小写（写面统一小写；读面按小写识别）。
        /// </summary>
        /// <param name="id">原始根标识</param>
        /// <returns>归一后标识（空输入返回空串）</returns>
        internal static string NormalizeRootId(string id)
        {
            if (id == null)
            {
                return "";
            }
            return id.Trim().ToLowerInvariant();
        }

        /// <summary>
        /// 根 id 字符集校验——仅小写字母 + 数字（下划线退役；大写由归一化处理）。
        /// </summary>
        /// <param name="id">归一后的根标识</param>
        /// <returns>true=合法</returns>
        internal static bool IsValidRootIdChars(string id)
        {
            if (id == null || id.Length == 0)
            {
                return false;
            }
            for (int i = 0; i < id.Length; i = i + 1)
            {
                char ch = id[i];
                bool ok = (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9');
                if (!ok)
                {
                    return false;
                }
            }
            return true;
        }

        /// <summary>
        /// PS 内置驱动器保留名——PowerShell 会话内建（根 id 重名则 New-PSDrive 失败，根寻址失效）。
        /// 来源：Get-PSDrive 实测并集（5.1 + 7；2026-10-01）；盘符单字母（A-Z）另行判定。
        /// </summary>
        private static readonly string[] ReservedPsDriveNames = new string[]
        {
            "alias", "cert", "env", "function", "hkcu", "hklm", "variable", "wsman", "temp"
        };

        /// <summary>
        /// PS 保留驱动器名判定——固定名（小写比对）或单字母盘符（a-z）。
        /// </summary>
        /// <param name="id">根标识（任意大小写）</param>
        /// <returns>true=保留名（应拒绝）</returns>
        internal static bool IsReservedPsDriveName(string id)
        {
            string norm = NormalizeRootId(id);
            if (norm.Length == 1)
            {
                char ch = norm[0];
                if (ch >= 'a' && ch <= 'z')
                {
                    return true;
                }
            }
            for (int i = 0; i < ReservedPsDriveNames.Length; i = i + 1)
            {
                if (string.Equals(ReservedPsDriveNames[i], norm, StringComparison.Ordinal))
                {
                    return true;
                }
            }
            return false;
        }

        /// <summary>
        /// 固定根定义查找——判定与校验共用。
        /// </summary>
        /// <param name="id">根标识（任意大小写）</param>
        /// <returns>定义；非固定根 null</returns>
        internal static FixedRootDef FindFixedRoot(string id)
        {
            string norm = NormalizeRootId(id);
            for (int i = 0; i < FixedRoots.Length; i = i + 1)
            {
                if (string.Equals(FixedRoots[i].Id, norm, StringComparison.Ordinal))
                {
                    return FixedRoots[i];
                }
            }
            return null;
        }

        // [段2] 写入校验
        /// <summary>
        /// 受控根提交校验——id 字符集（小写字母数字）+ 非 PS 内置驱动器名 + 重名（忽略大小写）+ path 绝对且存在 + 固定根齐备。
        /// 语义：缺任一固定根 → 拒绝（不静默造根）；固定根 note/writable 由系统权威覆盖——提交值不参与判定（存量配置缺 note / 直调 API 传错值一律归一，不构成保存死锁）。
        /// </summary>
        /// <param name="rootsIn">提交条目（Id 须已归一为小写）</param>
        /// <param name="existingPaths">现存根 path 映射（id → path；与提交值等值的存量根跳过存在性校验——目录离线/搬迁不构成改根死锁）</param>
        /// <param name="dataRoot">数据根——路径锁定根（data）的系统值以此为基；空 = 不校验路径</param>
        /// <returns>错误文案（空 = 通过）</returns>
        internal static string ValidateRootsInput(List<WorkspaceRootInput> rootsIn, Dictionary<string, string> existingPaths, string dataRoot)
        {
            List<string> ids = new List<string>();
            for (int i = 0; i < rootsIn.Count; i = i + 1)
            {
                WorkspaceRootInput input = rootsIn[i];
                if (input.Id.Length == 0)
                {
                    return "roots[" + i.ToString() + "] id 为空";
                }
                if (!IsValidRootIdChars(input.Id))
                {
                    return "roots[" + i.ToString() + "] id 非法（仅小写字母/数字）: " + input.Id;
                }
                if (IsReservedPsDriveName(input.Id))
                {
                    return "roots[" + i.ToString() + "] id 与 PowerShell 内置驱动器同名（ps 根寻址会失效）: " + input.Id;
                }
                bool dup = false;
                for (int k = 0; k < ids.Count; k = k + 1)
                {
                    if (string.Equals(ids[k], input.Id, StringComparison.OrdinalIgnoreCase))
                    {
                        dup = true;
                        break;
                    }
                }
                if (dup)
                {
                    return "roots id 重复（大小写不敏感）: " + input.Id;
                }
                ids.Add(input.Id);
                if (input.Path.Length == 0)
                {
                    return "roots[" + i.ToString() + "] path 为空";
                }
                if (!Path.IsPathRooted(input.Path))
                {
                    return "roots[" + i.ToString() + "] path 非绝对路径: " + input.Path;
                }
                if (!Directory.Exists(input.Path))
                {
                    // 存量容留——与现存同 id 根 path 等值（规范化后）时不要求可达：目录离线/搬迁后仍可原样提交以移除或改路径
                    string oldPath = null;
                    if (existingPaths != null)
                    {
                        existingPaths.TryGetValue(input.Id, out oldPath);
                    }
                    bool retained = oldPath != null && oldPath.Length > 0 && string.Equals(Mau.Runtime.WorkspaceConfig.NormalizeRoot(input.Path), Mau.Runtime.WorkspaceConfig.NormalizeRoot(oldPath), StringComparison.OrdinalIgnoreCase);
                    if (!retained)
                    {
                        return "roots[" + i.ToString() + "] 目录不存在: " + input.Path;
                    }
                }
                FixedRootDef def = FindFixedRoot(input.Id);
                if (def != null)
                {
                    // 固定列系统权威——note / writable 取定义值（不以提交值为准）；存量配置缺 note、直调 API 传错值一律归一，不构成保存死锁
                    input.Note = def.Note;
                    input.Writable = def.Writable;
                    // A273 / A321——仅 data 的 path 由系统计算，提交值不同即拒绝（不做静默覆盖：改了要让人知道改不成）；db 自 A321 起不锁 path，提交值即权威
                    string lockedPath = ResolveFixedRootPath(def.Id, dataRoot);
                    if (lockedPath.Length > 0)
                    {
                        if (!string.Equals(Mau.Runtime.WorkspaceConfig.NormalizeRoot(input.Path), Mau.Runtime.WorkspaceConfig.NormalizeRoot(lockedPath), StringComparison.OrdinalIgnoreCase))
                        {
                            return "系统根 " + def.Id + " 的路径固定为 " + Mau.Runtime.WorkspaceConfig.NormalizeRoot(lockedPath) + "，不可修改";
                        }
                        input.Path = lockedPath;
                    }
                }
            }
            for (int f = 0; f < FixedRoots.Length; f = f + 1)
            {
                bool found = false;
                for (int k = 0; k < ids.Count; k = k + 1)
                {
                    if (string.Equals(ids[k], FixedRoots[f].Id, StringComparison.OrdinalIgnoreCase))
                    {
                        found = true;
                        break;
                    }
                }
                if (!found)
                {
                    return "缺少系统根 " + FixedRoots[f].Id + "（固定命名根不可移除）";
                }
            }
            return "";
        }

        // [段3] db 根自愈与落盘出口
        /// <summary>
        /// db 受控根自愈（A266 / A321）——缺 db 根时按默认值补建（内存与 workspace.json 一并就位）；已有条目一律尊重现值，不改写路径。
        /// 语义：幂等——已就位返回空串；A321 起 path 可配置（莎 2026-11-09 定），默认 &lt;数据根&gt;/db（与 data 根并列、不进 Data 目录，只读，仅供库工具寻路）。
        /// 🔴 失败具名返回（不静默）：目录建不出来整个动作中止；落盘失败时内存已就位，返回值说明分叉。
        /// </summary>
        /// <param name="workspace">已加载的受控根配置（就地更新 Roots 数组）</param>
        /// <param name="dataRoot">数据根（三级锚定的父级）</param>
        /// <returns>动作说明（空 = 无需动作；非空 = 已发生的动作或失败原因）</returns>
        internal static string EnsureDbRoot(WorkspaceConfig workspace, string dataRoot)
        {
            if (workspace == null)
            {
                return "db 根自愈跳过：受控根配置未加载";
            }
            FixedRootDef def = FindFixedRoot("db");
            if (def == null)
            {
                return "db 根自愈跳过：固定根表未登记 db（实现缺陷）";
            }
            if (dataRoot == null || dataRoot.Length == 0)
            {
                return "db 根自愈跳过：数据根缺失";
            }
            // [段1] 既有条目带路径——尊重现值（A321：path 可配置，自愈只保目录可达，不改写路径）
            int existing = -1;
            for (int i = 0; i < workspace.Roots.Length; i = i + 1)
            {
                if (string.Equals(workspace.Roots[i].Id, "db", StringComparison.OrdinalIgnoreCase))
                {
                    existing = i;
                    break;
                }
            }
            if (existing >= 0)
            {
                string currentPath = workspace.Roots[existing].Path;
                if (currentPath != null && currentPath.Length > 0)
                {
                    string curNorm = "";
                    try
                    {
                        curNorm = WorkspaceConfig.NormalizeRoot(currentPath);
                    }
                    catch (Exception ex)
                    {
                        return "db 根路径非法（归一失败，拒绝覆盖）: " + currentPath + " | " + ex.Message;
                    }
                    try
                    {
                        Directory.CreateDirectory(curNorm);
                    }
                    catch (Exception ex)
                    {
                        return "db 根目录创建失败：" + curNorm + " | " + ex.Message;
                    }
                    return "";
                }
            }
            // [段2] 补默认值前先查磁盘原文——已配置但加载期被跳过（不可达）时不覆盖用户配置
            string wsPath = Path.Combine(dataRoot, "Data", "config", "workspace.json");
            string diskErr = "";
            string diskPath = ReadDbRootPathOnDisk(wsPath, out diskErr);
            if (diskErr.Length > 0)
            {
                return "db 根自愈中止：" + diskErr;
            }
            if (diskPath.Length > 0)
            {
                return "db 根路径不可达（保留磁盘配置，不覆盖）: " + diskPath + "——请修正路径后重启";
            }
            // [段3] 条目缺失或路径为空——按默认值 <数据根>/db 补建并入落盘（与 data 根并列，不进 Data 目录）
            string dbPath = Path.Combine(dataRoot, "db");
            try
            {
                Directory.CreateDirectory(dbPath);
            }
            catch (Exception ex)
            {
                return "db 根目录创建失败：" + dbPath + " | " + ex.Message;
            }
            string dbNorm = WorkspaceConfig.NormalizeRoot(dbPath);
            List<WorkspaceConfig.RootEntry> entries = new List<WorkspaceConfig.RootEntry>();
            for (int i = 0; i < workspace.Roots.Length; i = i + 1)
            {
                if (string.Equals(workspace.Roots[i].Id, "db", StringComparison.OrdinalIgnoreCase))
                {
                    continue;
                }
                entries.Add(workspace.Roots[i]);
            }
            WorkspaceConfig.RootEntry dbEntry = new WorkspaceConfig.RootEntry();
            dbEntry.Id = def.Id;
            dbEntry.Path = dbNorm;
            dbEntry.Writable = def.Writable;
            dbEntry.Note = def.Note;
            entries.Add(dbEntry);
            workspace.Roots = entries.ToArray();
            // 落盘面——以磁盘原文为基并入 db（加载会跳过不可达根，全量回写会静默丢根）
            string writeErr = MergeFixedRootIntoWorkspace(wsPath, dbEntry, "db");
            if (writeErr.Length > 0)
            {
                return "db 根已补入内存，但 workspace.json 写回失败：" + writeErr;
            }
            return "db 根已补建：" + dbNorm + "（只读）";
        }
        /// <summary>
        /// 磁盘 workspace.json 中已登记的 db 根路径（A321）——区分「从未配置」与「已配置但加载期被跳过（不可达）」。
        /// 用途：路径可配后，内存 roots 缺失不再等价于「未配置」——不可达根会在加载期被过滤，据内存补默认值会覆盖用户配置。
        /// </summary>
        /// <param name="wsPath">workspace.json 绝对路径</param>
        /// <param name="error">错误文案（非空 = 读取失败，调用方不得覆盖磁盘）</param>
        /// <returns>磁盘上的 db 路径（空串 = 未配置或条目无 path）</returns>
        private static string ReadDbRootPathOnDisk(string wsPath, out string error)
        {
            error = "";
            if (!File.Exists(wsPath))
            {
                return "";
            }
            string found = "";
            try
            {
                using (JsonDocument doc = JsonUtil.ParseStrict(File.ReadAllText(wsPath)))
                {
                    JsonElement rootsEl;
                    if (doc.RootElement.TryGetProperty("roots", out rootsEl) && rootsEl.ValueKind == JsonValueKind.Array)
                    {
                        for (int i = 0; i < rootsEl.GetArrayLength(); i = i + 1)
                        {
                            JsonElement item = rootsEl[i];
                            string id = "";
                            JsonElement idEl;
                            if (item.ValueKind == JsonValueKind.Object && item.TryGetProperty("id", out idEl) && idEl.ValueKind == JsonValueKind.String)
                            {
                                id = idEl.GetString();
                            }
                            if (!string.Equals(NormalizeRootId(id), "db", StringComparison.OrdinalIgnoreCase))
                            {
                                continue;
                            }
                            JsonElement pathEl;
                            if (item.ValueKind == JsonValueKind.Object && item.TryGetProperty("path", out pathEl) && pathEl.ValueKind == JsonValueKind.String)
                            {
                                found = pathEl.GetString();
                            }
                            break;
                        }
                    }
                }
            }
            catch (Exception ex)
            {
                error = "workspace.json 读取失败（拒绝覆盖）: " + ex.Message;
                return "";
            }
            if (found == null)
            {
                return "";
            }
            return found;
        }

        /// <summary>
        /// 把固定根并入 workspace.json 磁盘原文——其余根条目与 inject 段原样保留，原子写。
        /// 不以加载后的内存 roots 为基：加载会跳过不可达根，全量回写会静默丢根。
        /// </summary>
        /// <param name="wsPath">workspace.json 绝对路径</param>
        /// <param name="dbEntry">待并入的固定根条目</param>
        /// <param name="rootId">固定根标识（同 id 旧条目被剔除后追加新条目）</param>
        /// <returns>错误文案（空 = 成功）</returns>
        private static string MergeFixedRootIntoWorkspace(string wsPath, WorkspaceConfig.RootEntry dbEntry, string rootId)
        {
            List<string> rootItems = new List<string>();
            string injectJson = "[]";
            if (File.Exists(wsPath))
            {
                try
                {
                    using (JsonDocument old = JsonUtil.ParseStrict(File.ReadAllText(wsPath)))
                    {
                        JsonElement injectEl;
                        if (old.RootElement.TryGetProperty("inject", out injectEl))
                        {
                            injectJson = injectEl.GetRawText();
                        }
                        JsonElement rootsEl;
                        if (old.RootElement.TryGetProperty("roots", out rootsEl) && rootsEl.ValueKind == JsonValueKind.Array)
                        {
                            for (int i = 0; i < rootsEl.GetArrayLength(); i = i + 1)
                            {
                                JsonElement item = rootsEl[i];
                                string id = "";
                                JsonElement idEl;
                                if (item.ValueKind == JsonValueKind.Object && item.TryGetProperty("id", out idEl) && idEl.ValueKind == JsonValueKind.String)
                                {
                                    id = idEl.GetString();
                                }
                                if (string.Equals(NormalizeRootId(id), rootId, StringComparison.OrdinalIgnoreCase))
                                {
                                    continue;
                                }
                                rootItems.Add(item.GetRawText());
                            }
                        }
                    }
                }
                catch (Exception ex)
                {
                    return "workspace.json 读取失败（拒绝覆盖）: " + ex.Message;
                }
            }
            rootItems.Add(JsonUtil.Object(("id", dbEntry.Id), ("path", dbEntry.Path.Replace('\\', '/')), ("writable", dbEntry.Writable), ("note", dbEntry.Note)));
            string wsJson = JsonUtil.Object(("roots", JsonUtil.RawArray(rootItems.ToArray())), ("inject", JsonUtil.Raw(injectJson)));
            try
            {
                ConfigStore.AtomicWrite(wsPath, wsJson);
            }
            catch (Exception ex)
            {
                return "落盘失败: " + ex.Message;
            }
            return "";
        }

        // [段3b] 路径锁定根（A273 / A321 收窄）——仅 data 的 path 由系统计算，配置、前端、API 均不可改（莎 2026-10-20 定）；
        // db 自 A321 起 path 可配置（莎 2026-11-09 定）——默认 <数据根>/db，已配置值自愈不覆盖
        /// <summary>
        /// 路径锁定根的系统值——仅 data = 数据根下的 Data 目录；其余根（含 db）返回空串（不锁路径）。
        /// db 自 A321 起 path 可配置（莎 2026-11-09 定），默认值由 EnsureDbRoot 提供。
        /// </summary>
        /// <param name="id">根标识（任意大小写）</param>
        /// <param name="dataRoot">数据根绝对路径</param>
        /// <returns>系统路径；未锁定根或数据根缺失返回空串</returns>
        internal static string ResolveFixedRootPath(string id, string dataRoot)
        {
            if (dataRoot == null || dataRoot.Length == 0)
            {
                return "";
            }
            string norm = NormalizeRootId(id);
            if (string.Equals(norm, "data", StringComparison.Ordinal))
            {
                return Path.Combine(dataRoot, "Data");
            }
            return "";
        }

        /// <summary>
        /// 固定根全量校准（A273 / A321）——data 归到系统值（缺则补、偏差则校准）；db 缺则按默认值补建、已有则尊重现值（不改写路径）；内存与磁盘一并就位。
        /// 失败具名返回（不静默）；多条动作以「；」分隔。
        /// </summary>
        /// <param name="workspace">已加载的受控根配置（就地更新 Roots 数组）</param>
        /// <param name="dataRoot">数据根（三级锚定）</param>
        /// <returns>动作说明（空 = 无需动作；非空 = 已发生的动作或失败原因）</returns>
        internal static string EnsureFixedRoots(WorkspaceConfig workspace, string dataRoot)
        {
            string dbNote = EnsureDbRoot(workspace, dataRoot);
            string dataNote = EnsureDataRoot(workspace, dataRoot);
            if (dbNote.Length == 0)
            {
                return dataNote;
            }
            if (dataNote.Length == 0)
            {
                return dbNote;
            }
            return dbNote + "；" + dataNote;
        }

        /// <summary>
        /// data 根校准——固定为数据根本身（与 db 根同规：缺则补、偏差则写回系统值）。
        /// </summary>
        /// <param name="workspace">已加载的受控根配置（就地更新 Roots 数组）</param>
        /// <param name="dataRoot">数据根</param>
        /// <returns>动作说明（空 = 无需动作）</returns>
        private static string EnsureDataRoot(WorkspaceConfig workspace, string dataRoot)
        {
            if (workspace == null)
            {
                return "";
            }
            FixedRootDef def = FindFixedRoot("data");
            if (def == null)
            {
                return "data 根校准跳过：固定根表未登记 data（实现缺陷）";
            }
            string wantNorm = "";
            try
            {
                wantNorm = WorkspaceConfig.NormalizeRoot(ResolveFixedRootPath("data", dataRoot));
            }
            catch (Exception ex)
            {
                return "data 根校准跳过：数据根路径非法 | " + ex.Message;
            }
            if (wantNorm.Length == 0)
            {
                return "data 根校准跳过：数据根未解析";
            }
            int existing = -1;
            for (int i = 0; i < workspace.Roots.Length; i = i + 1)
            {
                if (string.Equals(workspace.Roots[i].Id, "data", StringComparison.OrdinalIgnoreCase))
                {
                    existing = i;
                    break;
                }
            }
            if (existing >= 0)
            {
                string oldNorm = "";
                try
                {
                    oldNorm = WorkspaceConfig.NormalizeRoot(workspace.Roots[existing].Path);
                }
                catch (Exception)
                {
                    oldNorm = "";
                }
                if (string.Equals(oldNorm, wantNorm, StringComparison.OrdinalIgnoreCase))
                {
                    return "";
                }
            }
            List<WorkspaceConfig.RootEntry> entries = new List<WorkspaceConfig.RootEntry>();
            for (int i = 0; i < workspace.Roots.Length; i = i + 1)
            {
                if (string.Equals(workspace.Roots[i].Id, "data", StringComparison.OrdinalIgnoreCase))
                {
                    continue;
                }
                entries.Add(workspace.Roots[i]);
            }
            WorkspaceConfig.RootEntry entry = new WorkspaceConfig.RootEntry();
            entry.Id = def.Id;
            entry.Path = wantNorm;
            entry.Writable = def.Writable;
            entry.Note = def.Note;
            entries.Add(entry);
            workspace.Roots = entries.ToArray();
            string wsPath = Path.Combine(dataRoot, "Data", "config", "workspace.json");
            string writeErr = MergeFixedRootIntoWorkspace(wsPath, entry, "data");
            if (writeErr.Length > 0)
            {
                return "data 根已校准到内存，但 workspace.json 写回失败：" + writeErr;
            }
            return "data 根已校准：" + wantNorm + "（只读）";
        }

        /// <summary>
        /// 受控根落盘——roots 全量写回 workspace.json（保留 inject 段；原子写）。
        /// 单一写出口：管理端点保存与 db 根自愈共用（避免两套写路径分叉）。
        /// </summary>
        /// <param name="wsPath">workspace.json 绝对路径</param>
        /// <param name="rootsIn">待写入根条目（Id 已归一）</param>
        /// <returns>错误文案（空 = 成功）</returns>
        private static string WriteWorkspaceRoots(string wsPath, List<WorkspaceRootInput> rootsIn)
        {
            string injectJson = "[]";
            if (File.Exists(wsPath))
            {
                try
                {
                    using (JsonDocument old = JsonUtil.ParseStrict(File.ReadAllText(wsPath)))
                    {
                        JsonElement injectEl;
                        if (old.RootElement.TryGetProperty("inject", out injectEl))
                        {
                            injectJson = injectEl.GetRawText();
                        }
                    }
                }
                catch (Exception ex)
                {
                    // 读不出旧 inject 即拒绝覆盖——覆盖会静默丢掉注入清单
                    return "注入清单读取失败（拒绝覆盖，避免丢 inject）: " + ex.Message;
                }
            }
            System.Collections.Generic.List<string> rootItems = new System.Collections.Generic.List<string>();
            for (int i = 0; i < rootsIn.Count; i++)
            {
                WorkspaceRootInput input = rootsIn[i];
                // 路径锁定根兜底——即便绕过校验入口，落盘值仍取系统路径（真相源 = ResolveFixedRootPath）
                string lockedPath = ResolveFixedRootPath(input.Id, _dataRoot);
                string norm = WorkspaceConfig.NormalizeRoot(lockedPath.Length > 0 ? lockedPath : input.Path);
                if (input.Note.Length > 0)
                {
                    rootItems.Add(JsonUtil.Object(("id", input.Id), ("path", norm.Replace('\\', '/')), ("writable", input.Writable), ("note", input.Note)));
                }
                else
                {
                    rootItems.Add(JsonUtil.Object(("id", input.Id), ("path", norm.Replace('\\', '/')), ("writable", input.Writable)));
                }
            }
            string wsJson = JsonUtil.Object(("roots", JsonUtil.RawArray(rootItems.ToArray())), ("inject", JsonUtil.Raw(injectJson)));
            try
            {
                ConfigStore.AtomicWrite(wsPath, wsJson);
            }
            catch (Exception ex)
            {
                return "落盘失败: " + ex.Message;
            }
            return "";
        }
        /// <summary>
        /// 组回执通知投递——派单方显式要求回执（origin 第五段）时，把目标猫的回执投递回派单方会话。
        /// 投递 origin 留空：通知轮不产生二次回执（防猫间互相唤醒的环）。
        /// </summary>
        /// <param name="group">组名</param>
        /// <param name="targetKey">派单方猫 key</param>
        /// <param name="seq">被回执的派单 seq</param>
        /// <param name="body">目标猫本轮最终回复全文</param>
        internal static void DeliverGroupReceipt(string group, string targetKey, string seq, string body)
        {
            CatHostService.CatEntry cat = CatHostService.FindDeliveryCat(targetKey);
            if (cat == null || cat.Session == null)
            {
                LogStore.Add("CatHome4", 2, "组回执通知跳过（派单方未运行）: " + group + " | " + targetKey, "GROUP");
                return;
            }
            string content = "[来自组:" + group + "] #" + seq + " 回执\n" + body;
            if (!cat.Session.PostUserMessage(content, "user", "", ""))
            {
                // 停机窗口（host_restart_state=requested）拒收——事实不丢：转延迟队列待重投（落盘跨重启，重启后由
                // 新宿主 Load + PumpDelays 以 sys 通道补投；登记失败也在日志里出声）
                string addResult = DelayQueue.Add(targetKey, content, "group-receipt", DelayQueue.Now());
                LogStore.Add("CatHome4", 2, "组回执通知未受理 → 已转待重投: " + group + " | " + targetKey + " | " + addResult, "GROUP");
            }
        }
        /// <summary>
        /// 受限工具名单（硬编码，非配置）——任何写入路径都不得把这些工具「赋予」目标猫。
        /// 第一批（莎 2026-11-09）：group-catcfg-set（组内配置写）/ group-newsession（会话销毁）。
        /// 语义边界：只拦「新增」——现值已持有的保留（否则一次无关字段保存就会静默夺权）。
        /// </summary>
        internal static readonly string[] BlockedToolNames = new string[] { "group-catcfg-set", "group-newsession" };
        /// <summary>
        /// 受限工具名判定。
        /// </summary>
        /// <param name="name">工具名</param>
        /// <returns>true=在受限名单内</returns>
        internal static bool IsBlockedToolName(string name)
        {
            return ContainsToolName(BlockedToolNames, name);
        }
        /// <summary>
        /// 工具名单串拆分——逗号 / 空白分隔去空项（写面与「现值持有」判定同一口径）。
        /// </summary>
        /// <param name="raw">名单原始串</param>
        /// <returns>工具名数组（空串 → 空数组）</returns>
        internal static string[] SplitToolNameList(string raw)
        {
            if (raw == null || raw.Trim().Length == 0)
            {
                return new string[0];
            }
            return raw.Split(new char[] { ',', ' ', '\t' }, StringSplitOptions.RemoveEmptyEntries);
        }
        /// <summary>
        /// 全量授予面——受限名单工具不参与「全量」授予（只可经显式持有保留）。
        /// 消费面：ResolveConfigurableNames 的通配（"*"）与 ValidateToolNames 的通配授予。
        /// </summary>
        /// <returns>可配置工具名数组（已剔除受限名）</returns>
        internal static string[] FallbackConfigurableNames()
        {
            string[] all = GetConfigurableToolNames();
            List<string> list = new List<string>();
            for (int i = 0; i < all.Length; i = i + 1)
            {
                if (!IsBlockedToolName(all[i]))
                {
                    list.Add(all[i]);
                }
            }
            return list.ToArray();
        }
        /// <summary>
        /// 工具名单写时校验（含受限名单）——池外剔除（removed）+ 受限工具剔除（blocked，限「现值未持有」）。
        /// A132 剔除出声——两类被剔名单随身带回，调用方在回执面报告，同时记日志（失败必须可见）。
        /// </summary>
        /// <param name="raw">待写入工具名单原始串</param>
        /// <param name="existingNames">该猫现值工具名（null=严格模式——受限工具一律剔除）</param>
        /// <param name="removed">池外被剔名字（输出）</param>
        /// <param name="blocked">受限被剔名字（输出）</param>
        /// <returns>过滤后逗号清单（空串=零工具——空选语义）</returns>
        internal static string ValidateToolNames(string raw, string[] existingNames, out string[] removed, out string[] blocked)
        {
            removed = new string[0];
            blocked = new string[0];
            if (raw == null || raw.Trim().Length == 0)
            {
                return "";
            }
            string[] all = GetConfigurableToolNames();
            string[] parts = SplitToolNameList(raw);
            List<string> names = new List<string>();
            List<string> dropped = new List<string>();
            List<string> denied = new List<string>();
            for (int i = 0; i < parts.Length; i = i + 1)
            {
                string name = parts[i].Trim();
                if (name == "*")
                {
                    // 通配 = 全量授予——受限工具不参与（与全量授予同口径）
                    string[] wide = FallbackConfigurableNames();
                    names.Clear();
                    for (int j = 0; j < wide.Length; j = j + 1)
                    {
                        names.Add(wide[j]);
                    }
                    continue;
                }
                if (!ContainsToolName(all, name))
                {
                    dropped.Add(name);
                    continue;
                }
                if (IsBlockedToolName(name) && (existingNames == null || !ContainsToolName(existingNames, name)))
                {
                    denied.Add(name);
                    continue;
                }
                if (!ContainsToolName(names.ToArray(), name))
                {
                    names.Add(name);
                }
            }
            if (dropped.Count > 0)
            {
                removed = dropped.ToArray();
                LogStore.Add("CatHome4", 2, "工具名单写时剔除 " + dropped.Count.ToString() + " 个池外工具名：" + string.Join(",", dropped.ToArray()) + "（工具池中不存在——名单以池为准）", "CONFIG");
            }
            if (denied.Count > 0)
            {
                blocked = denied.ToArray();
                LogStore.Add("CatHome4", 2, "工具名单写时剔除 " + denied.Count.ToString() + " 个受限工具名：" + string.Join(",", denied.ToArray()) + "（受限名单硬编码——不可经工具赋予）", "CONFIG");
            }
            return string.Join(",", names.ToArray());
        }
    }
}
