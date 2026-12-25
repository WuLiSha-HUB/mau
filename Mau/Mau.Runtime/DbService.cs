using System;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using System.Text.RegularExpressions;

namespace Mau.Runtime
{
    /// <summary>
    /// 条目库服务（Smriti / DbCat 底层）——一库一目录、追加式 JSONL、零向量化。
    /// 库文件即真源：无索引件、无缓存件；写入只追加（更新追加新版本行、删除追加墓碑行）。
    /// </summary>
    public sealed class DbService
    {
        /// <summary>
        /// 支持的存储格式版本（entries.jsonl 头行与 _index.json 的 fmt 判据；不符整库拒绝读取）——v2：id 唯一定位 / 标题可空可改
        /// </summary>
        private const int FormatSupport = 2;

        /// <summary>
        /// 标题硬上限（Unicode 字符数；超限拒写）
        /// </summary>
        private const int TitleMax = 50;

        /// <summary>
        /// 正文硬上限（Unicode 字符数；超限拒写）——v2 由 5000 提高到 50000
        /// </summary>
        private const int BodyMax = 50000;

        /// <summary>
        /// 查询默认条数
        /// </summary>
        private const int DefaultLimit = 10;

        /// <summary>
        /// 查询条数上限
        /// </summary>
        private const int LimitMax = 200;

        /// <summary>
        /// 查询关键词长度上限（Unicode 字符数；超限拒）
        /// </summary>
        private const int KeywordMax = 200;

        /// <summary>
        /// 库名合法形态——小写字母 / 数字 / 短横线，2–32 位（单层目录名）
        /// </summary>
        private static readonly Regex LibIdPattern = new Regex("^[a-z0-9-]{2,32}$", RegexOptions.Compiled);

        /// <summary>
        /// 条目日志文件名（每库一份，追加式）
        /// </summary>
        private const string EntriesFile = "entries.jsonl";

        /// <summary>
        /// 库元信息文件名
        /// </summary>
        private const string MetaFile = "meta.json";

        /// <summary>
        /// 库注册表文件名（库根下全局一份；登记即库存在性判据）
        /// </summary>
        private const string IndexFile = "_index.json";

        /// <summary>
        /// 库根目录绝对路径（一库一子目录）
        /// </summary>
        private readonly string _dbRoot;

        /// <summary>
        /// 串行保护复合写操作（追加行与注册表更新）
        /// </summary>
        private readonly object _writeGate;

        /// <summary>
        /// 嵌入服务（null = 未注入——向量通道不可用，降级纯词通道）
        /// </summary>
        private readonly EmbeddingService? _embedding;
        /// <summary>
        /// 删库回收目录名（库根下；不进注册表，不参与库扫描）
        /// </summary>
        private const string TrashDir = "_trash";

        /// <summary>
        /// 建立库服务——库根不存在则创建。
        /// </summary>
        /// <param name="dbRoot">库根目录绝对路径</param>
        /// <param name="embedding">嵌入服务（null = 未注入——向量通道不可用，降级纯词通道）</param>
        public DbService(string dbRoot, EmbeddingService? embedding = null)
        {
            if (string.IsNullOrWhiteSpace(dbRoot))
            {
                throw new ArgumentException("Db root is required.", "dbRoot");
            }
            _dbRoot = PathBoundary.NormalizeRoot(dbRoot);
            Directory.CreateDirectory(_dbRoot);
            _writeGate = new object();
            _embedding = embedding;
        }

        /// <summary>
        /// 库根目录实况（只读）。
        /// </summary>
        public string DbRoot
        {
            get
            {
                return _dbRoot;
            }
        }

        // [段1] 建库
        /// <summary>
        /// 新建库——建目录 + meta.json + entries.jsonl 头行 + 注册表登记。
        /// </summary>
        /// <param name="libId">库名（小写字母 / 数字 / 短横线，2–32 位）</param>
        /// <param name="catId">猫 key（空=无猫上下文放行；库级授权判定见 DbAccessPolicy）</param>
        /// <returns>结果（载荷含库名与创建时刻）</returns>
        public DbResult Create(string libId, string catId)
        {
            string lib = NormalizeLibId(libId);
            if (!LibIdPattern.IsMatch(lib))
            {
                return DbResult.Fail("BAD_ARGS", "库名不合法（小写字母 / 数字 / 短横线，2–32 位）: " + libId);
            }
            string? deny = DbAccessPolicy.DenyReason(catId, lib);
            if (deny != null)
            {
                return DbResult.Fail("DB_LIB_DENIED", deny);
            }
            lock (_writeGate)
            {
                List<DbLib> libs = new List<DbLib>();
                string indexErr = ReadIndex(libs);
                if (indexErr.Length > 0)
                {
                    return DbResult.Fail("DB_INDEX_UNREADABLE", indexErr);
                }
                if (FindLib(libs, lib) != null)
                {
                    return DbResult.Fail("DB_LIB_EXISTS", "库已存在: " + lib);
                }
                string stamp = NowStamp();
                string libDir = Path.Combine(_dbRoot, lib);
                // 目录 + 元信息 + 头行——头行此后不改（格式判据）
                try
                {
                    Directory.CreateDirectory(libDir);
                    ConfigStore.AtomicWrite(Path.Combine(libDir, MetaFile), JsonUtil.Object(("lib", lib), ("fmt", FormatSupport), ("createdAt", stamp)));
                    ConfigStore.AtomicWrite(Path.Combine(libDir, EntriesFile), JsonUtil.Object(("_", "db.entries"), ("fmt", FormatSupport), ("lib", lib)) + "\n");
                }
                catch (Exception ex)
                {
                    return DbResult.Fail("DB_IO_FAIL", "建库落盘失败: " + ex.Message);
                }
                libs.Add(new DbLib() { Id = lib, CreatedAt = stamp });
                string writeErr = WriteIndex(libs);
                if (writeErr.Length > 0)
                {
                    return DbResult.Fail("DB_IO_FAIL", writeErr);
                }
                return DbResult.Success("库已建立: " + lib, JsonUtil.Object(("id", lib), ("createdAt", stamp)));
            }
        }

        // [段2] 写入
        /// <summary>
        /// 新增条目——分配库内自增 ID（当前最大 ID + 1，含墓碑行）；标题可空（不唯一、不判重）。
        /// </summary>
        /// <param name="libId">库名</param>
        /// <param name="title">标题（可空；非空时 ≤50 字符）</param>
        /// <param name="body">正文（≤50000 字符）</param>
        /// <param name="catId">猫 key（空=无猫上下文放行）</param>
        /// <returns>结果（载荷含 ID 与版本号）</returns>
        public DbResult Put(string libId, string title, string body, string catId)
        {
            string titleText = TrimText(title);
            string bodyText = body == null ? "" : body;
            lock (_writeGate)
            {
                List<DbEntry> all = new List<DbEntry>();
                int badLines = 0;
                DbResult? openFail = OpenLib(catId, libId, all, ref badLines);
                if (openFail != null)
                {
                    return openFail;
                }
                DbResult? titleFail = ValidateTitle(titleText);
                if (titleFail != null)
                {
                    return titleFail;
                }
                DbResult? bodyFail = ValidateBody(bodyText);
                if (bodyFail != null)
                {
                    return bodyFail;
                }
                int nextId = 1;
                for (int i = 0; i < all.Count; i = i + 1)
                {
                    if (all[i].Id >= nextId)
                    {
                        nextId = all[i].Id + 1;
                    }
                }
                string stamp = NowStamp();
                DbEntry entry = new DbEntry();
                entry.Id = nextId;
                entry.Title = titleText;
                entry.Body = bodyText;
                entry.V = 1;
                entry.Del = 0;
                entry.CreatedAt = stamp;
                entry.UpdatedAt = stamp;
                string appendErr = AppendEntry(libId, entry);
                if (appendErr.Length > 0)
                {
                    return DbResult.Fail("DB_IO_FAIL", appendErr);
                }
                return DbResult.Success("条目已写入: #" + nextId.ToString(), JsonUtil.Object(("id", nextId), ("v", 1)), badLines);
            }
        }

