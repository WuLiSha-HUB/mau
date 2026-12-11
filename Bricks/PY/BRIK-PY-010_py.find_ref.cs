// ═══════════════════════════════════════════════════
// 积木: py.find_ref
// ID:   BRIK-PY-010
// 类别: PY
// 作用: py 符号全引用（全项目 AST 扫描，分类 decl / ref / store / import）——LLM 工具 py-find-ref 的语料执行面
// 依赖: 无
// 引用: Mau.Runtime（IPyHostService / DataBox / JsonArgs / JsonUtil）
// 原理: DataBox.TryResolve<IPyHostService> → Invoke({"name":"pytools","op":"find_ref","args":<工具参数 JSON>})
// 常用: py_cat.mau 认领线——'py.find_ref'[@pkfArgs] > @pkfRes
// ═══════════════════════════════════════════════════
using System;
using Mau.Runtime;

namespace Mau.Bricks
{
    /// <summary>
    /// py 引用查找积木——py-find-ref 工具（对齐 cs-find_ref / ts-find-ref 的语义级引用面）。
    /// </summary>
    public static class PyFindRefBrick
    {
        /// <summary>
        /// 查符号全引用——转调 pytools 常驻服务的 find_ref op。
        /// </summary>
        /// <param name="argsJson">工具参数 JSON（path 必填——文件或目录；symbol 必填）</param>
        /// <param name="result">服务回执 JSON（含 items）或 ERR| 错误文本</param>
        /// <returns>true=调用完成（回执内 total 表达结果规模）</returns>
        public static bool FindRef(string argsJson, out string result)
        {
            result = "";
            string badArgs = JsonArgs.Validate(argsJson, "path symbol", "path symbol", "", "");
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
                result = service.Invoke(JsonUtil.Object(("name", "pytools"), ("op", "find_ref"), ("args", argsJson)));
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
// #MAU_CHECKSUM:SHA256:311BFF1A8BD2CBFD11037C31B73DA6DABC5CE754C1114AEFA1EC1928129745B5
