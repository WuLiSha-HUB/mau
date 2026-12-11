// ═══════════════════════════════════════════════════
// 积木: py.lint
// ID:   BRIK-PY-013
// 类别: PY
// 作用: py 规范扫描（ruff 显式规则族，JSON 回执）——LLM 工具 py-lint 的语料执行面
// 依赖: 无
// 引用: Mau.Runtime（IPyHostService / DataBox / JsonArgs / JsonUtil / WorkspaceConfig / RootPathResolver）
// 原理: 参数校验 → 受控根寻址展开绝对路径 → Invoke({"name":"pytools","op":"lint","args":<工具参数 JSON>})——规则族在服务侧写死（design-ch4-py-tools §五）
// 常用: py_cat.mau 认领线——'py.lint'[@pklArgs] > @pklRes
// ═══════════════════════════════════════════════════
using System;
using Mau.Runtime;

namespace Mau.Bricks
{
    /// <summary>
    /// py 规范扫描积木——py-lint 工具（对齐 ts-lint 的机检面）。
    /// </summary>
    public static class PyLintBrick
    {
        /// <summary>
        /// 跑规范扫描——转调 pytools 常驻服务的 lint op。
        /// </summary>
        /// <param name="argsJson">工具参数 JSON（path 必填——文件或目录）</param>
        /// <param name="result">服务回执 JSON（含 items）或 ERR| 错误文本</param>
        /// <returns>true=调用完成（回执内 total 表达问题数）</returns>
        public static bool Lint(string argsJson, out string result)
        {
            result = "";
            string badArgs = JsonArgs.Validate(argsJson, "path", "path", "", "");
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
            string pathError;
            string absPath = ExpandPath(path, out pathError);
            if (pathError.Length > 0)
            {
                result = pathError;
                return false;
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
                result = service.Invoke(JsonUtil.Object(("name", "pytools"), ("op", "lint"), ("args", JsonUtil.Object(("path", absPath)))));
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
// #MAU_CHECKSUM:SHA256:DF2E5FE48AED3041875AF244E14888E4BE246D20F4D0085BD0B3E9FB6A5775E0
