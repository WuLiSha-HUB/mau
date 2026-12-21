// tools_read.go —— GoCat 读写面六件（go-info / go-list / go-read / go-find-ref / go-patch / go-check）。
// 只用 Go 标准库：go/parser + go/ast + go/token（+ go/scanner 收语法错）。
// 协议与主文件同构：一行 JSON 进 / 一行 readReply 出。
package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// readReply 读写面回执——与判定面十二键分形（text / count / changedLines / path）。
type readReply struct {
	ID           string `json:"id"`
	OK           bool   `json:"ok"`
	Tool         string `json:"tool,omitempty"`
	Path         string `json:"path,omitempty"`
	Text         string `json:"text,omitempty"`
	Count        int    `json:"count,omitempty"`
	ChangedLines int    `json:"changedLines,omitempty"`
	Error        string `json:"error,omitempty"`
	Message      string `json:"message,omitempty"`
}

// readErr 读写面失败回执。
func readErr(id string, tool string, code string, message string) readReply {
	return readReply{ID: id, OK: false, Tool: tool, Error: code, Message: message}
}

// resolveCC 解析并校验 C 编译器——--cc 启动参数优先；空则回落 go env CC。
func resolveCC(goPath string) (string, string) {
	cc := ccPath
	if cc == "" {
		cmd := exec.Command(goPath, "env", "CC")
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		out, err := cmd.Output()
		if err == nil {
			cc = strings.TrimSpace(string(out))
		}
	}
	if cc == "" {
		return "", "C 编译器未配置——请在配置面填写 go.cc（gcc.exe 全路径）"
	}
	if strings.ContainsAny(cc, `/\`) {
		if _, err := os.Stat(cc); err != nil {
			return "", "C 编译器不存在: " + cc + "——请检查 go.cc"
		}
	}
	return cc, ""
}

// collectGoFiles 收集目录下 .go 文件（recursive=false 只扫直属）。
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

// declRow 声明行——种类 / 名字 / 起始行 / 结束行 / 签名行。
type declRow struct {
	kind  string
	name  string
	sig   string
	start int
	end   int
}

// lineAt 取源文件第 n 行（1 起，去首尾空白）。
func lineAt(lines []string, n int) string {
	if n >= 1 && n <= len(lines) {
		return strings.TrimSpace(lines[n-1])
	}
	return ""
}

// recvTypeName 方法接收者类型名（去掉指针与泛型参数）。
func recvTypeName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return recvTypeName(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr:
		return recvTypeName(t.X)
	case *ast.IndexListExpr:
		return recvTypeName(t.X)
	}
	return "?"
}

// declRows 汇总文件内全部顶层声明（func / method / type / const / var）。
func declRows(fset *token.FileSet, f *ast.File, srcLines []string) []declRow {
	var rows []declRow
	for _, d := range f.Decls {
		switch dd := d.(type) {
		case *ast.FuncDecl:
			kind := "func"
			name := dd.Name.Name
			if dd.Recv != nil && len(dd.Recv.List) > 0 {
				kind = "method"
				name = recvTypeName(dd.Recv.List[0].Type) + "." + dd.Name.Name
			}
			sp := fset.Position(dd.Pos()).Line
			ep := fset.Position(dd.End()).Line
			rows = append(rows, declRow{kind: kind, name: name, sig: lineAt(srcLines, sp), start: sp, end: ep})
		case *ast.GenDecl:
			for _, s := range dd.Specs {
				switch ss := s.(type) {
				case *ast.TypeSpec:
					sp := fset.Position(ss.Pos()).Line
					ep := fset.Position(ss.End()).Line
					rows = append(rows, declRow{kind: "type", name: ss.Name.Name, sig: lineAt(srcLines, sp), start: sp, end: ep})
				case *ast.ValueSpec:
					kind := "var"
					if dd.Tok == token.CONST {
						kind = "const"
					}
					for _, n := range ss.Names {
						sp := fset.Position(ss.Pos()).Line
						ep := fset.Position(ss.End()).Line
						rows = append(rows, declRow{kind: kind, name: n.Name, sig: lineAt(srcLines, sp), start: sp, end: ep})
					}
				}
			}
		}
	}
	return rows
}

// declSpan 声明行区间（含 doc 注释起点）。
type declSpan struct {
	start    int
	end      int
	docStart int
}

// findDecls 按符号名定位声明——函数名 / 类型名 / Type.Method。
func findDecls(fset *token.FileSet, f *ast.File, sym string) []declSpan {
	var out []declSpan
	for _, d := range f.Decls {
		switch dd := d.(type) {
		case *ast.FuncDecl:
			name := dd.Name.Name
			if dd.Recv != nil && len(dd.Recv.List) > 0 {
				name = recvTypeName(dd.Recv.List[0].Type) + "." + dd.Name.Name
			}
			if name == sym {
				sp := declSpan{start: fset.Position(dd.Pos()).Line, end: fset.Position(dd.End()).Line}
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
				sp := declSpan{start: fset.Position(s.Pos()).Line, end: fset.Position(s.End()).Line}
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

// collectDeclIdents 收集声明名 ident 集合（引用判定用）。
func collectDeclIdents(f *ast.File, m map[*ast.Ident]bool) {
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

// goCheckOp 语法层诊断——go/parser 逐文件（不解析引用）。
func goCheckOp(req request) readReply {
	p := req.Path
	if p == "" {
		p = req.Dir
	}
	if p == "" {
		return readErr(req.ID, "go-check", "GO_BAD_ARGS", "缺少参数 path（.go 文件或目录）")
	}
	info, err := os.Stat(p)
	if err != nil {
		return readErr(req.ID, "go-check", "GO_NOT_FOUND", "路径不存在: "+p)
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
				count = count + 1
			}
			continue
		}
		lines = append(lines, fmt.Sprintf("%s: %v", relSlash(base, f), perr))
		count = count + 1
	}
	return readReply{ID: req.ID, OK: count == 0, Tool: "go-check", Path: p, Text: strings.Join(lines, "\n"), Count: count}
}

// goListOp 声明清单——单文件或包内 func / method / type / const / var + 行号区间。
func goListOp(req request) readReply {
	p := req.Path
	if p == "" {
		p = req.File
	}
	if p == "" {
		return readErr(req.ID, "go-list", "GO_BAD_ARGS", "缺少参数 path（.go 文件或包目录）")
	}
	kindFilter := req.Kind
	if kindFilter != "" && kindFilter != "all" && kindFilter != "func" && kindFilter != "type" && kindFilter != "method" && kindFilter != "const" && kindFilter != "var" {
		return readErr(req.ID, "go-list", "GO_BAD_ARGS", "kind 非法值: "+kindFilter+"（func|type|method|const|var|all）")
	}
	info, err := os.Stat(p)
	if err != nil {
		return readErr(req.ID, "go-list", "GO_NOT_FOUND", "路径不存在: "+p)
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
		rows := declRows(fset, af, srcLines)
		out = append(out, fmt.Sprintf("── %s · package %s", relSlash(base, f), af.Name.Name))
		for _, r := range rows {
			if kindFilter != "" && kindFilter != "all" && r.kind != kindFilter {
				continue
			}
			count = count + 1
			out = append(out, fmt.Sprintf("  %s %s · L%d-%d · %s", r.kind, r.name, r.start, r.end, r.sig))
		}
	}
	return readReply{ID: req.ID, OK: true, Tool: "go-list", Path: p, Text: strings.Join(out, "\n"), Count: count}
}

// goReadOp 符号源码——符号空 = 文件概览；带行号（统一文件坐标系）。
func goReadOp(req request) readReply {
	file := req.File
	if file == "" {
		file = req.Path
	}
	if file == "" {
		return readErr(req.ID, "go-read", "GO_BAD_ARGS", "缺少参数 file")
	}
	fset := token.NewFileSet()
	af, perr := parser.ParseFile(fset, file, nil, parser.ParseComments)
	if perr != nil {
		return readErr(req.ID, "go-read", "GO_PARSE_FAIL", "解析失败: "+perr.Error())
	}
	src, err := os.ReadFile(file)
	if err != nil {
		return readErr(req.ID, "go-read", "GO_NOT_FOUND", "读取失败: "+file)
	}
	lines := strings.Split(string(src), "\n")
	sym := strings.TrimSpace(req.Symbol)
	if sym == "" {
		var out []string
		out = append(out, fmt.Sprintf("package %s", af.Name.Name))
		if len(af.Imports) > 0 {
			out = append(out, "imports:")
			for _, im := range af.Imports {
				ipos := fset.Position(im.Pos()).Line
				out = append(out, "  "+lineAt(lines, ipos))
			}
		}
		out = append(out, "decls:")
		for _, r := range declRows(fset, af, lines) {
			out = append(out, fmt.Sprintf("  %s %s · L%d-%d", r.kind, r.name, r.start, r.end))
		}
		return readReply{ID: req.ID, OK: true, Tool: "go-read", Path: file, Text: strings.Join(out, "\n")}
	}
	spans := findDecls(fset, af, sym)
	if len(spans) == 0 {
		return readErr(req.ID, "go-read", "GO_SYMBOL_NOT_FOUND", "符号不存在: "+sym)
	}
	if len(spans) > 1 {
		return readErr(req.ID, "go-read", "GO_SYMBOL_AMBIGUOUS", "符号多处命中: "+sym)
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
	return readReply{ID: req.ID, OK: true, Tool: "go-read", Path: file, Text: strings.Join(out, "\n")}
}

// goFindRefOp 引用查找——全目录 .go 文件 AST 级 ident 扫描（decl / ref）。
func goFindRefOp(req request) readReply {
	dir := req.Dir
	if dir == "" && req.File != "" {
		dir = filepath.Dir(req.File)
	}
	if dir == "" {
		return readErr(req.ID, "go-find-ref", "GO_BAD_ARGS", "缺少参数 dir（模块或包目录）")
	}
	sym := strings.TrimSpace(req.Symbol)
	if sym == "" {
		return readErr(req.ID, "go-find-ref", "GO_BAD_ARGS", "缺少参数 symbol")
	}
	ident := sym
	if i := strings.LastIndex(sym, "."); i >= 0 {
		ident = sym[i+1:]
	}
	info, err := os.Stat(dir)
	if err != nil {
		return readErr(req.ID, "go-find-ref", "GO_NOT_FOUND", "路径不存在: "+dir)
	}
	if !info.IsDir() {
		return readErr(req.ID, "go-find-ref", "GO_BAD_DIR", "dir 不是目录: "+dir)
	}
	files := collectGoFiles(dir, true)
	var out []string
	total := 0
	for _, f := range files {
		fset := token.NewFileSet()
		af, perr := parser.ParseFile(fset, f, nil, 0)
		if perr != nil {
			continue
		}
		declIdents := map[*ast.Ident]bool{}
		collectDeclIdents(af, declIdents)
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
			total = total + 1
			return true
		})
	}
	if total == 0 {
		return readErr(req.ID, "go-find-ref", "GO_SYMBOL_NOT_FOUND", "符号不存在: "+req.Symbol)
	}
	return readReply{ID: req.ID, OK: true, Tool: "go-find-ref", Path: dir, Text: strings.Join(out, "\n"), Count: total}
}

// diffLineCount 逐行比对差异行数。
func diffLineCount(a string, b string) int {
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
			n = n + 1
		}
	}
	return n
}

// goPatchOp 符号级替换——符号模式（symbol+body）或替换模式（old+new）；写后语法诊断。
func goPatchOp(req request) readReply {
	file := req.File
	if file == "" {
		file = req.Path
	}
	if file == "" {
		return readErr(req.ID, "go-patch", "GO_BAD_ARGS", "缺少参数 file")
	}
	st, err := os.Stat(file)
	if err != nil {
		return readErr(req.ID, "go-patch", "GO_NOT_FOUND", "路径不存在: "+file)
	}
	src, err := os.ReadFile(file)
	if err != nil {
		return readErr(req.ID, "go-patch", "GO_NOT_FOUND", "读取失败: "+file)
	}
	text := string(src)
	newText := ""
	if req.Symbol != "" {
		if req.Body == "" {
			return readErr(req.ID, "go-patch", "GO_BAD_ARGS", "符号模式需要 body")
		}
		fset := token.NewFileSet()
		af, perr := parser.ParseFile(fset, file, src, 0)
		if perr != nil {
			return readErr(req.ID, "go-patch", "GO_PARSE_FAIL", "解析失败: "+perr.Error())
		}
		spans := findDecls(fset, af, req.Symbol)
		if len(spans) == 0 {
			return readErr(req.ID, "go-patch", "GO_SYMBOL_NOT_FOUND", "符号不存在: "+req.Symbol)
		}
		if len(spans) > 1 {
			return readErr(req.ID, "go-patch", "GO_SYMBOL_AMBIGUOUS", "符号多处命中: "+req.Symbol)
		}
		lines := strings.Split(text, "\n")
		start := spans[0].start
		end := spans[0].end
		bodyLines := strings.Split(strings.TrimRight(req.Body, "\n"), "\n")
		newLines := append([]string{}, lines[:start-1]...)
		newLines = append(newLines, bodyLines...)
		if end < len(lines) {
			newLines = append(newLines, lines[end:]...)
		}
		newText = strings.Join(newLines, "\n")
	} else if req.Old != "" {
		n := strings.Count(text, req.Old)
		if n == 0 {
			return readErr(req.ID, "go-patch", "GO_BAD_ARGS", "old 未命中（锚点不存在）")
		}
		if n > 1 {
			return readErr(req.ID, "go-patch", "GO_BAD_ARGS", "old 多处命中（锚点不唯一）")
		}
		newText = strings.Replace(text, req.Old, req.New, 1)
	} else {
		return readErr(req.ID, "go-patch", "GO_BAD_ARGS", "缺少替换参数（symbol+body 或 old+new）")
	}
	werr := os.WriteFile(file, []byte(newText), st.Mode())
	if werr != nil {
		return readErr(req.ID, "go-patch", "GO_WRITE_FAIL", "写盘失败: "+werr.Error())
	}
	diag := ""
	fset2 := token.NewFileSet()
	_, perr2 := parser.ParseFile(fset2, file, nil, parser.AllErrors)
	if perr2 != nil {
		diag = perr2.Error()
	}
	return readReply{ID: req.ID, OK: perr2 == nil, Tool: "go-patch", Path: file, Text: diag, ChangedLines: diffLineCount(text, newText)}
}

// goInfoOp 工程口径——go.mod 摘要 + go env 关键项 + 包数 + 工具链版本。
func goInfoOp(req request, goPath string) readReply {
	dir := req.Dir
	if dir == "" {
		return readErr(req.ID, "go-info", "GO_BAD_ARGS", "缺少参数 dir（模块目录）")
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return readErr(req.ID, "go-info", "GO_BAD_DIR", "dir 不存在或不是目录: "+dir)
	}
	modSrc, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return readErr(req.ID, "go-info", "GO_NOT_MODULE", "未找到 go.mod："+dir)
	}
	modName := ""
	goVer := ""
	requires := 0
	replaces := 0
	inRequire := false
	inReplace := false
	for _, ln := range strings.Split(string(modSrc), "\n") {
		t := strings.TrimSpace(ln)
		if t == "" || strings.HasPrefix(t, "//") {
			continue
		}
		if strings.HasPrefix(t, "module ") {
			modName = strings.TrimSpace(strings.TrimPrefix(t, "module "))
			continue
		}
		if strings.HasPrefix(t, "go ") {
			goVer = strings.TrimSpace(strings.TrimPrefix(t, "go "))
			continue
		}
		if strings.HasPrefix(t, "require (") {
			inRequire = true
			continue
		}
		if strings.HasPrefix(t, "replace (") {
			inReplace = true
			continue
		}
		if t == ")" {
			inRequire = false
			inReplace = false
			continue
		}
		if strings.HasPrefix(t, "require ") {
			requires = requires + 1
			continue
		}
		if strings.HasPrefix(t, "replace ") {
			replaces = replaces + 1
			continue
		}
		if inRequire {
			requires = requires + 1
		} else if inReplace {
			replaces = replaces + 1
		}
	}
	pkgs := map[string]bool{}
	_ = filepath.Walk(dir, func(p string, fi os.FileInfo, werr error) error {
		if werr != nil {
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
	envOut := ""
	cmd := exec.Command(goPath, "env", "-json", "GOOS", "GOARCH", "CGO_ENABLED", "GOFLAGS")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, e := cmd.Output(); e == nil {
		envOut = strings.TrimSpace(string(out))
	}
	version, _ := readGoVersion(goPath)
	var b strings.Builder
	fmt.Fprintf(&b, "module: %s\ngo: %s\nrequire: %d\nreplace: %d\npackages: %d\ngo version: %s", modName, goVer, requires, replaces, len(pkgs), version)
	if envOut != "" {
		envMap := map[string]string{}
		if jerr := json.Unmarshal([]byte(envOut), &envMap); jerr == nil {
			b.WriteString("\ngo env:\n")
			for _, k := range []string{"GOOS", "GOARCH", "CGO_ENABLED", "GOFLAGS"} {
				b.WriteString("  " + k + ": " + envMap[k] + "\n")
			}
		}
	}
	return readReply{ID: req.ID, OK: true, Tool: "go-info", Path: dir, Text: b.String(), Count: len(pkgs)}
}
