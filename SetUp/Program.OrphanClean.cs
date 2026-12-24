using System;
using System.Collections.Generic;
using System.IO;

namespace SetUp
{
    /// <summary>
    /// Program 分部——步4 孤儿清理（A494）：组翻译增量指纹要求保留未变组产物，清理从「整删目录」改为「按组全集清理」。
    /// </summary>
    public static partial class Program
    {
        /// <summary>
        /// 步4 孤儿清理（A494）——按组全集清理产物区，代替整删 public/app 与 public/src。
        /// 三面：public/app 除 Flows 外全清（includeAppArea 时——宿主发布区由步5 publish 重建）；
        /// public/src 非全集组目录与散文件删；public/app/Flows 中不在全集的 FL_&lt;组&gt;.* 删。
        /// </summary>
        /// <param name="repoRoot">仓库根</param>
        /// <param name="groupBuilds">组全集（[projRel, groupName]）</param>
        /// <param name="includeAppArea">true=清 public/app 非 Flows 区（prepare）；false=只清 Flows 与 src（publish-linux）</param>
        /// <returns>清理摘要（各面计数）</returns>
        private static string CleanOrphanArtifacts(string repoRoot, List<string[]> groupBuilds, bool includeAppArea)
        {
            HashSet<string> keep = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
            for (int i = 0; i < groupBuilds.Count; i = i + 1)
            {
                keep.Add(groupBuilds[i][1]);
            }

            // [面1] public/app 除 Flows 外全清——宿主发布区每轮由步5 publish 重建，无残留语义不变
            int appCount = 0;
            string appDir = Path.Combine(repoRoot, "public", "app");
            if (includeAppArea && Directory.Exists(appDir))
            {
                string[] entries = Directory.GetFileSystemEntries(appDir);
                for (int i = 0; i < entries.Length; i = i + 1)
                {
                    if (string.Equals(Path.GetFileName(entries[i]), "Flows", StringComparison.OrdinalIgnoreCase) && Directory.Exists(entries[i]))
                    {
                        continue;
                    }
                    if (Directory.Exists(entries[i]))
                    {
                        Directory.Delete(entries[i], true);
                    }
                    else
                    {
                        File.Delete(entries[i]);
                    }
                    appCount = appCount + 1;
                }
            }

            // [面2] public/src 非全集组目录 + 根散文件删
            int srcCount = 0;
            string srcDir = Path.Combine(repoRoot, "public", "src");
            if (Directory.Exists(srcDir))
            {
                string[] dirs = Directory.GetDirectories(srcDir);
                for (int i = 0; i < dirs.Length; i = i + 1)
                {
                    if (keep.Contains(Path.GetFileName(dirs[i])))
                    {
                        continue;
                    }
                    Directory.Delete(dirs[i], true);
                    srcCount = srcCount + 1;
                }
                string[] files = Directory.GetFiles(srcDir);
                for (int i = 0; i < files.Length; i = i + 1)
                {
                    File.Delete(files[i]);
                    srcCount = srcCount + 1;
                }
            }

            // [面3] public/app/Flows 孤儿——FL_<组>.* 组名不在全集即删（退役组 dll / 非 FL_ 残留一并删）
            int flowCount = 0;
            string flowsDir = Path.Combine(repoRoot, "public", "app", "Flows");
            if (Directory.Exists(flowsDir))
            {
                string[] flowEntries = Directory.GetFileSystemEntries(flowsDir);
                for (int i = 0; i < flowEntries.Length; i = i + 1)
                {
                    string name = Path.GetFileName(flowEntries[i]);
                    bool keepIt = false;
                    if (name.StartsWith("FL_", StringComparison.Ordinal))
                    {
                        string rest = name.Substring(3);
                        int dot = rest.IndexOf('.');
                        string groupName = dot > 0 ? rest.Substring(0, dot) : rest;
                        keepIt = keep.Contains(groupName);
                    }
                    if (keepIt)
                    {
                        continue;
                    }
                    if (Directory.Exists(flowEntries[i]))
                    {
                        Directory.Delete(flowEntries[i], true);
                    }
                    else
                    {
                        File.Delete(flowEntries[i]);
                    }
                    flowCount = flowCount + 1;
                }
            }

            return "app " + appCount + " 项 / src " + srcCount + " 项 / Flows 孤儿 " + flowCount + " 项";
        }
    }
}
