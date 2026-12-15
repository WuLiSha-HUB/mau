using System;
using System.IO;
using Mau.Development;
using Mau.Runtime;
using Xunit;

namespace Mau.Development.Tests
{
    /// <summary>
    /// cs-* 覆盖缺口 + 补全回归（A463 R1–R4 · A464 ①②③）——预处理符号 / 类型形态 / 扫描面同源 / 语言版本 / 行区间 / 子段替换。
    /// </summary>
    public sealed class BridgeCsGapTests : IDisposable
    {
        /// <summary>
        /// 临时受控根（每条用例自建自清）
        /// </summary>
        private readonly string _root;

        /// <summary>
        /// 编码桥实例（受控根 = 临时目录）
        /// </summary>
        private readonly MauRoslynBridge _bridge;

        /// <summary>
        /// 创建夹具——临时受控根 + 桥
        /// </summary>
        public BridgeCsGapTests()
        {
            _root = Path.Combine(Path.GetTempPath(), "mau_csgap_" + Guid.NewGuid().ToString("N"));
            Directory.CreateDirectory(_root);
            WorkspaceConfig.RootEntry entry = new WorkspaceConfig.RootEntry();
            entry.Id = "tmp";
            entry.Path = _root;
            entry.Writable = true;
            _bridge = new MauRoslynBridge(new WorkspaceConfig.RootEntry[] { entry });
        }

        /// <summary>
        /// 清理——删临时根
        /// </summary>
        public void Dispose()
        {
            try
            {
                if (Directory.Exists(_root))
                {
                    Directory.Delete(_root, true);
                }
            }
            catch (IOException ex)
            {
                Console.WriteLine("[测试清理] 工作区目录删除失败: " + ex.Message);
            }
        }

        /// <summary>
        /// 建最小 csproj 工程——返回 csproj 绝对路径
        /// </summary>
        /// <param name="dir">工程目录</param>
        /// <param name="extraProps">附加 PropertyGroup 条目</param>
        /// <param name="extraItems">附加 ItemGroup 条目</param>
        /// <returns>csproj 绝对路径</returns>
        private static string MakeProject(string dir, string extraProps, string extraItems)
        {
            Directory.CreateDirectory(dir);
            string csproj = Path.Combine(dir, "Probe.csproj");
            string text = "<Project Sdk=\"Microsoft.NET.Sdk\">\n" +
                "  <PropertyGroup>\n" +
                "    <TargetFramework>net10.0</TargetFramework>\n" +
                "    <ImplicitUsings>disable</ImplicitUsings>\n" +
                "    <Nullable>enable</Nullable>\n" +
                extraProps +
                "  </PropertyGroup>\n" +
                (extraItems.Length > 0 ? "  <ItemGroup>\n" + extraItems + "  </ItemGroup>\n" : "") +
                "</Project>\n";
            File.WriteAllText(csproj, text);
            return csproj;
        }

        /// <summary>
        /// 参数 JSON 转义——反斜杠双写
        /// </summary>
        /// <param name="value">路径文本</param>
        /// <returns>转义后文本</returns>
        private static string Esc(string value)
        {
            return value.Replace("\\", "\\\\");
        }

        /// <summary>
        /// R1——#if DEBUG 区成员必须可见（配置缺省 Debug 派生 DEBUG 符号）
        /// </summary>
        [Fact]
        public void DebugRegionMemberIsVisible()
        {
            string dir = Path.Combine(_root, "debug_probe");
            string csproj = MakeProject(dir, "", "");
            File.WriteAllText(Path.Combine(dir, "Probe.cs"),
                "public partial class GapProbe\n{\n#if DEBUG\n    public int DebugOnly()\n    {\n        return 1;\n    }\n#endif\n    public int Always()\n    {\n        return 2;\n    }\n}\n");
            string result;
            _bridge.Invoke("read", "{\"path\":\"" + Esc(csproj) + "\",\"class\":\"GapProbe\",\"member\":\"DebugOnly\"}", out result);
            Assert.StartsWith("{\"ok\":true,\"tool\":\"cs-read\"", result);
            Assert.Contains("DebugOnly", result);
        }

