using System;
using System.Collections.Generic;
using System.Text;
using System.Threading.Tasks;
using Mau.Contracts;
using Mau.Runtime;

namespace CH4
{
    /// <summary>
    /// 轮末总结服务（A486 · R3a）——轮末调度 LLMSimpleRequest 产出总结块，并把总结文本合成播报音频。
    /// 自 ChatSession 抽出：本轮输入缓冲 / 在途工单 / 开关自持；OA · 视图存储 · 依赖集合 · 猫 key / 显示名读取经构造注入。
    /// </summary>
    internal sealed class RoundSummaryService
    {
        /// <summary>工单 owner ID——独立于会话工具工单（避免 RemoveByOwner 互扰）</summary>
        private const long OwnerId = 2;

        /// <summary>工单超时帧上限——一次性 LLM 调用（现实耗时约 60 s；2400 帧 = 240 秒上限，100ms/帧）</summary>
        private const long TimeoutFrames = 2400;

        /// <summary>后段提示词（拼在待总结内容之后——固定分隔符，界定待总结范围；格式要求单点在 A433 三段式前段，此处只引用不复述）。</summary>
        private const string PromptTail = "\n——以上为本轮全部往来（用户输入与你自己的回复按序合并）。请按上面的三段式要求，用第一人称给出总结。";

        /// <summary>中间段合成序号——避免同毫秒同名（临时文件，拼接成功后删除）</summary>
        private static int _segmentSeq;

        /// <summary>工单平台——LLMSimpleRequest 投单与回收</summary>
        private readonly OA _oa;

        /// <summary>视图存储——总结块落点</summary>
        private readonly SessionViewStore _viewStore;

        /// <summary>对外依赖集合——总结 LLM 配置 / 播报配置两个提供者</summary>
        private readonly ChatSessionServices _services;

        /// <summary>猫 key 读取（构造期未定——SetCatKey 后才就位，按调用时点取值）</summary>
        private readonly Func<string> _catKeyProvider;

        /// <summary>显示名读取（会话态现值）</summary>
        private readonly Func<string> _displayNameProvider;

        /// <summary>轮末总结开关——值源=外观配置池条目字段（A244 迁入；无生效外观=关）；关则轮末零成本跳过</summary>
        private bool _enabled;

        /// <summary>本轮 user 文本缓冲——轮末总结输入（全部 user 按序合并）</summary>
        private readonly StringBuilder _userBuf = new StringBuilder();

        /// <summary>本轮 text 缓冲——轮末总结输入（全部 text 按序合并）</summary>
        private readonly StringBuilder _textBuf = new StringBuilder();

        /// <summary>在途总结工单 officeId——0=无在途；&gt;0=待回收（谁发谁收，会话内自持）</summary>
        private long _officeId;

        /// <summary>在途总结块时间戳——固定插在 roundsum 之后（= roundsum ts + 1）</summary>
        private long _pendingTs;

        /// <summary>
        /// 构造——依赖显式注入。
        /// </summary>
        /// <param name="oa">工单平台</param>
        /// <param name="viewStore">视图存储（总结块落点）</param>
        /// <param name="services">对外依赖集合</param>
        /// <param name="catKeyProvider">猫 key 读取</param>
        /// <param name="displayNameProvider">显示名读取</param>
        public RoundSummaryService(OA oa, SessionViewStore viewStore, ChatSessionServices services, Func<string> catKeyProvider, Func<string> displayNameProvider)
        {
            _oa = oa;
            _viewStore = viewStore;
            _services = services == null ? new ChatSessionServices() : services;
            _catKeyProvider = catKeyProvider;
            _displayNameProvider = displayNameProvider;
        }

        /// <summary>猫 key——调用时点取值（SetCatKey 后到达）</summary>
        private string CatKey
        {
            get
            {
                string key = _catKeyProvider == null ? "" : _catKeyProvider();
                return key == null ? "" : key;
            }
        }

        /// <summary>显示名——调用时点取值</summary>
        private string DisplayName
        {
            get
            {
                string name = _displayNameProvider == null ? "" : _displayNameProvider();
                return name == null ? "" : name;
            }
        }

