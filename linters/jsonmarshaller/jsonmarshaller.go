package jsonmarshaller

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"go/version"
	"reflect"
	"slices"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
	"golang.org/x/tools/go/types/typeutil"
)

const doc = `report non-pointer values passed to encoding/json (v1) when MarshalJSON requires a pointer receiver

In encoding/json (v1), MarshalJSON methods declared on a pointer receiver (*T)
are only called when the value is addressable. Passing a non-pointer value to
json.Marshal, json.MarshalIndent, or (*json.Encoder).Encode boxes a copy into
an interface, causing (*T).MarshalJSON to be silently skipped.`

var Analyzer = &analysis.Analyzer{
	Name:     "jsonmarshaller",
	Doc:      doc,
	URL:      "https://pkg.go.dev/github.com/go-oss/linters/linters/jsonmarshaller",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

func run(pass *analysis.Pass) (any, error) {
	switch pass.Pkg.Path() {
	case "encoding/json", "encoding/json_test", "encoding/json/v2", "encoding/json/v2_test":
		return nil, nil
	}

	if !importsPackage(pass.Pkg, "encoding/json") {
		return nil, nil
	}

	c := newChecker(pass)
	ins := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)

	for curFile := range ins.Root().Children() {
		file, ok := curFile.Node().(*ast.File)
		if !ok || ast.IsGenerated(file) {
			continue
		}
		for curCall := range curFile.Preorder((*ast.CallExpr)(nil)) {
			call := curCall.Node().(*ast.CallExpr)
			if !mayBeTargetCall(call.Fun) {
				continue
			}
			c.checkCall(file, call)
		}
	}

	return nil, nil
}

func importsPackage(pkg *types.Package, path string) bool {
	if pkg == nil {
		return false
	}
	visited := make(map[*types.Package]bool)
	var visit func(p *types.Package) bool
	visit = func(p *types.Package) bool {
		if p == nil || visited[p] {
			return false
		}
		visited[p] = true
		if p.Path() == path {
			return true
		}
		return slices.ContainsFunc(p.Imports(), visit)
	}
	return slices.ContainsFunc(pkg.Imports(), visit)
}

func mayBeTargetCall(fun ast.Expr) bool {
	fun = ast.Unparen(fun)
	var name string
	switch f := fun.(type) {
	case *ast.SelectorExpr:
		name = f.Sel.Name
	case *ast.Ident:
		name = f.Name
	default:
		return false
	}
	return name == "Marshal" || name == "MarshalIndent" || name == "Encode"
}

type cachedResult struct {
	typ types.Type
}

type checker struct {
	pass          *analysis.Pass
	marshaler     *types.Interface
	textMarshaler *types.Interface
	textAppender  *types.Interface
	v2Backend     bool
	cache         typeutil.Map
}

func newChecker(pass *analysis.Pass) *checker {
	// Construct structural interface types directly instead of looking them up in
	// pass.Pkg.Imports(), because callers can invoke (*json.Encoder).Encode via
	// another package without directly importing encoding/json or encoding.
	byteSlice := types.NewSlice(types.Typ[types.Byte])
	errType := types.Universe.Lookup("error").Type()

	// MarshalJSON() ([]byte, error)
	marshalJSONSig := types.NewSignatureType(
		nil, nil, nil,
		nil,
		types.NewTuple(
			types.NewVar(token.NoPos, nil, "", byteSlice),
			types.NewVar(token.NoPos, nil, "", errType),
		),
		false,
	)
	marshaler := types.NewInterfaceType(
		[]*types.Func{types.NewFunc(token.NoPos, nil, "MarshalJSON", marshalJSONSig)},
		nil,
	).Complete()

	// MarshalText() ([]byte, error)
	marshalTextSig := types.NewSignatureType(
		nil, nil, nil,
		nil,
		types.NewTuple(
			types.NewVar(token.NoPos, nil, "", byteSlice),
			types.NewVar(token.NoPos, nil, "", errType),
		),
		false,
	)
	textMarshaler := types.NewInterfaceType(
		[]*types.Func{types.NewFunc(token.NoPos, nil, "MarshalText", marshalTextSig)},
		nil,
	).Complete()

	// AppendText([]byte) ([]byte, error)
	appendTextSig := types.NewSignatureType(
		nil, nil, nil,
		types.NewTuple(types.NewVar(token.NoPos, nil, "b", byteSlice)),
		types.NewTuple(
			types.NewVar(token.NoPos, nil, "", byteSlice),
			types.NewVar(token.NoPos, nil, "", errType),
		),
		false,
	)
	textAppender := types.NewInterfaceType(
		[]*types.Func{types.NewFunc(token.NoPos, nil, "AppendText", appendTextSig)},
		nil,
	).Complete()

	return &checker{
		pass:          pass,
		marshaler:     marshaler,
		textMarshaler: textMarshaler,
		textAppender:  textAppender,
	}
}

