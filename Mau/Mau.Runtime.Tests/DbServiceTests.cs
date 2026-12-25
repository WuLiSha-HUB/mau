using System;
using System.Collections.Generic;
using System.IO;
using System.Text.Json;
using Mau.Runtime;
using Xunit;

namespace Mau.Runtime.Tests
{
    /// <summary>
    /// 条目库服务测试（A267）——六用例主链 + 追加式落盘 + 聚合取 v 最大 + 坏行出声 + 硬限拒写。
    /// </summary>
    public sealed class DbServiceTests
    {
        /// <summary>
        /// 六用例主链——建库 / 增 / 查 / 读（按 ID）/ 改（v+1，可改标题）/ 删（墓碑保留、ID 不复用）。
        /// </summary>
        [Fact]
        public void SixUseCases_FullChain()
        {
            string root = NewRoot();
            try
            {
                DbService db = new DbService(root);
                Assert.True(db.Create("liba", "").Ok);
                DbResult put = db.Put("liba", "时间back 域类型门禁", "正文一", "");
                Assert.True(put.Ok);
                Assert.Equal(1, ReadInt(put.Data, "id"));
                DbResult query = db.Search("liba", "门禁", 10, 0, "", "");
                Assert.True(query.Ok);
                Assert.Equal(1, ReadInt(query.Data, "total"));
                Assert.Equal(1, ReadInt(query.Data, "matched"));
                Assert.Equal(1, ReadInt(query.Data, "shown"));
                DbResult byId = db.Get("liba", 1, "");
                Assert.True(byId.Ok);
                Assert.Equal("正文一", ReadStr(byId.Data, "body"));
                DbResult update = db.Update("liba", 1, "正文二", null, "");
                Assert.True(update.Ok);
                Assert.Equal(2, ReadInt(update.Data, "v"));
                Assert.Equal("正文二", ReadStr(db.Get("liba", 1, "").Data, "body"));
                DbResult delete = db.Delete("liba", 1, "");
                Assert.True(delete.Ok);
                Assert.Equal(0, ReadInt(db.Search("liba", "", 10, 0, "", "").Data, "total"));
                DbResult gone = db.Get("liba", 1, "");
                Assert.False(gone.Ok);
                Assert.Equal("DB_ENTRY_NOT_FOUND", gone.Code);
                Assert.Equal(4, File.ReadAllLines(EntriesPath(root, "liba")).Length);
            }
            finally
            {
                SafeDelete(root);
            }
        }

        /// <summary>
        /// 100 条写入——行数 = 101（含头行）；查询三数自证（total / matched / shown）。
        /// </summary>
        [Fact]
        public void HundredPuts_AppendOnlyAndCounts()
        {
            string root = NewRoot();
            try
            {
                DbService db = new DbService(root);
                Assert.True(db.Create("bulk", "").Ok);
                for (int i = 1; i <= 100; i = i + 1)
                {
                    DbResult put = db.Put("bulk", "条目" + i.ToString(), "正文" + i.ToString(), "");
                    Assert.True(put.Ok);
                }
                Assert.Equal(101, File.ReadAllLines(EntriesPath(root, "bulk")).Length);
                DbResult all = db.Search("bulk", "", 200, 0, "", "");
                Assert.True(all.Ok);
                Assert.Equal(100, ReadInt(all.Data, "total"));
                Assert.Equal(100, ReadInt(all.Data, "matched"));
                Assert.Equal(100, ReadInt(all.Data, "shown"));
                DbResult page = db.Search("bulk", "", 10, 0, "", "");
                Assert.Equal(10, ReadInt(page.Data, "shown"));
                Assert.Equal(100, ReadInt(page.Data, "matched"));
            }
            finally
            {
                SafeDelete(root);
            }
        }

