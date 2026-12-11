namespace Mau.Runtime
{
    /// <summary>
    /// Python 常驻服务宿主的薄壳接口——与 <see cref="INodeService"/> 完全同构的四方法面
    /// （design-ch4-py-tools §三 · design-ch4-node-services §三）。
    /// <para>
    /// 与 <see cref="IPyService"/>（py 短命脚本执行面：Run / RunAsync / List / Get）是<b>两个面</b>：
    /// 执行面一次起-跑-退；本接口管理<b>常驻服务进程</b>（一行 JSON 往返、ready 握手、锚自愈）。
    /// 实现同属基座（<see cref="PyHostService"/>——不独立工程），进程句柄归本服务持有、不在 Flow 层。
    /// </para>
    /// <para>
    /// 解释器路径读配置 <c>py.python_path</c>（未配置即明示不可用——不回落探测路径）；
    /// 服务声明读 <c>py.service.&lt;名&gt;.script</c> / <c>.timeout_ms</c> / <c>.follow</c> 三键。
    /// 与 node 侧<b>两侧独立</b>——不读 <c>node.*</c> 配置、不共享服务池、错误码前缀恒 <c>PY_SERVICE_</c>
    /// （与 py 短命执行面的 <c>PY_*</c> 码分族——失败面按面归因）。
    /// </para>
    /// </summary>
    public interface IPyHostService
    {
        /// <summary>
        /// 按配置拉起 follow=true 的服务——宿主启动链调用（服务清单自配置扫描得出）。
        /// </summary>
        /// <returns>结果 JSON（started / skipped / errors 数组）或 ERR| 前缀错误文本</returns>
        string Autostart();

        /// <summary>
        /// 服务控制——start（拉起并等 ready 握手）/ stop（优雅退出 + 强杀兜底）/ status（查进程态）。
        /// </summary>
        /// <param name="argsJson">参数 JSON（name 必填——服务名；action 必填——start|stop|status）</param>
        /// <returns>结果 JSON 或 ERR| 前缀错误文本</returns>
        string Service(string argsJson);

        /// <summary>
        /// 服务调用——按 stdio 严格协议发一行 JSON、读一行 JSON（单服务纯串行；超时报错不杀进程）。
        /// </summary>
        /// <param name="argsJson">参数 JSON（name 必填——服务名；payload 必填——请求体 JSON 文本）</param>
        /// <returns>服务回执 JSON 或 ERR| 前缀错误文本</returns>
        string Invoke(string argsJson);

        /// <summary>
        /// 服务枚举——列出全部已声明服务（自配置扫描）及运行态与进程内存占用（资源占用页签）。
        /// </summary>
        /// <returns>结果 JSON（services 数组：name / state / alive / pid / ws——ws 为进程树工作集字节数，未运行 0）或 ERR| 前缀错误文本</returns>
        string Enumerate();
    }
}
