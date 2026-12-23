using System;

namespace CH4
{
    /// <summary>
    /// 会话对外依赖集合（A485）——取代 <see cref="ChatSession"/> 的 10 个静态 Provider / Notifier。
    /// 组合根（Program.BootSteps）一次装配、构造注入；字段为 null 表示未接线——消费点保留既有的
    /// 「出声告警、不静默放行 / 不静默拒绝」语义。
    /// </summary>
    internal sealed class ChatSessionServices
    {
        /// <summary>加载包载荷提供者——(catKey, packKey) → 结果 JSON（pack 内置工具用；池定义与猫级挂载解析归 Admin 域）</summary>
        public Func<string, string, string> PackPayloadProvider;

        /// <summary>授权工具名提供者——catKey → 工具名数组（授权面实时查询 cat.cfg 名单；空=回落会话工具快照 + 告警）</summary>
        public Func<string, string[]> AuthorizedToolNamesProvider;

        /// <summary>组回执通知投递——(组名, 派单方猫 key, 关联 seq, 回执正文)；空=告警不静默吞</summary>
        public Action<string, string, string, string> GroupReceiptNotifier;

        /// <summary>轮末总结 LLM 配置提供者——catKey → [endpoint, apikey, model]；空=本轮不出总结</summary>
        public Func<string, string[]> RoundSummaryLlmProvider;

        /// <summary>轮末总结播报提供者——catKey → [启用标志（"1"/"0"）, 音色槽位值]；空=不出声</summary>
        public Func<string, string[]> SummaryAudioProvider;

        /// <summary>会话重建委托——(会话, 初始消息, origin) → 是否已重建；空=告警不执行</summary>
        public Func<ChatSession, string, string, bool> SessionRebuilder;

        /// <summary>timeback 归档目录提供者——catKey → Data/runtime/timeback 目录（空=归档不可用）</summary>
        public Func<string, string> TimebackArchiveDirProvider;

        /// <summary>info 快照提供者——归档文件第二行的现场记录（空=该行不写）</summary>
        public Func<string> TimebackInfoProvider;

        /// <summary>会话元数据落点解析——猫 key → 元数据文件绝对路径（空=不持久化）</summary>
        public Func<string, string> SessionMetaPathProvider;

        /// <summary>显示名解析——猫 key → cat.cfg 现值（空=session.new 不刷新显示名）</summary>
        public Func<string, string> DisplayNameProvider;

        /// <summary>pending 落盘目录——Data/runtime（空=仅内存；A232 待处理消息队列物化）</summary>
        public string PendingStoreDir = "";
    }
}
