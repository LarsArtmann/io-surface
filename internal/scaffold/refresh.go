package scaffold

import (
	"fmt"
	"slices"
	"strings"

	"cuelang.org/go/cue/ast"
	cueliteral "cuelang.org/go/cue/literal"
	"cuelang.org/go/cue/parser"
	"cuelang.org/go/cue/token"

	errorfamily "github.com/larsartmann/go-error-family"

	"github.com/larsartmann/io-surface/internal/extract"
)

const (
	// codeFactsUnreadable rejects a facts.cue that a refresh cannot seed from.
	codeFactsUnreadable = "init.facts-unreadable"
	// codeSiblingUnreadable rejects a sibling file whose declarations cannot
	// be read, because the refresh then cannot tell whether facts.cue must
	// drop its scope or enforcement field.
	codeSiblingUnreadable = "init.sibling-unreadable"
	// auditMethod is the provenance string factsCUE stamps into the audit
	// block; the refresh reuses it so both writers agree.
	auditMethod = "io-surface extract (AST, stdlib-only)"
)

// ErrFactsUnreadable means the committed facts.cue cannot be parsed or has
// no sites struct, so a refresh cannot seed from it. There is deliberately
// no fallback to bare regeneration: regenerating would silently drop every
// declared-but-unextracted site and every inline claim (issue #5).
var ErrFactsUnreadable = errorfamily.NewRejection(codeFactsUnreadable, "facts.cue is not a refreshable manifest")

// errSiblingUnreadable means a sibling .cue file of the manifest package
// does not parse, so the refresh cannot tell which file owns scope and
// enforcement. Refusing beats writing a second copy that conflicts under
// unification.
var errSiblingUnreadable = errorfamily.NewRejection(codeSiblingUnreadable, "a manifest sibling file does not parse")

// RefreshFacts returns the refreshed facts.cue for a tree whose extraction
// reports sites. It is pure: no file is read or written.
//
// The result seeds from existing (the committed facts.cue) and keeps every
// byte it does not have to change, so declarations the extractor cannot see
// (sites marked extractable: false, inline claims, a hand-written scope)
// survive a forced refresh. Only facts move:
//
//   - an extracted site with a family gets the location list and the
//     facts.call list of its entry under sites replaced by fresh ones, unless
//     the committed list already holds the fresh items in the fresh order:
//     layout is presentation, so such a list stays byte for byte. The
//     extractor's order is the canonical one, so a list in another order is
//     rendered once in the standard form and order. Every other field of
//     that entry stays as declared. A missing location or facts.call is
//     appended to its struct as a plain line;
//   - an extracted site with a family and no entry yet is appended to the
//     sites struct, rendered exactly as a bare scaffold renders it;
//   - an entry extraction no longer reports is left untouched: it is a
//     declaration, not a fact;
//   - the audit block's commit, date, claims and method are regenerated.
//
// siblings are the other .cue files of the same CUE package. A sibling wins
// a top-level scope or enforcement field only when it binds that field to a
// value: a non-optional field whose value is a basic literal, a struct
// literal or a list literal. Such a field is removed from the result,
// because the sibling is the one unification keeps and a second copy can
// only conflict. A constraint never wins, so an optional field
// (enforcement?: "gate" | "audit"), a definition reference (scope: #Scope),
// any other reference, a disjunction, an interpolation or a call leaves the
// field in facts.cue alone: schema.cue carries both of the rules named above
// in every standard manifest, and a rule about a value is not the value.
// Without a binding sibling the existing field, default or hand-written,
// stays byte-for-byte.
func RefreshFacts(existing []byte, sites []*extract.Site, date, commit string, siblings [][]byte) ([]byte, error) {
	r := &refresher{src: existing}
	file, err := parseCUE("facts.cue", existing)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrFactsUnreadable, err)
	}
	sitesStruct := topStruct(file, "sites")
	if sitesStruct == nil {
		return nil, fmt.Errorf("%w: no sites struct", ErrFactsUnreadable)
	}

	r.refreshSites(sitesStruct, sites)
	if audit := topStruct(file, "audit"); audit != nil {
		r.refreshAudit(audit, sites, date, commit)
	} else {
		r.insertAudit(file, sites, date, commit)
	}
	for _, name := range [...]string{"scope", "enforcement"} {
		declared, err := siblingDeclares(siblings, name)
		if err != nil {
			return nil, err
		}
		if declared {
			r.removeTopField(file, name)
		}
	}

	out, err := r.apply()
	if err != nil {
		return nil, err
	}
	if _, err := parseCUE("facts.cue", out); err != nil {
		return nil, fmt.Errorf("%w: the refreshed text does not parse: %w", ErrFactsUnreadable, err)
	}

	return out, nil
}

