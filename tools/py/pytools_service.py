"""pytools 常驻服务——py 编译书写工具面的服务端。

口径：`design-ch4-py-tools.md` §三（服务面）/ §四（工具清单）/ §五（规范目标）/ §六（环境检测）。
协议：一行 JSON 进、一行 JSON 出；stdout 只出协议行，日志与告警一律 stderr（P4）。
首行输出 ready 事件并携带依赖实装版本；环境自检不过即 stderr 出声 + 退出码 2，**不输出 ready**
（宿主侧读到 stdout EOF 立即报启动失败——失败必须可见，不伪装成已就绪）。

依赖（声明单一权威 = `mau:tools/py/requirements.txt`）：
    libcst  改写面（CST，保注释与格式）
    ruff    lint + format
    mypy    类型诊断
    pytest  跑测

op 面（A442）：`info` / `check` / `list` / `read` / `find_ref` / `patch` / `docstring` / `lint`
——另有骨架期三件 `ping` / `version` / `deps`；`type` / `format` / `test` / `dead` 四件按需补。
未实现的 op 一律显式 `PY_OP_UNKNOWN`（不静默）。
"""

from __future__ import annotations

import ast
import importlib
import json
import os
import subprocess
import sys
import traceback
from collections.abc import Callable, Iterator
from dataclasses import asdict, dataclass
from importlib import metadata
from pathlib import Path
from typing import Any

# 依赖包名 → 探测用的 import 名（ruff 是二进制分发，但提供同名模块）
REQUESTED_PACKAGES: dict[str, str] = {
    "libcst": "libcst",
    "ruff": "ruff",
    "mypy": "mypy.api",
    "pytest": "pytest",
}

# 最低解释器版本（design §六 自检 1）
MIN_PYTHON: tuple[int, int] = (3, 12)

# 协议版本——op 面变更即递增
PROTOCOL_VERSION = "a442"

# 目标文件集——只收 .py；这些目录整体跳过（工具产物 / 缓存 / 第三方）
SOURCE_SUFFIX = ".py"
EXCLUDE_DIRS = frozenset(
    {
        "__pycache__",
        ".git",
        ".venv",
        "venv",
        "node_modules",
        ".mypy_cache",
        ".ruff_cache",
        ".pytest_cache",
        ".tox",
    }
)

# ruff 规则族（design §5.3 显式写死；S 族 = flake8-bandit，替代独立 bandit 安装）
# RUF001-003 与中文注释对撞、E501 与中文行长对撞、S101 与自检 assert 对撞——本项目显式排除
RUFF_SELECT = "E,W,F,I,N,UP,B,SIM,C4,RUF,PERF,BLE,S"
RUFF_IGNORE = "RUF001,RUF002,RUF003,E501,S101"
RUFF_TARGET = "py312"

# 单次回执的条目上限——超出即截断并出声（静默缩水属失败面，不静默）
MAX_ITEMS = 500

# 单次外部检查器超时（ruff / 冷启动开销小；留着防挂死）
CHECKER_TIMEOUT_S = 60


@dataclass(frozen=True, slots=True)
class Diagnostic:
    """一条诊断——统一形态（check / lint / patch 共用）。"""

    file: str
    line: int
    col: int
    code: str
    message: str


@dataclass(frozen=True, slots=True)
class SymItem:
    """一个符号——模块 / 类 / 函数 / 方法 / 常量声明。"""

    kind: str
    name: str
    signature: str
    line: int
    end_line: int


def log(text: str) -> None:
    """写一条日志——stderr 独占，不进协议面。

    Args:
        text: 日志文本。
    """
    sys.stderr.write("[pytools] " + text + "\n")
    sys.stderr.flush()


def write_line(payload: dict[str, Any]) -> None:
    """写一行协议——唯一 stdout 出口。

    Args:
        payload: 协议对象（须可 JSON 序列化）。
    """
    sys.stdout.write(json.dumps(payload, ensure_ascii=False) + "\n")
    sys.stdout.flush()


def fail(code: str, message: str) -> dict[str, Any]:
    """组装错误回执——统一形态（ok=false + error 码 + message）。

    Args:
        code: 机器码（大写下划线）。
        message: 中文说明。

    Returns:
        回执对象。
    """
    return {"ok": False, "error": code, "message": message}


def collect_deps() -> tuple[dict[str, str], list[str]]:
    """读取四项依赖的实装版本。

    Returns:
        二元组（版本表 / 缺失清单）；缺失清单为空即依赖齐备。
    """
    versions: dict[str, str] = {}
    missing: list[str] = []
    for package, module_name in REQUESTED_PACKAGES.items():
        try:
            versions[package] = metadata.version(package)
        except metadata.PackageNotFoundError:
            missing.append(package + ":未安装")
            continue
        try:
            importlib.import_module(module_name)
        except Exception as exc:  # noqa: BLE001 - 导入失败原因要原样出声
            missing.append(package + ":导入失败(" + type(exc).__name__ + ")")
    return versions, missing


def check_environment() -> tuple[dict[str, str], list[str]]:
    """启动自检——解释器版本 + 四项依赖实装。

    Returns:
        二元组（版本表 / 问题清单）；问题清单为空即环境可用。
    """
    problems: list[str] = []
    if sys.version_info < MIN_PYTHON:
        problems.append(
            "python:"
            + ".".join(str(part) for part in sys.version_info[:3])
            + " < "
            + ".".join(str(part) for part in MIN_PYTHON)
        )
    versions, missing = collect_deps()
    problems.extend(missing)
    return versions, problems


def excluded(path: Path) -> bool:
    """判定路径是否落在排除目录内。

    Args:
        path: 待判路径。

    Returns:
        任一父段命中排除名即 True。
    """
    return any(part in EXCLUDE_DIRS for part in path.parts)


