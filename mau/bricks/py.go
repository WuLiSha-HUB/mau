package bricks

// PY 十二件积木——PyCat 工具执行面（对齐 C# BRIK-PY-001..013，缺 003 py.service 已退役）。
//
// 面分组：
//   - 执行面 4：py.run（同步）· py.run_async（异步投递）· py.list（任务清单）· py.get（回执拉取）
//   - 书写面 8：py.info · py.check · py.symbols（工具 py-list）· py.read · py.find_ref ·
//     py.patch · py.docstring · py.lint——参数校验 → 受控根寻址展开 → 转调 pytools 常驻服务 Invoke
//
// 口径：参数面零容忍（Validate；catId 保留键放行）；服务层 ERR| 文本按工具成功返回
// （失败原因对 Dog 可见），参数面 / 寻址 / 服务未注入按工具失败返回。

import (
	"os"

	"cathome5/mau/fs"
)

// ── 执行面 4 件 ──

// PyRun 执行 py.run——同步短命脚本执行（起-跑-退）。
func PyRun(py *PyService, argsJSON string) (string, bool) {
	if bad := Validate(argsJSON, "script args cwd timeout_ms", "script", "", ""); bad != "" {
		return bad, false
	}
	if py == nil {
		return "ERR|PY_NO_SERVICE|宿主未注入 IPyService", false
	}
	return py.Run(argsJSON), true
}

// PyRunAsync 执行 py.run_async——异步投递（立即返回任务号，后台起-跑-退）。
func PyRunAsync(py *PyService, argsJSON string) (string, bool) {
	if bad := Validate(argsJSON, "script args cwd", "script", "", ""); bad != "" {
		return bad, false
	}
	if py == nil {
		return "ERR|PY_NO_SERVICE|宿主未注入 IPyService", false
	}
	return py.RunAsync(argsJSON), true
}

// PyList 执行 py.list——异步任务清单（运行中 + 已完成；本工具无参数）。
func PyList(py *PyService, argsJSON string) (string, bool) {
	if argsJSON != "" {
		if bad := Validate(argsJSON, "", "", "", ""); bad != "" {
			return bad, false
		}
	}
	if py == nil {
		return "ERR|PY_NO_SERVICE|宿主未注入 IPyService", false
	}
	return py.List(argsJSON), true
}

// PyGet 执行 py.get——拉取异步任务回执（运行中给状态；已完成给全量并出表）。
func PyGet(py *PyService, argsJSON string) (string, bool) {
	if bad := Validate(argsJSON, "id", "id", "", ""); bad != "" {
		return bad, false
	}
	if py == nil {
		return "ERR|PY_NO_SERVICE|宿主未注入 IPyService", false
	}
	return py.Get(argsJSON), true
}

// ── 书写面 8 件 ──

// PyInfo 执行 py.info——py 工程口径（转调 pytools 服务的 info op）。
func PyInfo(svc *fs.Service, py *PyService, argsJSON string) (string, bool) {
	if bad := Validate(argsJSON, "path", "", "", ""); bad != "" {
		return bad, false
	}
	path := Get(argsJSON, "path")
	if path == ParseFail {
		return "ERR|PY_BAD_ARGS|工具参数 JSON 解析失败", false
	}
	newArgs := argsJSON
	if path != "" {
		absPath, errText := pyExpandPath(svc, path)
		if errText != "" {
			return errText, false
		}
		newArgs = `{"path":` + jsonString(absPath) + `}`
	}
	return pyInvokeTools(py, "info", newArgs)
}

// PyCheck 执行 py.check——py 逐文件语法诊断（compile 语义）。
func PyCheck(svc *fs.Service, py *PyService, argsJSON string) (string, bool) {
	if bad := Validate(argsJSON, "path", "path", "", ""); bad != "" {
		return bad, false
	}
	path := Get(argsJSON, "path")
	if path == ParseFail {
		return "ERR|PY_BAD_ARGS|工具参数 JSON 解析失败", false
	}
	absPath, errText := pyExpandPath(svc, path)
	if errText != "" {
		return errText, false
	}
	return pyInvokeTools(py, "check", `{"path":`+jsonString(absPath)+`}`)
}

// PySymbols 执行 py.symbols——py 符号清单（工具名 py-list；op=list）。
func PySymbols(svc *fs.Service, py *PyService, argsJSON string) (string, bool) {
	if bad := Validate(argsJSON, "path kind", "path", "kind", "all|class|function|method|const"); bad != "" {
		return bad, false
	}
	path := Get(argsJSON, "path")
	kind := Get(argsJSON, "kind")
	if path == ParseFail || kind == ParseFail {
		return "ERR|PY_BAD_ARGS|工具参数 JSON 解析失败", false
	}
	absPath, errText := pyExpandPath(svc, path)
	if errText != "" {
		return errText, false
	}
	newArgs := `{"path":` + jsonString(absPath) + `}`
	if kind != "" {
		newArgs = `{"path":` + jsonString(absPath) + `,"kind":` + jsonString(kind) + `}`
	}
	return pyInvokeTools(py, "list", newArgs)
}

