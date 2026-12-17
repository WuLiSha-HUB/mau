// ═══════════════════════════════════════════════════
// 积木: tools.cscat
// ID:   BRIK-TOOLS-003
// 类别: TOOLS
// 作用: 返回 CsCat 工具组全部工具的 OpenAI 兼容定义 JSON（宿主工具池拼装原料——design-ch4-tools-pool）
// 依赖: 无
// 引用: 无（纯文本常量）
// 原理: GetToolsJson() 返回本组工具定义整包 JSON——改描述只动本文件，mau proj 重建即生效
// 常用: FL_CsCat.GetToolsJson() 自曝调用面（IFlow 接口）
// ═══════════════════════════════════════════════════
namespace Mau.Bricks
{
    /// <summary>
    /// 工具定义积木——CsCat 组工具定义 JSON（OpenAI 兼容拼装原料）
    /// </summary>
    public static class ToolsCscatBrick
    {
        /// <summary>
        /// 获取本组工具定义 JSON——{"group":"CsCat","tools":[{name,description,parameters}]}
        /// </summary>
        /// <returns>工具定义 JSON 字符串</returns>
        public static string GetToolsJson()
        {
            return "{\"group\":\"CsCat\",\"tools\":[" +
                "{\"name\":\"cs-check\",\"description\":\"C# 语法层检查（逐文件语法诊断，不解析类型 / 引用）——full=true 含全部语法警告；默认附空 catch 块检测（CS_EMPTY_CATCH，计入 warnings）；多项目入口聚合分组输出；入口失败报 ERR|BAD_PATH / PATH_NOT_FOUND / ENTRY_EMPTY / ENTRY_AMBIGUOUS\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"csproj / .sln / 目录\"},\"full\":{\"type\":\"boolean\",\"description\":\"true=输出全部语法警告\"}},\"required\":[\"path\"]}}," +
                "{\"name\":\"cs-build\",\"description\":\"C# 实机编译（dotnet build 子进程）——编译裁决唯一权威面，成功后引用集自动刷新；多项目入口逐个执行；编译失败走 JSON 头 ok:false，未启动 / 超时报 ERR|BUILD_START / BUILD_TIMEOUT\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"csproj / .sln / 目录\"}},\"required\":[\"path\"]}}," +
                "{\"name\":\"cs-test\",\"description\":\"C# 跑测（dotnet test 子进程）——回执只留每项目摘要行「通过 N / 失败 M」；filter 传 --filter 值，noBuild=true 跳过编译直跑；超时 120s，未启动 / 超时报 ERR|TEST_START / TEST_TIMEOUT；跑测失败走 JSON 头 ok:false\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"csproj / .sln / 目录\"},\"filter\":{\"type\":\"string\",\"description\":\"测试过滤器（--filter 值，如 FullyQualifiedName~Foo）\"},\"noBuild\":{\"type\":\"boolean\",\"description\":\"true=跳过编译直跑测试\"}},\"required\":[\"path\"]}}," +
                "{\"name\":\"cs-list\",\"description\":\"类 / 成员签名清单（语法层）——class 空=全项目类型清单（类 / 记录 / 结构 / 接口 / 枚举）；成员签名行带行区间 L起-止；多项目入口聚合分组输出；类不存在 / 歧义报 ERR|CLASS_NOT_FOUND / CLASS_AMBIGUOUS\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"csproj / .sln / 目录\"},\"class\":{\"type\":\"string\",\"description\":\"类名（空=全项目）\"}},\"required\":[\"path\"]}}," +
                "{\"name\":\"cs-read\",\"description\":\"成员源码 + 文件行号（统一文件坐标系）——member 空=类概览，start/end=行区间切片（绝对行号）；支持签名后缀区分重载；多项目入口按 class 定位所属项目；失败报 ERR|CLASS_NOT_FOUND / MEMBER_NOT_FOUND / MEMBER_AMBIGUOUS\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"csproj / .sln / 目录\"},\"class\":{\"type\":\"string\",\"description\":\"类名\"},\"member\":{\"type\":\"string\",\"description\":\"成员名（空=类概览；支持签名后缀如 SubmitChoice(int) 区分重载；.ctor/类名=构造函数）\"},\"start\":{\"type\":\"integer\",\"description\":\"行区间起（绝对行号，可选）\"},\"end\":{\"type\":\"integer\",\"description\":\"行区间止（绝对行号，可选）\"}},\"required\":[\"path\",\"class\"]}}," +
                "{\"name\":\"cs-find_ref\",\"description\":\"成员全引用（含重载全匹配，语义级）——多项目入口扫描全部项目，跨程序集命中标 [跨程序集]；类 / 成员不存在报 ERR|CLASS_NOT_FOUND / MEMBER_NOT_FOUND\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"csproj / .sln / 目录\"},\"class\":{\"type\":\"string\",\"description\":\"类名\"},\"member\":{\"type\":\"string\",\"description\":\"成员名\"}},\"required\":[\"path\",\"class\",\"member\"]}}," +
                "{\"name\":\"cs-find\",\"description\":\"符号查找（名字包含匹配，不区分大小写）——定位 类 / 方法 / 构造函数 / 属性 / 字段 / 事件 的声明位置，精确匹配优先，输出上限 60 条；无命中报 ERR|SYMBOL_NOT_FOUND\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"csproj / .sln / 目录\"},\"name\":{\"type\":\"string\",\"description\":\"查找值（类名 / 成员名，包含匹配）\"}},\"required\":[\"path\",\"name\"]}}," +
                "{\"name\":\"cs-patch\",\"description\":\"方法体级替换——锚点=类 + 方法名，body（完整含大括号）或 old + new 子段二选一（子段唯一性限定在方法体内）；只支持方法与构造函数（.ctor / 类名），不支持属性访问器 / 事件 / 析构 / 运算符；两态 OK 已落盘（诊断随 compileErrors 返回）/ ERR 未落盘；失败码 ANCHOR_NOT_FOUND / ANCHOR_AMBIGUOUS / METHOD_NOT_FOUND / METHOD_AMBIGUOUS / ARROW_BODY / BAD_BODY / STALE_TREE / WRITE_FAIL\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"csproj / .sln / 目录\"},\"class\":{\"type\":\"string\",\"description\":\"类名\"},\"method\":{\"type\":\"string\",\"description\":\"方法名（.ctor/类名=构造函数）\"},\"body\":{\"type\":\"string\",\"description\":\"新方法体（含大括号；与 old/new 互斥）\"},\"old\":{\"type\":\"string\",\"description\":\"子段替换：方法体内被替换文本（唯一）\"},\"new\":{\"type\":\"string\",\"description\":\"子段替换：替换文本\"}},\"required\":[\"path\",\"class\",\"method\"]}}," +
                "{\"name\":\"cs-member\",\"description\":\"成员增删改——op=insert（单成员 code / 批量 codes 一次落盘，返回落盘行号区间）/ delete（含注释）/ rename（全项目引用同步）；insert 的 position=end|before|after|after_fields，before/after 用 anchor 点名成员；失败码 BAD_ARGS / CLASS_NOT_FOUND / MEMBER_NOT_FOUND / MEMBER_AMBIGUOUS / REMOVE_FAIL\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"csproj / .sln / 目录\"},\"class\":{\"type\":\"string\",\"description\":\"类名\"},\"op\":{\"type\":\"string\",\"description\":\"insert|delete|rename\"},\"member\":{\"type\":\"string\",\"description\":\"delete 用：待删除成员名（支持签名后缀如 SubmitChoice(int) 区分重载；.ctor/类名=构造函数）\"},\"position\":{\"type\":\"string\",\"description\":\"insert 用：end|before|after|after_fields\"},\"anchor\":{\"type\":\"string\",\"description\":\"before/after 用：锚点成员名\"},\"code\":{\"type\":\"string\",\"description\":\"insert 用：单成员声明源码（与 codes 互斥）\"},\"codes\":{\"type\":\"array\",\"items\":{\"type\":\"string\"},\"description\":\"insert 用：批量成员声明源码数组（与 code 互斥——整批一次落盘，可含互相引用的成组成员）\"},\"oldName\":{\"type\":\"string\",\"description\":\"rename 用：旧成员名\"},\"newName\":{\"type\":\"string\",\"description\":\"rename 用：新成员名\"}},\"required\":[\"path\",\"class\",\"op\"]}}," +
                "{\"name\":\"cs-comment\",\"description\":\"XML 注释增改——type=summary / param（需 param 点名参数）/ returns；member 空=类注释，支持签名后缀区分重载；失败报 ERR|CLASS_NOT_FOUND / MEMBER_NOT_FOUND / DOC_PARSE / BAD_ARGS\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"csproj / .sln / 目录\"},\"class\":{\"type\":\"string\",\"description\":\"类名\"},\"member\":{\"type\":\"string\",\"description\":\"成员名（空=类；支持签名后缀如 SubmitChoice(int) 区分重载；.ctor/类名=构造函数）\"},\"type\":{\"type\":\"string\",\"description\":\"summary|param|returns\"},\"text\":{\"type\":\"string\",\"description\":\"注释文本\"},\"param\":{\"type\":\"string\",\"description\":\"type=param 时的参数名\"}},\"required\":[\"path\",\"class\",\"type\",\"text\"]}}," +
                "{\"name\":\"cs-dead\",\"description\":\"零引用成员扫描（private / internal；public / override 跳过）——多项目入口含跨程序集引用复核（被兄弟项目调用的成员不误报）；扫描面为声明层，不追注入式入口\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"csproj / .sln / 目录\"}},\"required\":[\"path\"]}}," +
                "{\"name\":\"cs-comment_check\",\"description\":\"缺 summary 注释扫描（类 + 成员）——多项目入口聚合分组输出；逐项回执缺失位置，非零计数即缺口\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"csproj / .sln / 目录\"}},\"required\":[\"path\"]}}," +
                "{\"name\":\"cs-format\",\"description\":\"空白 / 缩进规整（Roslyn Formatter，零语义变更）——mode=check 干跑差异清单（零写入）/ apply 写盘（保真 BOM 与换行）；入口 .cs 文件 / 目录 / csproj，.sln 报 ERR|ENTRY_UNSUPPORTED\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\".cs 文件 / 目录 / csproj\"},\"mode\":{\"type\":\"string\",\"description\":\"check（默认，零写入）| apply（写盘）\"}},\"required\":[\"path\"]}}" +
                "]}";
        }
    }
}
// #MAU_CHECKSUM:SHA256:16A8072AAB574238DA0AF0C1137AF9A456DC34425E8AD51BFAB43367C134E6E5
