using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Text;

namespace Mau.Runtime
{
    /// <summary>
    /// Python 执行服务的同步分部（<see cref="PyService"/> partial）——阻塞式短命脚本执行。
    /// <para>
    /// <see cref="Run"/> 起-跑-退一次返回（<see cref="StdioCapture.Drain"/> 阻塞采集 + 超时杀树）；
    /// 回执字段面与异步任务 py-get 对齐（exit / timeout / stdout / stderr / 行数 / 耗时）。
    /// </para>
    /// <para>
    /// 超时按调用方 timeout_ms——默认 30000 毫秒，上限 120000（与工具执行层单次时限同口径）。
    /// 异步投递面（RunAsync / List / Get）归 <c>PyService.Run.cs</c>。
    /// </para>
    /// </summary>
    public partial class PyService
    {
        /// <summary>同步执行默认超时毫秒（调用方未给 timeout_ms 时）</summary>
        private const int SyncDefaultTimeoutMs = 30000;

        /// <summary>同步执行超时上限（与工具执行层单次时限 120s 同口径）</summary>
        private const int SyncMaxTimeoutMs = 120000;

        // [段1] 同步执行
        /// <summary>
        /// 同步执行一个 py 脚本——阻塞至进程退出或超时（超时杀树），一次返回结果。
        /// </summary>
        /// <param name="argsJson">参数 JSON（script 必填；args 可选——命令行参数；cwd 可选——默认脚本所在目录；timeout_ms 可选——默认 30000，上限 120000）</param>
        /// <returns>结果 JSON（exit / timeout / stdout / stderr / stdoutLines / stderrLines / outTruncated / errTruncated / drained / elapsedMs / script）或 ERR| 前缀错误文本</returns>
        public string Run(string argsJson)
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
            int timeoutMs = ParseTimeout(JsonArgs.Get(argsJson, "timeout_ms"));

            // [段1a] 命令行组装——脚本路径加引号（含空格路径）；args 原样追加（调用方负责自洽）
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

            // [段1b] 启动——失败即 ERR 回执（不留在任务表）
            Stopwatch watch = Stopwatch.StartNew();
            Process proc;
            try
            {
                proc = new Process();
                proc.StartInfo = psi;
                proc.Start();
            }
            catch (Exception ex)
            {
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

            // [段1c] 阻塞采集——单点 StdioCapture.Drain（逐行泵送 + 超时杀树 + 排空收尾）
            StdioCaptureResult capture = StdioCapture.Drain(proc, timeoutMs, MaxOutputChars, MaxOutputChars, delegate (Process target) { KillTree(target); }, "PyService");
            watch.Stop();

            // [段1d] 回执装配——与异步任务 py-get 回执字段面对齐（截断与排空同样出声）
            Dictionary<string, object> fields = new Dictionary<string, object>();
            fields["exit"] = capture.ExitCode;
            fields["timeout"] = capture.Timeout;
            fields["stdout"] = capture.Stdout;
            fields["stderr"] = capture.Stderr;
            fields["stdoutLines"] = CountLines(capture.Stdout);
            fields["stderrLines"] = CountLines(capture.Stderr);
            fields["outTruncated"] = capture.OutTruncated;
            fields["errTruncated"] = capture.ErrTruncated;
            fields["drained"] = capture.Drained;
            fields["elapsedMs"] = watch.ElapsedMilliseconds;
            fields["script"] = script;
            return JsonUtil.Serialize(fields);
        }

        /// <summary>
        /// 超时参数解析——空 / 非法 / 非正数回落默认 30000；超上限按 120000 截顶。
        /// </summary>
        /// <param name="raw">timeout_ms 原始串</param>
        /// <returns>生效超时毫秒</returns>
        private static int ParseTimeout(string raw)
        {
            if (raw.Length == 0 || raw == "§PARSE_FAIL§")
            {
                return SyncDefaultTimeoutMs;
            }
            int value;
            if (!int.TryParse(raw, out value))
            {
                return SyncDefaultTimeoutMs;
            }
            if (value <= 0)
            {
                return SyncDefaultTimeoutMs;
            }
            if (value > SyncMaxTimeoutMs)
            {
                return SyncMaxTimeoutMs;
            }
            return value;
        }
    }
}
