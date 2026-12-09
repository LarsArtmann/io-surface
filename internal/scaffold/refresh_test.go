package scaffold

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/parser"

	errorfamily "github.com/larsartmann/go-error-family"

	"github.com/larsartmann/io-surface/internal/extract"
)

// The refresh tests pin the contract of RefreshFacts (issue #5): a refresh
// seeds from the committed facts.cue and keeps every byte it does not have
// to change. Every case is written as CUE text so the table reads as the
// specification of the resulting file.

const (
	refreshDate   = "2026-12-07"
	refreshCommit = "fff000"

	// packageClause opens every facts.cue the scaffold writes.
	packageClause = "package io_surface\n\n"

	// committedAudit is the audit block of a file refreshed long ago. The
	// method value is a literal, so a refresh regenerates it too.
	committedAudit = `audit: {
	commit: "old"
	date:   "2020-01-01"
	claims: 3
	method: "hand"
}`

	committedEnforcement = `enforcement: "gate"`

	// committedScope is a hand-written scope, not the scaffold default.
	committedScope = `scope: {
	in: ["custom in"]
	out: ["custom out"]
}`

	// committedRead is an entry the extractor still reports.
	committedRead = `	"a.Read": {
		location: [
			"a.go:1",
			"a.go:2",
		]
		family: "file-read"
		facts: {
			call: ["os.ReadFile"]
		}
	}
`

	// singleLocRead is committedRead with one location, for sites lists that
	// stay as they are.
	singleLocRead = `	"a.Read": {
		location: [
			"a.go:1",
		]
		family: "file-read"
		facts: {
			call: ["os.ReadFile"]
		}
	}
`
)

// refreshedAudit is committedAudit after a refresh. claims counts the
// distinct locations across every site handed to RefreshFacts, weak-tier
// sites included, because the audit block is stamped exactly as a bare
// scaffold stamps it (countLocations): the number does not depend on which
// of the sites end up with an entry under sites.
func refreshedAudit(claims int) string {
	return fmt.Sprintf(`audit: {
	commit: %q
	date:   %q
	claims: %d
	method: %q
}`, refreshCommit, refreshDate, claims, auditMethod)
}

// sitesFile assembles a facts.cue: package clause, audit block, then the
// committed enforcement and scope when keep is set, then the sites struct.
// A dropped top-level field takes its line only, so the blank lines that
// separated the blocks remain.
func sitesFile(audit, sites string, keep bool) string {
	b := packageClause + audit + "\n\n"
	if keep {
		b += committedEnforcement + "\n\n" + committedScope + "\n\n"
	} else {
		b += "\n\n"
	}
	return b + "sites: {\n" + sites + "}\n"
}

// refreshSite is one extracted site handed to RefreshFacts.
func refreshSite(id, family string, locs, calls []string) *extract.Site {
	return &extract.Site{ID: id, Locations: locs, Calls: calls, Families: []string{family}}
}

// scaffoldEntry renders one entry the way factsCUE writes it.
func scaffoldEntry(s *extract.Site) string {
	var b strings.Builder
	writeSiteEntry(&b, s)
	return b.String()
}

