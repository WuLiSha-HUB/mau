using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;

namespace Mau.Runtime
{
    /// <summary>
    /// Python 执行服务——py 工具组的执行面（异步任务模型，design-ch4-python-scripts §三）。
    /// <para>
    /// 进程句柄归本服务持有，<b>不在 Flow 层</b>（Flow 可热重载，句柄存 Flow 里一次 reload 即悬空成孤儿）。
    /// 解释器路径读配置 <c>py.python_path</c>（未配置即明示不可用——不回落探测路径）。
    /// </para>
    /// <para>
    /// 任务模型：Run 立即返回任务号（后台起-跑-退）→ List 查运行中 / 已完成（含已运行时长）→
    /// Get 拉取已完成任务的回执并出表（一次性）。单次任务超时固定 120 秒（不提供参数）；强杀兜底走 Job 对象。
    /// </para>
    /// </summary>
    public partial class PyService : IPyService
    {
        /// <summary>可写受控根——脚本路径必须落在其一之内</summary>
        private readonly string[] _roots;

        /// <summary>可写根条目表——A257 根寻址公共服务入参（只含 writable 根）</summary>
        private readonly WorkspaceConfig.RootEntry[] _entries;

        /// <summary>根 Id → 规范路径（可写根）——支撑 <c><根id>:<相对></c> 寻址</summary>
        private readonly Dictionary<string, string> _rootIndex = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);

        /// <summary>任务表锁</summary>
        private readonly object _gate = new object();

        /// <summary>任务表——运行中 + 已完成（已完成最多保留 MaxFinishedJobs 个）</summary>
        private readonly List<PyJob> _jobs = new List<PyJob>();

        /// <summary>任务号自增序号</summary>
        private long _seq = 0;

        /// <summary>单路输出截断上限（字符）</summary>
        private const int MaxOutputChars = 60000;

        /// <summary>单次任务超时毫秒——固定 120 秒（与项目周期 / 工具执行层对齐，不提供参数）</summary>
        private const int DefaultTimeoutMs = 120000;

        /// <summary>并发运行上限——超限拒绝（防 py 任务风暴拖垮宿主）</summary>
        private const int MaxRunningJobs = 24;

        /// <summary>已完成任务保留上限——超限淘汰最老（未拉取的回执随之丢失，出声）</summary>
        private const int MaxFinishedJobs = 48;

        /// <summary>进程组句柄——强杀兜底（构造时建立；不可用 null）</summary>
        private readonly object? _jobHandle;

        /// <summary>释放标志</summary>
        private bool _disposed;

        /// <summary>执行缓存根（A477）——py 服务脚本同目录的 pyrun_cache；空=隔离未启用（构造时出声）</summary>
        private readonly string _cacheRoot;

        /// <summary>
        /// 异步任务实体——进程句柄归本表持有（Dispose 时统一终止）。
        /// </summary>
        private sealed class PyJob
        {
            /// <summary>任务号（py-&lt;序号&gt;）</summary>
            public string Id = "";

            /// <summary>脚本全路径</summary>
            public string Script = "";

            /// <summary>命令行附加参数串</summary>
            public string Args = "";

            /// <summary>工作目录（默认脚本所在目录）</summary>
            public string Cwd = "";

            /// <summary>进程号（启动失败前为 0）</summary>
            public int Pid = 0;

            /// <summary>启动时刻（Environment.TickCount64）</summary>
            public long StartedAtMs = 0;

            /// <summary>是否已完成（正常 / 非零 / 超时）</summary>
            public bool Finished = false;

            /// <summary>是否超时（超时进程树已终止）</summary>
            public bool Timeout = false;

            /// <summary>退出码（超时 -1）</summary>
            public int ExitCode = -1;

            /// <summary>从启动到采集完成的耗时（毫秒）</summary>
            public long ElapsedMs = 0;

            /// <summary>stdout 全文（按行以 \n 连接；达上限截断）</summary>
            public string Stdout = "";

