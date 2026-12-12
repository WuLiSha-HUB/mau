using System;
using System.Collections.Generic;
using System.IO;
using System.Text.Json;
using System.Threading;
using System.Threading.Tasks;
using Mau.Runtime;
using CatHome4.Contracts;
using Xunit;

namespace CatHome4.Core.Tests
{
    /// <summary>
    /// 会话图片固化缓存测试（A451）——图片首次进入前文即复制为会话副本、前文引用改指副本；
    /// 源图被覆盖后副本字节与前文引用不变；会话清理时缓存目录整体删除。
    /// </summary>
    [Collection("GlobalToolState")]
    public sealed class SessionImageCacheTests
    {
        /// <summary>
        /// Mock LLM——恒返回纯文本（一轮即收，不产生工具调用）。
        /// </summary>
        private sealed class MockLlm : ILlmRuntime
        {
            /// <summary>
            /// 流式对话——纯文本回复。
            /// </summary>
            /// <param name="messages">消息序列</param>
            /// <param name="tools">工具定义</param>
            /// <param name="userId">用户标识</param>
            /// <param name="ct">取消令牌</param>
            /// <returns>事件流</returns>
            public async IAsyncEnumerable<LlmStreamEvent> ChatStream(LlmMessage[] messages, ToolSpec[] tools, string userId = "", [System.Runtime.CompilerServices.EnumeratorCancellation] CancellationToken ct = default)
            {
                yield return new LlmStreamEvent(LlmStreamKind.Text, "ok");
                await Task.Yield();
                yield return new LlmStreamEvent(LlmStreamKind.Done, "");
            }
        }

        /// <summary>建唯一临时目录（已创建）。</summary>
        /// <param name="prefix">目录名前缀</param>
        /// <returns>目录绝对路径</returns>
        private static string NewTempDir(string prefix)
        {
            string dir = Path.Combine(Path.GetTempPath(), prefix + Guid.NewGuid().ToString("N"));
            Directory.CreateDirectory(dir);
            return dir;
        }

        /// <summary>构造测试会话——前文文件与视图文件都落在指定会话目录内。</summary>
        /// <param name="sessionDir">会话目录</param>
        /// <returns>会话实体</returns>
        private static CH4.ChatSession CreateSession(string sessionDir)
        {
            CH4.ToolRegistry.Init(new ToolSpec[0], null, null);
            CH4.ChatSession.AuthorizedToolNamesProvider = null;
            ChatContext ctx = new ChatContext();
            SessionStore store = new SessionStore(Path.Combine(sessionDir, "s1.jsonl"));
            CH4.SessionViewStore viewStore = new CH4.SessionViewStore(Path.Combine(sessionDir, "s1.view.jsonl"));
            OA oa = new OA(new ThreadGuard());
            CH4.ChatSession session = new CH4.ChatSession("s1", "s1", ctx, store, new MockLlm(), oa, new ToolSpec[0], delegate (string name, string args) { return "ERR|NO_TOOL|" + name; }, viewStore);
            session.SetCatKey("s1");
            return session;
        }

        /// <summary>泵会话直到 Idle——上限 500 帧（防死循环）。</summary>
        /// <param name="session">会话</param>
        private static void PumpUntilIdle(CH4.ChatSession session)
        {
            for (int i = 0; i < 500; i = i + 1)
            {
                session.Pump();
                Thread.Sleep(5);
                if (session.IsIdle && i >= 2)
                {
                    break;
                }
            }
        }

        /// <summary>前文中首条带图片附件的消息的 ImagesJson（空串=无）。</summary>
        /// <param name="session">会话</param>
        /// <returns>ImagesJson</returns>
        private static string FirstImagesJson(CH4.ChatSession session)
        {
            LlmMessage[] all = session.Context.GetMessages();
            for (int i = 0; i < all.Length; i = i + 1)
            {
                if (all[i].ImagesJson != null && all[i].ImagesJson.Length > 0)
                {
                    return all[i].ImagesJson;
                }
            }
            return "";
        }