// refresher collects the edits of one facts.cue refresh. Every offset refers
// to src, the original text, so the edits can be applied back to front
// without one edit moving the target of another.
type refresher struct {
	src     []byte
	splices []splice
	appends []*appendOp
}

// splice replaces src[start:end] with text. A zero-length range inserts.
type splice struct {
	start, end int
	text       string
}

// appendOp is the text queued as the last element of one struct, in the
// order it was queued. It becomes a splice when the edits are applied.
type appendOp struct {
	rbrace token.Pos
	text   strings.Builder
}

// replace swaps the bytes of node for text.
func (r *refresher) replace(n ast.Node, text string) {
	r.splices = append(r.splices, splice{start: offset(n.Pos()), end: offset(n.End()), text: text})
}

// insertInto queues text as the last element of the struct closing at
// rbrace. The text must end with a newline. Text queued for one struct
// keeps the order of the calls, so a location and a facts block land in that
// order. Where the text goes is decided when the edits are applied:
//
//   - a closing brace on its own line: right in front of that line, as a
//     plain line in the struct's own indentation, because a newline already
//     separates CUE fields;
//   - a closing brace on the line of the last element: behind a comma and a
//     newline, because CUE needs one between two elements on one line.
func (r *refresher) insertInto(rbrace token.Pos, text string) {
	op := r.appendOp(rbrace)
	if op == nil {
		r.appends = append(r.appends, &appendOp{rbrace: rbrace})
		op = r.appends[len(r.appends)-1]
	}
	op.text.WriteString(text)
}

// appendOp returns the text already queued for the struct closing at
// rbrace, or nil.
func (r *refresher) appendOp(rbrace token.Pos) *appendOp {
	for _, op := range r.appends {
		if op.rbrace == rbrace {
			return op
		}
	}

	return nil
}

// splice is the edit that writes the queued text in front of the closing
// brace. The brace keeps its indentation and whatever comment precedes it.
func (a *appendOp) splice(src []byte) splice {
	// line is where the indentation in front of the closing brace starts.
	line := offset(a.rbrace)
	for line > 0 && (src[line-1] == ' ' || src[line-1] == '\t') {
		line--
	}
	sep := ""
	if line > 0 {
		if before := src[line-1]; !isNewline(before) && !strings.ContainsRune("{[,", rune(before)) {
			sep = ",\n" // the closing brace shares the line of the last element
		}
	}

	return splice{start: line, end: line, text: sep + a.text.String()}
}

// removeField drops the field with its whole line, a trailing comma
// included. A field that shares its line with other text loses only its own
// bytes, because taking the line would take that text too.
func (r *refresher) removeField(f *ast.Field) {
	start := r.lineStart(offset(f.Label.Pos()))
	end := r.lineEnd(offset(f.End()))
	if start < 0 || end < 0 {
		start, end = offset(f.Pos()), offset(f.End())
		for end < len(r.src) && (r.src[end] == ' ' || r.src[end] == '\t') {
			end++
		}
		if end < len(r.src) && r.src[end] == ',' {
			end++ // the comma that separated the field from what follows
		}
	}
	r.splices = append(r.splices, splice{start: start, end: end})
}

// refreshSites records the location and facts.call refresh of every entry
// extraction reports, plus the entries appended for extracted sites that
// have none. The skip rule is the one factsCUE uses: a site without a family
// is advisory and is never written.
func (r *refresher) refreshSites(sitesStruct *ast.StructLit, sites []*extract.Site) {
	entries := map[string]*ast.StructLit{}
	for _, decl := range sitesStruct.Elts {
		field, ok := decl.(*ast.Field)
		if !ok {
			continue
		}
		body, ok := field.Value.(*ast.StructLit)
		if !ok {
			continue // a reference or a non-struct value: a declaration
		}
		if name, _, err := ast.LabelName(field.Label); err == nil {
			entries[name] = body
		}
	}

	var appended strings.Builder
	seen := map[string]bool{}
	for _, s := range sites {
		if s.Family() == "" || seen[s.ID] {
			continue // weak-tier token with no family hint; advisory only
		}
		seen[s.ID] = true
		entry, ok := entries[s.ID]
		if !ok {
			writeSiteEntry(&appended, s)

			continue
		}
		r.refreshEntry(entry, s)
	}
	if appended.Len() > 0 {
		r.insertInto(sitesStruct.Rbrace, appended.String())
	}
}

