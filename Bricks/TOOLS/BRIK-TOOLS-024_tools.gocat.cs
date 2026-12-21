// BRIK-TOOLS-024 —— 工具定义积木（GoCat）
// 积木: tools.gocat
// ID:   BRIK-TOOLS-024
// 类别: TOOLS
// 作用: 返回 GoCat 工具组全部工具（go-* 十件——判定面四件 + 读写面六件）的 OpenAI 兼容定义 JSON
// 依赖: 无
// 引用: 无（纯文本常量）
// 原理: GetToolsJson() 返回本组工具定义整包 JSON——改描述只动本文件，mau proj 重建即生效
// 常用: FL_GoCat.GetToolsJson() 自曝调用面（IFlow 接口）
namespace Mau.Bricks
{
    /// <summary>
    /// 工具定义积木——GoCat 组工具定义 JSON（OpenAI 兼容拼装原料）
    /// </summary>
    public static class ToolsGocatBrick
    {
        /// <summary>
        /// 获取本组工具定义 JSON——{"group":"GoCat","tools":[{name,platforms,description,parameters}]}
        /// </summary>
        /// <returns>工具定义 JSON 字符串</returns>
        public static string GetToolsJson()
        {
            return "{\"group\":\"GoCat\",\"tools\":[" +
                "{\"name\":\"go-build\",\"platforms\":[\"windows\",\"linux\"],\"description\":\"Go 编译裁决（唯一权威）——在 dir 模块目录执行 go build；output 给出 -o 产物路径；args 原样追加（空=等价 ./...）；非 0 退出即编译失败；回执十二键（ok/tool/dir/exit/timeout/stdout/stderr/stdoutLines/stderrLines/truncated/elapsedMs/argv）；参数面零容忍（ERR|BAD_ARGS）；路径越界 ERR|GO_OUT_OF_ROOT；工具链未配置 ERR|GO_PATH_UNSET；版本不一致 ERR|GO_VERSION_MISMATCH\",\"parameters\":{\"type\":\"object\",\"properties\":{\"dir\":{\"type\":\"string\",\"description\":\"模块目录（受控根寻址 <根id>:<相对> 或绝对路径）\"},\"output\":{\"type\":\"string\",\"description\":\"产物路径（-o；受控根寻址或绝对路径；空=不指定）\"},\"args\":{\"type\":\"string\",\"description\":\"附加参数（原样追加到 go build 之后；空=默认 ./...）\"}},\"required\":[\"dir\"]}}," +
                "{\"name\":\"go-test\",\"platforms\":[\"windows\",\"linux\"],\"description\":\"Go 跑测——在 dir 模块目录执行 go test；filter 传 -run；count1=true 强制 -count=1（绕过缓存）；verbose=true 加 -v；race=true 加 -race（竞态检测；本次调用 CGO_ENABLED=1 + CC=go.cc，需 C 编译器；缺 → ERR|GO_CC_MISSING）；args 原样追加（空=默认 ./...）；回执含 cached 标记（(cached) = 缓存命中非未执行）；参数面零容忍（ERR|BAD_ARGS）；路径越界 ERR|GO_OUT_OF_ROOT；工具链未配置 ERR|GO_PATH_UNSET；版本不一致 ERR|GO_VERSION_MISMATCH\",\"parameters\":{\"type\":\"object\",\"properties\":{\"dir\":{\"type\":\"string\",\"description\":\"模块目录（受控根寻址 <根id>:<相对> 或绝对路径）\"},\"filter\":{\"type\":\"string\",\"description\":\"用例过滤（-run 的值）\"},\"count1\":{\"type\":\"boolean\",\"description\":\"true=强制 -count=1（绕过测试缓存）\"},\"verbose\":{\"type\":\"boolean\",\"description\":\"true=加 -v\"},\"race\":{\"type\":\"boolean\",\"description\":\"true=加 -race（竞态检测；需 go.cc 指向 C 编译器）\"},\"args\":{\"type\":\"string\",\"description\":\"附加参数（原样追加；空=默认 ./...）\"}},\"required\":[\"dir\"]}}," +
                "{\"name\":\"go-vet\",\"platforms\":[\"windows\",\"linux\"],\"description\":\"Go 官方静态检查——在 dir 模块目录执行 go vet（前置门禁位，不替代 go-build）；args 原样追加（空=等价 ./...）；参数面零容忍（ERR|BAD_ARGS）；路径越界 ERR|GO_OUT_OF_ROOT；工具链未配置 ERR|GO_PATH_UNSET；版本不一致 ERR|GO_VERSION_MISMATCH\",\"parameters\":{\"type\":\"object\",\"properties\":{\"dir\":{\"type\":\"string\",\"description\":\"模块目录（受控根寻址 <根id>:<相对> 或绝对路径）\"},\"args\":{\"type\":\"string\",\"description\":\"附加参数（原样追加；空=默认 ./...）\"}},\"required\":[\"dir\"]}}," +
                "{\"name\":\"go-fmt\",\"platforms\":[\"windows\",\"linux\"],\"description\":\"Go 格式门禁——gofmt（唯一形态）；mode=check（默认）干跑：gofmt -l 列出未格式化文件、零写入；mode=apply 写盘：gofmt -w；path 为目标文件或目录；dir 为工作目录（空=path 所在目录）；参数面零容忍（ERR|BAD_ARGS）；路径越界 ERR|GO_OUT_OF_ROOT；工具链未配置 ERR|GO_PATH_UNSET；版本不一致 ERR|GO_VERSION_MISMATCH\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"目标路径（.go 文件或目录；受控根寻址或绝对路径）\"},\"mode\":{\"type\":\"string\",\"description\":\"check（默认，干跑，零写入）/ apply（写盘）\"},\"dir\":{\"type\":\"string\",\"description\":\"工作目录（可空=path 所在目录）\"},\"args\":{\"type\":\"string\",\"description\":\"附加参数（原样追加到 gofmt 之后）\"}},\"required\":[\"path\"]}}," +
                "{\"name\":\"go-info\",\"platforms\":[\"windows\",\"linux\"],\"description\":\"Go 工程口径——go.mod 摘要（module / go 版本 / require 计数 / replace 计数）+ go env 关键项（GOOS / GOARCH / CGO_ENABLED / GOFLAGS）+ 包数 + 工具链版本；dir 必填（模块目录）；回执 text（多行键值）+ count（包数）；缺 go.mod → ERR|GO_NOT_MODULE；参数面零容忍（ERR|BAD_ARGS）；路径越界 ERR|GO_OUT_OF_ROOT\",\"parameters\":{\"type\":\"object\",\"properties\":{\"dir\":{\"type\":\"string\",\"description\":\"模块目录（受控根寻址 <根id>:<相对> 或绝对路径）\"}},\"required\":[\"dir\"]}}," +
                "{\"name\":\"go-list\",\"platforms\":[\"windows\",\"linux\"],\"description\":\"Go 声明清单——path（.go 文件或包目录）内 func / method / type / const / var 的 种类 + 名称 + 行号区间 + 签名；kind 可过滤（func|type|method|const|var|all）；回执 text + count；参数面零容忍（ERR|BAD_ARGS）；路径越界 ERR|GO_OUT_OF_ROOT\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\".go 文件或包目录（受控根寻址或绝对路径）\"},\"kind\":{\"type\":\"string\",\"description\":\"func / type / method / const / var / all（空=all）\"}},\"required\":[\"path\"]}}," +
                "{\"name\":\"go-read\",\"platforms\":[\"windows\",\"linux\"],\"description\":\"Go 符号源码——file 必填；symbol 空=文件概览（package / imports / 声明头 + 行号区间）；符号（函数名 / 类型名 / Type.Method）→ 带行号源码段（文档注释随符号返回）；符号不存在 → ERR|GO_SYMBOL_NOT_FOUND；多处命中 → ERR|GO_SYMBOL_AMBIGUOUS；参数面零容忍（ERR|BAD_ARGS）；路径越界 ERR|GO_OUT_OF_ROOT\",\"parameters\":{\"type\":\"object\",\"properties\":{\"file\":{\"type\":\"string\",\"description\":\".go 文件（受控根寻址或绝对路径）\"},\"symbol\":{\"type\":\"string\",\"description\":\"符号名（函数名 / 类型名 / Type.Method；空=文件概览）\"}},\"required\":[\"file\"]}}," +
                "{\"name\":\"go-find-ref\",\"platforms\":[\"windows\",\"linux\"],\"description\":\"Go 引用查找——全目录 .go 文件 AST 级 ident 扫描（decl / ref）→ 相对路径:行:列: 种类 + 合计 count；dir 与 symbol 必填（symbol 形如 Func / Type / Type.Method，取末段 ident）；file 可选（消歧）；参数面零容忍（ERR|BAD_ARGS）；路径越界 ERR|GO_OUT_OF_ROOT\",\"parameters\":{\"type\":\"object\",\"properties\":{\"dir\":{\"type\":\"string\",\"description\":\"模块或包目录（受控根寻址或绝对路径）\"},\"symbol\":{\"type\":\"string\",\"description\":\"符号名（函数名 / 类型名 / Type.Method）\"},\"file\":{\"type\":\"string\",\"description\":\"可选——消歧文件（受控根寻址或绝对路径）\"}},\"required\":[\"dir\",\"symbol\"]}}," +
                "{\"name\":\"go-patch\",\"platforms\":[\"windows\",\"linux\"],\"description\":\"Go 符号级替换——file 必填；二选一：符号模式 symbol + body（go/parser 定声明起止 → 整段替换）｜替换模式 old + new（old 须全文唯一）；写后返回 changedLines + 写后语法诊断（text）；符号不存在 → ERR|GO_SYMBOL_NOT_FOUND；多处命中 → ERR|GO_SYMBOL_AMBIGUOUS；参数面零容忍（ERR|BAD_ARGS）；路径越界 ERR|GO_OUT_OF_ROOT\",\"parameters\":{\"type\":\"object\",\"properties\":{\"file\":{\"type\":\"string\",\"description\":\".go 文件（受控根寻址或绝对路径）\"},\"symbol\":{\"type\":\"string\",\"description\":\"符号名（函数名 / 类型名 / Type.Method）\"},\"body\":{\"type\":\"string\",\"description\":\"符号模式：替换用的完整声明源码\"},\"old\":{\"type\":\"string\",\"description\":\"替换模式：被替换文本（须全文唯一）\"},\"new\":{\"type\":\"string\",\"description\":\"替换模式：替换文本\"}},\"required\":[\"file\"]}}," +
                "{\"name\":\"go-check\",\"platforms\":[\"windows\",\"linux\"],\"description\":\"Go 语法层诊断——go/parser 逐文件（不解析引用）→ 文件:行:列: 消息 + 错误计数；path 为 .go 文件或目录；count=0 → ok=true；类型 / 引用错误归 go-build；参数面零容忍（ERR|BAD_ARGS）；路径越界 ERR|GO_OUT_OF_ROOT\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\".go 文件或目录（受控根寻址或绝对路径）\"}},\"required\":[\"path\"]}}" +
                "]}";
        }
    }
}
// #MAU_CHECKSUM:SHA256:F9D6E49C3A2C36A1AD6E9FE4EE50DA18E5FFF3AD90DD9B513D4757C60E6366C8