func TestRefreshFacts(t *testing.T) {
	reported := refreshSite("a.Read", "file-read", []string{"a.go:1", "a.go:2"}, []string{"os.ReadFile"})
	moved := refreshSite("a.Read", "file-read", []string{"a.go:9"}, []string{"os.Stat", "os.ReadFile"})
	scopeSibling := []byte("package io_surface\n\nscope: {\n\tin: [\"the sibling wins\"]\n}\n")
	enforcementSibling := []byte("package io_surface\n\nenforcement: \"audit\"\n")

	tests := []struct {
		name     string
		existing string
		sites    []*extract.Site
		siblings [][]byte
		want     string
	}{
		{
			name: "blind site with inline claims survives byte for byte",
			existing: sitesFile(committedAudit, committedRead+`	"z.Declared": {
		extractable: false
		claims: resource: "timer wheel"
	}
`, true),
			sites: []*extract.Site{reported},
			want: sitesFile(refreshedAudit(2), committedRead+`	"z.Declared": {
		extractable: false
		claims: resource: "timer wheel"
	}
`, true),
		},
		{
			name: "comment above a refreshed entry survives",
			existing: sitesFile(committedAudit, `	// a.Read is the only reader; keep it single-purpose.
`+committedRead, true),
			sites: []*extract.Site{moved},
			want: sitesFile(refreshedAudit(1), `	// a.Read is the only reader; keep it single-purpose.
	"a.Read": {
		location: [
			"a.go:9",
		]
		family: "file-read"
		facts: {
			call: ["os.Stat", "os.ReadFile"]
		}
	}
`, true),
		},
		{
			name: "reported entry gets fresh location and calls, other fields stay",
			existing: sitesFile(committedAudit, `	"a.Read": {
		location: [
			"a.go:1",
			"a.go:2",
		]
		family: "file-read"
		extractable: true
		facts: {
			call: ["os.ReadFile"]
			testinfra: true
		}
	}
`, true),
			sites: []*extract.Site{moved},
			want: sitesFile(refreshedAudit(1), `	"a.Read": {
		location: [
			"a.go:9",
		]
		family: "file-read"
		extractable: true
		facts: {
			call: ["os.Stat", "os.ReadFile"]
			testinfra: true
		}
	}
`, true),
		},
		{
			name: "entry without location gains one",
			existing: sitesFile(committedAudit, `	"a.Read": {
		family: "file-read"
	}
`, true),
			sites: []*extract.Site{refreshSite("a.Read", "file-read", []string{"a.go:9"}, nil)},
			want: sitesFile(refreshedAudit(1), `	"a.Read": {
		family: "file-read"
		location: [
			"a.go:9",
		]
	}
`, true),
		},
		{
			name: "entry without facts gains the block, facts without call gains the line",
			existing: sitesFile(committedAudit, `	"a.Nofacts": {
		location: [
			"a.go:1",
		]
		family: "file-read"
	}
	"a.Nocall": {
		location: [
			"b.go:1",
		]
		family: "file-write"
		facts: {
			testinfra: true
		}
	}
`, true),
			sites: []*extract.Site{
				refreshSite("a.Nofacts", "file-read", []string{"a.go:1"}, []string{"os.ReadFile"}),
				refreshSite("a.Nocall", "file-write", []string{"b.go:1"}, []string{"atomicwrite.WriteWithPerm"}),
			},
			want: sitesFile(refreshedAudit(2), `	"a.Nofacts": {
		location: [
			"a.go:1",
		]
		family: "file-read"
		facts: {
			call: ["os.ReadFile"]
		}
	}
	"a.Nocall": {
		location: [
			"b.go:1",
		]
		family: "file-write"
		facts: {
			testinfra: true
			call: ["atomicwrite.WriteWithPerm"]
		}
	}
`, true),
		},
		{
			name: "entry whose calls vanished loses its call line",
			existing: sitesFile(committedAudit, `	"a.Read": {
		location: [
			"a.go:1",
		]
		family: "file-read"
		facts: {
			call: ["os.ReadFile"]
		}
	}
`, true),
			sites: []*extract.Site{refreshSite("a.Read", "file-read", []string{"a.go:1"}, nil)},
			want: sitesFile(refreshedAudit(1), `	"a.Read": {
		location: [
			"a.go:1",
		]
		family: "file-read"
		facts: {
		}
	}
`, true),
		},
		{
			name:     "undeclared site is appended in the scaffold rendering, weak site is not",
			existing: sitesFile(committedAudit, committedRead, true),
			sites: []*extract.Site{
				reported,
				refreshSite("n.New", "ipc-subprocess", []string{"n.go:9"}, []string{"exec.Command"}),
				refreshSite("weak.Token", "", []string{"w.go:1"}, nil),
			},
			want: sitesFile(refreshedAudit(4), committedRead+
				scaffoldEntry(refreshSite("n.New", "ipc-subprocess", []string{"n.go:9"}, []string{"exec.Command"})), true),
		},
		{
			name:     "hand-written scope and enforcement stay without a sibling",
			existing: sitesFile(committedAudit, committedRead, true),
			sites:    []*extract.Site{reported},
			want:     sitesFile(refreshedAudit(2), committedRead, true),
		},
		{
			// schema.cue sits beside every facts.cue and constrains both
			// fields without binding a value. That is no declaration: it
			// must not cost the manifest its own enforcement and scope.
			name:     "a sibling that only constrains scope and enforcement is no declaration: both stay",
			existing: sitesFile(committedAudit, committedRead, true),
			sites:    []*extract.Site{reported},
			siblings: [][]byte{[]byte("package io_surface\n\nenforcement?: \"gate\" | \"audit\"\n\nscope: #Scope\n")},
			want:     sitesFile(refreshedAudit(2), committedRead, true),
		},
		{
			name:     "a sibling's reference-bound scope is no declaration either",
			existing: sitesFile(committedAudit, committedRead, true),
			sites:    []*extract.Site{reported},
			siblings: [][]byte{[]byte("package io_surface\n\nscope: defaultScope\n")},
			want:     sitesFile(refreshedAudit(2), committedRead, true),
		},
		{
			name:     "scope yields to a sibling, enforcement stays",
			existing: sitesFile(committedAudit, committedRead, true),
			sites:    []*extract.Site{reported},
			siblings: [][]byte{scopeSibling},
			want:     packageClause + refreshedAudit(2) + "\n\n" + committedEnforcement + "\n\n\nsites: {\n" + committedRead + "}\n",
		},
		{
			name:     "enforcement yields to a sibling, scope stays",
			existing: sitesFile(committedAudit, committedRead, true),
			sites:    []*extract.Site{reported},
			siblings: [][]byte{enforcementSibling},
			want:     packageClause + refreshedAudit(2) + "\n\n\n" + committedScope + "\n\nsites: {\n" + committedRead + "}\n",
		},
		{
			name:     "scope and enforcement yield to siblings, a sibling without either is fine",
			existing: sitesFile(committedAudit, committedRead, true),
			sites:    []*extract.Site{reported},
			siblings: [][]byte{[]byte("package io_surface\n\nsites: \"a.Read\": claims: resource: \"x\"\n"), scopeSibling, enforcementSibling},
			want:     sitesFile(refreshedAudit(2), committedRead, false),
		},
		{
			name:     "audit carries the new commit, date, location count and method; a missing sub-field is appended",
			existing: sitesFile("audit: {\n\tcommit: \"old\"\n}", committedRead, true),
			sites:    []*extract.Site{moved},
			want: sitesFile(`audit: {
	commit: "fff000"
	date:   "2026-12-07"
	claims: 1
	method: "io-surface extract (AST, stdlib-only)"
}`, `	"a.Read": {
		location: [
			"a.go:9",
		]
		family: "file-read"
		facts: {
			call: ["os.Stat", "os.ReadFile"]
		}
	}
`, true),
		},
		{
			name:     "hand-written audit method expression is a declaration and stays",
			existing: sitesFile("audit: {\n\tcommit: \"old\"\n\tdate:   \"2020-01-01\"\n\tclaims: 3\n\tmethod: \"hand\" + \"written\"\n}", committedRead, true),
			sites:    []*extract.Site{reported},
			want: sitesFile(`audit: {
	commit: "fff000"
	date:   "2026-12-07"
	claims: 2
	method: "hand" + "written"
}`, committedRead, true),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := RefreshFacts([]byte(tc.existing), tc.sites, refreshDate, refreshCommit, tc.siblings)
			if err != nil {
				t.Fatalf("RefreshFacts() error: %v", err)
			}
			if string(got) != tc.want {
				t.Errorf("RefreshFacts() text differs from the specification\n%s", textDiff(tc.want, string(got)))
			}
		})
	}
}

