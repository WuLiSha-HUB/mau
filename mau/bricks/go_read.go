package bricks

// GoCat 读写面六件（go.info / go.list / go.read / go.findRef / go.patch / go.check）——
// 语义对齐 C# tools/go/tools_read.go（只用标准库：go/parser + go/ast + go/token + go/scanner）：
//   - Info    ：go.mod 摘要（module / go / require 计数 / replace 计数）+ go env 关键项 + 包数 + 工具链版本
//   - List    ：单文件或包目录声明清单（func / method / type / const / var + 行号区间 + 签名）
//   - Read    ：符号源码（symbol 空 = 文件概览）带行号；文档注释随符号返回
//   - FindRef ：全目录 .go 文件 AST 级 ident 扫描（decl / ref）→ 相对路径:行:列: 种类 + 合计
//   - Patch   ：符号级替换（symbol+body 或 old+new）→ 写后语法诊断
//   - Check   ：语法层诊断（go/parser 逐文件，不解析引用）→ 文件:行:列: 消息 + 错误计数
//
// 路径面与判定面同规：受控根寻址（<根id>:<相对> / 绝对路径）→ 须落受控根内 →
// 失败面一律 ERR|GO_*| 文本，成功面 JSON（键序固定 ok / tool / path / text / count / changedLines）。

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"cathome5/mau/fs"
)

// goReadReplyJSON 读写面回执——键序固定 ok / tool / path / text / count / changedLines。
//
// count / changedLines 传 -1 表示该键省略（go.info 不带 changedLines，go.read 不带 count）。
func goReadReplyJSON(tool, path, text string, ok bool, count, changedLines int) string {
	var b strings.Builder
	b.WriteString(`{"ok":`)
	b.WriteString(strconv.FormatBool(ok))
	b.WriteString(`,"tool":`)
	b.WriteString(jsonString(tool))
	b.WriteString(`,"path":`)
	b.WriteString(jsonRelaxedString(path))
	b.WriteString(`,"text":`)
	b.WriteString(jsonRelaxedString(text))
	if count >= 0 {
		b.WriteString(`,"count":`)
		b.WriteString(strconv.Itoa(count))
	}
	if changedLines >= 0 {
		b.WriteString(`,"changedLines":`)
		b.WriteString(strconv.Itoa(changedLines))
	}
	b.WriteByte('}')
	return b.String()
}

// resolveGoPath 受控根寻址展开——返回绝对路径或 ERR|GO_*| 文本（越界 / 非法）。
func (s *GoService) resolveGoPath(raw string) (string, string) {
	base, _ := os.Getwd()
	full, _, code, msg, ok := fs.ResolveOwnedRoot(raw, s.roots.Snapshot(), base)
	if !ok {
		if code == fs.ErrOutOfScope {
			return "", "ERR|GO_OUT_OF_ROOT|路径超出受控根范围：" + full
		}
		return "", "ERR|GO_BAD_PATH|路径解析失败（" + raw + "）: " + msg
	}
	return full, ""
}

// collectGoFiles 收集目录下 .go 文件（recursive=false 只扫直属）。
//
// 递归时跳过隐藏目录 / vendor / testdata（根目录自身不跳）——与 C# collectGoFiles 同口径。
func collectGoFiles(dir string, recursive bool) []string {
	var files []string
	if recursive {
		_ = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
			if err != nil {
				return nil
			}
			if info.IsDir() {
				name := info.Name()
				if p != dir && (strings.HasPrefix(name, ".") || name == "vendor" || name == "testdata") {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(info.Name(), ".go") {
				files = append(files, p)
			}
			return nil
		})
	} else {
		entries, err := os.ReadDir(dir)
		if err == nil {
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				if strings.HasSuffix(e.Name(), ".go") {
					files = append(files, filepath.Join(dir, e.Name()))
				}
			}
		}
	}
	sort.Strings(files)
	return files
}

