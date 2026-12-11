// ═══════════════════════════════════════════════════
// 积木: py.symbols
// ID:   BRIK-PY-008
// 类别: PY
// 作用: py 符号清单（模块 / 类 / 函数 / 方法 / 常量 + 签名 + 行号）——LLM 工具 py-symbols 的语料执行面
// 依赖: 无
// 引用: Mau.Runtime（IPyHostService / DataBox / JsonArgs / JsonUtil）
// 原理: DataBox.TryResolve<IPyHostService> → Invoke({"name":"pytools","op":"list","args":<工具参数 JSON>})——服务侧 op 名沿用 list（工具名 py-symbols 避开 py-list 异步任务面）
// 常用: py_cat.mau 认领线——'py.symbols'[@pksArgs] > @pksRes
// ═══════════════════════════════════════════════════
using System;
using Mau.Runtime;

namespace Mau.Bricks
{
    /// <summary>
    /// py 符号清单积木——py-symbols 工具（对齐 cs-list / ts-list 的语义级结构面）。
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
            try
            {
                IPyHostService service;
                DataBox.TryResolve<IPyHostService>(out service);
                if (service == null)
                {
                    result = "ERR|PY_SERVICE_NOT_INJECTED|宿主未注入 IPyHostService";
                    return false;
                }
                result = service.Invoke(JsonUtil.Object(("name", "pytools"), ("op", "list"), ("args", argsJson)));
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
// #MAU_CHECKSUM:SHA256:972E75E1F5F8C383127B5127BCB45DD9DB7C96721DEE848C9517B29931BAA120