def resolve_target_files(path_text: str) -> tuple[list[Path], str]:
    """解析目标文件集——目录递归收 .py、单文件原样。

    Args:
        path_text: 入参路径（目录 / 文件；绝对路径——受控根寻址由调用方展开后传入）。

    Returns:
        二元组（文件清单 / 错误文本）；错误文本非空即失败。
    """
    if path_text == "":
        return [], "缺少参数 path"
    target = Path(path_text)
    if not target.exists():
        return [], "路径不存在：" + path_text
    if target.is_file():
        if target.suffix != SOURCE_SUFFIX:
            return [], "目标不是 Python 源文件：" + path_text
        return [target.resolve()], ""
    files: list[Path] = []
    for candidate in sorted(target.rglob("*" + SOURCE_SUFFIX)):
        relative = candidate.relative_to(target)
        if excluded(relative):
            continue
        files.append(candidate.resolve())
    if len(files) == 0:
        return [], "目录下没有 Python 源文件：" + path_text
    return files, ""


def read_source(path: Path) -> str:
    """读源文件——统一 UTF-8（BOM 容错）。

    Args:
        path: 源文件路径。

    Returns:
        文件全文。
    """
    return path.read_text(encoding="utf-8-sig")


def rel_path(path: Path, base: Path) -> str:
    """相对基准目录的展示路径（正斜杠）。

    Args:
        path: 目标文件。
        base: 基准目录。

    Returns:
        相对路径；无法相对化时返回绝对路径。
    """
    try:
        return path.relative_to(base).as_posix()
    except ValueError:
        return path.as_posix()


def base_dir_of(files: list[Path]) -> Path:
    """推目标文件集的基准目录——单文件取其父目录，多文件取公共前缀。

    Args:
        files: 文件清单（非空）。

    Returns:
        基准目录。
    """
    if len(files) == 1:
        return files[0].parent
    parents = [item.parent for item in files]
    common = os.path.commonpath([str(item) for item in parents])
    return Path(common)


def truncate_items(items: list[Any]) -> tuple[list[Any], bool]:
    """按上限截断条目列表。

    Args:
        items: 条目列表。

    Returns:
        二元组（截断后列表 / 是否发生截断）。
    """
    if len(items) <= MAX_ITEMS:
        return items, False
    return items[:MAX_ITEMS], True


def parse_python(path: Path) -> tuple[ast.Module | None, str]:
    """解析源文件为 AST。

    Args:
        path: 源文件路径。

    Returns:
        二元组（模块 AST / 错误文本）；语法错误时 AST 为 None。
    """
    try:
        tree = ast.parse(read_source(path), filename=str(path))
    except SyntaxError as exc:
        return None, type(exc).__name__ + ": " + (exc.msg or "") + "（第 " + str(
            exc.lineno
        ) + " 行）"
    return tree, ""


def annotation_text(node: ast.expr | None) -> str:
    """取注解的源码文本。

    Args:
        node: 注解节点（可 None）。

    Returns:
        注解文本；无注解返回空串。
    """
    if node is None:
        return ""
    return ast.unparse(node)


def arg_text(arg: ast.arg) -> str:
    """拼单个形参文本（含注解与默认值）。

    Args:
        arg: 形参节点。

    Returns:
        形参文本。
    """
    text = arg.arg
    annotation = annotation_text(arg.annotation)
    if annotation != "":
        text = text + ": " + annotation
    return text


def signature_of(node: ast.FunctionDef | ast.AsyncFunctionDef, indent: int) -> str:
    """拼接函数签名单行文本。

    Args:
        node: 函数节点。
        indent: 缩进层（用于方法）。

    Returns:
        签名文本（不含函数体）。
    """
    parts: list[str] = []
    args = node.args
    positional = list(args.posonlyargs) + list(args.args)
    default_offset = len(positional) - len(args.defaults)
    for index, arg in enumerate(positional):
        text = arg_text(arg)
        default_index = index - default_offset
        if default_index >= 0:
            text = text + "=" + ast.unparse(args.defaults[default_index])
        parts.append(text)
        if index == len(args.posonlyargs) - 1 and len(args.posonlyargs) > 0:
            parts.append("/")
    if args.vararg is not None:
        parts.append("*" + arg_text(args.vararg))
    elif len(args.kwonlyargs) > 0:
        parts.append("*")
    for index, arg in enumerate(args.kwonlyargs):
        text = arg_text(arg)
        default = args.kw_defaults[index] if index < len(args.kw_defaults) else None
        if default is not None:
            text = text + "=" + ast.unparse(default)
        parts.append(text)
    if args.kwarg is not None:
        parts.append("**" + arg_text(args.kwarg))
    prefix = "async def " if isinstance(node, ast.AsyncFunctionDef) else "def "
    returns = annotation_text(node.returns)
    suffix = "" if returns == "" else " -> " + returns
    decorators = "".join("@" + ast.unparse(item) + " " for item in node.decorator_list)
    return (
        " " * indent
        + decorators
        + prefix
        + node.name
        + "("
        + ", ".join(parts)
        + ")"
        + suffix
    )


def node_kind(node: ast.AST) -> str:
    """判声明节点的种类名（协议用）。

    Args:
        node: AST 节点。

    Returns:
        种类名（class / function / method / const / other）。
    """
    if isinstance(node, ast.ClassDef):
        return "class"
    if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
        return "function"
    if isinstance(node, (ast.Assign, ast.AnnAssign)):
        return "const"
    return "other"


def statement_name(node: ast.AST) -> str:
    """取语句声明的名字（赋值取首个目标名）。

    Args:
        node: AST 节点。

    Returns:
        名字文本；取不到返回空串。
    """
    if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
        return node.name
    if isinstance(node, ast.Assign) and len(node.targets) > 0:
        target = node.targets[0]
        if isinstance(target, ast.Name):
            return target.id
    if isinstance(node, ast.AnnAssign) and isinstance(node.target, ast.Name):
        return node.target.id
    return ""


def end_line_of(node: ast.AST) -> int:
    """取节点结束行。

    Args:
        node: AST 节点。

    Returns:
        结束行号（1 起）；不可得回 0。
    """
    return int(getattr(node, "end_lineno", 0) or 0)