// relSlash 相对路径（斜杠形态）。
func relSlash(base string, p string) string {
	r, err := filepath.Rel(base, p)
	if err != nil {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(r)
}

// goDeclRow 声明行——种类 / 名字 / 起始行 / 结束行 / 签名行。
type goDeclRow struct {
	kind  string
	name  string
	sig   string
	start int
	end   int
}

// goLineAt 取源文件第 n 行（1 起，去首尾空白）。
func goLineAt(lines []string, n int) string {
	if n >= 1 && n <= len(lines) {
		return strings.TrimSpace(lines[n-1])
	}
	return ""
}

// goRecvTypeName 方法接收者类型名（去掉指针与泛型参数）。
func goRecvTypeName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return goRecvTypeName(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr:
		return goRecvTypeName(t.X)
	case *ast.IndexListExpr:
		return goRecvTypeName(t.X)
	}
	return "?"
}

// goDeclRows 汇总文件内全部顶层声明（func / method / type / const / var）。
func goDeclRows(fset *token.FileSet, f *ast.File, srcLines []string) []goDeclRow {
	var rows []goDeclRow
	for _, d := range f.Decls {
		switch dd := d.(type) {
		case *ast.FuncDecl:
			kind := "func"
			name := dd.Name.Name
			if dd.Recv != nil && len(dd.Recv.List) > 0 {
				kind = "method"
				name = goRecvTypeName(dd.Recv.List[0].Type) + "." + dd.Name.Name
			}
			sp := fset.Position(dd.Pos()).Line
			ep := fset.Position(dd.End()).Line
			rows = append(rows, goDeclRow{kind: kind, name: name, sig: goLineAt(srcLines, sp), start: sp, end: ep})
		case *ast.GenDecl:
			for _, s := range dd.Specs {
				switch ss := s.(type) {
				case *ast.TypeSpec:
					sp := fset.Position(ss.Pos()).Line
					ep := fset.Position(ss.End()).Line
					rows = append(rows, goDeclRow{kind: "type", name: ss.Name.Name, sig: goLineAt(srcLines, sp), start: sp, end: ep})
				case *ast.ValueSpec:
					kind := "var"
					if dd.Tok == token.CONST {
						kind = "const"
					}
					for _, n := range ss.Names {
						sp := fset.Position(ss.Pos()).Line
						ep := fset.Position(ss.End()).Line
						rows = append(rows, goDeclRow{kind: kind, name: n.Name, sig: goLineAt(srcLines, sp), start: sp, end: ep})
					}
				}
			}
		}
	}
	return rows
}

// goDeclSpan 声明行区间（含 doc 注释起点）。
type goDeclSpan struct {
	start    int
	end      int
	docStart int
}

// goFindDecls 按符号名定位声明——函数名 / 类型名 / Type.Method。
func goFindDecls(fset *token.FileSet, f *ast.File, sym string) []goDeclSpan {
	var out []goDeclSpan
	for _, d := range f.Decls {
		switch dd := d.(type) {
		case *ast.FuncDecl:
			name := dd.Name.Name
			if dd.Recv != nil && len(dd.Recv.List) > 0 {
				name = goRecvTypeName(dd.Recv.List[0].Type) + "." + dd.Name.Name
			}
			if name == sym {
				sp := goDeclSpan{start: fset.Position(dd.Pos()).Line, end: fset.Position(dd.End()).Line}
				if dd.Doc != nil {
					sp.docStart = fset.Position(dd.Doc.Pos()).Line
				}
				out = append(out, sp)
			}
		case *ast.GenDecl:
			for _, s := range dd.Specs {
				matched := false
				var doc *ast.CommentGroup
				switch ss := s.(type) {
				case *ast.TypeSpec:
					matched = ss.Name.Name == sym
					doc = ss.Doc
				case *ast.ValueSpec:
					for _, n := range ss.Names {
						if n.Name == sym {
							matched = true
							break
						}
					}
					doc = ss.Doc
				}
				if !matched {
					continue
				}
				sp := goDeclSpan{start: fset.Position(s.Pos()).Line, end: fset.Position(s.End()).Line}
				if doc != nil {
					sp.docStart = fset.Position(doc.Pos()).Line
				} else if dd.Doc != nil && !dd.Lparen.IsValid() {
					sp.docStart = fset.Position(dd.Doc.Pos()).Line
				}
				out = append(out, sp)
			}
		}
	}
	return out
}

