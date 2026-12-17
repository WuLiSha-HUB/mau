// ═══════════════════════════════════════════════════
// 积木: tools.shcat
// ID:   BRIK-TOOLS-021
// 类别: TOOLS
// 作用: 返回 ShCat 工具组全部工具的 OpenAI 兼容定义 JSON（宿主工具池拼装原料——design-ch4-tools-pool）
// 依赖: 无
// 引用: 无（纯文本常量）
// 原理: GetToolsJson() 返回本组工具定义整包 JSON——改描述只动本文件，mau proj 重建即生效
//       platforms 字段 = 暴露面平台声明（design-ch4-platform §五）：宿主 ToolPool 单点过滤，Windows 侧 sh-exec 不入池
// 常用: FL_ShCat.GetToolsJson() 自曝调用面（IFlow 接口）
// ═══════════════════════════════════════════════════
namespace Mau.Bricks
{
    /// <summary>
    /// 工具定义积木——ShCat 组工具定义 JSON（OpenAI 兼容拼装原料）
    /// </summary>
    public static class ToolsShcatBrick
    {
        /// <summary>
        /// 获取本组工具定义 JSON——{"group":"ShCat","tools":[{name,platforms,description,parameters}]}
        /// </summary>
        /// <returns>工具定义 JSON 字符串</returns>
        public static string GetToolsJson()
        {
            return "{\"group\":\"ShCat\",\"tools\":[" +
                "{\"name\":\"sh-exec\",\"platforms\":[\"linux\"],\"description\":\"【单行指令·bash（Linux）】仅「命令 + 字面量参数」——禁代码注入 / 脚本块 / 多段（分号 · && · 换行）/ 管道符 | / 重定向；多步拆多次调用；文件读写走 text-*、列目录走 file-tree、起进程走宿主通道；返回 JSON（exit / stdoutLines / stderrLines / truncated / timeout），超时杀进程树；空命令报 ERR|SH_BAD_ARGS，启动失败报 ERR|SH_LAUNCH；Windows 侧不入池（powershell / powershell7）\",\"parameters\":{\"type\":\"object\",\"properties\":{\"command\":{\"type\":\"string\",\"description\":\"bash 命令文本（单行指令：命令 + 字面量参数）\"},\"timeout_ms\":{\"type\":\"integer\",\"description\":\"超时毫秒（默认 30000，上限 120000）\"}},\"required\":[\"command\"]}}" +
                "]}";
        }
    }
}
// #MAU_CHECKSUM:SHA256:37A65BAF5862155AD0C2A72E2AE7A229754A79C25D0A7BFFCC2522897B102DA8
