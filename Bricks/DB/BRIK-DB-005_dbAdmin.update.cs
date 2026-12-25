// ═══════════════════════════════════════════════════
// 积木: dbAdmin.update
// ID:   BRIK-DB-005
// 类别: DB
// 作用: 条目库管理——按 ID 改正文 / 改标题（body 与 title 至少给一项；追加 v+1 行）
// 依赖: 无
// 引用: Mau.Runtime（DbService/DataBox）
// 原理: DataBox.TryResolve<DbService> → Update(lib, id, body?, title?)
// 常用: db_admin.mau 认领线——'dbAdmin.update'[@args] > @result
// ═══════════════════════════════════════════════════
using System;
using Mau.Runtime;

namespace Mau.Bricks
{
    /// <summary>
    /// 库管理积木——dbAdmin-update 按 ID 改条目（LLM 工具执行面：参数整包 argsJson）
    /// </summary>
    public static class DbAdminUpdateBrick
    {
        /// <summary>
        /// 按 ID 改条目——body 与 title 至少给一项；未给的一项不改（传空串的 title = 清空标题）。
        /// </summary>
        /// <param name="argsJson">工具参数 JSON（lib/id；body 与 title 至少一项）</param>
        /// <param name="result">回执文本或 ERR| 错误文本</param>
        /// <returns>true=执行成功</returns>
        public static bool Update(string argsJson, out string result)
        {
            result = "";
            // [参数面] 声明面口径零容忍——未知 / 缺值一律 ERR|BAD_ARGS（catId 保留键放行）
            string badArgs = JsonArgs.Validate(argsJson, "lib id body title", "lib id", "", "");
            if (badArgs.Length > 0)
            {
                result = badArgs;
                return false;
            }
            string lib = JsonArgs.Get(argsJson, "lib");
            string idText = JsonArgs.Get(argsJson, "id");
            string body = JsonArgs.Get(argsJson, "body");
            string title = JsonArgs.Get(argsJson, "title");
            if (lib == "§PARSE_FAIL§" || idText == "§PARSE_FAIL§" || body == "§PARSE_FAIL§" || title == "§PARSE_FAIL§")
            {
                result = "ERR|BAD_ARGS|工具参数 JSON 解析失败（超长正文请精简后重试）";
                return false;
            }
            int id = 0;
            if (!int.TryParse(idText, out id) || id <= 0)
            {
                result = "ERR|BAD_ARGS|id 须为正整数: " + idText;
                return false;
            }
            bool hasBody = JsonArgs.Has(argsJson, "body");
            bool hasTitle = JsonArgs.Has(argsJson, "title");
            if (!hasBody && !hasTitle)
            {
                result = "ERR|BAD_ARGS|body 与 title 至少给一项";
                return false;
            }
            string? bodyArg = null;
            if (hasBody)
            {
                bodyArg = body;
            }
            string? titleArg = null;
            if (hasTitle)
            {
                titleArg = title;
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
                DbResult call = db.Update(lib, id, bodyArg, titleArg, JsonArgs.Get(argsJson, "catId"));
                result = call.ToToolText("dbAdmin-update", lib);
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
// #MAU_CHECKSUM:SHA256:2ED7F1AD82E24D4DD9374E63D454B4A32C170A31F2490A28D5C8B42F4EC4808A