        /// <summary>
        /// 更新条目——按 ID 定位，改正文 / 改标题（null = 该项不改），追加 v+1 新版本行。
        /// </summary>
        /// <param name="libId">库名</param>
        /// <param name="id">条目 ID</param>
        /// <param name="body">新正文（null = 不改；非空 ≤50000 字符）</param>
        /// <param name="title">新标题（null = 不改；空串 = 清空；非空 ≤50 字符）</param>
        /// <param name="catId">猫 key（空=无猫上下文放行）</param>
        /// <returns>结果（载荷含 ID 与新版本号）</returns>
        public DbResult Update(string libId, int id, string? body, string? title, string catId)
        {
            if (id <= 0)
            {
                return DbResult.Fail("BAD_ARGS", "id 须为正整数: " + id.ToString());
            }
            if (body == null && title == null)
            {
                return DbResult.Fail("BAD_ARGS", "body 与 title 至少给一项");
            }
            lock (_writeGate)
            {
                List<DbEntry> all = new List<DbEntry>();
                int badLines = 0;
                DbResult? openFail = OpenLib(catId, libId, all, ref badLines);
                if (openFail != null)
                {
                    return openFail;
                }
                string bodyText = "";
                if (body != null)
                {
                    bodyText = body;
                    DbResult? bodyFail = ValidateBody(bodyText);
                    if (bodyFail != null)
                    {
                        return bodyFail;
                    }
                }
                string titleText = "";
                if (title != null)
                {
                    titleText = TrimText(title);
                    DbResult? titleFail = ValidateTitle(titleText);
                    if (titleFail != null)
                    {
                        return titleFail;
                    }
                }
                DbEntry? current = FindActiveById(all, id);
                if (current == null)
                {
                    return DbResult.Fail("DB_ENTRY_NOT_FOUND", "条目未命中（id=" + id.ToString() + "）");
                }
                DbEntry entry = new DbEntry();
                entry.Id = current.Id;
                entry.Title = title == null ? current.Title : titleText;
                entry.Body = body == null ? current.Body : bodyText;
                entry.V = current.V + 1;
                entry.Del = 0;
                entry.CreatedAt = current.CreatedAt;
                entry.UpdatedAt = NowStamp();
                string appendErr = AppendEntry(libId, entry);
                if (appendErr.Length > 0)
                {
                    return DbResult.Fail("DB_IO_FAIL", appendErr);
                }
                return DbResult.Success("条目已更新: #" + entry.Id.ToString() + " v" + entry.V.ToString(), JsonUtil.Object(("id", entry.Id), ("v", entry.V)), badLines);
            }
        }

        /// <summary>
        /// 删除条目——按 ID 定位，追加墓碑行（物理行保留可审计；ID 不复用）。
        /// </summary>
        /// <param name="libId">库名</param>
        /// <param name="id">条目 ID</param>
        /// <param name="catId">猫 key（空=无猫上下文放行）</param>
        /// <returns>结果（载荷含 ID）</returns>
        public DbResult Delete(string libId, int id, string catId)
        {
            if (id <= 0)
            {
                return DbResult.Fail("BAD_ARGS", "id 须为正整数: " + id.ToString());
            }
            lock (_writeGate)
            {
                List<DbEntry> all = new List<DbEntry>();
                int badLines = 0;
                DbResult? openFail = OpenLib(catId, libId, all, ref badLines);
                if (openFail != null)
                {
                    return openFail;
                }
                DbEntry? current = FindActiveById(all, id);
                if (current == null)
                {
                    return DbResult.Fail("DB_ENTRY_NOT_FOUND", "条目未命中（id=" + id.ToString() + "）");
                }
                DbEntry entry = new DbEntry();
                entry.Id = current.Id;
                entry.Title = current.Title;
                entry.Body = current.Body;
                entry.V = current.V + 1;
                entry.Del = 1;
                entry.CreatedAt = current.CreatedAt;
                entry.UpdatedAt = NowStamp();
                string appendErr = AppendEntry(libId, entry);
                if (appendErr.Length > 0)
                {
                    return DbResult.Fail("DB_IO_FAIL", appendErr);
                }
                return DbResult.Success("条目已删除（墓碑保留）: #" + entry.Id.ToString(), JsonUtil.Object(("id", entry.Id)), badLines);
            }
        }