        /// <summary>
        /// R1——csproj DefineConstants 字面符号注入（#if FEATURE_X 区可见）
        /// </summary>
        [Fact]
        public void DefineConstantsSymbolIsInjected()
        {
            string dir = Path.Combine(_root, "define_probe");
            string csproj = MakeProject(dir, "    <DefineConstants>FEATURE_X</DefineConstants>\n", "");
            File.WriteAllText(Path.Combine(dir, "Probe.cs"),
                "public class DefineProbe\n{\n#if FEATURE_X\n    public void FeatureOnly()\n    {\n    }\n#endif\n}\n");
            string result;
            _bridge.Invoke("read", "{\"path\":\"" + Esc(csproj) + "\",\"class\":\"DefineProbe\",\"member\":\"FeatureOnly\"}", out result);
            Assert.StartsWith("{\"ok\":true,\"tool\":\"cs-read\"", result);
        }

        /// <summary>
        /// R4——LangVersion 随项目（latest 下 C# 13 语法不报错）
        /// </summary>
        [Fact]
        public void LangVersionLatestFollowsProject()
        {
            string dir = Path.Combine(_root, "lang_probe");
            string csproj = MakeProject(dir, "    <LangVersion>latest</LangVersion>\n", "");
            File.WriteAllText(Path.Combine(dir, "Probe.cs"),
                "public class LangProbe\n{\n    public int Sum(params System.ReadOnlySpan<int> items)\n    {\n        return items.Length;\n    }\n}\n");
            string result;
            _bridge.Invoke("check", "{\"path\":\"" + Esc(csproj) + "\"}", out result);
            Assert.Contains("\"errors\":0", result);
        }

        /// <summary>
        /// R2——record / interface / enum 可读（cs-read + cs-list）
        /// </summary>
        [Fact]
        public void TypeFormsAreReadable()
        {
            string dir = Path.Combine(_root, "type_probe");
            string csproj = MakeProject(dir, "", "");
            File.WriteAllText(Path.Combine(dir, "Probe.cs"),
                "public record RecProbe\n{\n    public int A { get; init; }\n}\n\npublic interface IProbe\n{\n    int Get();\n}\n\npublic enum EnumProbe\n{\n    One,\n    Two\n}\n");
            string result;
            _bridge.Invoke("read", "{\"path\":\"" + Esc(csproj) + "\",\"class\":\"RecProbe\"}", out result);
            Assert.StartsWith("{\"ok\":true,\"tool\":\"cs-read\"", result);
            Assert.Contains("A", result);
            _bridge.Invoke("read", "{\"path\":\"" + Esc(csproj) + "\",\"class\":\"IProbe\"}", out result);
            Assert.StartsWith("{\"ok\":true,\"tool\":\"cs-read\"", result);
            _bridge.Invoke("list", "{\"path\":\"" + Esc(csproj) + "\",\"class\":\"EnumProbe\"}", out result);
            Assert.StartsWith("{\"ok\":true,\"tool\":\"cs-list\"", result);
            Assert.Contains("One", result);
            _bridge.Invoke("list", "{\"path\":\"" + Esc(csproj) + "\"}", out result);
            Assert.Contains("记录 RecProbe", result);
            Assert.Contains("接口 IProbe", result);
            Assert.Contains("枚举 EnumProbe", result);
        }

        /// <summary>
        /// R3——Compile Remove 生效（扫描面与编译面同源）
        /// </summary>
        [Fact]
        public void CompileRemoveExcludesSource()
        {
            string dir = Path.Combine(_root, "remove_probe");
            string csproj = MakeProject(dir, "", "    <Compile Remove=\"sub/**\" />\n");
            File.WriteAllText(Path.Combine(dir, "Kept.cs"), "public class KeptClass\n{\n}\n");
            Directory.CreateDirectory(Path.Combine(dir, "sub"));
            File.WriteAllText(Path.Combine(dir, "sub", "Removed.cs"), "public class RemovedClass\n{\n}\n");
            string result;
            _bridge.Invoke("list", "{\"path\":\"" + Esc(csproj) + "\"}", out result);
            Assert.Contains("KeptClass", result);
            Assert.DoesNotContain("RemovedClass", result);
        }

