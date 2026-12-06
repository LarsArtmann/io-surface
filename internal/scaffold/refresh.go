package scaffold

import (
	"fmt"
	"slices"
	"strings"

	"cuelang.org/go/cue/ast"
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
//     facts.call list of its entry under sites replaced by fresh ones; every
//     other field of that entry stays as declared;
//   - an extracted site with a family and no entry yet is appended to the
//     sites struct, rendered exactly as a bare scaffold renders it;
//   - an entry extraction no longer reports is left untouched: it is a
//     declaration, not a fact;
//   - the audit block's commit, date, claims and method are regenerated.
//
// siblings are the other .cue files of the same CUE package. When any of
// them declares a top-level scope or enforcement field, that field is
// removed from the result, because the sibling wins under unification and a
// second copy can only conflict. Otherwise the existing one, default or
// hand-written, stays byte-for-byte.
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
		// A blank line keeps the block apart from the package clause.
		r.insert(offset(afterPackage(file)), "\n"+auditBlock(sites, date, commit))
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

// refresher collects the byte splices of one facts.cue refresh. Offsets
// refer to src, the original text; the splices are applied back to front.
type refresher struct {
	src     []byte
	splices []splice
}

// splice replaces src[start:end] with text. A zero-length range inserts.
type splice struct {
	start, end int
	text       string
}

// replace swaps the bytes of node for text.
func (r *refresher) replace(n ast.Node, text string) {
	r.splices = append(r.splices, splice{start: offset(n.Pos()), end: offset(n.End()), text: text})
}

// insert adds text at byte position at.
func (r *refresher) insert(at int, text string) {
	r.splices = append(r.splices, splice{start: at, end: at, text: text})
}

// insertInto adds text as the last element of the struct closing at rbrace.
// The text must end with a newline. When the closing brace sits on the line
// of the last element, a comma and a newline separate the two, because CUE
// needs one between two elements on one line; the whitespace that sat in
// front of the brace is kept after the text.
func (r *refresher) insertInto(rbrace token.Pos, text string) {
	at := offset(rbrace)
	last := at
	for last > 0 && isSpaceOrNewline(r.src[last-1]) {
		last--
	}
	sep := ""
	if last > 0 && !isNewline(r.src[last-1]) && !strings.ContainsRune("{[,", rune(r.src[last-1])) {
		sep = ",\n"
	}
	r.insert(last, sep+text+string(r.src[last:at]))
}

// removeField drops the field from the start of its line to the end of that
// line, so the result keeps no blank fragment of it.
func (r *refresher) removeField(f *ast.Field) {
	start := r.lineStart(offset(f.Pos()))
	end := r.lineEnd(offset(f.End()))
	if start < 0 || end < 0 {
		r.replace(f, "") // not on its own line: take out just the field

		return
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
			continue // an alias, a reference or a non-struct value: a declaration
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
// facts field is appended to its struct, in the indentation that struct
// already uses.
func (r *refresher) refreshEntry(entry *ast.StructLit, s *extract.Site) {
	indent := r.indentOf(entry, "\t\t")

	location := indent + "location: " + quotedLines(indent+"\t", s.Locations) + "\n"
	if field := fieldOf(entry, "location"); field != nil && field.Value != nil {
		r.replace(field.Value, quotedLines(indent+"\t", s.Locations))
	} else {
		r.insertInto(entry.Rbrace, location)
	}

	field := fieldOf(entry, "facts")
	if field == nil {
		r.insertInto(entry.Rbrace, factsBlock(indent, s))

		return
	}
	facts, ok := field.Value.(*ast.StructLit)
	if !ok {
		return // not a struct (a reference, say): a declaration, leave it
	}
	call := fieldOf(facts, "call")
	switch {
	case len(s.Calls) == 0:
		if call != nil {
			r.removeField(call) // the extractor no longer sees any call here
		}
	case call != nil && call.Value != nil:
		r.replace(call.Value, quotedList(s.Calls))
	default:
		body := r.indentOf(facts, indent+"\t")
		r.insertInto(facts.Rbrace, body+"call: "+quotedList(s.Calls)+"\n")
	}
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
			r.insertInto(audit.Rbrace, indent+v.name+": "+v.value+"\n")

			continue
		}
		if _, ok := field.Value.(*ast.BasicLit); !ok {
			continue // hand-written expression: a declaration
		}
		r.replace(field.Value, v.value)
	}
}

// removeTopField drops the top-level field name from the file. A missing
// field is fine: nothing is declared twice then.
func (r *refresher) removeTopField(file *ast.File, name string) {
	if field := topField(file, name); field != nil {
		r.removeField(field)
	}
}

// apply returns src with every recorded splice applied, last offset first
// so the earlier offsets stay valid. Overlapping splices are a bug in this
// file and are reported rather than written.
func (r *refresher) apply() ([]byte, error) {
	splices := slices.Clone(r.splices)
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
// when the line has non-whitespace in front of at.
func (r *refresher) lineStart(at int) int {
	for start := at; start > 0 && r.src[start-1] != '\n'; start-- {
		if c := r.src[start-1]; c != ' ' && c != '\t' && c != '\r' {
			return -1
		}
	}

	return at
}

// lineEnd is the offset just past the end of the line holding at, a
// trailing comma included. It is -1 when the line has more than whitespace
// or a comma after at.
func (r *refresher) lineEnd(at int) int {
	for end := at; end < len(r.src); end++ {
		switch r.src[end] {
		case ',', ' ', '\t':
		case '\r':
		case '\n':
			return end + 1
		default:
			return -1
		}
	}

	return len(r.src)
}

// indentOf returns the whitespace in front of the first element of the
// struct, as tabs, and fallback when that is not a plain tab indent.
func (r *refresher) indentOf(s *ast.StructLit, fallback string) string {
	if len(s.Elts) == 0 {
		return fallback
	}
	at := r.lineStart(offset(s.Elts[0].Pos()))
	if at < 0 {
		return fallback
	}
	line := r.src[at:]
	if i := slices.Index(line, '\n'); i >= 0 {
		line = line[:i]
	}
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

// siblingDeclares reports whether any sibling file has a top-level field
// named name. A sibling that does not parse is an error: assuming it has no
// such field could leave two conflicting copies under unification.
func siblingDeclares(siblings [][]byte, name string) (bool, error) {
	for _, src := range siblings {
		file, err := parseCUE("sibling.cue", src)
		if err != nil {
			return false, fmt.Errorf("%w: %w", errSiblingUnreadable, err)
		}
		if topField(file, name) != nil {
			return true, nil
		}
	}

	return false, nil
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
