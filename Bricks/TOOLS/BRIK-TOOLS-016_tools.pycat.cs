// ═══════════════════════════════════════════════════
// 积木: tools.pycat
// ID:   BRIK-TOOLS-016
// 类别: TOOLS
// 作用: 返回 PyCat 工具组全部工具（py-run / py-run-async / py-list / py-get 4 件）的 OpenAI 兼容定义 JSON（宿主工具池拼装原料）
// 依赖: 无
// 引用: 无（纯文本常量）
// 原理: GetToolsJson() 返回本组工具定义整包 JSON——改描述只动本文件，重建即生效
// 常用: FL_PyCat.GetToolsJson() 自曝调用面（IFlow 接口）
// ═══════════════════════════════════════════════════
namespace Mau.Bricks
{
    /// <summary>
    /// 工具定义积木——PyCat 组工具定义 JSON（OpenAI 兼容拼装原料）
    /// </summary>
    public static class ToolsPycatBrick
    {
        /// <summary>
        /// 获取本组工具定义 JSON——{"group":"PyCat","tools":[{name,description,parameters}]}
        /// </summary>
        /// <returns>工具定义 JSON 字符串</returns>
        public static string GetToolsJson()
        {
            return "{\"group\":\"PyCat\",\"tools\":[" +
                "{\"name\":\"py-run\",\"description\":\"同步执行一个 py 脚本（短命进程，起-跑-退）——阻塞至脚本结束或超时，一次拿到完整结果。脚本路径必须在可写受控根内。解释器路径读配置 py.python_path（未配置时明示不可用，不回落探测路径）。返回 JSON（exit/stdout/stderr/stdoutLines/stderrLines/outTruncated/errTruncated/drained/elapsedMs/script）。适合平时的一次性工具脚本（素材烘焙 / 数据统计 / 探针）——不用轮询；长任务（>120s）或需并行多个脚本时用 py-run-async + py-list + py-get 异步三件\",\"parameters\":{\"type\":\"object\",\"properties\":{\"script\":{\"type\":\"string\",\"description\":\"脚本路径（可写受控根内，如 mau:tools/pyprobe/probe.py）\"},\"args\":{\"type\":\"string\",\"description\":\"命令行参数（可选，原样传给脚本）\"},\"cwd\":{\"type\":\"string\",\"description\":\"工作目录（可选，默认脚本所在目录）\"},\"timeout_ms\":{\"type\":\"integer\",\"description\":\"超时毫秒（可选，默认 30000，上限 120000）\"}},\"required\":[\"script\"]}}" +
                ",{\"name\":\"py-run-async\",\"description\":\"异步执行一个 py 脚本——立即返回任务号，后台起-跑-退（单次超时固定 120 秒，超时杀树）。脚本路径必须在可写受控根内。解释器路径读配置 py.python_path（未配置时明示不可用，不回落探测路径）。返回任务号（id / pid / state=running）——用 py-list 查运行时长与状态，用 py-get 拉取完成回执。适合耗时脚本 / 素材烘焙 / 数据统计 / 探针（调用方不阻塞）\",\"parameters\":{\"type\":\"object\",\"properties\":{\"script\":{\"type\":\"string\",\"description\":\"脚本路径（可写受控根内，如 mau:tools/pyprobe/probe.py）\"},\"args\":{\"type\":\"string\",\"description\":\"命令行参数（可选，原样传给脚本）\"},\"cwd\":{\"type\":\"string\",\"description\":\"工作目录（可选，默认脚本所在目录）\"}},\"required\":[\"script\"]}}" +
                ",{\"name\":\"py-list\",\"description\":\"py 异步任务清单——运行中任务（id / 脚本 / 参数 / pid / 已运行时长 elapsedMs）+ 已完成任务（id / 脚本 / 退出码 / 是否超时 / 耗时 / 输出行数；回执内容待 py-get 拉取）。并发运行上限 24，已完成保留 48（超限淘汰最老并出声）\",\"parameters\":{\"type\":\"object\",\"properties\":{}}}" +
                ",{\"name\":\"py-get\",\"description\":\"拉取 py 任务回执——运行中返回当前状态（state=running + 已运行时长，不报错）；已完成返回全量结果（exit / timeout / elapsedMs / stdout / stderr / 行数 / 截断标记）并从任务表出表（一次性——拉取后不可再取）\",\"parameters\":{\"type\":\"object\",\"properties\":{\"id\":{\"type\":\"string\",\"description\":\"任务号（py-run-async 返回的 id，如 py-3）\"}},\"required\":[\"id\"]}}" +
                "]}";
        }
    }
}
// #MAU_CHECKSUM:SHA256:0F38FF3EFF78DB7FE918D4942F85A9E7CA4D6BFDAE7DB7407B8C3292EBA2E156