        // [段3] 读取
        /// <summary>
        /// 检索条目——关键词组按空白拆词，逐词对标题与正文做子串匹配（忽略大小写），按相关度排序；
        /// 返回 id / title / updatedAt / score（不含正文）；分页 + 排序 + 六数自证。
        /// 打分：正文命中 +1；标题命中 +2（标题加权）。
        /// </summary>
        /// <param name="libId">库名</param>
        /// <param name="keyword">关键词组（空白拆词；空 = 全库列表）</param>
        /// <param name="limit">返回条数（1–200；≤0 取默认 10）</param>
        /// <param name="offset">起始偏移（0 起；超界返回空页，hasMore=false）</param>
        /// <param name="order">排序（score=相关度 默认 | updated=更新时间倒序 | id=ID 升序）</param>
        /// <param name="catId">猫 key（空=无猫上下文放行）</param>
        /// <returns>结果（载荷含 total / matched / shown / offset / hasMore / nextOffset / items）</returns>
        public DbResult Search(string libId, string keyword, int limit, int offset, string order, string catId)
        {
            int take = limit;
            if (take <= 0)
            {
                take = DefaultLimit;
            }
            if (take > LimitMax)
            {
                return DbResult.Fail("BAD_ARGS", "limit 超上限（1–" + LimitMax.ToString() + "）: " + limit.ToString());
            }
            int skip = offset;
            if (skip < 0)
            {
                return DbResult.Fail("BAD_ARGS", "offset 不能为负: " + offset.ToString());
            }
            string useOrder = TrimText(order).ToLowerInvariant();
            if (useOrder.Length == 0)
            {
                useOrder = "score";
            }
            if (useOrder != "score" && useOrder != "updated" && useOrder != "id")
            {
                return DbResult.Fail("BAD_ARGS", "order 非枚举（score|updated|id）: " + order);
            }
            string keywordText = TrimText(keyword);
            int keywordCount = CharCount(keywordText);
            if (keywordCount > KeywordMax)
            {
                return DbResult.Fail("BAD_ARGS", "keyword 超长（上限 " + KeywordMax.ToString() + " 字符，实际 " + keywordCount.ToString() + "）");
            }
            List<DbEntry> all = new List<DbEntry>();
            int badLines = 0;
            DbResult? openFail = OpenLib(catId, libId, all, ref badLines);
            if (openFail != null)
            {
                return openFail;
            }
            List<string> words = SplitWords(keywordText);
            List<DbEntry> active = new List<DbEntry>();
            for (int i = 0; i < all.Count; i = i + 1)
            {
                if (all[i].Del == 0)
                {
                    active.Add(all[i]);
                }
            }
            // [段2] 词通道——逐词子串命中打分（body +1 / title +2）
            Dictionary<int, int> wordScores = new Dictionary<int, int>();
            int maxWordScore = 0;
            if (words.Count > 0)
            {
                for (int i = 0; i < active.Count; i = i + 1)
                {
                    int score = ScoreEntry(active[i], words);
                    wordScores[active[i].Id] = score;
                    if (score > maxWordScore)
                    {
                        maxWordScore = score;
                    }
                }
            }
            // [段3] 向量通道——向量表存在且模型可用时融合打分（design-ch4-db.md §12.5）
            Dictionary<int, double> vectorScores = new Dictionary<int, double>();
            bool vectorUsed = false;
            string vectorNote = "";
            if (words.Count > 0)
            {
                vectorUsed = TryVectorScores(libId, active, keywordText, vectorScores, out vectorNote);
            }
            // [段4] 融合——词归一 + 向量分（等权）；无向量时 score = 词分原值
            Dictionary<int, double> scores = new Dictionary<int, double>();
            List<DbEntry> matched = new List<DbEntry>();
            for (int i = 0; i < active.Count; i = i + 1)
            {
                DbEntry entry = active[i];
                if (words.Count == 0)
                {
                    scores[entry.Id] = 0;
                    matched.Add(entry);
                    continue;
                }
                int wordScore = 0;
                wordScores.TryGetValue(entry.Id, out wordScore);
                double score = 0;
                if (vectorUsed)
                {
                    double wordNorm = (maxWordScore > 0) ? ((double)wordScore / (double)maxWordScore) : 0;
                    double vectorScore = 0;
                    vectorScores.TryGetValue(entry.Id, out vectorScore);
                    score = Math.Round(wordNorm + vectorScore, 3);
                }
                else
                {
                    score = wordScore;
                }
                if (score > 0)
                {
                    scores[entry.Id] = score;
                    matched.Add(entry);
                }
            }
            if (useOrder == "id")
            {
                matched.Sort(CompareEntryAsc);
            }
            else if (useOrder == "updated")
            {
                matched.Sort(CompareEntryDesc);
            }
            else
            {
                matched.Sort(new DbScoreComparer(scores));
            }
            int fetchFrom = skip;
            if (fetchFrom > matched.Count)
            {
                fetchFrom = matched.Count;
            }
            int shown = matched.Count - fetchFrom;
            if (shown > take)
            {
                shown = take;
            }
            List<string> items = new List<string>();
            for (int i = fetchFrom; i < fetchFrom + shown; i = i + 1)
            {
                DbEntry entry = matched[i];
                items.Add(JsonUtil.Object(("id", entry.Id), ("title", entry.Title), ("updatedAt", entry.UpdatedAt), ("score", scores[entry.Id])));
            }
            bool hasMore = fetchFrom + shown < matched.Count;
            int nextOffset = fetchFrom + shown;
            string payload = JsonUtil.Object(("total", active.Count), ("matched", matched.Count), ("shown", shown), ("offset", fetchFrom), ("hasMore", hasMore), ("nextOffset", nextOffset), ("vector", vectorUsed), ("items", JsonUtil.RawArray(items.ToArray())));
            string summary = "命中 " + matched.Count.ToString() + " / 活跃 " + active.Count.ToString() + "（本页 " + shown.ToString() + " · 偏移 " + fetchFrom.ToString() + "）";
            if (vectorNote.Length > 0)
            {
                summary = summary + " · " + vectorNote;
            }
            return DbResult.Success(summary, payload, badLines);
        }

        /// <summary>
        /// 取单条全文——按 ID 取（墓碑行视为不存在）。
        /// </summary>
        /// <param name="libId">库名</param>
        /// <param name="id">条目 ID（正整数）</param>
        /// <param name="catId">猫 key（空=无猫上下文放行）</param>
        /// <returns>结果（载荷为完整条目记录）</returns>
        public DbResult Get(string libId, int id, string catId)
        {
            if (id <= 0)
            {
                return DbResult.Fail("BAD_ARGS", "id 须为正整数: " + id.ToString());
            }
            List<DbEntry> all = new List<DbEntry>();
            int badLines = 0;
            DbResult? openFail = OpenLib(catId, libId, all, ref badLines);
            if (openFail != null)
            {
                return openFail;
            }
            DbEntry? found = FindActiveById(all, id);
            if (found == null)
            {
                return DbResult.Fail("DB_ENTRY_NOT_FOUND", "条目未命中（id=" + id.ToString() + "）");
            }
            string payload = JsonUtil.Object(
                ("id", found.Id),
                ("title", found.Title),
                ("body", found.Body),
                ("v", found.V),
                ("createdAt", found.CreatedAt),
                ("updatedAt", found.UpdatedAt));
            return DbResult.Success("条目 #" + found.Id.ToString(), payload, badLines);
        }

        /// <summary>
        /// 库清单——注册表登记的库 + 活跃条目计数（控制台库下拉与端点用）。
        /// 按猫授权过滤：未授权库不出现在清单（防泄露未登记库存在性；空 catId = 全放）。
        /// </summary>
        /// <param name="catId">猫 key（空=无猫上下文放行）</param>
        /// <returns>结果（载荷为 libs 数组）</returns>
        public DbResult ListLibs(string catId)
        {
            List<DbLib> libs = new List<DbLib>();
            string indexErr = ReadIndex(libs);
            if (indexErr.Length > 0)
            {
                return DbResult.Fail("DB_INDEX_UNREADABLE", indexErr);
            }
            List<string> items = new List<string>();
            for (int i = 0; i < libs.Count; i = i + 1)
            {
                if (!DbAccessPolicy.IsAllowed(catId, libs[i].Id))
                {
                    continue;
                }
                List<DbEntry> all = new List<DbEntry>();
                int badLines = 0;
                DbResult? openFail = OpenLib(catId, libs[i].Id, all, ref badLines);
                int active = 0;
                if (openFail == null)
                {
                    for (int j = 0; j < all.Count; j = j + 1)
                    {
                        if (all[j].Del == 0)
                        {
                            active = active + 1;
                        }
                    }
                }
                items.Add(JsonUtil.Object(("id", libs[i].Id), ("createdAt", libs[i].CreatedAt), ("entries", active), ("broken", openFail != null)));
            }
            // [段2] 摘要自证全集——过滤掉未授权库时显式出声（不静默缩水）
            string summary = "库 " + items.Count.ToString();
            int hidden = libs.Count - items.Count;
            if (hidden > 0)
            {
                summary = summary + "（授权内 " + items.Count.ToString() + " / 共 " + libs.Count.ToString() + "——" + hidden.ToString() + " 个未授权已隐藏）";
            }
            return DbResult.Success(summary, JsonUtil.Object(("libs", JsonUtil.RawArray(items.ToArray()))));
        }

