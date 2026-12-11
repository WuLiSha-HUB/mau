using System;
using System.Collections.Generic;

namespace Mau.Runtime
{
    /// <summary>
    /// 运行时日志通道——可注入（零控制台依赖审查项 P1-6：基座库禁止直接 Console）
    /// 宿主启动时注入 Error（如 CH4 面板/文件）；未注入时仍落审计（category=log.error）。
    /// A426：新增带异常对象的入口——统一补异常类型与栈首行，并按「站点 + 异常类型」频控，
    /// 防止段级 catch 以帧频重复上报把 err_all 灌满、淹没真信号。
    /// </summary>
    public static class RuntimeLog
    {
        /// <summary>
        /// 错误日志通道——宿主注入
        /// </summary>
        public static Action<string>? Error;

        /// <summary>
        /// 同源异常频控窗口（毫秒）
        /// </summary>
        private const int RateWindowMs = 1000;

        /// <summary>
        /// 单窗口内同源异常允许直通的条数（超出只计数不落盘）
        /// </summary>
        private const int RateLimitPerWindow = 5;

        /// <summary>
        /// 频控表条目上限——超出整体清空（防站点名无界增长）
        /// </summary>
        private const int RateTableMax = 64;

        /// <summary>
        /// 频控表——key = 站点 + 异常类型
        /// </summary>
        private static readonly Dictionary<string, RateSlot> _rate = new Dictionary<string, RateSlot>(StringComparer.Ordinal);

        /// <summary>
        /// 频控表锁——异常可能从后台线程经 Inbox 回投，按并发写处理
        /// </summary>
        private static readonly object _rateGate = new object();

        /// <summary>
        /// 输出错误——通道注入时转发；未注入时只落审计。
        /// </summary>
        /// <param name="message">消息</param>
        public static void ErrorOut(string message)
        {
            if (message == null)
            {
                return;
            }
            Forward(message);
        }

        /// <summary>
        /// 输出错误（异常面）——统一补异常类型与栈首行，并按「站点 + 异常类型」频控。
        /// 被抑制的条数在窗口滚动时补报一条，保证「有异常但被聚合」本身可见。
        /// </summary>
        /// <param name="site">错误站点（如 FlowRunner.Inbox）</param>
        /// <param name="ex">异常对象（null 时按纯文本路径处理）</param>
        public static void ErrorOut(string site, Exception ex)
        {
            if (ex == null)
            {
                ErrorOut(site);
                return;
            }
            string type = ex.GetType().Name;
            string key = site + "|" + type;
            long now = Environment.TickCount64;
            int suppressedLastWindow = 0;
            bool pass = true;
            lock (_rateGate)
            {
                if (_rate.Count >= RateTableMax)
                {
                    _rate.Clear();
                }
                RateSlot slot;
                if (!_rate.TryGetValue(key, out slot!))
                {
                    slot = new RateSlot();
                    slot.WindowStartMs = now;
                    _rate[key] = slot;
                }
                if (now - slot.WindowStartMs >= RateWindowMs)
                {
                    suppressedLastWindow = slot.Suppressed;
                    slot.WindowStartMs = now;
                    slot.Count = 0;
                    slot.Suppressed = 0;
                }
                slot.Count = slot.Count + 1;
                if (slot.Count > RateLimitPerWindow)
                {
                    slot.Suppressed = slot.Suppressed + 1;
                    pass = false;
                }
            }
            if (suppressedLastWindow > 0)
            {
                Forward("[" + site + "] 同类异常（" + type + "）上一窗口抑制 " + suppressedLastWindow.ToString() + " 条");
            }
            if (!pass)
            {
                return;
            }
            Forward(Format(site, ex));
        }

        /// <summary>
        /// 异常消息格式化——站点 + 异常类型 + 消息 + 栈首行。
        /// </summary>
        /// <param name="site">错误站点</param>
        /// <param name="ex">异常对象</param>
        /// <returns>单行消息</returns>
        private static string Format(string site, Exception ex)
        {
            string head = "[" + site + "] " + ex.GetType().Name + ": " + ex.Message;
            string stack = "";
            if (ex.StackTrace != null)
            {
                string[] lines = ex.StackTrace.Split('\n');
                if (lines.Length > 0)
                {
                    stack = lines[0].Trim();
                }
            }
            if (stack.Length > 0)
            {
                head = head + " | at " + stack;
            }
            return head;
        }

        /// <summary>
        /// 双出口转发——注入通道（若有）+ 审计（category=log.error；程序级 Default 未配置时不记录）。
        /// </summary>
        /// <param name="message">消息</param>
        private static void Forward(string message)
        {
            if (Error != null)
            {
                Error(message);
            }
            AuditStore? audit = AuditStore.Default;
            if (audit != null)
            {
                audit.Record("RuntimeLog", "log.error", -1, new AuditProp[] {
                    new AuditProp("message", AuditStore.Summarize(message))
                });
            }
        }

        /// <summary>
        /// 频控槽——同源异常的窗口起点、直通计数与抑制计数。
        /// </summary>
        private sealed class RateSlot
        {
            /// <summary>
            /// 当前窗口起点（Environment.TickCount64 毫秒）
            /// </summary>
            public long WindowStartMs;

            /// <summary>
            /// 本窗口已上报条数（含被抑制者）
            /// </summary>
            public int Count;

            /// <summary>
            /// 本窗口被抑制条数
            /// </summary>
            public int Suppressed;
        }
    }
}