// textDiff describes where two CUE texts diverge: the first differing line
// of each, then both texts.
func textDiff(want, got string) string {
	wl, gl := strings.Split(want, "\n"), strings.Split(got, "\n")
	where := "texts differ in length only"
	for i := 0; i < len(wl) || i < len(gl); i++ {
		var w, g string
		if i < len(wl) {
			w = wl[i]
		}
		if i < len(gl) {
			g = gl[i]
		}
		if w != g {
			where = fmt.Sprintf("first difference at line %d:\n want: %q\n  got: %q", i+1, w, g)
			break
		}
	}
	return where + "\n--- want ---\n" + want + "--- got ---\n" + got
}

// TestRefreshFacts_MissingAuditBlockIsInserted pins that a facts.cue without
// an audit block gets one right after the package clause, with one blank
// line on each side, rendered the way a bare scaffold renders it.
func TestRefreshFacts_MissingAuditBlockIsInserted(t *testing.T) {
	existing := "package io_surface\n\nsites: {\n" + singleLocRead + "}\n"
	want := "package io_surface\n\n" + refreshedAudit(1) + "\n\nsites: {\n" + singleLocRead + "}\n"
	got, err := RefreshFacts([]byte(existing), []*extract.Site{refreshSite("a.Read", "file-read", []string{"a.go:1"}, []string{"os.ReadFile"})}, refreshDate, refreshCommit, nil)
	if err != nil {
		t.Fatalf("RefreshFacts() error: %v", err)
	}
	if string(got) != want {
		t.Errorf("RefreshFacts() text differs from the specification\n%s", textDiff(want, string(got)))
	}
}

