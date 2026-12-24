using System;
using System.Collections.Generic;
using System.IO;
using System.Text;
using System.Text.Json;
using Mau.Runtime;

namespace CH4
{
    /// <summary>
    /// 会话持久化协作者（A488 · R3d）——自 ChatSession 抽出的落盘面：
    /// 会话元数据（落点解析 / 读 / 写）· 待处理消息队列（pending_&lt;catKey&gt;.json 读写）· timeback 作用域归档（目录解析 / 写档）。
    /// 状态映射（字段 ↔ DTO）留在 ChatSession；本类只管落点与 IO——失败出声不阻断。
    /// </summary>
    internal sealed class SessionPersistence
    {
        /// <summary>对外依赖集合——元数据路径 / timeback 归档目录两个提供者 + pending 目录</summary>
        private readonly ChatSessionServices _services;

        /// <summary>会话标识读取（元数据路径寻址——构造期已定，调用时点取值）</summary>
        private readonly Func<string> _idProvider;

        /// <summary>猫 key 读取（pending 文件名 / timeback 归档目录寻址——SetCatKey 后就位）</summary>
        private readonly Func<string> _catKeyProvider;

        /// <summary>元数据落盘器——按 Provider 路径构造（空 Provider = 不持久化）</summary>
        private SessionMetaStore _metaStore;

        /// <summary>元数据落盘器解析标志——区分「未解析」与「解析后为空」</summary>
        private bool _metaStoreResolved;

        /// <summary>timeback 归档实例——懒建（首次使用时按本猫路径构造）</summary>
        private TimebackArchive _timebackArchive;

        /// <summary>
        /// 建立持久化协作者——依赖显式注入。
        /// </summary>
        /// <param name="services">对外依赖集合</param>
        /// <param name="idProvider">会话标识读取（元数据路径寻址）</param>
        /// <param name="catKeyProvider">猫 key 读取（pending / timeback 归档寻址）</param>
        public SessionPersistence(ChatSessionServices services, Func<string> idProvider, Func<string> catKeyProvider)
        {
            _services = services == null ? new ChatSessionServices() : services;
            _idProvider = idProvider;
            _catKeyProvider = catKeyProvider;
        }

        /// <summary>会话标识——调用时点取值</summary>
        private string Id
        {
            get
            {
                string id = _idProvider == null ? "" : _idProvider();
                return id == null ? "" : id;
            }
        }

        /// <summary>猫 key——调用时点取值</summary>
        private string CatKey
        {
            get
            {
                string key = _catKeyProvider == null ? "" : _catKeyProvider();
                return key == null ? "" : key;
            }
        }

        /// <summary>元数据落盘面是否可用——未接线 / 路径为空 = false（调用方免做无谓映射）</summary>
        public bool HasMetaStore
        {
            get
            {
                return ResolveMetaStore() != null;
            }
        }

        /// <summary>读取会话元数据——未接线 / 文件缺失 / 损坏 = null（调用方走首建）</summary>
        /// <returns>元数据；不可用 = null</returns>
        public SessionMeta LoadMeta()
        {
            SessionMetaStore store = ResolveMetaStore();
            if (store == null)
            {
                return null;
            }
            return store.Load();
        }

        /// <summary>写入会话元数据——覆盖式原子写；未接线 = 零动作</summary>
        /// <param name="meta">元数据快照</param>
        public void SaveMeta(SessionMeta meta)
        {
            SessionMetaStore store = ResolveMetaStore();
            if (store == null)
            {
                return;
            }
            store.Save(meta);
        }

        /// <summary>元数据落盘器解析——按 Provider 路径构造（一次解析缓存；Provider 空 = 不持久化）</summary>
        /// <returns>落盘器；未接线 = null</returns>
        private SessionMetaStore ResolveMetaStore()
        {
            if (_metaStoreResolved)
            {
                return _metaStore;
            }
            _metaStoreResolved = true;
            // [段1] 提供者 / 标识缺失——不持久化（null 缓存）
            if (_services.SessionMetaPathProvider == null || Id.Length == 0)
            {
                return null;
            }
            // [段2] 路径解析——空串 = 不持久化
            string path = _services.SessionMetaPathProvider(Id);
            if (path == null || path.Length == 0)
            {
                return null;
            }
            // [段3] 构造落盘器并缓存
            _metaStore = new SessionMetaStore(path);
            return _metaStore;
        }

