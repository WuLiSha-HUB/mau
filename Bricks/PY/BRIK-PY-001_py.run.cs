// ═══════════════════════════════════════════════════
// 积木: py.run
// ID:   BRIK-PY-001
// 类别: PY
// 作用: 同步执行 py 脚本（起-跑-退一次返回 exit/stdout/stderr）——LLM 工具 py-run 的语料执行面
// 依赖: 无
// 引用: Mau.Runtime（IPyService / DataBox）
// 原理: DataBox.TryResolve<IPyService> → Run(argsJson)（受控根校验 / 解释器解析 / 超时与采集留服务侧；阻塞至完成）
// 常用: py_cat.mau 认领线——'py.run'[@pyrArgs] > @pyrRes
// ═══════════════════════════════════════════════════
using System;
using Mau.Runtime;

namespace Mau.Bricks
{
    /// <summary>
    /// py 执行积木——py-run 工具（PyCat 工具组 Flow 认领线消费；同步阻塞面）。
    /// </summary>
    public static class PyRunBrick
    {
        /// <summary>
        /// 同步执行 py 脚本——交宿主 IPyService（脚本路径校验 / 解释器解析 / 超时与采集均留服务侧；阻塞至进程退出或超时）。
        /// </summary>
        /// <param name="argsJson">工具参数 JSON（script 必填；args 可选——命令行参数；cwd 可选——默认脚本所在目录；timeout_ms 可选——默认 30000，上限 120000）</param>
        /// <param name="result">结果 JSON（exit / timeout / stdout / stderr / 行数 / 耗时）或 ERR| 错误文本</param>
        /// <returns>true=执行完成（结果含 ERR| 文本时亦为完成——失败原因随回执返回）</returns>
        public static bool Run(string argsJson, out string result)
        {
            result = "";
            // [参数面] 声明面口径零容忍——未知 / 缺值一律 ERR|BAD_ARGS（catId 保留键放行）
            string badArgs = JsonArgs.Validate(argsJson, "script args cwd timeout_ms", "script", "", "");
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
                result = service.Run(argsJson);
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
// #MAU_CHECKSUM:SHA256:D494B931AA4CE649DEBF3AFF31ADA75A26478C6BA1F2CBAFD88E13ACCD4ABF2C