        /// <summary>
        /// 标题不唯一——同名可并存（各自独立 ID）；改 / 删未命中 ID → DB_ENTRY_NOT_FOUND。
        /// </summary>
        [Fact]
        public void TitleNotUnique_IdIsKey()
        {
            string root = NewRoot();
            try
            {
                DbService db = new DbService(root);
                Assert.True(db.Create("keys", "").Ok);
                Assert.True(db.Put("keys", "同名", "一", "").Ok);
                DbResult dup = db.Put("keys", "同名", "二", "");
                Assert.True(dup.Ok);
                Assert.Equal(2, ReadInt(dup.Data, "id"));
                DbResult upd = db.Update("keys", 99, "正文", null, "");
                Assert.Equal("DB_ENTRY_NOT_FOUND", upd.Code);
                DbResult del = db.Delete("keys", 99, "");
                Assert.Equal("DB_ENTRY_NOT_FOUND", del.Code);
            }
            finally
            {
                SafeDelete(root);
            }
        }

        /// <summary>
        /// 硬限拒写——标题 51 字符 / 正文 50001 字符具名出声；50 与 50000 边界放行。
        /// </summary>
        [Fact]
        public void TooLong_Rejected()
        {
            string root = NewRoot();
            try
            {
                DbService db = new DbService(root);
                Assert.True(db.Create("limits", "").Ok);
                DbResult longTitle = db.Put("limits", new string('标', 51), "正文", "");
                Assert.False(longTitle.Ok);
                Assert.Equal("DB_TITLE_TOO_LONG", longTitle.Code);
                DbResult longBody = db.Put("limits", "标题", new string('文', 50001), "");
                Assert.False(longBody.Ok);
                Assert.Equal("DB_BODY_TOO_LONG", longBody.Code);
                Assert.True(db.Put("limits", new string('标', 50), new string('文', 50000), "").Ok);
            }
            finally
            {
                SafeDelete(root);
            }
        }

        /// <summary>
        /// 坏行出声跳过——手工插入非 JSON 行后查询仍可用，坏行计数进结果（不静默丢弃、不中断全库）。
        /// </summary>
        [Fact]
        public void BadLine_SkippedAndCounted()
        {
            string root = NewRoot();
            try
            {
                DbService db = new DbService(root);
                Assert.True(db.Create("bad", "").Ok);
                Assert.True(db.Put("bad", "好条目", "正文", "").Ok);
                File.AppendAllText(EntriesPath(root, "bad"), "这不是 JSON\n");
                DbResult query = db.Search("bad", "", 10, 0, "", "");
                Assert.True(query.Ok);
                Assert.Equal(1, query.BadLines);
                Assert.Equal(1, ReadInt(query.Data, "total"));
            }
            finally
            {
                SafeDelete(root);
            }
        }

        /// <summary>
        /// 格式不符整库拒绝——头行 fmt 非实现版本 → DB_FORMAT_UNSUPPORTED（不回落空库）。
        /// </summary>
        [Fact]
        public void FormatUnsupported_Rejected()
        {
            string root = NewRoot();
            try
            {
                DbService db = new DbService(root);
                Assert.True(db.Create("fmtlib", "").Ok);
                string path = EntriesPath(root, "fmtlib");
                string[] lines = File.ReadAllLines(path);
                lines[0] = "{\"_\":\"db.entries\",\"fmt\":9,\"lib\":\"fmtlib\"}";
                File.WriteAllLines(path, lines);
                DbResult query = db.Search("fmtlib", "", 10, 0, "", "");
                Assert.False(query.Ok);
                Assert.Equal("DB_FORMAT_UNSUPPORTED", query.Code);
            }
            finally
            {
                SafeDelete(root);
            }
        }

        /// <summary>
        /// 库存在性——未登记库拒绝（不因目录存在而可用）；库名非法拒绝；重复建库出声。
        /// </summary>
        [Fact]
        public void LibGuards()
        {
            string root = NewRoot();
            try
            {
                DbService db = new DbService(root);
                Assert.Equal("DB_LIB_NOT_FOUND", db.Search("nope", "", 10, 0, "", "").Code);
                Assert.Equal("BAD_ARGS", db.Create("A", "").Code);
                Assert.True(db.Create("ok-lib", "").Ok);
                Assert.Equal("DB_LIB_EXISTS", db.Create("ok-lib", "").Code);
                Directory.CreateDirectory(Path.Combine(root, "ghost"));
                Assert.Equal("DB_LIB_NOT_FOUND", db.Search("ghost", "", 10, 0, "", "").Code);
            }
            finally
            {
                SafeDelete(root);
            }
        }