// goCollectDeclIdents 收集声明名 ident 集合（引用判定用）。
func goCollectDeclIdents(f *ast.File, m map[*ast.Ident]bool) {
	for _, d := range f.Decls {
		switch dd := d.(type) {
		case *ast.FuncDecl:
			m[dd.Name] = true
		case *ast.GenDecl:
			for _, s := range dd.Specs {
				switch ss := s.(type) {
				case *ast.TypeSpec:
					m[ss.Name] = true
				case *ast.ValueSpec:
					for _, n := range ss.Names {
						m[n] = true
					}
				}
			}
		}
	}
}

// goDiffLineCount 逐行比对差异行数。
func goDiffLineCount(a string, b string) int {
	al := strings.Split(a, "\n")
	bl := strings.Split(b, "\n")
	n := 0
	max := len(al)
	if len(bl) > max {
		max = len(bl)
	}
	for i := 0; i < max; i++ {
		x := ""
		y := ""
		if i < len(al) {
			x = al[i]
		}
		if i < len(bl) {
			y = bl[i]
		}
		if x != y {
			n++
		}
	}
	return n
}

// goModSummary 解析 go.mod 摘要——module / go 版本 / require 计数 / replace 计数。
func goModSummary(src string) (modName, goVer string, requires, replaces int) {
	inRequire := false
	inReplace := false
	for _, ln := range strings.Split(src, "\n") {
		t := strings.TrimSpace(ln)
		if t == "" || strings.HasPrefix(t, "//") {
			continue
		}
		switch {
		case strings.HasPrefix(t, "module "):
			modName = strings.TrimSpace(strings.TrimPrefix(t, "module "))
		case strings.HasPrefix(t, "go "):
			goVer = strings.TrimSpace(strings.TrimPrefix(t, "go "))
		case strings.HasPrefix(t, "require ("):
			inRequire = true
		case strings.HasPrefix(t, "replace ("):
			inReplace = true
		case t == ")":
			inRequire = false
			inReplace = false
		case strings.HasPrefix(t, "require "):
			requires++
		case strings.HasPrefix(t, "replace "):
			replaces++
		case inRequire:
			requires++
		case inReplace:
			replaces++
		}
	}
	return
}

// goCountPackages 统计目录内包数（含 .go 文件的目录集合；跳过隐藏 / vendor / testdata）。
func goCountPackages(dir string) map[string]bool {
	pkgs := map[string]bool{}
	_ = filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if fi.IsDir() {
			name := fi.Name()
			if p != dir && (strings.HasPrefix(name, ".") || name == "vendor" || name == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(fi.Name(), ".go") {
			pkgs[filepath.Dir(p)] = true
		}
		return nil
	})
	return pkgs
}

// goToolchainVersion 读工具链版本（可执行文件路径或空）。
func (s *GoService) goToolchainVersion() string {
	goExe, errText := s.resolveGo()
	if errText != "" {
		return ""
	}
	out, err := runCaptured(goExe, []string{"version"}, 10000)
	if err != nil {
		return ""
	}
	for _, field := range strings.Fields(strings.TrimSpace(out)) {
		if strings.HasPrefix(field, "go") && len(field) > 2 {
			return strings.TrimPrefix(field, "go")
		}
	}
	return ""
}

