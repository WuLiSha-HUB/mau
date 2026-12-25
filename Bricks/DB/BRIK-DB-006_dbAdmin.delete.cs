// ═══════════════════════════════════════════════════
// 积木: dbAdmin.delete
// ID:   BRIK-DB-006
// 类别: DB
// 作用: 条目库管理——按 ID 追加墓碑行（物理行保留可审计；ID 不复用）
// 依赖: 无
// 引用: Mau.Runtime（DbService/DataBox）
// 原理: DataBox.TryResolve<DbService> → Delete(lib, id)
// 常用: db_admin.mau 认领线——'dbAdmin.delete'[@args] > @result
// ═══════════════════════════════════════════════════
using System;
using Mau.Runtime;

namespace Mau.Bricks
{
    /// <summary>
    /// 库管理积木——dbAdmin-delete 按 ID 删除条目（LLM 工具执行面：参数整包 argsJson）
    /// </summary>
    public static class DbAdminDeleteBrick
    {
        /// <summary>
        /// 删除条目——墓碑追加写入；未命中由服务层具名拒绝（DB_ENTRY_NOT_FOUND）；id 须为正整数。
        /// </summary>
        /// <param name="argsJson">工具参数 JSON（lib/id）</param>
        /// <param name="result">回执文本或 ERR| 错误文本</param>
        /// <returns>true=执行成功</returns>
        public static bool Delete(string argsJson, out string result)
        {
            result = "";
            // [参数面] 声明面口径零容忍——未知 / 缺值一律 ERR|BAD_ARGS（catId 保留键放行）
            string badArgs = JsonArgs.Validate(argsJson, "lib id", "lib id", "", "");
            if (badArgs.Length > 0)
            {
                result = badArgs;
                return false;
            }
            string lib = JsonArgs.Get(argsJson, "lib");
            string idText = JsonArgs.Get(argsJson, "id");
            if (lib == "§PARSE_FAIL§" || idText == "§PARSE_FAIL§")
            {
                result = "ERR|BAD_ARGS|工具参数 JSON 解析失败";
                return false;
            }
            int id = 0;
            if (!int.TryParse(idText, out id) || id <= 0)
            {
                result = "ERR|BAD_ARGS|id 须为正整数: " + idText;
                return false;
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
                DbResult call = db.Delete(lib, id, JsonArgs.Get(argsJson, "catId"));
                result = call.ToToolText("dbAdmin-delete", lib);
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
// #MAU_CHECKSUM:SHA256:951AE3588D8836B5524198002529D0953834C46C75CEABAB7365BB8E419C2717
