// ═══════════════════════════════════════════════════
// 积木: tools.pycat
// ID:   BRIK-TOOLS-016
// 类别: TOOLS
// 作用: 返回 PyCat 工具组全部工具（执行面 4 件 py-run / py-run-async / py-run-list / py-run-get + 书写工具面 8 件 py-info / py-check / py-list / py-read / py-find-ref / py-patch / py-docstring / py-lint，共 12 件）的 OpenAI 兼容定义 JSON（宿主工具池拼装原料）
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
                "{\"name\":\"py-run\",\"description\":\"同步执行一个 py 脚本（短命进程，阻塞至结束或超时）——脚本路径须在可写受控根内，解释器读配置 py.python_path（未配置即明示不可用）；返回 JSON（exit / stdout / stderr / 行数 / 截断标记 / elapsedMs）；缺参报 ERR|PY_BAD_ARGS，服务未注入报 ERR|PY_NO_SERVICE\",\"parameters\":{\"type\":\"object\",\"properties\":{\"script\":{\"type\":\"string\",\"description\":\"脚本路径（可写受控根内，如 mau:tools/pyprobe/probe.py）\"},\"args\":{\"type\":\"string\",\"description\":\"命令行参数（可选，原样传给脚本）\"},\"cwd\":{\"type\":\"string\",\"description\":\"工作目录（可选，默认脚本所在目录）\"},\"timeout_ms\":{\"type\":\"integer\",\"description\":\"超时毫秒（可选，默认 30000，上限 120000）\"}},\"required\":[\"script\"]}}" +
                ",{\"name\":\"py-run-async\",\"description\":\"异步执行一个 py 脚本——立即返回任务号（id / pid / state=running），后台起-跑-退，单次超时固定 120 秒（超时杀树）；脚本路径须在可写受控根内，解释器读配置 py.python_path；缺参报 ERR|PY_BAD_ARGS，服务未注入报 ERR|PY_NO_SERVICE\",\"parameters\":{\"type\":\"object\",\"properties\":{\"script\":{\"type\":\"string\",\"description\":\"脚本路径（可写受控根内，如 mau:tools/pyprobe/probe.py）\"},\"args\":{\"type\":\"string\",\"description\":\"命令行参数（可选，原样传给脚本）\"},\"cwd\":{\"type\":\"string\",\"description\":\"工作目录（可选，默认脚本所在目录）\"}},\"required\":[\"script\"]}}" +
                ",{\"name\":\"py-run-list\",\"description\":\"py 异步任务清单——运行中任务（id / 脚本 / 参数 / pid / 已运行时长 elapsedMs）+ 已完成任务（id / 脚本 / 退出码 / 是否超时 / 耗时 / 输出行数）；并发运行上限 24，已完成保留 48（超限淘汰最老并出声）\",\"parameters\":{\"type\":\"object\",\"properties\":{}}}" +
                ",{\"name\":\"py-run-get\",\"description\":\"拉取 py 任务回执——运行中返回当前状态（state=running + 已运行时长，不报错）；已完成返回全量结果（exit / timeout / elapsedMs / stdout / stderr / 行数 / 截断标记）并从任务表出表（一次性——拉取后不可再取）；缺参报 ERR|PY_BAD_ARGS，服务未注入报 ERR|PY_NO_SERVICE\",\"parameters\":{\"type\":\"object\",\"properties\":{\"id\":{\"type\":\"string\",\"description\":\"任务号（py-run-async 返回的 id，如 py-3）\"}},\"required\":[\"id\"]}}" +
                ",{\"name\":\"py-info\",\"description\":\"py 工程口径——解释器版本与路径 / 四项依赖实装版本（libcst·ruff·mypy·pytest）/ 目标文件集 / ruff 规则族口径；path 可省（空=服务工作目录）；路径越界报 ERR|PY_BAD_PATH，服务未注入报 ERR|PY_SERVICE_NOT_INJECTED\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"目标目录或文件（可选，受控根寻址或绝对路径）\"}}}}" +
                ",{\"name\":\"py-check\",\"description\":\"py 逐文件语法诊断（compile 语义，不解析引用）——path 文件或目录；回执 diagnostics 数组（file / line / col / code / message）+ errors 计数；路径越界报 ERR|PY_BAD_PATH，服务未注入报 ERR|PY_SERVICE_NOT_INJECTED\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"文件或目录（受控根寻址或绝对路径）\"}},\"required\":[\"path\"]}}" +
                ",{\"name\":\"py-list\",\"description\":\"py 符号清单——模块级与类一层的类 / 函数 / 方法 / 常量，带签名（含形参注解与默认值）与行号区间；path 文件或目录，kind 过滤 all|class|function|method|const；路径越界报 ERR|PY_BAD_PATH，服务未注入报 ERR|PY_SERVICE_NOT_INJECTED\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"文件或目录（受控根寻址或绝对路径）\"},\"kind\":{\"type\":\"string\",\"description\":\"种类过滤（可选，默认 all）\",\"enum\":[\"all\",\"class\",\"function\",\"method\",\"const\"]}},\"required\":[\"path\"]}}" +
                ",{\"name\":\"py-read\",\"description\":\"读 py 符号源码（带行号标注）——symbol 空=文件概览（模块 docstring + imports + 声明表），支持 Class.member 两段式；file 为单个文件；路径越界报 ERR|PY_BAD_PATH，服务未注入报 ERR|PY_SERVICE_NOT_INJECTED\",\"parameters\":{\"type\":\"object\",\"properties\":{\"file\":{\"type\":\"string\",\"description\":\"单个 py 文件（受控根寻址或绝对路径）\"},\"symbol\":{\"type\":\"string\",\"description\":\"符号名（可选；支持 Class.member，空=文件概览）\"}},\"required\":[\"file\"]}}" +
                ",{\"name\":\"py-find-ref\",\"description\":\"py 符号全引用（全项目 AST 扫描）——分类 decl（声明）/ ref（使用）/ store（赋值目标）/ import；path 文件或目录 + symbol 必填（支持 Class.member，按末段名匹配）；路径越界报 ERR|PY_BAD_PATH，服务未注入报 ERR|PY_SERVICE_NOT_INJECTED\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"文件或目录（受控根寻址或绝对路径）\"},\"symbol\":{\"type\":\"string\",\"description\":\"符号名（支持 Class.member，按末段名匹配）\"}},\"required\":[\"path\",\"symbol\"]}}" +
                ",{\"name\":\"py-patch\",\"description\":\"py 改写——符号模式（file + symbol + body：libcst 整段替换该声明，其余字节与格式原样保留）或替换模式（file + old + new：old 须全文唯一）；回执含 diff 与 changedLines；失败报 ERR|PY_BAD_PATH / PY_BAD_ARGS / PY_SERVICE_NOT_INJECTED\",\"parameters\":{\"type\":\"object\",\"properties\":{\"file\":{\"type\":\"string\",\"description\":\"单个 py 文件\"},\"symbol\":{\"type\":\"string\",\"description\":\"目标符号（符号模式；支持 Class.member）\"},\"body\":{\"type\":\"string\",\"description\":\"新声明全文（符号模式；须为合法声明，含缩进与结尾换行）\"},\"old\":{\"type\":\"string\",\"description\":\"旧文本（替换模式；须全文唯一）\"},\"new\":{\"type\":\"string\",\"description\":\"新文本（替换模式）\"}},\"required\":[\"file\"]}}" +
                ",{\"name\":\"py-docstring\",\"description\":\"py docstring 缺口扫描——模块 / 类 / 函数 / 方法四级；Google 风格段（Args / Returns / Raises）按实际形参与 return、raise 判定；回执 items 每项含 missing 段；路径越界报 ERR|PY_BAD_PATH，服务未注入报 ERR|PY_SERVICE_NOT_INJECTED\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"文件或目录（受控根寻址或绝对路径）\"}},\"required\":[\"path\"]}}" +
                ",{\"name\":\"py-lint\",\"description\":\"py 规范扫描（ruff 显式规则族 E/W/F/I/N/UP/B/SIM/C4/RUF/PERF/BLE/S——S 族覆盖 bandit 面；排除 RUF001-003、E501、S101 以兼容中文注释与自检 assert）——回执 file / line / col / code / message，空结果 = 通过；路径越界报 ERR|PY_BAD_PATH，服务未注入报 ERR|PY_SERVICE_NOT_INJECTED\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"文件或目录（受控根寻址或绝对路径）\"}},\"required\":[\"path\"]}}" +
                "]}";
        }
    }
}
// #MAU_CHECKSUM:SHA256:17BBAEE83352DBBF1C8CB7AC99A073CBBDE3CB4ED1489DDBAC7CF49A67F029C9
