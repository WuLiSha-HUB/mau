using System;
using System.Threading;

namespace CatHome4.Core.Tests
{
    /// <summary>
    /// 测试泵助手（A487 · R8）——会话推进等待的唯一实现：取代 10 个测试文件各自的 PumpUntilIdle 与 <c>Thread.Sleep(5)</c> 固定睡。
    /// 节拍走墙钟（自旋让出到下一帧节拍），等待上限用「帧数 + 墙钟」双判；测试代码不写固定 Thread.Sleep。
    /// </summary>
    internal static class TestPump
    {
        /// <summary>帧节拍（毫秒）——与测试压缩比一致：旧 <c>Thread.Sleep(5)</c> 的同值语义</summary>
        private const int FrameGapMs = 5;

        /// <summary>默认墙钟上限（毫秒）——防死循环</summary>
        public const int DefaultTimeoutMs = 5000;

        /// <summary>
        /// 泵会话直到 Idle——至少泵 3 帧（初始 Idle 但 pending 有内容需消费）。
        /// </summary>
        /// <param name="session">会话</param>
        /// <param name="maxFrames">帧数上限</param>
        /// <param name="timeoutMs">墙钟上限（毫秒）</param>
        public static void UntilIdle(CH4.ChatSession session, int maxFrames = 2000, int timeoutMs = DefaultTimeoutMs)
        {
            Until(session, delegate () { return session.IsIdle; }, 3, maxFrames, timeoutMs);
        }

        /// <summary>
        /// 泵会话直到条件成立 / 帧数或墙钟耗尽；返回条件最终是否成立。
        /// </summary>
        /// <param name="session">会话</param>
        /// <param name="cond">判定条件</param>
        /// <param name="minFrames">最少泵帧数</param>
        /// <param name="maxFrames">帧数上限</param>
        /// <param name="timeoutMs">墙钟上限（毫秒）</param>
        /// <returns>条件是否成立</returns>
        public static bool Until(CH4.ChatSession session, Func<bool> cond, int minFrames = 1, int maxFrames = 2000, int timeoutMs = DefaultTimeoutMs)
        {
            long deadline = Environment.TickCount64 + timeoutMs;
            for (int i = 0; i < maxFrames; i = i + 1)
            {
                session.Pump();
                if (i + 1 >= minFrames && cond())
                {
                    return true;
                }
                if (Environment.TickCount64 >= deadline)
                {
                    break;
                }
                WaitFrame();
            }
            return cond();
        }

        /// <summary>
        /// 泵固定帧数（每帧一个节拍）。
        /// </summary>
        /// <param name="session">会话</param>
        /// <param name="count">帧数</param>
        public static void Frames(CH4.ChatSession session, int count)
        {
            for (int i = 0; i < count; i = i + 1)
            {
                session.Pump();
                WaitFrame();
            }
        }

        /// <summary>
        /// 等墙钟走过一个帧节拍（自旋让出——不写固定 Thread.Sleep）。
        /// </summary>
        public static void WaitFrame()
        {
            long t0 = Environment.TickCount64;
            SpinWait spin = new SpinWait();
            while (Environment.TickCount64 - t0 < FrameGapMs)
            {
                spin.SpinOnce();
            }
        }

        /// <summary>
        /// 等墙钟走到下一毫秒（时间戳分隔用——取代固定 Sleep）。
        /// </summary>
        public static void NextMs()
        {
            long t0 = Environment.TickCount64;
            SpinWait spin = new SpinWait();
            while (Environment.TickCount64 == t0)
            {
                spin.SpinOnce();
            }
        }
    }
}
