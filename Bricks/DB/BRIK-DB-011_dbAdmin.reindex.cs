// ═══════════════════════════════════════════════════
// 积木: dbAdmin.reindex
// ID:   BRIK-DB-011
// 类别: DB
// 作用: 向量表重建——按活跃条目逐条嵌入并写 derived/vectors.bin（管理面写操作）
// 依赖: 无
// 引用: Mau.Runtime（DbService/DataBox）
// 原理: DataBox.TryResolve<DbService> → Reindex(lib)
// 常用: db_admin.mau 认领线——'dbAdmin.reindex'[@args] > @result
// ═══════════════════════════════════════════════════
using System;
using Mau.Runtime;

namespace Mau.Bricks
{
    /// <summary>
    /// 库管理积木——dbAdmin-reindex 重建向量表（LLM 工具执行面：参数整包 argsJson）
    /// </summary>
    public static class DbAdminReindexBrick
    {
        /// <summary>
        /// 重建向量表——活跃条目逐条嵌入；模型缺失由服务层具名拒绝（MODEL_NOT_FOUND）。
        /// </summary>
        /// <param name="argsJson">工具参数 JSON（lib）</param>
        /// <param name="result">回执文本或 ERR| 错误文本</param>
        /// <returns>true=执行成功</returns>
        public static bool Reindex(string argsJson, out string result)
        {
            result = "";
            // [参数面] 声明面口径零容忍——未知 / 缺值一律 ERR|BAD_ARGS（catId 保留键放行）
            string badArgs = JsonArgs.Validate(argsJson, "lib", "lib", "", "");
            if (badArgs.Length > 0)
            {
                result = badArgs;
                return false;
            }
            string lib = JsonArgs.Get(argsJson, "lib");
            if (lib == "§PARSE_FAIL§")
            {
                result = "ERR|BAD_ARGS|工具参数 JSON 解析失败";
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
                DbResult call = db.Reindex(lib, JsonArgs.Get(argsJson, "catId"));
                result = call.ToToolText("dbAdmin-reindex", lib);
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
// #MAU_CHECKSUM:SHA256:1D3615A61F5238E228ADACE79727E895CB9508EAAA8B25D7DE474227A6D04D7D