def iter_module_symbols(tree: ast.Module) -> Iterator[SymItem]:
    """遍历模块级与类级声明（一层成员）。

    Args:
        tree: 模块 AST。

    Yields:
        符号条目。
    """
    for node in tree.body:
        kind = node_kind(node)
        if kind == "other":
            continue
        name = statement_name(node)
        if name == "":
            continue
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
            text = signature_of(node, 0)
        elif isinstance(node, ast.ClassDef):
            bases = ", ".join(ast.unparse(item) for item in node.bases)
            text = "class " + node.name + ("" if bases == "" else "(" + bases + ")")
        else:
            text = compact_line(ast.unparse(node))
        yield SymItem(
            kind=kind,
            name=name,
            signature=text,
            line=node.lineno,
            end_line=end_line_of(node),
        )
        if not isinstance(node, ast.ClassDef):
            continue
        for member in node.body:
            member_kind = node_kind(member)
            if member_kind == "other" or isinstance(member, ast.ClassDef):
                continue
            member_name = statement_name(member)
            if member_name == "":
                continue
            if isinstance(member, (ast.FunctionDef, ast.AsyncFunctionDef)):
                member_text = signature_of(member, 4)
            else:
                member_text = compact_line(ast.unparse(member))
            yield SymItem(
                kind="method"
                if isinstance(member, (ast.FunctionDef, ast.AsyncFunctionDef))
                else "const",
                name=member_name,
                signature=member_text,
                line=member.lineno,
                end_line=end_line_of(member),
            )


def compact_line(text: str, limit: int = 160) -> str:
    """压成单行并限长。

    Args:
        text: 原文。
        limit: 上限字符数（默认 160）。

    Returns:
        单行文本。
    """
    flat = " ".join(text.split())
    if len(flat) <= limit:
        return flat
    return flat[:limit] + "…"


def module_docstring(tree: ast.Module) -> str:
    """取模块 docstring 原文。

    Args:
        tree: 模块 AST。

    Returns:
        docstring 文本；无则空串。
    """
    return ast.get_docstring(tree) or ""


def dump_diagnostics(items: list[Diagnostic]) -> list[dict[str, Any]]:
    """诊断列表转协议项。

    Args:
        items: 诊断列表。

    Returns:
        JSON 可序列化列表。
    """
    return [asdict(item) for item in items]


def run_checker(args: list[str]) -> tuple[str, str, int]:
    """跑外部检查器（ruff）——同解释器、UTF-8 解码。

    Args:
        args: ruff 参数（不含解释器前缀）。

    Returns:
        三元组（stdout / stderr / 退出码）；启动失败时退出码 -1。
    """
    command = [sys.executable, "-m", "ruff", *args]
    try:
        # 参数由本模块常量与调用方拼装、不经外部输入；属设计内的受控子进程调用
        completed = subprocess.run(  # noqa: S603
            command,
            capture_output=True,
            encoding="utf-8",
            errors="replace",
            timeout=CHECKER_TIMEOUT_S,
            check=False,
        )
    except FileNotFoundError:
        return "", "ruff 不可用：当前解释器未安装 ruff", -1
    except subprocess.TimeoutExpired:
        return "", "ruff 超时（" + str(CHECKER_TIMEOUT_S) + " s）", -2
    return completed.stdout, completed.stderr, completed.returncode


# ---------------------------------------------------------------- op：骨架三件


def handle_ping(request: dict[str, Any]) -> dict[str, Any]:
    """ping——链路探活。

    Args:
        request: 请求对象（未消费字段）。

    Returns:
        回执对象。
    """
    return {"ok": True, "ms": 0, "protocol": PROTOCOL_VERSION}


def handle_version(request: dict[str, Any]) -> dict[str, Any]:
    """version——解释器与协议版本。

    Args:
        request: 请求对象（未消费字段）。

    Returns:
        回执对象。
    """
    versions, _missing = collect_deps()
    return {
        "ok": True,
        "python": sys.version.split()[0],
        "executable": sys.executable,
        "protocol": PROTOCOL_VERSION,
        "deps": versions,
    }


def handle_deps(request: dict[str, Any]) -> dict[str, Any]:
    """deps——依赖实装版本快照。

    Args:
        request: 请求对象（未消费字段）。

    Returns:
        回执对象。
    """
    versions, missing = collect_deps()
    return {"ok": len(missing) == 0, "deps": versions, "missing": missing}


# ---------------------------------------------------------------- op：info


def handle_info(request: dict[str, Any]) -> dict[str, Any]:
    """info——工程口径：解释器 / 依赖实装 / 目标文件集。

    Args:
        request: 请求对象（`path` 可选——空则取服务工作目录）。

    Returns:
        回执对象。
    """
    path_text = str(request.get("path") or os.getcwd())
    files, error = resolve_target_files(path_text)
    if error != "" and not Path(path_text).is_dir():
        return fail("PY_BAD_PATH", error)
    versions, missing = collect_deps()
    base = base_dir_of(files) if len(files) > 0 else Path(path_text)
    return {
        "ok": True,
        "python": sys.version.split()[0],
        "executable": sys.executable,
        "protocol": PROTOCOL_VERSION,
        "deps": versions,
        "depsMissing": missing,
        "target": {
            "input": path_text,
            "base": base.as_posix(),
            "count": len(files),
            "files": [rel_path(item, base) for item in files[:50]],
        },
        "ruff": {
            "select": RUFF_SELECT,
            "ignore": RUFF_IGNORE,
            "targetVersion": RUFF_TARGET,
        },
    }


# ---------------------------------------------------------------- op：check


