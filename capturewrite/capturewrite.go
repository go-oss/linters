package capturewrite

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

const (
	doc = `report direct writes from closures to local variables declared in enclosing functions`

	lineDirectivePrefix  = "//capturewrite:"
	blockDirectivePrefix = "/*capturewrite:"
)

// Analyzer reports direct writes from closures to local variables declared in
// enclosing functions.
var Analyzer = &analysis.Analyzer{
	Name:     "capturewrite",
	Doc:      doc,
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

type funcInfo struct {
	node      ast.Node
	isFuncLit bool
	scope     *types.Scope
	parent    *funcInfo
}

type directive struct {
	pos        token.Pos
	end        token.Pos
	targetLine int
}

type candidate struct {
	ident    *ast.Ident
	declVar  *types.Var
	stmtLine int
}

type fileState struct {
	directives   []directive
	invalidDiags []analysis.Diagnostic
	stmtsByLine  map[int]int
	candidates   []candidate
}

type walker struct {
	pass             *analysis.Pass
	fileStates       map[*ast.File]*fileState
	funcByScope      map[*types.Scope]*funcInfo
	varDeclFuncCache map[*types.Var]*funcInfo
	funcStack        []*funcInfo
	curFile          *fileState
}

func run(pass *analysis.Pass) (any, error) {
	insp := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)

	fileStates := make(map[*ast.File]*fileState, len(pass.Files))
	for _, f := range pass.Files {
		if ast.IsGenerated(f) {
			continue
		}
		fileStates[f] = parseFileDirectives(pass, f)
	}

	w := &walker{
		pass:             pass,
		fileStates:       fileStates,
		funcByScope:      make(map[*types.Scope]*funcInfo),
		varDeclFuncCache: make(map[*types.Var]*funcInfo),
	}

	insp.Nodes(nil, w.visit)

	var diags []analysis.Diagnostic
	for _, f := range pass.Files {
		fs := fileStates[f]
		if fs == nil {
			continue
		}
		diags = append(diags, buildFileDiagnostics(fs)...)
	}

	slices.SortFunc(diags, func(a, b analysis.Diagnostic) int {
		return cmp.Or(
			cmp.Compare(a.Pos, b.Pos),
			cmp.Compare(a.End, b.End),
			strings.Compare(a.Message, b.Message),
		)
	})

	for _, d := range diags {
		pass.Report(d)
	}
	return nil, nil
}

func (w *walker) topFunc() *funcInfo {
	if len(w.funcStack) == 0 {
		return nil
	}
	return w.funcStack[len(w.funcStack)-1]
}

func (w *walker) pushFunc(node ast.Node, funcType *ast.FuncType, isFuncLit bool) {
	scope := w.pass.TypesInfo.Scopes[funcType]
	info := &funcInfo{
		node:      node,
		isFuncLit: isFuncLit,
		scope:     scope,
		parent:    w.topFunc(),
	}
	if scope != nil {
		w.funcByScope[scope] = info
	}
	w.funcStack = append(w.funcStack, info)
}

func (w *walker) popFunc() {
	w.funcStack = w.funcStack[:len(w.funcStack)-1]
}

func (w *walker) resolveDeclFunc(v *types.Var) *funcInfo {
	if fn, ok := w.varDeclFuncCache[v]; ok {
		return fn
	}
	var resolved *funcInfo
	for s := v.Parent(); s != nil; s = s.Parent() {
		if fn, ok := w.funcByScope[s]; ok {
			resolved = fn
			break
		}
	}
	w.varDeclFuncCache[v] = resolved
	return resolved
}

func (w *walker) checkWriteExpr(expr ast.Expr, stmtLine int, cur *funcInfo) {
	ident, ok := ast.Unparen(expr).(*ast.Ident)
	if !ok || ident.Name == "_" {
		return
	}
	v, ok := w.pass.TypesInfo.ObjectOf(ident).(*types.Var)
	if !ok {
		return
	}
	declFunc := w.resolveDeclFunc(v)
	if declFunc == nil || !isStrictAncestor(declFunc, cur) {
		return
	}
	w.curFile.candidates = append(w.curFile.candidates, candidate{
		ident:    ident,
		declVar:  v,
		stmtLine: stmtLine,
	})
}

func (w *walker) visit(n ast.Node, push bool) bool {
	switch node := n.(type) {
	case *ast.File:
		if !push {
			w.curFile = nil
			return true
		}
		fs := w.fileStates[node]
		if fs == nil {
			return false
		}
		w.curFile = fs
	case *ast.FuncDecl:
		if node.Body == nil {
			return false
		}
		if push {
			w.pushFunc(node, node.Type, false)
		} else {
			w.popFunc()
		}
	case *ast.FuncLit:
		if push {
			w.pushFunc(node, node.Type, true)
		} else {
			w.popFunc()
		}
	case *ast.AssignStmt:
		if push && w.curFile != nil {
			line := w.pass.Fset.PositionFor(node.Pos(), false).Line
			w.curFile.stmtsByLine[line]++
			if cur := w.topFunc(); cur != nil && cur.isFuncLit {
				for _, lhs := range node.Lhs {
					w.checkWriteExpr(lhs, line, cur)
				}
			}
		}
	case *ast.IncDecStmt:
		if push && w.curFile != nil {
			line := w.pass.Fset.PositionFor(node.Pos(), false).Line
			w.curFile.stmtsByLine[line]++
			if cur := w.topFunc(); cur != nil && cur.isFuncLit {
				w.checkWriteExpr(node.X, line, cur)
			}
		}
	case *ast.RangeStmt:
		if push && w.curFile != nil {
			line := w.pass.Fset.PositionFor(node.Pos(), false).Line
			w.curFile.stmtsByLine[line]++
			if cur := w.topFunc(); cur != nil && cur.isFuncLit {
				if node.Key != nil {
					w.checkWriteExpr(node.Key, line, cur)
				}
				if node.Value != nil {
					w.checkWriteExpr(node.Value, line, cur)
				}
			}
		}
	}
	return true
}

