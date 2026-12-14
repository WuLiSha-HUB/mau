using System;
using System.Threading.Tasks;
using System.IO;
using System.Text.Json;
using Microsoft.AspNetCore.Http;
using CatHome4.Platform;
using Mau.Runtime;

namespace CatHome4.Admin
{
    /// <summary>
    /// 对话路径定位分部——reply 文本内可达路径的「在文件管理器中定位」（A453 · design-ch4-chat-paths.md）。
    /// 只定位不执行：不运行目标文件（不引入 ShellExecute 执行面）。
    /// 端点双端注册：主端口（console 面）+ 每猫对话页（RegisterChatPageRoutes）。
    /// </summary>
    internal static partial class AdminService
    {
        /// <summary>
        /// 定位端点——POST /api/v1/paths/reveal（body: {"path":"…"}"）。
        /// 重校验：受控根归属 + 重解析点边界 + 存在性——前端标注结果不作授权依据（不可信输入）。
        /// </summary>
        /// <param name="ctx">HTTP 上下文</param>
        /// <returns>200 已定位 / 400 参数非法 / 403 根外 / 404 不存在 / 501 平台不支持</returns>
        internal static async Task<IResult> HandlePathsReveal(HttpContext ctx)
        {
            string path = await ReadPathField(ctx);
            if (path.Length == 0)
            {
                return Results.Json(new { ok = false, code = "BAD_ARGS" }, statusCode: 400);
            }
            WorkspaceConfig ws = null;
            DataBox.TryResolve<WorkspaceConfig>(out ws);
            if (ws == null || ws.Roots == null || ws.Roots.Length == 0)
            {
                LogStore.Add("CatHome4", 2, "路径定位失败：工作区配置不可用", "CHAT");
                return Results.Json(new { ok = false, code = "NO_WORKSPACE" }, statusCode: 500);
            }
            // 复用唯一路径归一化实现（含根归属 + 重解析点边界）
            // 回收站基底——语义对齐 Program.Resolve.WorkspaceRecycleRoot（数据根在根内且可写 → 数据根；否则首个可写根；兜底数据根）
            // 🔴 构造期对回收站走写语义（FileSystemService 构造内 Resolve(recycleRoot, true)）——基底必须可写：
            //    直接拼 _dataRoot\Data 会落在只读 data 根内（T30 第二层：端点恒 403 OUT_OF_ROOT）
            string recycleBase = "";
            for (int i = 0; i < ws.Roots.Length; i = i + 1)
            {
                WorkspaceConfig.RootEntry rootEntry = ws.Roots[i];
                if (rootEntry.Writable && string.Equals(rootEntry.Path, _dataRoot, StringComparison.OrdinalIgnoreCase))
                {
                    recycleBase = rootEntry.Path;
                    break;
                }
            }
            if (recycleBase.Length == 0)
            {
                for (int i = 0; i < ws.Roots.Length; i = i + 1)
                {
                    if (ws.Roots[i].Writable)
                    {
                        recycleBase = ws.Roots[i].Path;
                        break;
                    }
                }
            }
            if (recycleBase.Length == 0)
            {
                recycleBase = _dataRoot;
            }
            string recycleRoot = Path.Combine(recycleBase, "CatTemp", "fs_recycle");
            string full = "";
            try
            {
                FileSystemService fs = new FileSystemService(ws.Roots, recycleRoot);
                full = fs.Resolve(path, false);
            }
            catch (UnauthorizedAccessException ex)
            {
                LogStore.Add("CatHome4", 1, "路径定位拒绝（根外）：" + path + " | " + ex.Message, "CHAT");
                return Results.Json(new { ok = false, code = "OUT_OF_ROOT" }, statusCode: 403);
            }
            catch (ArgumentException)
            {
                return Results.Json(new { ok = false, code = "BAD_ARGS" }, statusCode: 400);
            }
            catch (IOException ex)
            {
                LogStore.Add("CatHome4", 2, "路径定位解析失败：" + path + " | " + ex.Message, "CHAT");
                return Results.Json(new { ok = false, code = "BAD_PATH" }, statusCode: 400);
            }
            if (!File.Exists(full) && !Directory.Exists(full))
            {
                return Results.Json(new { ok = false, code = "NOT_FOUND" }, statusCode: 404);
            }
            if (!PlatformServices.ShellLauncher.RevealPath(full))
            {
                return Results.Json(new { ok = false, code = "REVEAL_UNSUPPORTED" }, statusCode: 501);
            }
            LogStore.Add("CatHome4", 1, "路径定位：" + full, "CHAT");
            return Results.Json(new { ok = true, path = full });
        }

        /// <summary>
        /// 读取请求体 path 字段——防御式（非 JSON / 缺字段 / 非字符串一律空串）。
        /// </summary>
        /// <param name="ctx">HTTP 上下文</param>
        /// <returns>路径原文（空串 = 参数非法）</returns>
        private static async Task<string> ReadPathField(HttpContext ctx)
        {
            string raw = "";
            try
            {
                raw = await ReadBodyText(ctx);
            }
            catch (Exception ex)
            {
                LogStore.Add("CatHome4", 2, "路径定位请求读取失败：" + ex.Message, "CHAT");
                return "";
            }
            if (raw.Length == 0)
            {
                return "";
            }
            try
            {
                using (JsonDocument doc = JsonDocument.Parse(raw))
                {
                    JsonElement root = doc.RootElement;
                    if (root.ValueKind != JsonValueKind.Object)
                    {
                        return "";
                    }
                    JsonElement value;
                    if (!root.TryGetProperty("path", out value))
                    {
                        return "";
                    }
                    if (value.ValueKind != JsonValueKind.String)
                    {
                        return "";
                    }
                    string text = value.GetString();
                    return text == null ? "" : text.Trim();
                }
            }
            catch (JsonException)
            {
                return "";
            }
        }
    }
}
