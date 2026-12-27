# bge_embed.py —— BGE 嵌入子进程（接入 Go 侧 DbService 向量通道）
# 用法：python bge_embed.py --model <模型目录>   （stdin 读 JSON 请求 → stdout 写 JSON 响应）
# 请求：{"isQuery": bool, "texts": ["..."]}  响应：{"ok": true, "dim": 512, "vectors": [[...]]}
# 对齐 C# BgeEmbeddingAdapter：WordPiece 分词（小写 / CJK 单字 / 标点切分）· CLS 池化 · L2 归一化；
# 查询侧加指令前缀（文档侧不加 —— 两侧混用会静默降质）。

import argparse
import json
import os
import sys
import unicodedata

import numpy as np
import onnxruntime as ort

QUERY_INSTRUCTION = "为这个句子生成表示以用于检索相关文章："
MAX_TOKENS = 512
MAX_INPUT_CHARS_PER_WORD = 100


def load_vocab(path):
    vocab = {}
    with open(path, "r", encoding="utf-8") as handle:
        for index, line in enumerate(handle):
            vocab[line.rstrip("\n")] = index
    return vocab


def is_whitespace(ch):
    if ch in (" ", "\t", "\n", "\r"):
        return True
    return unicodedata.category(ch) == "Zs"


def is_control(ch):
    if ch in ("\t", "\n", "\r"):
        return False
    return unicodedata.category(ch).startswith("C")


def is_punctuation(ch):
    code = ord(ch)
    if (33 <= code <= 47) or (58 <= code <= 64) or (91 <= code <= 96) or (123 <= code <= 126):
        return True
    return unicodedata.category(ch).startswith("P")


def is_cjk(ch):
    code = ord(ch)
    return (
        (0x4E00 <= code <= 0x9FFF)
        or (0x3400 <= code <= 0x4DBF)
        or (0x20000 <= code <= 0x2A6DF)
        or (0x2A700 <= code <= 0x2B73F)
        or (0x2B740 <= code <= 0x2B81F)
        or (0x2B820 <= code <= 0x2CEAF)
        or (0xF900 <= code <= 0xFAFF)
        or (0x2F800 <= code <= 0x2FA1F)
    )


def basic_tokenize(text):
    text = text.lower()
    cleaned = []
    for ch in text:
        if ch == "\u0000" or ch == "\ufffd" or is_control(ch):
            continue
        cleaned.append(" " if is_whitespace(ch) else ch)
    text = "".join(cleaned)
    tokens = []
    for piece in text.split(" "):
        if not piece:
            continue
        current = []
        for ch in piece:
            if is_cjk(ch):
                if current:
                    tokens.append("".join(current))
                    current = []
                tokens.append(ch)
            elif is_punctuation(ch):
                if current:
                    tokens.append("".join(current))
                    current = []
                tokens.append(ch)
            else:
                current.append(ch)
        if current:
            tokens.append("".join(current))
    return tokens


def wordpiece(token, vocab):
    if len(token) > MAX_INPUT_CHARS_PER_WORD:
        return [vocab["[UNK]"]]
    if token in vocab:
        return [vocab[token]]
    ids = []
    start = 0
    length = len(token)
    while start < length:
        end = length
        found = None
        while start < end:
            sub = token[start:end]
            if start > 0:
                sub = "##" + sub
            if sub in vocab:
                found = vocab[sub]
                break
            end -= 1
        if found is None:
            return [vocab["[UNK]"]]
        ids.append(found)
        start = end
    return ids


def encode(text, vocab):
    ids = [vocab["[CLS]"]]
    for token in basic_tokenize(text):
        ids.extend(wordpiece(token, vocab))
    ids.append(vocab["[SEP]"])
    if len(ids) > MAX_TOKENS:
        ids = ids[:MAX_TOKENS]
    return ids


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--model", required=True)
    args = parser.parse_args()
    try:
        request = json.loads(sys.stdin.read())
        texts = request.get("texts") or []
        is_query = bool(request.get("isQuery"))
        vocab = load_vocab(os.path.join(args.model, "vocab.txt"))
        session = ort.InferenceSession(
            os.path.join(args.model, "model.onnx"),
            providers=["CPUExecutionProvider"],
        )
        input_names = [item.name for item in session.get_inputs()]
        vectors = []
        dim = 0
        for text in texts:
            if is_query:
                text = QUERY_INSTRUCTION + text
            ids = encode(text, vocab)
            arr = np.array([ids], dtype=np.int64)
            feeds = {"input_ids": arr, "attention_mask": np.ones_like(arr)}
            if "token_type_ids" in input_names:
                feeds["token_type_ids"] = np.zeros_like(arr)
            hidden = session.run(None, feeds)[0]
            vec = hidden[0][0].astype(np.float32)
            norm = float(np.linalg.norm(vec))
            if norm > 0:
                vec = vec / norm
            dim = int(vec.shape[0])
            vectors.append([float(x) for x in vec])
        print(json.dumps({"ok": True, "dim": dim, "vectors": vectors}))
    except Exception as exc:  # noqa: BLE001
        print(json.dumps({"ok": False, "error": str(exc)}))


if __name__ == "__main__":
    main()