        /// <summary>设置轮末总结开关——catcfg.apply 即时应用（A244 起值源=外观配置池条目）。</summary>
        /// <param name="value">true=每轮结束后调度 LLMSimpleRequest 产出总结块</param>
        public void SetEnabled(bool value)
        {
            _enabled = value;
        }

        /// <summary>本轮输入缓冲清零——新轮起点（全部 user / 全部 text 按序累积）。</summary>
        public void ResetRoundBuffers()
        {
            _userBuf.Clear();
            _textBuf.Clear();
        }

        /// <summary>本轮 user 文本入缓冲——全部 user 按序；sys 注入不计入。</summary>
        /// <param name="text">user 文本</param>
        public void AppendUserText(string text)
        {
            _userBuf.AppendLine(text);
        }

        /// <summary>本轮 text 入缓冲——全部 text 按序：工具轮间隙文本与最终回复同收。</summary>
        /// <param name="text">回复文本</param>
        public void AppendText(string text)
        {
            if (text != null && text.Length > 0)
            {
                _textBuf.AppendLine(text);
            }
        }

        /// <summary>
        /// RoundSummary——轮末调度：组 prompt 并投 LLMSimpleRequest 服务工单（开关开 + 配置可用 + 有内容时才发）。
        /// 谁发谁收——officeId 记入 _officeId，由 Pump 每帧轮询回收。
        /// </summary>
        /// <param name="insertTs">总结块时间戳（= roundsum ts + 1——固定插在轮末统计之后）</param>
        public void Post(long insertTs)
        {
            _officeId = 0;
            _pendingTs = insertTs;
            if (!_enabled)
            {
                return;
            }
            string[] llm = _services.RoundSummaryLlmProvider != null ? _services.RoundSummaryLlmProvider(CatKey) : null;
            if (llm == null || llm.Length < 3 || llm[0].Length == 0 || llm[1].Length == 0 || llm[2].Length == 0)
            {
                return;
            }
            string content = BuildContent();
            if (content.Length == 0)
            {
                return;
            }
            long officeId = _oa.Post(OwnerId, "SVC", "LLMSimpleRequest", TimeoutFrames);
            if (officeId <= 0)
            {
                LogStore.Add("CatHome4", 2, "轮末总结发单失败（OA.Post 未受理）: cat=" + CatKey, "CHAT");
                return;
            }
            _oa.SetStr(officeId, OwnerId, "endpoint", llm[0]);
            _oa.SetStr(officeId, OwnerId, "apikey", llm[1]);
            _oa.SetStr(officeId, OwnerId, "model", llm[2]);
            _oa.SetStr(officeId, OwnerId, "system", BuildPromptHead());
            _oa.SetStr(officeId, OwnerId, "content", content);
            _officeId = officeId;
        }

        /// <summary>
        /// RoundSummary——在途工单回收（每帧调用）：闭合即取回执注入总结块；超时亦出声（失败可见）。
        /// </summary>
        public void Pump()
        {
            if (_officeId <= 0)
            {
                return;
            }
            long officeId = _officeId;
            OfficeState st = _oa.GetStatus(officeId);
            if (st != OfficeState.Closed && st != OfficeState.TimeOut)
            {
                return;
            }
            _officeId = 0;
            string result = "";
            Office office = _oa.GetOffice(officeId);
            if (office.Result.Strs != null && office.Result.Strs.ContainsKey("result"))
            {
                result = office.Result.Strs["result"];
            }
            _oa.RemoveByOwner(OwnerId);
            if (st == OfficeState.TimeOut)
            {
                result = "ERR|TIMEOUT|轮末总结超时";
            }
            if (result.Length == 0)
            {
                result = "ERR|EMPTY|轮末总结无可读回执";
            }
            long ts = _pendingTs > 0 ? _pendingTs : ViewTimestamp();
            string audioName = "";
            if (!result.StartsWith("ERR|", StringComparison.Ordinal))
            {
                audioName = BuildSummaryAudioName(CatKey, ts);
            }
            _viewStore.AppendRoundSummaryNote(result, ts, audioName);
            // A247——总结自动出声（外观配置启用时；失败记 Log、不影响轮次）；A265——音频名与块 payload 同源
            if (audioName.Length > 0)
            {
                Speak(result, audioName);
            }
        }