// PyRead 执行 py.read——py 符号源码读取（symbol 空 = 文件概览）。
func PyRead(svc *fs.Service, py *PyService, argsJSON string) (string, bool) {
	if bad := Validate(argsJSON, "file symbol", "file", "", ""); bad != "" {
		return bad, false
	}
	file := Get(argsJSON, "file")
	symbol := Get(argsJSON, "symbol")
	if file == ParseFail || symbol == ParseFail {
		return "ERR|PY_BAD_ARGS|工具参数 JSON 解析失败", false
	}
	absFile, errText := pyExpandPath(svc, file)
	if errText != "" {
		return errText, false
	}
	newArgs := `{"file":` + jsonString(absFile) + `}`
	if symbol != "" {
		newArgs = `{"file":` + jsonString(absFile) + `,"symbol":` + jsonString(symbol) + `}`
	}
	return pyInvokeTools(py, "read", newArgs)
}

// PyFindRef 执行 py.find_ref——py 符号全引用（AST 扫描）。
func PyFindRef(svc *fs.Service, py *PyService, argsJSON string) (string, bool) {
	if bad := Validate(argsJSON, "path symbol", "path symbol", "", ""); bad != "" {
		return bad, false
	}
	path := Get(argsJSON, "path")
	symbol := Get(argsJSON, "symbol")
	if path == ParseFail || symbol == ParseFail {
		return "ERR|PY_BAD_ARGS|工具参数 JSON 解析失败", false
	}
	absPath, errText := pyExpandPath(svc, path)
	if errText != "" {
		return errText, false
	}
	newArgs := `{"path":` + jsonString(absPath) + `,"symbol":` + jsonString(symbol) + `}`
	return pyInvokeTools(py, "find_ref", newArgs)
}

// PyPatch 执行 py.patch——py 改写（符号模式 symbol+body / 替换模式 old+new）。
func PyPatch(svc *fs.Service, py *PyService, argsJSON string) (string, bool) {
	if bad := Validate(argsJSON, "file symbol body old new", "file", "", ""); bad != "" {
		return bad, false
	}
	file := Get(argsJSON, "file")
	symbol := Get(argsJSON, "symbol")
	body := Get(argsJSON, "body")
	oldText := Get(argsJSON, "old")
	newText := Get(argsJSON, "new")
	if file == ParseFail || symbol == ParseFail || body == ParseFail ||
		oldText == ParseFail || newText == ParseFail {
		return "ERR|PY_BAD_ARGS|工具参数 JSON 解析失败", false
	}
	absFile, errText := pyExpandPath(svc, file)
	if errText != "" {
		return errText, false
	}
	newArgs := `{"file":` + jsonString(absFile) + `,"old":` + jsonString(oldText) + `,"new":` + jsonString(newText) + `}`
	if symbol != "" {
		newArgs = `{"file":` + jsonString(absFile) + `,"symbol":` + jsonString(symbol) + `,"body":` + jsonString(body) + `}`
	}
	return pyInvokeTools(py, "patch", newArgs)
}

// PyDocstring 执行 py.docstring——py docstring 缺口扫描。
func PyDocstring(svc *fs.Service, py *PyService, argsJSON string) (string, bool) {
	return pyPathOp(svc, py, argsJSON, "docstring")
}

// PyLint 执行 py.lint——py 规范扫描（ruff 显式规则族）。
func PyLint(svc *fs.Service, py *PyService, argsJSON string) (string, bool) {
	return pyPathOp(svc, py, argsJSON, "lint")
}

// pyPathOp 是「只收 path」书写面的共用体——校验 path 必填 → 展开 → op 转调。
func pyPathOp(svc *fs.Service, py *PyService, argsJSON, op string) (string, bool) {
	if bad := Validate(argsJSON, "path", "path", "", ""); bad != "" {
		return bad, false
	}
	path := Get(argsJSON, "path")
	if path == ParseFail {
		return "ERR|PY_BAD_ARGS|工具参数 JSON 解析失败", false
	}
	absPath, errText := pyExpandPath(svc, path)
	if errText != "" {
		return errText, false
	}
	return pyInvokeTools(py, op, `{"path":`+jsonString(absPath)+`}`)
}

// pyExpandPath 受控根寻址展开——<根id>:<相对> 或绝对路径 → 绝对路径。
//
// 基准取进程工作目录（对齐 C# Environment.CurrentDirectory）；svc 为 nil 时原样透传。
// 失败文案逐字对齐 C# EXPandPath：ERR|PY_BAD_PATH|路径解析失败（<raw>）: <code>。
func pyExpandPath(svc *fs.Service, raw string) (string, string) {
	if svc == nil {
		return raw, ""
	}
	base, _ := os.Getwd()
	full, _, code, _, ok := fs.ResolveOwnedRoot(raw, svc.RootList(), base)
	if !ok {
		return "", "ERR|PY_BAD_PATH|路径解析失败（" + raw + "）: " + code
	}
	return full, ""
}

// pyInvokeTools 转调 pytools 常驻服务——op + args（args = 工具参数 JSON 文本，服务侧 unpack_args 解包）。
func pyInvokeTools(py *PyService, op, argsJSON string) (string, bool) {
	if py == nil {
		return "ERR|PY_SERVICE_NOT_INJECTED|宿主未注入 IPyHostService", false
	}
	payload := `{"op":` + jsonString(op) + `,"args":` + jsonString(argsJSON) + `}`
	return py.Invoke("pytools", payload), true
}
