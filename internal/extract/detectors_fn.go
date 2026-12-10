package extract

// Declaration-shaped detector rules and their helpers (the fnDetectors
// registry half): rules whose subject is the whole function — client
// origins, stat-then-open pairs, final-path writes — plus the small helpers
// they share. Split from detectors.go for the 650-line file gate.

import (
	"fmt"
	"go/ast"
	"go/token"
	"strconv"
	"strings"
)

// detectClientNoTimeout flags every place a client without a Timeout is
// created: an http.Client{…} literal with no Timeout field, or a call to a
// tabled bare-client constructor. The finding sits at that origin. A client
// bound to a variable (`client := …`, `client = …`, `var client = …`) is
// exempt only when that variable receives a .Timeout assignment after the
// origin and before the first request call that follows the origin in the
// same function: the client is bounded before anything uses it. Whatever
// precedes the origin — an earlier request call, a Timeout set on the value
// the variable held before — belongs to an earlier client of the same name
// and neither silences nor consumes this one. An origin with no variable
// (returned, passed, stored, called on directly) is handed off as it is and
// can never be silenced. Declaration-shaped, run once per function; one
// finding per origin, however many requests go through it.
func detectClientNoTimeout(e *extractor, fn *ast.FuncDecl, imports map[string]string, id string) []Observation {
	origins := clientOriginsOf(e, fn.Body, imports)
	if len(origins) == 0 {
		return nil
	}
	uses := clientUsesOf(fn.Body)
	var obs []Observation
	for _, o := range origins {
		if o.binding != "" && uses[o.binding].boundedFrom(o.node.Pos(), fn.Body.End()) {
			continue
		}
		obs = append(obs, Observation{
			SiteID:   id,
			Rule:     RuleClientNoTimeout,
			Call:     o.call,
			Location: e.locOf(o.node),
			Evidence: o.evidence,
		})
	}

	return obs
}

// clientOrigin is one place a client without a Timeout is created: the node
// the finding is anchored at, the Call text and evidence it is reported with,
// and the variable it is bound to ("" when there is none).
type clientOrigin struct {
	node     ast.Node
	call     string
	evidence string
	binding  string
}

// clientOriginsOf collects the origins of a function body in source order,
// each with the variable it is bound to: the plain identifier that a := / =
// assigns the origin to at the same index (`client := &http.Client{}`,
// `client := oauth2.NewClient(ctx, src)`), or the single name of the var
// declaration that initializes it (`var client = &http.Client{}`). A blank, a
// field, an index, a multi-value call or a var with several names binds
// nothing.
func clientOriginsOf(e *extractor, body *ast.BlockStmt, imports map[string]string) []clientOrigin {
	bindings := map[ast.Node]string{}
	var origins []clientOrigin
	ast.Inspect(body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.ValueSpec:
			if len(node.Names) == 1 && len(node.Values) == 1 && node.Names[0].Name != "_" {
				bindings[clientValue(node.Values[0])] = node.Names[0].Name
			}
		case *ast.AssignStmt:
			if len(node.Lhs) != len(node.Rhs) {
				return true
			}
			for i, rhs := range node.Rhs {
				if lhs, ok := node.Lhs[i].(*ast.Ident); ok && lhs.Name != "_" {
					bindings[clientValue(rhs)] = lhs.Name
				}
			}
		case *ast.CallExpr:
			if ctor, tabled := tabledBareClientCtor(e, node); tabled {
				origins = append(origins, clientOrigin{
					node:     node,
					call:     ctor.call,
					evidence: evidenceOf(&e.fset, node) + " — " + ctor.note,
					binding:  bindings[node],
				})
			}
		case *ast.CompositeLit:
			if isBareClientLiteral(imports, node) {
				origins = append(origins, clientOrigin{
					node:     node,
					call:     "http.Client{}",
					evidence: evidenceOf(&e.fset, node) + " — no Timeout field; a hung server hangs this client forever",
					binding:  bindings[node],
				})
			}
		}

		return true
	})

	return origins
}

// clientValue is the expression a variable is bound to, with a leading
// address-of dropped: `&http.Client{}` and `http.Client{}` are one origin.
func clientValue(expr ast.Expr) ast.Node {
	if addr, ok := expr.(*ast.UnaryExpr); ok && addr.Op == token.AND {
		return addr.X
	}

	return expr
}

// isBareClientLiteral reports whether lit is an http.Client composite
// literal — through any alias that resolves to net/http — whose elements
// carry no Timeout field.
func isBareClientLiteral(imports map[string]string, lit *ast.CompositeLit) bool {
	sel, ok := lit.Type.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Client" {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	if !ok || imports[x.Name] != "http" {
		return false
	}
	for _, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			if key, ok := kv.Key.(*ast.Ident); ok && key.Name == "Timeout" {
				return false
			}
		}
	}

	return true
}