// goEnvLines go env 关键项（GOOS / GOARCH / CGO_ENABLED / GOFLAGS）——工具链不可用时返回空串。
func (s *GoService) goEnvLines() string {
	goExe, errText := s.resolveGo()
	if errText != "" {
		return ""
	}
	out, err := runCaptured(goExe, []string{"env", "-json", "GOOS", "GOARCH", "CGO_ENABLED", "GOFLAGS"}, 10000)
	if err != nil {
		return ""
	}
	envMap := map[string]string{}
	if json.Unmarshal([]byte(strings.TrimSpace(out)), &envMap) != nil {
		return ""
	}
	var b strings.Builder
	for _, k := range []string{"GOOS", "GOARCH", "CGO_ENABLED", "GOFLAGS"} {
		b.WriteString("  " + k + ": " + envMap[k] + "\n")
	}
	return b.String()
}

// Info 执行 go.info——工程口径：go.mod 摘要 + go env 关键项 + 包数 + 工具链版本。
//
// 参数：dir（必填，模块目录）。ABI：JSON {ok,tool,path,text,count}；缺 go.mod → ERR|GO_NOT_MODULE。
func (s *GoService) Info(argsJSON string) string {
	if argsJSON == "" {
		argsJSON = "{}"
	}
	if bad := Validate(argsJSON, "dir", "dir", "", ""); bad != "" {
		return bad
	}
	dirRaw := Get(argsJSON, "dir")
	if dirRaw == ParseFail {
		return "ERR|GO_BAD_ARGS|工具参数 JSON 解析失败"
	}
	dir, errText := s.resolveGoPath(dirRaw)
	if errText != "" {
		return errText
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return "ERR|GO_BAD_DIR|dir 不存在或不是目录: " + dir
	}
	modSrc, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return "ERR|GO_NOT_MODULE|未找到 go.mod：" + dir
	}
	modName, goVer, requires, replaces := goModSummary(string(modSrc))
	pkgs := goCountPackages(dir)
	version := s.goToolchainVersion()
	var b strings.Builder
	fmt.Fprintf(&b, "module: %s\ngo: %s\nrequire: %d\nreplace: %d\npackages: %d\ngo version: %s",
		modName, goVer, requires, replaces, len(pkgs), version)
	if envLines := s.goEnvLines(); envLines != "" {
		b.WriteString("\ngo env:\n")
		b.WriteString(envLines)
	}
	return goReadReplyJSON("go-info", dir, b.String(), true, len(pkgs), -1)
}

// List 执行 go.list——声明清单：单文件或包内 func / method / type / const / var + 行号区间 + 签名。
//
// 参数：path（必填，.go 文件或包目录）/ kind（可选过滤：func|type|method|const|var|all）。
func (s *GoService) List(argsJSON string) string {
	if argsJSON == "" {
		argsJSON = "{}"
	}
	if bad := Validate(argsJSON, "path kind", "path", "kind", "func|type|method|const|var|all"); bad != "" {
		return bad
	}
	pathRaw := Get(argsJSON, "path")
	kindFilter := Get(argsJSON, "kind")
	if pathRaw == ParseFail || kindFilter == ParseFail {
		return "ERR|GO_BAD_ARGS|工具参数 JSON 解析失败"
	}
	p, errText := s.resolveGoPath(pathRaw)
	if errText != "" {
		return errText
	}
	info, err := os.Stat(p)
	if err != nil {
		return "ERR|GO_NOT_FOUND|路径不存在: " + p
	}
	var files []string
	base := p
	if info.IsDir() {
		files = collectGoFiles(p, false)
	} else {
		files = []string{p}
		base = filepath.Dir(p)
	}
	var out []string
	count := 0
	for _, f := range files {
		fset := token.NewFileSet()
		af, perr := parser.ParseFile(fset, f, nil, parser.ParseComments)
		if perr != nil {
			out = append(out, "parse error: "+relSlash(base, f)+": "+perr.Error())
			continue
		}
		src, _ := os.ReadFile(f)
		srcLines := strings.Split(string(src), "\n")
		rows := goDeclRows(fset, af, srcLines)
		out = append(out, fmt.Sprintf("── %s · package %s", relSlash(base, f), af.Name.Name))
		for _, r := range rows {
			if kindFilter != "" && kindFilter != "all" && r.kind != kindFilter {
				continue
			}
			count++
			out = append(out, fmt.Sprintf("  %s %s · L%d-%d · %s", r.kind, r.name, r.start, r.end, r.sig))
		}
	}
	return goReadReplyJSON("go-list", p, strings.Join(out, "\n"), true, count, -1)
}

