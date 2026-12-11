// ═══════════════════════════════════════════════════
// 积木: py.docstring
// ID:   BRIK-PY-012
// 类别: PY
// 作用: py docstring 缺失 / Google 风格段扫描（模块 / 类 / 函数 / 方法）——LLM 工具 py-docstring 的语料执行面
// 依赖: 无
// 引用: Mau.Runtime（IPyHostService / DataBox / JsonArgs / JsonUtil）
// 原理: DataBox.TryResolve<IPyHostService> → Invoke({"name":"pytools","op":"docstring","args":<工具参数 JSON>})
// 常用: py_cat.mau 认领线——'py.docstring'[@pkdArgs] > @pkdRes
// ═══════════════════════════════════════════════════
using System;
using Mau.Runtime;

namespace Mau.Bricks
{
    /// <summary>
    /// py 注释覆盖积木——py-docstring 工具（对齐 cs-comment_check 的判定面）。
    /// </summary>
    public static class PyDocstringBrick
    {
        /// <summary>
        /// 扫 docstring 缺口——转调 pytools 常驻服务的 docstring op。
        /// </summary>
        /// <param name="argsJson">工具参数 JSON（path 必填——文件或目录）</param>
        /// <param name="result">服务回执 JSON（含 items）或 ERR| 错误文本</param>
        /// <returns>true=调用完成（回执内 total 表达缺口数）</returns>
        public static bool Docstring(string argsJson, out string result)
        {
            result = "";
            string badArgs = JsonArgs.Validate(argsJson, "path", "path", "", "");
            if (badArgs.Length > 0)
            {
                result = badArgs;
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
                result = service.Invoke(JsonUtil.Object(("name", "pytools"), ("op", "docstring"), ("args", argsJson)));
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
// #MAU_CHECKSUM:SHA256:FBE662E1B2639A8EDEDB03A4BE3EBFCC36FBB18A6CC55591450012012804BF51