def handle_check(request: dict[str, Any]) -> dict[str, Any]:
    """check——逐文件语法诊断（不解析引用）。

    Args:
        request: 请求对象（`path` 必填——文件或目录）。

    Returns:
        回执对象（diagnostics 数组 + errors 计数）。
    """
    path_text = str(request.get("path") or "")
    files, error = resolve_target_files(path_text)
    if error != "":
        return fail("PY_BAD_PATH", error)
    base = base_dir_of(files)
    diagnostics: list[Diagnostic] = []
    for path in files:
        try:
            source = read_source(path)
        except OSError as exc:
            diagnostics.append(
                Diagnostic(rel_path(path, base), 0, 0, "PY_READ_FAILED", str(exc))
            )
            continue
        try:
            compile(source, str(path), "exec")
        except SyntaxError as exc:
            diagnostics.append(
                Diagnostic(
                    rel_path(path, base),
                    int(exc.lineno or 0),
                    int(exc.offset or 0),
                    "PY_SYNTAX",
                    (exc.msg or "语法错误"),
                )
            )
        except ValueError as exc:
            diagnostics.append(
                Diagnostic(rel_path(path, base), 0, 0, "PY_BAD_SOURCE", str(exc))
            )
    shown, truncated = truncate_items(diagnostics)
    reply: dict[str, Any] = {
        "ok": len(diagnostics) == 0,
        "files": len(files),
        "errors": len(diagnostics),
        "diagnostics": dump_diagnostics(shown),
    }
    if truncated:
        reply["truncated"] = True
        reply["note"] = (
            "诊断超过 " + str(MAX_ITEMS) + " 条——只回前 " + str(MAX_ITEMS) + " 条"
        )
    return reply


# ---------------------------------------------------------------- op：list


def handle_list(request: dict[str, Any]) -> dict[str, Any]:
    """list——模块 / 类 / 函数 / 方法清单（签名 + 行号）。

    Args:
        request: 请求对象（`path` 必填——文件或目录；`kind` 可选过滤；`full` 可选——true 时不截断签名）。

    Returns:
        回执对象（items 数组）。
    """
    path_text = str(request.get("path") or "")
    kind_filter = str(request.get("kind") or "all")
    allowed = {"all", "class", "function", "method", "const"}
    if kind_filter not in allowed:
        return fail(
            "PY_BAD_ARGS",
            "kind 非法值：" + kind_filter + "（all|class|function|method|const）",
        )
    files, error = resolve_target_files(path_text)
    if error != "":
        return fail("PY_BAD_PATH", error)
    base = base_dir_of(files)
    multiple = len(files) > 1
    items: list[dict[str, Any]] = []
    failed: list[dict[str, Any]] = []
    for path in files:
        tree, parse_error = parse_python(path)
        if tree is None:
            failed.append({"file": rel_path(path, base), "error": parse_error})
            continue
        for symbol in iter_module_symbols(tree):
            if kind_filter != "all" and symbol.kind != kind_filter:
                continue
            row = asdict(symbol)
            row["name"] = symbol.name
            row["endLine"] = row.pop("end_line")
            if multiple:
                row["file"] = rel_path(path, base)
            items.append(row)
    shown, truncated = truncate_items(items)
    reply: dict[str, Any] = {"ok": True, "items": shown, "count": len(items)}
    if failed:
        reply["parseFailed"] = failed
        reply["ok"] = False
    if truncated:
        reply["truncated"] = True
        reply["note"] = (
            "条目超过 " + str(MAX_ITEMS) + " 条——只回前 " + str(MAX_ITEMS) + " 条"
        )
    return reply


# ---------------------------------------------------------------- op：read


def find_declaration(tree: ast.Module, symbol: str) -> tuple[ast.AST | None, str]:
    """按符号名查声明（支持 `类.方法` 两段式）。

    Args:
        tree: 模块 AST。
        symbol: 符号名（`Cls` / `Cls.method` / `func` / `CONST`）。

    Returns:
        二元组（声明节点 / 错误文本）。
    """
    parts = symbol.split(".")
    if len(parts) > 2 or any(part == "" for part in parts):
        return None, "符号形态非法（支持 name 或 Class.member）：" + symbol
    if len(parts) == 1:
        for node in tree.body:
            if statement_name(node) == symbol:
                return node, ""
        return None, "模块级未找到符号：" + symbol
    class_name, member_name = parts
    for node in tree.body:
        if isinstance(node, ast.ClassDef) and node.name == class_name:
            for member in node.body:
                if statement_name(member) == member_name:
                    return member, ""
            return None, "类 " + class_name + " 内未找到成员：" + member_name
    return None, "未找到类：" + class_name


def node_start_line(node: ast.AST) -> int:
    """取声明起始行——装饰器行优先（保留 `@decorator`）。

    Args:
        node: AST 节点。

    Returns:
        起始行号（1 起）。
    """
    decorators = getattr(node, "decorator_list", None)
    if isinstance(decorators, list) and len(decorators) > 0:
        first = min(item.lineno for item in decorators)
        return int(first)
    return int(getattr(node, "lineno", 0) or 0)


def numbered_segment(lines: list[str], start: int, end: int) -> str:
    """按行号拼带标注的源码段。

    Args:
        lines: 文件全部行（不含换行符）。
        start: 起始行（1 起，含）。
        end: 结束行（含）。

    Returns:
        形如 `  12: code` 的多行文本。
    """
    if start < 1:
        start = 1
    if end > len(lines):
        end = len(lines)
    rows: list[str] = [
        str(index).rjust(5) + ": " + lines[index - 1] for index in range(start, end + 1)
    ]
    return "\n".join(rows)