// tabledBareClientCtor matches `alias.Name(…)` against bareClientCtors. The
// alias is resolved to its import path through the parsed file's import list:
// pkgOf does not know these packages, and the alias need not be the package's
// own name.
func tabledBareClientCtor(e *extractor, call *ast.CallExpr) (bareClientCtor, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return bareClientCtor{}, false
	}
	x, ok := sel.X.(*ast.Ident)
	if !ok {
		return bareClientCtor{}, false
	}
	for _, imp := range e.currentImports {
		if imp.local != x.Name {
			continue
		}
		if ctor, tabled := bareClientCtors[imp.path][sel.Sel.Name]; tabled {
			return ctor, true
		}
	}

	return bareClientCtor{}, false
}

// clientUses is what one function does to one client variable, by source
// position: where it sends requests through the variable, and where it
// assigns the variable's Timeout field.
type clientUses struct {
	requests []token.Pos // every request call `v.Get(…)`, by position
	timeouts []token.Pos // every `v.Timeout = …` assignment, by position
}

// boundedFrom reports whether the client the variable holds from position
// origin on is given a Timeout before its first request call. Both must
// follow the origin: a request call or a Timeout assignment positioned before
// it hit the value the variable held earlier (a re-binding `client = …`),
// which is a different client. fnEnd stands in for a first request call that
// never comes, so a Timeout assigned anywhere after the origin bounds a
// client that is not used in this function.
func (u clientUses) boundedFrom(origin, fnEnd token.Pos) bool {
	firstUse := fnEnd
	for _, at := range u.requests {
		if origin < at && at < firstUse {
			firstUse = at
		}
	}
	for _, at := range u.timeouts {
		if origin < at && at < firstUse {
			return true
		}
	}

	return false
}

// clientUsesOf collects, per variable name, the request calls sent through
// it and the assignments to its Timeout field. Names are tracked, not
// variables: without type facts, a shadowing declaration that follows the
// origin is invisible.
func clientUsesOf(body *ast.BlockStmt) map[string]clientUses {
	uses := map[string]clientUses{}
	ast.Inspect(body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range node.Lhs {
				sel, ok := lhs.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "Timeout" {
					continue
				}
				if v, ok := sel.X.(*ast.Ident); ok {
					u := uses[v.Name]
					u.timeouts = append(u.timeouts, node.Pos())
					uses[v.Name] = u
				}
			}
		case *ast.CallExpr:
			sel, ok := node.Fun.(*ast.SelectorExpr)
			if !ok || !clientRequestMethods[sel.Sel.Name] {
				return true
			}
			if v, ok := sel.X.(*ast.Ident); ok {
				u := uses[v.Name]
				u.requests = append(u.requests, node.Pos())
				uses[v.Name] = u
			}
		}

		return true
	})

	return uses
}

// statOpeners pairs a preceding stat with the calls stat-then-open guards:
// identical path expressions mean a double syscall (and a TOCTOU window).
var statOpeners = map[string]bool{
	"os.Open": true, "os.Create": true, "os.OpenFile": true,
	"os.ReadFile": true, "os.WriteFile": true,
}

// detectStatThenOpen pairs os.Stat/os.Lstat with an open/read/write of the
// SAME path expression within one function (printer-normalized comparison).
// Only exact expression matches fire — anything looser would be guesswork.
func detectStatThenOpen(e *extractor, fn *ast.FuncDecl, imports map[string]string, id string) []Observation {
	statPaths := map[string]string{} // printed path -> first stat location
	var obs []Observation
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		x, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		key := imports[x.Name]
		name := sel.Sel.Name
		if len(call.Args) == 0 {
			return true
		}
		printed := ""
		switch {
		case (key == "os" && (name == "Stat" || name == "Lstat")):
			printed = evidenceOf(&e.fset, call.Args[0])
			if _, exists := statPaths[printed]; !exists {
				statPaths[printed] = e.locOf(call)
			}
		case statOpeners[key+"."+name]:
			printed = evidenceOf(&e.fset, call.Args[0])
			if statLoc, exists := statPaths[printed]; exists && statLoc != e.locOf(call) {
				obs = append(obs, Observation{
					SiteID:   id,
					Rule:     RuleStatThenOpen,
					Call:     key + "." + name,
					Location: e.locOf(call),
					Evidence: fmt.Sprintf("%s.%s of %s (stat'd at %s) — double syscall and a TOCTOU window; %s",
						key, name, printed, statLoc, statThenAdvice(e, key+"."+name, call)),
				})
			}
		}

		return true
	})

	return obs
}

// statThenAdvice is the fix clause for a stat-then-open pair. Write-shaped
// openers get the first-party atomic-write pointer (fix-should-name-the-fix:
// its fingerprint check replaces the existence stat); read-shaped ones keep
// the plain open-and-handle-error advice — go-atomic-write has no read face.
func statThenAdvice(e *extractor, callKey string, call *ast.CallExpr) string {
	if callKey == "os.WriteFile" || callKey == "os.Create" || (callKey == "os.OpenFile" && openFileCreates(e, call)) {
		return "open and handle the error instead, or write via github.com/larsartmann/go-atomic-write (its fingerprint check replaces the stat)"
	}

	return "open and handle the error instead"
}

// tinyBufferThreshold is the page-size bar: reads below it mean syscall
// amplification (one Read syscall per 512 bytes instead of per 4096).
const tinyBufferThreshold = 4096