// TestRefreshFacts_IdempotentApartFromAuditStamp pins that a second refresh
// over an already fresh file changes nothing, and that a later refresh with
// a new stamp changes the audit block only.
func TestRefreshFacts_IdempotentApartFromAuditStamp(t *testing.T) {
	existing := sitesFile(committedAudit, committedRead, true)
	sites := []*extract.Site{refreshSite("a.Read", "file-read", []string{"a.go:1"}, []string{"os.ReadFile"})}

	fresh, err := RefreshFacts([]byte(existing), sites, refreshDate, refreshCommit, nil)
	if err != nil {
		t.Fatalf("first refresh: %v", err)
	}
	again, err := RefreshFacts(fresh, sites, refreshDate, refreshCommit, nil)
	if err != nil {
		t.Fatalf("second refresh: %v", err)
	}
	if !bytes.Equal(again, fresh) {
		t.Errorf("refreshing an already fresh file changed it\n%s", textDiff(string(fresh), string(again)))
	}

	later, err := RefreshFacts(fresh, sites, "2027-01-01", "111111", nil)
	if err != nil {
		t.Fatalf("later refresh: %v", err)
	}
	if a, b := withoutAuditStamp(fresh), withoutAuditStamp(later); a != b {
		t.Errorf("a new stamp changed more than the audit block\n%s", textDiff(a, b))
	}
	if want := "\tcommit: \"111111\"\n\tdate:   \"2027-01-01\""; !strings.Contains(string(later), want) {
		t.Errorf("later refresh did not stamp the new commit and date:\n%s", later)
	}
}

// auditStampLine matches the four audit fields of a facts.cue; site fields
// sit one indent deeper and never match.
var auditStampLine = regexp.MustCompile(`(?m)^\t(commit|date|claims|method):[^\n]*`)

// withoutAuditStamp blanks the audit values, so two files that differ only
// in their stamp compare equal.
func withoutAuditStamp(src []byte) string {
	return auditStampLine.ReplaceAllString(string(src), "\t$1: -")
}

func TestRefreshFacts_UnreadableFactsIsAnError(t *testing.T) {
	sites := []*extract.Site{refreshSite("a.Read", "file-read", []string{"a.go:1"}, nil)}
	tests := []struct {
		name     string
		existing string
	}{
		{name: "unterminated struct", existing: "package io_surface\n\nsites: {\n"},
		{name: "sites is not a struct", existing: "package io_surface\n\nsites: 3\n"},
		{name: "no sites field", existing: "package io_surface\n\naudit: {}\n"},
		{name: "empty file", existing: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := RefreshFacts([]byte(tc.existing), sites, refreshDate, refreshCommit, nil)
			if !errors.Is(err, ErrFactsUnreadable) {
				t.Fatalf("RefreshFacts() error = %v, want one wrapping ErrFactsUnreadable", err)
			}
			if code := errorfamily.Code(err); code != codeFactsUnreadable {
				t.Errorf("error code = %q, want %q", code, codeFactsUnreadable)
			}
			// No fallback to bare regeneration: nothing is returned, because
			// a bare regeneration would drop every declared-but-blind site.
			if got != nil {
				t.Errorf("RefreshFacts() returned %q alongside the error", got)
			}
		})
	}
}