        /// <summary>视图时间戳——Unix 毫秒（与会话侧 ViewTimestamp 同口径）</summary>
        /// <returns>Unix 毫秒</returns>
        private static long ViewTimestamp()
        {
            return DateTimeOffset.UtcNow.ToUnixTimeMilliseconds();
        }

        /// <summary>RoundSummary 前段提示词——按猫身份生成的第一人称视角（向用户交代，不做第三方总结）。A433：强结构化三段式（我做了什么 / 结果如何 / 下一步）+ 全文 50 字硬上限；特殊字符与读音适配交 TTS 接口处理，提示词不再约束。</summary>
        /// <returns>system 提示词</returns>
        private string BuildPromptHead()
        {
            string name = DisplayName;
            if (name.Length == 0)
            {
                name = CatKey;
            }
            return "你是「" + name + "」。这一轮你刚做完事，现在向用户亲口交代。"
                + "严格按下面三段式输出，全文不超过 50 个字（含标点），三句连成一段、不换行。\n"
                + "第一句·我做了什么：第一人称、动词开头，一句话说清本轮的主线动作。\n"
                + "第二句·结果如何：给最关键的结果或具体信息——做成了什么、查到了什么、卡在哪。\n"
                + "第三句·下一步：只在有未完成事项时写一句打算；没有就不写，不许凑句。\n"
                + "三句之外不要加任何东西。整体用口语、像当面说话；只说自己的动作与结果，不复述用户的要求；"
                + "不用「用户」「助手」「该轮」这类旁观措辞；不要客套、不要编号、不要分点、不要标题。";
        }

        /// <summary>
        /// RoundSummary——本轮待总结内容：全部 user + 全部 text 按序合并 + 后段提示词（固定分隔符）。
        /// </summary>
        /// <returns>普通段文本（轮内无内容返回空串）</returns>
        private string BuildContent()
        {
            StringBuilder sb = new StringBuilder();
            sb.Append(_userBuf.ToString());
            sb.Append(_textBuf.ToString());
            if (sb.Length == 0)
            {
                return "";
            }
            sb.Append(PromptTail);
            return sb.ToString();
        }

        /// <summary>
        /// RoundSummary——总结文本自动出声：外观配置启用时后台合成并播放（不阻塞主线程；失败记 Log、不影响轮次）。
        /// A371——「总结成音频」关闭（或外观为空）时仍产只含提示音的单文件：总结播放保留，只是不出人声。
        /// </summary>
        /// <param name="text">总结文本（非 ERR| 的正常总结）</param>
        /// <param name="audioName">拼接后单文件名（与块 payload 同源，A265）</param>
        private void Speak(string text, string audioName)
        {
            Func<string, string[]> provider = _services.SummaryAudioProvider;
            if (provider == null || text.Length == 0)
            {
                return;
            }
            string catKey = CatKey;
            string[] cfg = provider(catKey);
            if (cfg == null || cfg.Length < 2)
            {
                return;
            }
            // A371——「总结成音频」关闭时不再整条跳过：仍产只含提示音的单文件（总结播放保留，仅不出人声）
            bool chimeOnly = !string.Equals(cfg[0], "1", StringComparison.Ordinal);
            string voice = chimeOnly ? "" : (cfg[1] == null ? "" : cfg[1]);
            string displayName = ResolveSpeakName(catKey);
            Task.Run(delegate ()
            {
                try
                {
                    RunSummarySpeak(catKey, displayName, voice, text, audioName, chimeOnly);
                }
                catch (Exception ex)
                {
                    LogStore.Add("CatHome4", 3, "轮末总结播报异常: " + ex.Message, "CHAT");
                }
            });
        }

        /// <summary>
        /// 播报名解析——固定 key 走中文转义（majordomo 的 displayName 不可改，espeak 读英文不自然）；
        /// 其余猫用 displayName（可改名调整读音），空则回落 catKey。
        /// </summary>
        /// <param name="catKey">猫 key</param>
        /// <returns>播报名（不含「说」）</returns>
        private string ResolveSpeakName(string catKey)
        {
            if (string.Equals(catKey, "majordomo", StringComparison.Ordinal))
            {
                return "大管家";
            }
            string name = DisplayName;
            return name.Length > 0 ? name : catKey;
        }

