using System.Net;
using System.Net.Http;
using System.Text;
using Xunit;

namespace Mau.Providers.Tests
{
    /// <summary>
    /// 狼人杀回执整形测试——WerewolfService.Shape（T1 非 200 保留本体现状回显 / T2 200 空体不得伪装成功）。
    /// </summary>
    public class WerewolfServiceShapeTests
    {
        /// <summary>
        /// 构造指定状态码与响应体的响应对象。
        /// </summary>
        /// <param name="status">HTTP 状态码</param>
        /// <param name="body">响应体文本</param>
        /// <returns>响应对象（调用方负责释放）</returns>
        private static HttpResponseMessage Build(HttpStatusCode status, string body)
        {
            HttpResponseMessage response = new HttpResponseMessage(status);
            response.Content = new StringContent(body, Encoding.UTF8, "application/json");
            return response;
        }

        /// <summary>
        /// T1——错误体带 state 时，回执为 ERR|WW_动作码|消息 且尾随现状 JSON（猫被拒后不必再补一次 ww-state）。
        /// </summary>
        [Fact]
        public void Shape_ErrorWithState_KeepsStateEcho()
        {
            string body = "{\"ok\":false,\"code\":\"TEXT_TOO_LONG\",\"message\":\"文本超出长度上限\",\"state\":{\"phase\":\"daySpeech\",\"me\":{\"displayName\":\"圈圈\"}}}";
            HttpResponseMessage response = Build(HttpStatusCode.BadRequest, body);
            string result = WerewolfService.Shape(response);
            Assert.StartsWith("ERR|WW_TEXT_TOO_LONG|文本超出长度上限", result);
            Assert.Contains("\"phase\":\"daySpeech\"", result);
            Assert.Contains("圈圈", result);
        }

        /// <summary>
        /// T1 负例——错误体无 state 时不追加现状段（回执保持单行三段式）。
        /// </summary>
        [Fact]
        public void Shape_ErrorWithoutState_AppendsNothing()
        {
            HttpResponseMessage response = Build(HttpStatusCode.BadRequest, "{\"ok\":false,\"code\":\"PHASE_DENIED\",\"message\":\"当前阶段不允许该动作\"}");
            string result = WerewolfService.Shape(response);
            Assert.Equal("ERR|WW_PHASE_DENIED|当前阶段不允许该动作", result);
        }

        /// <summary>
        /// T2——200 但响应体为空白时必须出声，不得返回空串让调用方判成成功。
        /// </summary>
        [Fact]
        public void Shape_OkWithEmptyBody_ReportsEmpty()
        {
            HttpResponseMessage response = Build(HttpStatusCode.OK, "   ");
            string result = WerewolfService.Shape(response);
            Assert.StartsWith("ERR|WW_EMPTY|", result);
        }

        /// <summary>
        /// T2 正例——200 带实体原样直通（不整形、不包裹）。
        /// </summary>
        [Fact]
        public void Shape_OkWithBody_PassesThrough()
        {
            HttpResponseMessage response = Build(HttpStatusCode.OK, "{\"phase\":\"night\"}");
            string result = WerewolfService.Shape(response);
            Assert.Equal("{\"phase\":\"night\"}", result);
        }
    }
}