        /// <summary>
        /// 从磁盘加载本会话待处理消息——落盘序返回（文件缺失 = 空列表；损坏记 WARN 出声，按空队列处理）。
        /// </summary>
        /// <param name="maxSeq">出参：落盘最大入队序号（-1 = 无条目——调用方据此续接序号计数器）</param>
        /// <returns>待处理消息清单（落盘序）</returns>
        public List<ChatSession.PendingMessage> LoadPending(out long maxSeq)
        {
            maxSeq = -1;
            List<ChatSession.PendingMessage> list = new List<ChatSession.PendingMessage>();
            // [段1] 落点——未配置 / 文件不存在即空列表（静默跳过是既有语义）
            string path = PendingFilePath();
            if (path.Length == 0 || !File.Exists(path))
            {
                return list;
            }
            try
            {
                // [段2] 读面——空文件即空列表
                string json = File.ReadAllText(path);
                if (json.Length == 0)
                {
                    return list;
                }
                using (JsonDocument doc = JsonUtil.ParseStrict(json))
                {
                    JsonElement entriesEl;
                    if (!doc.RootElement.TryGetProperty("entries", out entriesEl) || entriesEl.ValueKind != JsonValueKind.Array)
                    {
                        return list;
                    }
                    // [段3] 逐条还原——缺省来源回落 user；记最大序号
                    int count = entriesEl.GetArrayLength();
                    for (int i = 0; i < count; i = i + 1)
                    {
                        JsonElement e = entriesEl[i];
                        ChatSession.PendingMessage msg = new ChatSession.PendingMessage();
                        msg.Content = PendingElemStr(e, "content");
                        msg.Source = PendingElemStr(e, "source");
                        msg.ImagesJson = PendingElemStr(e, "imagesJson");
                        msg.Origin = PendingElemStr(e, "origin");
                        msg.Seq = PendingElemLong(e, "seq");
                        if (msg.Source.Length == 0)
                        {
                            msg.Source = "user";
                        }
                        list.Add(msg);
                        if (msg.Seq > maxSeq)
                        {
                            maxSeq = msg.Seq;
                        }
                    }
                }
                LogStore.Add("CatHome4", 1, "待处理消息恢复: cat=" + CatKey + " | 载入 " + list.Count.ToString() + " 条", "PENDING");
            }
            catch (Exception ex)
            {
                // [段4] 损坏出声——按空队列处理（不抛）
                LogStore.Add("CatHome4", 2, "待处理消息恢复失败（按空队列处理）: cat=" + CatKey + " | " + ex.Message, "PENDING");
                list.Clear();
                maxSeq = -1;
            }
            return list;
        }

        /// <summary>
        /// 待处理消息落盘——原子写（临时文件 + 覆盖移动）；失败不抛（记 ERR 出声）；目录为空零动作。
        /// </summary>
        /// <param name="messages">待处理消息清单（任意序——本方法按入队序号升序落盘）</param>
        public void SavePending(IEnumerable<ChatSession.PendingMessage> messages)
        {
            string path = PendingFilePath();
            if (path.Length == 0)
            {
                return;
            }
            try
            {
                // [段1] 排序 + 条目 JSON
                List<ChatSession.PendingMessage> list = new List<ChatSession.PendingMessage>(messages);
                list.Sort(ComparePendingBySeq);
                List<string> items = new List<string>();
                for (int i = 0; i < list.Count; i = i + 1)
                {
                    items.Add(JsonUtil.Object(
                        ("content", list[i].Content),
                        ("source", list[i].Source),
                        ("imagesJson", list[i].ImagesJson),
                        ("origin", list[i].Origin),
                        ("seq", list[i].Seq)));
                }
                // [段2] 原子写——临时文件 + 覆盖移动
                string json = JsonUtil.Object(("entries", JsonUtil.RawArray(items.ToArray())));
                Directory.CreateDirectory(_services.PendingStoreDir);
                string tmp = path + ".tmp";
                File.WriteAllText(tmp, json);
                File.Move(tmp, path, true);
            }
            catch (Exception ex)
            {
                LogStore.Add("CatHome4", 3, "待处理消息落盘失败: cat=" + CatKey + " | " + ex.Message, "PENDING");
            }
        }

