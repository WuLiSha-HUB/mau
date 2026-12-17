// ═══════════════════════════════════════════════════
// 积木: tools.pscat
// ID:   BRIK-TOOLS-008
// 类别: TOOLS
// 作用: 返回 PsCat 工具组全部工具的 OpenAI 兼容定义 JSON（宿主工具池拼装原料——design-ch4-tools-pool）
// 依赖: 无
// 引用: 无（纯文本常量）
// 原理: GetToolsJson() 返回本组工具定义整包 JSON——改描述只动本文件，mau proj 重建即生效
// 常用: FL_PsCat.GetToolsJson() 自曝调用面（IFlow 接口）
// ═══════════════════════════════════════════════════
namespace Mau.Bricks
{
    /// <summary>
    /// 工具定义积木——PsCat 组工具定义 JSON（OpenAI 兼容拼装原料）
    /// </summary>
    public static class ToolsPscatBrick
    {
        /// <summary>
        /// 获取本组工具定义 JSON——{"group":"PsCat","tools":[{name,description,parameters}]}
        /// </summary>
        /// <returns>工具定义 JSON 字符串</returns>
        public static string GetToolsJson()
        {
            return "{\"group\":\"PsCat\",\"tools\":[" +
                "{\"name\":\"powershell\",\"description\":\"【单行指令·Windows PowerShell 5.1（默认解释器）】仅「命令 + 字面量参数」——禁代码注入（类型引用 / 方法调用 / 表达式 / 变量 / 花括号 / 过程语句）、禁多段（分号 · 与运算 · 换行）、禁管道符 |、禁重定向；多步拆多次调用；文件读写走 text-*、列目录走 file-tree、起进程走宿主通道；受控根寻址只对本命令路径参数生效（PSDrive），调外部程序时参数位写真实路径；返回 JSON（exit / stdout / stderr / truncated / timeout）；失败报 ERR|PS_BAD_ARGS / PS_NO_SERVICE / PS_*_FORBIDDEN\",\"parameters\":{\"type\":\"object\",\"properties\":{\"command\":{\"type\":\"string\",\"description\":\"PowerShell 命令文本（单行指令：命令 + 字面量参数）\"},\"cwd\":{\"type\":\"string\",\"description\":\"工作目录（默认宿主数据根）\"},\"timeout_ms\":{\"type\":\"integer\",\"description\":\"超时毫秒（默认 30000，上限 120000）\"}},\"required\":[\"command\"]}}" +
                ",{\"name\":\"powershell7\",\"description\":\"【单行指令·PowerShell 7（pwsh）】纪律与 powershell 一致——禁代码注入 / 多段 / 管道符 | / 重定向，文件读写走 text-*、列目录走 file-tree；解释器读配置 ps.pwsh_path（未配置或路径不存在即明示不可用，不回落 5.1）；受控根寻址只对本命令路径参数生效（PSDrive），调外部程序时参数位写真实路径；返回 JSON（exit / stdout / stderr / truncated / timeout）；失败报 ERR|PS_BAD_ARGS / PS_NO_SERVICE / PS_PWSH_MISSING / PS_PWSH_NOT_FOUND / PS_*_FORBIDDEN\",\"parameters\":{\"type\":\"object\",\"properties\":{\"command\":{\"type\":\"string\",\"description\":\"PowerShell 7 命令文本（单行指令：命令 + 字面量参数）\"},\"cwd\":{\"type\":\"string\",\"description\":\"工作目录（默认宿主数据根）\"},\"timeout_ms\":{\"type\":\"integer\",\"description\":\"超时毫秒（默认 30000，上限 120000）\"}},\"required\":[\"command\"]}}" +
                "]}";
        }
    }
}
// #MAU_CHECKSUM:SHA256:F51C4ED7E1A42663CE26D764511A48502F638A4190EF788491D6917905050DC0