// Read 执行 go.read——符号源码；symbol 空 = 文件概览；带行号（统一文件坐标系）。
//
// 参数：file（必填）/ symbol（可选：函数名 / 类型名 / Type.Method）。符号不存在 → ERR|GO_SYMBOL_NOT_FOUND。
func (s *GoService) Read(argsJSON string) string {
	if argsJSON == "" {
		argsJSON = "{}"
	}
	if bad := Validate(argsJSON, "file symbol", "file", "", ""); bad != "" {
		return bad
	}
	fileRaw := Get(argsJSON, "file")
	symbol := Get(argsJSON, "symbol")
	if fileRaw == ParseFail || symbol == ParseFail {
		return "ERR|GO_BAD_ARGS|工具参数 JSON 解析失败"
	}
	file, errText := s.resolveGoPath(fileRaw)
	if errText != "" {
		return errText
	}
	if _, err := os.Stat(file); err != nil {
		return "ERR|GO_NOT_FOUND|路径不存在: " + file
	}
	fset := token.NewFileSet()
	af, perr := parser.ParseFile(fset, file, nil, parser.ParseComments)
	if perr != nil {
		return "ERR|GO_PARSE_FAIL|解析失败: " + perr.Error()
	}
	src, err := os.ReadFile(file)
	if err != nil {
		return "ERR|GO_NOT_FOUND|读取失败: " + file
	}
	lines := strings.Split(string(src), "\n")
	sym := strings.TrimSpace(symbol)
	if sym == "" {
		var out []string
		out = append(out, fmt.Sprintf("package %s", af.Name.Name))
		if len(af.Imports) > 0 {
			out = append(out, "imports:")
			for _, im := range af.Imports {
				ipos := fset.Position(im.Pos()).Line
				out = append(out, "  "+goLineAt(lines, ipos))
			}
		}
		out = append(out, "decls:")
		for _, r := range goDeclRows(fset, af, lines) {
			out = append(out, fmt.Sprintf("  %s %s · L%d-%d", r.kind, r.name, r.start, r.end))
		}
		return goReadReplyJSON("go-read", file, strings.Join(out, "\n"), true, -1, -1)
	}
	spans := goFindDecls(fset, af, sym)
	if len(spans) == 0 {
		return "ERR|GO_SYMBOL_NOT_FOUND|符号不存在: " + sym
	}
	if len(spans) > 1 {
		return "ERR|GO_SYMBOL_AMBIGUOUS|符号多处命中: " + sym
	}
	sp := spans[0]
	from := sp.start
	if sp.docStart > 0 {
		from = sp.docStart
	}
	var out []string
	for i := from; i <= sp.end && i <= len(lines); i++ {
		out = append(out, fmt.Sprintf("%d: %s", i, lines[i-1]))
	}
	return goReadReplyJSON("go-read", file, strings.Join(out, "\n"), true, -1, -1)
}

