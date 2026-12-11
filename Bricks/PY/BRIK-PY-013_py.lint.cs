// ═══════════════════════════════════════════════════
// 积木: py.lint
// ID:   BRIK-PY-013
// 类别: PY
// 作用: py 规范扫描（ruff 显式规则族，JSON 回执）——LLM 工具 py-lint 的语料执行面
// 依赖: 无
// 引用: Mau.Runtime（IPyHostService / DataBox / JsonArgs / JsonUtil）
// 原理: DataBox.TryResolve<IPyHostService> → Invoke({"name":"pytools","op":"lint","args":<工具参数 JSON>})——规则族在服务侧写死（design-ch4-py-tools §五）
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
            try
            {
                IPyHostService service;
                DataBox.TryResolve<IPyHostService>(out service);
                if (service == null)
                {
                    result = "ERR|PY_SERVICE_NOT_INJECTED|宿主未注入 IPyHostService";
                    return false;
                }
                result = service.Invoke(JsonUtil.Object(("name", "pytools"), ("op", "lint"), ("args", argsJson)));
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
// #MAU_CHECKSUM:SHA256:4063B7F8D93EC94FD81C5E81390A1574A19F37FF678DC536BC71D87E10CA0104