def handle_read(request: dict[str, Any]) -> dict[str, Any]:
    """read——符号源码 + 行号；符号为空时给文件概览。

    Args:
        request: 请求对象（`file` 必填；`symbol` 可选）。

    Returns:
        回执对象（source 段带行号标注）。
    """
    path_text = str(request.get("file") or request.get("path") or "")
    symbol = str(request.get("symbol") or "")
    files, error = resolve_target_files(path_text)
    if error != "":
        return fail("PY_BAD_PATH", error)
    if len(files) != 1:
        return fail(
            "PY_BAD_ARGS", "read 只接受单个文件（收到 " + str(len(files)) + " 个）"
        )
    path = files[0]
    source = read_source(path)
    lines = source.splitlines()
    tree, parse_error = parse_python(path)
    if tree is None:
        return fail("PY_PARSE_FAILED", parse_error)
    if symbol == "":
        imports: list[str] = [
            str(node.lineno).rjust(5) + ": " + compact_line(ast.unparse(node), 200)
            for node in tree.body
            if isinstance(node, (ast.Import, ast.ImportFrom))
        ]
        headers = list(iter_module_symbols(tree))
        return {
            "ok": True,
            "file": path.as_posix(),
            "module": True,
            "lines": len(lines),
            "docstring": compact_line(module_docstring(tree), 200),
            "imports": imports,
            "symbols": [asdict(item) for item in headers[:MAX_ITEMS]],
            "count": len(headers),
        }
    node, find_error = find_declaration(tree, symbol)
    if node is None:
        return fail("PY_SYMBOL_NOT_FOUND", find_error)
    start = node_start_line(node)
    end = end_line_of(node)
    return {
        "ok": True,
        "file": path.as_posix(),
        "symbol": symbol,
        "startLine": start,
        "endLine": end,
        "lines": end - start + 1,
        "source": numbered_segment(lines, start, end),
    }


# ---------------------------------------------------------------- op：find_ref


def ref_kind(parent: ast.AST | None, node: ast.AST, name: str) -> str:
    """判定一处名字出现属于哪类引用。

    Args:
        parent: 父节点（用于判赋值目标）。
        node: 名字 / 属性节点。
        name: 目标符号名。

    Returns:
        种类（import / decl / store / ref）。
    """
    if isinstance(parent, ast.alias):
        return "import"
    if isinstance(
        node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef, ast.AnnAssign)
    ):
        return "decl"
    if isinstance(node, ast.Assign) and statement_name(node) == name:
        return "decl"
    if isinstance(parent, ast.AnnAssign) and parent.target is node:
        return "decl"
    if isinstance(parent, ast.Assign) and node in parent.targets:
        return "store"
    if isinstance(parent, (ast.For, ast.With, ast.comprehension)) and isinstance(
        node, ast.Name
    ):
        return "store"
    if isinstance(node, ast.Name) and isinstance(node.ctx, ast.Store):
        return "store"
    return "ref"


def iter_name_hits(tree: ast.AST, name: str) -> Iterator[tuple[int, str]]:
    """遍历 AST 收集某名字的出现点。

    Args:
        tree: 模块 AST。
        name: 目标名字。

    Yields:
        二元组（行号 / 种类）。
    """
    stack: list[tuple[ast.AST | None, ast.AST]] = [(None, tree)]
    while len(stack) > 0:
        parent, node = stack.pop()
        matched = (
            (isinstance(node, ast.Name) and node.id == name)
            or (isinstance(node, ast.Attribute) and node.attr == name)
            or (
                isinstance(node, ast.alias)
                and (node.asname or node.name.split(".")[-1]) == name
            )
            or (
                isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef))
                and node.name == name
            )
        )
        if matched:
            yield int(getattr(node, "lineno", 0) or 0), ref_kind(parent, node, name)
        stack.extend((node, child) for child in ast.iter_child_nodes(node))


def handle_find_ref(request: dict[str, Any]) -> dict[str, Any]:
    """find_ref——符号全引用（全项目 AST 扫描）。

    Args:
        request: 请求对象（`path` 必填——文件或目录；`symbol` 必填）。

    Returns:
        回执对象（items 数组 + total）。
    """
    path_text = str(request.get("path") or request.get("file") or "")
    symbol = str(request.get("symbol") or "")
    if symbol == "":
        return fail("PY_BAD_ARGS", "缺少参数 symbol")
    leaf = symbol.split(".")[-1]
    files, error = resolve_target_files(path_text)
    if error != "":
        return fail("PY_BAD_PATH", error)
    base = base_dir_of(files)
    items: list[dict[str, Any]] = []
    failed: list[dict[str, Any]] = []
    for path in files:
        tree, parse_error = parse_python(path)
        if tree is None:
            failed.append({"file": rel_path(path, base), "error": parse_error})
            continue
        for line, kind in iter_name_hits(tree, leaf):
            items.append({"file": rel_path(path, base), "line": line, "kind": kind})
    items.sort(key=lambda row: (str(row["file"]), int(row["line"])))
    shown, truncated = truncate_items(items)
    reply: dict[str, Any] = {
        "ok": True,
        "symbol": symbol,
        "scanned": len(files),
        "total": len(items),
        "items": shown,
    }
    if failed:
        reply["ok"] = False
        reply["parseFailed"] = failed
    if truncated:
        reply["truncated"] = True
        reply["note"] = (
            "命中超过 " + str(MAX_ITEMS) + " 条——只回前 " + str(MAX_ITEMS) + " 条"
        )
    return reply


# ---------------------------------------------------------------- op：docstring


GOOGLE_SECTIONS = ("Args:", "Returns:", "Raises:")


def returns_value(node: ast.FunctionDef | ast.AsyncFunctionDef) -> bool:
    """判函数是否存在有值的 return。

    Args:
        node: 函数节点。

    Returns:
        存在 `return <expr>` 即 True。
    """
    for child in ast.walk(node):
        if isinstance(child, ast.Return) and child.value is not None:
            return True
    return False


def raises_error(node: ast.FunctionDef | ast.AsyncFunctionDef) -> bool:
    """判函数是否显式 raise。

    Args:
        node: 函数节点。

    Returns:
        存在 raise 语句即 True。
    """
    return any(isinstance(child, ast.Raise) for child in ast.walk(node))