// FindRef 执行 go.findRef——全目录 .go 文件 AST 级 ident 扫描（decl / ref）。
//
// 参数：dir（必填）/ symbol（必填：函数名 / 类型名 / Type.Method——取末段 ident）/ file（可选：限定只扫该文件）。
// 零命中 → ERR|GO_SYMBOL_NOT_FOUND（A480）。
func (s *GoService) FindRef(argsJSON string) string {
	if argsJSON == "" {
		argsJSON = "{}"
	}
	if bad := Validate(argsJSON, "dir symbol file", "dir symbol", "", ""); bad != "" {
		return bad
	}
	dirRaw := Get(argsJSON, "dir")
	symbol := Get(argsJSON, "symbol")
	fileRaw := Get(argsJSON, "file")
	if dirRaw == ParseFail || symbol == ParseFail || fileRaw == ParseFail {
		return "ERR|GO_BAD_ARGS|工具参数 JSON 解析失败"
	}
	dir, errText := s.resolveGoPath(dirRaw)
	if errText != "" {
		return errText
	}
	sym := strings.TrimSpace(symbol)
	if sym == "" {
		return "ERR|GO_BAD_ARGS|缺少参数 symbol"
	}
	ident := sym
	if i := strings.LastIndex(sym, "."); i >= 0 {
		ident = sym[i+1:]
	}
	info, err := os.Stat(dir)
	if err != nil {
		return "ERR|GO_NOT_FOUND|路径不存在: " + dir
	}
	if !info.IsDir() {
		return "ERR|GO_BAD_DIR|dir 不是目录: " + dir
	}
	files := collectGoFiles(dir, true)
	if strings.TrimSpace(fileRaw) != "" {
		absFile, fileErr := s.resolveGoPath(fileRaw)
		if fileErr != "" {
			return fileErr
		}
		if _, err := os.Stat(absFile); err != nil {
			return "ERR|GO_NOT_FOUND|路径不存在: " + absFile
		}
		files = []string{absFile}
	}
	var out []string
	total := 0
	for _, f := range files {
		fset := token.NewFileSet()
		af, perr := parser.ParseFile(fset, f, nil, 0)
		if perr != nil {
			continue
		}
		declIdents := map[*ast.Ident]bool{}
		goCollectDeclIdents(af, declIdents)
		ast.Inspect(af, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok || id.Name != ident {
				return true
			}
			kind := "ref"
			if declIdents[id] {
				kind = "decl"
			}
			pos := fset.Position(id.Pos())
			out = append(out, fmt.Sprintf("%s:%d:%d: %s", relSlash(dir, f), pos.Line, pos.Column, kind))
			total++
			return true
		})
	}
	if total == 0 {
		return "ERR|GO_SYMBOL_NOT_FOUND|符号不存在: " + symbol
	}
	return goReadReplyJSON("go-find-ref", dir, strings.Join(out, "\n"), true, total, -1)
}

