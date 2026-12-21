// BRIK-GO-009 —— go.patch 积木（GoCat 工具组）
// 积木: go.patch
// ID:   BRIK-GO-009
// 类别: GO
// 作用: Go 符号级替换——符号模式（symbol+body）或替换模式（old+new）；写后语法诊断
// 依赖: 无
// 引用: Mau.Runtime（IGoService / DataBox / RootPathResolver / JsonUtil / JsonArgs）
// 原理: 参数校验 → 受控根寻址展开绝对路径 → 组 payload → IGoService.Invoke
// 常用: go_cat.mau 认领线——'go.patch'[@gpArgs] > @gpRes
using System;
using Mau.Runtime;

namespace Mau.Bricks
{
    /// <summary>
    /// Go 符号级替换积木——go-patch 工具（GoCat 工具组 Flow 认领线消费）。
    /// </summary>
    public static class GoPatchBrick
    {
        /// <summary>
        /// 符号级替换——file 必填；symbol+body 或 old+new 二选一。
        /// </summary>
        /// <param name="argsJson">工具参数 JSON（file 必填；symbol / body / old / new 可选）</param>
        /// <param name="result">服务回执 JSON 或 ERR| 错误文本</param>
        /// <returns>true=执行完成</returns>
        public static bool Patch(string argsJson, out string result)
        {
            result = "";
            string badArgs = JsonArgs.Validate(argsJson, "file symbol body old new", "file", "", "");
            if (badArgs.Length > 0)
            {
                result = badArgs;
                return false;
            }
            string file = JsonArgs.Get(argsJson, "file");
            string symbol = JsonArgs.Get(argsJson, "symbol");
            string body = JsonArgs.Get(argsJson, "body");
            string oldText = JsonArgs.Get(argsJson, "old");
            string newText = JsonArgs.Get(argsJson, "new");
            if (file == "§PARSE_FAIL§" || symbol == "§PARSE_FAIL§" || body == "§PARSE_FAIL§" || oldText == "§PARSE_FAIL§" || newText == "§PARSE_FAIL§")
            {
                result = "ERR|GO_BAD_ARGS|工具参数 JSON 解析失败";
                return false;
            }
            string fileError;
            string absFile = ExpandPath(file, out fileError);
            if (fileError.Length > 0)
            {
                result = fileError;
                return false;
            }
            string payload = "{\"op\":\"patch\",\"file\":" + JsonUtil.Str(absFile) + ",\"symbol\":" + JsonUtil.Str(symbol)
                + ",\"body\":" + JsonUtil.Str(body) + ",\"old\":" + JsonUtil.Str(oldText) + ",\"new\":" + JsonUtil.Str(newText) + "}";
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
// #MAU_CHECKSUM:SHA256:B40335E83AFD3641422E76469E112DFAF19A8341C944DCC9367933E50601B239
