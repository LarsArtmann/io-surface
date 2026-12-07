package extract

// Detector rules: pure functions over one resolved call capture that emit
// observations. Every rule is data-driven (tables in tables.go, D6) and fires
// at info severity until fleet evidence promotes it (D4). The registry and
// the metadata table below are the two halves of the rule contract; a parity
// test pins them together.

import (
	"go/ast"
	"go/token"
	"slices"
)

// detector is one registered rule: name + the function that produces its
// observations for a single capture.
type detector struct {
	rule string
	run  func(e *extractor, c *capture) []Observation
}

// fnDetector is the declaration-shaped half of the registry: rules whose
// subject is the whole function (client literals, stat-then-open pairs),
// run once per function so per-capture execution cannot duplicate them.
type fnDetector struct {
	rule string
	run  func(e *extractor, fn *ast.FuncDecl, imports map[string]string, id string) []Observation
}

// Severity is a detector rule's evidence-gated promotion level. A named
// type (not a bare string) makes an off-vocabulary registry entry a compile
// error at the assignment site; the registry-validation test still walks
// every entry so data-driven construction cannot sneak a value past either.
// Rules ship at SeverityInfo and move only on fleet evidence (D4).
type Severity string

const (
	SeverityInfo    Severity = "info"
	SeverityWarning Severity = "warning"
	SeverityError   Severity = "error"
)

// RuleDef is the published half of the rule contract: the stable name, the
// current severity, and the finding message builder the lint face uses.
type RuleDef struct {
	Name        string
	Severity    Severity // SeverityInfo until T17 evidence-gated promotion (D4)
	Description string
	Message     func(o Observation) string
	// MetadataOnly marks rules emitted directly by machinery (today: the
	// suppression scanner's ignore-invalid) rather than by a registered
	// detector over a capture. The parity test exempts them from the
	// reverse direction (metadata -> detector) only.
	MetadataOnly bool
}

// detectors is the execution registry (order = observation emission order per
// capture; global ordering is imposed by sortedObservations).
var detectors = []detector{
	{rule: RuleErrDropped, run: detectErrDropped},
	{rule: RuleCloserMissing, run: detectCloserMissing},
	{rule: RuleCloserMissing, run: detectBodyUnclosed},
	{rule: RuleCtxDropped, run: detectCtxDropped},
	{rule: RuleDeferInLoop, run: detectDeferInLoop},
	{rule: RuleIOInLoop, run: detectIOInLoop},
	{rule: RuleClientNoTimeout, run: detectBareHTTPHelper},
	{rule: RuleTinyBuffer, run: detectTinyBuffer},
}

// fnDetectors is the declaration-shaped registry (once per function).
var fnDetectors = []fnDetector{
	{rule: RuleClientNoTimeout, run: detectClientNoTimeout},
	{rule: RuleStatThenOpen, run: detectStatThenOpen},
	{rule: RuleWriteNonAtomic, run: detectWriteNonAtomic},
}

