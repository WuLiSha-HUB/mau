// ═══════════════════════════════════════════════════
// 积木: tools.groupcat
// ID:   BRIK-TOOLS-020
// 类别: TOOLS
// 作用: 返回 GroupCat 工具组全部工具的 OpenAI 兼容定义 JSON（宿主工具池拼装原料）
// 依赖: 无
// 引用: 无（纯文本常量）
// 原理: GetToolsJson() 返回本组工具定义整包 JSON——改描述只动本文件，mau proj 重建即生效
//       命名铁律：工具定义积木约定名 = tools.<flowName 小写>（group_cat.mau → GroupCat → tools.groupcat）
//       工具名铁律：分隔符用连字符（group-info），点号只用于积木名（group.info）
// 常用: FL_GroupCat.GetToolsJson() 自曝调用面（IFlow 接口）
// ═══════════════════════════════════════════════════
namespace Mau.Bricks
{
    /// <summary>
    /// 工具定义积木——GroupCat 组工具定义 JSON（OpenAI 兼容拼装原料）。
    /// 九件：group-info（组信息）/ group-inbox（拉消息）/ group-post（发讨论）/ group-delegate（派活并唤醒）/ group-newsession（重建会话）
    /// + group-catinfo（单猫运行态统计）/ group-catcfg-get（每猫配置读）/ group-catcfg-set（每猫配置写）
    /// + group-clear（清空组消息，仅组管理员；旧流归档 .bak 可恢复，与面板清空按钮同一实现）。
    /// 权限（2026-11-09 莎定；2026-11-12 A337 改）：读面（info / inbox / post / catinfo / catcfg-get）须组成员，可查组内任一成员；
    /// 派活（delegate）自 A337 起降为组成员可用——对齐 group-info，让组员能自行发起协作；管理动作（newsession / catcfg-set）仍须组管理员。
    /// catcfg-set 另拒「目标 = 调用者自己」（改自己请由人操作）。
    /// 受限工具名单（硬编码，非配置）：group-catcfg-set / group-newsession 不可经任何工具写入 toolNames——
    /// 公共层拦（ValidateToolNames），只拦「新增」，现值已持有的保留（否则无关字段保存会静默夺权）。
    /// 单向数据流（2026-11-05 莎定）：group-newsession 只能作用于调用者自己或非管理成员——管理员不得重建另一名管理员；catcfg 写面不设此约束（莎 2026-11-09：管理员之间亦有差距，权利后续继续分层）。
    /// 命名（2026-11-05 莎裁 β）：旧 group-say / group-send 按实现动作命名，与使用者的意图直觉错配——
    /// say 的 to 参数是纯展示标记却被读成投递地址（两次误用由此而来）；改为 post（只写组流，无 to）/ delegate（派活 = 写组 + 唤醒）。
    /// </summary>
    public static class ToolsGroupcatBrick
    {
        /// <summary>
        /// 获取本组工具定义 JSON——{"group":"GroupCat","tools":[{name,description,parameters}]}
        /// </summary>
        /// <returns>工具定义 JSON 字符串</returns>
        public static string GetToolsJson()
        {
            return "{\"group\":\"GroupCat\",\"tools\":[" +
                "{\"name\":\"group-info\",\"description\":\"查看本组信息：组名 / 项目 / 启用态 / 消息统计 / 成员名单（每行「显示名（key）· 角色 · 工作状态」——派单目标可直接用显示名或 key）。调用者须为本组成员。返回结构化回执（首行元数据头 + 摘要行 + 逐成员行）。\",\"parameters\":{\"type\":\"object\",\"properties\":{\"group\":{\"type\":\"string\",\"description\":\"组名\"}},\"required\":[\"group\"]}}," +
                "{\"name\":\"group-inbox\",\"description\":\"拉取本组消息流：按 seq 升序返回 after 之后的消息（含发送方 / @ 目标 / 类型 / 正文 / 时刻）。用于批阅回执或回看派单。调用者须为本组成员。返回结构化回执（首行元数据头 + 摘要行 + 逐消息行）。\",\"parameters\":{\"type\":\"object\",\"properties\":{\"group\":{\"type\":\"string\",\"description\":\"组名\"},\"after\":{\"type\":\"integer\",\"description\":\"起始序号（不含；缺省=从头）\"},\"limit\":{\"type\":\"integer\",\"description\":\"最多条数（缺省 100，上限 500）\"}},\"required\":[\"group\"]}}," +
                "{\"name\":\"group-post\",\"description\":\"在组内发一条讨论消息（note）——只写消息流，不投递、不唤醒任何猫；要让某只猫动手请用 group-delegate。无 @ 目标参数（2026-11-05 已删——旧 to 仅前端展示标记，易被误读为投递地址）。调用者须为本组成员。返回结构化回执（首行元数据头 + 摘要行）。\",\"parameters\":{\"type\":\"object\",\"properties\":{\"group\":{\"type\":\"string\",\"description\":\"组名\"},\"text\":{\"type\":\"string\",\"description\":\"消息正文\"}},\"required\":[\"group\",\"text\"]}}," +
                "{\"name\":\"group-delegate\",\"description\":\"派单：把一件具体的事交给指定组员——写组消息（type=delegation）并唤醒目标猫（Idle 起轮 / 忙时排队）。目标猫轮末把最终回复作为回执写回本组；notify=true 时宿主另把该回执投递回你的会话（重启窗口内未受理的投递转入待重投队列，重启后补投）。调用者须为本组成员（A337 起组员可用——对齐 group-info）。目标猫须在组内，否则报错。只想留信息、不叫人干活请用 group-post。返回结构化回执（首行元数据头 + 摘要行）。\",\"parameters\":{\"type\":\"object\",\"properties\":{\"group\":{\"type\":\"string\",\"description\":\"组名\"},\"to\":{\"type\":\"string\",\"description\":\"目标猫 key 或显示名（组内成员——会被唤醒；显示名按组内唯一匹配，重名将被拒并列出候选）\"},\"text\":{\"type\":\"string\",\"description\":\"任务正文（派单包：任务 / 交付判据 / 相关文件位置 / 上一节点产物）\"},\"refs\":{\"type\":\"string\",\"description\":\"关联锚（单号 / 轮次，可空）\"},\"notify\":{\"type\":\"boolean\",\"description\":\"是否把目标回执投递回本会话（缺省 false；仅在你需要被唤醒核对结果时置 true）\"}},\"required\":[\"group\",\"to\",\"text\"]}}," +
                "{\"name\":\"group-newsession\",\"description\":\"重建成员的会话（清空前文 + 按该猫 persona/注入清单/工具面重注入，旧会话自动留档）。对他人：目标须空闲，忙则拒绝（不排队）；对自己：挂起到本轮收尾后执行。🔴单向数据流：管理员只能重建自己或非管理成员，不得重建另一名管理员（ERR|GROUP_TARGET_IS_ADMIN）。🔴重建即销毁：发起前须确认目标已收工且无剩余价值（未落盘成果=0 · 收工已执行 · 前文不承担承接），对自己的重建另须用户显式指令；工具面快照过期不构成理由。可选 firstMessage：重建后立即注入为该会话首条用户消息（带派单锚，执行完自动回执进组）；不填则只重建、回到空闲。会在组内留一条 note 留痕。调用者须为组管理员；目标须为组内成员且运行中。reason 必填——新会话唯一的上下文说明。返回结构化回执（首行元数据头 + 摘要行；mode=queued 表示挂起到轮末）。\",\"parameters\":{\"type\":\"object\",\"properties\":{\"group\":{\"type\":\"string\",\"description\":\"组名\"},\"to\":{\"type\":\"string\",\"description\":\"目标猫 key 或显示名（组内成员；可为自己；显示名重名将被拒并列出候选）\"},\"reason\":{\"type\":\"string\",\"description\":\"重建原因（必填；写入新会话注入报告与组留痕）\"},\"firstMessage\":{\"type\":\"string\",\"description\":\"重建后注入的首条用户消息（可选；空 = 只重建）\"}},\"required\":[\"group\",\"to\",\"reason\"]}}," +
                "{\"name\":\"group-catinfo\",\"description\":\"单猫运行态统计（组成员可读任一成员）——运行面（运行态 / 端口）+ 会话观测字段（runState / 前文长度 / 轮次 / 最近活跃），与 cat.info 单条同源，不另造投影。调用者须为本组成员，目标须为组内成员。返回结构化回执（首行元数据头 + 摘要行 + 正文条目 JSON）。\",\"parameters\":{\"type\":\"object\",\"properties\":{\"group\":{\"type\":\"string\",\"description\":\"组名\"},\"cat\":{\"type\":\"string\",\"description\":\"目标猫 key 或显示名（组内成员；显示名重名将被拒并列出候选）\"}},\"required\":[\"group\",\"cat\"]}}," +
                "{\"name\":\"group-catcfg-get\",\"description\":\"读取组内成员的每猫配置（cat.cfg 全量字段）：displayName / type / apiConfigId / persona / toolNames / injectList / packs / enabledRoots / dbLibs / userInjectIdleOnly / autoRetryOnError / appearanceId / reasoningEffort / themeColor / qqbotId / qqbotEnable / qqbotGroups / qqbotCanSend / insertList / initRequest / initRequestText（21 字段，字段集与 cat.cfg.set 同源）。调用者须为本组成员，目标须为组内成员。返回结构化回执（首行元数据头 + 摘要行 + 字段行）。\",\"parameters\":{\"type\":\"object\",\"properties\":{\"group\":{\"type\":\"string\",\"description\":\"组名\"},\"cat\":{\"type\":\"string\",\"description\":\"目标猫 key 或显示名（组内成员；显示名重名将被拒并列出候选）\"}},\"required\":[\"group\",\"cat\"]}}," +
                "{\"name\":\"group-catcfg-set\",\"description\":\"写入组内成员的每猫配置——字段级合并写（读现值→改单字段→全量写回，未提交字段保留），21 字段全开（等价默认会话权利，仅对组内成员生效）；apiConfigId 立即生效，persona / toolNames / injectList / insertList / initRequest / initRequestText / packs / enabledRoots / dbLibs 等前文项新会话生效。🔴 仅组管理员可调，且目标不能是自己（改自己请由人操作，ERR|GROUP_TARGET_SELF）。🔴 受限工具名单硬编码：toolNames 中填入 group-catcfg-set / group-newsession 会被剔除并在回执末尾告警（不可经工具赋予）。返回落盘实况。\",\"parameters\":{\"type\":\"object\",\"properties\":{\"group\":{\"type\":\"string\",\"description\":\"组名\"},\"cat\":{\"type\":\"string\",\"description\":\"目标猫 key 或显示名（组内成员；不含自己；显示名重名将被拒并列出候选）\"},\"field\":{\"type\":\"string\",\"description\":\"字段名（displayName/type/apiConfigId/persona/toolNames/injectList/packs/enabledRoots/dbLibs/userInjectIdleOnly/autoRetryOnError/appearanceId/reasoningEffort/themeColor/qqbotId/qqbotEnable/qqbotGroups/qqbotCanSend/insertList/initRequest/initRequestText）\"},\"value\":{\"type\":\"string\",\"description\":\"新值；数组类字段用逗号分隔（空串=清空该字段）\"}},\"required\":[\"group\",\"cat\",\"field\",\"value\"]}}," +
                "{\"name\":\"group-clear\",\"description\":\"清空本组消息流（group-clear）——旧流原地归档为 messages.<时间戳>.jsonl.bak 后重建空流（归档留在同组目录，可恢复；同名避让不覆盖旧归档），统计与订阅游标归零、新流从 #1 起。与面板清空按钮同一实现（GroupStore.ClearMessages）。🔴 破坏性写面：仅组管理员可调（group.json adminKeys）；执行前先确认组内没有未消费的消息（回执未批阅 / 待接管任务）。调用者须为本组成员且为组管理员。返回结构化回执（首行元数据头 + 摘要行 + 归档文件名）。\",\"parameters\":{\"type\":\"object\",\"properties\":{\"group\":{\"type\":\"string\",\"description\":\"组名\"}},\"required\":[\"group\"]}}" +
                "]}";
        }
    }
}
// #MAU_CHECKSUM:SHA256:DD0CD317EF847F8ECE0169CF023E9E7AC715FD28872142458EAC58D6B56F82DB
