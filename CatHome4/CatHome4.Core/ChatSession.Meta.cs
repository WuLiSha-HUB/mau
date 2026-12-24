using System;
using System.Collections.Generic;
using System.Text;
using System.Text.Json;
using Mau.Contracts;
using Mau.Runtime;

namespace CH4
{
    /// <summary>
    /// 宿主会话实体——会话元数据持久化段（A201 · design-ch4-protocol §十三）。
    /// 会话自身参数（实例 ID / displayName / 时间戳 / 前文三项 / 两级 token 累计）独立落盘，
    /// 与 cat.cfg（配置面）· jsonl（真实前文）· view.jsonl（视图前文）并列——重启可恢复。
    /// </summary>
    internal sealed partial class ChatSession
    {
        // A485——元数据落点 / 显示名两个提供者迁入 ChatSessionServices（_services.SessionMetaPathProvider / DisplayNameProvider）

        /// <summary>会话实例 ID——session.new 生成（显示用；不参与 LLM 请求身份与网关缓存命名空间）</summary>
        private string _sessionInstanceId = "";

        /// <summary>会话创建时刻——Unix 毫秒（session.new 重置；启动无文件时按首建生成）</summary>
        private long _sessionCreatedAt;

        /// <summary>最近一轮 token 三项快照——每次请求结算时捕获（读面空闲回落源 + 元数据落盘数据源；A202）</summary>
        private SessionTokens _lastRoundTokens;

        /// <summary>最近一次请求的前文长度（token）——落盘快照；未发起请求时读面回落此值（A202）</summary>
        private long _persistedContextTokens;

        /// <summary>最后活跃时刻落盘快照（session.json LastActiveAt）——内存前文变动时刻为 0 时读面回落源（A225b）</summary>
        private long _persistedLastActiveAt;

        /// <summary>前文总字符数——轮末 / 恢复时刷新（state 段读此缓存，不逐帧重算）</summary>
        private long _contextChars;

        /// <summary>会话实例 ID——显示用（不参与 LLM 请求身份）</summary>
        public string SessionInstanceId
        {
            get
            {
                return _sessionInstanceId;
            }
        }

        /// <summary>会话创建时刻——Unix 毫秒</summary>
        public long SessionCreatedAt
        {
            get
            {
                return _sessionCreatedAt;
            }
        }

        /// <summary>
        /// 设置会话显示名——session.new 时按当前 cat.cfg 刷新（A201：displayName 随新会话取最新）。
        /// </summary>
        /// <param name="displayName">显示名（空 = 保持原值）</param>
        public void SetDisplayName(string displayName)
        {
            if (displayName == null || displayName.Length == 0)
            {
                return;
            }
            _displayName = displayName;
        }

        /// <summary>
        /// 载入会话元数据——启动恢复（装配层构造后调用）。
        /// 文件缺失 = 首建（生成实例 ID + 创建时刻）；损坏 = 按首建处理（落盘器已出声）。
        /// displayName 不取文件值——构造注入的 cat.cfg 现值更权威。
        /// </summary>
        public void LoadMeta()
        {
            SessionMeta meta = _persistence.LoadMeta();
            long now = DateTimeOffset.UtcNow.ToUnixTimeMilliseconds();
            if (meta == null)
            {
                _sessionInstanceId = SessionStore.NewSessionId();
                _sessionCreatedAt = now;
                // A221 首建——把当前注入面冻结进快照（无档会话以本次启动面为起点）
                SaveMeta();
                return;
            }
            _sessionInstanceId = meta.SessionId == null ? "" : meta.SessionId;
            if (_sessionInstanceId.Length == 0)
            {
                _sessionInstanceId = SessionStore.NewSessionId();
            }
            _sessionCreatedAt = meta.CreatedAt;
            _persistedLastActiveAt = meta.LastActiveAt;
            _sessionPrompt = meta.SessionTokens.Prompt;
            _sessionCacheHit = meta.SessionTokens.CacheHit;
            _sessionCompletion = meta.SessionTokens.Completion;
            // A202 请求边界态恢复——轮级三项 + 六态累计 + 计数 + 耗时 + Note（落什么恢复什么；相位不恢复）
            _lastRoundTokens = meta.RoundTokens;
            _persistedContextTokens = meta.ContextTokens;
            _requestCount = (int)meta.RoundRequests;
            _toolCallCount = (int)meta.RoundTools;
            lock (_phaseLock)
            {
                _phaseAccumMs[PhaseWait] = meta.RoundPhases.Wait;
                _phaseAccumMs[PhaseLink] = meta.RoundPhases.Link;
                _phaseAccumMs[PhaseThink] = meta.RoundPhases.Think;
                _phaseAccumMs[PhaseTool] = meta.RoundPhases.Tool;
                _phaseAccumMs[PhaseRun] = meta.RoundPhases.Run;
                _phaseAccumMs[PhaseReply] = meta.RoundPhases.Reply;
            }
            ApplyPersistedNote(meta.Note);
            _contextChars = meta.ContextChars;
            // A221 旧档补写——快照缺失（升级前落的档）时以本次注入面为起点冻结
            if (meta.Tools == null || meta.Tools.Length == 0)
            {
                SaveMeta();
            }
        }