func (c *checker) checkCall(file *ast.File, call *ast.CallExpr) {
	fn := typeutil.StaticCallee(c.pass.TypesInfo, call)
	if fn == nil {
		return
	}

	calleeName, ok := targetJSONv1Callee(fn)
	if !ok {
		return
	}
	c.v2Backend = usesJSONv2Backend(fn.Pkg())

	// For a method expression such as (*json.Encoder).Encode(enc, v),
	// the receiver is passed as the first argument.
	argIdx := 0
	if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok {
		if s := c.pass.TypesInfo.Selections[sel]; s != nil && s.Kind() == types.MethodExpr {
			argIdx = 1
		}
	}
	if len(call.Args) <= argIdx {
		return
	}

	arg := call.Args[argIdx]
	tv, ok := c.pass.TypesInfo.Types[arg]
	if !ok || tv.Type == nil {
		return
	}

	argType := tv.Type
	isMultiReturnArg := false
	if tuple, ok := argType.(*types.Tuple); ok {
		if tuple.Len() == 0 {
			return
		}
		argType = tuple.At(0).Type()
		isMultiReturnArg = true
	}

	marshalerType := c.findPtrMarshaler(argType)
	if marshalerType == nil {
		return
	}

	qual := types.RelativeTo(c.pass.Pkg)
	argTypeStr := types.TypeString(argType, qual)
	var msg string
	if types.Identical(types.Unalias(argType), types.Unalias(marshalerType)) {
		msg = fmt.Sprintf(
			"passing non-pointer value of type %s to %s skips pointer-receiver MarshalJSON; pass a pointer instead",
			argTypeStr, calleeName,
		)
	} else {
		marshalerTypeStr := types.TypeString(marshalerType, qual)
		msg = fmt.Sprintf(
			"passing non-pointer value of type %s to %s skips pointer-receiver MarshalJSON on %s; pass a pointer instead",
			argTypeStr, calleeName, marshalerTypeStr,
		)
	}

	diag := analysis.Diagnostic{
		Pos:     arg.Pos(),
		End:     arg.End(),
		Message: msg,
	}

	if !isMultiReturnArg {
		if fix, ok := c.buildSuggestedFix(file, arg, tv); ok {
			diag.SuggestedFixes = []analysis.SuggestedFix{fix}
		}
	}

	c.pass.Report(diag)
}

// usesJSONv2Backend reports whether the encoding/json package in the current
// build configuration is backed by encoding/json/v2 (GOEXPERIMENT=jsonv2).
func usesJSONv2Backend(jsonPkg *types.Package) bool {
	return jsonPkg != nil && jsonPkg.Scope().Lookup("DefaultOptionsV1") != nil
}

