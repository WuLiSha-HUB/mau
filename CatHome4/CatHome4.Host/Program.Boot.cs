using System;
using System.Collections.Generic;
using System.IO;
using System.Text;
using CatHome4.Contracts;
using CatHome4.Core;
using CatHome4.Http;
using Mau.Runtime;

namespace CH4
{
    /// <summary>
    /// Program 启动韧性分部（A260）——降级登记解析 / 启动报告落盘 / 启动健康快照 / 主端口回退。
    /// 规格：Project/CH4/design-ch4-host-bootstrap-resilience.md。
    /// 边界：本分部不承担任何业务逻辑，只把「启动期降级事实」翻译成内核侧可见面（日志 / 快照 / 报告）。
    /// 🔴 P2 拆分（design-ch4-platform §一）：启动提示窗与「打开目录」属桌面出口 → CatHome4.Desktop.Win；
    /// 内核经 IHostShell.ShowStartupHealth 让出口决定提示面形态（桌面弹窗 / headless stderr）。
    /// </summary>
    public static partial class Program
    {
        // [段1] 启动报告
        /// <summary>
        /// 最近一次启动报告的实际路径——空=尚未落盘或全部落点失败（快照 / 提示面据此显示）。
        /// </summary>
        internal static string StartupReportPath { get; private set; } = "";

        // [段2] 降级事实登记
        /// <summary>
        /// 登记配置目录不可写（内存态运行）——三个配置池构造后统一调用。
        /// </summary>
        /// <param name="writable">目录是否可写</param>
        /// <param name="error">不可写原因</param>
        /// <param name="ability">受影响能力</param>
        internal static void ReportStorageDegrade(bool writable, string error, string ability)
        {
            if (writable)
            {
                return;
            }
            StartupDegradation.Report("CFG_READONLY", StartupDegradation.KindEnv, ability,
                StartupDegradation.StateReadonly, "配置目录不可写：" + error,
                "检查数据根权限或改用可写位置（CH4_DATA_ROOT）", "S1");
        }

        /// <summary>
        /// 解析并登记一条库侧降级事实——格式 `code|state|detail`（WorkspaceConfig.LoadDegrades 同构）。
        /// </summary>
        /// <param name="line">库侧事实串</param>
        /// <param name="ability">受影响能力</param>
        /// <param name="fix">修复指引</param>
        /// <param name="stage">启动段名</param>
        internal static void ReportLoadDegrade(string line, string ability, string fix, string stage)
        {
            if (line == null || line.Length == 0)
            {
                return;
            }
            int p1 = line.IndexOf('|');
            int p2 = -1;
            if (p1 >= 0)
            {
                p2 = line.IndexOf('|', p1 + 1);
            }
            string code = "BOOT_DEGRADE";
            string state = StartupDegradation.StateFallback;
            string detail = line;
            if (p1 >= 1)
            {
                code = line.Substring(0, p1);
            }
            if (p2 > p1)
            {
                state = line.Substring(p1 + 1, p2 - p1 - 1);
                detail = line.Substring(p2 + 1);
            }
            else if (p1 >= 1)
            {
                detail = line.Substring(p1 + 1);
            }
            string kind = StartupDegradation.KindConfig;
            if (code.StartsWith("ROOT_", StringComparison.Ordinal)
                || string.Equals(code, "CFG_UNREADABLE", StringComparison.Ordinal))
            {
                kind = StartupDegradation.KindEnv;
            }
            StartupDegradation.Report(code, kind, ability, state, detail, fix, stage);
            BootLog.Add(stage, code + " | " + detail);
        }

        /// <summary>
        /// 登记启动链未预期异常（A454）——交互模式不阻启：报告 + 提示窗 + 最小可用宿主。
        /// </summary>
        /// <param name="ex">未预期异常</param>
        internal static void ReportBootFailed(Exception ex)
        {
            StartupDegradation.Report("BOOT_FAILED", StartupDegradation.KindInternal, "宿主启动链",
                StartupDegradation.StateUnavailable,
                "启动链未预期异常：" + ex.GetType().Name + "：" + ex.Message,
                "查看启动报告（startup_report.json）与运行日志 err_all.txt 定位，修复后重启", "S7");
        }

        // [段3] 启动健康快照
        /// <summary>
        /// 构建快照 boot 段——启动健康面的统一数据源（HTTP 快照 / 面板页签 / 提示面 / 报告共用）。
        /// </summary>
        /// <returns>boot 段 JSON 对象文本</returns>
        internal static string BuildBootJson()
        {
            StartupDegradeEntry[] entries = StartupDegradation.Snapshot();
            List<string> items = new List<string>();
            for (int i = 0; i < entries.Length; i = i + 1)
            {
                StartupDegradeEntry entry = entries[i];
                items.Add(JsonUtil.Object(
                    ("code", entry.Code),
                    ("kind", entry.Kind),
                    ("ability", entry.Ability),
                    ("state", entry.State),
                    ("detail", entry.Detail),
                    ("fix", entry.Fix),
                    ("stage", entry.Stage),
                    ("at", entry.At),
                    ("count", entry.Count)));
            }
            return JsonUtil.Object(
                ("ok", entries.Length == 0),
                ("count", entries.Length),
                ("summary", StartupDegradation.BuildSummaryLine()),
                ("sink", BootLog.SinkDir),
                ("sinkMode", BootLog.SinkMode),
                ("reportPath", StartupReportPath),
                ("degraded", JsonUtil.RawArray(items.ToArray())));
        }

