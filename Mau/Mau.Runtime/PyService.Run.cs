using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Text;
using System.Threading.Tasks;

namespace Mau.Runtime
{
    /// <summary>
    /// Python 执行服务的执行分部（<see cref="PyService"/> partial）——异步任务启动 / 清单 / 回执拉取。
    /// <para>
    /// 任务生命周期：Run 启动即返回（后台起-跑-退）→ List 查运行中与已完成 → Get 拉取完成回执（一次性出表）。
    /// 单次任务超时固定 120 秒（DefaultTimeoutMs）；输出单路上限 60000 字符（MaxOutputChars）。
    /// </para>
    /// </summary>
    public partial class PyService
    {
        // [段1] 异步任务启动
        /// <summary>
        /// 异步执行一个 py 脚本——立即返回任务号，后台起-跑-退（超时杀树，固定 120s）。
        /// </summary>
        /// <param name="argsJson">参数 JSON（script 必填；args 可选——命令行参数；cwd 可选——默认脚本所在目录）</param>
        /// <returns>任务 JSON（id / pid / script / state=running / startedAt / timeoutMs）或 ERR| 前缀错误文本</returns>
        public string RunAsync(string argsJson)
        {
            string scriptArg = JsonArgs.Get(argsJson, "script");
            if (scriptArg.Length == 0 || scriptArg == "§PARSE_FAIL§")
            {
                return "ERR|PY_BAD_ARGS|缺少参数 script";
            }
            string scriptError;
            string script = ResolveScript(scriptArg, out scriptError);
            if (script.Length == 0)
            {
                return scriptError;
            }
            string pythonError;
            string python = ResolvePython(out pythonError);
            if (python.Length == 0)
            {
                return pythonError;
            }
            string extra = JsonArgs.Get(argsJson, "args");
            if (extra == "§PARSE_FAIL§")
            {
                extra = "";
            }
            string workDir = JsonArgs.Get(argsJson, "cwd");
            if (workDir.Length == 0 || workDir == "§PARSE_FAIL§")
            {
                workDir = Path.GetDirectoryName(script) ?? "";
            }

            // [段1a] 任务登记——并发上限前置校验（超限拒绝，进不了表）
            PyJob job = new PyJob();
            List<string> sameCwdJobs = new List<string>();
            string sameCwdWarn = "";
            lock (_gate)
            {
                if (_disposed)
                {
                    return "ERR|PY_DISPOSED|执行服务已释放——请重启宿主";
                }
                int running = 0;
                for (int i = 0; i < _jobs.Count; i = i + 1)
                {
                    if (!_jobs[i].Finished)
                    {
                        running = running + 1;
                        if (workDir.Length > 0 && string.Equals(_jobs[i].Cwd, workDir, StringComparison.OrdinalIgnoreCase))
                        {
                            sameCwdJobs.Add(_jobs[i].Id);
                        }
                    }
                }
                if (running >= MaxRunningJobs)
                {
                    return "ERR|PY_TOO_MANY|运行中任务已达上限 " + MaxRunningJobs.ToString() + "——先等现有任务完成（py-list 查看）";
                }
                _seq = _seq + 1;
                job.Id = "py-" + _seq.ToString();
                job.Script = script;
                job.Args = extra;
                job.Cwd = workDir;
                job.StartedAtMs = Environment.TickCount64;
                _jobs.Add(job);
                TrimFinishedLocked();
            }

            if (sameCwdJobs.Count > 0)
            {
                sameCwdWarn = "同 cwd 已有运行中任务 " + string.Join("、", sameCwdJobs) + "——脚本自有缓存或产物可能撞，建议分 cwd 或串行该批";
                LogStore.Add("PyService", 2, sameCwdWarn, "SYS");
            }

            // [段1b] 命令行组装——脚本路径加引号（含空格路径）；args 原样追加（调用方负责自洽）
            string arguments = "-u \"" + script + "\"";
            if (extra.Length > 0)
            {
                arguments = arguments + " " + extra;
            }
            ProcessStartInfo psi = new ProcessStartInfo();
            psi.FileName = python;
            psi.Arguments = arguments;
            psi.UseShellExecute = false;
            psi.CreateNoWindow = true;
            psi.RedirectStandardOutput = true;
            psi.RedirectStandardError = true;
            psi.RedirectStandardInput = true;
            psi.StandardOutputEncoding = Encoding.UTF8;
            psi.StandardErrorEncoding = Encoding.UTF8;
            if (workDir.Length > 0 && Directory.Exists(workDir))
            {
                psi.WorkingDirectory = workDir;
            }

            // [段1b-2] 缓存隔离（A477）——pycache 与 tmp 落服务级缓存根，同内容 hash 任务不撞
            if (_cacheRoot.Length > 0)
            {
                psi.Environment["PYTHONPYCACHEPREFIX"] = _cacheRoot;
                psi.Environment["TMP"] = _cacheRoot;
                psi.Environment["TEMP"] = _cacheRoot;
                psi.Environment["XDG_CACHE_HOME"] = _cacheRoot;
            }

            // [段1c] 启动——失败回退任务登记（不留在表里）
            Process proc = new Process();
            proc.StartInfo = psi;
            try
            {
                proc.Start();
            }
            catch (Exception ex)
            {
                lock (_gate)
                {
                    _jobs.Remove(job);
                }
                return "ERR|PY_LAUNCH|" + ex.GetType().Name + "|" + ex.Message;
            }
            try
            {
                proc.StandardInput.Close();
            }
            catch (Exception ex)
            {
                LogStore.Add("PyService", 2, "关闭子进程 stdin 失败: " + ex.Message, "SYS");
            }
            lock (_gate)
            {
                job.Pid = proc.Id;
                job.Proc = proc;
            }

            // [段1d] 后台采集——阻塞式 Drain 交给线程池（超时杀树 / 读流上限 / 排空收尾归单点实现）
            Task.Run(delegate
            {
                StdioCaptureResult result = StdioCapture.Drain(proc, DefaultTimeoutMs, MaxOutputChars, MaxOutputChars, delegate (Process target) { KillTree(target); }, "PyService");
                FinishJob(job, result);
            });

            Dictionary<string, object> payload = new Dictionary<string, object>();
            payload["id"] = job.Id;
            payload["pid"] = job.Pid;
            payload["script"] = script;
            payload["state"] = "running";
            payload["startedAt"] = job.StartedAtMs;
            payload["timeoutMs"] = DefaultTimeoutMs;
            payload["cacheDir"] = _cacheRoot;
            if (sameCwdWarn.Length > 0)
            {
                payload["warn"] = sameCwdWarn;
            }
            return JsonUtil.Serialize(payload);
        }