            /// <summary>stderr 全文（按行以 \n 连接；达上限截断）</summary>
            public string Stderr = "";

            /// <summary>stdout 是否被截断</summary>
            public bool OutTruncated = false;

            /// <summary>stderr 是否被截断</summary>
            public bool ErrTruncated = false;

            /// <summary>输出是否完整排空（false = 收尾窗口用尽）</summary>
            public bool Drained = true;

            /// <summary>进程引用（运行中才持有——Dispose 终止用）</summary>
            public Process? Proc = null;
        }

        // [段2] 构造
        /// <summary>
        /// 建立服务——收可写受控根（脚本路径校验面），注册宿主退出清理钩子。
        /// </summary>
        /// <param name="roots">受控根表（只收 writable=true 的根）</param>
        public PyService(WorkspaceConfig.RootEntry[] roots)
        {
            if (roots == null || roots.Length == 0)
            {
                throw new ArgumentException("At least one workspace root is required.", "roots");
            }
            List<string> writable = new List<string>();
            List<WorkspaceConfig.RootEntry> writableEntries = new List<WorkspaceConfig.RootEntry>();
            for (int i = 0; i < roots.Length; i = i + 1)
            {
                if (!roots[i].Writable || roots[i].Path.Length == 0)
                {
                    continue;
                }
                string normalized = Path.GetFullPath(roots[i].Path).TrimEnd(Path.DirectorySeparatorChar, Path.AltDirectorySeparatorChar);
                writable.Add(normalized);
                WorkspaceConfig.RootEntry entry = new WorkspaceConfig.RootEntry();
                entry.Id = roots[i].Id == null ? "" : roots[i].Id;
                entry.Path = normalized;
                entry.Writable = true;
                writableEntries.Add(entry);
                if (roots[i].Id != null && roots[i].Id.Length > 0)
                {
                    _rootIndex[roots[i].Id] = normalized;
                }
            }
            if (writable.Count == 0)
            {
                throw new ArgumentException("At least one writable root is required.", "roots");
            }
            _roots = writable.ToArray();
            _entries = writableEntries.ToArray();
            _cacheRoot = InitCacheRoot();
            AppDomain.CurrentDomain.ProcessExit += OnProcessExit;
            _jobHandle = EnsureJob();
        }

        // [段3] 任务结算
        /// <summary>
        /// 任务完成结算——后台采集线程回填结果（进程 / 输出 / 状态）。
        /// </summary>
        /// <param name="job">任务实体</param>
        /// <param name="result">采集结果</param>
        private void FinishJob(PyJob job, StdioCaptureResult result)
        {
            lock (_gate)
            {
                job.Finished = true;
                job.Timeout = result.Timeout;
                job.ExitCode = result.ExitCode;
                job.ElapsedMs = result.ElapsedMs;
                job.Stdout = result.Stdout;
                job.Stderr = result.Stderr;
                job.OutTruncated = result.OutTruncated;
                job.ErrTruncated = result.ErrTruncated;
                job.Drained = result.Drained;
                job.Proc = null;
                TrimFinishedLocked();
            }
        }

        /// <summary>
        /// 已完成任务淘汰——超出保留上限时删最老（出声，不静默丢回执）。
        /// </summary>
        private void TrimFinishedLocked()
        {
            int finishedCount = 0;
            for (int i = 0; i < _jobs.Count; i = i + 1)
            {
                if (_jobs[i].Finished)
                {
                    finishedCount = finishedCount + 1;
                }
            }
            int overflow = finishedCount - MaxFinishedJobs;
            while (overflow > 0)
            {
                int oldest = -1;
                long oldestStart = long.MaxValue;
                for (int i = 0; i < _jobs.Count; i = i + 1)
                {
                    if (_jobs[i].Finished && _jobs[i].StartedAtMs < oldestStart)
                    {
                        oldest = i;
                        oldestStart = _jobs[i].StartedAtMs;
                    }
                }
                if (oldest < 0)
                {
                    return;
                }
                string droppedId = _jobs[oldest].Id;
                _jobs.RemoveAt(oldest);
                LogStore.Add("PyService", 2, "已完成任务超出保留上限，淘汰最老：" + droppedId + "（未拉取的回执随之丢失）", "SYS");
                overflow = overflow - 1;
            }
        }

