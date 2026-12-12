using System;
using System.IO;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using Mau.Runtime;

namespace CH4
{
    /// <summary>
    /// 会话图片固化缓存（A451）——图片首次进入前文时把源图字节复制到会话目录 images/（内容寻址），
    /// 前文引用改指副本：源图此后被覆盖重写，前文展开出的 base64 也不再变化（LLM 前缀缓存稳定）。
    /// 生命周期随会话——session.new / session clear 删除整个目录；不进旧会话归档。
    /// </summary>
    internal static class SessionImageCache
    {
        /// <summary>缓存子目录名——会话目录下（与 &lt;id&gt;.jsonl 同级）</summary>
        private const string DirectoryName = "images";

        /// <summary>哈希前缀长度——sha256 前 16 位十六进制（与 chat-images 缓存区同口径）</summary>
        private const int HashPrefixLength = 16;

        /// <summary>
        /// 固化一组图片引用——返回改写后的 ImagesJson（逐条：本地绝对路径 → 副本路径；http(s) URL / 空串 / 源图不可读原样保留）。
        /// 幂等：副本已存在（同内容同哈希）直接复用，不重复写；已在缓存目录内的引用原样返回。
        /// </summary>
        /// <param name="imagesJson">引用 JSON 数组（图片绝对路径 / http(s) URL）</param>
        /// <param name="sessionDir">会话目录（空 = 不固化，原样返回）</param>
        /// <returns>改写后的 ImagesJson（无改动时 = 原串）</returns>
        internal static string Materialize(string imagesJson, string sessionDir)
        {
            if (imagesJson == null || imagesJson.Length == 0 || sessionDir == null || sessionDir.Length == 0)
            {
                return imagesJson;
            }
            string cacheDir;
            try
            {
                cacheDir = Path.Combine(sessionDir, DirectoryName);
            }
            catch (Exception ex)
            {
                LogStore.Add("CatHome4", 2, "图片固化目录解析失败（原引用保留）: " + ex.Message, "IMAGE");
                return imagesJson;
            }
            string[] paths;
            try
            {
                using (JsonDocument doc = JsonUtil.ParseStrict(imagesJson))
                {
                    if (doc.RootElement.ValueKind != JsonValueKind.Array)
                    {
                        return imagesJson;
                    }
                    int count = doc.RootElement.GetArrayLength();
                    paths = new string[count];
                    for (int i = 0; i < count; i = i + 1)
                    {
                        JsonElement el = doc.RootElement[i];
                        if (el.ValueKind == JsonValueKind.String)
                        {
                            string? value = el.GetString();
                            paths[i] = value == null ? "" : value;
                        }
                        else
                        {
                            paths[i] = "";
                        }
                    }
                }
            }
            catch (Exception ex)
            {
                LogStore.Add("CatHome4", 2, "图片引用解析失败（原引用保留）: " + ex.Message, "IMAGE");
                return imagesJson;
            }
            bool changed = false;
            for (int i = 0; i < paths.Length; i = i + 1)
            {
                string rewritten = MaterializeOne(paths[i], cacheDir);
                if (!string.Equals(rewritten, paths[i], StringComparison.Ordinal))
                {
                    paths[i] = rewritten;
                    changed = true;
                }
            }
            if (!changed)
            {
                return imagesJson;
            }
            return JsonUtil.Array(paths);
        }

        /// <summary>
        /// 清空会话图片缓存——会话生命周期终点调用（session.new / session clear）。
        /// </summary>
        /// <param name="sessionDir">会话目录</param>
        internal static void Clear(string sessionDir)
        {
            if (sessionDir == null || sessionDir.Length == 0)
            {
                return;
            }
            string cacheDir;
            try
            {
                cacheDir = Path.Combine(sessionDir, DirectoryName);
            }
            catch (Exception ex)
            {
                LogStore.Add("CatHome4", 2, "图片缓存目录解析失败（跳过清理）: " + ex.Message, "IMAGE");
                return;
            }
            try
            {
                if (Directory.Exists(cacheDir))
                {
                    Directory.Delete(cacheDir, true);
                    LogStore.Add("CatHome4", 1, "会话图片缓存已清空: " + cacheDir, "IMAGE");
                }
            }
            catch (Exception ex)
            {
                LogStore.Add("CatHome4", 2, "会话图片缓存清理失败: " + cacheDir + " | " + ex.Message, "IMAGE");
            }
        }

        /// <summary>
        /// 单图固化——返回副本路径；不满足固化条件（URL / 空 / 已在缓存目录内 / 源图不可读）原样返回。
        /// </summary>
        /// <param name="path">源图路径</param>
        /// <param name="cacheDir">缓存目录</param>
        /// <returns>副本路径或原路径</returns>
        private static string MaterializeOne(string path, string cacheDir)
        {
            if (path == null || path.Length == 0)
            {
                return "";
            }
            if (path.StartsWith("http://", StringComparison.OrdinalIgnoreCase) || path.StartsWith("https://", StringComparison.OrdinalIgnoreCase))
            {
                return path;
            }
            // 已固化（幂等）——缓存目录内的引用直接复用
            if (IsUnderDirectory(path, cacheDir))
            {
                return path;
            }
            byte[] bytes;
            try
            {
                if (!File.Exists(path))
                {
                    // 源图不在——原样保留，让展开面报 IMAGE_NOT_FOUND（失败可见，不静默改写引用）
                    return path;
                }
                bytes = File.ReadAllBytes(path);
            }
            catch (Exception ex)
            {
                LogStore.Add("CatHome4", 2, "图片固化读取失败（原引用保留）: " + path + " | " + ex.Message, "IMAGE");
                return path;
            }
            string dest = Path.Combine(cacheDir, HashPrefix(bytes) + Path.GetExtension(path).ToLowerInvariant());
            try
            {
                if (!File.Exists(dest))
                {
                    Directory.CreateDirectory(cacheDir);
                    File.WriteAllBytes(dest, bytes);
                }
            }
            catch (Exception ex)
            {
                LogStore.Add("CatHome4", 2, "图片固化写入失败（原引用保留）: " + dest + " | " + ex.Message, "IMAGE");
                return path;
            }
            return dest;
        }

        /// <summary>路径是否落在指定目录内——带分隔符边界（兄弟目录不误判）</summary>
        /// <param name="path">待判路径</param>
        /// <param name="dir">目标目录</param>
        /// <returns>true=在目录内</returns>
        private static bool IsUnderDirectory(string path, string dir)
        {
            try
            {
                string full = Path.GetFullPath(path);
                string root = Path.GetFullPath(dir);
                if (!root.EndsWith(Path.DirectorySeparatorChar.ToString(), StringComparison.Ordinal))
                {
                    root = root + Path.DirectorySeparatorChar;
                }
                return full.StartsWith(root, StringComparison.OrdinalIgnoreCase);
            }
            catch (Exception)
            {
                return false;
            }
        }

        /// <summary>内容哈希——sha256 前 16 位小写十六进制（与 chat-images 缓存区同口径）</summary>
        /// <param name="bytes">图片字节</param>
        /// <returns>16 字符十六进制串</returns>
        private static string HashPrefix(byte[] bytes)
        {
            byte[] hash = SHA256.HashData(bytes);
            StringBuilder sb = new StringBuilder(HashPrefixLength);
            for (int i = 0; i < HashPrefixLength / 2; i = i + 1)
            {
                sb.Append(hash[i].ToString("x2"));
            }
            return sb.ToString();
        }
    }
}
