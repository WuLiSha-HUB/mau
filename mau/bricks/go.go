package bricks

// GO 十件积木——GoCat 工具执行面（判定面 go.build / go.test / go.vet / go.fmt + 读写面
// go.info / go.list / go.read / go.findRef / go.patch / go.check；语义对照 C# GoCat 十件）。
//
// 语义：薄壳只做两件事——服务未注入报 GO_NO_SERVICE → 交服务层。
// 参数面校验归服务层（GoService 各方法内 Validate）：判定面四件参数全可选（dir / path / output /
// args / filter / count1 / verbose / race / mode / timeout_ms），故空载荷视同 {}，不判 BAD_ARGS；
// 读写面六件各带必填（go.info:dir · go.list:path · go.read:file · go.findRef:dir+symbol ·
// go.patch:file · go.check:path）——缺失 / 未知键 / 枚举非法一律 ERR|BAD_ARGS。
// 服务层 ERR| 文本按工具成功返回（失败原因对 Dog 可见）。

// GoBuild 执行 go.build——编译裁决唯一权威（go build）。
func GoBuild(goSvc *GoService, argsJSON string) (string, bool) {
	if goSvc == nil {
		return "ERR|GO_NO_SERVICE|宿主未注入 GoService", false
	}
	return goSvc.Build(argsJSON), true
}

// GoTest 执行 go.test——跑测（go test；cached 是缓存命中，不是没跑）。
func GoTest(goSvc *GoService, argsJSON string) (string, bool) {
	if goSvc == nil {
		return "ERR|GO_NO_SERVICE|宿主未注入 GoService", false
	}
	return goSvc.Test(argsJSON), true
}

// GoVet 执行 go.vet——官方静态检查（go vet）。
func GoVet(goSvc *GoService, argsJSON string) (string, bool) {
	if goSvc == nil {
		return "ERR|GO_NO_SERVICE|宿主未注入 GoService", false
	}
	return goSvc.Vet(argsJSON), true
}

// GoFmt 执行 go.fmt——格式门禁（gofmt -l 干跑 / -w 写盘）。
func GoFmt(goSvc *GoService, argsJSON string) (string, bool) {
	if goSvc == nil {
		return "ERR|GO_NO_SERVICE|宿主未注入 GoService", false
	}
	return goSvc.Fmt(argsJSON), true
}

// GoInfo 执行 go.info——工程口径（go.mod 摘要 + go env 关键项 + 包数 + 工具链版本）。
func GoInfo(goSvc *GoService, argsJSON string) (string, bool) {
	if goSvc == nil {
		return "ERR|GO_NO_SERVICE|宿主未注入 GoService", false
	}
	return goSvc.Info(argsJSON), true
}

// GoList 执行 go.list——声明清单（func / method / type / const / var + 行号区间 + 签名）。
func GoList(goSvc *GoService, argsJSON string) (string, bool) {
	if goSvc == nil {
		return "ERR|GO_NO_SERVICE|宿主未注入 GoService", false
	}
	return goSvc.List(argsJSON), true
}

// GoRead 执行 go.read——符号源码（symbol 空 = 文件概览；带行号）。
func GoRead(goSvc *GoService, argsJSON string) (string, bool) {
	if goSvc == nil {
		return "ERR|GO_NO_SERVICE|宿主未注入 GoService", false
	}
	return goSvc.Read(argsJSON), true
}

// GoFindRef 执行 go.findRef——引用查找（AST 级 ident 扫描 decl / ref）。
func GoFindRef(goSvc *GoService, argsJSON string) (string, bool) {
	if goSvc == nil {
		return "ERR|GO_NO_SERVICE|宿主未注入 GoService", false
	}
	return goSvc.FindRef(argsJSON), true
}

// GoPatch 执行 go.patch——符号级替换（symbol+body 或 old+new）写后语法诊断。
func GoPatch(goSvc *GoService, argsJSON string) (string, bool) {
	if goSvc == nil {
		return "ERR|GO_NO_SERVICE|宿主未注入 GoService", false
	}
	return goSvc.Patch(argsJSON), true
}

// GoCheck 执行 go.check——语法层诊断（go/parser 逐文件，不解析引用）。
func GoCheck(goSvc *GoService, argsJSON string) (string, bool) {
	if goSvc == nil {
		return "ERR|GO_NO_SERVICE|宿主未注入 GoService", false
	}
	return goSvc.Check(argsJSON), true
}
