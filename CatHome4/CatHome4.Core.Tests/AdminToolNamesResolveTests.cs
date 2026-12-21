using System;
using System.Collections.Generic;
using CatHome4.Admin;
using Mau.Runtime;
using Xunit;

namespace CatHome4.Core.Tests
{
    /// <summary>
    /// 工具名单解析测试（A481）——空名单 = 零工具；"*" = 全量；特权按口径并入。
    /// 全局静态面（ToolRegistry）参与——归串行集合，防与其余用例互踩。
    /// </summary>
    [Collection("GlobalToolState")]
    public class AdminToolNamesResolveTests
    {
        /// <summary>
        /// 灌入测试注册表——2 个可配置工具 + 1 个特权工具。
        /// </summary>
        private static void SeedRegistry()
        {
            ToolSpec[] specs = new ToolSpec[]
            {
                new ToolSpec("t-alpha", "alpha", "{}"),
                new ToolSpec("t-beta", "beta", "{}"),
                new ToolSpec("t-priv", "priv", "{}")
            };
            Dictionary<string, bool> privileged = new Dictionary<string, bool>();
            privileged["t-priv"] = true;
            CH4.ToolRegistry.Init(specs, null, privileged);
        }

        /// <summary>空名单 → 零工具（不再兜底全量）。</summary>
        [Fact]
        public void ResolveConfigurableNames_Empty_ZeroTools()
        {
            SeedRegistry();
            string[] names = AdminService.ResolveConfigurableNames("");
            Assert.Empty(names);
        }

        /// <summary>空名单 + 默认会话口径 → 仅特权工具并入。</summary>
        [Fact]
        public void ResolveToolNames_Empty_DefaultSession_PrivilegedOnly()
        {
            SeedRegistry();
            string[] names = AdminService.ResolveToolNames("", true);
            Assert.Single(names);
            Assert.Equal("t-priv", names[0]);
        }

        /// <summary>"*" → 全量（去特权）。</summary>
        [Fact]
        public void ResolveConfigurableNames_Star_Full()
        {
            SeedRegistry();
            string[] names = AdminService.ResolveConfigurableNames("*");
            Assert.Equal(2, names.Length);
            Assert.Contains("t-alpha", names);
            Assert.Contains("t-beta", names);
        }

        /// <summary>全非法名 → 零工具。</summary>
        [Fact]
        public void ResolveConfigurableNames_AllInvalid_ZeroTools()
        {
            SeedRegistry();
            string[] names = AdminService.ResolveConfigurableNames("not-a-tool");
            Assert.Empty(names);
        }

        /// <summary>声明面裁剪——空名单非默认会话 → 空工具面（无保底）。</summary>
        [Fact]
        public void FilterToolSpecs_EmptyNames_ZeroTools()
        {
            SeedRegistry();
            ToolSpec[] specs = AdminService.FilterToolSpecs(new string[0], false);
            Assert.Empty(specs);
        }

        /// <summary>声明面裁剪——空名单默认会话 → 仅特权工具。</summary>
        [Fact]
        public void FilterToolSpecs_EmptyNames_DefaultSession_PrivilegedOnly()
        {
            SeedRegistry();
            ToolSpec[] specs = AdminService.FilterToolSpecs(new string[0], true);
            Assert.Single(specs);
            Assert.Equal("t-priv", specs[0].Name);
        }
    }
}