        /// <summary>
        /// 总结播报执行体（后台线程）——三段（提示音 / 播报名 / 正文）合成后装配成单文件（A265）。
        /// 单文件即前端可点播资产：块 payload 的 audio 名与本文件名同源（按轮次时间戳派生，块先落盘不回转写）。
        /// A350：本机播放入队已退场——本方法只产文件，播放归前端（服务端不触碰音频设备）。
        /// </summary>
        /// <param name="catKey">猫 key（日志定位用）</param>
        /// <param name="displayName">猫显示名（播报名 = displayName + 说）</param>
        /// <param name="voice">正文音色（外观池 ttsStyle；空=服务默认）</param>
        /// <param name="text">总结正文</param>
        /// <param name="audioName">拼接后单文件名（与块 payload 同源）</param>
        /// <param name="chimeOnly">只产提示音（A371——TTS 关闭时总结播放保留：跳过播报名与正文，单文件只含提示音）</param>
        private static void RunSummarySpeak(string catKey, string displayName, string voice, string text, string audioName, bool chimeOnly)
        {
            ITtsService tts = null;
            if (!DataBox.TryResolve<ITtsService>(out tts) || tts == null)
            {
                LogStore.Add("CatHome4", 2, "轮末总结播报跳过——ITtsService 未注入", "CHAT");
                return;
            }
            // [段0] 提示音——固定资产（钟声）；缺失由 ResolveChimePath 记 WARN 后跳过
            List<string> segments = new List<string>();
            List<string> temps = new List<string>();
            string chimePath = ResolveChimePath();
            if (chimePath.Length > 0)
            {
                segments.Add(chimePath);
            }
            // A371——chimeOnly：外观池「总结成音频」关闭时只产提示音单文件（总结播放保留、不出人声）
            if (!chimeOnly)
            {
                // [段1] 播报名——全局默认音色（先告诉听众是谁在说）
                // 🔴 莎 2026-11-14 裁：**播报名用全局 audio.voice、正文用该猫外观池 ttsStyle，二者不同属预期**——
                //    不是缺陷、不要"顺便统一"（有人问过"为什么换声音"，答案是设计如此）。
                string intro = displayName == null || displayName.Length == 0 ? "" : displayName + "说";
                if (intro.Length > 0)
                {
                    string introFile = SpeakOne(tts, intro, ResolveGlobalVoice(), catKey);
                    if (introFile.Length > 0)
                    {
                        segments.Add(introFile);
                        temps.Add(introFile);
                    }
                }
                // [段2] 正文——该猫外观音色
                string bodyFile = SpeakOne(tts, text, voice, catKey);
                if (bodyFile.Length > 0)
                {
                    segments.Add(bodyFile);
                    temps.Add(bodyFile);
                }
            }
            if (segments.Count == 0)
            {
                LogStore.Add("CatHome4", 2, "轮末总结播报跳过——无可播段", "CHAT");
                return;
            }
            // [段3] 装配成单文件——块 payload 与前端点播共用此文件（A265 / A350）
            string dir = ResolveSummaryAudioDir();
            if (dir.Length == 0)
            {
                LogStore.Add("CatHome4", 2, "轮末总结播报跳过——产物目录不可用", "CHAT");
                return;
            }
            string joined = System.IO.Path.Combine(dir, audioName);
            string joinError = Mau.Runtime.WavAssembler.Join(segments.ToArray(), joined);
            if (joinError.Length > 0)
            {
                // 装配失败——单文件资产不存在，前端点播 404 即如实不可用；中间段保留供人工排查
                LogStore.Add("CatHome4", 2, "轮末总结装配失败: " + joinError, "CHAT");
                return;
            }
            for (int i = 0; i < temps.Count; i = i + 1)
            {
                DeleteQuiet(temps[i]);
            }
            LogStore.Add("CatHome4", 1, "轮末总结播报产物就绪（前端点播）: " + audioName, "CHAT");
        }

        /// <summary>
        /// 静默删文件——中间段合成产物清理（失败只记日志，不影响已完成的拼接与播放）。
        /// </summary>
        /// <param name="path">待删路径</param>
        private static void DeleteQuiet(string path)
        {
            try
            {
                if (path != null && path.Length > 0 && System.IO.File.Exists(path))
                {
                    System.IO.File.Delete(path);
                }
            }
            catch (Exception ex)
            {
                LogStore.Add("CatHome4", 2, "轮末总结临时段清理失败: " + ex.Message + " | " + path, "CHAT");
            }
        }

