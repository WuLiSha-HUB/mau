using System;

namespace Mau.Runtime
{
    /// <summary>
    /// 二进制文件异常——文本读门禁拒绝时抛出（text-* 读工具捕获并映射为 ERR|BINARY_FILE）。
    /// </summary>
    public sealed class BinaryFileException : Exception
    {
        /// <summary>
        /// 构造二进制文件异常
        /// </summary>
        /// <param name="message">错误消息（含 NUL 字节占比与路径）</param>
        public BinaryFileException(string message) : base(message)
        {
        }
    }
}