        /// <summary>
        /// A464-①——cs-list 成员行带起止行区间（L起-止）
        /// </summary>
        [Fact]
        public void ListMemberLinesCarryEndLine()
        {
            string dir = Path.Combine(_root, "range_probe");
            string csproj = MakeProject(dir, "", "");
            File.WriteAllText(Path.Combine(dir, "Probe.cs"),
                "public class RangeProbe\n{\n    public void M()\n    {\n        int x = 1;\n    }\n}\n");
            string result;
            _bridge.Invoke("list", "{\"path\":\"" + Esc(csproj) + "\",\"class\":\"RangeProbe\"}", out result);
            Assert.Contains("// L3-6", result);
            Assert.Contains("L1-7", result);
        }

        /// <summary>
        /// A464-②——cs-patch 子段替换（old/new 方法体内唯一）
        /// </summary>
        [Fact]
        public void PatchSubSegmentReplaces()
        {
            string dir = Path.Combine(_root, "patch_probe");
            string csproj = MakeProject(dir, "", "");
            string sourceFile = Path.Combine(dir, "Probe.cs");
            File.WriteAllText(sourceFile,
                "public class PatchProbe\n{\n    public string Get()\n    {\n        return \"old\";\n    }\n}\n");
            string result;
            _bridge.Invoke("patch", "{\"path\":\"" + Esc(csproj) + "\",\"class\":\"PatchProbe\",\"method\":\"Get\",\"old\":\"\\\"old\\\"\",\"new\":\"\\\"new\\\"\"}", out result);
            Assert.StartsWith("{\"ok\":true,\"tool\":\"cs-patch\"", result);
            Assert.Contains("\"new\"", File.ReadAllText(sourceFile));
            _bridge.Invoke("patch", "{\"path\":\"" + Esc(csproj) + "\",\"class\":\"PatchProbe\",\"method\":\"Get\",\"old\":\"NoSuchText\",\"new\":\"x\"}", out result);
            Assert.Contains("ANCHOR_NOT_FOUND", result);
        }

        /// <summary>
        /// A464-②——cs-patch 子段替换多处命中一律拒绝（不静默取首处）
        /// </summary>
        [Fact]
        public void PatchSubSegmentAmbiguousRejected()
        {
            string dir = Path.Combine(_root, "patch_amb_probe");
            string csproj = MakeProject(dir, "", "");
            File.WriteAllText(Path.Combine(dir, "Probe.cs"),
                "public class PatchAmbProbe\n{\n    public int M()\n    {\n        int a = dup;\n        int b = dup;\n        return a + b;\n    }\n}\n");
            string result;
            _bridge.Invoke("patch", "{\"path\":\"" + Esc(csproj) + "\",\"class\":\"PatchAmbProbe\",\"method\":\"M\",\"old\":\"dup\",\"new\":\"x\"}", out result);
            Assert.Contains("ANCHOR_AMBIGUOUS", result);
        }

        /// <summary>
        /// A464-③——cs-read start/end 行区间切片
        /// </summary>
        [Fact]
        public void ReadRangeSlicesLines()
        {
            string dir = Path.Combine(_root, "slice_probe");
            string csproj = MakeProject(dir, "", "");
            File.WriteAllText(Path.Combine(dir, "Probe.cs"),
                "public class SliceProbe\n{\n    public void M()\n    {\n        int x = 1;\n        int y = 2;\n    }\n}\n");
            string result;
            _bridge.Invoke("read", "{\"path\":\"" + Esc(csproj) + "\",\"class\":\"SliceProbe\",\"start\":5,\"end\":6}", out result);
            Assert.Contains("int x = 1;", result);
            Assert.Contains("int y = 2;", result);
            Assert.DoesNotContain("public void M()", result);
            Assert.Contains("\"start\":5", result);
            Assert.Contains("\"end\":6", result);
        }
    }
}