        /// <summary>ImagesJson 首元素路径。</summary>
        /// <param name="imagesJson">引用数组 JSON</param>
        /// <returns>首个路径</returns>
        private static string FirstPath(string imagesJson)
        {
            using (JsonDocument doc = JsonUtil.ParseStrict(imagesJson))
            {
                return doc.RootElement[0].GetString();
            }
        }

        /// <summary>
        /// 固化：源图复制进会话 images 目录、前文引用改指副本；源图被覆盖重写后副本字节与前文引用均不变。
        /// </summary>
        [Fact]
        public void Inject_CopiesToSessionDir_SourceOverwriteKeepsCopy()
        {
            string sessionDir = NewTempDir("cat4sic_");
            string srcDir = NewTempDir("cat4sic_src_");
            string src = Path.Combine(srcDir, "shot.png");
            byte[] original = new byte[] { 1, 2, 3, 4, 5, 6, 7, 8 };
            File.WriteAllBytes(src, original);
            CH4.ChatSession session = CreateSession(sessionDir);
            session.PostUserMessage("看图", "user", JsonUtil.Array(new string[] { src }));
            PumpUntilIdle(session);
            string imagesJson = FirstImagesJson(session);
            Assert.NotEqual("", imagesJson);
            string cached = FirstPath(imagesJson);
            Assert.StartsWith(Path.Combine(sessionDir, "images"), cached, StringComparison.Ordinal);
            Assert.Equal(original, File.ReadAllBytes(cached));
            // 源图被覆盖重写——副本与前文引用都不变（前缀稳定性判据）
            File.WriteAllBytes(src, new byte[] { 9, 9, 9, 9 });
            Assert.Equal(original, File.ReadAllBytes(cached));
            Assert.Equal(cached, FirstPath(FirstImagesJson(session)));
        }

        /// <summary>
        /// 去重：两个内容相同的源图 → 会话缓存只落一份文件。
        /// </summary>
        [Fact]
        public void Inject_SameContent_ProducesSingleFile()
        {
            string sessionDir = NewTempDir("cat4sic_");
            string srcDir = NewTempDir("cat4sic_src_");
            string a = Path.Combine(srcDir, "a.png");
            string b = Path.Combine(srcDir, "b.png");
            byte[] bytes = new byte[] { 7, 7, 7, 7, 7 };
            File.WriteAllBytes(a, bytes);
            File.WriteAllBytes(b, bytes);
            CH4.ChatSession session = CreateSession(sessionDir);
            session.PostUserMessage("看图", "user", JsonUtil.Array(new string[] { a, b }));
            PumpUntilIdle(session);
            string cacheDir = Path.Combine(sessionDir, "images");
            Assert.True(Directory.Exists(cacheDir));
            Assert.Single(Directory.GetFiles(cacheDir));
        }

        /// <summary>
        /// http(s) 引用不固化——原样保留（远端图不属于会话字节）。
        /// </summary>
        [Fact]
        public void Inject_HttpUrl_PreservedVerbatim()
        {
            string sessionDir = NewTempDir("cat4sic_");
            CH4.ChatSession session = CreateSession(sessionDir);
            string url = "https://example.com/a.png";
            session.PostUserMessage("看图", "user", JsonUtil.Array(new string[] { url }));
            PumpUntilIdle(session);
            Assert.Equal(url, FirstPath(FirstImagesJson(session)));
            Assert.False(Directory.Exists(Path.Combine(sessionDir, "images")));
        }

        /// <summary>
        /// 清理：ClearImageCache 删除整个 images 目录（session.new / session clear 同语义）。
        /// </summary>
        [Fact]
        public void ClearImageCache_RemovesDirectory()
        {
            string sessionDir = NewTempDir("cat4sic_");
            string srcDir = NewTempDir("cat4sic_src_");
            string src = Path.Combine(srcDir, "shot.png");
            File.WriteAllBytes(src, new byte[] { 3, 3, 3 });
            CH4.ChatSession session = CreateSession(sessionDir);
            session.PostUserMessage("看图", "user", JsonUtil.Array(new string[] { src }));
            PumpUntilIdle(session);
            string cacheDir = Path.Combine(sessionDir, "images");
            Assert.True(Directory.Exists(cacheDir));
            session.ClearImageCache();
            Assert.False(Directory.Exists(cacheDir));
        }
    }
}