        /// <summary>
        /// 落盘会话元数据——A202 唯一常规写点 = 每次 API 请求结算后（usage 处置点），
        /// 另加 session.new 初始态（与真实前文面 / 视图面同批即时落盘）。覆盖式原子写；失败出声不阻断。
        /// </summary>
        private void SaveMeta()
        {
            if (!_persistence.HasMetaStore)
            {
                return;
            }
            _contextChars = ComputeContextChars();
            SessionMeta meta = new SessionMeta();
            meta.SessionId = _sessionInstanceId;
            meta.CatId = _id;
            meta.DisplayName = _displayName;
            meta.CreatedAt = _sessionCreatedAt;
            long active = _context.LastChangeAt;
            meta.LastActiveAt = active > 0 ? active : _sessionCreatedAt;
            meta.ContextCount = _context.GetMessageCount();
            meta.ContextChars = _contextChars;
            meta.ContextTokens = ContextTokensKnown;
            SessionTokens st = new SessionTokens();
            st.Prompt = _sessionPrompt;
            st.CacheHit = _sessionCacheHit;
            st.Completion = _sessionCompletion;
            meta.SessionTokens = st;
            meta.RoundTokens = _lastRoundTokens;
            // A202 请求边界态——六态累计（含活跃态实时增量）+ 计数 + 耗时 + Note
            string stateName;
            int requests;
            var ms = GetRunState(out stateName, out requests);
            SessionPhases phases = new SessionPhases();
            phases.Wait = ms["wait"];
            phases.Link = ms["link"];
            phases.Think = ms["think"];
            phases.Tool = ms["tool"];
            phases.Run = ms["run"];
            phases.Reply = ms["reply"];
            meta.RoundPhases = phases;
            meta.RoundRequests = requests;
            meta.RoundTools = _toolCallCount;
            meta.RoundElapsedMs = ComputeRoundElapsedMs();
            meta.Note = BuildPersistedNote();
            // A221 工具面快照——与 system prompt 同命：随会话落盘，重启原样恢复
            meta.Tools = BuildPersistedTools();
            _persistence.SaveMeta(meta);
        }

        /// <summary>
        /// 捕获本轮 token 三项快照——结算时调用（此后内存值即清零；读面空闲回落此快照）。
        /// </summary>
        /// <returns>本轮三项快照</returns>
        private SessionTokens CaptureRoundTokens()
        {
            SessionTokens t = new SessionTokens();
            t.Prompt = _usagePrompt;
            t.CacheHit = _usageCacheHit;
            t.Completion = _usageCompletion;
            return t;
        }