        // [段2] 任务清单
        /// <summary>
        /// 任务清单——运行中（含已运行时长）+ 已完成（含退出码 / 耗时；回执内容待 Get 拉取）。
        /// </summary>
        /// <param name="argsJson">参数 JSON（当前无参数）</param>
        /// <returns>结果 JSON（running / finished 数组 + 上限）</returns>
        public string List(string argsJson)
        {
            List<object> running = new List<object>();
            List<object> finished = new List<object>();
            lock (_gate)
            {
                long now = Environment.TickCount64;
                for (int i = 0; i < _jobs.Count; i = i + 1)
                {
                    PyJob job = _jobs[i];
                    if (!job.Finished)
                    {
                        Dictionary<string, object> row = new Dictionary<string, object>();
                        row["id"] = job.Id;
                        row["script"] = job.Script;
                        row["args"] = job.Args;
                        row["pid"] = job.Pid;
                        row["elapsedMs"] = now - job.StartedAtMs;
                        running.Add(row);
                    }
                    else
                    {
                        Dictionary<string, object> row = new Dictionary<string, object>();
                        row["id"] = job.Id;
                        row["script"] = job.Script;
                        row["exit"] = job.ExitCode;
                        row["timeout"] = job.Timeout;
                        row["elapsedMs"] = job.ElapsedMs;
                        row["stdoutLines"] = CountLines(job.Stdout);
                        row["stderrLines"] = CountLines(job.Stderr);
                        row["truncated"] = job.OutTruncated || job.ErrTruncated;
                        finished.Add(row);
                    }
                }
            }
            Dictionary<string, object> payload = new Dictionary<string, object>();
            payload["running"] = running;
            payload["finished"] = finished;
            payload["runningLimit"] = MaxRunningJobs;
            payload["finishedCapacity"] = MaxFinishedJobs;
            return JsonUtil.Serialize(payload);
        }