func isStrictAncestor(ancestor, desc *funcInfo) bool {
	for cur := desc.parent; cur != nil; cur = cur.parent {
		if cur == ancestor {
			return true
		}
	}
	return false
}

func parseFileDirectives(pass *analysis.Pass, file *ast.File) *fileState {
	fs := &fileState{
		stmtsByLine: make(map[int]int),
	}

	var src []byte
	var srcLoaded bool
	tokFile := pass.Fset.File(file.Pos())

	for _, cg := range file.Comments {
		for _, c := range cg.List {
			text := c.Text
			if strings.HasPrefix(text, blockDirectivePrefix) {
				fs.invalidDiags = append(fs.invalidDiags, analysis.Diagnostic{
					Pos:     c.Pos(),
					End:     c.End(),
					Message: "invalid capturewrite directive: block comments are not supported; use a line comment",
				})
				continue
			}
			if !strings.HasPrefix(text, lineDirectivePrefix) {
				continue
			}

			if !srcLoaded && tokFile != nil {
				srcLoaded = true
				if data, err := pass.ReadFile(tokFile.Name()); err == nil {
					src = data
				}
			}

			if !isStandaloneComment(tokFile, src, c) {
				fs.invalidDiags = append(fs.invalidDiags, analysis.Diagnostic{
					Pos:     c.Pos(),
					End:     c.End(),
					Message: "invalid capturewrite directive: directive must be on its own line",
				})
				continue
			}

			rest := strings.TrimPrefix(text, lineDirectivePrefix)
			if rest == "ignore" {
				fs.invalidDiags = append(fs.invalidDiags, analysis.Diagnostic{
					Pos:     c.Pos(),
					End:     c.End(),
					Message: "invalid capturewrite directive: missing reason",
				})
				continue
			}
			if !strings.HasPrefix(rest, "ignore") || (rest[len("ignore")] != ' ' && rest[len("ignore")] != '\t') {
				fs.invalidDiags = append(fs.invalidDiags, analysis.Diagnostic{
					Pos:     c.Pos(),
					End:     c.End(),
					Message: "invalid capturewrite directive: unknown directive",
				})
				continue
			}
			if strings.TrimSpace(rest[len("ignore"):]) == "" {
				fs.invalidDiags = append(fs.invalidDiags, analysis.Diagnostic{
					Pos:     c.Pos(),
					End:     c.End(),
					Message: "invalid capturewrite directive: missing reason",
				})
				continue
			}

			line := pass.Fset.PositionFor(c.Pos(), false).Line
			fs.directives = append(fs.directives, directive{
				pos:        c.Pos(),
				end:        c.End(),
				targetLine: line + 1,
			})
		}
	}

	return fs
}

func isStandaloneComment(tokFile *token.File, src []byte, c *ast.Comment) bool {
	if tokFile == nil {
		return false
	}
	pos := tokFile.PositionFor(c.Pos(), false)
	if src == nil {
		// Source unavailable: cannot verify, so do not reject the directive.
		return true
	}
	lineStart := tokFile.LineStart(pos.Line)
	startOff := tokFile.Offset(lineStart)
	commentOff := tokFile.Offset(c.Pos())
	if startOff < 0 || commentOff < startOff || commentOff > len(src) {
		return true
	}
	for _, b := range src[startOff:commentOff] {
		if b != ' ' && b != '\t' {
			return false
		}
	}
	return true
}

func buildFileDiagnostics(fs *fileState) []analysis.Diagnostic {
	var diags []analysis.Diagnostic
	diags = append(diags, fs.invalidDiags...)

	candidatesByLine := make(map[int]bool, len(fs.candidates))
	for _, c := range fs.candidates {
		candidatesByLine[c.stmtLine] = true
	}

	suppressedLines := make(map[int]bool)
	for _, d := range fs.directives {
		stmtCount := fs.stmtsByLine[d.targetLine]
		if stmtCount > 1 {
			diags = append(diags, analysis.Diagnostic{
				Pos:     d.pos,
				End:     d.end,
				Message: "invalid capturewrite directive: ambiguous directive; multiple statements start on the next line, split them onto separate lines",
			})
			continue
		}
		if stmtCount == 0 || !candidatesByLine[d.targetLine] {
			diags = append(diags, analysis.Diagnostic{
				Pos:     d.pos,
				End:     d.end,
				Message: "unused capturewrite directive",
			})
			continue
		}
		suppressedLines[d.targetLine] = true
	}

	for _, c := range fs.candidates {
		if suppressedLines[c.stmtLine] {
			continue
		}
		diag := analysis.Diagnostic{
			Pos:     c.ident.Pos(),
			End:     c.ident.End(),
			Message: fmt.Sprintf("write to captured variable %q declared in an enclosing function; use a closure-local variable or document intentional mutation", c.ident.Name),
		}
		if declPos := c.declVar.Pos(); declPos.IsValid() {
			diag.Related = []analysis.RelatedInformation{
				{
					Pos:     declPos,
					End:     declPos + token.Pos(len(c.declVar.Name())),
					Message: "captured variable declared here",
				},
			}
		}
		diags = append(diags, diag)
	}

	return diags
}