        // [段5] 内部——打开与追加
        /// <summary>
        /// 打开库并载入条目聚合——库名形态 → 注册表登记 → 条目文件读取（三关全过才返回 null）。
        /// </summary>
        /// <param name="catId">猫 key（空=无猫上下文放行）</param>
        /// <param name="libId">库名</param>
        /// <param name="all">输出：按 ID 聚合后的最新版本条目（含墓碑）</param>
        /// <param name="badLines">坏行计数（引用累加）</param>
        /// <returns>失败结果；成功返回 null</returns>
        private DbResult? OpenLib(string catId, string libId, List<DbEntry> all, ref int badLines)
        {
            string lib = NormalizeLibId(libId);
            if (!LibIdPattern.IsMatch(lib))
            {
                return DbResult.Fail("BAD_ARGS", "库名不合法（小写字母 / 数字 / 短横线，2–32 位）: " + libId);
            }
            // [段0] 库级授权（唯一判定点）——先于登记检查：未授权不泄露库是否存在
            string? deny = DbAccessPolicy.DenyReason(catId, lib);
            if (deny != null)
            {
                return DbResult.Fail("DB_LIB_DENIED", deny);
            }
            List<DbLib> libs = new List<DbLib>();
            string indexErr = ReadIndex(libs);
            if (indexErr.Length > 0)
            {
                return DbResult.Fail("DB_INDEX_UNREADABLE", indexErr);
            }
            if (FindLib(libs, lib) == null)
            {
                return DbResult.Fail("DB_LIB_NOT_FOUND", "库未登记: " + lib);
            }
            string readErr = ReadEntries(lib, all, ref badLines);
            if (readErr.Length > 0)
            {
                return DbResult.Fail("DB_FORMAT_UNSUPPORTED", readErr);
            }
            return null;
        }

        /// <summary>
        /// 读取条目文件并按 ID 聚合——同 ID 多行取 v 最大者；坏行具名出声后跳过（不中断全库）。
        /// </summary>
        /// <param name="lib">库名（已归一）</param>
        /// <param name="all">输出：聚合后的条目（含墓碑；按 ID 升序）</param>
        /// <param name="badLines">坏行计数（引用累加）</param>
        /// <returns>错误文案（空 = 成功；头行或文件异常导致整库拒绝）</returns>
        private string ReadEntries(string lib, List<DbEntry> all, ref int badLines)
        {
            string path = Path.Combine(Path.Combine(_dbRoot, lib), EntriesFile);
            if (!File.Exists(path))
            {
                return "库条目文件缺失: " + path;
            }
            string[] lines = new string[0];
            try
            {
                lines = File.ReadAllLines(path);
            }
            catch (Exception ex)
            {
                return "库条目文件读取失败: " + ex.Message;
            }
            if (lines.Length == 0)
            {
                return "库条目文件为空（缺头行）: " + path;
            }
            // 头行校验——格式判据，不符整库拒绝读取
            JsonDocument? head = JsonUtil.Parse(lines[0], "db.entries.head");
            if (head == null)
            {
                return "库头行解析失败（格式不符）: " + path;
            }
            try
            {
                int headFmt = JsonUtil.GetInt(head.RootElement, "fmt", 0);
                string headKind = JsonUtil.GetStr(head.RootElement, "_", "");
                if (headFmt != FormatSupport || headKind != "db.entries")
                {
                    return "库头行格式不符（期望 db.entries fmt=" + FormatSupport.ToString() + "）: " + path;
                }
            }
            finally
            {
                head.Dispose();
            }
            Dictionary<int, DbEntry> latest = new Dictionary<int, DbEntry>();
            for (int i = 1; i < lines.Length; i = i + 1)
            {
                string text = lines[i];
                if (text.Trim().Length == 0)
                {
                    continue;
                }
                string lineErr = "";
                DbEntry? entry = ParseEntry(text, out lineErr);
                if (entry == null)
                {
                    badLines = badLines + 1;
                    LogStore.Add("Db", 2, "条目行解析失败已跳过 | lib=" + lib + " | 行=" + (i + 1).ToString() + " | " + lineErr, "DB");
                    continue;
                }
                DbEntry? known = null;
                if (latest.TryGetValue(entry.Id, out known))
                {
                    if (entry.V > known.V)
                    {
                        latest[entry.Id] = entry;
                    }
                }
                else
                {
                    latest[entry.Id] = entry;
                }
            }
            all.AddRange(latest.Values);
            all.Sort(CompareEntryAsc);
            return "";
        }

        /// <summary>
        /// 解析一行条目记录——坏行返回 null 并给出原因（调用方出声跳过）。
        /// </summary>
        /// <param name="text">行文本</param>
        /// <param name="error">输出：失败原因</param>
        /// <returns>条目；坏行 null</returns>
        private DbEntry? ParseEntry(string text, out string error)
        {
            error = "";
            JsonDocument? doc = JsonUtil.Parse(text, "db.entries.line");
            if (doc == null)
            {
                error = "JSON 解析失败";
                return null;
            }
            try
            {
                JsonElement el = doc.RootElement;
                if (el.ValueKind != JsonValueKind.Object)
                {
                    error = "行不是对象";
                    return null;
                }
                int id = JsonUtil.GetInt(el, "id", 0);
                string title = JsonUtil.GetStr(el, "title", "");
                if (id <= 0)
                {
                    error = "缺 id";
                    return null;
                }
                DbEntry entry = new DbEntry();
                entry.Id = id;
                entry.Title = title;
                entry.Body = JsonUtil.GetStr(el, "body", "");
                entry.V = JsonUtil.GetInt(el, "v", 1);
                entry.Del = JsonUtil.GetInt(el, "del", 0);
                entry.CreatedAt = JsonUtil.GetStr(el, "createdAt", "");
                entry.UpdatedAt = JsonUtil.GetStr(el, "updatedAt", "");
                return entry;
            }
            catch (Exception ex)
            {
                error = ex.Message;
                return null;
            }
            finally
            {
                doc.Dispose();
            }
        }

        /// <summary>
        /// 追加一行条目记录——UTF-8 无 BOM + LF，一次写整行。
        /// </summary>
        /// <param name="lib">库名（已归一）</param>
        /// <param name="entry">条目</param>
        /// <returns>错误文案（空 = 成功）</returns>
        private string AppendEntry(string lib, DbEntry entry)
        {
            string path = Path.Combine(Path.Combine(_dbRoot, lib), EntriesFile);
            string line = JsonUtil.Object(
                ("id", entry.Id),
                ("title", entry.Title),
                ("body", entry.Body),
                ("v", entry.V),
                ("del", entry.Del),
                ("createdAt", entry.CreatedAt),
                ("updatedAt", entry.UpdatedAt));
            try
            {
                byte[] bytes = new UTF8Encoding(false).GetBytes(line + "\n");
                using (FileStream stream = new FileStream(path, FileMode.Append, FileAccess.Write, FileShare.Read))
                {
                    stream.Write(bytes, 0, bytes.Length);
                    stream.Flush();
                }
            }
            catch (Exception ex)
            {
                return "条目追加失败: " + ex.Message;
            }
            return "";
        }

