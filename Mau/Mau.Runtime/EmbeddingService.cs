using System;
using System.IO;

namespace Mau.Runtime
{
    /// <summary>
    /// 嵌入服务——模型目录解析 + 懒加载适配器 + 统一 Embed 入口（design-ch4-db.md §12.2）。
    /// 模型缺失 / 加载失败不抛：TryEmbed 返回 false + error（调用方据此降级并出声）。
    /// </summary>
    public sealed class EmbeddingService
    {
        /// <summary>默认模型标识（bge-small-zh-v1.5——CH4 必要组件）。</summary>
        public const string DefaultModelId = "bge-small-zh-v1.5";

        /// <summary>模型必需件（缺任一即不可用）。</summary>
        private static readonly string[] RequiredFiles = new string[] { "model.onnx", "tokenizer.json", "vocab.txt", "config.json" };

        /// <summary>模型目录绝对路径。</summary>
        private readonly string _modelDir;

        /// <summary>模型标识。</summary>
        private readonly string _modelId;

        /// <summary>懒加载的适配器（null = 未加载）。</summary>
        private BgeEmbeddingAdapter? _adapter;

        /// <summary>加载锁。</summary>
        private readonly object _gate;

        /// <summary>
        /// 构造——只记路径，不加载模型（首次 Embed 时懒加载）。
        /// </summary>
        /// <param name="modelDir">模型目录绝对路径。</param>
        /// <param name="modelId">模型标识（空 = 默认 bge-small-zh-v1.5）。</param>
        public EmbeddingService(string modelDir, string modelId)
        {
            _modelDir = modelDir;
            _modelId = (modelId == null || modelId.Length == 0) ? DefaultModelId : modelId;
            _gate = new object();
        }

        /// <summary>模型标识。</summary>
        public string ModelId
        {
            get { return _modelId; }
        }

        /// <summary>模型目录绝对路径。</summary>
        public string ModelDir
        {
            get { return _modelDir; }
        }

        /// <summary>
        /// 模型必需件是否齐备（不加载模型，只查文件存在性）。
        /// </summary>
        /// <returns>true = 四件齐备</returns>
        public bool IsAvailable
        {
            get
            {
                for (int i = 0; i < RequiredFiles.Length; i = i + 1)
                {
                    if (!File.Exists(Path.Combine(_modelDir, RequiredFiles[i])))
                    {
                        return false;
                    }
                }
                return true;
            }
        }

        /// <summary>
        /// 批量嵌入——懒加载适配器；失败不抛（error 给出原因）。
        /// </summary>
        /// <param name="texts">待嵌入文本。</param>
        /// <param name="isQuery">true = 查询侧（加指令前缀）；false = 文档侧。</param>
        /// <param name="vectors">输出：与 texts 同序的 L2 归一化向量（失败为空数组）。</param>
        /// <param name="error">输出：失败原因（成功为空串）。</param>
        /// <returns>true = 成功</returns>
        public bool TryEmbed(string[] texts, bool isQuery, out float[][] vectors, out string error)
        {
            vectors = new float[0][];
            error = "";
            BgeEmbeddingAdapter? adapter = EnsureAdapter(out error);
            if (adapter == null)
            {
                return false;
            }
            try
            {
                vectors = adapter.Embed(texts, isQuery);
                return true;
            }
            catch (Exception ex)
            {
                error = "嵌入推理失败: " + ex.GetType().Name + ": " + ex.Message;
                return false;
            }
        }

        /// <summary>
        /// 取适配器——懒加载（锁保护）；加载失败返回 null 并给 error。
        /// </summary>
        /// <param name="error">输出：失败原因。</param>
        /// <returns>适配器或 null</returns>
        private BgeEmbeddingAdapter? EnsureAdapter(out string error)
        {
            error = "";
            lock (_gate)
            {
                if (_adapter != null)
                {
                    return _adapter;
                }
                for (int i = 0; i < RequiredFiles.Length; i = i + 1)
                {
                    if (!File.Exists(Path.Combine(_modelDir, RequiredFiles[i])))
                    {
                        error = "模型文件缺失（" + RequiredFiles[i] + "）: " + _modelDir;
                        return null;
                    }
                }
                try
                {
                    _adapter = new BgeEmbeddingAdapter(_modelDir, _modelId);
                    return _adapter;
                }
                catch (Exception ex)
                {
                    error = "模型加载失败: " + ex.GetType().Name + ": " + ex.Message;
                    return null;
                }
            }
        }
    }
}
