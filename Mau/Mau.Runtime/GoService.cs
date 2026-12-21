using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Text;

namespace Mau.Runtime
{
    /// <summary>
    /// Go 工具链服务——Go 常驻 stdio 服务进程管理（单一服务 · 无名服务段 · 无脚本 exe 直起）。
    /// <para>
    /// 进程宿主机制归 <see cref="StdioServiceHost"/>（由 <see cref="PyService"/> / <see cref="NodeService"/> 共用）；
    /// 本类只承载 go 语义：服务 exe 读 <c>go.service.exe</c>、工具链读 <c>go.path</c>、
    /// 锚前缀 <c>go_</c>、错误码前缀 <c>GO_</c>、日志标签 <c>GoService</c>。
    /// </para>
    /// <para>
    /// 工具链版本：外部环境自备 go 工具链，宿主不安装不升级；本类硬编码期望版本
    /// （<see cref="ExpectedGoVersion"/>），发现版本不一致即拒绝调用并明示
    /// <c>ERR|GO_VERSION_MISMATCH</c>——外部环境版本问题归外部处置。
    /// </para>
    /// </summary>
    public class GoService : IGoService, IDisposable
    {
        /// <summary>
        /// 期望的 Go 工具链版本（硬编码——外部环境不一致即报错；升级先改本常量）
        /// </summary>
        public const string ExpectedGoVersion = "1.27.4";

        /// <summary>
        /// 服务名——错误文案与锚文件名用
        /// </summary>
        private const string ServiceName = "gotools";

        /// <summary>
        /// 日志标签——LogStore 来源名
        /// </summary>
        private const string LogTag = "GoService";

        /// <summary>
        /// 默认超时毫秒（与工具执行层统一口径）
        /// </summary>
        private const int DefaultTimeoutMs = 120000;

        /// <summary>
        /// 连续拉起失败上限——达上限置「不可用」态（防崩溃风暴；需重启恢复）
        /// </summary>
        private const int MaxLaunchFailures = 5;

        /// <summary>
        /// 可写受控根——服务 exe 路径必须落在其一之内
        /// </summary>
        private readonly string[] _roots;

        /// <summary>
        /// 可写根条目表——根寻址公共服务入参（只含 writable 根）
        /// </summary>
        private readonly WorkspaceConfig.RootEntry[] _entries;

        /// <summary>
        /// 服务持有对象（null = 尚未拉起）
        /// </summary>
        private StdioServiceHost? _server;

        /// <summary>
        /// 服务调用锁
        /// </summary>
        private readonly object _gate = new object();

        /// <summary>
        /// Job 对象句柄——强杀兜底（构造时建立；不可用 null）
        /// </summary>
        private object? _jobHandle;

        /// <summary>
        /// 运行期落盘目录——go 服务锚文件（go_gotools.pid）落点；空 = 不写锚（自愈面关闭）
        /// </summary>
        private string _runtimeDir = "";

        /// <summary>
        /// 最近一次版本校验通过的 go.exe 路径（空 = 未校验；路径变更即重验）
        /// </summary>
        private string _verifiedGoPath = "";

        /// <summary>
        /// 释放标志
        /// </summary>
        private bool _disposed;