// detectorRules is the metadata registry. Message receives the observation's
// Evidence clause and returns the complete human-facing finding message.
var detectorRules = []RuleDef{
	{
		Name:        RuleErrDropped,
		Severity:    SeverityInfo,
		Description: "a watched call's error return is discarded",
		Message: func(o Observation) string {
			return o.Evidence + " — the error return is unchecked; handle it or ignore deliberately with `_ =`"
		},
	},
	{
		Name:        RuleCloserMissing,
		Severity:    SeverityInfo,
		Description: "a value from a closable constructor is never closed or handed off",
		Message: func(o Observation) string {
			return o.Evidence + " — nothing closes it in this function; add `defer <name>.Close()` or hand off ownership"
		},
	},
	{
		Name:        RuleCtxDropped,
		Severity:    SeverityInfo,
		Description: "a context.Context is in scope but the call uses the context-blind variant",
		Message: func(o Observation) string {
			return o.Evidence
		},
	},
	{
		Name:        RuleDeferInLoop,
		Severity:    SeverityInfo,
		Description: "a deferred close or I/O call runs inside a loop but executes at function exit",
		Message: func(o Observation) string {
			return o.Evidence
		},
	},
	{
		Name:        RuleClientNoTimeout,
		Severity:    SeverityInfo,
		Description: "an HTTP client or helper without a timeout",
		Message: func(o Observation) string {
			return o.Evidence
		},
	},
	{
		Name:        RuleStatThenOpen,
		Severity:    SeverityInfo,
		Description: "the same path expression is stat'd and then opened (double syscall, TOCTOU)",
		Message: func(o Observation) string {
			return o.Evidence
		},
	},
	{
		Name:        RuleIOInLoop,
		Severity:    SeverityInfo,
		Description: "a watched I/O call sits inside a loop body (N+1 shape)",
		Message: func(o Observation) string {
			return o.Evidence
		},
	},
	{
		Name:        RuleWriteNonAtomic,
		Severity:    SeverityInfo,
		Description: "a direct final-path write without a temp+rename in the same function",
		Message: func(o Observation) string {
			return o.Evidence + " — a crash mid-write tears the file; use github.com/larsartmann/go-atomic-write (atomicwrite.Write/WriteVerified: temp+fsync+rename under a fingerprint check), or declare the write harmless with claims durability \"ephemeral\""
		},
	},
	{
		Name:        RuleTinyBuffer,
		Severity:    SeverityInfo,
		Description: "a sub-page buffer feeds a read/write helper (syscall amplification)",
		Message: func(o Observation) string {
			return o.Evidence
		},
	},
	{
		Name:        RuleIgnoreInvalid,
		Severity:    SeverityInfo,
		Description: "a suppression directive is malformed (unknown rule or missing reason)",
		Message: func(o Observation) string {
			return o.Evidence + " — grammar: //io-surface:ignore <rule> <reason…>; " + o.Call + ", so nothing was suppressed"
		},
		MetadataOnly: true,
	},
}

// DetectorRule returns the published metadata for a detector rule name —
// the lookup the lint face uses to build stable rule IDs, severities, and
// messages (D7: "io-surface/" + Name is the finding contract).
func DetectorRule(name string) (RuleDef, bool) {
	for _, r := range detectorRules {
		if r.Name == name {
			return r, true
		}
	}

	return RuleDef{}, false
}

// DetectorRules lists every rule's published metadata, in registry order —
// the vocabulary source for docs and SARIF rule descriptions.
func DetectorRules() []RuleDef { return slices.Clone(detectorRules) }

// detectErrDropped implements D8 exactly: a blank error slot in a named
// assignment is flagged (`x, _ := os.ReadFile(p)`), a fully blank assignment
// is a deliberate ignore (`_ = os.Remove(p)`) and stays silent, bare
// statement calls drop everything and are flagged, while returned, deferred
// (cleanup defers legitimately ignore), and expression-embedded calls never
// fire.
func detectErrDropped(e *extractor, c *capture) []Observation {
	errPos, watched := errResults[c.sel]
	if !watched {
		return nil
	}
	switch c.shape {
	case shapeBare:
		return []Observation{e.emit(c, RuleErrDropped, evidenceOf(&e.fset, c.node)+" (results discarded)")}
	case shapeAssign:
		if len(c.blanks) == c.slots {
			return nil // D8: every slot blank is a deliberate ignore
		}
		for _, p := range errPos {
			if slices.Contains(c.blanks, c.slotIdx+p) {
				return []Observation{e.emit(c, RuleErrDropped, evidenceOf(&e.fset, c.parent))}
			}
		}
	}

	return nil
}

