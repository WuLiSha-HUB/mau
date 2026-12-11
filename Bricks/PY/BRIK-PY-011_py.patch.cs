// ═══════════════════════════════════════════════════
// 积木: py.patch
// ID:   BRIK-PY-011
// 类别: PY
// 作用: py 符号级整段替换（libcst，保注释与格式；另支持 old/new 字面唯一替换）——LLM 工具 py-patch 的语料执行面
// 依赖: 无
// 引用: Mau.Runtime（IPyHostService / DataBox / JsonArgs / JsonUtil / WorkspaceConfig / RootPathResolver）
// 原理: 参数校验 → 受控根寻址展开绝对路径 → Invoke({"name":"pytools","op":"patch","args":<工具参数 JSON>})
// 常用: py_cat.mau 认领线——'py.patch'[@pkpArgs] > @pkpRes
// ═══════════════════════════════════════════════════
using System;
using Mau.Runtime;

namespace Mau.Bricks
{
    /// <summary>
    /// py 改写积木——py-patch 工具（对齐 cs-patch / ts-patch 的语义级写面）。
    /// </summary>
    public static class PyPatchBrick
    {
        /// <summary>
        /// 符号级整段替换——转调 pytools 常驻服务的 patch op。
        /// </summary>
        /// <param name="argsJson">工具参数 JSON（file 必填；符号模式 symbol + body，替换模式 old + new）</param>
        /// <param name="result">服务回执 JSON（含 diff / changedLines）或 ERR| 错误文本</param>
        /// <returns>true=调用完成（回执内 ok 字段表达业务成败）</returns>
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
            if (file == "§PARSE_FAIL§" || symbol == "§PARSE_FAIL§" || body == "§PARSE_FAIL§"
                || oldText == "§PARSE_FAIL§" || newText == "§PARSE_FAIL§")
            {
                result = "ERR|PY_BAD_ARGS|工具参数 JSON 解析失败";
                return false;
            }
            string pathError;
            string absFile = ExpandPath(file, out pathError);
            if (pathError.Length > 0)
            {
                result = pathError;
                return false;
            }
            string newArgs;
            if (symbol.Length > 0)
            {
                newArgs = JsonUtil.Object(("file", absFile), ("symbol", symbol), ("body", body));
            }
            else
            {
                newArgs = JsonUtil.Object(("file", absFile), ("old", oldText), ("new", newText));
            }
            try
            {
                IPyHostService service;
                DataBox.TryResolve<IPyHostService>(out service);
                if (service == null)
                {
                    result = "ERR|PY_SERVICE_NOT_INJECTED|宿主未注入 IPyHostService";
                    return false;
                }
                result = service.Invoke(JsonUtil.Object(("name", "pytools"), ("op", "patch"), ("args", newArgs)));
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
// #MAU_CHECKSUM:SHA256:84F2158900B9831390D084A9B9834696F8F6689C5EBBBAB68223107CAF32004A
