using System;
using System.Collections.Generic;
using System.IO;
using System.Text.RegularExpressions;
using Mau.Runtime;

namespace CH4
{
    /// <summary>
    /// 对话路径标注——reply 文本内本地路径的可达判定（A453 · design-ch4-chat-paths.md）。
    /// 只回答「哪些片段可达」并给出解析后的绝对路径；不做文本切分、不做 Markdown 语义（展示归前端）。
    /// 形态谱三类：根寻址 / Windows 绝对 / Unix 绝对（引号包裹按不带引号的片段判定）。
    /// 判定基准 = 猫级受控根（<see cref="ToolCatContext"/>）——根外一律不可达，不可达不产出。
    /// </summary>
    public static class ChatPathLinker
    {
        /// <summary>尾部剥离字符——句读、括号与成对引号从片段尾部移除（中英文并集）</summary>
        private const string TailTrimChars = ".,;:!?)]}>，。；：！？）】」』》、”’";

        /// <summary>路径字符类排除集——空白、尖括号、竖线、星号、问号与全部引号（含中文引号 / 书名号）</summary>
        private const string PathStopClass = "\\s\"'`<>|*?\u201C\u201D‘’「」『』《》";

        /// <summary>Windows 绝对路径——盘符 + 分隔符起头</summary>
        private static readonly Regex WinAbsPattern = new Regex(
            @"(?<![A-Za-z0-9_])([A-Za-z]:[\\/][^" + PathStopClass + @"\r\n\t]*)",
            RegexOptions.Compiled);

        /// <summary>Unix 绝对路径——单斜杠起头（排除 // 协议相对与词内斜杠）</summary>
        private static readonly Regex UnixAbsPattern = new Regex(
            @"(?<![\w:./\\-])(/[^" + PathStopClass + @"\r\n\t]*)",
            RegexOptions.Compiled);

        /// <summary>行号后缀——:line / :line:col / #Lnn（识别时剥离，不进标注 key）</summary>
        private static readonly Regex LineSuffixPattern = new Regex(
            @"(:[0-9]+(:[0-9]+)?|#L[0-9]+)$",
            RegexOptions.Compiled);

        /// <summary>根寻址正则缓存锁</summary>
        private static readonly object RootRegexLock = new object();

        /// <summary>根寻址正则缓存键——根 id 集合排序串（集合变化即换表）</summary>
        private static string _rootRegexKey = "";

        /// <summary>根寻址正则缓存实例——按当前根 id 集合构造</summary>
        private static Regex _rootRegex = null;

        /// <summary>
        /// 构造块载荷的 links 映射——key = 文本原文片段（剥离行号与尾标点后），value = {resolved, kind}。
        /// </summary>
        /// <param name="text">回复正文（本方法不改写文本）</param>
        /// <param name="catKey">猫 key（解析猫级根表；空串 = 不判定）</param>
        /// <returns>可达项映射（无命中返回空表）</returns>
        public static Dictionary<string, object> BuildLinks(string text, string catKey)
        {
            Dictionary<string, object> links = new Dictionary<string, object>();
            if (string.IsNullOrEmpty(text) || string.IsNullOrEmpty(catKey))
            {
                return links;
            }
            try
            {
                FileSystemService fs = ToolCatContext.ResolveCatFileSystem(catKey);
                if (fs == null)
                {
                    LogStore.Add("CatHome4", 2, "路径标注跳过：猫级文件系统未注册 | " + catKey, "CHAT");
                    return links;
                }
                Dictionary<string, string> roots = fs.DescribeRoots();
                if (roots == null || roots.Count == 0)
                {
                    LogStore.Add("CatHome4", 2, "路径标注跳过：猫级根表为空 | " + catKey, "CHAT");
                    return links;
                }
                List<string> candidates = CollectCandidates(text, roots);
                for (int i = 0; i < candidates.Count; i = i + 1)
                {
                    string cand = candidates[i];
                    if (links.ContainsKey(cand))
                    {
                        continue;
                    }
                    string resolved = "";
                    string kind = "";
                    if (TryAccept(fs, cand, out resolved, out kind))
                    {
                        Dictionary<string, string> item = new Dictionary<string, string>();
                        item["resolved"] = resolved;
                        item["kind"] = kind;
                        links[cand] = item;
                    }
                }
            }
            catch (Exception ex)
            {
                links.Clear();
                LogStore.Add("CatHome4", 2, "路径标注失败（本块不带 links）| " + ex.Message, "CHAT");
            }
            return links;
        }