        /// <summary>本会话 pending 落盘文件路径——非法文件名字符净化为 `_`（目录为空返回空串）</summary>
        /// <returns>落盘文件绝对路径（空 = 不落盘）</returns>
        private string PendingFilePath()
        {
            if (_services.PendingStoreDir.Length == 0)
            {
                return "";
            }
            string catKey = CatKey;
            StringBuilder sb = new StringBuilder();
            char[] bad = Path.GetInvalidFileNameChars();
            for (int i = 0; i < catKey.Length; i = i + 1)
            {
                bool hit = false;
                for (int j = 0; j < bad.Length; j = j + 1)
                {
                    if (catKey[i] == bad[j])
                    {
                        hit = true;
                        break;
                    }
                }
                if (hit)
                {
                    sb.Append('_');
                }
                else
                {
                    sb.Append(catKey[i]);
                }
            }
            return Path.Combine(_services.PendingStoreDir, "pending_" + sb.ToString() + ".json");
        }

        /// <summary>待处理消息合并排序键——入队序号升序（到达序）。</summary>
        /// <param name="a">条目 A</param>
        /// <param name="b">条目 B</param>
        /// <returns>比较结果</returns>
        public static int ComparePendingBySeq(ChatSession.PendingMessage a, ChatSession.PendingMessage b)
        {
            return a.Seq.CompareTo(b.Seq);
        }

        /// <summary>JSON 对象取字符串字段（缺失 / 非字符串返回空串）。</summary>
        /// <param name="e">对象元素</param>
        /// <param name="name">字段名</param>
        /// <returns>字段值（无则空串）</returns>
        private static string PendingElemStr(JsonElement e, string name)
        {
            if (e.ValueKind != JsonValueKind.Object)
            {
                return "";
            }
            JsonElement v;
            if (!e.TryGetProperty(name, out v) || v.ValueKind != JsonValueKind.String)
            {
                return "";
            }
            string s = v.GetString();
            if (s == null)
            {
                return "";
            }
            return s;
        }

        /// <summary>JSON 对象取长整数字段（缺失 / 非数字返回 0）。</summary>
        /// <param name="e">对象元素</param>
        /// <param name="name">字段名</param>
        /// <returns>字段值（无则 0）</returns>
        private static long PendingElemLong(JsonElement e, string name)
        {
            if (e.ValueKind != JsonValueKind.Object)
            {
                return 0;
            }
            JsonElement v;
            if (!e.TryGetProperty(name, out v) || v.ValueKind != JsonValueKind.Number)
            {
                return 0;
            }
            long n;
            if (!v.TryGetInt64(out n))
            {
                return 0;
            }
            return n;
        }

        /// <summary>
        /// 写出 timeback 作用域归档——一次回收一个文件（A104）：首行 meta + 该猫 info 快照 + 被删前文消息。
        /// 归档不可用（目录未接线 / 解析为空）= 出声不落档；失败不阻断回收。
        /// </summary>
        /// <param name="record">归档记录（首行 meta 数据源）</param>
        /// <param name="infoJson">info 快照 JSON（空=不写该行）</param>
        /// <param name="removedMessages">被删前文消息（原序）</param>
        /// <returns>true=已落盘</returns>
        public bool WriteTimebackArchive(TimebackScopeRecord record, string infoJson, List<LlmMessage> removedMessages)
        {
            TimebackArchive archive = ResolveTimebackArchive();
            if (archive == null)
            {
                return false;
            }
            string path = "";
            bool ok = archive.WriteScopeFile(record, infoJson, removedMessages.ToArray(), out path);
            if (ok)
            {
                LogStore.Add("CatHome4", 1, "timeback #" + record.Id.ToString() + " 归档落档: " + path, "TIMEBACK");
            }
            return ok;
        }
        /// <summary>
        /// 取下一个 timeback 作用域编号——全局计数（count.json）+1；归档不可用 = 0（沿用无编号语义）。
        /// </summary>
        /// <returns>作用域编号（0 = 归档不可用）</returns>
        public long NextTimebackId()
        {
            TimebackArchive archive = ResolveTimebackArchive();
            if (archive == null)
            {
                return 0;
            }
            return archive.NextId();
        }

        /// <summary>
        /// 归档实例解析——懒建（首次使用时按归档目录构造）；provider 未接线或目录为空 → null（归档不可用，功能不阻断）。
        /// </summary>
        /// <returns>归档实例（null=不可用）</returns>
        private TimebackArchive ResolveTimebackArchive()
        {
            if (_timebackArchive != null)
            {
                return _timebackArchive;
            }
            if (_services.TimebackArchiveDirProvider == null)
            {
                LogStore.Add("CatHome4", 2, "timeback 归档目录提供者未接线——本次不落档", "TIMEBACK");
                return null;
            }
            string dir = _services.TimebackArchiveDirProvider(CatKey);
            if (dir == null || dir.Length == 0)
            {
                LogStore.Add("CatHome4", 2, "timeback 归档目录解析为空——本次不落档", "TIMEBACK");
                return null;
            }
            _timebackArchive = new TimebackArchive(dir);
            return _timebackArchive;
        }

