// ═══════════════════════════════════════════════════
// 积木: werewolf.act
// ID:   BRIK-WEREWOLF-004
// 类别: WEREWOLF
// 作用: 提交一个动作——动作名与参数域由本体 legalActions 给出，本积木不预设动作集（A430）
// 依赖: 无
// 引用: Mau.Contracts（IWerewolfOps）/ Mau.Runtime（DataBox/JsonArgs）
// 原理: DataBox.TryResolve<IWerewolfOps> → Act(catId, action, target, text)
//       🔴 薄壳——合法性由本体裁决（PHASE_DENIED / ALREADY_ACTED / TARGET_INVALID…直通不吞），本积木零业务判断
//       A70 名字制：target 是座位名（本体 A69 起去号），本积木只透传
// 常用: ww_cat.mau 认领线——'werewolf.act'[@args] > @result
// 门禁: 无业务校验——参数键白名单（catId action target text）之外一律拒；动作名 / 参数域 / 文本长度均由本体裁决
//       target 传座位名（不传号）、空 = 不带该字段
// ═══════════════════════════════════════════════════
using System;
using Mau.Contracts;
using Mau.Runtime;

namespace Mau.Bricks
{
    /// <summary>
    /// 狼人杀动作提交积木——ww-act 工具执行面（A409）。
    /// </summary>
    public static class WerewolfActBrick
    {
        /// <summary>
        /// 提交动作。
        /// </summary>
        /// <param name="argsJson">工具参数 JSON（action / target / text；catId 为宿主注入保留键）</param>
        /// <param name="result">受理回执 JSON 或 ERR| 错误文本</param>
        /// <returns>true=执行成功</returns>
        public static bool Act(string argsJson, out string result)
        {
            result = "";
            string allowed = "catId action target text";
            string badArgs = JsonArgs.Validate(argsJson, allowed, "", "", "");
            if (badArgs.Length > 0)
            {
                result = badArgs;
                return false;
            }
            string action = JsonArgs.Get(argsJson, "action");
            string target = JsonArgs.Get(argsJson, "target");
            string text = JsonArgs.Get(argsJson, "text");
            string catId = JsonArgs.Get(argsJson, "catId");
            try
            {
                IWerewolfOps? service;
                DataBox.TryResolve<IWerewolfOps>(out service);
                if (service == null)
                {
                    result = "ERR|WW_NO_SERVICE|宿主未注入 IWerewolfOps";
                    return false;
                }
                string body = service.Act(catId, action, target, text);
                result = body;
                return !body.StartsWith("ERR|", StringComparison.Ordinal);
            }
            catch (Exception ex)
            {
                result = "ERR|WW_BRICK|" + ex.GetType().Name + ": " + ex.Message;
                return false;
            }
        }
    }
}
// #MAU_CHECKSUM:SHA256:0C25F6165857DEB11F90575708DD0818C095482285B5373FB6A1C0DF462CBF71