// Patch 执行 go.patch——符号级替换（symbol+body 整段替换 / old+new 唯一锚点替换）；写后语法诊断。
//
// 参数：file（必填）/ symbol + body（符号模式）或 old + new（替换模式）二选一。
func (s *GoService) Patch(argsJSON string) string {
	if argsJSON == "" {
		argsJSON = "{}"
	}
	if bad := Validate(argsJSON, "file symbol body old new", "file", "", ""); bad != "" {
		return bad
	}
	fileRaw := Get(argsJSON, "file")
	symbol := Get(argsJSON, "symbol")
	body := Get(argsJSON, "body")
	oldText := Get(argsJSON, "old")
	newText := Get(argsJSON, "new")
	if fileRaw == ParseFail || symbol == ParseFail || body == ParseFail || oldText == ParseFail || newText == ParseFail {
		return "ERR|GO_BAD_ARGS|工具参数 JSON 解析失败"
	}
	if symbol == "" && oldText == "" {
		return "ERR|GO_BAD_ARGS|缺少替换参数（symbol+body 或 old+new）"
	}
	if symbol != "" && oldText != "" {
		return "ERR|GO_BAD_ARGS|须二选一——符号模式（symbol + body）或替换模式（old + new）"
	}
	file, errText := s.resolveGoPath(fileRaw)
	if errText != "" {
		return errText
	}
	st, err := os.Stat(file)
	if err != nil {
		return "ERR|GO_NOT_FOUND|路径不存在: " + file
	}
	src, err := os.ReadFile(file)
	if err != nil {
		return "ERR|GO_NOT_FOUND|读取失败: " + file
	}
	text := string(src)
	newSource := ""
	if symbol != "" {
		if body == "" {
			return "ERR|GO_BAD_ARGS|符号模式需要 body"
		}
		fset := token.NewFileSet()
		af, perr := parser.ParseFile(fset, file, src, 0)
		if perr != nil {
			return "ERR|GO_PARSE_FAIL|解析失败: " + perr.Error()
		}
		spans := goFindDecls(fset, af, symbol)
		if len(spans) == 0 {
			return "ERR|GO_SYMBOL_NOT_FOUND|符号不存在: " + symbol
		}
		if len(spans) > 1 {
			return "ERR|GO_SYMBOL_AMBIGUOUS|符号多处命中: " + symbol
		}
		lines := strings.Split(text, "\n")
		start := spans[0].start
		end := spans[0].end
		bodyLines := strings.Split(strings.TrimRight(body, "\n"), "\n")
		newLines := append([]string{}, lines[:start-1]...)
		newLines = append(newLines, bodyLines...)
		if end < len(lines) {
			newLines = append(newLines, lines[end:]...)
		}
		newSource = strings.Join(newLines, "\n")
	} else {
		n := strings.Count(text, oldText)
		if n == 0 {
			return "ERR|GO_BAD_ARGS|old 未命中（锚点不存在）"
		}
		if n > 1 {
			return "ERR|GO_BAD_ARGS|old 多处命中（锚点不唯一）"
		}
		newSource = strings.Replace(text, oldText, newText, 1)
	}
	if werr := os.WriteFile(file, []byte(newSource), st.Mode()); werr != nil {
		return "ERR|GO_WRITE_FAIL|写盘失败: " + werr.Error()
	}
	diag := ""
	fset2 := token.NewFileSet()
	_, perr2 := parser.ParseFile(fset2, file, nil, parser.AllErrors)
	if perr2 != nil {
		diag = perr2.Error()
	}
	changed := goDiffLineCount(text, newSource)
	return goReadReplyJSON("go-patch", file, diag, perr2 == nil, -1, changed)
}

// Check 执行 go.check——语法层诊断（go/parser 逐文件，不解析引用）→ 文件:行:列: 消息 + 错误计数。
//
// 参数：path（必填，.go 文件或目录）。count=0 → ok=true；类型 / 引用错误归 go-build。
func (s *GoService) Check(argsJSON string) string {
	if argsJSON == "" {
		argsJSON = "{}"
	}
	if bad := Validate(argsJSON, "path", "path", "", ""); bad != "" {
		return bad
	}
	pathRaw := Get(argsJSON, "path")
	if pathRaw == ParseFail {
		return "ERR|GO_BAD_ARGS|工具参数 JSON 解析失败"
	}
	p, errText := s.resolveGoPath(pathRaw)
	if errText != "" {
		return errText
	}
	info, err := os.Stat(p)
	if err != nil {
		return "ERR|GO_NOT_FOUND|路径不存在: " + p
	}
	var files []string
	base := p
	if info.IsDir() {
		files = collectGoFiles(p, true)
	} else {
		files = []string{p}
		base = filepath.Dir(p)
	}
	var lines []string
	count := 0
	for _, f := range files {
		fset := token.NewFileSet()
		_, perr := parser.ParseFile(fset, f, nil, parser.AllErrors)
		if perr == nil {
			continue
		}
		if el, ok := perr.(scanner.ErrorList); ok {
			for _, e := range el {
				lines = append(lines, fmt.Sprintf("%s:%d:%d: %s", relSlash(base, e.Pos.Filename), e.Pos.Line, e.Pos.Column, e.Msg))
				count++
			}
			continue
		}
		lines = append(lines, fmt.Sprintf("%s: %v", relSlash(base, f), perr))
		count++
	}
	return goReadReplyJSON("go-check", p, strings.Join(lines, "\n"), count == 0, count, -1)
}
