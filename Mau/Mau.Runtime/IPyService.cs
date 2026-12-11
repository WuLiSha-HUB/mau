namespace Mau.Runtime
{
    /// <summary>
    /// Python 执行服务接口——py 工具组的执行面（同步阻塞 + 异步任务双模型，design-ch4-python-scripts §三）。
    /// <para>
    /// 实现在基座（<see cref="PyService"/>——不独立工程）；进程句柄归本服务持有，<b>不在 Flow 层</b>
    /// （Flow 可热重载，句柄存 Flow 里一次 reload 即悬空成孤儿）。
    /// </para>
    /// <para>
    /// 解释器路径读配置 <c>py.python_path</c>（未配置即明示不可用——不回落探测路径）。
    /// 双模型：<see cref="Run"/> 同步阻塞（起-跑-退一次返回，超时按 timeout_ms）·
    /// <see cref="RunAsync"/> 异步投递（立即返回任务号）→ <see cref="List"/> 查运行中 / 已完成
    /// （含已运行时长）→ <see cref="Get"/> 拉取已完成任务的回执并出表（一次性）。
    /// 异步任务超时固定 120 秒（不提供参数）；语料经 py.* 积木触达——DataBox.TryResolve 面。
    /// </para>
    /// </summary>
    public interface IPyService
    {
        /// <summary>
        /// 同步执行一个 py 脚本——阻塞至进程退出或超时（超时杀树），一次返回结果。
        /// </summary>
        /// <param name="argsJson">参数 JSON（script 必填——受控根内路径；args 可选——命令行参数；cwd 可选——默认脚本所在目录；timeout_ms 可选——默认 30000，上限 120000）</param>
        /// <returns>结果 JSON（exit / timeout / stdout / stderr / stdoutLines / stderrLines / elapsedMs / script）或 ERR| 前缀错误文本</returns>
        string Run(string argsJson);

        /// <summary>
        /// 异步执行一个 py 脚本——立即返回任务号，后台起-跑-退（超时杀树，固定 120s）。
        /// </summary>
        /// <param name="argsJson">参数 JSON（script 必填——受控根内路径；args 可选——命令行参数；cwd 可选——默认脚本所在目录）</param>
        /// <returns>任务 JSON（id / pid / script / state=running / startedAt / timeoutMs）或 ERR| 前缀错误文本</returns>
        string RunAsync(string argsJson);

        /// <summary>
        /// 任务清单——运行中（含已运行时长）+ 已完成（含退出码 / 耗时；回执内容待 Get 拉取）。
        /// </summary>
        /// <param name="argsJson">参数 JSON（当前无参数）</param>
        /// <returns>结果 JSON（running / finished 数组 + 上限）或 ERR| 前缀错误文本</returns>
        string List(string argsJson);

        /// <summary>
        /// 拉取任务回执——运行中返回当前状态（不报错）；已完成返回全量结果（stdout / stderr / exit / 耗时）并出表（一次性）。
        /// </summary>
        /// <param name="argsJson">参数 JSON（id 必填——任务号）</param>
        /// <returns>结果 JSON 或 ERR| 前缀错误文本</returns>
        string Get(string argsJson);

        /// <summary>
        /// 终止全部运行中任务并释放——宿主退出时统一清理，不留孤儿。
        /// </summary>
        void Dispose();
    }
}
