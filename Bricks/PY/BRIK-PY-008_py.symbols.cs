// ═══════════════════════════════════════════════════
// 积木: py.symbols
// ID:   BRIK-PY-008
// 类别: PY
// 作用: py 符号清单（模块 / 类 / 函数 / 方法 / 常量 + 签名 + 行号）——LLM 工具 py-list 的语料执行面
// 依赖: 无
// 引用: Mau.Runtime（IPyHostService / DataBox / JsonArgs / JsonUtil / WorkspaceConfig / RootPathResolver）
// 原理: 参数校验 → 受控根寻址展开绝对路径 → Invoke({"name":"pytools","op":"list","args":<工具参数 JSON>})——服务侧 op 名沿用 list（工具名 py-list 避开执行面 py-run-list）
// 常用: py_cat.mau 认领线——'py.symbols'[@pksArgs] > @pksRes
// ═══════════════════════════════════════════════════
using System;
using Mau.Runtime;

namespace Mau.Bricks
{
    /// <summary>
    /// py 符号清单积木——py-list 工具（对齐 cs-list / ts-list 的语义级结构面）。
    /// </summary>
    public static class PySymbolsBrick
    {
        /// <summary>
        /// 列符号清单——转调 pytools 常驻服务的 list op。
        /// </summary>
        /// <param name="argsJson">工具参数 JSON（path 必填——文件或目录；kind 可选——all / class / function / method / const）</param>
        /// <param name="result">服务回执 JSON 或 ERR| 错误文本</param>
        /// <returns>true=调用完成（回执内 items 表达结果）</returns>
        public static bool Symbols(string argsJson, out string result)
        {
            result = "";
            string badArgs = JsonArgs.Validate(argsJson, "path kind", "path", "kind", "all|class|function|method|const");
            if (badArgs.Length > 0)
            {
                result = badArgs;
                return false;
            }
            string path = JsonArgs.Get(argsJson, "path");
            string kind = JsonArgs.Get(argsJson, "kind");
            if (path == "§PARSE_FAIL§" || kind == "§PARSE_FAIL§")
            {
                result = "ERR|PY_BAD_ARGS|工具参数 JSON 解析失败";
                return false;
            }
            string pathError;
            string absPath = ExpandPath(path, out pathError);
            if (pathError.Length > 0)
            {
                result = pathError;
                return false;
            }
            string newArgs = kind.Length > 0 ? JsonUtil.Object(("path", absPath), ("kind", kind)) : JsonUtil.Object(("path", absPath));
            try
            {
                IPyHostService service;
                DataBox.TryResolve<IPyHostService>(out service);
                if (service == null)
                {
                    result = "ERR|PY_SERVICE_NOT_INJECTED|宿主未注入 IPyHostService";
                    return false;
                }
                result = service.Invoke(JsonUtil.Object(("name", "pytools"), ("op", "list"), ("args", newArgs)));
                return true;
            }
            catch (Exception ex)
            {
                result = "ERR|" + ex.GetType().Name + "|" + ex.Message;
                return false;
            }
        }

        /// <summary>
        /// 受控根寻址展开——&lt;根id&gt;:&lt;相对&gt; 或绝对路径 → 绝对路径。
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
            RootResolveResult rr = RootPathResolver.Expand(raw, ws.Roots, Environment.CurrentDirectory);
            if (!rr.Ok)
            {
                error = "ERR|PY_BAD_PATH|路径解析失败（" + raw + "）: " + rr.ErrorCode;
                return "";
            }
            return rr.FullPath;
        }
    }
}
// #MAU_CHECKSUM:SHA256:B071DB1459F95C300F66A09CC5EB50D244DA7966DFD6EFC4FF388E66D6AF3604