// targetJSONv1Callee reports whether fn is one of the encoding/json (v1)
// marshaling entrypoints: json.Marshal, json.MarshalIndent, or (*json.Encoder).Encode.
func targetJSONv1Callee(fn *types.Func) (string, bool) {
	sig := fn.Signature()
	if sig.Recv() == nil {
		if fn.Pkg() == nil || fn.Pkg().Path() != "encoding/json" {
			return "", false
		}
		switch fn.Name() {
		case "Marshal":
			return "json.Marshal", true
		case "MarshalIndent":
			return "json.MarshalIndent", true
		default:
			return "", false
		}
	}

	if fn.Name() != "Encode" {
		return "", false
	}
	recvType := types.Unalias(sig.Recv().Type())
	if ptr, ok := recvType.(*types.Pointer); ok {
		recvType = types.Unalias(ptr.Elem())
	}
	named, ok := recvType.(*types.Named)
	if !ok {
		return "", false
	}
	obj := named.Obj()
	if obj == nil || obj.Name() != "Encoder" || obj.Pkg() == nil || obj.Pkg().Path() != "encoding/json" {
		return "", false
	}
	return "(*json.Encoder).Encode", true
}

// findPtrMarshaler returns the type T whose (*T) implements json.Marshaler
// (while T does not) that would fail to be invoked when t is passed by value
// to encoding/json (v1), or nil if passing &v makes no difference for MarshalJSON.
func (c *checker) findPtrMarshaler(t types.Type) types.Type {
	if t == nil {
		return nil
	}
	t = types.Unalias(t)

	switch t.Underlying().(type) {
	case *types.Pointer, *types.Interface, *types.TypeParam:
		return nil
	}

	if cached, ok := c.cache.At(t).(cachedResult); ok {
		return cached.typ
	}

	// Value types (structs and arrays) cannot be directly recursive in valid Go,
	// and pointers/interfaces are filtered out above, so traversal is acyclic.
	res := c.computePtrMarshaler(t)
	c.cache.Set(t, cachedResult{typ: res})
	return res
}

func (c *checker) computePtrMarshaler(t types.Type) types.Type {
	// If t already implements json.Marshaler by value, passing t by value
	// already invokes its custom JSON marshaler.
	if types.Implements(t, c.marshaler) {
		return nil
	}

	// Under GOEXPERIMENT=jsonv2, jsonv2.MarshalerTo takes precedence over
	// json.Marshaler (assuming it does not return errors.ErrUnsupported).
	if c.v2Backend && implementsMarshalerTo(t) {
		return nil
	}

	// If *t implements json.Marshaler while t does not, passing t by value
	// skips (*T).MarshalJSON (even if *t also implements MarshalerTo).
	ptrT := types.NewPointer(t)
	if types.Implements(ptrT, c.marshaler) {
		return t
	}

	// If t or *t implements encoding.TextMarshaler (or MarshalerTo /
	// encoding.TextAppender under GOEXPERIMENT=jsonv2), encoding/json
	// serializes via those methods rather than traversing struct fields.
	if types.Implements(t, c.textMarshaler) || types.Implements(ptrT, c.textMarshaler) {
		return nil
	}
	if c.v2Backend && (implementsMarshalerTo(ptrT) ||
		types.Implements(t, c.textAppender) || types.Implements(ptrT, c.textAppender)) {
		return nil
	}

	switch u := t.Underlying().(type) {
	case *types.Struct:
		for i := range u.NumFields() {
			field := u.Field(i)
			if !field.Exported() {
				if !field.Embedded() {
					continue
				}
				// encoding/json ignores unexported embedded non-struct fields
				// (only unexported embedded structs promote exported fields).
				if _, isStruct := field.Type().Underlying().(*types.Struct); !isStruct {
					continue
				}
			}
			if isJSONIgnored(u.Tag(i)) {
				continue
			}
			if found := c.findPtrMarshaler(field.Type()); found != nil {
				return found
			}
		}
	case *types.Array:
		if u.Len() > 0 {
			return c.findPtrMarshaler(u.Elem())
		}
	}

	return nil
}