def docstring_missing(
    node: ast.Module | ast.ClassDef | ast.FunctionDef | ast.AsyncFunctionDef, depth: int
) -> list[str]:
    """检查单个声明节点缺什么。

    Args:
        node: 声明节点。
        depth: 期望缩进层（0 = 模块级 / 4 = 类成员）——用于回报。

    Returns:
        缺失项清单（docstring / Args / Returns / Raises）；空即齐备。
    """
    del depth
    text = ast.get_docstring(node) or ""
    if text == "":
        return ["docstring"]
    missing: list[str] = []
    if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
        has_args = (
            len(node.args.args) + len(node.args.posonlyargs) + len(node.args.kwonlyargs)
        )
        if node.args.vararg is not None:
            has_args = has_args + 1
        if node.args.kwarg is not None:
            has_args = has_args + 1
        if has_args > 1 and "Args:" not in text:
            missing.append("Args")
        if returns_value(node) and "Returns:" not in text:
            missing.append("Returns")
        if raises_error(node) and "Raises:" not in text:
            missing.append("Raises")
    return missing


def handle_docstring(request: dict[str, Any]) -> dict[str, Any]:
    """docstring——缺失 / Google 风格段扫描（模块 + 类 + 函数 + 方法）。

    Args:
        request: 请求对象（`path` 必填——文件或目录）。

    Returns:
        回执对象（items 数组：每项 = 一处缺口的 file / line / kind / name / missing）。
    """
    path_text = str(request.get("path") or "")
    files, error = resolve_target_files(path_text)
    if error != "":
        return fail("PY_BAD_PATH", error)
    base = base_dir_of(files)
    items: list[dict[str, Any]] = []
    failed: list[dict[str, Any]] = []
    checked = 0
    for path in files:
        tree, parse_error = parse_python(path)
        if tree is None:
            failed.append({"file": rel_path(path, base), "error": parse_error})
            continue
        module_gaps = docstring_missing(tree, 0)
        checked = checked + 1
        if len(module_gaps) > 0:
            items.append(
                {
                    "file": rel_path(path, base),
                    "line": 1,
                    "kind": "module",
                    "name": "",
                    "missing": module_gaps,
                }
            )
        for node in tree.body:
            if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
                gaps = docstring_missing(node, 0)
                if len(gaps) > 0:
                    items.append(
                        {
                            "file": rel_path(path, base),
                            "line": node.lineno,
                            "kind": "function",
                            "name": node.name,
                            "missing": gaps,
                        }
                    )
            elif isinstance(node, ast.ClassDef):
                gaps = docstring_missing(node, 0)
                if len(gaps) > 0:
                    items.append(
                        {
                            "file": rel_path(path, base),
                            "line": node.lineno,
                            "kind": "class",
                            "name": node.name,
                            "missing": gaps,
                        }
                    )
                for member in node.body:
                    if not isinstance(member, (ast.FunctionDef, ast.AsyncFunctionDef)):
                        continue
                    member_gaps = docstring_missing(member, 4)
                    if len(member_gaps) > 0:
                        items.append(
                            {
                                "file": rel_path(path, base),
                                "line": member.lineno,
                                "kind": "method",
                                "name": node.name + "." + member.name,
                                "missing": member_gaps,
                            }
                        )
    shown, truncated = truncate_items(items)
    reply: dict[str, Any] = {
        "ok": len(items) == 0,
        "files": checked,
        "total": len(items),
        "items": shown,
    }
    if failed:
        reply["ok"] = False
        reply["parseFailed"] = failed
    if truncated:
        reply["truncated"] = True
        reply["note"] = (
            "缺口超过 " + str(MAX_ITEMS) + " 条——只回前 " + str(MAX_ITEMS) + " 条"
        )
    return reply


# ---------------------------------------------------------------- op：lint


def handle_lint(request: dict[str, Any]) -> dict[str, Any]:
    """lint——规范扫描（ruff 显式规则族，JSON 回执）。

    Args:
        request: 请求对象（`path` 必填——文件或目录）。

    Returns:
        回执对象（items 数组：file / line / col / code / message）。
    """
    path_text = str(request.get("path") or "")
    if path_text == "":
        return fail("PY_BAD_ARGS", "缺少参数 path")
    target = Path(path_text)
    if not target.exists():
        return fail("PY_BAD_PATH", "路径不存在：" + path_text)
    excludes = ",".join(sorted(EXCLUDE_DIRS))
    stdout, stderr, code = run_checker(
        [
            "check",
            "--select",
            RUFF_SELECT,
            "--ignore",
            RUFF_IGNORE,
            "--target-version",
            RUFF_TARGET,
            "--exclude",
            excludes,
            "--output-format",
            "json",
            "--no-cache",
            path_text,
        ]
    )
    if code < 0:
        return fail("PY_LINT_UNAVAILABLE", stderr)
    if code not in (0, 1):
        return fail(
            "PY_LINT_FAILED",
            "ruff 退出码 " + str(code) + "：" + compact_line(stderr, 300),
        )
    try:
        payload = json.loads(stdout) if stdout.strip() else []
    except json.JSONDecodeError as exc:
        return fail(
            "PY_LINT_UNPARSED",
            type(exc).__name__ + "：原始输出前 200 字 = " + compact_line(stdout, 200),
        )
    if not isinstance(payload, list):
        return fail("PY_LINT_UNPARSED", "ruff JSON 不是数组")
    base = target.parent if target.is_file() else target
    items: list[dict[str, Any]] = []
    for entry in payload:
        if not isinstance(entry, dict):
            continue
        filename = str(entry.get("filename") or "")
        location = entry.get("location")
        line = 0
        col = 0
        if isinstance(location, dict):
            line = int(location.get("row") or 0)
            col = int(location.get("column") or 0)
        items.append(
            {
                "file": rel_path(Path(filename), base) if filename else "",
                "line": line,
                "col": col,
                "code": str(entry.get("code") or ""),
                "message": str(entry.get("message") or ""),
            }
        )
    shown, truncated = truncate_items(items)
    reply: dict[str, Any] = {"ok": len(items) == 0, "total": len(items), "items": shown}
    if truncated:
        reply["truncated"] = True
        reply["note"] = (
            "问题超过 " + str(MAX_ITEMS) + " 条——只回前 " + str(MAX_ITEMS) + " 条"
        )
    return reply


