using System;
using System.Collections.Generic;
using System.IO;
using Mau.Runtime;
using Xunit;

namespace CatHome4.Core.Tests
{
    /// <summary>
    /// 路径标注测试（A453）——形态谱 / 可达判定 / 行号剥离 / 根外拒绝 / 空猫键零回归。
    /// 夹具：临时目录注册为单根（troot），真文件 a.css 与 sub/b.png 作为可达样本。
    /// </summary>
    public sealed class ChatPathLinkerTests : IDisposable
    {
        /// <summary>临时根目录</summary>
        private readonly string _root;

        /// <summary>测试猫 key（全局注册表隔离键）</summary>
        private readonly string _catKey;

        /// <summary>建立夹具——临时根 + 样本文件 + 猫级文件系统注册</summary>
        public ChatPathLinkerTests()
        {
            _root = Path.Combine(Path.GetTempPath(), "cat4path_" + Guid.NewGuid().ToString("N"));
            Directory.CreateDirectory(_root);
            Directory.CreateDirectory(Path.Combine(_root, "sub"));
            File.WriteAllText(Path.Combine(_root, "a.css"), "x");
            File.WriteAllText(Path.Combine(_root, "sub", "b.png"), "x");
            _catKey = "pathcat_" + Guid.NewGuid().ToString("N");
            WorkspaceConfig.RootEntry entry = new WorkspaceConfig.RootEntry();
            entry.Id = "troot";
            entry.Path = _root;
            entry.Writable = true;
            WorkspaceConfig.RootEntry[] roots = new WorkspaceConfig.RootEntry[] { entry };
            CH4.ToolCatContext.UpdateCatFileSystem(_catKey, roots, Path.Combine(_root, "recycle"));
        }

        /// <summary>释放夹具——注销猫级文件系统 + 尽力删除临时目录</summary>
        public void Dispose()
        {
            CH4.ToolCatContext.RemoveCatFileSystem(_catKey);
            try
            {
                Directory.Delete(_root, true);
            }
            catch (Exception ex)
            {
                System.Diagnostics.Trace.WriteLine("[ChatPathLinkerTests] 清理临时目录失败：" + ex.Message);
            }
        }

        /// <summary>单条链接取值——不存在返回 null。</summary>
        /// <param name="links">标注映射</param>
        /// <param name="key">原文片段</param>
        /// <returns>resolved / kind 映射</returns>
        private static Dictionary<string, string> Item(Dictionary<string, object> links, string key)
        {
            object value;
            if (!links.TryGetValue(key, out value))
            {
                return null;
            }
            return value as Dictionary<string, string>;
        }

        /// <summary>根寻址形态——命中且解析为绝对路径。</summary>
        [Fact]
        public void BuildLinks_RootAddress_ResolvesToAbsolute()
        {
            Dictionary<string, object> links = CH4.ChatPathLinker.BuildLinks("见 troot:a.css 的样式。", _catKey);
            Dictionary<string, string> item = Item(links, "troot:a.css");
            Assert.NotNull(item);
            Assert.Equal(Path.Combine(_root, "a.css"), item["resolved"]);
            Assert.Equal("file", item["kind"]);
        }

        /// <summary>目录形态——kind = dir。</summary>
        [Fact]
        public void BuildLinks_Directory_KindIsDir()
        {
            Dictionary<string, object> links = CH4.ChatPathLinker.BuildLinks("目录 troot:sub 存在。", _catKey);
            Dictionary<string, string> item = Item(links, "troot:sub");
            Assert.NotNull(item);
            Assert.Equal("dir", item["kind"]);
        }

        /// <summary>不可达——不落标注（不存在 / 根外一律剔除）。</summary>
        [Fact]
        public void BuildLinks_MissingPath_NotIncluded()
        {
            Dictionary<string, object> links = CH4.ChatPathLinker.BuildLinks("troot:nope.css 不存在。", _catKey);
            Assert.Empty(links);
        }

        /// <summary>行号后缀——识别时剥离，key 不含 :42。</summary>
        [Fact]
        public void BuildLinks_StripsLineSuffix()
        {
            Dictionary<string, object> links = CH4.ChatPathLinker.BuildLinks("troot:a.css:42 处。", _catKey);
            Assert.True(links.ContainsKey("troot:a.css"));
            Assert.False(links.ContainsKey("troot:a.css:42"));
        }

        /// <summary>空猫键——不判定（零回归；旧调用点 / 载入补差）。</summary>
        [Fact]
        public void BuildLinks_EmptyCatKey_ReturnsEmpty()
        {
            Dictionary<string, object> links = CH4.ChatPathLinker.BuildLinks("troot:a.css", "");
            Assert.Empty(links);
        }

        /// <summary>伪根名——不在根表内的前缀不当路径（http 等 scheme 天然排除）。</summary>
        [Fact]
        public void BuildLinks_UnknownRootPrefix_NotIncluded()
        {
            Dictionary<string, object> links = CH4.ChatPathLinker.BuildLinks("https://example.com/a.css 与 file:///a.css", _catKey);
            Assert.Empty(links);
        }
        /// <summary>引号包裹——ASCII 双引号 / 单引号 / 中文引号三种形态各自独立成立，且 key 不带引号。</summary>
        [Fact]
        public void BuildLinks_QuotedPaths_KeyWithoutQuotes()
        {
            string abs = Path.Combine(_root, "a.css");
            AssertQuotedLinked("\"" + abs + "\"", abs);
            AssertQuotedLinked("'" + abs + "'", abs);
            AssertQuotedLinked("\u201c" + abs + "\u201d", abs);
            AssertQuotedLinked("\"troot:a.css\"", "troot:a.css");
            AssertQuotedLinked("\u201ctroot:a.css\u201d", "troot:a.css");
        }

        /// <summary>单形态断言——文本中只有该写法时应命中指定 key，且不残留带引号的 key。</summary>
        /// <param name="text">包裹形态（含引号）</param>
        /// <param name="expectedKey">期望的 key（不含引号）</param>
        private void AssertQuotedLinked(string text, string expectedKey)
        {
            Dictionary<string, object> links = CH4.ChatPathLinker.BuildLinks("见 " + text + " 处。", _catKey);
            Assert.True(links.ContainsKey(expectedKey), "形态 " + text + " 未命中；实际 keys=" + string.Join(" | ", links.Keys));
            foreach (string k in links.Keys)
            {
                bool tail = k.EndsWith("\u201d", StringComparison.Ordinal)
                    || k.EndsWith("\u2019", StringComparison.Ordinal)
                    || k.EndsWith("\u300d", StringComparison.Ordinal)
                    || k.EndsWith("\u300f", StringComparison.Ordinal);
                Assert.False(tail, "残留引号 key=" + k);
            }
        }
        /// <summary>中文双引号句内紧邻——两个引号包裹路径无空格分隔时各自成立（不吞并后续文本）。</summary>
        [Fact]
        public void BuildLinks_ChineseQuotesAdjacent_NoSwallow()
        {
            Dictionary<string, object> links = CH4.ChatPathLinker.BuildLinks("见\u201ctroot:a.css\u201d与\u201ctroot:sub\u201d两处。", _catKey);
            Assert.True(links.ContainsKey("troot:a.css"), "第一个中文引号形态未命中；实际 keys=" + string.Join(" | ", links.Keys));
            Assert.True(links.ContainsKey("troot:sub"), "第二个中文引号形态未命中；实际 keys=" + string.Join(" | ", links.Keys));
        }
    }
}