        // [段4] 启动报告落盘
        /// <summary>
        /// 落盘启动报告——最近一次启动的完整降级清单（覆盖写）。
        /// 落点：数据根 Data/runtime/startup_report.json；不可写时回落早期 sink 目录。
        /// </summary>
        /// <param name="mode">启动形态（interactive / non-interactive）</param>
        internal static void WriteStartupReport(string mode)
        {
            try
            {
                string dataRoot = ResolveDataRoot();
                string path = Path.Combine(dataRoot, "Data", "runtime", "startup_report.json");
                // [段1] 确定落点——数据根 runtime 优先；不可写时回落早期 sink 目录
                bool pathOk = false;
                try
                {
                    Directory.CreateDirectory(Path.GetDirectoryName(path));
                    pathOk = true;
                }
                catch (Exception)
                {
                    pathOk = false;
                }
                if (!pathOk)
                {
                    if (BootLog.SinkDir.Length > 0)
                    {
                        path = Path.Combine(BootLog.SinkDir, "startup_report.json");
                        pathOk = true;
                    }
                }
                if (!pathOk)
                {
                    StartupReportPath = "";
                    BootLog.Add("S7", "启动报告无法落盘（数据根与 sink 均不可写）");
                    return;
                }
                // [段2] 先置路径再构造内容——boot 段内嵌的 reportPath 与实际落点一致
                StartupReportPath = path;
                string json = JsonUtil.Object(
                    ("ts", DateTime.Now.ToString("yyyy-MM-dd HH:mm:ss")),
                    ("version", typeof(Program).Assembly.GetName().Version.ToString()),
                    ("mode", mode),
                    ("boot", JsonUtil.Raw(BuildBootJson())));
                File.WriteAllText(path, json, new UTF8Encoding(false));
            }
            catch (Exception ex)
            {
                StartupReportPath = "";
                BootLog.Add("S7", "启动报告写入失败：" + ex.Message);
            }
        }

        // [段5] 主端口回退
        /// <summary>
        /// 启动主 HTTP 宿主——首选端口被占时按端口段顺序回退；段内全占则降级为「无外观层」（返回 null，宿主继续运行）。
        /// </summary>
        /// <param name="options">宿主参数（Port 由本方法覆写）</param>
        /// <param name="preferredPort">首选端口（配置 / 端口段主端口）</param>
        /// <param name="actualPort">实际绑定端口（失败为 0）</param>
        /// <returns>宿主实例（null=端口段耗尽）</returns>
        internal static HttpHost StartMainHostWithFallback(HttpHostOptions options, int preferredPort, out int actualPort)
        {
            actualPort = 0;
            List<int> candidates = new List<int>();
            candidates.Add(preferredPort);
            int step = 1;
            int from = preferredPort;
            int to = preferredPort;
            if (_portBand != null)
            {
                step = _portBand.FamilyStep();
                from = _portBand.FamilyFrom;
                to = _portBand.FamilyTo;
            }
            int port = from;
            while (true)
            {
                if (port != preferredPort)
                {
                    candidates.Add(port);
                }
                if (port == to)
                {
                    break;
                }
                port = port + step;
                if (candidates.Count > 300)
                {
                    break;
                }
            }
            string lastError = "";
            for (int i = 0; i < candidates.Count; i = i + 1)
            {
                options.Port = candidates[i];
                try
                {
                    HttpHost host = HttpHost.Start(options);
                    actualPort = candidates[i];
                    if (candidates[i] != preferredPort)
                    {
                        StartupDegradation.Report("PORT_FALLBACK", StartupDegradation.KindEnv, "外观层（主端口）",
                            StartupDegradation.StateFallback,
                            "端口 " + preferredPort + " 不可用，已改用 " + candidates[i] + "（" + lastError + "）",
                            "关闭占用端口的进程后重启即可回到首选端口", "S6");
                    }
                    return host;
                }
                catch (Exception ex)
                {
                    lastError = ex.Message;
                }
            }
            StartupDegradation.Report("PORT_EXHAUSTED", StartupDegradation.KindEnv, "外观层（主端口）",
                StartupDegradation.StateUnavailable,
                "端口段 " + from.ToString() + ".." + to.ToString() + " 全部不可用：" + lastError,
                "关闭占用端口的进程后重启", "S6");
            return null;
        }
    }
}