        /// <summary>
        /// 解析会话工具面——**构造前**调用（A221）：持久化快照优先，无快照（旧档 / 首建）回落池面。
        /// 🔴 语义 = 会话工具头与 system prompt 同命——仅 session.new 时更换，重启不改面。
        /// 快照中池已不存在的工具名剔除并出声（工具退役——失败可见，不静默）。
        /// </summary>
        /// <param name="catId">猫 key（元数据路径寻址）</param>
        /// <param name="poolSpecs">当前池面（回落源）</param>
        /// <param name="services">对外依赖集合（A485——元数据落点解析取自 SessionMetaPathProvider）</param>
        /// <returns>本次会话使用的工具面</returns>
        public static ToolSpec[] ResolveSessionTools(string catId, ToolSpec[] poolSpecs, ChatSessionServices services)
        {
            SessionToolSpec[] persisted = LoadPersistedTools(catId, services);
            if (persisted == null || persisted.Length == 0)
            {
                return poolSpecs;
            }
            List<ToolSpec> list = new List<ToolSpec>();
            int dropped = 0;
            for (int i = 0; i < persisted.Length; i = i + 1)
            {
                if (PoolHasName(poolSpecs, persisted[i].Name))
                {
                    list.Add(new ToolSpec(persisted[i].Name, persisted[i].Description, persisted[i].ParametersJson));
                }
                else
                {
                    dropped = dropped + 1;
                }
            }
            if (dropped > 0)
            {
                LogStore.Add("CatHome4", 2, "会话工具面快照剔除非本猫当前工具面项 " + dropped.ToString() + " 个（快照 ∩ 当前授权）: " + catId, "TOOL");
            }
            if (list.Count == 0)
            {
                return poolSpecs;
            }
            return list.ToArray();
        }

        /// <summary>
        /// 读取持久化工具面快照的工具名集——info 漂移判定左值（磁盘面 = 前文工具头事实，A323）。
        /// 快照缺失 / 未接线 = null——调用方回落会话内存面，不静默成空集。
        /// </summary>
        /// <param name="catId">猫 key</param>
        /// <param name="services">对外依赖集合（A485）</param>
        /// <returns>快照工具名数组；无快照 = null</returns>
        public static string[] LoadPersistedToolNames(string catId, ChatSessionServices services)
        {
            SessionToolSpec[] persisted = LoadPersistedTools(catId, services);
            if (persisted == null || persisted.Length == 0)
            {
                return null;
            }
            string[] names = new string[persisted.Length];
            for (int i = 0; i < persisted.Length; i = i + 1)
            {
                names[i] = persisted[i].Name;
            }
            return names;
        }

        /// <summary>
        /// 读取持久化工具面快照——路径经 SessionMetaPathProvider 解析（未接线 / 无文件 = null）。
        /// </summary>
        /// <param name="catId">猫 key</param>
        /// <param name="services">对外依赖集合（A485）</param>
        /// <returns>快照；缺失 = null</returns>
        private static SessionToolSpec[] LoadPersistedTools(string catId, ChatSessionServices services)
        {
            if (services == null || services.SessionMetaPathProvider == null || catId == null || catId.Length == 0)
            {
                return null;
            }
            string path = services.SessionMetaPathProvider(catId);
            if (path == null || path.Length == 0)
            {
                return null;
            }
            SessionMeta meta = new SessionMetaStore(path).Load();
            if (meta == null)
            {
                return null;
            }
            return meta.Tools;
        }

        /// <summary>
        /// 池面名字命中——快照条目是否仍在当前池中（退役剔除判据）。
        /// </summary>
        /// <param name="poolSpecs">池面</param>
        /// <param name="name">工具名</param>
        /// <returns>true = 仍在池中</returns>
        private static bool PoolHasName(ToolSpec[] poolSpecs, string name)
        {
            if (poolSpecs == null || name == null)
            {
                return false;
            }
            for (int i = 0; i < poolSpecs.Length; i = i + 1)
            {
                if (string.Equals(poolSpecs[i].Name, name, StringComparison.Ordinal))
                {
                    return true;
                }
            }
            return false;
        }
    }
}