        // [段6] 内部——注册表与工具
        /// <summary>
        /// 读库注册表——文件缺失视为空库表（首次建库形态）；解析失败或格式不符整表拒绝。
        /// </summary>
        /// <param name="libs">输出：库清单</param>
        /// <returns>错误文案（空 = 成功）</returns>
        private string ReadIndex(List<DbLib> libs)
        {
            string path = Path.Combine(_dbRoot, IndexFile);
            if (!File.Exists(path))
            {
                return "";
            }
            string text = "";
            try
            {
                text = File.ReadAllText(path);
            }
            catch (Exception ex)
            {
                return "库注册表读取失败: " + ex.Message;
            }
            JsonDocument? doc = JsonUtil.Parse(text, "db.index");
            if (doc == null)
            {
                return "库注册表解析失败: " + path;
            }
            try
            {
                JsonElement el = doc.RootElement;
                int fmt = JsonUtil.GetInt(el, "fmt", 0);
                if (fmt != FormatSupport)
                {
                    return "库注册表格式不符（fmt=" + fmt.ToString() + "，期望 " + FormatSupport.ToString() + "）";
                }
                JsonElement libsEl;
                if (el.TryGetProperty("libs", out libsEl) && libsEl.ValueKind == JsonValueKind.Array)
                {
                    for (int i = 0; i < libsEl.GetArrayLength(); i = i + 1)
                    {
                        JsonElement item = libsEl[i];
                        if (item.ValueKind != JsonValueKind.Object)
                        {
                            continue;
                        }
                        DbLib lib = new DbLib();
                        lib.Id = JsonUtil.GetStr(item, "id", "");
                        lib.CreatedAt = JsonUtil.GetStr(item, "createdAt", "");
                        if (lib.Id.Length > 0)
                        {
                            libs.Add(lib);
                        }
                    }
                }
            }
            catch (Exception ex)
            {
                return "库注册表解析失败: " + ex.Message;
            }
            finally
            {
                doc.Dispose();
            }
            return "";
        }

        /// <summary>
        /// 写库注册表——原子写（先落临时文件再替换）。
        /// </summary>
        /// <param name="libs">库清单</param>
        /// <returns>错误文案（空 = 成功）</returns>
        private string WriteIndex(List<DbLib> libs)
        {
            List<string> items = new List<string>();
            for (int i = 0; i < libs.Count; i = i + 1)
            {
                items.Add(JsonUtil.Object(("id", libs[i].Id), ("createdAt", libs[i].CreatedAt)));
            }
            string json = JsonUtil.Object(("fmt", FormatSupport), ("libs", JsonUtil.RawArray(items.ToArray())));
            try
            {
                ConfigStore.AtomicWrite(Path.Combine(_dbRoot, IndexFile), json);
            }
            catch (Exception ex)
            {
                return "库注册表写入失败: " + ex.Message;
            }
            return "";
        }

        /// <summary>
        /// 按 ID 查库登记——大小写不敏感；未登记返回 null。
        /// </summary>
        /// <param name="libs">库清单</param>
        /// <param name="lib">库名</param>
        /// <returns>库登记；未命中 null</returns>
        private static DbLib? FindLib(List<DbLib> libs, string lib)
        {
            for (int i = 0; i < libs.Count; i = i + 1)
            {
                if (string.Equals(libs[i].Id, lib, StringComparison.OrdinalIgnoreCase))
                {
                    return libs[i];
                }
            }
            return null;
        }

        /// <summary>
        /// 按 ID 查活跃条目——墓碑行视为不存在。
        /// </summary>
        /// <param name="all">聚合条目</param>
        /// <param name="id">条目 ID</param>
        /// <returns>条目；未命中 null</returns>
        private static DbEntry? FindActiveById(List<DbEntry> all, int id)
        {
            for (int i = 0; i < all.Count; i = i + 1)
            {
                if (all[i].Del == 0 && all[i].Id == id)
                {
                    return all[i];
                }
            }
            return null;
        }

        /// <summary>
        /// 标题校验——可空（空串放行）；非空时 ≤50 字符且不含控制字符（按 Unicode 字符数计）。
        /// </summary>
        /// <param name="title">标题（已 Trim）</param>
        /// <returns>失败结果；通过返回 null</returns>
        private static DbResult? ValidateTitle(string title)
        {
            if (title.Length == 0)
            {
                return null;
            }
            int titleCount = CharCount(title);
            if (titleCount > TitleMax)
            {
                return DbResult.Fail("DB_TITLE_TOO_LONG", "标题超长（上限 " + TitleMax.ToString() + " 字符，实际 " + titleCount.ToString() + "）");
            }
            if (HasControlChar(title))
            {
                return DbResult.Fail("BAD_ARGS", "标题不得含控制字符（换行 / 制表 / 其他 <0x20）");
            }
            return null;
        }

        /// <summary>
        /// 正文校验——Trim 后非空且 ≤50000 字符（按 Unicode 字符数计）。
        /// </summary>
        /// <param name="body">正文</param>
        /// <returns>失败结果；通过返回 null</returns>
        private static DbResult? ValidateBody(string body)
        {
            if (TrimText(body).Length == 0)
            {
                return DbResult.Fail("BAD_ARGS", "正文不能为空");
            }
            int bodyCount = CharCount(body);
            if (bodyCount > BodyMax)
            {
                return DbResult.Fail("DB_BODY_TOO_LONG", "正文超长（上限 " + BodyMax.ToString() + " 字符，实际 " + bodyCount.ToString() + "）");
            }
            return null;
        }

        /// <summary>
        /// Unicode 字符数——按文本元素计数（组合字符 / 代理对算一个字符）。
        /// </summary>
        /// <param name="text">文本</param>
        /// <returns>字符数</returns>
        private static int CharCount(string text)
        {
            if (string.IsNullOrEmpty(text))
            {
                return 0;
            }
            return StringInfo.ParseCombiningCharacters(text).Length;
        }

        /// <summary>
        /// 库名归一——去空白 + 转小写。
        /// </summary>
        /// <param name="libId">原始库名</param>
        /// <returns>归一后库名（空输入返回空串）</returns>
        private static string NormalizeLibId(string libId)
        {
            if (libId == null)
            {
                return "";
            }
            return libId.Trim().ToLowerInvariant();
        }

        /// <summary>
        /// 文本归一——null 转空串并去两端空白。
        /// </summary>
        /// <param name="text">原始文本</param>
        /// <returns>归一后文本</returns>
        private static string TrimText(string text)
        {
            if (text == null)
            {
                return "";
            }
            return text.Trim();
        }

        /// <summary>
        /// 是否含控制字符——C0（小于 0x20）与 DEL（0x7F）；标题面禁（单行键），正文面允许。
        /// </summary>
        /// <param name="text">待检文本</param>
        /// <returns>true = 含控制字符</returns>
        private static bool HasControlChar(string text)
        {
            if (text == null)
            {
                return false;
            }
            for (int i = 0; i < text.Length; i = i + 1)
            {
                char c = text[i];
                if (c < (char)0x20 || c == (char)0x7F)
                {
                    return true;
                }
            }
            return false;
        }

        /// <summary>
        /// 当前时刻——`yyyy-MM-dd HH:mm:ss`（字典序即时间序）。
        /// </summary>
        /// <returns>时刻文本</returns>
        private static string NowStamp()
        {
            return DateTime.Now.ToString("yyyy-MM-dd HH:mm:ss");
        }