// detectCloserMissing flags closable constructor results that are never
// closed AND never handed off in the enclosing function. The ownership
// classifier is deliberately conservative: any return, call argument, or
// assignment counts as a hand-off and silences the rule — a false negative
// costs less than a false positive at info tier (D4). Method receivers other
// than Close (f.Read) do NOT transfer ownership, so the classic
// used-but-never-closed leak still fires.
func detectCloserMissing(e *extractor, c *capture) []Observation {
	if !closableCtors[c.sel] {
		return nil
	}
	if c.shape != shapeAssign || c.slotIdx != 0 {
		return nil
	}
	assign, ok := c.parent.(*ast.AssignStmt)
	if !ok || len(assign.Lhs) == 0 {
		return nil
	}
	binding, ok := assign.Lhs[0].(*ast.Ident)
	if !ok || binding.Name == "_" || slices.Contains(c.blanks, 0) {
		return nil
	}
	scan := closerScan{bindingName: binding.Name, bindingPos: binding.Pos()}
	ast.Walk(&scan, c.fn.Body)
	if scan.closed || scan.transferred {
		return nil
	}
	obs := e.emit(c, RuleCloserMissing, evidenceOf(&e.fset, c.parent))
	obs.HandleEscapes = handleEscapes(c.fn.Body, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)

		return ok && id.Name == binding.Name && id.Pos() != binding.Pos()
	})

	return []Observation{obs}
}

// closerScan classifies every mention of the constructor-bound identifier.
type closerScan struct {
	bindingName string
	bindingPos  token.Pos
	stack       []ast.Node
	closed      bool
	transferred bool
	used        bool
}

func (s *closerScan) Visit(n ast.Node) ast.Visitor {
	if n == nil {
		s.stack = s.stack[:len(s.stack)-1]

		return nil
	}
	var parent ast.Node
	if len(s.stack) > 0 {
		parent = s.stack[len(s.stack)-1]
	}
	s.stack = append(s.stack, n)
	if id, ok := n.(*ast.Ident); ok && id.Name == s.bindingName && id.Pos() != s.bindingPos {
		s.classify(id, parent)
	}

	return s
}

func (s *closerScan) classify(id *ast.Ident, parent ast.Node) {
	switch p := parent.(type) {
	case *ast.SelectorExpr:
		if p.X == id && p.Sel.Name == "Close" {
			s.closed = true
		} else {
			s.used = true
		}
	case *ast.ReturnStmt:
		s.transferred = true
	case *ast.CallExpr:
		if p.Fun == id {
			s.used = true
		} else {
			s.transferred = true
		}
	case *ast.AssignStmt, *ast.KeyValueExpr, *ast.SendStmt:
		s.transferred = true
	default:
		s.used = true
	}
}

// detectBodyUnclosed is the closer-missing http variant: resp.Body carries
// the close duty. Field accesses (resp.StatusCode, resp.Body reads) do not
// transfer ownership — io.ReadAll(resp.Body) without a Close is the classic
// leak and still fires — while returning or passing the whole resp silences
// the rule (ownership moved).
func detectBodyUnclosed(e *extractor, c *capture) []Observation {
	if !httpBodyCtors[c.sel] || c.shape != shapeAssign || c.slotIdx != 0 {
		return nil
	}
	assign, ok := c.parent.(*ast.AssignStmt)
	if !ok || len(assign.Lhs) == 0 {
		return nil
	}
	binding, ok := assign.Lhs[0].(*ast.Ident)
	if !ok || binding.Name == "_" || slices.Contains(c.blanks, 0) {
		return nil
	}
	scan := bodyScan{bindingName: binding.Name, bindingPos: binding.Pos()}
	ast.Inspect(c.fn.Body, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		outer, ok := sel.X.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		x, ok := outer.X.(*ast.Ident)
		if ok && x.Name == scan.bindingName && outer.Sel.Name == "Body" && sel.Sel.Name == "Close" {
			scan.closed = true
		}

		return true
	})
	if !scan.closed {
		ast.Walk(&scan, c.fn.Body)
	}
	if scan.closed || scan.transferred {
		return nil
	}
	obs := e.emit(c, RuleCloserMissing, evidenceOf(&e.fset, c.parent))
	obs.HandleEscapes = handleEscapes(c.fn.Body, func(n ast.Node) bool {
		return isBodySelector(n, binding.Name)
	})

	return []Observation{obs}
}