        /// <summary>
        /// 建立服务——收可写受控根（服务 exe 路径校验面），注册宿主退出清理钩子。
        /// </summary>
        /// <param name="roots">受控根表（只收 writable=true 的根）</param>
        public GoService(WorkspaceConfig.RootEntry[] roots)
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
            }
            if (writable.Count == 0)
            {
                throw new ArgumentException("At least one writable root is required.", "roots");
            }
            _roots = writable.ToArray();
            _entries = writableEntries.ToArray();
            AppDomain.CurrentDomain.ProcessExit += OnProcessExit;
            _jobHandle = ProcessGroups.Current.CreateGroup(LogTag);
        }

        /// <summary>
        /// 配置运行期落盘目录——锚文件落点（宿主启动链注入；空 = 关闭自愈面）。
        /// </summary>
        /// <param name="runtimeDir">数据根 runtime 目录</param>
        public void Configure(string runtimeDir)
        {
            _runtimeDir = runtimeDir == null ? "" : runtimeDir;
        }

        // [段1] 服务自启（宿主启动链调用）
        /// <summary>
        /// 按配置拉起 follow=true 的 Go 服务——单一服务（服务名 gotools）。
        /// </summary>
        /// <returns>结果 JSON（started / skipped / errors 数组）或 ERR| 前缀错误文本</returns>
        public string Autostart()
        {
            SelfHealOrphans();
            ConfigStore? cfg;
            DataBox.TryResolve<ConfigStore>(out cfg);
            if (cfg == null)
            {
                return "ERR|GO_PATH_UNSET|配置存储未就绪——无法读取 go 服务声明";
            }

            string follow = cfg.Get("go.service.follow", "false");
            List<string> started = new List<string>();
            List<string> skipped = new List<string>();
            List<string> errors = new List<string>();
            if (!string.Equals(follow, "true", StringComparison.OrdinalIgnoreCase))
            {
                skipped.Add(ServiceName);
            }
            else
            {
                lock (_gate)
                {
                    string startError = EnsureStartedLocked();
                    if (startError.Length > 0)
                    {
                        errors.Add(ServiceName);
                        LogStore.Add(LogTag, 2, "服务自启失败（" + ServiceName + "）: " + startError, "SYS");
                    }
                    else
                    {
                        started.Add(ServiceName);
                    }
                }
            }

            Dictionary<string, object> payload = new Dictionary<string, object>();
            payload["started"] = started;
            payload["skipped"] = skipped;
            payload["errors"] = errors;
            return JsonUtil.Serialize(payload);
        }

        // [段2] 服务调用
        /// <summary>
        /// 服务调用——按 stdio 严格协议发一行 JSON、读一行 JSON（单服务纯串行）。
        /// 未启动则按需拉起（follow 语义的按需分支）；拉起前先过工具链版本门禁。
        /// </summary>
        /// <param name="payload">请求体 JSON 文本（含 op）</param>
        /// <returns>服务回执 JSON 或 ERR| 前缀错误文本</returns>
        public string Invoke(string payload)
        {
            if (payload == null || payload.Length == 0)
            {
                return "ERR|GO_BAD_ARGS|缺少 payload（请求体 JSON 文本）";
            }
            lock (_gate)
            {
                string startError = EnsureStartedLocked();
                if (startError.Length > 0)
                {
                    return startError;
                }
                StdioServiceHost? server = _server;
                if (server == null)
                {
                    return "ERR|GO_NO_PROCESS|服务进程不可用：" + ServiceName;
                }
                string reply = server.Invoke(payload);
                if (server.IsAlive())
                {
                    WriteAnchor(server.ProcessId());
                }
                return reply;
            }
        }

        // [段3] 拉起（调用方持锁）
        /// <summary>
        /// 确保服务已拉起——路径解析 → 版本门禁 → 新建并 Start（已存活即直接返回）。
        /// </summary>
        /// <returns>错误文本（空=成功）</returns>
        private string EnsureStartedLocked()
        {
            if (_server != null && _server.IsAlive())
            {
                return "";
            }
            string exeError;
            string exe = ResolveServiceExe(out exeError);
            if (exe.Length == 0)
            {
                return exeError;
            }
            string goError;
            string goPath = ResolveGoPath(out goError);
            if (goPath.Length == 0)
            {
                return goError;
            }
            string versionError = VerifyGoVersion(goPath);
            if (versionError.Length > 0)
            {
                return versionError;
            }
            string? dirRaw = Path.GetDirectoryName(exe);
            string workDir = "";
            if (dirRaw != null)
            {
                workDir = dirRaw;
            }
            string args = "--go \"" + goPath + "\"";
            ConfigStore? ccCfg;
            DataBox.TryResolve<ConfigStore>(out ccCfg);
            string cc = "";
            if (ccCfg != null)
            {
                cc = ccCfg.Get("go.cc", "");
            }
            if (cc.Length > 0)
            {
                args = args + " --cc \"" + cc + "\"";
            }
            StdioServiceHost server = new StdioServiceHost(ServiceName, exe, "", workDir, ParseTimeout(), args, "",
                "", "GO", LogTag, MaxLaunchFailures);
            server.JobHandle = _jobHandle;
            string startError = server.Start();
            if (startError.Length > 0)
            {
                return startError;
            }
            _server = server;
            WriteAnchor(server.ProcessId());
            return "";
        }

        // [段4] 配置解析
        /// <summary>
        /// 解析服务 exe 路径——读配置 go.service.exe（受控根寻址 mau:tools/... 或全路径）；
        /// 未配置 / 越控 / 不存在即明示 ERR（失败可见，不静默）。
        /// </summary>
        /// <param name="error">错误文本（空=成功）</param>
        /// <returns>服务 exe 全路径（失败返回空串）</returns>
        private string ResolveServiceExe(out string error)
        {
            error = "";
            ConfigStore? cfg;
            DataBox.TryResolve<ConfigStore>(out cfg);
            string raw = "";
            if (cfg != null)
            {
                raw = cfg.Get("go.service.exe", "");
            }
            if (raw.Length == 0)
            {
                error = "ERR|GO_PATH_UNSET|Go 服务 exe 未配置——请在配置面填写 go.service.exe（受控根寻址 mau:tools/go/bin/gotools-service.exe，或全路径）";
                return "";
            }
            RootResolveResult rr = RootPathResolver.Expand(raw, _entries, Environment.CurrentDirectory);
            if (!rr.Ok)
            {
                error = "ERR|GO_BAD_PATH|Go 服务 exe 路径非法: " + rr.Message;
                return "";
            }
            string full = rr.FullPath;
            if (!IsUnderWritableRoot(full))
            {
                error = "ERR|GO_OUT_OF_ROOT|Go 服务 exe 超出受控根：" + full + "——只允许可写受控根内的路径";
                return "";
            }
            if (!File.Exists(full))
            {
                error = "ERR|GO_NOT_FOUND|Go 服务 exe 不存在：" + full + "——请先构建产出 tools/go/bin/gotools-service.exe";
                return "";
            }
            return full;
        }

        /// <summary>
        /// 解析工具链路径——读配置 go.path（go.exe 全路径）；未配置 / 不存在即明示 ERR（不回落 PATH 探测）。
        /// </summary>
        /// <param name="error">错误文本（空=成功）</param>
        /// <returns>go.exe 全路径（失败返回空串）</returns>
        private static string ResolveGoPath(out string error)
        {
            error = "";
            ConfigStore? cfg;
            DataBox.TryResolve<ConfigStore>(out cfg);
            string path = "";
            if (cfg != null)
            {
                path = cfg.Get("go.path", "");
            }
            if (path.Length == 0)
            {
                error = "ERR|GO_PATH_UNSET|Go 工具链未配置——请在配置面填写 go.path（go.exe 全路径；不回落 PATH 探测）";
                return "";
            }
            if (!File.Exists(path))
            {
                error = "ERR|GO_NOT_FOUND|配置的 Go 工具链路径不存在：" + path + "——请更新 go.path";
                return "";
            }
            return path;
        }

        /// <summary>
        /// 解析服务单次调用超时——go.service.timeout_ms（缺省 / 非法回落 120000，上限 120000）。
        /// </summary>
        /// <returns>超时毫秒</returns>
        private static int ParseTimeout()
        {
            ConfigStore? cfg;
            DataBox.TryResolve<ConfigStore>(out cfg);
            string raw = "";
            if (cfg != null)
            {
                raw = cfg.Get("go.service.timeout_ms", "");
            }
            int value;
            if (raw.Length > 0 && int.TryParse(raw, out value) && value > 0)
            {
                if (value > DefaultTimeoutMs)
                {
                    return DefaultTimeoutMs;
                }
                return value;
            }
            return DefaultTimeoutMs;
        }

        // [段5] 版本门禁
        /// <summary>
        /// 工具链版本门禁——go version 输出与硬编码期望版本不一致即返回 ERR（同一路径只验一次）。
        /// </summary>
        /// <param name="goPath">go.exe 全路径</param>
        /// <returns>错误文本（空=版本一致）</returns>
        private string VerifyGoVersion(string goPath)
        {
            if (_verifiedGoPath.Length > 0 && string.Equals(_verifiedGoPath, goPath, StringComparison.OrdinalIgnoreCase))
            {
                return "";
            }
            string version = ReadGoVersion(goPath);
            if (version.Length == 0)
            {
                return "ERR|GO_VERSION_UNKNOWN|读取 go version 失败：" + goPath + "——请确认 go.path 指向可执行的 go.exe";
            }
            if (!string.Equals(version, ExpectedGoVersion, StringComparison.Ordinal))
            {
                _verifiedGoPath = "";
                return "ERR|GO_VERSION_MISMATCH|Go 工具链版本不一致：发现 go" + version + "，要求 go" + ExpectedGoVersion + "——请处理外部环境版本问题";
            }
            _verifiedGoPath = goPath;
            return "";
        }

        /// <summary>
        /// 读 go version 输出并抽出纯版本号（如 1.27.4）——失败返回空串。
        /// </summary>
        /// <param name="goPath">go.exe 全路径</param>
        /// <returns>版本号（不含 go 前缀）或空串</returns>
        private static string ReadGoVersion(string goPath)
        {
            try
            {
                ProcessStartInfo psi = new ProcessStartInfo();
                psi.FileName = goPath;
                psi.Arguments = "version";
                psi.UseShellExecute = false;
                psi.CreateNoWindow = true;
                psi.RedirectStandardOutput = true;
                psi.RedirectStandardError = true;
                psi.StandardOutputEncoding = new UTF8Encoding(false);
                psi.StandardErrorEncoding = new UTF8Encoding(false);
                Process proc = new Process();
                proc.StartInfo = psi;
                if (!proc.Start())
                {
                    return "";
                }
                Action<Process> kill = delegate (Process p)
                {
                    StdioServiceHost.KillTree(p, LogTag);
                };
                StdioCaptureResult cap = StdioCapture.Drain(proc, 10000, 4096, 4096, kill, LogTag);
                if (cap.Timeout || cap.ExitCode != 0)
                {
                    return "";
                }
                string line = cap.Stdout.Trim();
                if (line.Length == 0)
                {
                    return "";
                }
                string[] tokens = line.Split(' ');
                for (int i = 0; i < tokens.Length; i = i + 1)
                {
                    if (tokens[i].StartsWith("go", StringComparison.Ordinal) && tokens[i].Length > 2)
                    {
                        return tokens[i].Substring(2);
                    }
                }
                return "";
            }
            catch (Exception ex)
            {
                LogStore.Add(LogTag, 2, "go version 执行异常: " + ex.Message, "SYS");
                return "";
            }
        }

        // [段6] 受控根判据与锚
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

        /// <summary>
        /// 启动前自愈——清理上次宿主遗留的 go 服务进程（锚文件记录）。
        /// </summary>
        /// <returns>清理条数</returns>
        private int SelfHealOrphans()
        {
            return ServiceAnchor.SelfHeal(_runtimeDir, "go", LogTag);
        }

        /// <summary>
        /// 写服务锚——拉起成功后落盘（自愈唯一依据；正常停止由 RemoveAnchor 清）。
        /// </summary>
        /// <param name="pid">进程号</param>
        private void WriteAnchor(int pid)
        {
            ServiceAnchor.Write(_runtimeDir, "go", ServiceName, pid, LogTag);
        }

        /// <summary>
        /// 删服务锚——服务正常停止后清理。
        /// </summary>
        private void RemoveAnchor()
        {
            ServiceAnchor.Remove(_runtimeDir, "go", ServiceName, LogTag);
        }

        // [段7] 释放
        /// <summary>
        /// 停止服务进程——宿主退出时统一清理，不留孤儿。
        /// </summary>
        public void Dispose()
        {
            if (_disposed)
            {
                return;
            }
            _disposed = true;
            lock (_gate)
            {
                StdioServiceHost? server = _server;
                if (server != null)
                {
                    try
                    {
                        server.Stop();
                    }
                    catch (Exception ex)
                    {
                        LogStore.Add(LogTag, 2, "服务停止异常（" + ServiceName + "）: " + ex.Message, "SYS");
                    }
                    _server = null;
                }
                RemoveAnchor();
            }
        }

        /// <summary>
        /// 宿主退出回调——统一清理服务进程。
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
                LogStore.Add(LogTag, 3, "退出清理异常: " + ex.Message, "SYS");
            }
        }
    }
}