        /// <summary>
        /// 查询排序——更新时间倒序，同刻按 ID 倒序（新者在前）。
        /// </summary>
        /// <param name="a">条目 A</param>
        /// <param name="b">条目 B</param>
        /// <returns>比较结果</returns>
        private static int CompareEntryDesc(DbEntry a, DbEntry b)
        {
            int byTime = string.CompareOrdinal(b.UpdatedAt, a.UpdatedAt);
            if (byTime != 0)
            {
                return byTime;
            }
            return b.Id.CompareTo(a.Id);
        }
        /// <summary>
        /// 关键词组拆词——按空白切分，去重（忽略大小写），保持首现序。
        /// </summary>
        /// <param name="keyword">关键词组（已 Trim）</param>
        /// <returns>词项列表（空关键词 → 空表）</returns>
        private static List<string> SplitWords(string keyword)
        {
            List<string> words = new List<string>();
            HashSet<string> seen = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
            StringBuilder buffer = new StringBuilder();
            for (int i = 0; i < keyword.Length; i = i + 1)
            {
                char c = keyword[i];
                if (char.IsWhiteSpace(c))
                {
                    FlushWord(buffer, words, seen);
                    continue;
                }
                buffer.Append(c);
            }
            FlushWord(buffer, words, seen);
            return words;
        }
        /// <summary>
        /// 收词——把缓冲里累积的词项入表（空缓冲与重复词丢弃）。
        /// </summary>
        /// <param name="buffer">词项缓冲</param>
        /// <param name="words">词项表</param>
        /// <param name="seen">已见词项（忽略大小写）</param>
        private static void FlushWord(StringBuilder buffer, List<string> words, HashSet<string> seen)
        {
            if (buffer.Length == 0)
            {
                return;
            }
            string word = buffer.ToString();
            buffer.Clear();
            if (seen.Add(word))
            {
                words.Add(word);
            }
        }
        /// <summary>
        /// 条目相关度——逐词命中：正文含词 +1；标题含词 +2（标题加权）。
        /// </summary>
        /// <param name="entry">条目</param>
        /// <param name="words">词项表</param>
        /// <returns>相关度分（0 = 无命中）</returns>
        private static int ScoreEntry(DbEntry entry, List<string> words)
        {
            int score = 0;
            for (int i = 0; i < words.Count; i = i + 1)
            {
                string word = words[i];
                if (entry.Body.IndexOf(word, StringComparison.OrdinalIgnoreCase) >= 0)
                {
                    score = score + 1;
                }
                if (entry.Title.Length > 0 && entry.Title.IndexOf(word, StringComparison.OrdinalIgnoreCase) >= 0)
                {
                    score = score + 2;
                }
            }
            return score;
        }

