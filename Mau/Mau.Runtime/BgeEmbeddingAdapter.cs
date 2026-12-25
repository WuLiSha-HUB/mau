using System;
using System.Collections.Generic;
using System.IO;
using System.Text.Json;
using Microsoft.ML.OnnxRuntime;
using Microsoft.ML.OnnxRuntime.Tensors;
using Microsoft.ML.Tokenizers;

namespace Mau.Runtime
{
    /// <summary>
    /// BGE 中文嵌入适配器——ONNX Runtime 加载 + WordPiece 分词 + CLS 池化 + L2 归一化。
    /// 三坑封装（design-ch4-db.md §12.2）：输入名与数量按模型元数据（有无 token_type_ids，不硬编码）·
    /// 池化方式（BGE = CLS 首 token）· 指令前缀（查询侧专用——文档侧不加，两侧混用会静默降质）。
    /// </summary>
    public sealed class BgeEmbeddingAdapter : IDisposable
    {
        /// <summary>BGE 中文查询侧指令前缀。</summary>
        public const string QueryInstruction = "为这个句子生成表示以用于检索相关文章：";

        /// <summary>最大 token 数（超出截断——BGE 训练长度 512）。</summary>
        public const int MaxTokens = 512;

        /// <summary>ONNX 推理会话。</summary>
        private readonly InferenceSession _session;

        /// <summary>WordPiece 分词器。</summary>
        private readonly BertTokenizer _tokenizer;

        /// <summary>模型标识。</summary>
        private readonly string _modelId;

        /// <summary>向量维度（读自 config.json）。</summary>
        private readonly int _dimension;

        /// <summary>输入 id 名。</summary>
        private readonly string _inputIdsName;

        /// <summary>注意力掩码输入名。</summary>
        private readonly string _attentionMaskName;

        /// <summary>类型 id 输入名（模型无该输入时为空串）。</summary>
        private readonly string _tokenTypeIdsName;

        /// <summary>输入是否含 token_type_ids。</summary>
        private readonly bool _hasTokenTypeIds;

        /// <summary>
        /// 构造——加载 ONNX 会话与分词器。
        /// </summary>
        /// <param name="modelDir">模型目录绝对路径。</param>
        /// <param name="modelId">模型标识。</param>
        public BgeEmbeddingAdapter(string modelDir, string modelId)
        {
            _modelId = modelId;
            string modelPath = Path.Combine(modelDir, "model.onnx");
            string vocabPath = Path.Combine(modelDir, "vocab.txt");

            _session = new InferenceSession(modelPath);

            BertOptions options = new BertOptions();
            options.LowerCaseBeforeTokenization = true;
            options.IndividuallyTokenizeCjk = true;
            options.ApplyBasicTokenization = true;
            options.RemoveNonSpacingMarks = false;
            _tokenizer = BertTokenizer.Create(vocabPath, options);

            _inputIdsName = "";
            _attentionMaskName = "";
            _tokenTypeIdsName = "";
            _hasTokenTypeIds = false;
            foreach (string name in _session.InputMetadata.Keys)
            {
                if (name == "input_ids")
                {
                    _inputIdsName = name;
                    continue;
                }
                if (name == "attention_mask")
                {
                    _attentionMaskName = name;
                    continue;
                }
                if (name == "token_type_ids")
                {
                    _tokenTypeIdsName = name;
                    _hasTokenTypeIds = true;
                }
            }
            if (_inputIdsName.Length == 0 || _attentionMaskName.Length == 0)
            {
                throw new InvalidDataException("模型输入面不符预期——缺 input_ids 或 attention_mask。实际输入: " + string.Join(", ", _session.InputMetadata.Keys));
            }

            _dimension = ReadDimension(Path.Combine(modelDir, "config.json"));
        }

        /// <summary>模型标识——写入向量记录，作为换模型时的失效判据。</summary>
        public string ModelId
        {
            get { return _modelId; }
        }

        /// <summary>向量维度。</summary>
        public int Dimension
        {
            get { return _dimension; }
        }