        /// <summary>
        /// ID 不复用——删除后同标题可再建，得到新 ID（墓碑占位不复用）。
        /// </summary>
        [Fact]
        public void IdNotReusedAfterDelete()
        {
            string root = NewRoot();
            try
            {
                DbService db = new DbService(root);
                Assert.True(db.Create("release", "").Ok);
                DbResult first = db.Put("release", "可复用标题", "一", "");
                Assert.True(first.Ok);
                Assert.True(db.Delete("release", 1, "").Ok);
                DbResult second = db.Put("release", "可复用标题", "二", "");
                Assert.True(second.Ok);
                Assert.Equal(2, ReadInt(second.Data, "id"));
                Assert.Equal(1, ReadInt(db.Search("release", "", 10, 0, "", "").Data, "total"));
            }
            finally
            {
                SafeDelete(root);
            }
        }

        /// <summary>
        /// 临时库根——每次测试独立目录。
        /// </summary>
        /// <returns>临时目录绝对路径</returns>
        private static string NewRoot()
        {
            string root = Path.Combine(Path.GetTempPath(), "mau_db_test_" + Guid.NewGuid().ToString("N"));
            Directory.CreateDirectory(root);
            return root;
        }

        /// <summary>
        /// 条目文件路径——库根下 lib/entries.jsonl。
        /// </summary>
        /// <param name="root">库根</param>
        /// <param name="lib">库名</param>
        /// <returns>条目文件绝对路径</returns>
        private static string EntriesPath(string root, string lib)
        {
            return Path.Combine(Path.Combine(root, lib), "entries.jsonl");
        }

        /// <summary>
        /// 读载荷整型字段。
        /// </summary>
        /// <param name="payload">载荷 JSON</param>
        /// <param name="name">字段名</param>
        /// <returns>整型值（缺失 0）</returns>
        private static int ReadInt(string payload, string name)
        {
            using (JsonDocument doc = JsonUtil.ParseStrict(payload, "test.db"))
            {
                return JsonUtil.GetInt(doc.RootElement, name, 0);
            }
        }

        /// <summary>
        /// 读载荷字符串字段。
        /// </summary>
        /// <param name="payload">载荷 JSON</param>
        /// <param name="name">字段名</param>
        /// <returns>字符串值（缺失空串）</returns>
        private static string ReadStr(string payload, string name)
        {
            using (JsonDocument doc = JsonUtil.ParseStrict(payload, "test.db"))
            {
                return JsonUtil.GetStr(doc.RootElement, name, "");
            }
        }

