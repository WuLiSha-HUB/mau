// ═══════════════════════════════════════════════════
// 积木: py.info
// ID:   BRIK-PY-006
// 类别: PY
// 作用: py 工程口径（解释器 / 四项依赖实装 / 目标文件集 / ruff 规则族）——LLM 工具 py-info 的语料执行面
// 依赖: 无
// 引用: Mau.Runtime（IPyHostService / DataBox / JsonArgs / JsonUtil / WorkspaceConfig / RootPathResolver）
// 原理: 参数校验 → 受控根寻址展开绝对路径 → Invoke({"name":"pytools","op":"info","args":<工具参数 JSON>})——服务侧按 op 分派（tools/py/pytools_service.py）
// 常用: py_cat.mau 认领线——'py.info'[@piiArgs] > @piiRes
// ═══════════════════════════════════════════════════
using System;
using Mau.Runtime;

namespace Mau.Bricks
{
    /// <summary>
    /// py 工程口径积木——py-info 工具（PyCat 常驻服务面调用）。
    /// </summary>
    public static class PyInfoBrick
    {
        /// <summary>
        /// 取 py 工程口径——转调 pytools 常驻服务的 info op。
        /// </summary>
        /// <param name="argsJson">工具参数 JSON（path 可选——目录 / 文件，空取服务工作目录）</param>
        /// <param name="result">服务回执 JSON 或 ERR| 错误文本</param>
        /// <returns>true=调用完成（回执内 ok 字段表达业务成败）</returns>
        public static bool Info(string argsJson, out string result)
        {
            result = "";
            string badArgs = JsonArgs.Validate(argsJson, "path", "", "", "");
            if (badArgs.Length > 0)
            {
                result = badArgs;
                return false;
            }
            string path = JsonArgs.Get(argsJson, "path");
            if (path == "§PARSE_FAIL§")
            {
                result = "ERR|PY_BAD_ARGS|工具参数 JSON 解析失败";
                return false;
            }
            string newArgs = argsJson;
            if (path.Length > 0)
            {
                string pathError;
                string absPath = ExpandPath(path, out pathError);
                if (pathError.Length > 0)
                {
                    result = pathError;
                    return false;
                }
                newArgs = JsonUtil.Object(("path", absPath));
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
                result = service.Invoke(JsonUtil.Object(("name", "pytools"), ("op", "info"), ("args", newArgs)));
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
// #MAU_CHECKSUM:SHA256:6BC8ED3476B8F63BC7DB05B07B0A9BC50E42B43C1475B5FD03D6558D3EF72389