# ---------------------------------------------------------------- op：patch


def diff_rows(before: str, after: str, limit: int = 60) -> tuple[list[str], int]:
    """行级差异摘要（剥公共前后缀，只留改动窗）。

    Args:
        before: 旧文本。
        after: 新文本。
        limit: 输出行上限（默认 60）。

    Returns:
        二元组（差异行列表 / 改动行数）。
    """
    old_lines = before.splitlines()
    new_lines = after.splitlines()
    head = 0
    while (
        head < len(old_lines)
        and head < len(new_lines)
        and old_lines[head] == new_lines[head]
    ):
        head = head + 1
    tail = 0
    while (
        tail < len(old_lines) - head
        and tail < len(new_lines) - head
        and old_lines[len(old_lines) - 1 - tail] == new_lines[len(new_lines) - 1 - tail]
    ):
        tail = tail + 1
    old_mid = old_lines[head : len(old_lines) - tail]
    new_mid = new_lines[head : len(new_lines) - tail]
    rows = ["- " + row for row in old_mid] + ["+ " + row for row in new_mid]
    changed = max(len(old_mid), len(new_mid))
    if len(rows) > limit:
        rows = [
            *rows[:limit],
            "…（差异行截断——共 " + str(len(old_mid) + len(new_mid)) + " 行）",
        ]
    return rows, changed


def write_source(path: Path, text: str) -> None:
    """写回源文件——保留原 BOM 与换行风格。

    Args:
        path: 目标文件。
        text: 新全文（换行已按原文风格）。
    """
    bom = path.read_bytes()[:3] == b"\xef\xbb\xbf"
    encoding = "utf-8-sig" if bom else "utf-8"
    path.write_text(text, encoding=encoding, newline="")


class SymbolReplacer:
    """libcst 符号替换器——按 `name` 或 `Class.member` 整段替换声明，其余格式原样保留。"""

    def __new__(cls, target: str, new_statement: Any) -> Any:
        """构造替换器——延迟取 libcst 类型，避免服务启动即加载改写面依赖。

        Args:
            target: 目标符号（`name` / `Class.member`）。
            new_statement: 新的声明语句（libcst BaseStatement）。

        Returns:
            一个已配置的 CSTTransformer 实例。
        """
        import libcst as cst

        parts = target.split(".")

        class _Replacer(cst.CSTTransformer):
            """内部替换器——类名栈判定作用域层级。"""

            def __init__(self) -> None:
                """初始化状态。"""
                self.hits = 0
                self._stack: list[str] = []

            def visit_ClassDef(self, node: Any) -> bool:  # noqa: N802 - libcst 访问器命名契约
                """进入类体——压栈。

                Args:
                    node: 类节点。

                Returns:
                    恒 True（继续遍历）。
                """
                self._stack.append(node.name.value)
                return True

            def leave_ClassDef(self, original_node: Any, updated_node: Any) -> Any:  # noqa: N802 - libcst 访问器命名契约
                """离开类体——弹栈，并处理「目标就是本类」的情形。

                Args:
                    original_node: 原节点。
                    updated_node: 更新后节点。

                Returns:
                    替换后节点或原节点。
                """
                if (
                    len(parts) == 1
                    and len(self._stack) == 1
                    and self._stack[0] == parts[0]
                    and self.hits == 0
                ):
                    self._stack.pop()
                    self.hits = self.hits + 1
                    return new_statement
                self._stack.pop()
                return updated_node

            def leave_FunctionDef(self, original_node: Any, updated_node: Any) -> Any:  # noqa: N802 - libcst 访问器命名契约
                """离开函数体——按目标形态判定是否命中。

                Args:
                    original_node: 原节点。
                    updated_node: 更新后节点。

                Returns:
                    替换后节点或原节点。
                """
                name = original_node.name.value
                if (
                    len(parts) == 1
                    and len(self._stack) == 0
                    and name == parts[0]
                    and self.hits == 0
                ):
                    self.hits = self.hits + 1
                    return new_statement
                if (
                    len(parts) == 2
                    and self._stack == [parts[0]]
                    and name == parts[1]
                    and self.hits == 0
                ):
                    self.hits = self.hits + 1
                    return new_statement
                return updated_node

            def leave_SimpleStatementLine(  # noqa: N802 - libcst 访问器命名契约
                self, original_node: Any, updated_node: Any
            ) -> Any:
                """离开简单语句行——处理模块级常量 / 赋值目标命中。

                Args:
                    original_node: 原节点。
                    updated_node: 更新后节点。

                Returns:
                    替换后节点或原节点。
                """
                if len(parts) != 1 or len(self._stack) != 0 or self.hits > 0:
                    return updated_node
                for statement in original_node.body:
                    target_node = getattr(statement, "target", None)
                    if target_node is None:
                        continue
                    name = getattr(target_node, "value", "")
                    if name == parts[0]:
                        self.hits = self.hits + 1
                        return new_statement
                return updated_node

        return _Replacer()


