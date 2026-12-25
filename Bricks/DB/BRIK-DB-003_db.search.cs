// ═══════════════════════════════════════════════════
// 积木: db.search
// ID:   BRIK-DB-003
// 类别: DB
// 作用: 条目库检索——关键词组按空白拆词，逐词对标题与正文子串匹配并打分（LLM 工具 db-search 语料执行面）
// 依赖: 无
// 引用: Mau.Runtime（DbService/DataBox）
// 原理: DataBox.TryResolve<DbService> → Search(lib, keyword, limit, offset, order)
// 常用: db_cat.mau 认领线——'db.search'[@args] > @result
// ═══════════════════════════════════════════════════
using System;
using Mau.Runtime;

namespace Mau.Bricks
{
    /// <summary>
    /// 条目库积木——db-search 检索条目（LLM 工具执行面：参数整包 argsJson）
    /// </summary>
    public static class DbSearchBrick
    {
        /// <summary>
        /// 检索条目——关键词组部分命中 + 相关度排序；返回 id / title / updatedAt / score（不含正文）。
        /// </summary>
        /// <param name="argsJson">工具参数 JSON（lib/keyword/limit/offset/order）</param>
        /// <param name="result">回执文本或 ERR| 错误文本</param>
        /// <returns>true=执行成功</returns>
        public static bool Search(string argsJson, out string result)
        {
            result = "";
            // [参数面] 声明面口径零容忍——未知 / 缺值一律 ERR|BAD_ARGS（catId 保留键放行）
            string badArgs = JsonArgs.Validate(argsJson, "lib keyword limit offset order", "lib", "", "");
            if (badArgs.Length > 0)
            {
                result = badArgs;
                return false;
            }
            string lib = JsonArgs.Get(argsJson, "lib");
            string keyword = JsonArgs.Get(argsJson, "keyword");
            string limitText = JsonArgs.Get(argsJson, "limit");
            string offsetText = JsonArgs.Get(argsJson, "offset");
            string order = JsonArgs.Get(argsJson, "order");
            if (lib == "§PARSE_FAIL§" || keyword == "§PARSE_FAIL§" || limitText == "§PARSE_FAIL§" || offsetText == "§PARSE_FAIL§" || order == "§PARSE_FAIL§")
            {
                result = "ERR|BAD_ARGS|工具参数 JSON 解析失败";
                return false;
            }
            int limit = 0;
            if (limitText.Length > 0)
            {
                if (!int.TryParse(limitText, out limit))
                {
                    result = "ERR|BAD_ARGS|limit 非整数: " + limitText;
                    return false;
                }
                // [参数面] 越界即拒——非法值与「未传」必须可分（缺省只在 limitText 为空时生效）
                if (limit < 1 || limit > 200)
                {
                    result = "ERR|BAD_ARGS|limit 越界（1–200）: " + limitText;
                    return false;
                }
            }
            int offset = 0;
            if (offsetText.Length > 0)
            {
                if (!int.TryParse(offsetText, out offset))
                {
                    result = "ERR|BAD_ARGS|offset 非整数: " + offsetText;
                    return false;
                }
                if (offset < 0)
                {
                    result = "ERR|BAD_ARGS|offset 不能为负: " + offsetText;
                    return false;
                }
            }
            try
            {
                DbService? db = null;
                DataBox.TryResolve<DbService>(out db);
                if (db == null)
                {
                    result = "ERR|DB_NO_SERVICE|宿主未注入 DbService";
                    return false;
                }
                DbResult call = db.Search(lib, keyword, limit, offset, order, JsonArgs.Get(argsJson, "catId"));
                result = call.ToToolText("db-search", lib);
                return call.Ok;
            }
            catch (Exception ex)
            {
                result = "ERR|" + ex.GetType().Name + "|" + ex.Message;
                return false;
            }
        }
    }
}
// #MAU_CHECKSUM:SHA256:6C8DADB62F388BB42961D44D66EFA05B91E1388F7F6B3F08780FFFAD705995EE
