// ═══════════════════════════════════════════════════
// 积木: tools.dbadmin
// ID:   BRIK-TOOLS-018
// 类别: TOOLS
// 作用: 返回 DbAdmin 工具组全部工具（dbAdmin-* 四件——库级管理面）的定义 JSON（宿主工具池拼装原料）
// 依赖: 无
// 引用: 无（纯文本常量）
// 原理: GetToolsJson() 返回本组工具定义整包 JSON——改描述只动本文件，mau proj 重建即生效
// 常用: FL_DbAdmin.GetToolsJson() 自曝调用面（IFlow 接口）
// ═══════════════════════════════════════════════════
namespace Mau.Bricks
{
    /// <summary>
    /// 工具定义积木——DbAdmin 组工具定义 JSON（OpenAI 兼容拼装原料）
    /// </summary>
    public static class ToolsDbadminBrick
    {
        /// <summary>
        /// 获取本组工具定义 JSON——{"group":"DbAdmin","tools":[{name,description,parameters}]}
        /// </summary>
        /// <returns>工具定义 JSON 字符串</returns>
        public static string GetToolsJson()
        {
            return "{\"group\":\"DbAdmin\",\"tools\":[" +
                "{\"name\":\"dbAdmin-libs\",\"description\":\"库级明细——列出注册表登记的库（活跃条目 / 墓碑 / 坏行 / 字节数），按猫 dbLibs 授权过滤（未授权库不出现，摘要行自证全集）；只读；服务未注入报 ERR|DB_NO_SERVICE\",\"parameters\":{\"type\":\"object\",\"properties\":{}}}," +
                "{\"name\":\"dbAdmin-stats\",\"description\":\"库统计——单库的活跃条目 / 墓碑 / 坏行 / 字节数；库未登记报 ERR|DB_LIB_NOT_FOUND，库未授权报 ERR|DB_LIB_DENIED，缺参报 ERR|BAD_ARGS\",\"parameters\":{\"type\":\"object\",\"properties\":{\"lib\":{\"type\":\"string\",\"description\":\"库名\"}},\"required\":[\"lib\"]}}," +
                "{\"name\":\"dbAdmin-update\",\"description\":\"按 ID 改条目——body 与 title 至少给一项（未给的一项不改；title 传空串 = 清空标题）；追加 v+1 新版本行；未命中报 ERR|DB_ENTRY_NOT_FOUND，超长报 ERR|DB_BODY_TOO_LONG / DB_TITLE_TOO_LONG，库未授权报 ERR|DB_LIB_DENIED\",\"parameters\":{\"type\":\"object\",\"properties\":{\"lib\":{\"type\":\"string\",\"description\":\"库名\"},\"id\":{\"type\":\"integer\",\"description\":\"条目 ID（正整数）\"},\"body\":{\"type\":\"string\",\"description\":\"新正文（≤50000 字符；不传 = 不改）\"},\"title\":{\"type\":\"string\",\"description\":\"新标题（≤50 字符；不传 = 不改；空串 = 清空）\"}},\"required\":[\"lib\",\"id\"]}}," +
                "{\"name\":\"dbAdmin-delete\",\"description\":\"按 ID 删除条目——追加墓碑行（物理行保留可审计；ID 不复用）；未命中报 ERR|DB_ENTRY_NOT_FOUND，库未授权报 ERR|DB_LIB_DENIED，缺参报 ERR|BAD_ARGS\",\"parameters\":{\"type\":\"object\",\"properties\":{\"lib\":{\"type\":\"string\",\"description\":\"库名\"},\"id\":{\"type\":\"integer\",\"description\":\"条目 ID（正整数）\"}},\"required\":[\"lib\",\"id\"]}}," +
                "{\"name\":\"dbAdmin-reindex\",\"description\":\"向量表重建——按活跃条目逐条嵌入并写 derived/vectors.bin（库旁派生件）；模型缺失报 ERR|MODEL_NOT_FOUND，库未授权报 ERR|DB_LIB_DENIED，缺参报 ERR|BAD_ARGS\",\"parameters\":{\"type\":\"object\",\"properties\":{\"lib\":{\"type\":\"string\",\"description\":\"库名\"}},\"required\":[\"lib\"]}}" +
                "]}";
        }
    }
}
// #MAU_CHECKSUM:SHA256:BE5E732BAD6CA6EBE37703DCAE8C33F1C1F91B32B2BF3DC017AF3D8B670D4AAB