// detectTinyBuffer flags sub-page buffers that feed read/write helpers. The
// observation anchors at the call (the capture point) but names the make
// site, so the fix lands where the allocation is.
func detectTinyBuffer(e *extractor, c *capture) []Observation {
	idxs, watched := tinyBufferConsumers[c.sel]
	// The amplification only matters under repetition: a once-called tiny
	// buffer is not the bug shape (plan T22: ".Read in loop").
	if !watched || !c.inLoop || len(c.node.Args) <= idxs[0] {
		return nil
	}
	arg, ok := c.node.Args[idxs[0]].(*ast.Ident)
	if !ok {
		return nil
	}
	binding, size := makeBufferBinding(c.fn, arg.Name)
	if binding == nil || size < 0 || size >= tinyBufferThreshold {
		return nil
	}

	return []Observation{e.emit(c, RuleTinyBuffer,
		fmt.Sprintf("%s = make([]byte, %d) feeds %s — %d-byte reads amplify syscalls; size to >= %d (or use bufio.Scanner)",
			arg.Name, size, c.sel, size, tinyBufferThreshold))}
}

// makeBufferBinding finds `name := make([]byte, N)` in fn and returns the
// make call plus its literal size (-1 when the size is not a plain literal).
func makeBufferBinding(fn *ast.FuncDecl, name string) (*ast.CallExpr, int64) {
	var found *ast.CallExpr
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok || len(assign.Rhs) != 1 || len(assign.Lhs) != 1 {
			return true
		}
		lhs, ok := assign.Lhs[0].(*ast.Ident)
		if !ok || lhs.Name != name {
			return true
		}
		call, ok := assign.Rhs[0].(*ast.CallExpr)
		if !ok || len(call.Args) < 2 {
			return true
		}
		mk, ok := call.Fun.(*ast.Ident)
		if !ok || mk.Name != "make" {
			return true
		}
		arrayType, ok := call.Args[0].(*ast.ArrayType)
		if !ok {
			return true
		}
		if elt, ok := arrayType.Elt.(*ast.Ident); !ok || elt.Name != "byte" {
			return true
		}
		lit, ok := call.Args[1].(*ast.BasicLit)
		if !ok || lit.Kind != token.INT {
			return true
		}
		if _, err := strconv.ParseInt(lit.Value, 0, 64); err != nil {
			return true
		}
		found = call

		return true
	})
	if found == nil {
		return nil, -1
	}
	lit := found.Args[1].(*ast.BasicLit)
	size, _ := strconv.ParseInt(lit.Value, 0, 64)

	return found, size
}

// detectWriteNonAtomic flags direct final-path writes in functions that
// never rename a temp into place (plan T21). Functions that ARE sanctioned
// atomic-write seams are exempt — the wrapper exists precisely to own the
// raw write. The observation names the write; lint weighs durability claims.
func detectWriteNonAtomic(e *extractor, fn *ast.FuncDecl, imports map[string]string, id string) []Observation {
	if isSeamSymbol(e, id) {
		return nil
	}
	hasRename := false
	var writes []*ast.CallExpr
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		x, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		key := imports[x.Name] + "." + sel.Sel.Name
		if key == "os.Rename" {
			hasRename = true

			return true
		}
		if writeCreators[key] && (key != "os.OpenFile" || openFileCreates(e, call)) {
			writes = append(writes, call)
		}

		return true
	})
	if hasRename || len(writes) == 0 {
		return nil
	}
	obs := make([]Observation, 0, len(writes))
	for _, w := range writes {
		obs = append(obs, Observation{
			SiteID:   id,
			Rule:     RuleWriteNonAtomic,
			Call:     callKey(imports, w),
			Location: e.locOf(w),
			Evidence: evidenceOf(&e.fset, w) + " — direct final-path write without a temp+rename in this function",
		})
	}

	return obs
}

// isSeamSymbol reports whether the enclosing symbol's base name is a
// registered seam (atomicWriteFile et al.) — the sanctioned raw-write site.
func isSeamSymbol(e *extractor, id string) bool {
	if i := strings.LastIndex(id, "."); i >= 0 {
		if _, isSeam := e.seams[id[i+1:]]; isSeam {
			return true
		}
	}

	return false
}

// openFileCreates reports whether an os.OpenFile call passes creation flags
// (a name-based match on the O_* flag idents — the hermetic stand-in for
// flag-constant resolution).
func openFileCreates(e *extractor, call *ast.CallExpr) bool {
	if len(call.Args) < 2 {
		return false
	}
	printed := evidenceOf(&e.fset, call.Args[1])
	if printed == "" {
		return false
	}

	return strings.Contains(printed, "O_CREATE") || strings.Contains(printed, "O_WRONLY") ||
		strings.Contains(printed, "O_RDWR") || strings.Contains(printed, "O_APPEND")
}

// callKey renders the resolved package-qualified call name for an observation.
func callKey(imports map[string]string, call *ast.CallExpr) string {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	x, ok := sel.X.(*ast.Ident)
	if !ok {
		return ""
	}

	return imports[x.Name] + "." + sel.Sel.Name
}
