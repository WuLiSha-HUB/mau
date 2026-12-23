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
    /// 系统注入（sys 入口）测试——A219 后端面：来源值域 / 前缀加工 / 双队列门禁 / systemautomessage 视图块 / 人工缺省兼容 / 轮首取尽。
    /// </summary>
    [Collection("GlobalToolState")]
    public class ChatSessionSystemInjectTests
    {
        /// <summary>
        /// Mock LLM——固定纯文本回复（系统注入门禁与标记测试不涉工具）。
        /// </summary>
        private sealed class PlainLlm : ILlmRuntime
        {
            /// <summary>ChatStream 调用次数</summary>
            public int CallCount = 0;

            /// <summary>
            /// 流式对话——恒定文本回复。
            /// </summary>
            /// <param name="messages">消息序列</param>
            /// <param name="tools">工具定义</param>
            /// <param name="userId">用户标识</param>
            /// <param name="ct">取消令牌</param>
            /// <returns>事件流</returns>
            public async IAsyncEnumerable<LlmStreamEvent> ChatStream(LlmMessage[] messages, ToolSpec[] tools, string userId = "", [System.Runtime.CompilerServices.EnumeratorCancellation] CancellationToken ct = default)
            {
                CallCount = CallCount + 1;
                yield return new LlmStreamEvent(LlmStreamKind.Text, "ok");
                await Task.Yield();
                yield return new LlmStreamEvent(LlmStreamKind.Done, "");
            }
        }

        /// <summary>
        /// 构造测试会话——临时前文 / 视图文件 + Mock LLM（工具面仅 Note）。
        /// </summary>
        /// <param name="llm">LLM 运行时</param>
        /// <param name="viewStore">输出——视图层实例（载荷断言用）</param>
        /// <returns>会话实体</returns>
        private static CH4.ChatSession CreateSession(PlainLlm llm, out CH4.SessionViewStore viewStore)
        {
            List<ToolSpec> regSpecs = new List<ToolSpec>();
            regSpecs.Add(new ToolSpec("Note", "Note 任务追踪", "{}"));
            CH4.ToolRegistry.Init(regSpecs.ToArray(), null, null);
            ChatContext ctx = new ChatContext();
            string tmp = Path.Combine(Path.GetTempPath(), "cat4sysinj_" + Guid.NewGuid().ToString("N") + ".jsonl");
            SessionStore store = new SessionStore(tmp);
            OA oa = new OA(new ThreadGuard());
            ToolSpec[] tools = new ToolSpec[] { new ToolSpec("Note", "Note 任务追踪", "{}") };
            viewStore = new CH4.SessionViewStore(Path.Combine(Path.GetTempPath(), "cat4sysinj_" + Guid.NewGuid().ToString("N") + ".view.jsonl"));
            return new CH4.ChatSession("test-session", "test", ctx, store, llm, oa, tools, delegate (string name, string args) { return "ERR|NO_TOOL|" + name; }, viewStore, null);
        }

        /// <summary>
        /// 泵会话直到 Idle——委托 TestPump.UntilIdle（帧数 + 墙钟双限）。
        /// </summary>
        /// <param name="session">会话</param>
        private static void PumpUntilIdle(CH4.ChatSession session)
        {
            TestPump.UntilIdle(session);
        }

        /// <summary>提取前文全部 user 消息内容（写入序）。</summary>
        /// <param name="session">会话</param>
        /// <returns>user 消息内容数组</returns>
        private static List<string> UserContents(CH4.ChatSession session)
        {
            List<string> list = new List<string>();
            LlmMessage[] all = session.Context.GetMessages();
            for (int i = 0; i < all.Length; i = i + 1)
            {
                if (all[i].Role == LlmRole.User)
                {
                    list.Add(all[i].Content);
                }
            }
            return list;
        }

        /// <summary>取视图层最后一条指定类型的载荷 JSON（无则空串）。</summary>
        /// <param name="viewStore">视图层</param>
        /// <param name="renderType">渲染类型</param>
        /// <returns>载荷 JSON</returns>
        private static string LastPayload(CH4.SessionViewStore viewStore, string renderType)
        {
            CH4.ViewBlock[] blocks = viewStore.GetBlocks();
            for (int i = blocks.Length - 1; i >= 0; i = i - 1)
            {
                if (blocks[i].RenderType == renderType)
                {
                    return blocks[i].Payload;
                }
            }
            return "";
        }

        /// <summary>取视图层指定类型载荷 JSON 数组（到达序）。</summary>
        /// <param name="viewStore">视图层</param>
        /// <param name="renderType">渲染类型</param>
        /// <returns>载荷 JSON 数组</returns>
        private static List<string> Payloads(CH4.SessionViewStore viewStore, string renderType)
        {
            List<string> list = new List<string>();
            CH4.ViewBlock[] blocks = viewStore.GetBlocks();
            for (int i = 0; i < blocks.Length; i = i + 1)
            {
                if (blocks[i].RenderType == renderType)
                {
                    list.Add(blocks[i].Payload);
                }
            }
            return list;
        }

        /// <summary>
        /// 来源值域——未知来源拒绝（参数面零容忍：不静默回落）。
        /// </summary>
        [Fact]
        public void PostSystemMessage_UnknownKind_Rejected()
        {
            PlainLlm llm = new PlainLlm();
            CH4.SessionViewStore viewStore;
            CH4.ChatSession session = CreateSession(llm, out viewStore);
            int before = session.Context.GetMessages().Length;
            string r = session.PostSystemMessage("majordomo", "内容");
            Assert.StartsWith("ERR|BAD_ARGS", r);
            Assert.Equal(before, session.Context.GetMessages().Length);
            Assert.Equal(0, llm.CallCount);
        }

        /// <summary>
        /// 空内容拒绝——空白串不入队。
        /// </summary>
        [Fact]
        public void PostSystemMessage_EmptyContent_Rejected()
        {
            PlainLlm llm = new PlainLlm();
            CH4.SessionViewStore viewStore;
            CH4.ChatSession session = CreateSession(llm, out viewStore);
            Assert.StartsWith("ERR|BAD_ARGS", session.PostSystemMessage("systemauto", "   "));
            Assert.StartsWith("ERR|BAD_ARGS", session.PostSystemMessage("systemauto", null));
        }

        /// <summary>
        /// systemauto 受理——行头前缀入前文 + 落 systemautomessage 块（载荷 source）。
        /// </summary>
        [Fact]
        public void PostSystemMessage_SystemAuto_PrefixAndSysBlock()
        {
            PlainLlm llm = new PlainLlm();
            CH4.SessionViewStore viewStore;
            CH4.ChatSession session = CreateSession(llm, out viewStore);
            Assert.Equal("OK", session.PostSystemMessage("systemauto", "（系统自动 · 测试）内容"));
            PumpUntilIdle(session);
            List<string> users = UserContents(session);
            Assert.Single(users);
            Assert.StartsWith(CH4.ChatSession.SysInjectPrefix, users[0]);
            Assert.EndsWith("内容", users[0]);
            Assert.Empty(Payloads(viewStore, "user"));
            using (JsonDocument doc = JsonDocument.Parse(LastPayload(viewStore, "systemautomessage")))
            {
                Assert.Equal("systemauto", doc.RootElement.GetProperty("source").GetString());
                Assert.StartsWith(CH4.ChatSession.SysInjectPrefix, doc.RootElement.GetProperty("text").GetString());
            }
        }

        /// <summary>
        /// 人工输入——落 user 块，载荷不含 source（缺省即人工）。
        /// </summary>
        [Fact]
        public void PostUserMessage_HumanPayload_NoSourceField()
        {
            PlainLlm llm = new PlainLlm();
            CH4.SessionViewStore viewStore;
            CH4.ChatSession session = CreateSession(llm, out viewStore);
            Assert.True(session.PostUserMessage("人工一行"));
            PumpUntilIdle(session);
            Assert.Empty(Payloads(viewStore, "systemautomessage"));
            using (JsonDocument doc = JsonDocument.Parse(LastPayload(viewStore, "user")))
            {
                Assert.Equal("人工一行", doc.RootElement.GetProperty("text").GetString());
                JsonElement ignored;
                Assert.False(doc.RootElement.TryGetProperty("source", out ignored));
            }
        }

        /// <summary>
        /// 混合注入——系统与人工各落各自块型，且前文顺序按入队序（到达序）。
        /// </summary>
        [Fact]
        public void MixedInject_OrderAndMark()
        {
            PlainLlm llm = new PlainLlm();
            CH4.SessionViewStore viewStore;
            CH4.ChatSession session = CreateSession(llm, out viewStore);
            Assert.Equal("OK", session.PostSystemMessage("systemauto", "系统条"));
            Assert.True(session.PostUserMessage("人工条"));
            PumpUntilIdle(session);
            List<string> users = UserContents(session);
            Assert.Equal(2, users.Count);
            Assert.StartsWith(CH4.ChatSession.SysInjectPrefix, users[0]);
            Assert.Equal("人工条", users[1]);
            List<string> sysBlocks = Payloads(viewStore, "systemautomessage");
            Assert.Single(sysBlocks);
            using (JsonDocument doc = JsonDocument.Parse(sysBlocks[0]))
            {
                Assert.Equal("systemauto", doc.RootElement.GetProperty("source").GetString());
            }
            List<string> userBlocks = Payloads(viewStore, "user");
            Assert.Single(userBlocks);
            using (JsonDocument doc = JsonDocument.Parse(userBlocks[0]))
            {
                Assert.Equal("人工条", doc.RootElement.GetProperty("text").GetString());
            }
        }

        /// <summary>
        /// 轮首取尽——同帧多条入队合并为一轮（一次 LLM 调用，前文两条 user 依序）。
        /// </summary>
        [Fact]
        public void Queue_DrainAllInOneRound()
        {
            PlainLlm llm = new PlainLlm();
            CH4.SessionViewStore viewStore;
            CH4.ChatSession session = CreateSession(llm, out viewStore);
            Assert.True(session.PostUserMessage("第一条"));
            Assert.True(session.PostUserMessage("第二条"));
            PumpUntilIdle(session);
            Assert.Equal(1, llm.CallCount);
            List<string> users = UserContents(session);
            Assert.Equal(2, users.Count);
            Assert.Equal("第一条", users[0]);
            Assert.Equal("第二条", users[1]);
        }

        /// <summary>
        /// 路径判定——人工（user / 空 / null）false；系统族名（含延迟族）true。
        /// </summary>
        [Fact]
        public void IsSysSource_HumanAndSystem()
        {
            Assert.False(CH4.ChatSession.IsSysSource("user"));
            Assert.False(CH4.ChatSession.IsSysSource(""));
            Assert.False(CH4.ChatSession.IsSysSource(null));
            Assert.True(CH4.ChatSession.IsSysSource("systemauto"));
            Assert.True(CH4.ChatSession.IsSysSource("sleep"));
            Assert.True(CH4.ChatSession.IsSysSource("timer"));
            Assert.True(CH4.ChatSession.IsSysSource("delay"));
            Assert.True(CH4.ChatSession.IsSysSource("restart"));
        }

        /// <summary>
        /// 停机态门禁——宿主重启中系统注入与人工输入同被拒（失败可见，不静默）。
        /// </summary>
        [Fact]
        public void PostSystemMessage_HostRestarting_Rejected()
        {
            PlainLlm llm = new PlainLlm();
            CH4.SessionViewStore viewStore;
            CH4.ChatSession session = CreateSession(llm, out viewStore);
            DataBox.Set<string>("global", "host_restart_state", "requested");
            try
            {
                Assert.StartsWith("ERR|HOST_RESTARTING", session.PostSystemMessage("systemauto", "内容"));
                Assert.False(session.PostUserMessage("人工一行"));
                Assert.Equal(0, llm.CallCount);
            }
            finally
            {
                DataBox.Set<string>("global", "host_restart_state", "");
            }
        }

        /// <summary>
        /// 桥入口目标解析——空目标 / 会话不存在各报 ERR；命中则经会话 sys 入口受理。
        /// </summary>
        [Fact]
        public void ChatBridge_PostSystemMessage_CatLookup()
        {
            CH4.ChatBridge bridge = new CH4.ChatBridge(null);
            Assert.StartsWith("ERR|BAD_ARGS", bridge.PostSystemMessage("", "systemauto", "x"));
            Assert.StartsWith("ERR|NO_CAT", bridge.PostSystemMessage("nope", "systemauto", "x"));
            PlainLlm llm = new PlainLlm();
            CH4.SessionViewStore viewStore;
            CH4.ChatSession session = CreateSession(llm, out viewStore);
            bridge.RegisterSession(session);
            Assert.Equal("OK", bridge.PostSystemMessage("test-session", "systemauto", "经桥注入"));
            PumpUntilIdle(session);
            List<string> users = UserContents(session);
            Assert.Single(users);
            Assert.StartsWith(CH4.ChatSession.SysInjectPrefix, users[0]);
            Assert.EndsWith("经桥注入", users[0]);
        }

        /// <summary>
        /// 前后文成对——注入同时落前文与视图（两面并列，各自持久化）。
        /// </summary>
        [Fact]
        public void SystemInject_LandsInBothFaces()
        {
            PlainLlm llm = new PlainLlm();
            CH4.SessionViewStore viewStore;
            CH4.ChatSession session = CreateSession(llm, out viewStore);
            Assert.Equal("OK", session.PostSystemMessage("systemauto", "双面落位"));
            PumpUntilIdle(session);
            Assert.Collection(UserContents(session),
                delegate (string c) { Assert.EndsWith("双面落位", c); });
            Assert.Single(Payloads(viewStore, "systemautomessage"));
        }

        /// <summary>
        /// 延迟族来源——经 sys 路径入前文带固定前缀，视图落 systemautomessage 块（source=sleep）。
        /// </summary>
        [Fact]
        public void DelaySource_GetsPrefixAndSysBlock()
        {
            PlainLlm llm = new PlainLlm();
            CH4.SessionViewStore viewStore;
            CH4.ChatSession session = CreateSession(llm, out viewStore);
            Assert.Equal("OK", session.PostSystemMessage("sleep", "（定时唤醒 · 60 秒已到）"));
            PumpUntilIdle(session);
            List<string> users = UserContents(session);
            Assert.Single(users);
            Assert.StartsWith(CH4.ChatSession.SysInjectPrefix, users[0]);
            using (JsonDocument doc = JsonDocument.Parse(LastPayload(viewStore, "systemautomessage")))
            {
                Assert.Equal("sleep", doc.RootElement.GetProperty("source").GetString());
            }
        }

        /// <summary>
        /// 前缀加工幂等——已带前缀不重复套（入口侧与落前文侧共用同一实现）。
        /// </summary>
        [Fact]
        public void BuildSysInjectText_Idempotent()
        {
            Assert.Equal("[systemauto]内容", CH4.ChatSession.BuildSysInjectText("内容"));
            Assert.Equal("[systemauto]内容", CH4.ChatSession.BuildSysInjectText("[systemauto]内容"));
            Assert.Equal("[systemauto]", CH4.ChatSession.BuildSysInjectText(null));
        }

        /// <summary>
        /// 空闲注入开启——轮内到达的人工消息不插当前轮，推迟到 Idle 后另起一轮（两轮两次结算）。
        /// </summary>
        [Fact]
        public void IdleOnlyUserInject_DefersToNextRound()
        {
            PlainLlm llm = new PlainLlm();
            CH4.SessionViewStore viewStore;
            CH4.ChatSession session = CreateSession(llm, out viewStore);
            session.SetUserInjectIdleOnly(true);
            Assert.True(session.PostUserMessage("第一条"));
            session.Pump();
            Assert.False(session.IsIdle);
            Assert.True(session.PostUserMessage("第二条"));
            TestPump.Until(session, delegate () { return session.IsIdle && llm.CallCount >= 2; }, 5);
            List<string> users = UserContents(session);
            Assert.Equal(2, users.Count);
            Assert.Equal("第一条", users[0]);
            Assert.Equal("第二条", users[1]);
            Assert.Equal(2, Payloads(viewStore, "roundsum").Count);
        }

        /// <summary>
        /// 空闲注入开启——sys 消息仍在轮内插入（不受开关影响；一轮一次结算）。
        /// </summary>
        [Fact]
        public void IdleOnlyUserInject_SysStillInsertsInRound()
        {
            PlainLlm llm = new PlainLlm();
            CH4.SessionViewStore viewStore;
            CH4.ChatSession session = CreateSession(llm, out viewStore);
            session.SetUserInjectIdleOnly(true);
            Assert.True(session.PostUserMessage("第一条"));
            session.Pump();
            Assert.False(session.IsIdle);
            Assert.Equal("OK", session.PostSystemMessage("systemauto", "轮内系统条"));
            TestPump.Until(session, delegate () { return session.IsIdle && llm.CallCount >= 2; }, 5);
            Assert.Single(Payloads(viewStore, "systemautomessage"));
            Assert.Single(Payloads(viewStore, "roundsum"));
        }
    }
}
