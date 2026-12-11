// ═══════════════════════════════════════════════════
// 积木: py.list
// ID:   BRIK-PY-002
// 类别: PY
// 作用: py 异步任务清单（运行中 + 已完成，含已运行时长与退出码）——LLM 工具 py-list 的语料执行面
// 依赖: 无
// 引用: Mau.Runtime（IPyService / DataBox）
// 原理: DataBox.TryResolve<IPyService> → List(argsJson)（任务表 / 状态与时长留服务侧）
// 常用: py_cat.mau 认领线——'py.list'[@pylArgs] > @pylRes
// ═══════════════════════════════════════════════════
using System;
using Mau.Runtime;

namespace Mau.Bricks
{
    /// <summary>
    /// py 清单积木——py-list 工具（PyCat 工具组 Flow 认领线消费）。
    /// </summary>
    public static class PyListBrick
    {
        /// <summary>
        /// 任务清单——交宿主 IPyService（运行中 + 已完成）。
        /// </summary>
        /// <param name="argsJson">工具参数 JSON（当前无参数）</param>
        /// <param name="result">结果 JSON（running / finished 数组）或 ERR| 错误文本</param>
        /// <returns>true=执行完成</returns>
        public static bool List(string argsJson, out string result)
        {
            result = "";
            // [参数面] 无参工具——空载荷放行；非空则零容忍校验（未知键一律 ERR|BAD_ARGS）
            if (argsJson != null && argsJson.Length > 0)
            {
                string badArgs = JsonArgs.Validate(argsJson, "", "", "", "");
                if (badArgs.Length > 0)
                {
                    result = badArgs;
                    return false;
                }
            }
            try
            {
                IPyService service;
                DataBox.TryResolve<IPyService>(out service);
                if (service == null)
                {
                    result = "ERR|PY_NO_SERVICE|宿主未注入 IPyService";
                    return false;
                }
                result = service.List(argsJson == null ? "" : argsJson);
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
// #MAU_CHECKSUM:SHA256:3F6B636F2689368B5AD885C1FB687D157CD799C283CA403B5D9FEF6E56869FA0
