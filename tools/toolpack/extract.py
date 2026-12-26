#!/usr/bin/env python3
"""从 ref-harness 抓包抽取八家 tools schema → host/toolpack/toolpacks.json。

只读抓包、只写产物；产物 = 嵌入二进制的工具包数据（Mau ToolSpec 形态：name / description / parameters）。
各家 system / 计费头 / 身份头 / 环境块 / reminder / 扩展字段一律不收入——只留 tools 声明。

用法：
  python tools/toolpack/extract.py                # 默认读 <repo>/raw/ref-harness/local/captures
  python tools/toolpack/extract.py --check        # 只比对现有产物是否与抓包一致（不写）
  python tools/toolpack/extract.py --out <path>   # 自定义产物路径
"""
import argparse
import glob
import json
import os
import re
import sys

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
DEFAULT_CAPTURES = os.path.join(REPO, "raw", "ref-harness", "local", "captures")
DEFAULT_OUT = os.path.join(REPO, "host", "toolpack", "toolpacks.json")

# 八家 → 抓包样本（glob 相对 captures 根）＋展示名＋备注（数字以样本实读为准）。
PACKS = [
    {
        "id": "claude-code",
        "name": "Claude Code CLI",
        "short": "claude-code",
        "sample": "claude-code-real/005_*_messages.body.json",
        "kind": "anthropic",
        "note": "15 件（interactive 005 全集，含 AskUserQuestion；print 002 为 14 件——无 AskUserQuestion）。"
                "只含 tools 声明；system 3 段 / 环境块 / reminder / quota 探针未收入。",
    },
    {
        "id": "codex-cli",
        "name": "Codex CLI",
        "short": "codex-cli",
        "sample": "codex-cli-ok/001_*_responses.body.json",
        "kind": "responses",
        "note": "顶层 8 条 → 展开 14 件：4 function + 3 namespace（message_user 1 / multi_agent_v1 5 / goals 3）"
                "+ web_search 1 原生。namespace 拍平为 <ns>__<name>；web_search 原为 "
                "{type:web_search, external_web_access:false}（无 schema）→ 合成空参 function。",
    },
    {
        "id": "dsh",
        "name": "deepseek-harness",
        "short": "dsh",
        "sample": "dsh-headless-1/001_*_messages.body.json",
        "kind": "anthropic",
        "note": "24 件（headless 0.2.2-rc.5）。桌面端 002 为 33 件（多 9 件桌面 UI 工具）未收入。"
                "dsh_session_log / dsh_plugin_packages 扩展字段未收入；system 未收入。",
    },
    {
        "id": "workbuddy-cli",
        "name": "WorkBuddy CLI",
        "short": "workbuddy-cli",
        "sample": "workbuddy-cli-1/001_*_other.body.json",
        "kind": "openai",
        "note": "23 件（OpenAI chat function 形态）。system 17,683 字 / memory reminder 未收入。",
    },
    {
        "id": "workbuddy-desktop",
        "name": "WorkBuddy 桌面端",
        "short": "workbuddy-desktop",
        "sample": "workbuddy-desktop-2/900_*_chatcmpl.body.json",
        "kind": "openai",
        "note": "25 件（桌面端首轮主请求 900）。标题请求 899 / system 35,937 字 / user-context 未收入。",
    },
    {
        "id": "codex-app",
        "name": "Codex app",
        "short": "codex-app",
        "sample": "codexapp-1/002_*_responses.body.json",
        "kind": "responses-additional",
        "note": "additional_tools 3 namespace → 拍平 12 件（functions 5 含 custom exec / clock 1 / collaboration 6）；"
                "顶层 tools 空（原样）。developer 4 条 / 标题请求未收入。"
                "＋ 手动补 2 件（update_plan / web_search——按 Codex 真机 schema 口径补，非抓包原样）。",
    },
    {
        "id": "claude-desktop",
        "name": "Claude Desktop（无工具面）",
        "short": "claude-desktop",
        "sample": "claude-desktop-2/002_*_cldapi.body.json",
        "kind": "none",
        "note": "本地 claude.ai 代面页无工具面（上游请求只有 messages/model/stream）；真实 claude.ai 网页未取证。",
    },
    {
        "id": "antigravity",
        "name": "Antigravity",
        "short": "antigravity",
        "sample": "agy-upstream-6/0506_v1internal_streamGenerateContent.json",
        "kind": "gemini",
        "note": "functionDeclarations 10 件；type 大写→小写、数值字符串→数字（E §15.10：18100 11133 触发链）。"
                "systemInstruction 未收入。",
    },
]

