using System;
using System.IO;
using Xunit;

namespace Mau.Runtime.Tests
{
    /// <summary>
    /// 文本读二进制门测试——ReadTextAuto / ReadLinesAuto 对含 NUL 字节文件抛 BinaryFileException；文本文件照常可读。
    /// </summary>
    public sealed class TextBinaryGateTests
    {
        /// <summary>
        /// 含 NUL 字节的二进制文件——ReadTextAuto / ReadLinesAuto 均抛 BinaryFileException。
        /// </summary>
        [Fact]
        public void BinaryFile_Rejected_ByAutoReads()
        {
            string baseDir = Path.Combine(Path.GetTempPath(), "mau_binary_gate_" + Guid.NewGuid().ToString("N"));
            string rw = Path.Combine(baseDir, "rw");
            Directory.CreateDirectory(rw);
            try
            {
                byte[] data = new byte[] { (byte)'#', (byte)'k', (byte)'\n', 0, 0, 0, 1, 2 };
                File.WriteAllBytes(Path.Combine(rw, "map_base.bin"), data);
                FileSystemService fs = new FileSystemService(
                    new WorkspaceConfig.RootEntry[] { new WorkspaceConfig.RootEntry() { Id = "rw", Path = rw, Writable = true } },
                    Path.Combine(rw, "recycle"));
                Assert.Throws<BinaryFileException>(() => fs.ReadTextAuto("rw:map_base.bin"));
                Assert.Throws<BinaryFileException>(() => fs.ReadLinesAuto("rw:map_base.bin", 1, 20));
            }
            finally
            {
                TryDelete(baseDir);
            }
        }

        /// <summary>
        /// 文本文件——ReadTextAuto / ReadLinesAuto 正常返回（门不误伤）。
        /// </summary>
        [Fact]
        public void TextFile_Allowed_ByAutoReads()
        {
            string baseDir = Path.Combine(Path.GetTempPath(), "mau_binary_gate_" + Guid.NewGuid().ToString("N"));
            string rw = Path.Combine(baseDir, "rw");
            Directory.CreateDirectory(rw);
            try
            {
                File.WriteAllText(Path.Combine(rw, "a.txt"), "l1\nl2\nl3\n", new System.Text.UTF8Encoding(false));
                FileSystemService fs = new FileSystemService(
                    new WorkspaceConfig.RootEntry[] { new WorkspaceConfig.RootEntry() { Id = "rw", Path = rw, Writable = true } },
                    Path.Combine(rw, "recycle"));
                Assert.Equal("l1\nl2\nl3\n", fs.ReadTextAuto("rw:a.txt"));
                Assert.Equal("1: l1\n2: l2", fs.ReadLinesAuto("rw:a.txt", 1, 2));
            }
            finally
            {
                TryDelete(baseDir);
            }
        }

        /// <summary>
        /// 尽力删除临时目录——不掩盖断言结果
        /// </summary>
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
