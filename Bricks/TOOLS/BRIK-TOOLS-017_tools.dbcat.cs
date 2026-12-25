// ═══════════════════════════════════════════════════
// 积木: tools.dbcat
// ID:   BRIK-TOOLS-017
// 类别: TOOLS
// 作用: 返回 DbCat 工具组全部工具（db-* 三件——Smriti 条目库）的 OpenAI 兼容定义 JSON（宿主工具池拼装原料）
// 依赖: 无
// 引用: 无（纯文本常量）
// 原理: GetToolsJson() 返回本组工具定义整包 JSON——改描述只动本文件，mau proj 重建即生效
// 常用: FL_DbCat.GetToolsJson() 自曝调用面（IFlow 接口）
// ═══════════════════════════════════════════════════
namespace Mau.Bricks
{
    /// <summary>
    /// 工具定义积木——DbCat 组工具定义 JSON（OpenAI 兼容拼装原料）
    /// </summary>
    public static class ToolsDbcatBrick
    {
        /// <summary>
        /// 获取本组工具定义 JSON——{"group":"DbCat","tools":[{name,description,parameters}]}
        /// </summary>
        /// <returns>工具定义 JSON 字符串</returns>
        public static string GetToolsJson()
        {
            return "{\"group\":\"DbCat\",\"tools\":[" +
                "{\"name\":\"db-put\",\"description\":\"条目库新增——追加一条条目并分配库内自增 ID；title 可选（≤50 字符，可重名可空），body 必填（≤50000 字符）；超长报 ERR|DB_BODY_TOO_LONG / DB_TITLE_TOO_LONG，库未授权报 ERR|DB_LIB_DENIED（库须先由控制台新建，工具面不建库）；缺参报 ERR|BAD_ARGS\",\"parameters\":{\"type\":\"object\",\"properties\":{\"lib\":{\"type\":\"string\",\"description\":\"库名（小写字母 / 数字 / 短横线，2–32 位）\"},\"title\":{\"type\":\"string\",\"description\":\"标题（可选；≤50 字符，可重名可空）\"},\"body\":{\"type\":\"string\",\"description\":\"正文（≤50000 字符）\"}},\"required\":[\"lib\",\"body\"]}}," +
                "{\"name\":\"db-search\",\"description\":\"条目库检索——关键词组按空白拆词，逐词对标题与正文做子串匹配（忽略大小写），按相关度排序（正文命中 +1 / 标题命中 +2）；返回 ID / 标题 / 更新时间 / 分数列表（不含正文）；空关键词 = 全库列表；响应给 total / matched / shown 三数；order=score（默认）|updated|id；limit 1–200 默认 10；库未授权报 ERR|DB_LIB_DENIED，缺参报 ERR|BAD_ARGS\",\"parameters\":{\"type\":\"object\",\"properties\":{\"lib\":{\"type\":\"string\",\"description\":\"库名\"},\"keyword\":{\"type\":\"string\",\"description\":\"关键词组（可空——空 = 全库列表；按空白拆词）\"},\"limit\":{\"type\":\"integer\",\"description\":\"返回条数（1–200，默认 10）\"},\"offset\":{\"type\":\"integer\",\"description\":\"起始偏移（0 起）\"},\"order\":{\"type\":\"string\",\"description\":\"排序（score 默认 | updated | id）\"}},\"required\":[\"lib\"]}}," +
                "{\"name\":\"db-get\",\"description\":\"条目库读取——按条目 ID 取单条全文（含标题 / 正文 / 版本 / 时间）；未命中报 ERR|DB_ENTRY_NOT_FOUND（已删除条目同样视为不存在），库未授权报 ERR|DB_LIB_DENIED，缺参报 ERR|BAD_ARGS\",\"parameters\":{\"type\":\"object\",\"properties\":{\"lib\":{\"type\":\"string\",\"description\":\"库名\"},\"id\":{\"type\":\"integer\",\"description\":\"条目 ID（正整数）\"}},\"required\":[\"lib\",\"id\"]}}" +
                "]}";
        }
    }
}
// #MAU_CHECKSUM:SHA256:2283D32BFC3DA0592CE523463D5782BF2616AC613662B9C74C7266EF98094099