// refreshEntry records the splices for one existing site entry: the location
// value becomes the freshly rendered list and facts.call the fresh calls.
// Everything else the entry declares is not touched. A missing location or
// facts.call is appended to its struct, in the indentation that struct
// already uses.
//
// A committed list that already holds the fresh items in the fresh order is
// left alone, in whatever layout it is written: re-rendering an identical
// fact would put layout noise into the diff of every refresh. A list in
// another order is stale presentation, because the extractor's order is the
// canonical one; it is rendered once in the standard form and order and is
// stable from then on.
func (r *refresher) refreshEntry(entry *ast.StructLit, s *extract.Site) {
	indent := r.indentOf(entry, "\t\t")

	location := quotedLines(indent+"\t", s.Locations)
	if field := fieldOf(entry, "location"); field != nil && field.Value != nil {
		if !sameList(field.Value, s.Locations) {
			r.replace(field.Value, location)
		}
	} else {
		r.insertInto(entry.Rbrace, indent+"location: "+location+"\n")
	}

	field := fieldOf(entry, "facts")
	if field == nil {
		// An empty facts block says nothing; it is written only when the
		// extraction has a fact to put in it.
		if len(s.Calls) > 0 || s.Testinfra {
			r.insertInto(entry.Rbrace, factsBlock(indent, s))
		}

		return
	}
	facts, ok := field.Value.(*ast.StructLit)
	if !ok {
		return // not a struct (a reference, say): a declaration, leave it
	}
	call := fieldOf(facts, "call")
	switch {
	case len(s.Calls) == 0:
		if call != nil && !sameList(call.Value, nil) {
			r.removeField(call) // the extractor no longer sees any call here
		}
	case call != nil && call.Value != nil:
		if !sameList(call.Value, s.Calls) {
			r.replace(call.Value, quotedList(s.Calls))
		}
	default:
		body := r.indentOf(facts, indent+"\t")
		r.insertInto(facts.Rbrace, body+"call: "+quotedList(s.Calls)+"\n")
	}
}

// sameList reports whether a committed list literal holds exactly the
// items of fresh, in the order of fresh: the same length, and element i
// equal to fresh[i]. Layout does not count, it is presentation. Anything
// else is another list, be it another order, a reference, a non-string
// element or another length, so the fresh list replaces it in the standard
// form.
func sameList(committed ast.Expr, fresh []string) bool {
	list, ok := committed.(*ast.ListLit)
	if !ok || len(list.Elts) != len(fresh) {
		return false
	}
	for i, elt := range list.Elts {
		lit, ok := elt.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return false
		}
		item, err := cueliteral.Unquote(lit.Value)
		if err != nil || item != fresh[i] {
			return false
		}
	}

	return true
}

// refreshAudit regenerates the provenance values of the audit block the way
// factsCUE stamps them. A value that is not a literal is hand-written and
// stays; a missing sub-field is appended.
func (r *refresher) refreshAudit(audit *ast.StructLit, sites []*extract.Site, date, commit string) {
	indent := r.indentOf(audit, "\t")
	values := []struct{ name, value string }{
		{"commit", fmt.Sprintf("%q", commit)},
		{"date", fmt.Sprintf("%q", date)},
		{"claims", fmt.Sprintf("%d", countLocations(sites))},
		{"method", fmt.Sprintf("%q", auditMethod)},
	}
	for _, v := range values {
		field := fieldOf(audit, v.name)
		if field == nil || field.Value == nil {
			// The names are padded to the width of the longest one, as the
			// scaffold's audit block pads them.
			r.insertInto(audit.Rbrace, fmt.Sprintf("%s%-7s %s\n", indent, v.name+":", v.value))

			continue
		}
		if _, ok := field.Value.(*ast.BasicLit); !ok {
			continue // hand-written expression: a declaration
		}
		r.replace(field.Value, v.value)
	}
}