        // [段4] 释放
        /// <summary>
        /// 终止全部运行中任务——宿主退出时统一清理，不留孤儿。
        /// </summary>
        public void Dispose()
        {
            List<PyJob> toKill = new List<PyJob>();
            lock (_gate)
            {
                if (_disposed)
                {
                    return;
                }
                _disposed = true;
                for (int i = 0; i < _jobs.Count; i = i + 1)
                {
                    if (!_jobs[i].Finished)
                    {
                        toKill.Add(_jobs[i]);
                    }
                }
            }
            for (int i = 0; i < toKill.Count; i = i + 1)
            {
                Process? proc = toKill[i].Proc;
                if (proc == null)
                {
                    continue;
                }
                try
                {
                    KillTree(proc);
                }
                catch (Exception ex)
                {
                    LogStore.Add("PyService", 2, "任务终止异常（" + toKill[i].Id + "）: " + ex.Message, "SYS");
                }
            }
            RemoveCacheRoot();
        }

        /// <summary>
        /// 宿主退出回调——统一清理运行中任务。
        /// </summary>
        /// <param name="sender">事件源</param>
        /// <param name="args">事件参数</param>
        private void OnProcessExit(object? sender, EventArgs args)
        {
            try
            {
                Dispose();
            }
            catch (Exception ex)
            {
                LogStore.Add("PyService", 3, "退出清理异常: " + ex.Message, "SYS");
            }
        }

        // [段6] 执行缓存根（A477）——py-run-async 子进程的 pycache / tmp 落在服务脚本同目录的 pyrun_cache
        /// <summary>
        /// 初始化执行缓存根——服务启动时建：残留目录先删后建（异常退出残留一并清掉）；失败出声并降级为不启用。
        /// </summary>
        /// <returns>缓存根全路径；空串=未启用</returns>
        private string InitCacheRoot()
        {
            string root = ResolveCacheRoot();
            if (root.Length == 0)
            {
                return "";
            }
            try
            {
                if (Directory.Exists(root))
                {
                    LogStore.Add("PyService", 1, "执行缓存目录残留已清理重建：" + root, "SYS");
                    Directory.Delete(root, true);
                }
                Directory.CreateDirectory(root);
                return root;
            }
            catch (Exception ex)
            {
                LogStore.Add("PyService", 2, "执行缓存目录初始化失败（隔离未启用）：" + root + " —— " + ex.Message, "SYS");
                return "";
            }
        }

        /// <summary>
        /// 解析执行缓存根——py 服务脚本（py.service.pytools.script）同目录 → 回落 mau 根 tools/py → 全无则出声。
        /// </summary>
        /// <returns>缓存根全路径；空串=未启用</returns>
        private string ResolveCacheRoot()
        {
            string scriptDir = "";
            ConfigStore? cfg;
            DataBox.TryResolve<ConfigStore>(out cfg);
            string script = cfg == null ? "" : cfg.Get("py.service.pytools.script", "");
            if (script.Length > 0)
            {
                RootResolveResult rr = RootPathResolver.Expand(script, _entries, Environment.CurrentDirectory);
                if (rr.Ok)
                {
                    scriptDir = Path.GetDirectoryName(rr.FullPath) ?? "";
                }
            }
            if (scriptDir.Length == 0 || !Directory.Exists(scriptDir))
            {
                string? mauRoot;
                if (_rootIndex.TryGetValue("mau", out mauRoot))
                {
                    scriptDir = Path.Combine(mauRoot, "tools", "py");
                }
            }
            if (scriptDir.Length == 0 || !Directory.Exists(scriptDir))
            {
                LogStore.Add("PyService", 2, "未找到 py 服务脚本目录——执行缓存隔离未启用（py-run-async 回执 cacheDir 为空）", "SYS");
                return "";
            }
            return Path.Combine(scriptDir, "pyrun_cache");
        }