def handle_patch(request: dict[str, Any]) -> dict[str, Any]:
    """patch——符号级整段替换（libcst，保注释与格式）；也支持 old/new 字面替换。

    Args:
        request: 请求对象。
            - 符号模式：`file` + `symbol` + `body`（新声明全文）
            - 替换模式：`file` + `old` + `new`（old 须全文唯一）

    Returns:
        回执对象（diff 行 + changedLines）。
    """
    import libcst as cst

    path_text = str(request.get("file") or "")
    symbol = str(request.get("symbol") or "")
    body = str(request.get("body") or "")
    old_text = str(request.get("old") or "")
    new_text = str(request.get("new") or "")
    if path_text == "":
        return fail("PY_BAD_ARGS", "缺少参数 file")
    path = Path(path_text)
    if not path.is_file() or path.suffix != SOURCE_SUFFIX:
        return fail("PY_BAD_PATH", "目标不是 Python 源文件：" + path_text)
    source = read_source(path)

    if symbol != "" and body != "":
        try:
            new_statement = cst.parse_statement(
                body if body.endswith("\n") else body + "\n"
            )
        except cst.ParserSyntaxError as exc:
            return fail(
                "PY_BAD_BODY", "body 不是合法声明：" + compact_line(str(exc), 200)
            )
        try:
            module = cst.parse_module(source)
        except cst.ParserSyntaxError as exc:
            return fail(
                "PY_PARSE_FAILED", "原文件解析失败：" + compact_line(str(exc), 200)
            )
        replacer = SymbolReplacer(symbol, new_statement)
        updated = module.visit(replacer)
        if replacer.hits == 0:
            return fail(
                "PY_SYMBOL_NOT_FOUND",
                "未找到符号：" + symbol + "（支持 name / Class.member）",
            )
        result = updated.code
    elif old_text != "" and new_text != "":
        hits = source.count(old_text)
        if hits == 0:
            return fail("PY_ANCHOR_NOT_FOUND", "old 未在文件内出现")
        if hits > 1:
            return fail(
                "PY_ANCHOR_AMBIGUOUS", "old 出现 " + str(hits) + " 次——请给出唯一锚点"
            )
        result = source.replace(old_text, new_text, 1)
        try:
            cst.parse_module(result)
        except cst.ParserSyntaxError as exc:
            return fail(
                "PY_BAD_BODY", "替换后语法不合法：" + compact_line(str(exc), 200)
            )
    else:
        return fail("PY_BAD_ARGS", "需要 symbol+body（符号模式）或 old+new（替换模式）")

    rows, changed = diff_rows(source, result)
    write_source(path, result)
    return {
        "ok": True,
        "file": path.as_posix(),
        "mode": "symbol" if symbol != "" else "replace",
        "symbol": symbol,
        "changedLines": changed,
        "diff": rows,
    }


# ---------------------------------------------------------------- 注册与主循环


HANDLERS: dict[str, Callable[[dict[str, Any]], dict[str, Any]]] = {
    "ping": handle_ping,
    "version": handle_version,
    "deps": handle_deps,
    "info": handle_info,
    "check": handle_check,
    "list": handle_list,
    "read": handle_read,
    "find_ref": handle_find_ref,
    "docstring": handle_docstring,
    "lint": handle_lint,
    "patch": handle_patch,
}


def unpack_args(request: dict[str, Any]) -> dict[str, Any]:
    """把 `args`（工具参数 JSON 文本）解包合并进请求——积木层只传 op + args 两键。

    Args:
        request: 原始请求（可能含 `args` 字符串）。

    Returns:
        归一后的请求（顶层键优先于 args 内的同名键）；无需解包时原样返回。
    """
    raw = request.get("args")
    if not isinstance(raw, str) or raw.strip() == "":
        return request
    try:
        parsed = json.loads(raw)
    except json.JSONDecodeError:
        return request
    if not isinstance(parsed, dict):
        return request
    merged: dict[str, Any] = dict(parsed)
    merged.update({key: value for key, value in request.items() if key != "args"})
    return merged


def dispatch(request: dict[str, Any]) -> dict[str, Any]:
    """按 op 分派请求——未知 op 显式拒绝（不静默）。

    Args:
        request: 请求对象（必含 op）。

    Returns:
        回执对象（错误态含 ok=false + error）。
    """
    request_id = request.get("id")
    request = unpack_args(request)
    op = request.get("op")
    if not isinstance(op, str) or op == "":
        return {
            "id": request_id,
            "ok": False,
            "error": "PY_OP_MISSING",
            "message": "缺少参数 op",
        }
    handler = HANDLERS.get(op)
    if handler is None:
        return {
            "id": request_id,
            "ok": False,
            "error": "PY_OP_UNKNOWN",
            "message": "未实现的 op："
            + op
            + "（现行 "
            + "/".join(sorted(HANDLERS))
            + "）",
        }
    try:
        reply = handler(request)
    except Exception as exc:  # noqa: BLE001 - 业务异常转协议错误，不吞掉
        log("op 执行异常（" + op + "）：" + traceback.format_exc())
        return {
            "id": request_id,
            "ok": False,
            "error": "PY_OP_FAILED",
            "message": type(exc).__name__ + ": " + str(exc),
        }
    reply["id"] = request_id
    return reply


def main() -> int:
    """服务主循环——自检 → ready → 逐行读请求并回执。

    Returns:
        进程退出码（0 = 正常收尾；2 = 环境缺失）。
    """
    sys.stdout.reconfigure(encoding="utf-8")  # type: ignore[union-attr]
    sys.stderr.reconfigure(encoding="utf-8")  # type: ignore[union-attr]
    sys.stdin.reconfigure(encoding="utf-8")  # type: ignore[union-attr]

    versions, problems = check_environment()
    if problems:
        log("环境自检失败（PY_SERVICE_DEPS）：" + "；".join(problems))
        return 2

    write_line(
        {
            "event": "ready",
            "protocol": PROTOCOL_VERSION,
            "python": sys.version.split()[0],
            "deps": versions,
        }
    )
    log("ready——pid=" + str(os.getpid()))

    for raw in sys.stdin:
        line = raw.strip()
        if line == "":
            continue
        try:
            request = json.loads(line)
        except json.JSONDecodeError as exc:
            log(
                "请求不是合法 JSON: "
                + type(exc).__name__
                + " —— 原文前 120 字: "
                + line[:120]
            )
            write_line(
                {
                    "id": None,
                    "ok": False,
                    "error": "PY_BAD_JSON",
                    "message": type(exc).__name__,
                }
            )
            continue
        if not isinstance(request, dict):
            log("请求不是 JSON 对象——已拒绝")
            write_line(
                {
                    "id": None,
                    "ok": False,
                    "error": "PY_BAD_REQUEST",
                    "message": "请求必须是 JSON 对象",
                }
            )
            continue
        write_line(dispatch(request))
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except KeyboardInterrupt:
        sys.exit(0)
