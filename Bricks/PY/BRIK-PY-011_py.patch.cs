// ═══════════════════════════════════════════════════
// 积木: py.patch
// ID:   BRIK-PY-011
// 类别: PY
// 作用: py 符号级整段替换（libcst，保注释与格式；另支持 old/new 字面唯一替换）——LLM 工具 py-patch 的语料执行面
// 依赖: 无
// 引用: Mau.Runtime（IPyHostService / DataBox / JsonArgs / JsonUtil）
// 原理: DataBox.TryResolve<IPyHostService> → Invoke({"name":"pytools","op":"patch","args":<工具参数 JSON>})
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
            try
            {
                IPyHostService service;
                DataBox.TryResolve<IPyHostService>(out service);
                if (service == null)
                {
                    result = "ERR|PY_SERVICE_NOT_INJECTED|宿主未注入 IPyHostService";
                    return false;
                }
                result = service.Invoke(JsonUtil.Object(("name", "pytools"), ("op", "patch"), ("args", argsJson)));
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
// #MAU_CHECKSUM:SHA256:319000B83D44A3D1327A8DC91B8A8ADC419F3C53BE9767B5BE4382B04BF6E73F