        /// <summary>
        /// 销毁执行缓存根——服务结束（Dispose）时删除；失败出声（下次启动的残留清理兜底）。
        /// </summary>
        private void RemoveCacheRoot()
        {
            if (_cacheRoot.Length == 0)
            {
                return;
            }
            try
            {
                if (Directory.Exists(_cacheRoot))
                {
                    Directory.Delete(_cacheRoot, true);
                }
            }
            catch (Exception ex)
            {
                LogStore.Add("PyService", 2, "执行缓存目录删除失败（下次启动清理）：" + _cacheRoot + " —— " + ex.Message, "SYS");
            }
        }

        // [段5] 配置解析
        /// <summary>
        /// 解析解释器路径——读配置 py.python_path；未配置 / 路径不存在即明示 ERR（不回落探测路径）。
        /// </summary>
        /// <param name="error">错误文本（空=成功）</param>
        /// <returns>python.exe 全路径（失败返回空串）</returns>
        private static string ResolvePython(out string error)
        {
            error = "";
            ConfigStore? cfg;
            DataBox.TryResolve<ConfigStore>(out cfg);
            string path = cfg == null ? "" : cfg.Get("py.python_path", "");
            if (path.Length == 0)
            {
                error = "ERR|PY_NOT_CONFIGURED|Python 解释器未配置——请在配置面填写 py.python_path（python.exe 全路径；获取方式 py -0p）";
                return "";
            }
            if (!File.Exists(path))
            {
                error = "ERR|PY_PYTHON_NOT_FOUND|配置的解释器路径不存在：" + path + "——请更新 py.python_path";
                return "";
            }
            return path;
        }

        // [段6] 通用工具
        /// <summary>
        /// 建立进程组宿主——惰性创建（宿主退出即连带终止组内子进程）。
        /// 非 Windows / 创建失败返回 null（强杀兜底关闭，其余功能不受影响）。
        /// </summary>
        /// <returns>组句柄；不可用 null</returns>
        private object? EnsureJob()
        {
            return ProcessGroups.Current.CreateGroup("PyService");
        }

        /// <summary>
        /// 杀进程树——不留僵尸。
        /// </summary>
        /// <param name="proc">目标进程</param>
        private static void KillTree(Process proc)
        {
            StdioServiceHost.KillTree(proc, "PyService");
        }

        /// <summary>
        /// 行数统计——空串 0；否则 \n 计数 + 1（与前端 split 同口径）。
        /// </summary>
        /// <param name="text">源文本</param>
        /// <returns>行数</returns>
        private static int CountLines(string text)
        {
            if (text.Length == 0)
            {
                return 0;
            }
            int count = 1;
            for (int i = 0; i < text.Length; i = i + 1)
            {
                if (text[i] == '\n')
                {
                    count = count + 1;
                }
            }
            return count;
        }

        /// <summary>
        /// 受控根内判据——可写根子树判定（带分隔符边界，防兄弟目录误伤）。
        /// </summary>
        /// <param name="fullPath">已解析的全路径</param>
        /// <returns>true = 在某个可写受控根内</returns>
        private bool IsUnderWritableRoot(string fullPath)
        {
            if (fullPath == null || fullPath.Length == 0)
            {
                return false;
            }
            for (int i = 0; i < _roots.Length; i = i + 1)
            {
                string root = _roots[i];
                if (fullPath.Length == root.Length && string.Equals(fullPath, root, StringComparison.OrdinalIgnoreCase))
                {
                    return true;
                }
                if (fullPath.Length > root.Length && fullPath.StartsWith(root, StringComparison.OrdinalIgnoreCase))
                {
                    char boundary = fullPath[root.Length];
                    if (boundary == Path.DirectorySeparatorChar || boundary == Path.AltDirectorySeparatorChar)
                    {
                        return true;
                    }
                }
            }
            return false;
        }
    }
}