        /// <summary>
        /// 单段合成产物路径——临时文件名（拼接成功后删除，不入资产面）。
        /// </summary>
        /// <param name="dir">产物目录</param>
        /// <returns>WAV 全路径</returns>
        private static string BuildSummarySegmentPath(string dir)
        {
            int seq = System.Threading.Interlocked.Increment(ref _segmentSeq);
            return System.IO.Path.Combine(dir, "tmp_summary_" + DateTime.Now.ToString("yyyyMMdd_HHmmss_fff") + "_" + seq.ToString() + ".wav");
        }

        /// <summary>单段合成——失败 1 秒退避重试 1 次，仍失败记 Log 即返回空串（不影响后续段）；只产临时文件，播放与拼接归调用方。</summary>
        /// <param name="tts">语音合成服务</param>
        /// <param name="text">待合成文本</param>
        /// <param name="voice">音色（空=服务默认）</param>
        /// <param name="catKey">猫 key（日志定位用）</param>
        /// <returns>合成产物路径；失败空串</returns>
        private static string SpeakOne(ITtsService tts, string text, string voice, string catKey)
        {
            if (text == null || text.Length == 0)
            {
                return "";
            }
            string dir = ResolveSummaryAudioDir();
            if (dir.Length == 0)
            {
                LogStore.Add("CatHome4", 2, "轮末总结播报跳过——产物目录不可用（audio.out_dir）", "CHAT");
                return "";
            }
            string outPath = BuildSummarySegmentPath(dir);
            // 文本规范化（数字 / 符号 / 链接的可朗读化）——交给合成前一步，服务端不做业务层改写
            string spoken = NormalizeForSpeech(text);
            string synthError = tts.Synthesize(spoken, voice, outPath);
            if (synthError.Length > 0)
            {
                // A455——云端 TTS 偶发断流：1 秒退避后重试 1 次，仍失败才按空段跳过（调用方按段跳过）
                LogStore.Add("CatHome4", 2, "轮末总结合成失败（1 秒后重试）: " + synthError + " | cat=" + catKey, "CHAT");
                System.Threading.Thread.Sleep(1000);
                synthError = tts.Synthesize(spoken, voice, outPath);
            }
            if (synthError.Length > 0)
            {
                LogStore.Add("CatHome4", 2, "轮末总结合成失败: " + synthError + " | cat=" + catKey, "CHAT");
                return "";
            }
            return outPath;
        }

        /// <summary>
        /// 全局默认音色——audio.voice 落盘值优先，未落盘回落内置默认 stella；空=服务默认音色。
        /// </summary>
        /// <returns>音色名</returns>
        private static string ResolveGlobalVoice()
        {
            ConfigStore cfg = null;
            if (!DataBox.TryResolve<ConfigStore>(out cfg) || cfg == null)
            {
                return "";
            }
            string voice = cfg.Get("audio.voice", "stella");
            if (voice == null)
            {
                return "";
            }
            return voice;
        }

        /// <summary>
        /// 播报文本归一——点分版本号逐位转汉字（cn2an 会把 1.8.152 的尾段按数值读成「一百五十二」）。
        /// 只处理点分数字（版本号形态）；数量类数字保持原样由 G2P 按量词读。
        /// </summary>
        /// <param name="text">原始文本</param>
        /// <returns>播报用文本（无版本号则原样返回）</returns>
        private static string NormalizeForSpeech(string text)
        {
            if (text == null || text.Length == 0)
            {
                return text;
            }
            // 同音替换——只换词表内的明确错读（如「重来 → 虫来」），词表外原样
            string replaced = text;
            for (int r = 0; r < SpeechReplacements.Length; r = r + 1)
            {
                replaced = replaced.Replace(SpeechReplacements[r][0], SpeechReplacements[r][1]);
            }
            return System.Text.RegularExpressions.Regex.Replace(replaced, @"\d+(?:\.\d+)+", delegate (System.Text.RegularExpressions.Match match)
            {
                string value = match.Value;
                StringBuilder sb = new StringBuilder(value.Length * 2);
                for (int i = 0; i < value.Length; i = i + 1)
                {
                    char c = value[i];
                    if (c == '.')
                    {
                        sb.Append('点');
                    }
                    else if (c >= '0' && c <= '9')
                    {
                        sb.Append("零一二三四五六七八九"[c - '0']);
                    }
                    else
                    {
                        sb.Append(c);
                    }
                }
                return sb.ToString();
            });
        }