        /// <summary>
        /// 候选片段收集——根寻址 / Windows 绝对 / Unix 绝对三类形态，去重保序，清洗行号与尾标点。
        /// </summary>
        /// <param name="text">回复正文</param>
        /// <param name="roots">猫级根表（id → 规范路径）</param>
        /// <returns>候选片段列表（原文形态，已清洗）</returns>
        private static List<string> CollectCandidates(string text, Dictionary<string, string> roots)
        {
            List<string> list = new List<string>();
            HashSet<string> seen = new HashSet<string>(StringComparer.Ordinal);
            Regex rootPattern = GetRootAddressPattern(roots);
            if (rootPattern != null)
            {
                Collect(rootPattern, text, true, list, seen);
            }
            Collect(WinAbsPattern, text, false, list, seen);
            Collect(UnixAbsPattern, text, false, list, seen);
            return list;
        }

        /// <summary>
        /// 单正则收集——命中组逐条清洗后入列。
        /// </summary>
        /// <param name="pattern">形态正则</param>
        /// <param name="text">回复正文</param>
        /// <param name="rootAddress">是否根寻址形态（命中组 1 = 根 id，组 2 = 相对段）</param>
        /// <param name="list">输出列表</param>
        /// <param name="seen">去重集合</param>
        private static void Collect(Regex pattern, string text, bool rootAddress, List<string> list, HashSet<string> seen)
        {
            MatchCollection matches = pattern.Matches(text);
            for (int i = 0; i < matches.Count; i = i + 1)
            {
                string raw = rootAddress
                    ? matches[i].Groups[1].Value + ":" + matches[i].Groups[2].Value
                    : matches[i].Groups[1].Value;
                string clean = CleanCandidate(raw);
                if (clean.Length == 0)
                {
                    continue;
                }
                if (seen.Add(clean))
                {
                    list.Add(clean);
                }
            }
        }

        /// <summary>
        /// 候选清洗——剥行号后缀与尾标点；剥空返回空串。
        /// </summary>
        /// <param name="raw">原始片段</param>
        /// <returns>清洗后的片段</returns>
        private static string CleanCandidate(string raw)
        {
            string s = raw;
            for (int guard = 0; guard < 3; guard = guard + 1)
            {
                string before = s;
                s = s.TrimEnd(TailTrimChars.ToCharArray());
                Match m = LineSuffixPattern.Match(s);
                if (m.Success)
                {
                    s = s.Substring(0, s.Length - m.Length);
                }
                if (string.Equals(before, s, StringComparison.Ordinal))
                {
                    break;
                }
            }
            return s;
        }

        /// <summary>
        /// 单路径接受判定——解析 + 存在性检查（解析越界 / 非法一律视为不可达，不抛）。
        /// </summary>
        /// <param name="fs">猫级文件系统</param>
        /// <param name="addressed">待解析路径（根寻址或绝对）</param>
        /// <param name="resolved">解析后的绝对路径</param>
        /// <param name="kind">file / dir</param>
        /// <returns>true = 可达</returns>
        private static bool TryAccept(FileSystemService fs, string addressed, out string resolved, out string kind)
        {
            resolved = "";
            kind = "";
            try
            {
                resolved = fs.Resolve(addressed, false);
            }
            catch (UnauthorizedAccessException)
            {
                return false;
            }
            catch (ArgumentException)
            {
                return false;
            }
            catch (NotSupportedException)
            {
                return false;
            }
            catch (IOException)
            {
                return false;
            }
            if (File.Exists(resolved))
            {
                kind = "file";
                return true;
            }
            if (Directory.Exists(resolved))
            {
                kind = "dir";
                return true;
            }
            return false;
        }

        /// <summary>
        /// 根寻址正则——按当前根 id 集合构造（集合变化自动换表；id 大小写不敏感）。
        /// </summary>
        /// <param name="roots">猫级根表</param>
        /// <returns>根寻址正则（根表为空返回 null）</returns>
        private static Regex GetRootAddressPattern(Dictionary<string, string> roots)
        {
            if (roots == null || roots.Count == 0)
            {
                return null;
            }
            List<string> ids = new List<string>(roots.Keys);
            ids.Sort(StringComparer.Ordinal);
            string key = string.Join(",", ids);
            lock (RootRegexLock)
            {
                if (_rootRegex != null && string.Equals(_rootRegexKey, key, StringComparison.Ordinal))
                {
                    return _rootRegex;
                }
                string alternation = "";
                for (int i = 0; i < ids.Count; i = i + 1)
                {
                    if (i > 0)
                    {
                        alternation = alternation + "|";
                    }
                    alternation = alternation + Regex.Escape(ids[i]);
                }
                string pattern = "(?<![\\w:/\\\\.-])(" + alternation + "):(?![\\/\\\\]{2})([^" + PathStopClass + @"\r\n\t]+)";
                _rootRegex = new Regex(pattern, RegexOptions.Compiled | RegexOptions.IgnoreCase);
                _rootRegexKey = key;
                return _rootRegex;
            }
        }
    }
}