// isBodySelector reports whether n is the `<name>.Body` selector expression.
func isBodySelector(n ast.Node, name string) bool {
	sel, ok := n.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Body" {
		return false
	}
	x, ok := sel.X.(*ast.Ident)

	return ok && x.Name == name
}

// handleEscapes reports whether the tracked handle expression (matched by
// match) leaves the enclosing function as a VALUE: the whole chain from the
// handle up to the nearest return, assignment or channel send consists only
// of value containers, so the handle itself is the thing being returned,
// stored or sent. It is read-only and runs only after a closer-missing
// finding is already decided, so it can never change a verdict; it only
// tells the lint face that a claims.ownership="caller" claim has something
// to corroborate. A handle that is merely used inside such a statement
// (a method call in a return, a read whose result is assigned, a body
// passed to io.ReadAll) does not count: the value never leaves. Nested
// function literals are skipped: their returns and stores belong to a
// different function.
func handleEscapes(body *ast.BlockStmt, match func(ast.Node) bool) bool {
	if body == nil {
		return false
	}
	s := escapeScan{match: match}
	ast.Walk(&s, body)

	return s.escapes
}

// escapeScan keeps the ancestor stack so a matched handle can be classified
// by the chain of nodes between it and the enclosing return, assignment or
// send.
type escapeScan struct {
	match   func(ast.Node) bool
	stack   []ast.Node
	escapes bool
}

func (s *escapeScan) Visit(n ast.Node) ast.Visitor {
	if n == nil {
		s.stack = s.stack[:len(s.stack)-1]

		return nil
	}
	if _, ok := n.(*ast.FuncLit); ok {

		return nil
	}
	if s.match(n) && s.chainIsValue(n) {
		s.escapes = true
	}
	s.stack = append(s.stack, n)

	return s
}

// chainIsValue reports whether every node from child up to the nearest
// return, assignment or send is a transparent value container (a composite
// literal element or key-value, a parenthesized copy, the address of a
// composite literal), so the child is the value that leaves. Anything else
// on the way (a selector, a call, a binary or index expression, a
// conversion) means the handle is consumed.
func (s *escapeScan) chainIsValue(child ast.Node) bool {
	for i := len(s.stack) - 1; i >= 0; i-- {
		switch p := s.stack[i].(type) {
		case *ast.ReturnStmt:
			return containsExpr(p.Results, child)
		case *ast.AssignStmt:
			// Only the right-hand side stores; the left-hand side overwrites
			// the binding and does not move the handle out.
			return containsExpr(p.Rhs, child)
		case *ast.SendStmt:
			return p.Value == child
		case *ast.CompositeLit:
			if !containsExpr(p.Elts, child) {
				return false
			}
			child = p
		case *ast.KeyValueExpr:
			if p.Value != child {
				return false
			}
			child = p
		case *ast.UnaryExpr:
			// Only the address of a composite literal is transparent
			// (&server{conn: f} stores f inside the struct it points to);
			// a dereference or arithmetic reads a value out.
			if p.Op != token.AND || p.X != child {
				return false
			}
			child = p
		default:
			return false
		}
	}

	return false
}

// containsExpr reports whether node is one of the expression list elements,
// compared by identity.
func containsExpr(list []ast.Expr, node ast.Node) bool {
	for _, x := range list {
		if x == node {
			return true
		}
	}

	return false
}

// bodyScan classifies mentions of the response binding: field accesses are
// neutral, whole-response returns/arguments/storage transfer ownership.
type bodyScan struct {
	bindingName string
	bindingPos  token.Pos
	stack       []ast.Node
	closed      bool
	transferred bool
}

