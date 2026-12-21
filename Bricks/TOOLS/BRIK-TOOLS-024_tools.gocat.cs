// BRIK-TOOLS-024 —— 工具定义积木（GoCat）
// 积木: tools.gocat
// ID:   BRIK-TOOLS-024
// 类别: TOOLS
// 作用: 返回 GoCat 工具组全部工具（go-* 四件——Go 编译 / 跑测 / 静态检查 / 格式门禁）的 OpenAI 兼容定义 JSON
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
                "{\"name\":\"go-test\",\"platforms\":[\"windows\",\"linux\"],\"description\":\"Go 跑测——在 dir 模块目录执行 go test；filter 传 -run；count1=true 强制 -count=1（绕过缓存）；verbose=true 加 -v；args 原样追加（空=默认 ./...）；回执含 cached 标记（(cached) = 缓存命中非未执行）；参数面零容忍（ERR|BAD_ARGS）；路径越界 ERR|GO_OUT_OF_ROOT；工具链未配置 ERR|GO_PATH_UNSET；版本不一致 ERR|GO_VERSION_MISMATCH\",\"parameters\":{\"type\":\"object\",\"properties\":{\"dir\":{\"type\":\"string\",\"description\":\"模块目录（受控根寻址 <根id>:<相对> 或绝对路径）\"},\"filter\":{\"type\":\"string\",\"description\":\"用例过滤（-run 的值）\"},\"count1\":{\"type\":\"boolean\",\"description\":\"true=强制 -count=1（绕过测试缓存）\"},\"verbose\":{\"type\":\"boolean\",\"description\":\"true=加 -v\"},\"args\":{\"type\":\"string\",\"description\":\"附加参数（原样追加；空=默认 ./...）\"}},\"required\":[\"dir\"]}}," +
                "{\"name\":\"go-vet\",\"platforms\":[\"windows\",\"linux\"],\"description\":\"Go 官方静态检查——在 dir 模块目录执行 go vet（前置门禁位，不替代 go-build）；args 原样追加（空=等价 ./...）；参数面零容忍（ERR|BAD_ARGS）；路径越界 ERR|GO_OUT_OF_ROOT；工具链未配置 ERR|GO_PATH_UNSET；版本不一致 ERR|GO_VERSION_MISMATCH\",\"parameters\":{\"type\":\"object\",\"properties\":{\"dir\":{\"type\":\"string\",\"description\":\"模块目录（受控根寻址 <根id>:<相对> 或绝对路径）\"},\"args\":{\"type\":\"string\",\"description\":\"附加参数（原样追加；空=默认 ./...）\"}},\"required\":[\"dir\"]}}," +
                "{\"name\":\"go-fmt\",\"platforms\":[\"windows\",\"linux\"],\"description\":\"Go 格式门禁——gofmt（唯一形态）；mode=check（默认）干跑：gofmt -l 列出未格式化文件、零写入；mode=apply 写盘：gofmt -w；path 为目标文件或目录；dir 为工作目录（空=path 所在目录）；参数面零容忍（ERR|BAD_ARGS）；路径越界 ERR|GO_OUT_OF_ROOT；工具链未配置 ERR|GO_PATH_UNSET；版本不一致 ERR|GO_VERSION_MISMATCH\",\"parameters\":{\"type\":\"object\",\"properties\":{\"path\":{\"type\":\"string\",\"description\":\"目标路径（.go 文件或目录；受控根寻址或绝对路径）\"},\"mode\":{\"type\":\"string\",\"description\":\"check（默认，干跑，零写入）/ apply（写盘）\"},\"dir\":{\"type\":\"string\",\"description\":\"工作目录（可空=path 所在目录）\"},\"args\":{\"type\":\"string\",\"description\":\"附加参数（原样追加到 gofmt 之后）\"}},\"required\":[\"path\"]}}" +
                "]}";
        }
    }
}
// #MAU_CHECKSUM:SHA256:772014B7FD5D32185E575ECF02CDF275495328FD3CE1974EE4F29F0578B7A648