// removeTopField drops the top-level field name from the file, its lines
// only: the blank lines that separated it from its neighbours stay, so the
// layout of everything else does not move. A missing field is fine, nothing
// is declared twice then.
func (r *refresher) removeTopField(file *ast.File, name string) {
	if field := topField(file, name); field != nil {
		r.removeField(field)
	}
}

// apply returns src with every recorded edit applied, last offset first, so
// the earlier offsets stay valid. Overlapping edits are a bug in this file
// and are reported rather than written.
func (r *refresher) apply() ([]byte, error) {
	splices := slices.Clone(r.splices)
	for _, op := range r.appends {
		splices = append(splices, op.splice(r.src))
	}
	slices.SortStableFunc(splices, func(a, b splice) int { return a.start - b.start })
	for i := 1; i < len(splices); i++ {
		if splices[i].start < splices[i-1].end {
			return nil, fmt.Errorf("%w: overlapping edits at byte %d", ErrFactsUnreadable, splices[i].start)
		}
	}
	out := slices.Clone(r.src)
	for i := len(splices) - 1; i >= 0; i-- {
		s := splices[i]
		out = append(out[:s.start], append([]byte(s.text), out[s.end:]...)...)
	}

	return out, nil
}

// lineStart is the offset of the first byte of the line holding at, or -1
// when the line has anything but layout whitespace in front of at.
func (r *refresher) lineStart(at int) int {
	for start := at; start > 0; start-- {
		switch c := r.src[start-1]; {
		case c == '\n':
			return start
		case c == ' ' || c == '\t' || c == '\r':
		default:
			return -1
		}
	}

	return 0
}

// lineEnd is the offset just past the end of the line holding at, a
// trailing comma included. It is -1 when the line has anything but layout
// whitespace after at, a comment for instance, so that taking the line
// would take that too.
func (r *refresher) lineEnd(at int) int {
	for end := at; end < len(r.src); end++ {
		switch c := r.src[end]; {
		case c == ',' || c == ' ' || c == '\t' || c == '\r':
		case c == '\n':
			return end + 1
		default:
			return -1
		}
	}

	return len(r.src)
}

// indentOf returns the layout whitespace in front of the first element of
// the struct when that is a run of tabs, and fallback otherwise: the text
// added under the struct is indented like what is already there.
func (r *refresher) indentOf(s *ast.StructLit, fallback string) string {
	if len(s.Elts) == 0 {
		return fallback
	}
	from := r.lineStart(offset(s.Elts[0].Pos()))
	if from < 0 {
		return fallback
	}
	line := r.src[from:offset(s.Elts[0].Pos())]
	for _, c := range line {
		if c != '\t' {
			return fallback
		}
	}

	return string(line)
}

// auditBlock renders the audit block the way factsCUE does.
func auditBlock(sites []*extract.Site, date, commit string) string {
	return fmt.Sprintf("audit: {\n\tcommit: %q\n\tdate:   %q\n\tclaims: %d\n\tmethod: %q\n}\n",
		commit, date, countLocations(sites), auditMethod)
}

// factsBlock renders the facts struct of one site the way writeSiteEntry
// does, at the given indentation.
func factsBlock(indent string, s *extract.Site) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%sfacts: {\n", indent)
	if len(s.Calls) > 0 {
		fmt.Fprintf(&b, "%s\tcall: %s\n", indent, quotedList(s.Calls))
	}
	if s.Testinfra {
		fmt.Fprintf(&b, "%s\ttestinfra: true\n", indent)
	}
	fmt.Fprintf(&b, "%s}\n", indent)

	return b.String()
}

// insertAudit writes the audit block of a file that has none: right behind
// the package clause, with one blank line on each side, the way a bare
// scaffold lays it out. The layout whitespace that followed the package
// clause is replaced rather than kept, so the blank lines are one and one
// whatever the file had; a comment in front of the first declaration is not
// whitespace and stays where it is.
func (r *refresher) insertAudit(file *ast.File, sites []*extract.Site, date, commit string) {
	start := offset(afterPackage(file))
	end := start
	for end < len(r.src) && isSpaceOrNewline(r.src[end]) {
		end++
	}
	blank := ""
	if afterPackage(file).IsValid() {
		blank = "\n\n" // the newline of the package line and one blank line
	}
	r.splices = append(r.splices, splice{start: start, end: end, text: blank + auditBlock(sites, date, commit) + "\n"})
}

