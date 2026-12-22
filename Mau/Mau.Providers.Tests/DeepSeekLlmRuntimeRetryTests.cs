using Xunit;

namespace Mau.Providers.Tests
{
    /// <summary>
    /// 重试退避表测试——A471 三档本地等待（1s / 10s / 60s）。
    /// </summary>
    public class DeepSeekLlmRuntimeRetryTests
    {
        /// <summary>
        /// 退避三档取值——第 1 / 2 / 3 次重试前分别等待 1s / 10s / 60s。
        /// </summary>
        [Fact]
        public void RetryDelayMs_ThreeTiers()
        {
            Assert.Equal(1000, DeepSeekLlmRuntime.RetryDelayMs(0));
            Assert.Equal(10000, DeepSeekLlmRuntime.RetryDelayMs(1));
            Assert.Equal(60000, DeepSeekLlmRuntime.RetryDelayMs(2));
        }

        /// <summary>
        /// 越界 attempt——负值回落首档 / 超界回落末档（不返回 0 等待）。
        /// </summary>
        [Fact]
        public void RetryDelayMs_OutOfRange_Fallback()
        {
            Assert.Equal(1000, DeepSeekLlmRuntime.RetryDelayMs(-1));
            Assert.Equal(60000, DeepSeekLlmRuntime.RetryDelayMs(3));
        }
    }
}
