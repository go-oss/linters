package errswallow

import (
	"cmp"
	"fmt"
	"go/token"
	"go/types"
	"slices"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/buildssa"
	"golang.org/x/tools/go/ssa"
)

const doc = `report assignments to captured error variables that are overwritten before being read`

// Analyzer reports assignments to captured error variables that are overwritten
// before being read.
var Analyzer = &analysis.Analyzer{
	Name:     "errswallow",
	Doc:      doc,
	Requires: []*analysis.Analyzer{buildssa.Analyzer},
	Run:      run,
}

var errorIface = types.Universe.Lookup("error").Type().Underlying().(*types.Interface)

type eventKind int

const (
	eventStore eventKind = iota
	eventLoad
)

type cfgEvent struct {
	kind  eventKind
	store *ssa.Store
	pos   token.Pos
}

type cfgNode struct {
	events []cfgEvent
	succs  []int
}

type cellInfo struct {
	alloc    *ssa.Alloc
	owner    *ssa.Function
	name     string
	freeVars []*ssa.FreeVar
	closures map[*ssa.Function]bool // non-immediately-invoked closures capturing this cell
	leaked   bool
}

type ssaContext struct {
	pass         *analysis.Pass
	fileMap      map[*token.File]*fileDirectives
	allFuncs     []*ssa.Function
	funcByPos    map[*ssa.Function]*ssa.MakeClosure
	freeVarCells map[*ssa.FreeVar]*ssa.Alloc
	cells        map[*ssa.Alloc]*cellInfo
	immCalls     map[*ssa.Call]*ssa.MakeClosure // immediately-invoked closure calls
	immClosures  map[*ssa.MakeClosure]bool      // closures invoked immediately
}

func run(pass *analysis.Pass) (any, error) {
	ssaRes := pass.ResultOf[buildssa.Analyzer].(*buildssa.SSA)
	fileMap := parseAllFileDirectives(pass)

	ctx := &ssaContext{
		pass:         pass,
		fileMap:      fileMap,
		funcByPos:    make(map[*ssa.Function]*ssa.MakeClosure),
		freeVarCells: make(map[*ssa.FreeVar]*ssa.Alloc),
		cells:        make(map[*ssa.Alloc]*cellInfo),
		immCalls:     make(map[*ssa.Call]*ssa.MakeClosure),
		immClosures:  make(map[*ssa.MakeClosure]bool),
	}

	ctx.collectFunctions(ssaRes.SrcFuncs)
	ctx.indexClosuresAndCells()

	var candidates []analysis.Diagnostic
	for _, ci := range ctx.cells {
		if ci.leaked {
			continue
		}
		candidates = append(candidates, ctx.analyzeCell(ci)...)
	}

	diags := applyDirectives(pass.Fset, fileMap, candidates)
	slices.SortFunc(diags, func(a, b analysis.Diagnostic) int {
		return cmp.Or(
			cmp.Compare(a.Pos, b.Pos),
			cmp.Compare(a.End, b.End),
			cmp.Compare(a.Message, b.Message),
		)
	})

	for _, d := range diags {
		pass.Report(d)
	}
	return nil, nil
}

func (c *ssaContext) isNonGenerated(pos token.Pos) bool {
	if !pos.IsValid() {
		return false
	}
	tf := c.pass.Fset.File(pos)
	return tf != nil && c.fileMap[tf] != nil
}

func (c *ssaContext) collectFunctions(srcFuncs []*ssa.Function) {
	seen := make(map[*ssa.Function]bool)
	var visit func(fn *ssa.Function)
	visit = func(fn *ssa.Function) {
		if fn == nil || seen[fn] {
			return
		}
		seen[fn] = true
		c.allFuncs = append(c.allFuncs, fn)
		for _, anon := range fn.AnonFuncs {
			visit(anon)
		}
	}
	for _, fn := range srcFuncs {
		visit(fn)
	}
}