# JSON Schema 里会以字符串出现的数值约束键（Antigravity conv_schema 同口径）。
# EXTRA_TOOLS 是手动补件（非抓包原样）——抓包样本里没有、但对侧真机有 / Mau 本地执行需要参数化的工具。
# 来源（ref-harness/codex-26.1215.2850.0/app/resources/codex.exe 字符串）：
#   update_plan —— Codex tools.handlers.plan.rs：description 原句 + explanation / plan[step,status]
#                  （status ∈ pending / in_progress / completed；至多一个 in_progress）
#   web_search  —— Codex 真机是 server-side 原生工具（无参）；Mau 本地执行要走 Search 面 → 合成 {query} 参数
EXTRA_TOOLS = {
    "codex-app": [
        {
            "name": "update_plan",
            "description": (
                "Updates the task plan.\n"
                "Provide an optional explanation and a list of plan items, each with a step and status.\n"
                "At most one step can be in_progress at a time."
            ),
            "parameters": {
                "type": "object",
                "properties": {
                    "explanation": {
                        "type": "string",
                        "description": "Optional explanation for this plan update.",
                    },
                    "plan": {
                        "type": "array",
                        "description": "The list of steps",
                        "items": {
                            "type": "object",
                            "properties": {
                                "step": {"type": "string"},
                                "status": {
                                    "type": "string",
                                    "enum": ["pending", "in_progress", "completed"],
                                },
                            },
                            "required": ["step", "status"],
                            "additionalProperties": False,
                        },
                    },
                },
                "required": ["plan"],
                "additionalProperties": False,
            },
        },
        {
            "name": "web_search",
            "description": (
                "Search the web for a query and return a synthesized answer with source URLs.\n"
                "Use it when the answer depends on information outside the repo or after your knowledge cutoff."
            ),
            "parameters": {
                "type": "object",
                "properties": {
                    "query": {"type": "string", "description": "The search query."},
                },
                "required": ["query"],
                "additionalProperties": False,
            },
        },
    ],
}

NUMERIC_KEYS = {
    "minLength", "maxLength", "minItems", "maxItems", "minProperties", "maxProperties",
    "minimum", "maximum", "multipleOf",
}
TYPE_WORDS = {"object", "array", "string", "number", "integer", "boolean", "null"}


def load_json(path):
    with open(path, "r", encoding="utf-8-sig") as f:
        return json.load(f)


def norm_schema(value):
    """递归归一 JSON Schema：type 大写→小写、数值字符串→数字（E §15.10 已证 11133）。"""
    if isinstance(value, dict):
        out = {}
        for k, v in value.items():
            if k == "type" and isinstance(v, str) and v.lower() in TYPE_WORDS:
                out[k] = v.lower()
            elif k == "type" and isinstance(v, list):
                out[k] = [x.lower() if isinstance(x, str) and x.lower() in TYPE_WORDS else x for x in v]
            elif k in NUMERIC_KEYS and isinstance(v, str):
                try:
                    out[k] = int(v)
                except ValueError:
                    try:
                        out[k] = float(v)
                    except ValueError:
                        out[k] = v
            else:
                out[k] = norm_schema(v)
        return out
    if isinstance(value, list):
        return [norm_schema(x) for x in value]
    return value


def tool(name, description, parameters):
    """归一成 Mau ToolSpec 三字段（parameters 恒为对象 schema）。"""
    if not isinstance(parameters, dict) or not parameters:
        parameters = {"type": "object", "properties": {}}
    return {
        "name": name,
        "description": description or "",
        "parameters": norm_schema(parameters),
    }


def flatten_function(obj, ns=None):
    """OpenAI Responses function 条目 → tool（namespace 前缀 ns__）。"""
    name = obj.get("name") or ""
    if not name:
        return None
    if ns:
        name = ns + "__" + name
    return tool(name, obj.get("description", ""), obj.get("parameters"))


def flatten_custom(obj, ns=None):
    """Responses custom 工具（format=grammar lark：入参是纯文本）→ function 形态。"""
    name = obj.get("name") or ""
    if not name:
        return None
    if ns:
        name = ns + "__" + name
    desc = (obj.get("description") or "") + (
        "\n\n[ref-harness 归一：原 custom 工具（format=grammar/lark）入参为纯文本；"
        "Mau wire 只支持 function 形态，已转为 input:string]"
    )
    params = {
        "type": "object",
        "properties": {
            "input": {"type": "string", "description": "原始 custom 工具入参（文本，非 JSON 对象）"},
        },
        "required": ["input"],
    }
    return tool(name, desc, params)


def flatten_namespace_group(entries, ns=None):
    """Responses tools 数组（可含 function / namespace / 原生工具）→ 拍平后的 tool 列表。"""
    out = []
    for entry in entries or []:
        if not isinstance(entry, dict):
            continue
        kind = entry.get("type")
        if kind == "namespace" or (entry.get("tools") and entry.get("name")):
            sub_ns = entry.get("name") or ns
            out.extend(flatten_namespace_group(entry.get("tools") or [], sub_ns))
            continue
        if kind == "custom" or entry.get("format"):
            one = flatten_custom(entry, ns)
            if one:
                out.append(one)
            continue
        if kind == "web_search" or (entry.get("name") is None and kind):
            # Responses 原生工具（无参数 schema）→ 合成空参 function（保留可调用名）
            name = "web_search" if "web_search" in str(kind) else str(kind)
            desc = "Responses 原生工具 " + json.dumps(entry, ensure_ascii=False, separators=(",", ":"))
            out.append(tool(name, desc, {"type": "object", "properties": {}}))
            continue
        one = flatten_function(entry, ns)
        if one:
            out.append(one)
    return out