        // [段3] 回执拉取
        /// <summary>
        /// 拉取任务回执——运行中返回当前状态（不报错）；已完成返回全量结果并出表（一次性）。
        /// </summary>
        /// <param name="argsJson">参数 JSON（id 必填——任务号）</param>
        /// <returns>结果 JSON 或 ERR| 前缀错误文本</returns>
        public string Get(string argsJson)
        {
            string id = JsonArgs.Get(argsJson, "id");
            if (id.Length == 0 || id == "§PARSE_FAIL§")
            {
                return "ERR|PY_BAD_ARGS|缺少参数 id（任务号；用 py-list 查当前任务）";
            }
            lock (_gate)
            {
                PyJob? job = null;
                for (int i = 0; i < _jobs.Count; i = i + 1)
                {
                    if (string.Equals(_jobs[i].Id, id, StringComparison.Ordinal))
                    {
                        job = _jobs[i];
                        break;
                    }
                }
                if (job == null)
                {
                    return "ERR|PY_JOB_NOT_FOUND|任务不存在或已被拉取：" + id + "（用 py-list 查当前任务）";
                }
                if (!job.Finished)
                {
                    Dictionary<string, object> runningPayload = new Dictionary<string, object>();
                    runningPayload["id"] = job.Id;
                    runningPayload["state"] = "running";
                    runningPayload["pid"] = job.Pid;
                    runningPayload["script"] = job.Script;
                    runningPayload["elapsedMs"] = Environment.TickCount64 - job.StartedAtMs;
                    runningPayload["note"] = "任务仍在运行——完成后再拉取";
                    return JsonUtil.Serialize(runningPayload);
                }
                _jobs.Remove(job);
                Dictionary<string, object> payload = new Dictionary<string, object>();
                payload["id"] = job.Id;
                payload["state"] = "finished";
                payload["script"] = job.Script;
                payload["exit"] = job.ExitCode;
                payload["timeout"] = job.Timeout;
                payload["elapsedMs"] = job.ElapsedMs;
                payload["stdout"] = job.Stdout;
                payload["stderr"] = job.Stderr;
                payload["stdoutLines"] = CountLines(job.Stdout);
                payload["stderrLines"] = CountLines(job.Stderr);
                payload["outTruncated"] = job.OutTruncated;
                payload["errTruncated"] = job.ErrTruncated;
                payload["drained"] = job.Drained;
                return JsonUtil.Serialize(payload);
            }
        }

        // [段4] 路径校验
        /// <summary>
        /// 脚本路径校验——必须在可写受控根内且存在。
        /// </summary>
        /// <param name="script">脚本路径（相对或绝对）</param>
        /// <param name="error">错误文本（空=成功）</param>
        /// <returns>规范全路径（失败返回空串）</returns>
        private string ResolveScript(string script, out string error)
        {
            error = "";
            RootResolveResult rr = RootPathResolver.Expand(script, _entries, Environment.CurrentDirectory);
            if (!rr.Ok)
            {
                error = "ERR|PY_BAD_PATH|脚本路径非法: " + rr.Message;
                return "";
            }
            string full = rr.FullPath;
            if (!IsUnderWritableRoot(full))
            {
                error = "ERR|PY_OUT_OF_ROOT|脚本超出受控根范围：" + full;
                return "";
            }
            if (!File.Exists(full))
            {
                error = "ERR|PY_SCRIPT_NOT_FOUND|脚本不存在：" + full;
                return "";
            }
            return full;
        }
    }
}
