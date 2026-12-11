// ═══════════════════════════════════════════════════
// 积木: py.run_async
// ID:   BRIK-PY-005
// 类别: PY
// 作用: 异步投递 py 脚本（立即返回任务号，后台起-跑-退）——LLM 工具 py-run-async 的语料执行面
// 依赖: 无
// 引用: Mau.Runtime（IPyService / DataBox）
// 原理: DataBox.TryResolve<IPyService> → RunAsync(argsJson)（进程句柄归服务层；采集在后台线程）
// 常用: py_cat.mau 认领线——'py.run_async'[@pyraArgs] > @pyraRes
// ═══════════════════════════════════════════════════
using System;
using Mau.Runtime;

namespace Mau.Bricks
{
    /// <summary>
    /// py 异步投递积木——py-run-async 工具（PyCat 工具组 Flow 认领线消费）。
    /// </summary>
    public static class PyRunAsyncBrick
    {
        /// <summary>
        /// 异步投递 py 脚本——交宿主 IPyService.RunAsync（立即返回任务号；超时固定 120s，采集在后台线程）。
        /// </summary>
        /// <param name="argsJson">工具参数 JSON（script 必填；args 可选——命令行参数；cwd 可选——默认脚本所在目录）</param>
        /// <param name="result">任务 JSON（id / pid / state=running）或 ERR| 错误文本</param>
        /// <returns>true=投递完成（结果含 ERR| 文本时亦为完成——失败原因随回执返回）</returns>
        public static bool RunAsync(string argsJson, out string result)
        {
            result = "";
            // [参数面] 声明面口径零容忍——未知 / 缺值一律 ERR|BAD_ARGS（catId 保留键放行；异步面不提供 timeout_ms）
            string badArgs = JsonArgs.Validate(argsJson, "script args cwd", "script", "", "");
            if (badArgs.Length > 0)
            {
                result = badArgs;
                return false;
            }
            if (argsJson == null || argsJson.Length == 0)
            {
                result = "ERR|PY_BAD_ARGS|缺少参数 script";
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
                result = service.RunAsync(argsJson);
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
// #MAU_CHECKSUM:SHA256:976CB44C6621FC53E5221FC719D5AFD60028337DE72B389BEA44ECFDD07484D9
