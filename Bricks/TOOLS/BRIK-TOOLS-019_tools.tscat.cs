// ═══════════════════════════════════════════════════
// 积木: tools.tscat
// ID:   BRIK-TOOLS-019
// 类别: TOOLS
// 作用: 返回 TsCat 工具组全部工具（ts-* 九件——TypeScript 编码 + 工程质量面）的 OpenAI 兼容定义 JSON
// 依赖: 无
// 引用: 无（纯文本常量）
// 原理: GetToolsJson() 返回本组工具定义整包 JSON——改描述只动本文件，mau proj 重建即生效
// 常用: FL_TsCat.GetToolsJson() 自曝调用面（IFlow 接口）
// ═══════════════════════════════════════════════════
namespace Mau.Bricks
{
    /// <summary>
    /// 工具定义积木——TsCat 组工具定义 JSON（OpenAI 兼容拼装原料）
    /// </summary>
    public static class ToolsTscatBrick
    {
        /// <summary>
        /// 获取本组工具定义 JSON——{"group":"TsCat","tools":[{name,description,parameters}]}
        /// </summary>
        /// <returns>工具定义 JSON 字符串</returns>
        public static string GetToolsJson()
        {
            return "{\"group\":\"TsCat\",\"tools\":[" +
                "{\"name\":\"ts-check\",\"description\":\"TypeScript 类型诊断——按 tsconfig 整工程编译，逐条返回 文件:行:码:消息 + 错误 / 警告计数；path 接受 tsconfig / 目录 / 单文件（单文件降级口径——跨文件类型错误不可见，mode 字段标注）；full=true 连警告一并返回；缺失 tsconfig 报 TS_TSCONFIG，缺参报 TS_BAD_ARGS\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"tsconfig 路径 / 目录 / 单文件（受控根寻址 <根id>:<相对> 或绝对路径）\"},\"full\":{\"type\":\"boolean\",\"description\":\"true=连警告一并返回（默认 false）\"}},\"required\":[\"path\"]}}," +
                "{\"name\":\"ts-list\",\"description\":\"TypeScript 单文件结构清单——返回 模块 / 全局脚本 判定 + 类 / 接口 / 函数 / 枚举 / 成员的种类、名称、签名与行号（不展开实现）；kind 可过滤类别；文件不存在报 TS_FILE_NOT_FOUND，缺参报 TS_BAD_ARGS\",\"parameters\":{\"type\":\"object\",\"properties\":{\"file\":{\"type\":\"string\",\"description\":\"目标文件（受控根寻址或绝对路径）\"},\"kind\":{\"type\":\"string\",\"description\":\"过滤：class / interface / function / enum / export / all（默认 all）\"}},\"required\":[\"file\"]}}," +
                "{\"name\":\"ts-read\",\"description\":\"TypeScript 符号源码读取——返回带行号的源码段，文档注释随符号一并返回；symbol 为空=文件概览（导入段 + 全部声明头 + 行号区间）；失败报 TS_FILE_NOT_FOUND / TS_SYMBOL_NOT_FOUND / TS_SYMBOL_AMBIGUOUS / TS_TSCONFIG\",\"parameters\":{\"type\":\"object\",\"properties\":{\"file\":{\"type\":\"string\",\"description\":\"目标文件\"},\"symbol\":{\"type\":\"string\",\"description\":\"符号名（空=文件概览）\"}},\"required\":[\"file\"]}}," +
                "{\"name\":\"ts-find-ref\",\"description\":\"TypeScript 引用查找（语义级，非文本搜索）——返回 tsconfig 编译面内全部引用：文件:行:种类（decl 声明 / ref 普通引用 / type-ref 类型标注 / prop 属性 / import 导入 / destructure 解构），合计给 total；tsconfig 空=自 file 向上查找；失败报 TS_FILE_NOT_FOUND / TS_SYMBOL_NOT_FOUND / TS_TSCONFIG\",\"parameters\":{\"type\":\"object\",\"properties\":{\"file\":{\"type\":\"string\",\"description\":\"符号所在文件\"},\"symbol\":{\"type\":\"string\",\"description\":\"符号名\"},\"tsconfig\":{\"type\":\"string\",\"description\":\"工程 tsconfig（空=自 file 向上查找）\"}},\"required\":[\"file\",\"symbol\"]}}," +
                "{\"name\":\"ts-patch\",\"description\":\"TypeScript 改动（双模式）——符号模式：symbol + body 整段替换该符号声明（含其文档注释）；替换模式：old + new，old 须全文唯一（删除传空串）。两模式二选一；写侧恒落盘，回执带 diff 与变更后的诊断（diagnostics / errorCount）；失败报 TS_OLD_NOT_FOUND / TS_OLD_NOT_UNIQUE / TS_PATCH_FAILED / TS_SYMBOL_NOT_FOUND\",\"parameters\":{\"type\":\"object\",\"properties\":{\"file\":{\"type\":\"string\",\"description\":\"目标文件\"},\"symbol\":{\"type\":\"string\",\"description\":\"符号模式：要替换的符号名\"},\"body\":{\"type\":\"string\",\"description\":\"符号模式：新声明全文（含注释与结尾换行）\"},\"old\":{\"type\":\"string\",\"description\":\"替换模式：旧文本（须全文唯一）\"},\"new\":{\"type\":\"string\",\"description\":\"替换模式：新文本（删除传空串）\"},\"tsconfig\":{\"type\":\"string\",\"description\":\"工程 tsconfig（空=自 file 向上查找）\"}},\"required\":[\"file\"]}}," +
                "{\"name\":\"ts-info\",\"description\":\"TypeScript 工程口径回执——tsconfig extends 链 + 生效字段（strict / target / module / moduleResolution / lib / types / skipLibCheck / noImplicitAny / strictNullChecks / baseUrl / paths）+ include / exclude + 编译面文件数 + node_modules 是否在编译面；找不到 tsconfig 报 TS_TSCONFIG（包名写法 extends 不支持，显式出声）\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"tsconfig 路径 / 目录 / 单文件（受控根寻址 <根id>:<相对> 或绝对路径）\"}},\"required\":[\"path\"]}}," +
                "{\"name\":\"ts-lint\",\"description\":\"TypeScript 松散写法扫描（只做可机检规则）——固定 8 条：any（显式标注）/ as-unknown-as（双断言）/ non-null-assertion / ts-ignore / ts-expect-error / empty-catch（含 void 吞错）/ console-log / undefined-compare（== / !=）；rules 可逗号分隔只跑指定规则；回执 相对路径:行:规则:摘录 + 每规则计数；非法规则报 TS_BAD_RULES\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"tsconfig 路径 / 目录 / 单文件\"},\"rules\":{\"type\":\"string\",\"description\":\"可选——只跑指定规则，逗号分隔（如 any,console-log）；空=全部 8 条\"}},\"required\":[\"path\"]}}," +
                "{\"name\":\"ts-test\",\"description\":\"TypeScript 跑测窗口——同步阻塞执行工程已配置的运行器（vitest / node:test），回执剥 ANSI 给用例计数三元组（通过 / 失败 / 跳过 / 总数）+ 失败用例逐条；无用例计数报 TS_TEST_NO_COUNT；失败报 TS_TEST_RUNNER / TS_TEST_FAILED / TS_TEST_PARSE_FAIL；跑测期间其它 ts-* 调用排队（服务串行）\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"工程目录 / tsconfig / 测试文件\"},\"filter\":{\"type\":\"string\",\"description\":\"可选——用例名过滤（vitest -t）\"}},\"required\":[\"path\"]}}," +
                "{\"name\":\"ts-format\",\"description\":\"TypeScript 文本层规整（零语义变更，不做业务校验）——尾随空白剥离 / 行尾统一 / 缩进按 .editorconfig / 末尾单换行 / BOM 保真；mode=check 干跑差异清单（不写盘）/ apply 写盘；未发现 .editorconfig 时不动缩进（回执 indent 字段标注）；找不到 tsconfig 报 TS_TSCONFIG\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"tsconfig 路径 / 目录 / 单文件\"},\"mode\":{\"type\":\"string\",\"description\":\"check（默认，干跑）/ apply（写盘）\"}},\"required\":[\"path\"]}}" +
                "]}";
        }
    }
}
// #MAU_CHECKSUM:SHA256:1F3B5F6770A70E3F3F50E3067C25531032742448BC14FA48265C3843E9DA1945