        /// <summary>
        /// 聚合排序——ID 升序（读面稳定序）。
        /// </summary>
        /// <param name="a">条目 A</param>
        /// <param name="b">条目 B</param>
        /// <returns>比较结果</returns>
        private static int CompareEntryAsc(DbEntry a, DbEntry b)
        {
            return a.Id.CompareTo(b.Id);
        }
        /// <summary>
        /// 库级明细——注册表登记的库 + 活跃 / 墓碑 / 坏行 / 字节数（管理面用）。
        /// 按猫授权过滤，摘要自证全集（与 ListLibs 同口径）。
        /// </summary>
        /// <param name="catId">猫 key（空=无猫上下文放行）</param>
        /// <returns>结果（载荷为 libs 数组，含 entries/tombstones/badLines/bytes/broken）</returns>
        public DbResult ListLibsDetail(string catId)
        {
            List<DbLib> libs = new List<DbLib>();
            string indexErr = ReadIndex(libs);
            if (indexErr.Length > 0)
            {
                return DbResult.Fail("DB_INDEX_UNREADABLE", indexErr);
            }
            List<string> items = new List<string>();
            for (int i = 0; i < libs.Count; i = i + 1)
            {
                if (!DbAccessPolicy.IsAllowed(catId, libs[i].Id))
                {
                    continue;
                }
                List<DbEntry> all = new List<DbEntry>();
                int badLines = 0;
                DbResult? openFail = OpenLib(catId, libs[i].Id, all, ref badLines);
                int active = 0;
                int tombstones = 0;
                if (openFail == null)
                {
                    for (int j = 0; j < all.Count; j = j + 1)
                    {
                        if (all[j].Del == 0)
                        {
                            active = active + 1;
                        }
                        else
                        {
                            tombstones = tombstones + 1;
                        }
                    }
                }
                long bytes = 0;
                try
                {
                    FileInfo info = new FileInfo(Path.Combine(_dbRoot, libs[i].Id, EntriesFile));
                    if (info.Exists)
                    {
                        bytes = info.Length;
                    }
                }
                catch (System.Exception)
                {
                    bytes = 0;
                }
                items.Add(JsonUtil.Object(("id", libs[i].Id), ("createdAt", libs[i].CreatedAt), ("entries", active), ("tombstones", tombstones), ("badLines", badLines), ("bytes", bytes), ("broken", openFail != null)));
            }
            string summary = "库 " + items.Count.ToString();
            int hidden = libs.Count - items.Count;
            if (hidden > 0)
            {
                summary = summary + "（授权内 " + items.Count.ToString() + " / 共 " + libs.Count.ToString() + "——" + hidden.ToString() + " 个未授权已隐藏）";
            }
            return DbResult.Success(summary, JsonUtil.Object(("libs", JsonUtil.RawArray(items.ToArray()))));
        }
        /// <summary>
        /// 库统计——单库的活跃 / 墓碑 / 坏行 / 字节数（管理面用）。
        /// </summary>
        /// <param name="libId">库名</param>
        /// <param name="catId">猫 key（空=无猫上下文放行）</param>
        /// <returns>结果（载荷含 lib / entries / tombstones / badLines / bytes）</returns>
        public DbResult Stats(string libId, string catId)
        {
            List<DbEntry> all = new List<DbEntry>();
            int badLines = 0;
            DbResult? openFail = OpenLib(catId, libId, all, ref badLines);
            if (openFail != null)
            {
                return openFail;
            }
            int active = 0;
            int tombstones = 0;
            for (int i = 0; i < all.Count; i = i + 1)
            {
                if (all[i].Del == 0)
                {
                    active = active + 1;
                }
                else
                {
                    tombstones = tombstones + 1;
                }
            }
            string lib = NormalizeLibId(libId);
            long bytes = 0;
            try
            {
                FileInfo info = new FileInfo(Path.Combine(Path.Combine(_dbRoot, lib), EntriesFile));
                if (info.Exists)
                {
                    bytes = info.Length;
                }
            }
            catch (System.Exception)
            {
                bytes = 0;
            }
            string payload = JsonUtil.Object(("lib", lib), ("entries", active), ("tombstones", tombstones), ("badLines", badLines), ("bytes", bytes));
            string text = "统计 " + lib + "：活跃 " + active.ToString() + " / 墓碑 " + tombstones.ToString() + " / 坏行 " + badLines.ToString() + " / 字节 " + bytes.ToString();
            return DbResult.Success(text, payload, badLines);
        }
        /// <summary>
        /// 删库——目录移入库根 _trash 下的「库名-时间戳」目录（可恢复），注册表摘除；confirm 须与库名完全一致（精确比对）。
        /// </summary>
        /// <param name="libId">库名</param>
        /// <param name="confirm">确认串（须与库名完全一致——精确比对，不忽略大小写与首尾空白；防误删）</param>
        /// <param name="catId">猫 key（空=无猫上下文放行）</param>
        /// <returns>结果（载荷含库名与回收区路径）</returns>
        public DbResult DropLib(string libId, string confirm, string catId)
        {
            string lib = NormalizeLibId(libId);
            if (!LibIdPattern.IsMatch(lib))
            {
                return DbResult.Fail("BAD_ARGS", "库名不合法（小写字母 / 数字 / 短横线，2–32 位）: " + libId);
            }
            // [段1] 确认串精确比对——不 Trim、不转大小写（不可逆动作的保护不得被归一化削掉）
            if (!string.Equals(confirm, lib, StringComparison.Ordinal))
            {
                return DbResult.Fail("BAD_ARGS", "confirm 须与库名完全一致（确认删库）: " + confirm);
            }
            string? deny = DbAccessPolicy.DenyReason(catId, lib);
            if (deny != null)
            {
                return DbResult.Fail("DB_LIB_DENIED", deny);
            }
            lock (_writeGate)
            {
                List<DbLib> libs = new List<DbLib>();
                string indexErr = ReadIndex(libs);
                if (indexErr.Length > 0)
                {
                    return DbResult.Fail("DB_INDEX_UNREADABLE", indexErr);
                }
                DbLib? target = FindLib(libs, lib);
                if (target == null)
                {
                    return DbResult.Fail("DB_LIB_NOT_FOUND", "库未登记: " + lib);
                }
                string trashRoot = Path.Combine(_dbRoot, TrashDir);
                string stamp = NowStamp().Replace(" ", "_").Replace(":", "");
                string trashPath = Path.Combine(trashRoot, lib + "-" + stamp);
                try
                {
                    Directory.CreateDirectory(trashRoot);
                    string libDir = Path.Combine(_dbRoot, lib);
                    if (Directory.Exists(libDir))
                    {
                        Directory.Move(libDir, trashPath);
                    }
                }
                catch (Exception ex)
                {
                    return DbResult.Fail("DB_IO_FAIL", "移入回收区失败: " + ex.Message);
                }
                for (int i = libs.Count - 1; i >= 0; i = i - 1)
                {
                    if (libs[i].Id == target.Id)
                    {
                        libs.RemoveAt(i);
                    }
                }
                string writeErr = WriteIndex(libs);
                if (writeErr.Length > 0)
                {
                    // [段2] 注册表写失败——目录已移走，尽量搬回原处（避免「库还在盘上但已不在注册表」的半删态）
                    try
                    {
                        string libDir = Path.Combine(_dbRoot, lib);
                        if (!Directory.Exists(libDir) && Directory.Exists(trashPath))
                        {
                            Directory.Move(trashPath, libDir);
                        }
                    }
                    catch (Exception)
                    {
                        return DbResult.Fail("DB_IO_FAIL", writeErr + "（目录已移入回收区且注册表未更新，需人工核对: " + trashPath + "）");
                    }
                    return DbResult.Fail("DB_IO_FAIL", writeErr + "（已回滚目录，库未删除）");
                }
                return DbResult.Success("库已移入回收区: " + lib, JsonUtil.Object(("id", lib), ("trash", trashPath)));
            }
        }
        /// <summary>
        /// 重建向量表——按活跃条目逐条嵌入并写 derived/vectors.bin（design-ch4-db.md §12.4）。
        /// </summary>
        /// <param name="libId">库名</param>
        /// <param name="catId">猫 key（空=无猫上下文放行）</param>
        /// <returns>结果（载荷含 lib / entries / model / dim / ms）</returns>
        public DbResult Reindex(string libId, string catId)
        {
            if (_embedding == null)
            {
                return DbResult.Fail("MODEL_NOT_FOUND", "嵌入服务未注入——向量化不可用");
            }
            List<DbEntry> all = new List<DbEntry>();
            int badLines = 0;
            DbResult? openFail = OpenLib(catId, libId, all, ref badLines);
            if (openFail != null)
            {
                return openFail;
            }
            List<DbEntry> active = new List<DbEntry>();
            for (int i = 0; i < all.Count; i = i + 1)
            {
                if (all[i].Del == 0)
                {
                    active.Add(all[i]);
                }
            }
            long startMs = Environment.TickCount64;
            string[] texts = new string[active.Count];
            for (int i = 0; i < active.Count; i = i + 1)
            {
                texts[i] = active[i].Title + "\n" + active[i].Body;
            }
            float[][] vectors;
            string embedError;
            if (!_embedding.TryEmbed(texts, false, out vectors, out embedError))
            {
                return DbResult.Fail("MODEL_NOT_FOUND", embedError);
            }
            if (vectors.Length != active.Count)
            {
                return DbResult.Fail("DB_VECTOR_FAIL", "嵌入行数不符（条目 " + active.Count.ToString() + " / 向量 " + vectors.Length.ToString() + "）");
            }
            DbVectorTable table = new DbVectorTable();
            table.ModelId = _embedding.ModelId;
            table.Dimension = (vectors.Length > 0) ? vectors[0].Length : 0;
            for (int i = 0; i < active.Count; i = i + 1)
            {
                DbVectorRow row = new DbVectorRow();
                row.Id = active[i].Id;
                row.Hash = EntryHash(active[i]);
                row.Vector = vectors[i];
                table.Rows.Add(row);
            }
            string lib = NormalizeLibId(libId);
            string libDir = Path.Combine(_dbRoot, lib);
            try
            {
                DbVectorStore.Write(libDir, table);
            }
            catch (Exception ex)
            {
                return DbResult.Fail("DB_VECTOR_FAIL", "向量表写入失败: " + ex.GetType().Name + ": " + ex.Message);
            }
            long ms = Environment.TickCount64 - startMs;
            string payload = JsonUtil.Object(("lib", lib), ("entries", active.Count), ("model", table.ModelId), ("dim", table.Dimension), ("ms", ms));
            return DbResult.Success("向量表已重建 " + lib + "：条目 " + active.Count.ToString() + " · 模型 " + table.ModelId + " · " + table.Dimension.ToString() + " 维 · " + ms.ToString() + "ms", payload, badLines);
        }
        /// <summary>
        /// 向量通道打分——读向量表 + 查询嵌入 + 余弦；不可用返回 false（note 出声）。
        /// </summary>
        /// <param name="libId">库名</param>
        /// <param name="active">活跃条目</param>
        /// <param name="keywordText">查询文本</param>
        /// <param name="vectorScores">输出：条目 ID → 余弦（截 0）</param>
        /// <param name="note">输出：不可用原因（可用为空串）</param>
        /// <returns>true = 向量通道可用</returns>
        private bool TryVectorScores(string libId, List<DbEntry> active, string keywordText, Dictionary<int, double> vectorScores, out string note)
        {
            note = "";
            if (_embedding == null)
            {
                note = "向量通道未启用（未注入嵌入服务）";
                return false;
            }
            string lib = NormalizeLibId(libId);
            string libDir = Path.Combine(_dbRoot, lib);
            DbVectorTable? table;
            try
            {
                table = DbVectorStore.Read(libDir);
            }
            catch (InvalidDataException ex)
            {
                note = "向量表损坏（" + ex.Message + "）";
                return false;
            }
            if (table == null)
            {
                note = "向量未建（dbAdmin-reindex）";
                return false;
            }
            if (!string.Equals(table.ModelId, _embedding.ModelId, StringComparison.Ordinal))
            {
                note = "向量表模型不符（表 " + table.ModelId + " / 当前 " + _embedding.ModelId + "）——需 dbAdmin-reindex";
                return false;
            }
            float[][] queryVectors;
            string embedError;
            if (!_embedding.TryEmbed(new string[] { keywordText }, true, out queryVectors, out embedError))
            {
                note = "向量通道不可用（" + embedError + "）";
                return false;
            }
            if (queryVectors.Length != 1 || queryVectors[0].Length != table.Dimension)
            {
                note = "向量维度不符（查询 " + ((queryVectors.Length > 0) ? queryVectors[0].Length.ToString() : "0") + " / 表 " + table.Dimension.ToString() + "）——需 dbAdmin-reindex";
                return false;
            }
            Dictionary<int, DbVectorRow> byId = new Dictionary<int, DbVectorRow>();
            for (int i = 0; i < table.Rows.Count; i = i + 1)
            {
                byId[table.Rows[i].Id] = table.Rows[i];
            }
            for (int i = 0; i < active.Count; i = i + 1)
            {
                DbEntry entry = active[i];
                DbVectorRow? row;
                if (!byId.TryGetValue(entry.Id, out row))
                {
                    continue;
                }
                if (!string.Equals(row.Hash, EntryHash(entry), StringComparison.Ordinal))
                {
                    continue;
                }
                double dot = 0;
                for (int d = 0; d < table.Dimension; d = d + 1)
                {
                    dot = dot + (queryVectors[0][d] * row.Vector[d]);
                }
                if (dot < 0)
                {
                    dot = 0;
                }
                vectorScores[entry.Id] = dot;
            }
            return true;
        }
        /// <summary>
        /// 条目内容哈希——body 的 SHA256 前 16 位（小写十六进制；向量失效判据）。
        /// </summary>
        /// <param name="entry">条目</param>
        /// <returns>16 位十六进制哈希</returns>
        private static string EntryHash(DbEntry entry)
        {
            byte[] bytes = Encoding.UTF8.GetBytes(entry.Body);
            byte[] hash = SHA256.HashData(bytes);
            return Convert.ToHexString(hash).ToLowerInvariant().Substring(0, 16);
        }
    }

