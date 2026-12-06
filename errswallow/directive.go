package errswallow

import (
	"go/ast"
	"go/token"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	lineDirectivePrefix  = "//errswallow:"
	blockDirectivePrefix = "/*errswallow:"
)

type directive struct {
	pos        token.Pos
	end        token.Pos
	targetLine int
}

type fileDirectives struct {
	file           *ast.File
	tokFile        *token.File
	directives     []directive
	invalidDiags   []analysis.Diagnostic
	hasStmtLines   map[int]bool
	ambiguousLines map[int]bool
}

func parseAllFileDirectives(pass *analysis.Pass) map[*token.File]*fileDirectives {
	res := make(map[*token.File]*fileDirectives, len(pass.Files))
	for _, f := range pass.Files {
		if ast.IsGenerated(f) {
			continue
		}
		tokFile := pass.Fset.File(f.Pos())
		if tokFile == nil {
			continue
		}
		res[tokFile] = parseFileDirectives(pass, f, tokFile)
	}
	return res
}

func parseFileDirectives(pass *analysis.Pass, file *ast.File, tokFile *token.File) *fileDirectives {
	hasStmtLines, ambiguousLines := analyzeStmtLines(pass.Fset, file)
	fd := &fileDirectives{
		file:           file,
		tokFile:        tokFile,
		hasStmtLines:   hasStmtLines,
		ambiguousLines: ambiguousLines,
	}

	var src []byte
	srcLoaded := false

	for _, cg := range file.Comments {
		for _, c := range cg.List {
			text := c.Text
			if strings.HasPrefix(text, blockDirectivePrefix) {
				fd.invalidDiags = append(fd.invalidDiags, analysis.Diagnostic{
					Pos:     c.Pos(),
					End:     c.End(),
					Message: "invalid errswallow directive: block comments are not supported; use a line comment",
				})
				continue
			}
			if !strings.HasPrefix(text, lineDirectivePrefix) {
				continue
			}

			if !srcLoaded {
				srcLoaded = true
				if data, err := pass.ReadFile(tokFile.Name()); err == nil {
					src = data
				}
			}

			if !isStandaloneComment(tokFile, src, c) {
				fd.invalidDiags = append(fd.invalidDiags, analysis.Diagnostic{
					Pos:     c.Pos(),
					End:     c.End(),
					Message: "invalid errswallow directive: directive must be on its own line",
				})
				continue
			}

			rest := strings.TrimPrefix(text, lineDirectivePrefix)
			if rest == "ignore" {
				fd.invalidDiags = append(fd.invalidDiags, analysis.Diagnostic{
					Pos:     c.Pos(),
					End:     c.End(),
					Message: "invalid errswallow directive: missing reason",
				})
				continue
			}
			if !strings.HasPrefix(rest, "ignore") || (rest[len("ignore")] != ' ' && rest[len("ignore")] != '\t') {
				fd.invalidDiags = append(fd.invalidDiags, analysis.Diagnostic{
					Pos:     c.Pos(),
					End:     c.End(),
					Message: "invalid errswallow directive: unknown directive",
				})
				continue
			}
			if strings.TrimSpace(rest[len("ignore"):]) == "" {
				fd.invalidDiags = append(fd.invalidDiags, analysis.Diagnostic{
					Pos:     c.Pos(),
					End:     c.End(),
					Message: "invalid errswallow directive: missing reason",
				})
				continue
			}

			line := pass.Fset.PositionFor(c.Pos(), false).Line
			fd.directives = append(fd.directives, directive{
				pos:        c.Pos(),
				end:        c.End(),
				targetLine: line + 1,
			})
		}
	}

	return fd
}

func analyzeStmtLines(fset *token.FileSet, file *ast.File) (hasStmt, ambiguous map[int]bool) {
	hasStmt = make(map[int]bool)
	ambiguous = make(map[int]bool)

	recordList := func(stmts []ast.Stmt) {
		if len(stmts) == 0 {
			return
		}
		var prevLine int
		seenInList := make(map[int]bool, len(stmts))
		for _, stmt := range stmts {
			line := fset.PositionFor(stmt.Pos(), false).Line
			hasStmt[line] = true
			if line == prevLine || seenInList[line] {
				ambiguous[line] = true
			}
			seenInList[line] = true
			prevLine = line
		}
	}

	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.BlockStmt:
			recordList(x.List)
		case *ast.CaseClause:
			recordList(x.Body)
		case *ast.CommClause:
			recordList(x.Body)
		}
		return true
	})
	return hasStmt, ambiguous
}

func isStandaloneComment(tokFile *token.File, src []byte, c *ast.Comment) bool {
	if tokFile == nil {
		return false
	}
	pos := tokFile.PositionFor(c.Pos(), false)
	if src == nil {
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

func applyDirectives(fset *token.FileSet, fileMap map[*token.File]*fileDirectives, candidates []analysis.Diagnostic) []analysis.Diagnostic {
	var diags []analysis.Diagnostic

	candsByFile := make(map[*token.File][]analysis.Diagnostic)
	candLinesByFile := make(map[*token.File]map[int]bool)

	for _, c := range candidates {
		tf := fset.File(c.Pos)
		if tf == nil {
			continue
		}
		candsByFile[tf] = append(candsByFile[tf], c)
		if candLinesByFile[tf] == nil {
			candLinesByFile[tf] = make(map[int]bool)
		}
		line := fset.PositionFor(c.Pos, false).Line
		candLinesByFile[tf][line] = true
	}

	for _, fd := range fileMap {
		diags = append(diags, fd.invalidDiags...)

		candLines := candLinesByFile[fd.tokFile]
		suppressedLines := make(map[int]bool)

		for _, d := range fd.directives {
			if fd.ambiguousLines[d.targetLine] {
				diags = append(diags, analysis.Diagnostic{
					Pos:     d.pos,
					End:     d.end,
					Message: "invalid errswallow directive: ambiguous directive; multiple statements start on the next line, split them onto separate lines",
				})
				continue
			}
			if !fd.hasStmtLines[d.targetLine] || !candLines[d.targetLine] {
				diags = append(diags, analysis.Diagnostic{
					Pos:     d.pos,
					End:     d.end,
					Message: "unused errswallow directive",
				})
				continue
			}
			suppressedLines[d.targetLine] = true
		}

		for _, c := range candsByFile[fd.tokFile] {
			line := fset.PositionFor(c.Pos, false).Line
			if suppressedLines[line] {
				continue
			}
			diags = append(diags, c)
		}
	}

	return diags
}