func (c *ssaContext) indexClosuresAndCells() {
	// Pass 1: record MakeClosure instructions, immediate calls, and FreeVar -> parent Value links.
	type fvLink struct {
		fv  *ssa.FreeVar
		val ssa.Value
	}
	var links []fvLink

	for _, fn := range c.allFuncs {
		for _, b := range fn.Blocks {
			for _, instr := range b.Instrs {
				mc, ok := instr.(*ssa.MakeClosure)
				if !ok {
					continue
				}
				target, ok := mc.Fn.(*ssa.Function)
				if !ok {
					continue
				}
				c.funcByPos[target] = mc
				for i, bind := range mc.Bindings {
					if i < len(target.FreeVars) {
						links = append(links, fvLink{fv: target.FreeVars[i], val: bind})
					}
				}
				if call, ok := isImmediateClosureCall(mc); ok {
					c.immCalls[call] = mc
					c.immClosures[mc] = true
				}
			}
		}
	}

	// Resolve FreeVars transitively to root *ssa.Alloc.
	parentVal := make(map[*ssa.FreeVar]ssa.Value, len(links))
	for _, l := range links {
		parentVal[l.fv] = l.val
	}
	resolveAlloc := func(v ssa.Value) *ssa.Alloc {
		for {
			switch x := v.(type) {
			case *ssa.Alloc:
				return x
			case *ssa.FreeVar:
				next, ok := parentVal[x]
				if !ok {
					return nil
				}
				v = next
			default:
				return nil
			}
		}
	}

	for _, l := range links {
		alloc := resolveAlloc(l.val)
		if alloc == nil || !isCapturedErrorAlloc(alloc) || !c.isNonGenerated(alloc.Pos()) {
			continue
		}
		c.freeVarCells[l.fv] = alloc
		ci := c.cells[alloc]
		if ci == nil {
			ci = &cellInfo{
				alloc:    alloc,
				owner:    alloc.Parent(),
				name:     alloc.Comment,
				closures: make(map[*ssa.Function]bool),
			}
			c.cells[alloc] = ci
		}
		ci.freeVars = append(ci.freeVars, l.fv)
		if mc := c.funcByPos[l.fv.Parent()]; mc != nil && !c.immClosures[mc] {
			ci.closures[l.fv.Parent()] = true
		}
	}

	// Pass 2: check address leaks on each candidate cell and its FreeVars.
	for _, ci := range c.cells {
		if hasLeakedRefs(ci.alloc) {
			ci.leaked = true
			continue
		}
		for _, fv := range ci.freeVars {
			if hasLeakedRefs(fv) {
				ci.leaked = true
				break
			}
		}
	}
}

func isImmediateClosureCall(mc *ssa.MakeClosure) (*ssa.Call, bool) {
	refs := mc.Referrers()
	if refs == nil || len(*refs) != 1 {
		return nil, false
	}
	call, ok := (*refs)[0].(*ssa.Call)
	if !ok {
		return nil, false
	}
	if call.Call.Value != mc {
		return nil, false
	}
	return call, true
}

func isCapturedErrorAlloc(alloc *ssa.Alloc) bool {
	if alloc.Comment == "" {
		return false
	}
	ptr, ok := alloc.Type().(*types.Pointer)
	if !ok {
		return false
	}
	return types.Implements(ptr.Elem(), errorIface)
}

func hasLeakedRefs(v ssa.Value) bool {
	refs := v.Referrers()
	if refs == nil {
		return false
	}
	for _, instr := range *refs {
		switch x := instr.(type) {
		case *ssa.UnOp:
			if x.Op != token.MUL || x.X != v {
				return true
			}
		case *ssa.Store:
			if x.Addr != v || x.Val == v {
				return true
			}
		case *ssa.MakeClosure:
			// Safe as long as it's only passed as a binding.
			if !slices.Contains(x.Bindings, v) {
				return true
			}
		case *ssa.DebugRef:
			// Safe debug metadata.
		default:
			return true
		}
	}
	return false
}

func (c *ssaContext) isCellValue(v ssa.Value, target *ssa.Alloc) bool {
	switch x := v.(type) {
	case *ssa.Alloc:
		return x == target
	case *ssa.FreeVar:
		return c.freeVarCells[x] == target
	default:
		return false
	}
}