    /// <summary>
    /// 库服务结果——统一两态：Ok=true 带载荷 / Ok=false 带错误码与说明。
    /// </summary>
    public sealed class DbResult
    {
        /// <summary>
        /// 成功标志（false = 失败，Code / Message 有效）
        /// </summary>
        public bool Ok;

        /// <summary>
        /// 机器码（成功为空；失败为大写下划线码，如 DB_LIB_NOT_FOUND）
        /// </summary>
        public string Code = "";

        /// <summary>
        /// 说明文本（成功给动作摘要；失败给中文原因）
        /// </summary>
        public string Message = "";

        /// <summary>
        /// 载荷（成功时的 JSON 文本；无载荷为空串）
        /// </summary>
        public string Data = "";

        /// <summary>
        /// 本次读取跳过的坏行数（0 = 无坏行；>0 时已逐行出声）
        /// </summary>
        public int BadLines;

        /// <summary>
        /// 成功结果——动作摘要 + 载荷。
        /// </summary>
        /// <param name="message">动作摘要</param>
        /// <param name="data">载荷 JSON（可空）</param>
        /// <returns>成功结果</returns>
        public static DbResult Success(string message, string data)
        {
            return Success(message, data, 0);
        }

        /// <summary>
        /// 成功结果——附坏行计数。
        /// </summary>
        /// <param name="message">动作摘要</param>
        /// <param name="data">载荷 JSON（可空）</param>
        /// <param name="badLines">跳过的坏行数</param>
        /// <returns>成功结果</returns>
        public static DbResult Success(string message, string data, int badLines)
        {
            DbResult result = new DbResult();
            result.Ok = true;
            result.Message = message;
            if (data == null)
            {
                result.Data = "";
            }
            else
            {
                result.Data = data;
            }
            result.BadLines = badLines;
            return result;
        }

        /// <summary>
        /// 失败结果——机器码 + 中文原因。
        /// </summary>
        /// <param name="code">大写下划线码</param>
        /// <param name="message">中文原因</param>
        /// <returns>失败结果</returns>
        public static DbResult Fail(string code, string message)
        {
            DbResult result = new DbResult();
            result.Ok = false;
            result.Code = code;
            result.Message = message;
            result.Data = "";
            result.BadLines = 0;
            return result;
        }
        /// <summary>
        /// 工具回执文本——成功走「结构化头 + 摘要行 + 载荷」三段；失败走 ERR|CODE|msg。
        /// 形态单点：db-* 与 dbAdmin-* 执行积木共用（组翻译积木闭包不跨积木引用，故落服务层）。
        /// </summary>
        /// <param name="tool">工具名（db-put 等）</param>
        /// <param name="target">主来源（库名或 库名#ID；空串省略）</param>
        /// <returns>回执文本</returns>
        public string ToToolText(string tool, string target)
        {
            if (!Ok)
            {
                return "ERR|" + Code + "|" + Message;
            }
            string head = "{\"ok\":true,\"tool\":" + JsonUtil.Str(tool);
            if (target != null && target.Length > 0)
            {
                head = head + ",\"target\":" + JsonUtil.Str(target);
            }
            if (BadLines > 0)
            {
                head = head + ",\"badLines\":" + BadLines.ToString();
            }
            head = head + "}";
            string text = head + "\n" + Message;
            if (Data.Length > 0)
            {
                text = text + "\n" + Data;
            }
            return text;
        }
    }

    /// <summary>
    /// 条目聚合态——同一 ID 的多行记录取 v 最大者后的内存形态。
    /// </summary>
    public sealed class DbEntry
    {
        /// <summary>
        /// 库内自增 ID（从 1 起；删除不复用）
        /// </summary>
        public int Id;

        /// <summary>
        /// 标题（可空；可改、可重名——不承担定位）
        /// </summary>
        public string Title = "";

        /// <summary>
        /// 正文
        /// </summary>
        public string Body = "";

        /// <summary>
        /// 版本号（从 1 起，每次改 +1）
        /// </summary>
        public int V;

        /// <summary>
        /// 墓碑标记（1 = 已删除，物理行保留）
        /// </summary>
        public int Del;

        /// <summary>
        /// 首次写入时刻
        /// </summary>
        public string CreatedAt = "";

        /// <summary>
        /// 最近写入时刻
        /// </summary>
        public string UpdatedAt = "";
    }

    /// <summary>
    /// 库登记条目（`_index.json` 一行）。
    /// </summary>
    public sealed class DbLib
    {
        /// <summary>
        /// 库名（库根下一层目录名）
        /// </summary>
        public string Id = "";

        /// <summary>
        /// 建库时刻
        /// </summary>
        public string CreatedAt = "";
    }

    /// <summary>
    /// 检索结果排序——相关度降序，同分按更新时间倒序、同刻按 ID 倒序。
    /// </summary>
    internal sealed class DbScoreComparer : IComparer<DbEntry>
    {
        /// <summary>
        /// 条目 ID → 相关度分
        /// </summary>
        private readonly Dictionary<int, double> _scores;

        /// <summary>
        /// 构造。
        /// </summary>
        /// <param name="scores">条目 ID → 相关度分</param>
        public DbScoreComparer(Dictionary<int, double> scores)
        {
            _scores = scores;
        }

        /// <summary>
        /// 比较——分高者在前；同分按更新时间倒序、同刻按 ID 倒序（新者在前）。
        /// </summary>
        /// <param name="left">条目 A</param>
        /// <param name="right">条目 B</param>
        /// <returns>比较结果</returns>
        public int Compare(DbEntry? left, DbEntry? right)
        {
            if (left == null && right == null)
            {
                return 0;
            }
            if (left == null)
            {
                return 1;
            }
            if (right == null)
            {
                return -1;
            }
            double leftScore = _scores[left.Id];
            double rightScore = _scores[right.Id];
            if (leftScore != rightScore)
            {
                return rightScore.CompareTo(leftScore);
            }
            int byTime = string.CompareOrdinal(right.UpdatedAt, left.UpdatedAt);
            if (byTime != 0)
            {
                return byTime;
            }
            return right.Id.CompareTo(left.Id);
        }
    }
}
