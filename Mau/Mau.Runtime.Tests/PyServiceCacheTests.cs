using System;
using System.IO;
using Xunit;

namespace Mau.Runtime.Tests
{
    /// <summary>
    /// PyService 执行缓存根测试（A477）——启动建、残留清理后重建、Dispose 删除。
    /// </summary>
    public sealed class PyServiceCacheTests
    {
        /// <summary>构造即建缓存根（&lt;mau&gt;/tools/py/pyrun_cache），Dispose 删除。</summary>
        [Fact]
        public void Ctor_CreatesCacheRoot_Dispose_RemovesIt()
        {
            string baseDir = Path.Combine(Path.GetTempPath(), "mau_py_cache_" + Guid.NewGuid().ToString("N"));
            string pyDir = Path.Combine(baseDir, "tools", "py");
            Directory.CreateDirectory(pyDir);
            string cacheRoot = Path.Combine(pyDir, "pyrun_cache");
            try
            {
                WorkspaceConfig.RootEntry[] entries = new WorkspaceConfig.RootEntry[]
                {
                    new WorkspaceConfig.RootEntry() { Id = "mau", Path = baseDir, Writable = true }
                };
                PyService service = new PyService(entries);
                Assert.True(Directory.Exists(cacheRoot));
                service.Dispose();
                Assert.False(Directory.Exists(cacheRoot));
            }
            finally
            {
                TryDelete(baseDir);
            }
        }

        /// <summary>启动时清掉上次残留的缓存目录并重建（异常退出残留一并清）。</summary>
        [Fact]
        public void Ctor_ClearsLeftoverCacheDir_ThenRecreates()
        {
            string baseDir = Path.Combine(Path.GetTempPath(), "mau_py_cache_" + Guid.NewGuid().ToString("N"));
            string pyDir = Path.Combine(baseDir, "tools", "py");
            string cacheRoot = Path.Combine(pyDir, "pyrun_cache");
            Directory.CreateDirectory(cacheRoot);
            File.WriteAllText(Path.Combine(cacheRoot, "leftover.txt"), "stale");
            try
            {
                WorkspaceConfig.RootEntry[] entries = new WorkspaceConfig.RootEntry[]
                {
                    new WorkspaceConfig.RootEntry() { Id = "mau", Path = baseDir, Writable = true }
                };
                PyService service = new PyService(entries);
                Assert.True(Directory.Exists(cacheRoot));
                Assert.False(File.Exists(Path.Combine(cacheRoot, "leftover.txt")));
                service.Dispose();
            }
            finally
            {
                TryDelete(baseDir);
            }
        }

        /// <summary>尽力删除临时目录——不掩盖断言结果。</summary>
        /// <param name="dir">临时目录</param>
        private static void TryDelete(string dir)
        {
            try
            {
                Directory.Delete(dir, true);
            }
            catch (Exception ex)
            {
                // 清理尽力而为
                Console.WriteLine("[测试清理] 临时目录删除失败: " + ex.Message);
            }
        }
    }
}
