namespace Mau.Runtime
{
    /// <summary>
    /// Go 工具链服务接口——go 常驻 stdio 服务管理（单一服务 · exe 直起 · 无脚本）。
    /// <para>
    /// 实现在基座（<see cref="GoService"/>——不独立工程）；进程句柄归本服务持有，<b>不在 Flow 层</b>
    /// （Flow 可热重载，句柄存 Flow 里一次 reload 即悬空成孤儿）。
    /// </para>
    /// <para>
    /// 服务 exe 路径读配置 <c>go.service.exe</c>，工具链路径读 <c>go.path</c>
    /// （未配置即明示不可用——不回落 PATH 探测）。工具链版本与硬编码期望版本不一致时，
    /// 调用返回 <c>ERR|GO_VERSION_MISMATCH</c>——外部环境版本问题归外部处置。
    /// </para>
    /// </summary>
    public interface IGoService
    {
        /// <summary>
        /// 按配置拉起 follow=true 的 Go 服务——宿主启动链调用。
        /// </summary>
        /// <returns>结果 JSON（started / skipped / errors 数组）或 ERR| 前缀错误文本</returns>
        string Autostart();

        /// <summary>
        /// 服务调用——按 stdio 严格协议发一行 JSON、读一行 JSON（单服务纯串行）。
        /// </summary>
        /// <param name="payload">请求体 JSON 文本（含 op）</param>
        /// <returns>服务回执 JSON 或 ERR| 前缀错误文本</returns>
        string Invoke(string payload);
    }
}