        /// <summary>
        /// 批量嵌入。
        /// </summary>
        /// <param name="texts">待嵌入文本。</param>
        /// <param name="isQuery">true = 查询侧（加指令前缀）；false = 文档侧（不加）。</param>
        /// <returns>与 texts 同序的 L2 归一化向量。</returns>
        public float[][] Embed(string[] texts, bool isQuery)
        {
            float[][] vectors = new float[texts.Length][];
            for (int i = 0; i < texts.Length; i = i + 1)
            {
                string text = texts[i];
                if (isQuery)
                {
                    text = QueryInstruction + text;
                }
                vectors[i] = EmbedOne(text);
            }
            return vectors;
        }

        /// <summary>
        /// 释放会话——适配器实例持有原生推理资源，用完即弃。
        /// </summary>
        public void Dispose()
        {
            _session.Dispose();
        }

        /// <summary>
        /// 单文本嵌入——分词 → 前向 → CLS 池化 → L2 归一化。
        /// </summary>
        /// <param name="text">文本（调用方已处理指令前缀）。</param>
        /// <returns>归一化向量。</returns>
        private float[] EmbedOne(string text)
        {
            IReadOnlyList<int> encoded = _tokenizer.EncodeToIds(text, true, true, true);
            int tokenCount = encoded.Count;
            if (tokenCount > MaxTokens)
            {
                tokenCount = MaxTokens;
            }
            DenseTensor<long> inputIds = new DenseTensor<long>(new int[] { 1, tokenCount });
            DenseTensor<long> attentionMask = new DenseTensor<long>(new int[] { 1, tokenCount });
            DenseTensor<long> tokenTypeIds = new DenseTensor<long>(new int[] { 1, tokenCount });
            for (int i = 0; i < tokenCount; i = i + 1)
            {
                inputIds[0, i] = encoded[i];
                attentionMask[0, i] = 1;
                tokenTypeIds[0, i] = 0;
            }
            List<NamedOnnxValue> inputs = new List<NamedOnnxValue>();
            inputs.Add(NamedOnnxValue.CreateFromTensor<long>(_inputIdsName, inputIds));
            inputs.Add(NamedOnnxValue.CreateFromTensor<long>(_attentionMaskName, attentionMask));
            if (_hasTokenTypeIds)
            {
                inputs.Add(NamedOnnxValue.CreateFromTensor<long>(_tokenTypeIdsName, tokenTypeIds));
            }

            using (IDisposableReadOnlyCollection<DisposableNamedOnnxValue> outputs = _session.Run(inputs))
            {
                Tensor<float> hidden = outputs[0].AsTensor<float>();
                float[] vector = new float[_dimension];
                for (int d = 0; d < _dimension; d = d + 1)
                {
                    vector[d] = hidden[0, 0, d];
                }
                Normalize(vector);
                return vector;
            }
        }

        /// <summary>
        /// L2 归一化（原地）——归一化后余弦相似度 = 点积。
        /// </summary>
        /// <param name="vector">待归一化向量。</param>
        private static void Normalize(float[] vector)
        {
            double sum = 0;
            for (int i = 0; i < vector.Length; i = i + 1)
            {
                sum = sum + (vector[i] * vector[i]);
            }
            double norm = Math.Sqrt(sum);
            if (norm <= 0)
            {
                return;
            }
            for (int i = 0; i < vector.Length; i = i + 1)
            {
                vector[i] = (float)(vector[i] / norm);
            }
        }

        /// <summary>
        /// 读向量维度——config.json 的 hidden_size（缺则 dim）。
        /// </summary>
        /// <param name="configPath">配置文件路径。</param>
        /// <returns>向量维度。</returns>
        private static int ReadDimension(string configPath)
        {
            string json = File.ReadAllText(configPath);
            using (JsonDocument doc = JsonDocument.Parse(json))
            {
                JsonElement root = doc.RootElement;
                JsonElement value;
                if (root.TryGetProperty("hidden_size", out value))
                {
                    return value.GetInt32();
                }
                if (root.TryGetProperty("dim", out value))
                {
                    return value.GetInt32();
                }
            }
            throw new InvalidDataException("config.json 缺少 hidden_size / dim——无法确定向量维度: " + configPath);
        }
    }
}