func TestRefreshFacts_UnreadableSiblingIsAnError(t *testing.T) {
	existing := sitesFile(committedAudit, committedRead, true)
	sites := []*extract.Site{refreshSite("a.Read", "file-read", []string{"a.go:1"}, []string{"os.ReadFile"})}
	_, err := RefreshFacts([]byte(existing), sites, refreshDate, refreshCommit, [][]byte{[]byte("package io_surface\n\nscope: {\n")})
	if !errors.Is(err, errSiblingUnreadable) {
		t.Fatalf("RefreshFacts() error = %v, want one wrapping errSiblingUnreadable", err)
	}
	if code := errorfamily.Code(err); code != codeSiblingUnreadable {
		t.Errorf("error code = %q, want %q", code, codeSiblingUnreadable)
	}
}

// manifestAudit is the stamp a committed facts.cue carries.
type manifestAudit struct {
	commit string
	date   string
	claims int
}

// TestRefreshFacts_OwnManifestRoundTrip feeds the manifest this repository
// commits through RefreshFacts with one location moved, once alone and once
// with the sibling .cue files of its directory. Both results must be the
// input with exactly the audit stamp and the moved location changed. The
// sibling files change nothing: schema.cue only constrains enforcement and
// scope, so the manifest's own enforcement line and scope block stay.
func TestRefreshFacts_OwnManifestRoundTrip(t *testing.T) {
	const dir = "../../docs/architecture/io-surface"
	existing, err := os.ReadFile(filepath.Join(dir, "facts.cue"))
	if err != nil {
		t.Fatal(err)
	}
	sites, stamp := manifestSites(t, existing)
	if len(sites) < 10 {
		t.Fatalf("the committed manifest has only %d sites", len(sites))
	}

	// Move the first location of the first site into refresh.go.
	oldLoc, newLoc := sites[0].Locations[0], "internal/scaffold/refresh.go:1"
	sites[0].Locations[0] = newLoc

	// The stamp: commit and date are replaced; claims is the number of
	// distinct locations of the sites handed over, which a manifest the
	// scaffold wrote already carries.
	want := string(existing)
	want = replaceLine(want, "\tcommit: "+quote(stamp.commit), "\tcommit: "+quote(refreshCommit))
	want = replaceLine(want, "\tdate:   "+quote(stamp.date), "\tdate:   "+quote(refreshDate))
	want = replaceLine(want, "\tclaims: "+fmt.Sprint(stamp.claims), "\tclaims: "+fmt.Sprint(countLocations(sites)))
	want = replaceLine(want, "\t\t\t"+quote(oldLoc)+",", "\t\t\t"+quote(newLoc)+",")

	tests := []struct {
		name     string
		siblings [][]byte
	}{
		{name: "without siblings", siblings: nil},
		{name: "with the sibling files of the manifest directory", siblings: manifestSiblings(t, dir)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := RefreshFacts(existing, sites, refreshDate, refreshCommit, tc.siblings)
			if err != nil {
				t.Fatalf("RefreshFacts() error: %v", err)
			}
			if string(got) != want {
				t.Errorf("the refreshed manifest differs from the input in more than the audit stamp and the moved location\n%s%s", textDiff(want, string(got)), unifiedDiff(t, existing, got))
			}
			// Every top-level declaration of the input is still there.
			for _, decl := range []string{"\nenforcement: ", "\nscope: {\n"} {
				if strings.Contains(want, decl) && !strings.Contains(string(got), decl) {
					t.Errorf("the refresh dropped a top-level declaration of the manifest (%q)\n%s", strings.TrimSpace(decl), unifiedDiff(t, existing, got))
				}
			}
			again, err := RefreshFacts(got, sites, refreshDate, refreshCommit, tc.siblings)
			if err != nil {
				t.Fatalf("second refresh: %v", err)
			}
			if !bytes.Equal(again, got) {
				t.Errorf("the second refresh changed the manifest\n%s", textDiff(string(got), string(again)))
			}
		})
	}
}

