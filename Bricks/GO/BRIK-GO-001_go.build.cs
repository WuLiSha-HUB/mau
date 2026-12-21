// BRIK-GO-001 —— go.build 积木（GoCat 工具组）
// 积木: go.build
// ID:   BRIK-GO-001
// 类别: GO
// 作用: Go 编译裁决（唯一权威）——go build；output 给 -o 产物路径；args 原样追加（缺省等价 ./...）
// 依赖: 无
// 引用: Mau.Runtime（IGoService / DataBox / RootPathResolver / JsonUtil / JsonArgs）
// 原理: 参数校验 → 受控根寻址展开绝对路径 → 组 payload → IGoService.Invoke
// 常用: go_cat.mau 认领线——'go.build'[@bdArgs] > @bdRes
using System;
using Mau.Runtime;

namespace Mau.Bricks
{
    /// <summary>
    /// Go 编译积木——go-build 工具（GoCat 工具组 Flow 认领线消费）。
    /// </summary>
    public static class GoBuildBrick
    {
        /// <summary>
        /// 编译裁决——go build；编译裁决唯一权威。
        /// </summary>
        /// <param name="argsJson">工具参数 JSON（dir 必填；output / args 可选）</param>
        /// <param name="result">服务回执 JSON 或 ERR| 错误文本</param>
        /// <returns>true=执行完成</returns>
        public static bool Build(string argsJson, out string result)
        {
            result = "";
            string badArgs = JsonArgs.Validate(argsJson, "dir output args", "dir", "", "");
            if (badArgs.Length > 0)
            {
                result = badArgs;
                return false;
            }
            string dir = JsonArgs.Get(argsJson, "dir");
            string output = JsonArgs.Get(argsJson, "output");
            string args = JsonArgs.Get(argsJson, "args");
            if (dir == "§PARSE_FAIL§" || output == "§PARSE_FAIL§" || args == "§PARSE_FAIL§")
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
            string outAbs = "";
            if (output.Length > 0)
            {
                string outError;
                outAbs = ExpandPath(output, out outError);
                if (outError.Length > 0)
                {
                    result = outError;
                    return false;
                }
            }
            string payload = "{\"op\":\"build\",\"dir\":" + JsonUtil.Str(absDir) + ",\"output\":" + JsonUtil.Str(outAbs) + ",\"args\":" + JsonUtil.Str(args) + "}";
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
// #MAU_CHECKSUM:SHA256:A9389941459341D8D226A4F5AB47DC57FB26867E0513909DD71D39727D980649