        /// <summary>
        /// 清理临时目录——失败不阻断（临时目录残留可接受）。
        /// </summary>
        /// <param name="dir">目录路径</param>
        private static void SafeDelete(string dir)
        {
            try
            {
                if (Directory.Exists(dir))
                {
                    Directory.Delete(dir, true);
                }
            }
            catch (Exception ex)
            {
                System.Diagnostics.Debug.WriteLine(ex.Message);
            }
        }
        /// <summary>
        /// 口径边界——标题 Trim 后存储、可空、可重名；标题控制字符拒绝。
        /// </summary>
        [Fact]
        public void Contract_TitleRules()
        {
            string root = NewRoot();
            try
            {
                DbService db = new DbService(root);
                Assert.True(db.Create("norm", "").Ok);
                Assert.True(db.Put("norm", "  标题甲  ", "正文一", "").Ok);
                Assert.Equal("标题甲", ReadStr(db.Get("norm", 1, "").Data, "title"));
                Assert.True(db.Put("norm", "标题甲", "正文二", "").Ok);
                Assert.True(db.Put("norm", "", "正文三", "").Ok);
                Assert.Equal("", ReadStr(db.Get("norm", 3, "").Data, "title"));
                DbResult ctrl = db.Put("norm", "标题\n乙", "正文五", "");
                Assert.False(ctrl.Ok);
                Assert.Equal("BAD_ARGS", ctrl.Code);
            }
            finally
            {
                SafeDelete(root);
            }
        }
        /// <summary>
        /// 口径边界——正文纯空白拒、keyword 超长拒、id 非正整数拒、limit 上界拒而下界回落默认。
        /// </summary>
        [Fact]
        public void Contract_ArgumentBounds()
        {
            string root = NewRoot();
            try
            {
                DbService db = new DbService(root);
                Assert.True(db.Create("bounds", "").Ok);
                Assert.True(db.Put("bounds", "条目一", "正文", "").Ok);
                DbResult blank = db.Put("bounds", "条目二", "   ", "");
                Assert.False(blank.Ok);
                Assert.Equal("BAD_ARGS", blank.Code);
                string longKeyword = new string('k', 201);
                DbResult kw = db.Search("bounds", longKeyword, 10, 0, "", "");
                Assert.False(kw.Ok);
                Assert.Equal("BAD_ARGS", kw.Code);
                DbResult idZero = db.Get("bounds", 0, "");
                Assert.Equal("BAD_ARGS", idZero.Code);
                DbResult limitOver = db.Search("bounds", "", 201, 0, "", "");
                Assert.Equal("BAD_ARGS", limitOver.Code);
                DbResult limitZero = db.Search("bounds", "", 0, 0, "", "");
                Assert.True(limitZero.Ok);
                Assert.Equal(1, ReadInt(limitZero.Data, "shown"));
            }
            finally
            {
                SafeDelete(root);
            }
        }
        /// <summary>
        /// 分页与排序——offset 翻页三页自洽（nextOffset 衔接）；超界返回空页；order 非枚举 / offset 负数拒。
        /// </summary>
        [Fact]
        public void QueryPaging_OffsetAndOrder()
        {
            string root = NewRoot();
            try
            {
                DbService db = new DbService(root);
                Assert.True(db.Create("page", "").Ok);
                for (int i = 1; i <= 5; i = i + 1)
                {
                    Assert.True(db.Put("page", "分页" + i.ToString(), "正文" + i.ToString(), "").Ok);
                }
                DbResult p1 = db.Search("page", "", 2, 0, "id", "");
                Assert.Equal(2, ReadInt(p1.Data, "shown"));
                Assert.Equal(0, ReadInt(p1.Data, "offset"));
                Assert.Equal(2, ReadInt(p1.Data, "nextOffset"));
                DbResult p2 = db.Search("page", "", 2, 2, "id", "");
                Assert.Equal(2, ReadInt(p2.Data, "shown"));
                Assert.Equal(4, ReadInt(p2.Data, "nextOffset"));
                DbResult p3 = db.Search("page", "", 2, 4, "id", "");
                Assert.Equal(1, ReadInt(p3.Data, "shown"));
                Assert.Equal(5, ReadInt(p3.Data, "nextOffset"));
                DbResult over = db.Search("page", "", 2, 99, "id", "");
                Assert.True(over.Ok);
                Assert.Equal(0, ReadInt(over.Data, "shown"));
                DbResult badOrder = db.Search("page", "", 2, 0, "kkk", "");
                Assert.Equal("BAD_ARGS", badOrder.Code);
                DbResult negOffset = db.Search("page", "", 2, -1, "updated", "");
                Assert.Equal("BAD_ARGS", negOffset.Code);
            }
            finally
            {
                SafeDelete(root);
            }
        }
        /// <summary>
        /// 检索打分——多词部分命中；标题命中加权；按 score 排序（同分 updatedAt 倒序）；order=updated 回退时间序。
        /// </summary>
        [Fact]
        public void Search_ScoreAndPartialHit()
        {
            string root = NewRoot();
            try
            {
                DbService db = new DbService(root);
                Assert.True(db.Create("sc", "").Ok);
                Assert.True(db.Put("sc", "时间back 域类型门禁", "正文一", "").Ok);
                Assert.True(db.Put("sc", "别的标题", "这里提到门禁在正文", "").Ok);
                Assert.True(db.Put("sc", "门禁与时间", "无关内容", "").Ok);
                DbResult hit = db.Search("sc", "门禁 时间", 10, 0, "", "");
                Assert.True(hit.Ok);
                Assert.Equal(3, ReadInt(hit.Data, "matched"));
                using (JsonDocument doc = JsonUtil.ParseStrict(hit.Data, "test.db"))
                {
                    JsonElement items = doc.RootElement.GetProperty("items");
                    Assert.Equal(3, items.GetArrayLength());
                    Assert.Equal(3, items[0].GetProperty("id").GetInt32());
                    Assert.Equal(4, items[0].GetProperty("score").GetInt32());
                    Assert.Equal(1, items[1].GetProperty("id").GetInt32());
                    Assert.Equal(2, items[2].GetProperty("id").GetInt32());
                    Assert.Equal(1, items[2].GetProperty("score").GetInt32());
                }
                DbResult partial = db.Search("sc", "门禁 不存在的词", 10, 0, "", "");
                Assert.Equal(3, ReadInt(partial.Data, "matched"));
                DbResult byTime = db.Search("sc", "门禁 时间", 10, 0, "updated", "");
                using (JsonDocument doc = JsonUtil.ParseStrict(byTime.Data, "test.db"))
                {
                    JsonElement items = doc.RootElement.GetProperty("items");
                    Assert.Equal(3, items[0].GetProperty("id").GetInt32());
                    Assert.Equal(2, items[1].GetProperty("id").GetInt32());
                    Assert.Equal(1, items[2].GetProperty("id").GetInt32());
                }
            }
            finally
            {
                SafeDelete(root);
            }
        }
        /// <summary>
        /// 管理面——库级明细列出活跃 / 墓碑；删库 confirm 不符拒；未登记拒；删后查询报 NOT_FOUND。
        /// </summary>
        [Fact]
        public void Admin_ListDetailAndDrop()
        {
            string root = NewRoot();
            try
            {
                DbService db = new DbService(root);
                Assert.True(db.Create("admina", "").Ok);
                Assert.True(db.Put("admina", "甲", "正文", "").Ok);
                Assert.True(db.Put("admina", "乙", "正文", "").Ok);
                Assert.True(db.Delete("admina", 2, "").Ok);
                DbResult libs = db.ListLibsDetail("");
                Assert.True(libs.Ok);
                Assert.Contains("admina", libs.Data);
                DbResult wrongConfirm = db.DropLib("admina", "other", "");
                Assert.Equal("BAD_ARGS", wrongConfirm.Code);
                // 确认串精确比对——大小写 / 首尾空白均不构成确认（不可逆动作的保护不被归一化削掉）
                DbResult caseConfirm = db.DropLib("admina", "AdminA", "");
                Assert.Equal("BAD_ARGS", caseConfirm.Code);
                DbResult padConfirm = db.DropLib("admina", " admina ", "");
                Assert.Equal("BAD_ARGS", padConfirm.Code);
                DbResult missing = db.DropLib("nolibx", "nolibx", "");
                Assert.Equal("DB_LIB_NOT_FOUND", missing.Code);
                DbResult drop = db.DropLib("admina", "admina", "");
                Assert.True(drop.Ok);
                DbResult after = db.ListLibsDetail("");
                Assert.DoesNotContain("admina", after.Data);
                DbResult gone = db.Search("admina", "", 10, 0, "", "");
                Assert.Equal("DB_LIB_NOT_FOUND", gone.Code);
            }
            finally
            {
                SafeDelete(root);
            }
        }
        /// <summary>
        /// 向量化——reindex 建向量表后 db-search 融合打分（vector:true）；无向量表时降级纯词通道（vector:false）。
        /// </summary>
        [Fact]
        public void Vector_ReindexAndFusionSearch()
        {
            string root = NewRoot();
            try
            {
                string modelDir = FindModelDir();
                Assert.True(modelDir.Length > 0, "模型目录缺失（assets/models/bge-small-zh-v1.5）");
                EmbeddingService embedding = new EmbeddingService(modelDir, EmbeddingService.DefaultModelId);
                DbService db = new DbService(root, embedding);
                Assert.True(db.Create("vec", "").Ok);
                Assert.True(db.Put("vec", "时间门禁", "域类型门禁的正文说明", "").Ok);
                Assert.True(db.Put("vec", "无关标题", "今天天气很好适合出门散步", "").Ok);
                // 无向量表——降级纯词通道
                DbResult before = db.Search("vec", "门禁", 10, 0, "", "");
                Assert.True(before.Ok);
                Assert.Equal(1, ReadInt(before.Data, "matched"));
                Assert.Contains("\"vector\":false", before.Data);
                // reindex → 向量表落盘
                DbResult reindex = db.Reindex("vec", "");
                Assert.True(reindex.Ok);
                Assert.Equal(2, ReadInt(reindex.Data, "entries"));
                Assert.Equal(512, ReadInt(reindex.Data, "dim"));
                Assert.True(File.Exists(DbVectorStore.VectorPath(Path.Combine(root, "vec"))));
                // 融合检索——vector:true；词命中条目分高
                DbResult after = db.Search("vec", "门禁", 10, 0, "", "");
                Assert.True(after.Ok);
                Assert.Contains("\"vector\":true", after.Data);
                using (JsonDocument doc = JsonUtil.ParseStrict(after.Data, "test.db"))
                {
                    JsonElement items = doc.RootElement.GetProperty("items");
                    Assert.True(items.GetArrayLength() >= 1);
                    Assert.Equal(1, items[0].GetProperty("id").GetInt32());
                }
                // 语义检索——无词命中的查询也能召回（向量通道）
                DbResult semantic = db.Search("vec", "天气晴朗外出", 10, 0, "", "");
                Assert.True(semantic.Ok);
                Assert.Contains("\"vector\":true", semantic.Data);
            }
            finally
            {
                SafeDelete(root);
            }
        }
        /// <summary>
        /// 向量化——模型缺失时 reindex 报 MODEL_NOT_FOUND（不静默成功）。
        /// </summary>
        [Fact]
        public void Vector_ModelMissing_ReindexFails()
        {
            string root = NewRoot();
            try
            {
                EmbeddingService embedding = new EmbeddingService(Path.Combine(root, "no-model"), EmbeddingService.DefaultModelId);
                DbService db = new DbService(root, embedding);
                Assert.True(db.Create("vec2", "").Ok);
                Assert.True(db.Put("vec2", "标题", "正文", "").Ok);
                DbResult reindex = db.Reindex("vec2", "");
                Assert.False(reindex.Ok);
                Assert.Equal("MODEL_NOT_FOUND", reindex.Code);
            }
            finally
            {
                SafeDelete(root);
            }
        }
        /// <summary>
        /// 找仓库根下的模型目录——从测试程序集目录向上找 assets/models/bge-small-zh-v1.5。
        /// </summary>
        /// <returns>模型目录绝对路径；未找到为空串</returns>
        private static string FindModelDir()
        {
            string dir = AppContext.BaseDirectory;
            for (int i = 0; i < 8 && dir.Length > 0; i = i + 1)
            {
                string candidate = Path.Combine(Path.Combine(Path.Combine(dir, "assets"), "models"), EmbeddingService.DefaultModelId);
                if (File.Exists(Path.Combine(candidate, "model.onnx")))
                {
                    return candidate;
                }
                DirectoryInfo parent = Directory.GetParent(dir);
                if (parent == null)
                {
                    break;
                }
                dir = parent.FullName;
            }
            return "";
        }
    }
}