// implementsMarshalerTo checks whether t implements encoding/json/v2.MarshalerTo:
// MarshalJSONTo(*encoding/json/jsontext.Encoder) error.
func implementsMarshalerTo(t types.Type) bool {
	obj, _, _ := types.LookupFieldOrMethod(t, false, nil, "MarshalJSONTo")
	fn, ok := obj.(*types.Func)
	if !ok {
		return false
	}
	sig := fn.Signature()
	if sig.TypeParams() != nil || sig.Params().Len() != 1 || sig.Results().Len() != 1 || sig.Variadic() {
		return false
	}
	errType := types.Universe.Lookup("error").Type()
	if !types.Identical(sig.Results().At(0).Type(), errType) {
		return false
	}
	paramPtr, ok := types.Unalias(sig.Params().At(0).Type()).(*types.Pointer)
	if !ok {
		return false
	}
	named, ok := types.Unalias(paramPtr.Elem()).(*types.Named)
	if !ok || named.Obj() == nil || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Name() == "Encoder" && named.Obj().Pkg().Path() == "encoding/json/jsontext"
}

func isJSONIgnored(rawTag string) bool {
	if rawTag == "" {
		return false
	}
	return reflect.StructTag(rawTag).Get("json") == "-"
}

func (c *checker) buildSuggestedFix(file *ast.File, arg ast.Expr, tv types.TypeAndValue) (analysis.SuggestedFix, bool) {
	unparen := ast.Unparen(arg)

	// Simplify *p (or (*p)) -> p when p already has a pointer underlying type.
	if star, ok := unparen.(*ast.StarExpr); ok {
		if starTV, ok := c.pass.TypesInfo.Types[star.X]; ok && starTV.Type != nil {
			if _, isPtr := starTV.Type.Underlying().(*types.Pointer); isPtr {
				var edits []analysis.TextEdit
				if arg == star {
					edits = []analysis.TextEdit{
						{Pos: star.Star, End: star.X.Pos(), NewText: nil},
					}
				} else {
					edits = []analysis.TextEdit{
						{Pos: arg.Pos(), End: star.X.Pos(), NewText: nil},
						{Pos: star.X.End(), End: arg.End(), NewText: nil},
					}
				}
				return analysis.SuggestedFix{
					Message:   "Pass pointer directly instead of dereferencing",
					TextEdits: edits,
				}, true
			}
		}
	}

	// Addressable expressions and composite literals can take unary '&' directly.
	_, isCompLit := unparen.(*ast.CompositeLit)
	if tv.Addressable() || isCompLit {
		return analysis.SuggestedFix{
			Message: "Pass pointer to value",
			TextEdits: []analysis.TextEdit{
				{
					Pos:     arg.Pos(),
					End:     arg.Pos(),
					NewText: []byte("&"),
				},
			},
		}, true
	}

	// For non-addressable expressions (e.g. function calls, map index, conversions),
	// Go 1.26+ supports built-in new(expr).
	if fileSupportsGo126(c.pass, file) && isBuiltinNewAvailable(c.pass, arg.Pos()) {
		return analysis.SuggestedFix{
			Message: "Wrap expression with new(...) to pass a pointer",
			TextEdits: []analysis.TextEdit{
				{Pos: arg.Pos(), End: arg.Pos(), NewText: []byte("new(")},
				{Pos: arg.End(), End: arg.End(), NewText: []byte(")")},
			},
		}, true
	}

	return analysis.SuggestedFix{}, false
}

func fileSupportsGo126(pass *analysis.Pass, file *ast.File) bool {
	fv, ok := pass.TypesInfo.FileVersions[file]
	if !ok || !version.IsValid(fv) {
		return false
	}
	return version.Compare(version.Lang(fv), "go1.26") >= 0
}

func isBuiltinNewAvailable(pass *analysis.Pass, pos token.Pos) bool {
	if pass.Pkg == nil || pass.Pkg.Scope() == nil {
		return false
	}
	inner := pass.Pkg.Scope().Innermost(pos)
	if inner == nil {
		return false
	}
	_, obj := inner.LookupParent("new", pos)
	return obj == types.Universe.Lookup("new")
}
