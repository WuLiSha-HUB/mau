using System;
using System.Collections.Generic;
using System.IO;
using System.Text;

namespace Mau.Runtime
{
    /// <summary>
    /// 向量表落盘与读回——库旁边 derived/vectors.bin（定长二进制：文件头 + 行）。
    /// 头内带 model_id 与 dim：不匹配即视为不可用（降级 + 出声，禁止静默混用两种模型的向量）。
    /// 派生件与库本体绑定：随库目录走（删库入 _trash 一并带走）。
    /// </summary>
    public static class DbVectorStore
    {
        /// <summary>文件头标识——读回时校验，防误读他物。</summary>
        public const string Magic = "CH4VEC1";

        /// <summary>派生件目录名（库目录下）。</summary>
        public const string DerivedDir = "derived";

        /// <summary>向量表文件名。</summary>
        public const string VectorFile = "vectors.bin";

        /// <summary>
        /// 向量表路径——&lt;库目录&gt;/derived/vectors.bin。
        /// </summary>
        /// <param name="libDir">库目录绝对路径。</param>
        /// <returns>向量表绝对路径。</returns>
        public static string VectorPath(string libDir)
        {
            return Path.Combine(Path.Combine(libDir, DerivedDir), VectorFile);
        }

        /// <summary>
        /// 覆写落盘向量表。
        /// </summary>
        /// <param name="libDir">库目录绝对路径。</param>
        /// <param name="table">向量表。</param>
        /// <returns>落盘文件绝对路径。</returns>
        public static string Write(string libDir, DbVectorTable table)
        {
            string path = VectorPath(libDir);
            Directory.CreateDirectory(Path.GetDirectoryName(path));
            using (FileStream stream = new FileStream(path, FileMode.Create, FileAccess.Write))
            {
                using (BinaryWriter writer = new BinaryWriter(stream, Encoding.UTF8))
                {
                    writer.Write(Magic);
                    writer.Write(table.ModelId);
                    writer.Write(table.Dimension);
                    writer.Write(table.Rows.Count);
                    for (int i = 0; i < table.Rows.Count; i = i + 1)
                    {
                        DbVectorRow row = table.Rows[i];
                        writer.Write(row.Id);
                        writer.Write(row.Hash);
                        for (int j = 0; j < table.Dimension; j = j + 1)
                        {
                            writer.Write(row.Vector[j]);
                        }
                    }
                }
            }
            return path;
        }

        /// <summary>
        /// 读回向量表。
        /// </summary>
        /// <param name="libDir">库目录绝对路径。</param>
        /// <returns>向量表；文件不存在返回 null（调用方据此降级）。</returns>
        /// <exception cref="InvalidDataException">文件头不可解析 / 头不符 / 长度与头不一致——索引损坏一律具名出声。</exception>
        public static DbVectorTable? Read(string libDir)
        {
            string path = VectorPath(libDir);
            if (!File.Exists(path))
            {
                return null;
            }
            try
            {
                return ReadCore(path);
            }
            catch (FormatException ex)
            {
                throw new InvalidDataException("向量表文件头不可解析: " + ex.Message + " | " + path);
            }
            catch (EndOfStreamException ex)
            {
                throw new InvalidDataException("向量表文件被截断: " + ex.Message + " | " + path);
            }
        }

        /// <summary>
        /// 读回向量表主体——文件头 + 行。
        /// </summary>
        /// <param name="path">向量表文件绝对路径。</param>
        /// <returns>向量表。</returns>
        /// <exception cref="InvalidDataException">文件头不符 / 头非法 / 长度与头不一致。</exception>
        private static DbVectorTable ReadCore(string path)
        {
            using (FileStream stream = new FileStream(path, FileMode.Open, FileAccess.Read))
            {
                using (BinaryReader reader = new BinaryReader(stream, Encoding.UTF8))
                {
                    string magic = reader.ReadString();
                    if (magic != Magic)
                    {
                        throw new InvalidDataException("向量表文件头不符（期望 " + Magic + "，实为 " + magic + "）: " + path);
                    }
                    DbVectorTable table = new DbVectorTable();
                    table.ModelId = reader.ReadString();
                    table.Dimension = reader.ReadInt32();
                    int count = reader.ReadInt32();
                    if (table.Dimension < 0 || count < 0 || (count > 0 && table.Dimension <= 0))
                    {
                        throw new InvalidDataException("向量表头非法（dim = " + table.Dimension.ToString() + "，count = " + count.ToString() + "）: " + path);
                    }
                    table.Rows = new List<DbVectorRow>();
                    for (int i = 0; i < count; i = i + 1)
                    {
                        DbVectorRow row = new DbVectorRow();
                        row.Id = reader.ReadInt32();
                        row.Hash = reader.ReadString();
                        row.Vector = new float[table.Dimension];
                        for (int j = 0; j < table.Dimension; j = j + 1)
                        {
                            row.Vector[j] = reader.ReadSingle();
                        }
                        table.Rows.Add(row);
                    }
                    if (stream.Position != stream.Length)
                    {
                        throw new InvalidDataException("向量表尾部有多余字节（位置 " + stream.Position.ToString() + " / 长度 " + stream.Length.ToString() + "）: " + path);
                    }
                    return table;
                }
            }
        }
    }

    /// <summary>
    /// 向量表——模型标识 + 维度 + 行集（行序与条目无关，按 Id 匹配）。
    /// </summary>
    public sealed class DbVectorTable
    {
        /// <summary>模型标识（换模型失效判据）。</summary>
        public string ModelId = "";

        /// <summary>向量维度。</summary>
        public int Dimension;

        /// <summary>行集。</summary>
        public List<DbVectorRow> Rows = new List<DbVectorRow>();
    }

    /// <summary>
    /// 向量表单行——条目 ID + 内容哈希 + 归一化向量。
    /// </summary>
    public sealed class DbVectorRow
    {
        /// <summary>条目 ID。</summary>
        public int Id;

        /// <summary>条目内容哈希（body 的 SHA256 前 16 位——内容变即失效）。</summary>
        public string Hash = "";

        /// <summary>L2 归一化向量。</summary>
        public float[] Vector = new float[0];
    }
}
