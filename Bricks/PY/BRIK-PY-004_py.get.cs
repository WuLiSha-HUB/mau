// ═══════════════════════════════════════════════════
// 积木: py.get
// ID:   BRIK-PY-004
// 类别: PY
// 作用: 拉取 py 异步任务回执（运行中给状态；已完成给全量 stdout/stderr/exit 并出表）——LLM 工具 py-get 的语料执行面
// 依赖: 无
// 引用: Mau.Runtime（IPyService / DataBox）
// 原理: DataBox.TryResolve<IPyService> → Get(argsJson)（任务表与一次性出表留服务侧）
// 常用: py_cat.mau 认领线——'py.get'[@pygArgs] > @pygRes
// ═══════════════════════════════════════════════════
using System;
using Mau.Runtime;

namespace Mau.Bricks
{
    /// <summary>
    /// py 回执拉取积木——py-get 工具（PyCat 工具组 Flow 认领线消费）。
    /// </summary>
    public static class PyGetBrick
    {
        /// <summary>
        /// 拉取任务回执——交宿主 IPyService（运行中返回状态；已完成返回全量结果并出表）。
        /// </summary>
        /// <param name="argsJson">工具参数 JSON（id 必填——任务号）</param>
        /// <param name="result">结果 JSON 或 ERR| 错误文本</param>
        /// <returns>true=执行完成</returns>
        public static bool Get(string argsJson, out string result)
        {
            result = "";
            // [参数面] 声明面口径零容忍——未知 / 缺值一律 ERR|BAD_ARGS（catId 保留键放行）
            string badArgs = JsonArgs.Validate(argsJson, "id", "id", "", "");
            if (badArgs.Length > 0)
            {
                result = badArgs;
                return false;
            }
            if (argsJson == null || argsJson.Length == 0)
            {
                result = "ERR|PY_BAD_ARGS|缺少参数 id";
                return false;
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
                result = service.Get(argsJson);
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
// #MAU_CHECKSUM:SHA256:C6884AC71D91D09A7E4CE5459ED2C0D15F6E806AEF4D2F6A25FF6933EBF8F25C