def extract_anthropic(doc):
    return [tool(t.get("name", ""), t.get("description", ""), t.get("input_schema") or t.get("parameters"))
            for t in (doc.get("tools") or []) if isinstance(t, dict) and t.get("name")]


def extract_openai(doc):
    out = []
    for t in doc.get("tools") or []:
        if not isinstance(t, dict):
            continue
        fn = t.get("function") if isinstance(t.get("function"), dict) else t
        out.append(tool(fn.get("name", ""), fn.get("description", ""), fn.get("parameters")))
    return [x for x in out if x["name"]]


def extract_responses(doc):
    return flatten_namespace_group(doc.get("tools") or [])


def extract_responses_additional(doc):
    """Codex app：顶层 tools 空，工具在 input[0]（additional_tools 项）的 tools 字段。"""
    for item in doc.get("input") or []:
        if isinstance(item, dict) and isinstance(item.get("tools"), list) and item["tools"]:
            return flatten_namespace_group(item["tools"])
    return flatten_namespace_group(doc.get("tools") or [])


def extract_gemini(doc):
    req = doc.get("request")
    if isinstance(req, str):
        req = json.loads(req)
    req = req or {}
    out = []
    for group in req.get("tools") or []:
        for fd in (group.get("functionDeclarations") if isinstance(group, dict) else None) or []:
            if isinstance(fd, dict) and fd.get("name"):
                out.append(tool(fd.get("name"), fd.get("description", ""), fd.get("parameters")))
    return out


def build(captures):
    packs = []
    for cfg in PACKS:
        matches = sorted(glob.glob(os.path.join(captures, cfg["sample"])))
        if not matches:
            raise SystemExit("样本缺失: " + cfg["sample"])
        sample = os.path.relpath(matches[0], captures).replace("\\", "/")
        size = os.path.getsize(matches[0])
        doc = load_json(matches[0])
        kind = cfg["kind"]
        if kind == "anthropic":
            tools = extract_anthropic(doc)
        elif kind == "openai":
            tools = extract_openai(doc)
        elif kind == "responses":
            tools = extract_responses(doc)
        elif kind == "responses-additional":
            tools = extract_responses_additional(doc)
        elif kind == "gemini":
            tools = extract_gemini(doc)
        elif kind == "none":
            tools = []
        else:
            raise SystemExit("未知 kind: " + kind)
        # 手动补件（非抓包原样）——追加在抓包件之后
        for extra_tool in EXTRA_TOOLS.get(cfg["id"], []):
            tools.append(json.loads(json.dumps(extra_tool)))
        names = [t["name"] for t in tools]
        dup = sorted({n for n in names if names.count(n) > 1})
        if dup:
            raise SystemExit("工具名重复（" + cfg["id"] + "）: " + ", ".join(dup))
        packs.append({
            "id": cfg["id"],
            "name": cfg["name"],
            "short": cfg["short"],
            "source": "raw/ref-harness/local/captures/" + sample + "（" + str(size) + " B）",
            "note": cfg["note"],
            "toolCount": len(tools),
            "tools": tools,
        })
    return {
        "version": 1,
        "note": "八家 tools schema 工具包（从 ref-harness 捕获抽取；只含 tools 声明，不含各家 system / 计费头 / 身份头）",
        "packs": packs,
    }


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--captures", default=DEFAULT_CAPTURES)
    parser.add_argument("--out", default=DEFAULT_OUT)
    parser.add_argument("--check", action="store_true", help="只比对现有产物（不写）")
    args = parser.parse_args()
    data = build(args.captures)
    text = json.dumps(data, ensure_ascii=False, separators=(",", ":")) + "\n"
    if args.check:
        try:
            with open(args.out, "r", encoding="utf-8") as f:
                current = f.read()
        except OSError as e:
            print("CHECK FAIL 读取失败:", e)
            return 1
        if current != text:
            print("CHECK FAIL 产物与抓包不一致（重跑 extract.py）")
            return 1
        print("CHECK OK 产物与抓包一致：" + str(os.path.getsize(args.out)) + " B")
        return 0
    os.makedirs(os.path.dirname(args.out), exist_ok=True)
    with open(args.out, "w", encoding="utf-8", newline="\n") as f:
        f.write(text)
    print("WROTE %s  (%d B)" % (args.out, os.path.getsize(args.out)))
    for p in data["packs"]:
        print("  %-18s %-28s %2d 件" % (p["id"], p["name"], p["toolCount"]))
    return 0


if __name__ == "__main__":
    sys.exit(main())