// afterPackage returns the node after which a missing top-level block is
// inserted: the package clause when the file has one, nothing otherwise.
func afterPackage(file *ast.File) token.Pos {
	var last token.Pos
	for _, decl := range file.Decls {
		pkg, ok := decl.(*ast.Package)
		if !ok {
			break
		}
		last = pkg.End()
	}

	return last
}

// siblingDeclares reports whether a sibling file binds the top-level field
// name to a value. Only a value takes the field away from facts.cue, since
// the sibling is then the one unification keeps and a second copy can only
// conflict. A constraint does not count: schema.cue, a sibling in every
// standard manifest, rules over both fields (enforcement?: "gate" | "audit"
// and scope: #Scope) and must never strip the manifest's own policy and
// scope. See bindsValue for what a value is.
//
// A sibling that does not parse is an error: guessing that it binds nothing
// could leave two conflicting values under unification.
func siblingDeclares(siblings [][]byte, name string) (bool, error) {
	for _, src := range siblings {
		file, err := parseCUE("sibling.cue", src)
		if err != nil {
			return false, fmt.Errorf("%w: %w", errSiblingUnreadable, err)
		}
		for _, decl := range file.Decls {
			if field, ok := decl.(*ast.Field); ok && hasLabel(field, name) && bindsValue(field) {
				return true, nil
			}
		}
	}

	return false, nil
}

// bindsValue reports whether a field binds its name to a concrete value: a
// non-optional field (the required marker "!" keeps it one) whose value is a
// basic literal, a struct literal or a list literal. An optional field, a
// definition or other reference, a disjunction, an interpolation or a call
// is a rule about the value, not the value.
func bindsValue(field *ast.Field) bool {
	if field.Value == nil || field.Constraint == token.OPTION {
		return false
	}
	switch field.Value.(type) {
	case *ast.BasicLit, *ast.StructLit, *ast.ListLit:
		return true
	}

	return false
}

// topField returns the top-level field with the given name, or nil.
func topField(file *ast.File, name string) *ast.Field {
	for _, decl := range file.Decls {
		if field, ok := decl.(*ast.Field); ok && hasLabel(field, name) {
			return field
		}
	}

	return nil
}

// topStruct returns the body of the top-level field name, or nil when the
// field is absent or its value is not a struct literal.
func topStruct(file *ast.File, name string) *ast.StructLit {
	field := topField(file, name)
	if field == nil {
		return nil
	}
	body, _ := field.Value.(*ast.StructLit)

	return body
}

// fieldOf returns the field with the given name in a struct, or nil.
func fieldOf(s *ast.StructLit, name string) *ast.Field {
	for _, decl := range s.Elts {
		if field, ok := decl.(*ast.Field); ok && hasLabel(field, name) {
			return field
		}
	}

	return nil
}

// hasLabel reports whether the field carries the name, quoted or bare.
func hasLabel(field *ast.Field, name string) bool {
	label, _, err := ast.LabelName(field.Label)

	return err == nil && label == name
}

// quotedLines renders a CUE list one item per line, closed at one indent
// level above the items, the way the scaffold writes location lists.
func quotedLines(itemIndent string, items []string) string {
	var b strings.Builder
	b.WriteString("[\n")
	for _, item := range items {
		fmt.Fprintf(&b, "%s%q,\n", itemIndent, item)
	}
	b.WriteString(strings.TrimSuffix(itemIndent, "\t") + "]")

	return b.String()
}

// parseCUE parses one CUE file; an unparsable source is an error.
func parseCUE(name string, src []byte) (*ast.File, error) {
	return parser.ParseFile(name, src)
}

// offset is the byte offset of pos in its file.
func offset(pos token.Pos) int {
	if !pos.IsValid() {
		return 0
	}

	return pos.Position().Offset
}

// isNewline reports whether c ends a line.
func isNewline(c byte) bool { return c == '\n' || c == '\r' }

// isSpaceOrNewline reports whether c is layout whitespace only.
func isSpaceOrNewline(c byte) bool {
	return c == ' ' || c == '\t' || isNewline(c)
}
