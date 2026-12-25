// ═══════════════════════════════════════════════════
// 积木: dbAdmin.stats
// ID:   BRIK-DB-010
// 类别: DB
// 作用: 库统计——单库的活跃条目 / 墓碑 / 坏行 / 字节数（管理面只读）
// 依赖: 无
// 引用: Mau.Runtime（DbService/DataBox）
// 原理: DataBox.TryResolve<DbService> → Stats(lib)；授权过滤在服务层
// 常用: db_admin.mau 认领线——'dbAdmin.stats'[@args] > @result
// ═══════════════════════════════════════════════════
using System;
using Mau.Runtime;

namespace Mau.Bricks
{
    /// <summary>
    /// 库管理积木——dbAdmin-stats 单库统计（LLM 工具执行面：参数整包 argsJson）
    /// </summary>
    public static class DbAdminStatsBrick
    {
        /// <summary>
        /// 统计单库——活跃 / 墓碑 / 坏行 / 字节数；库未登记与未授权由服务层具名拒绝。
        /// </summary>
        /// <param name="argsJson">工具参数 JSON（lib）</param>
        /// <param name="result">回执文本或 ERR| 错误文本</param>
        /// <returns>true=执行成功</returns>
        public static bool Stats(string argsJson, out string result)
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
                DbResult call = db.Stats(lib, JsonArgs.Get(argsJson, "catId"));
                result = call.ToToolText("dbAdmin-stats", lib);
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
// #MAU_CHECKSUM:SHA256:0011DDCC3DAEC0F06462AD1A7E594E97B7FF0FD56D5345435C27B5E9910A49BB