// replaceLine swaps the line of src that starts with prefix for replacement
// and fails the test when no line does.
func replaceLine(src, prefix, replacement string) string {
	at := strings.Index(src, prefix+"\n")
	if at < 0 || (at > 0 && src[at-1] != '\n') {
		panic("refresh_test: no line starts with " + prefix)
	}
	return src[:at] + replacement + "\n" + src[at+len(prefix)+1:]
}

// unifiedDiff is the `diff -u` from one facts.cue text to another, for the
// failure messages of the round trip.
func unifiedDiff(t *testing.T, from, to []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "facts.cue")
	if err := os.WriteFile(path, to, 0o644); err != nil {
		t.Fatal(err)
	}
	out, _ := exec.Command("diff", "-u", "--label", "input", "--label", "output", "-", path).CombinedOutput()
	return string(out)
}

// manifestSites reads the sites and the audit stamp of a facts.cue the
// scaffold wrote, the way extraction reports them.
func manifestSites(t *testing.T, src []byte) ([]*extract.Site, manifestAudit) {
	t.Helper()
	file, err := parser.ParseFile("facts.cue", src)
	if err != nil {
		t.Fatalf("parse the committed facts.cue: %v", err)
	}
	var (
		sites []*extract.Site
		stamp manifestAudit
		seen  bool
	)
	for _, decl := range file.Decls {
		field, ok := decl.(*ast.Field)
		if !ok {
			continue
		}
		name, _, _ := ast.LabelName(field.Label)
		body, ok := field.Value.(*ast.StructLit)
		if !ok {
			continue
		}
		switch name {
		case "sites":
			for _, d := range body.Elts {
				entry, ok := d.(*ast.Field)
				if !ok {
					continue
				}
				id, _, _ := ast.LabelName(entry.Label)
				st, ok := entry.Value.(*ast.StructLit)
				if !ok {
					continue
				}
				s := &extract.Site{ID: id, Locations: stringList(t, fieldOf(st, "location"))}
				if facts := fieldOf(st, "facts"); facts != nil {
					if inner, ok := facts.Value.(*ast.StructLit); ok {
						s.Calls = stringList(t, fieldOf(inner, "call"))
					}
				}
				s.Families = []string{literal(t, fieldOf(st, "family"))}
				sites = append(sites, s)
			}
		case "audit":
			seen = true
			stamp.commit = literal(t, fieldOf(body, "commit"))
			stamp.date = literal(t, fieldOf(body, "date"))
			_, _ = fmt.Sscanf(literal(t, fieldOf(body, "claims")), "%d", &stamp.claims)
		}
	}
	if !seen {
		t.Fatal("the committed facts.cue has no audit block")
	}
	return sites, stamp
}

// stringList reads a list-of-strings field, nil when the field is absent.
func stringList(t *testing.T, field *ast.Field) []string {
	t.Helper()
	if field == nil {
		return nil
	}
	list, ok := field.Value.(*ast.ListLit)
	if !ok {
		t.Fatalf("the field is not a list: %T", field.Value)
	}
	var items []string
	for _, el := range list.Elts {
		items = append(items, literal(t, &ast.Field{Value: el.(*ast.BasicLit)}))
	}
	return items
}

// literal returns a string field's value, unquoted; "" when absent.
func literal(t *testing.T, field *ast.Field) string {
	t.Helper()
	if field == nil {
		return ""
	}
	lit, ok := field.Value.(*ast.BasicLit)
	if !ok {
		t.Fatalf("the field is not a literal: %T", field.Value)
	}
	return strings.Trim(lit.Value, `"`)
}

// manifestSiblings reads every .cue file of the manifest directory except
// facts.cue itself.
func manifestSiblings(t *testing.T, dir string) [][]byte {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*.cue"))
	if err != nil {
		t.Fatal(err)
	}
	var siblings [][]byte
	for _, p := range paths {
		if filepath.Base(p) == "facts.cue" {
			continue
		}
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		siblings = append(siblings, data)
	}
	if len(siblings) == 0 {
		t.Fatalf("no sibling .cue files in %s", dir)
	}
	return siblings
}

// quote renders a CUE string literal.
func quote(s string) string { return `"` + s + `"` }
