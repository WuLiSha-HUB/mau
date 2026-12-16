using System;
using System.Collections.Generic;
using System.Reflection;
using CatHome4.Admin;
using Xunit;

namespace CatHome4.Core.Tests
{
    /// <summary>
    /// cat.cfg 字段规格表一致性哨兵（A466）——表 ↔ CatCfgData 属性 / 展示 / 可用清单同源。
    /// </summary>
    public class AdminCatCfgFieldSpecTests
    {
        /// <summary>
        /// 字段规格表 ↔ CatCfgData 可写属性一一对应（Id / Running / Port 三身份/运行态属性除外）。
        /// </summary>
        [Fact]
        public void CatCfgFields_MatchesCatCfgDataProperties()
        {
            string[] excluded = new string[] { "Id", "Running", "Port" };
            PropertyInfo[] props = typeof(CatHostService.CatCfgData).GetProperties(BindingFlags.Public | BindingFlags.Instance);
            List<string> propNames = new List<string>();
            for (int i = 0; i < props.Length; i = i + 1)
            {
                bool skip = false;
                for (int j = 0; j < excluded.Length; j = j + 1)
                {
                    if (props[i].Name == excluded[j])
                    {
                        skip = true;
                    }
                }
                if (skip == false)
                {
                    propNames.Add(props[i].Name);
                }
            }
            Assert.Equal(propNames.Count, CatHostService.CatCfgFields.Length);
            for (int i = 0; i < CatHostService.CatCfgFields.Length; i = i + 1)
            {
                string specName = CatHostService.CatCfgFields[i].Name;
                bool hit = false;
                for (int j = 0; j < propNames.Count; j = j + 1)
                {
                    if (string.Equals(propNames[j], specName, StringComparison.OrdinalIgnoreCase))
                    {
                        hit = true;
                    }
                }
                Assert.True(hit, "规格表字段在 CatCfgData 无对应属性: " + specName);
            }
        }

        /// <summary>
        /// FormatCatCfg 输出覆盖表内全部字段（含 autoRetryOnError）。
        /// </summary>
        [Fact]
        public void FormatCatCfg_ListsAllFieldSpecs()
        {
            CatHostService.CatCfgData cfg = new CatHostService.CatCfgData();
            string text = CatHostService.FormatCatCfg("t1", cfg);
            for (int i = 0; i < CatHostService.CatCfgFields.Length; i = i + 1)
            {
                string name = CatHostService.CatCfgFields[i].Name;
                Assert.Contains("  " + name + "=", text);
            }
            Assert.Contains("  autoRetryOnError=", text);
        }

        /// <summary>
        /// 可用字段清单 = 规格表字段名 / 连接（派生一致）。
        /// </summary>
        [Fact]
        public void CatCfgFieldNamesText_DerivedFromTable()
        {
            string expected = "";
            for (int i = 0; i < CatHostService.CatCfgFields.Length; i = i + 1)
            {
                if (i > 0)
                {
                    expected = expected + "/";
                }
                expected = expected + CatHostService.CatCfgFields[i].Name;
            }
            Assert.Equal(expected, CatHostService.CatCfgFieldNamesText());
            Assert.Contains("autoRetryOnError", CatHostService.CatCfgFieldNamesText());
        }

        /// <summary>
        /// set 分派表——autoRetryOnError 可写（true 置位 + applied 文案）。
        /// </summary>
        [Fact]
        public void FindCatCfgField_AutoRetryOnError_WriteApplies()
        {
            CatHostService.CatCfgFieldSpec spec = CatHostService.FindCatCfgField("autoRetryOnError");
            Assert.NotNull(spec);
            CatHostService.CatCfgData cfg = new CatHostService.CatCfgData();
            string error;
            string applied = spec.Write(cfg, "true", "t1", out error);
            Assert.Equal("", error);
            Assert.True(cfg.AutoRetryOnError);
            Assert.Equal("autoRetryOnError=true", applied);
        }

        /// <summary>
        /// 每条规格的读/写委托非空（表结构完整性）。
        /// </summary>
        [Fact]
        public void CatCfgFields_AllSpecsHaveDelegates()
        {
            for (int i = 0; i < CatHostService.CatCfgFields.Length; i = i + 1)
            {
                Assert.NotNull(CatHostService.CatCfgFields[i].Name);
                Assert.NotNull(CatHostService.CatCfgFields[i].Read);
                Assert.NotNull(CatHostService.CatCfgFields[i].Write);
            }
        }
    }
}
