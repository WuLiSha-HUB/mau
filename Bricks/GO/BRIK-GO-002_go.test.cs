// BRIK-GO-002 —— go.test 积木（GoCat 工具组）
// 积木: go.test
// ID:   BRIK-GO-002
// 类别: GO
// 作用: Go 跑测——go test；filter→-run · count1→-count=1 · verbose→-v；args 原样追加（缺省等价 ./...）
// 依赖: 无
// 引用: Mau.Runtime（IGoService / DataBox / RootPathResolver / JsonUtil / JsonArgs）
// 原理: 参数校验 → 受控根寻址展开绝对路径 → 组 payload → IGoService.Invoke
// 常用: go_cat.mau 认领线——'go.test'[@tsArgs] > @tsRes
using System;
using Mau.Runtime;

namespace Mau.Bricks
{
    /// <summary>
    /// Go 跑测积木——go-test 工具（GoCat 工具组 Flow 认领线消费）。
    /// </summary>
    public static class GoTestBrick
    {
        /// <summary>
        /// 跑测——go test；回执 cached 标注缓存命中（非未执行）。
        /// </summary>
        /// <param name="argsJson">工具参数 JSON（dir 必填；filter / count1 / verbose / args 可选）</param>
        /// <param name="result">服务回执 JSON 或 ERR| 错误文本</param>
        /// <returns>true=执行完成</returns>
        public static bool Test(string argsJson, out string result)
        {
            result = "";
            string badArgs = JsonArgs.Validate(argsJson, "dir filter count1 verbose race args", "dir", "", "");
            if (badArgs.Length > 0)
            {
                result = badArgs;
                return false;
            }
            string dir = JsonArgs.Get(argsJson, "dir");
            string filter = JsonArgs.Get(argsJson, "filter");
            string count1 = JsonArgs.Get(argsJson, "count1");
            string verbose = JsonArgs.Get(argsJson, "verbose");
            string race = JsonArgs.Get(argsJson, "race");
            string args = JsonArgs.Get(argsJson, "args");
            if (dir == "§PARSE_FAIL§" || filter == "§PARSE_FAIL§" || count1 == "§PARSE_FAIL§" || verbose == "§PARSE_FAIL§" || race == "§PARSE_FAIL§" || args == "§PARSE_FAIL§")
            {
                result = "ERR|GO_BAD_ARGS|工具参数 JSON 解析失败";
                return false;
            }
            string dirError;
            string absDir = ExpandPath(dir, out dirError);
            if (dirError.Length > 0)
            {
                result = dirError;
                return false;
            }
            bool count1Flag = string.Equals(count1, "true", StringComparison.OrdinalIgnoreCase);
            bool verboseFlag = string.Equals(verbose, "true", StringComparison.OrdinalIgnoreCase);
            bool raceFlag = string.Equals(race, "true", StringComparison.OrdinalIgnoreCase);
            string payload = "{\"op\":\"test\",\"dir\":" + JsonUtil.Str(absDir) + ",\"filter\":" + JsonUtil.Str(filter)
                + ",\"count1\":" + (count1Flag ? "true" : "false") + ",\"verbose\":" + (verboseFlag ? "true" : "false")
                + ",\"race\":" + (raceFlag ? "true" : "false")
                + ",\"args\":" + JsonUtil.Str(args) + "}";
            return Invoke(payload, out result);
        }

        /// <summary>
        /// 受控根寻址展开——&lt;根id&gt;:&lt;相对&gt; 或绝对路径 → 绝对路径；须落可写受控根内。
        /// </summary>
        /// <param name="raw">原始路径</param>
        /// <param name="error">错误文本（空=成功）</param>
        /// <returns>绝对路径</returns>
        private static string ExpandPath(string raw, out string error)
        {
            error = "";
            WorkspaceConfig ws = null!;
            DataBox.TryResolve<WorkspaceConfig>(out ws);
            if (ws == null)
            {
                return raw;
            }
            RootResolveResult rr = RootPathResolver.ResolveOwned(raw, ws.Roots, Environment.CurrentDirectory);
            if (!rr.Ok)
            {
                if (rr.ErrorCode == RootPathResolver.ErrOutOfScope)
                {
                    error = "ERR|GO_OUT_OF_ROOT|路径超出受控根：" + raw;
                }
                else
                {
                    error = "ERR|GO_BAD_PATH|路径解析失败（" + raw + "）: " + rr.ErrorCode;
                }
                return "";
            }
            if (!RootWritable(ws, rr.RootId))
            {
                error = "ERR|GO_OUT_OF_ROOT|路径不在可写受控根内：" + rr.FullPath;
                return "";
            }
            return rr.FullPath;
        }

        /// <summary>
        /// 受控根可写判定——按根 id 查根表 writable 标志。
        /// </summary>
        /// <param name="ws">工作区配置</param>
        /// <param name="rootId">根 id</param>
        /// <returns>true=可写</returns>
        private static bool RootWritable(WorkspaceConfig ws, string rootId)
        {
            for (int i = 0; i < ws.Roots.Length; i = i + 1)
            {
                if (string.Equals(ws.Roots[i].Id, rootId, StringComparison.OrdinalIgnoreCase))
                {
                    return ws.Roots[i].Writable;
                }
            }
            return false;
        }

        /// <summary>
        /// 投递服务调用——payload 交 IGoService（进程与协议归服务层）。
        /// </summary>
        /// <param name="payload">请求体 JSON 文本</param>
        /// <param name="result">服务回执或 ERR| 文本</param>
        /// <returns>true=执行完成</returns>
        private static bool Invoke(string payload, out string result)
        {
            try
            {
                IGoService service;
                DataBox.TryResolve<IGoService>(out service);
                if (service == null)
                {
                    result = "ERR|GO_NO_SERVICE|宿主未注入 IGoService";
                    return false;
                }
                result = service.Invoke(payload);
                return true;
            }
            catch (Exception ex)
            {
                result = "ERR|" + ex.GetType().Name + "|" + ex.Message;
                return false;
            }
        }
    }
}
// #MAU_CHECKSUM:SHA256:9A0E4AED50CCC94FFFAB8F12358F8185519A98884A5AC22DF4E6E46D6E0D634E
