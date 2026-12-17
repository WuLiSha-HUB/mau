// ═══════════════════════════════════════════════════
// 积木: tools.maucat
// ID:   BRIK-TOOLS-002
// 类别: TOOLS
// 作用: 返回 MauCat 工具组全部工具的 OpenAI 兼容定义 JSON（宿主工具池拼装原料——design-ch4-tools-pool）
// 依赖: 无
// 引用: 无（纯文本常量）
// 原理: GetToolsJson() 返回本组工具定义整包 JSON——改描述只动本文件，mau proj 重建即生效
// 常用: FL_MauCat.GetToolsJson() 自曝调用面（IFlow 接口）
// ═══════════════════════════════════════════════════
namespace Mau.Bricks
{
    /// <summary>
    /// 工具定义积木——MauCat 组工具定义 JSON（OpenAI 兼容拼装原料）
    /// </summary>
    public static class ToolsMaucatBrick
    {
        /// <summary>
        /// 获取本组工具定义 JSON——{"group":"MauCat","tools":[{name,description,parameters}]}
        /// </summary>
        /// <returns>工具定义 JSON 字符串</returns>
        public static string GetToolsJson()
        {
            return "{\"group\":\"MauCat\",\"tools\":[" +
                "{\"name\":\"mau-verify\",\"description\":\"Mau 语料全链检查（词法→解析→验证→分析）——返回诊断（文件:行:错误码:消息）或 OK，零产出；缺参报 ERR|BAD_ARGS，路径越界 / 文件不存在报 PATH_ESCAPE / NOT_FOUND\",\"parameters\":{\"type\":\"object\",\"properties\":{\"file\":{\"type\":\"string\",\"description\":\".mau 文件路径\"}},\"required\":[\"file\"]}}," +
                "{\"name\":\"mau-gen\",\"description\":\"组翻译——.mauproj 组声明 → public/src/<组> 中间产物（验证全组 + BRIKGROUP.cs + FL_*.cs），不编译；缺参报 ERR|BAD_ARGS，路径越界 / 文件不存在报 PATH_ESCAPE / NOT_FOUND\",\"parameters\":{\"type\":\"object\",\"properties\":{\"proj\":{\"type\":\"string\",\"description\":\".mauproj 文件路径\"}},\"required\":[\"proj\"]}}," +
                "{\"name\":\"mau-proj\",\"description\":\"组翻译 + 编译——.mauproj → public/app/Flows/FL_<组>.dll（长耗时；build=true 追加 dotnet build）；缺参报 ERR|BAD_ARGS，路径越界 / 文件不存在报 PATH_ESCAPE / NOT_FOUND\",\"parameters\":{\"type\":\"object\",\"properties\":{\"proj\":{\"type\":\"string\",\"description\":\".mauproj 文件路径\"},\"build\":{\"type\":\"boolean\",\"description\":\"true=翻译后执行 dotnet build\"}},\"required\":[\"proj\"]}}," +
                "{\"name\":\"mau-setup\",\"description\":\"一键部署链执行（SetUp.exe）——prepare 就地自举（build / test / publish / 组翻译 / publish / 宿主自检；唯一版本自增点）/ sync-html 外观层静态资源镜像同步（源区 html → 产物区 + 运行区）/ publish-linux Linux 交叉发布到 public/app-linux（不自增版本）；阻塞至结束并返回 JSON 报告摘要（步明细 / 成败 / 产物）；未知参数报 ERR|BAD_ARGS\",\"parameters\":{\"type\":\"object\",\"properties\":{\"mode\":{\"type\":\"string\",\"description\":\"prepare（默认）| sync-html | publish-linux\"},\"target\":{\"type\":\"string\",\"description\":\"sync-html 运行区目录（可选——缺省从运行中宿主反推）\"},\"report\":{\"type\":\"string\",\"description\":\"报告 JSON 路径（默认仓库根 CatTemp/setup_report.json）\"}},\"required\":[]}}" +
                "]}";
        }
    }
}
// #MAU_CHECKSUM:SHA256:EF850379B245359E840F4C0F88046735CA8474CBFBBABA3ACAF9DC6F8ED30D76