func (s *bodyScan) Visit(n ast.Node) ast.Visitor {
	if n == nil {
		s.stack = s.stack[:len(s.stack)-1]

		return nil
	}
	var parent ast.Node
	if len(s.stack) > 0 {
		parent = s.stack[len(s.stack)-1]
	}
	s.stack = append(s.stack, n)
	if id, ok := n.(*ast.Ident); ok && id.Name == s.bindingName && id.Pos() != s.bindingPos {
		switch p := parent.(type) {
		case *ast.SelectorExpr:
			if p.X == id {
				return s // field access: neutral
			}
			s.transferred = true
		case *ast.ReturnStmt:
			s.transferred = true
		case *ast.CallExpr:
			if p.Fun != id {
				s.transferred = true
			}
		case *ast.AssignStmt, *ast.KeyValueExpr, *ast.SendStmt:
			s.transferred = true
		}
	}

	return s
}

// detectCtxDropped fires when a context.Context is in scope (the enclosing
// function takes one) but the call uses the context-blind variant. The
// documented FP class: functions that deliberately detach work from the
// caller's cancellation (background cleanup) still fire at info tier — the
// finding is the nudge, not the verdict.
func detectCtxDropped(e *extractor, c *capture) []Observation {
	variant, watched := ctxVariantPairs[c.sel]
	if !watched || !c.ctxParam {
		return nil
	}

	return []Observation{e.emit(c, RuleCtxDropped, evidenceOf(&e.fset, c.node)+" — the enclosing function takes a context.Context; prefer "+variant)}
}

// detectDeferInLoop flags deferred calls inside loop bodies: defers run at
// FUNCTION exit, so every iteration's handle stays open until then. Fires on
// Close-method defers and on deferred watched I/O calls alike; plain closes
// in loops are the correct pattern and never fire.
func detectDeferInLoop(e *extractor, c *capture) []Observation {
	if !c.inLoop || c.shape != shapeDeferred {
		return nil
	}
	isClose := false
	if sel, ok := c.node.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Close" {
		isClose = true
	}
	if !isClose && c.sel == "" {
		return nil // unwatched non-Close defers are out of the I/O scope
	}

	return []Observation{e.emit(c, RuleDeferInLoop, evidenceOf(&e.fset, c.node)+" — defers run at function exit, so earlier loop iterations' resources stay open until then; move the body into a helper func and defer there")}
}

// detectIOInLoop is the N+1 shape: a watched resolved I/O call inside a loop
// body. Info only — hoisting is context-dependent and the fix may be wrong
// for streamed workloads.
func detectIOInLoop(e *extractor, c *capture) []Observation {
	if !c.inLoop || c.sel == "" || c.shape == shapeDeferred {
		return nil
	}
	// Same-path refinement (superb T16): per-item I/O — the target printed
	// form IS a range iteration identifier and occurs once per loop — is the
	// fleet's dominant non-actionable class and stays silent. Everything
	// else fires: fixed targets (every iteration re-opens the same file),
	// repeated targets within one loop, and unkeyable calls (no argument to
	// key on).
	if c.targetKey != "" && c.perItem && c.loopSeen <= 1 {
		return nil
	}

	return []Observation{e.emit(c, RuleIOInLoop, evidenceOf(&e.fset, c.node)+" — I/O inside a loop (N+1 shape); consider hoisting or batching")}
}

// detectBareHTTPHelper flags http.Get/Post/PostForm/Head: they use the
// package default client, which has NO timeout — a hung server hangs the
// caller forever.
func detectBareHTTPHelper(e *extractor, c *capture) []Observation {
	if !httpBodyCtors[c.sel] {
		return nil
	}

	return []Observation{e.emit(c, RuleClientNoTimeout, evidenceOf(&e.fset, c.node)+" — the default client has no timeout; use a client with Timeout set (or a request with context)")}
}