        /// <summary>
        /// 前文总字符数——全消息 Content 长度之和（轮末 / 恢复时按需计算，不逐帧）。
        /// </summary>
        /// <returns>字符总数</returns>
        private long ComputeContextChars()
        {
            LlmMessage[] all = _context.GetMessages();
            long total = 0;
            for (int i = 0; i < all.Length; i = i + 1)
            {
                string content = all[i].Content;
                if (content != null)
                {
                    total = total + content.Length;
                }
            }
            return total;
        }
        /// <summary>前文总字符数缓存失效判据——上次计算时的前文变动时刻（Unix 毫秒）</summary>
        private long _contextCharsChangeAt;
        /// <summary>前文总字符数缓存失效判据——上次计算时的消息条数</summary>
        private int _contextCharsCount;
        /// <summary>
        /// 前文总字符数读数面——前文有变动（变更时刻或条数变化）才重算，否则直接返回缓存值（不逐帧全量重算）。
        /// </summary>
        /// <returns>字符总数</returns>
        private long ContextCharsKnown()
        {
            long changeAt = _context.LastChangeAt;
            int count = _context.GetMessageCount();
            if (changeAt != _contextCharsChangeAt || count != _contextCharsCount)
            {
                _contextChars = ComputeContextChars();
                _contextCharsChangeAt = changeAt;
                _contextCharsCount = count;
            }
            return _contextChars;
        }

        /// <summary>
        /// 本轮起算 → 当前的耗时毫秒——roundsum 载荷与元数据落盘共用单点（A202）。
        /// </summary>
        /// <returns>耗时毫秒（轮未起表 = 0）</returns>
        private long ComputeRoundElapsedMs()
        {
            if (_roundStartTick <= 0)
            {
                return 0;
            }
            long ms = (System.Diagnostics.Stopwatch.GetTimestamp() - _roundStartTick) * 1000 / System.Diagnostics.Stopwatch.Frequency;
            if (ms < 0)
            {
                return 0;
            }
            return ms;
        }

        /// <summary>
        /// 构建 Note 持久化形态——任务列表 + 索引 + 完成数（A202；空计划 = 空数组）。
        /// </summary>
        /// <returns>Note 落盘形态</returns>
        private SessionNote BuildPersistedNote()
        {
            SessionNote note = new SessionNote();
            if (_noteTasks == null || _noteTasks.Length == 0)
            {
                note.Tasks = new string[0];
            }
            else
            {
                note.Tasks = _noteTasks;
            }
            note.Current = _noteCurrent;
            note.Done = _noteDone;
            return note;
        }

        /// <summary>
        /// 应用落盘 Note——启动恢复（A202；未完成计划在下一轮轮末按现有机制继续自动拉起——莎 2026-10-06 批准）。
        /// </summary>
        /// <param name="note">落盘形态（Tasks 空 = 无计划，不改内存态）</param>
        private void ApplyPersistedNote(SessionNote note)
        {
            if (note.Tasks == null || note.Tasks.Length == 0)
            {
                return;
            }
            _noteTasks = note.Tasks;
            _noteCurrent = (int)note.Current;
            _noteDone = (int)note.Done;
            if (_noteCurrent < 0)
            {
                _noteCurrent = 0;
            }
            if (_noteCurrent >= _noteTasks.Length)
            {
                _noteCurrent = _noteTasks.Length - 1;
            }
        }

        /// <summary>
        /// 构建工具面持久化形态——当前注入面快照（A221；逐字节冻结，重启恢复原样沿用）。
        /// </summary>
        /// <returns>工具面快照（注入面为空 = null）</returns>
        private SessionToolSpec[] BuildPersistedTools()
        {
            if (_tools == null || _tools.Length == 0)
            {
                return null;
            }
            SessionToolSpec[] tools = new SessionToolSpec[_tools.Length];
            for (int i = 0; i < _tools.Length; i = i + 1)
            {
                SessionToolSpec item = new SessionToolSpec();
                item.Name = _tools[i].Name;
                item.Description = _tools[i].Description;
                item.ParametersJson = _tools[i].ParametersJson;
                tools[i] = item;
            }
            return tools;
        }
    }
}