        /// <summary>
        /// 播报同音替换表——只收明确读错的词（词表源自 Kokoro 时代：ZHG2P 按分词选音，独词形态下「重」读成 zhòng）。
        /// 词表外一律不动；新增词目须先实测确认读错（判例：「重来/重做/重跑」读 zhòng，「重启/重新/重量/重要」正确）。
        /// 🔴 A348 判定：云端 TTS 下**保留**——替换后读 chóng，音正确、代价仅字面（播报只出声不显示文本）；
        /// 云端是否本来就读对，ASR 回读无法区分同形字，须人耳试听才能定，故保守保留。
        /// </summary>
        private static readonly string[][] SpeechReplacements = new string[][]
        {
            new string[] { "重来", "虫来" },
            new string[] { "重做", "虫做" },
            new string[] { "重跑", "虫跑" }
        };

        /// <summary>
        /// 轮末总结提示音路径——A371：固定落 console 静态资产区 `html/assets/audio/roundsummary_chime.wav`
        /// （与字体同类复用素材，随 sync-html 三区同步、经 console 端点持久化；不再走部署包根 assets 副本）。
        /// 缺失记 WARN 并跳过（不阻断播报）。
        /// </summary>
        /// <returns>提示音绝对路径；缺失空串</returns>
        private static string ResolveChimePath()
        {
            string path = System.IO.Path.Combine(AppContext.BaseDirectory, "html", "assets", "audio", "roundsummary_chime.wav");
            if (System.IO.File.Exists(path))
            {
                return path;
            }
            LogStore.Add("CatHome4", 2, "轮末总结提示音缺失（html/assets/audio/roundsummary_chime.wav）——跳过提示音", "CHAT");
            return "";
        }

        /// <summary>
        /// 总结音频产物目录——TTS 服务产物目录（数据根 Data/tts，固定落点；不可用返回空串，不猜目录）。
        /// </summary>
        /// <returns>目录全路径；不可用空串</returns>
        private static string ResolveSummaryAudioDir()
        {
            ITtsService tts = null;
            string dir = "";
            if (DataBox.TryResolve<ITtsService>(out tts) && tts != null)
            {
                dir = tts.OutputDir;
            }
            if (dir.Length == 0)
            {
                return "";
            }
            try
            {
                if (!System.IO.Directory.Exists(dir))
                {
                    System.IO.Directory.CreateDirectory(dir);
                }
            }
            catch (Exception)
            {
                return "";
            }
            return dir;
        }

        /// <summary>
        /// 总结音频单文件名（A265）——按轮次时间戳 + 猫 key 派生：块先落盘、合成在后台，名字必须可预算（视图层条目不改写）。
        /// </summary>
        /// <param name="catKey">猫 key</param>
        /// <param name="ts">轮末时间戳（毫秒）</param>
        /// <returns>文件名（不含目录）</returns>
        private static string BuildSummaryAudioName(string catKey, long ts)
        {
            string stamp = DateTimeOffset.FromUnixTimeMilliseconds(ts).LocalDateTime.ToString("yyyyMMdd_HHmmss_fff");
            return "summary_" + stamp + "_" + SafeNameSegment(catKey) + ".wav";
        }

        /// <summary>
        /// 文件名片段清洗——只留字母数字与下划线/连字符（猫 key 进文件名，禁路径分隔符与非法字符）。
        /// </summary>
        /// <param name="raw">原始片段</param>
        /// <returns>安全片段（无可用字符 = "cat"）</returns>
        private static string SafeNameSegment(string raw)
        {
            if (raw == null || raw.Length == 0)
            {
                return "cat";
            }
            System.Text.StringBuilder sb = new System.Text.StringBuilder();
            for (int i = 0; i < raw.Length; i = i + 1)
            {
                char c = raw[i];
                if ((c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || c == '-')
                {
                    sb.Append(c);
                }
            }
            if (sb.Length == 0)
            {
                return "cat";
            }
            return sb.ToString();
        }
    }
}