func (c *ssaContext) closureMayLoadCell(fn *ssa.Function, target *ssa.Alloc, visited map[*ssa.Function]bool) bool {
	if visited[fn] {
		return false
	}
	visited[fn] = true
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			switch x := instr.(type) {
			case *ssa.UnOp:
				if x.Op == token.MUL && c.isCellValue(x.X, target) {
					return true
				}
			case *ssa.MakeClosure:
				if sub, ok := x.Fn.(*ssa.Function); ok {
					if c.closureMayLoadCell(sub, target, visited) {
						return true
					}
				}
			}
		}
	}
	return false
}

func (c *ssaContext) analyzeCell(ci *cellInfo) []analysis.Diagnostic {
	var diags []analysis.Diagnostic

	// Precompute which non-immediate closures capturing this cell can load it.
	loadingClosures := make(map[*ssa.Function]bool)
	for fn := range ci.closures {
		if c.closureMayLoadCell(fn, ci.alloc, make(map[*ssa.Function]bool)) {
			loadingClosures[fn] = true
		}
	}

	// (b1) Analyze owner function with immediately-invoked closures inlined.
	if ci.owner != nil && len(ci.owner.Blocks) > 0 && c.isNonGenerated(ci.owner.Pos()) {
		diags = append(diags, c.analyzeFuncCFG(ci.owner, ci.alloc, ci.name, loadingClosures)...)
	}

	// (a) Analyze each non-immediately-invoked closure on its own.
	for fn := range ci.closures {
		if len(fn.Blocks) == 0 || !c.isNonGenerated(fn.Pos()) {
			continue
		}
		diags = append(diags, c.analyzeFuncCFG(fn, ci.alloc, ci.name, loadingClosures)...)
	}

	return diags
}

func (c *ssaContext) analyzeFuncCFG(root *ssa.Function, target *ssa.Alloc, varName string, loadingClosures map[*ssa.Function]bool) []analysis.Diagnostic {
	nodes := c.buildInlinedCFG(root, target, loadingClosures)
	if len(nodes) == 0 {
		return nil
	}

	// Backward must-analysis:
	// in[n] is true iff on ALL paths from entry of node n, a Store is reached
	// before any Load or CFG exit.
	in := make([]bool, len(nodes))
	out := make([]bool, len(nodes))
	for i := range in {
		in[i] = true
	}

	changed := true
	for changed {
		changed = false
		for i := len(nodes) - 1; i >= 0; i-- {
			n := nodes[i]
			var newOut bool
			if len(n.succs) > 0 {
				newOut = true
				for _, s := range n.succs {
					if !in[s] {
						newOut = false
						break
					}
				}
			}
			state := newOut
			for _, v := range slices.Backward(n.events) {
				switch v.kind {
				case eventLoad:
					state = false
				case eventStore:
					state = true
				}
			}
			if out[i] != newOut || in[i] != state {
				out[i] = newOut
				in[i] = state
				changed = true
			}
		}
	}

	// Collect dead stores.
	var diags []analysis.Diagnostic
	for i, n := range nodes {
		state := out[i]
		for j, ev := range slices.Backward(n.events) {

			switch ev.kind {
			case eventLoad:
				state = false
			case eventStore:
				if state && ev.pos.IsValid() && c.isNonGenerated(ev.pos) {
					diag := analysis.Diagnostic{
						Pos:     ev.pos,
						End:     ev.pos + 1,
						Message: fmt.Sprintf("value assigned to captured error variable %q is overwritten before being read", varName),
						Related: findOverwritingStores(nodes, i, j),
					}
					diags = append(diags, diag)
				}
				state = true
			}
		}
	}

	return diags
}

