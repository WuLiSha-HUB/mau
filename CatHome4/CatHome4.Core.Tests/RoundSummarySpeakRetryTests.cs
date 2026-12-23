using System;
using System.Diagnostics;
using System.IO;
using System.Reflection;
using Mau.Contracts;
using Mau.Runtime;
using Xunit;

namespace CatHome4.Core.Tests
{
    /// <summary>
    /// A455 轮末总结单段合成重试测试——首次失败 1 秒退避重试 1 次；两次失败按空段跳过。
    /// </summary>
    [Collection("GlobalToolState")]
    public class RoundSummarySpeakRetryTests
    {
        /// <summary>
        /// 可编排的假 TTS 服务——记录调用次数，前 FailCount 次返回失败，其余成功。
        /// </summary>
        private sealed class FakeTts : ITtsService
        {
            /// <summary>产物目录——ResolveSummaryAudioDir 取此值建目录。</summary>
            private readonly string _dir;

            /// <summary>前 FailCount 次调用返回失败（0 = 全部成功）。</summary>
            public int FailCount;

            /// <summary>调用次数累计。</summary>
            public int Calls;

            /// <summary>
            /// 构造——指定产物目录。
            /// </summary>
            /// <param name="dir">产物目录</param>
            public FakeTts(string dir)
            {
                _dir = dir;
            }

            /// <summary>产物目录——轮末总结临时段的落点。</summary>
            public string OutputDir
            {
                get { return _dir; }
            }

            /// <summary>
            /// 合成——前 FailCount 次失败，其余成功（返回空串，不落文件）。
            /// </summary>
            /// <param name="text">待合成文本</param>
            /// <param name="voice">音色</param>
            /// <param name="outPath">产物路径</param>
            /// <returns>错误文本；空=成功</returns>
            public string Synthesize(string text, string voice, string outPath)
            {
                Calls = Calls + 1;
                if (Calls <= FailCount)
                {
                    return "ERR|TTS_FAIL|模拟断流";
                }
                return "";
            }
        }

        /// <summary>临时产物目录——唯一化（测试隔离）。</summary>
        /// <returns>绝对路径</returns>
        private static string NewTempDir()
        {
            return Path.Combine(Path.GetTempPath(), "cat4tts_" + Guid.NewGuid().ToString("N"));
        }

        /// <summary>反射取私有静态单段合成入口 SpeakOne。</summary>
        /// <returns>方法信息</returns>
        private static MethodInfo ResolveSpeakOne()
        {
            MethodInfo method = typeof(CH4.RoundSummaryService).GetMethod("SpeakOne", BindingFlags.NonPublic | BindingFlags.Static);
            Assert.NotNull(method);
            return method;
        }

        /// <summary>首次失败 → 退避 1 次重试成功 → 返回产物路径，调用计数 2。</summary>
        [Fact]
        public void SpeakOne_FirstFailure_RetriesOnceAndSucceeds()
        {
            string dir = NewTempDir();
            FakeTts tts = new FakeTts(dir);
            tts.FailCount = 1;
            try
            {
                DataBox.Bind<ITtsService>(tts);
                MethodInfo method = ResolveSpeakOne();
                object result = method.Invoke(null, new object[] { tts, "测试文本", "stella", "cat-a455" });
                Assert.Equal(2, tts.Calls);
                Assert.NotEqual("", (string)result);
            }
            finally
            {
                DataBox.Unbind<ITtsService>();
                SafeDelete(dir);
            }
        }

        /// <summary>两次都失败 → 按空段跳过并返回空串（调用计数 2，且经过 1 秒退避）。</summary>
        [Fact]
        public void SpeakOne_TwiceFailed_GivesUpWithEmpty()
        {
            string dir = NewTempDir();
            FakeTts tts = new FakeTts(dir);
            tts.FailCount = 2;
            try
            {
                DataBox.Bind<ITtsService>(tts);
                MethodInfo method = ResolveSpeakOne();
                Stopwatch sw = Stopwatch.StartNew();
                object result = method.Invoke(null, new object[] { tts, "测试文本", "stella", "cat-a455" });
                sw.Stop();
                Assert.Equal(2, tts.Calls);
                Assert.Equal("", (string)result);
                Assert.True(sw.ElapsedMilliseconds >= 900, "退避未生效: " + sw.ElapsedMilliseconds.ToString());
            }
            finally
            {
                DataBox.Unbind<ITtsService>();
                SafeDelete(dir);
            }
        }

        /// <summary>
        /// 清理临时目录——失败不抛（测试清理不掩盖断言）。
        /// </summary>
        /// <param name="path">目录路径</param>
        private static void SafeDelete(string path)
        {
            try
            {
                if (Directory.Exists(path))
                {
                    Directory.Delete(path, true);
                }
            }
            catch (Exception ex)
            {
                // 清理失败不构成测试失败（临时目录残留可接受）——异常仅记录到调试输出
                System.Diagnostics.Debug.WriteLine(ex.Message);
            }
        }
    }
}
