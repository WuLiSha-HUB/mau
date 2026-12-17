// ═══════════════════════════════════════════════════
// 积木: tools.qqbotcat
// ID:   BRIK-TOOLS-022
// 类别: TOOLS
// 作用: 返回 QQBot 工具组全部工具的 OpenAI 兼容定义 JSON（宿主工具池拼装原料）
// 依赖: 无
// 引用: 无（纯文本常量）
// 原理: GetToolsJson() 返回本组工具定义整包 JSON——改描述只动本文件，mau proj 重建即生效
//       命名铁律：工具定义积木约定名 = tools.<flowName 小写>（qqbot_cat.mau → QqBotCat → tools.qqbotcat）
//       JSON group 取 .mauproj 声明的组名（本组 = QqBotCat）
// 常用: FL_QqBotCat.GetToolsJson() 自曝调用面（IFlow 接口）
// ═══════════════════════════════════════════════════
namespace Mau.Bricks
{
    /// <summary>
    /// 工具定义积木——QQBot 组工具定义 JSON（A380）。
    /// 四件：发言（主动出口）/ 通道自述 / 机器人详情 / 群目录维护。
    /// 出口铁律：工具发言一律主动消息（无 msg_id）；群内命令回复走被动通道，两条路径不混用。
    /// </summary>
    public static class ToolsQqbotcatBrick
    {
        /// <summary>
        /// 获取本组工具定义 JSON——{"group":"QqBotCat","tools":[{name,description,parameters}]}
        /// </summary>
        /// <returns>工具定义 JSON 字符串</returns>
        public static string GetToolsJson()
        {
            return "{\"group\":\"QqBotCat\",\"tools\":[" +
                "{\"name\":\"qqbot-send\",\"description\":\"向 QQ 群发一条主动消息（Markdown）——group 用别名 / 群名 / OpenID / 唯一前缀寻址（省略=目录内唯一群），bot 必填（qqbot-info 的「绑定」行）；回执回报实际投递目标与成败；受平台频控（20 条/分钟/群、1000 条/群/天）；需猫已绑定该机器人 + qqbotCanSend + 群在白名单内；失败报 ERR|QQBOT_NOT_BOUND / QQBOT_BOT_DENIED / QQBOT_SEND_DENIED / QQBOT_GROUP_DENIED / QQBOT_NO_SERVICE\",\"parameters\":{\"type\":\"object\",\"properties\":{\"text\":{\"type\":\"string\",\"description\":\"正文（支持 Markdown）\"},\"group\":{\"type\":\"string\",\"description\":\"目标群：别名 / 群名 / OpenID / 唯一前缀；省略=目录内唯一群\"},\"bot\":{\"type\":\"string\",\"description\":\"机器人配置 ID——必填，取自 qqbot-info 回执的「绑定」行；本工具不回落池内默认机器人\"}},\"required\":[\"text\",\"bot\"]}}," +
                "{\"name\":\"qqbot-info\",\"description\":\"本通道自述——本猫绑定机器人的连接状态 / 接入环境（sandbox 或 production）/ 可收信的群清单摘要；未绑定时如实说明；失败报 ERR|QQBOT_NO_SERVICE\",\"parameters\":{\"type\":\"object\",\"properties\":{},\"required\":[]}}," +
                "{\"name\":\"qqbot-botinfo\",\"description\":\"单个机器人详情——逐个群列出别名 / 群名 / 角色 / 收信范围 / 是否允许主动发言 / 最近活跃时间 + 该机器人的发言白名单；refresh=true 调官方接口刷新权限与群名（不可用时降级本地观测并在回执明示）；失败报 ERR|QQBOT_NO_SERVICE\",\"parameters\":{\"type\":\"object\",\"properties\":{\"bot\":{\"type\":\"string\",\"description\":\"机器人配置 ID（省略=默认机器人）\"},\"refresh\":{\"type\":\"boolean\",\"description\":\"是否调官方接口刷新权限与群名（默认 false）\"}},\"required\":[]}}," +
                "{\"name\":\"qqbot-groups\",\"description\":\"维护某机器人的群目录（收到群消息自动入目录）——action：list 列群 / alias 设别名（alias 留空=清除，同机器人内唯一）/ add 登记群（group=群 OpenID）/ refresh 调官方接口刷新群名与权限（失败的群标「未确认」）/ remove 移出目录（只清本地）；失败报 ERR|QQBOT_NO_SERVICE\",\"parameters\":{\"type\":\"object\",\"properties\":{\"action\":{\"type\":\"string\",\"description\":\"list（列群，默认）/ alias（设别名）/ add（登记群）/ refresh（刷官方权限）/ remove（移除条目）\"},\"group\":{\"type\":\"string\",\"description\":\"目标群：别名 / 群名 / OpenID / 唯一前缀（action=add 时填群 OpenID）\"},\"alias\":{\"type\":\"string\",\"description\":\"新别名（action=alias 时使用；空=清除别名）\"},\"bot\":{\"type\":\"string\",\"description\":\"机器人配置 ID（省略=池内默认机器人）\"}},\"required\":[]}}" +
                "]}";
        }
    }
}
// #MAU_CHECKSUM:SHA256:9FF0382D0E1415853766C1A0CA9817271BFD0FFB094C10BFB39295B539E5A32C