func (c *ssaContext) buildInlinedCFG(root *ssa.Function, target *ssa.Alloc, loadingClosures map[*ssa.Function]bool) []cfgNode {
	var nodes []cfgNode
	newNode := func() int {
		id := len(nodes)
		nodes = append(nodes, cfgNode{})
		return id
	}

	// buildFn expands fn's blocks, inlining immediately-invoked closures, and returns
	// (entryNodeID, returnNodeIDs).
	var buildFn func(fn *ssa.Function, active map[*ssa.Function]bool) (int, []int)
	buildFn = func(fn *ssa.Function, active map[*ssa.Function]bool) (int, []int) {
		if len(fn.Blocks) == 0 || active[fn] {
			return -1, nil
		}
		active[fn] = true
		defer delete(active, fn)

		blockEntry := make([]int, len(fn.Blocks))
		blockExit := make([]int, len(fn.Blocks))
		var returns []int

		for _, b := range fn.Blocks {
			cur := newNode()
			blockEntry[b.Index] = cur

			for _, instr := range b.Instrs {
				switch x := instr.(type) {
				case *ssa.UnOp:
					if x.Op == token.MUL && c.isCellValue(x.X, target) {
						nodes[cur].events = append(nodes[cur].events, cfgEvent{
							kind: eventLoad,
							pos:  x.Pos(),
						})
					}
				case *ssa.Store:
					if c.isCellValue(x.Addr, target) {
						nodes[cur].events = append(nodes[cur].events, cfgEvent{
							kind:  eventStore,
							store: x,
							pos:   x.Pos(),
						})
					}
				case *ssa.MakeClosure:
					if !c.immClosures[x] {
						if sub, ok := x.Fn.(*ssa.Function); ok && loadingClosures[sub] {
							// Conservative barrier: a non-inlined closure that may load this cell
							// is created/passed here.
							nodes[cur].events = append(nodes[cur].events, cfgEvent{
								kind: eventLoad,
								pos:  x.Pos(),
							})
						}
					}
				case *ssa.Call:
					if mc, ok := c.immCalls[x]; ok {
						if sub, ok := mc.Fn.(*ssa.Function); ok {
							subEntry, subRets := buildFn(sub, active)
							if subEntry >= 0 {
								nodes[cur].succs = append(nodes[cur].succs, subEntry)
								next := newNode()
								for _, r := range subRets {
									nodes[r].succs = append(nodes[r].succs, next)
								}
								cur = next
							}
						}
					}
				}
			}

			blockExit[b.Index] = cur
			if len(b.Instrs) > 0 {
				if _, isRet := b.Instrs[len(b.Instrs)-1].(*ssa.Return); isRet {
					returns = append(returns, cur)
				}
			}
		}

		for _, b := range fn.Blocks {
			exitID := blockExit[b.Index]
			for _, s := range b.Succs {
				nodes[exitID].succs = append(nodes[exitID].succs, blockEntry[s.Index])
			}
		}

		return blockEntry[0], returns
	}

	buildFn(root, make(map[*ssa.Function]bool))
	return nodes
}

func findOverwritingStores(nodes []cfgNode, startNode, startEvent int) []analysis.RelatedInformation {
	var stores []*ssa.Store
	seenStore := make(map[*ssa.Store]bool)

	// Scan remaining events in startNode.
	for j := startEvent + 1; j < len(nodes[startNode].events); j++ {
		ev := nodes[startNode].events[j]
		if ev.kind == eventLoad {
			return nil
		}
		if ev.kind == eventStore {
			if !seenStore[ev.store] {
				seenStore[ev.store] = true
				stores = append(stores, ev.store)
			}
			return storesToRelated(stores)
		}
	}

	// BFS across successor nodes.
	visited := make([]bool, len(nodes))
	queue := append([]int(nil), nodes[startNode].succs...)
	for len(queue) > 0 {
		nid := queue[0]
		queue = queue[1:]
		if visited[nid] {
			continue
		}
		visited[nid] = true

		stopped := false
		for _, ev := range nodes[nid].events {
			if ev.kind == eventLoad {
				stopped = true
				break
			}
			if ev.kind == eventStore {
				if !seenStore[ev.store] {
					seenStore[ev.store] = true
					stores = append(stores, ev.store)
				}
				stopped = true
				break
			}
		}
		if !stopped {
			queue = append(queue, nodes[nid].succs...)
		}
	}

	return storesToRelated(stores)
}

func storesToRelated(stores []*ssa.Store) []analysis.RelatedInformation {
	slices.SortFunc(stores, func(a, b *ssa.Store) int {
		return cmp.Compare(a.Pos(), b.Pos())
	})
	var rel []analysis.RelatedInformation
	for _, s := range stores {
		if s.Pos().IsValid() {
			rel = append(rel, analysis.RelatedInformation{
				Pos:     s.Pos(),
				End:     s.Pos() + 1,
				Message: "overwritten here",
			})
		}
	}
	return rel
}
