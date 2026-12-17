// ═══════════════════════════════════════════════════
// 积木: tools.wwcat
// ID:   BRIK-TOOLS-023
// 类别: TOOLS
// 作用: 返回狼人杀工具组全部工具的 OpenAI 兼容定义 JSON（宿主工具池拼装原料）
// 依赖: 无
// 引用: 无（纯文本常量）
// 原理: GetToolsJson() 返回本组工具定义整包 JSON——改描述只动本文件，mau proj 重建即生效
//       命名铁律：工具定义积木约定名 = tools.<flowName 小写>（ww_cat.mau → WwCat → tools.wwcat）
//       JSON group 取 .mauproj 声明的组名（本组 = WwCat）
// 常用: FL_WwCat.GetToolsJson() 自曝调用面（IFlow 接口）
// 门禁: 参数面禁出现 key / role / server——身份由宿主注入（catId）；指人一律用座位名，不传号
// ═══════════════════════════════════════════════════
namespace Mau.Bricks
{
    /// <summary>
    /// 工具定义积木——狼人杀组工具定义 JSON（A409 骨架 · A70 改名字制）。
    /// 三件：牌面读取 / 身份自省 / 动作提交。
    /// 门禁：猫永远不知道自己是哪个 Key——参数面与回执面均无凭证字段；指人用座位名，不用号。
    /// </summary>
    public static class ToolsWwcatBrick
    {
        /// <summary>
        /// 获取本组工具定义 JSON——{"group":"WwCat","tools":[{name,description,parameters}]}
        /// </summary>
        /// <returns>工具定义 JSON 字符串</returns>
        public static string GetToolsJson()
        {
            return "{\"group\":\"WwCat\",\"tools\":[" +
                "{\"name\":\"ww-state\",\"description\":\"查看当前狼人杀牌面（按你的视角裁剪）——阶段 / 轮次 / 我是谁 / 存活名单 / legalActions（可执行动作枚举与参数域）/ 私有知识；失败报 ERR|WW_NO_SERVICE / WW_UNREACHABLE / WW_EMPTY / WW_BRICK\",\"parameters\":{\"type\":\"object\",\"properties\":{},\"required\":[]}}," +
                "{\"name\":\"ww-whoami\",\"description\":\"查看「我是谁」——局号 / 座位名 / 角色 / 是否存活；失败报 ERR|WW_NO_SERVICE / WW_UNREACHABLE / WW_BRICK\",\"parameters\":{\"type\":\"object\",\"properties\":{},\"required\":[]}}," +
                "{\"name\":\"ww-act\",\"description\":\"提交一个动作（通用提交器）——action 取值与参数域以唤醒消息的可执行项或 ww-state 的 legalActions 为准（本工具不预设动作集）；target 传座位名不传号；被拒回执带错误码（ERR|WW_*）与当前牌面\",\"parameters\":{\"type\":\"object\",\"properties\":{\"action\":{\"type\":\"string\",\"description\":\"动作名——以唤醒消息的可执行项或 legalActions 为准，本工具不预设\"},\"target\":{\"type\":\"string\",\"description\":\"目标座位名——需要指定对象的动作才传；取自 legalActions[].targetNames 或 alivePlayers[].displayName，不传号\"},\"text\":{\"type\":\"string\",\"description\":\"正文——需要文字的动作才传\"}},\"required\":[\"action\"]}}" +
                "]}";
        }
    }
}
// #MAU_CHECKSUM:SHA256:F369C5BFC974876FA9356D865201D116E0771E7E9A4106374EF471058D60A670
