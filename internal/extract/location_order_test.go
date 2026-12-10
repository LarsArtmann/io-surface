// Site.Locations order: lessLocation is the unit, sortedSites the wiring, the
// permutation loop pins total-and-transitive, Extract the public contract. A
// lexical sort of "<path>:<line>" strings reported :100 before :99 as soon as
// a file passed line 99; before that it merely looked ascending because every
// line of a site had the same digit count.

package extract

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestLessLocation pins the comparison behind Site.Locations: path first
// (byte order), then line number numerically; numeric lines before
// non-numeric suffixes, which sort lexically among themselves. The order is
// total and transitive for every input, not only for extractor output.
func TestLessLocation(t *testing.T) {
	tests := []struct {
		name string
		a, b string
		want bool
	}{
		{"one digit before two digits", "a.go:9", "a.go:10", true},
		{"two digits not before one digit", "a.go:10", "a.go:9", false},
		{"two digits before three digits", "a.go:99", "a.go:100", true},
		{"three digits after two digits", "a.go:100", "a.go:99", false},
		{"same location is not less than itself", "a.go:9", "a.go:9", false},
		{"same three-digit location is not less than itself", "a.go:100", "a.go:100", false},
		{"same non-numeric location is not less than itself", "a.go:", "a.go:", false},
		{"path decides before line", "a.go:3", "b.go:1", true},
		{"path decides before line, reversed", "b.go:1", "a.go:3", false},
		{"directory stays part of the path", "x/a.go:5", "x/b.go:2", true},
		{"directory stays part of the path, three digits vs one", "x/a.go:100", "x/b.go:1", true},
		{"empty suffix is the lexically first non-numeric suffix", "a.go:", "a.go:12a", true},
		{"non-numeric suffix sorts after a numeric line", "a.go:", "a.go:9", false},
		{"non-numeric suffix after a numeric line, value ignored", "a.go:12a", "a.go:9", false},
		{"numeric line sorts before a non-numeric suffix", "a.go:9", "a.go:12a", true},
		{"number that prefixes a non-numeric suffix sorts first", "a.go:12", "a.go:12a", true},
		{"three-digit numeric line before a non-numeric suffix", "a.go:100", "a.go:12a", true},
		{"location without a colon ranks with the non-numeric ones", "a.go", "a.go:1", false},
		{"location without a colon, numeric sibling first", "a.go:1", "a.go", true},
		{"location without a colon before its empty-suffix sibling", "a.go", "a.go:", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := lessLocation(tc.a, tc.b); got != tc.want {
				t.Errorf("lessLocation(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
			}
		})
	}

	// Transitive: no three distinct inputs may run in a circle. Together
	// with the table above this makes the order a strict total order, so a
	// sort's result cannot depend on the order it is fed.
	var all []string
	for _, tc := range tests {
		all = append(all, tc.a, tc.b)
	}
	for _, a := range all {
		for _, b := range all {
			for _, c := range all {
				if a == b || b == c || a == c {
					continue
				}
				if lessLocation(a, b) && lessLocation(b, c) && lessLocation(c, a) {
					t.Errorf("lessLocation cycles: %q < %q < %q < %q", a, b, c, a)
				}
			}
		}
	}
}

// TestSortedSites_LocationsByPathThenLine pins the wiring: whatever order the
// walk appended a site's locations in, sortedSites reports them by path, then
// by line — while Calls and Families keep their plain lexical sort.
func TestSortedSites_LocationsByPathThenLine(t *testing.T) {
	sites := (&extractor{sites: map[string]*Site{
		"x.f": {
			ID:        "x.f",
			Locations: []string{"x/g.go:7", "x/f.go:100", "x/f.go:10", "x/f.go:9"},
			Calls:     []string{"os.WriteFile", "os.ReadFile"},
			Families:  []string{"file-write", "file-read"},
		},
	}}).sortedSites()
	if len(sites) != 1 {
		t.Fatalf("got %d sites, want 1", len(sites))
	}
	if want := []string{"x/f.go:9", "x/f.go:10", "x/f.go:100", "x/g.go:7"}; !slices.Equal(sites[0].Locations, want) {
		t.Errorf("locations = %v, want %v", sites[0].Locations, want)
	}
	if want := []string{"os.ReadFile", "os.WriteFile"}; !slices.Equal(sites[0].Calls, want) {
		t.Errorf("calls = %v, want %v", sites[0].Calls, want)
	}
	if want := []string{"file-read", "file-write"}; !slices.Equal(sites[0].Families, want) {
		t.Errorf("families = %v, want %v", sites[0].Families, want)
	}
}

// TestSortedSites_LocationOrderInputIndependent pins total-and-transitive in
// the only shape that used to break it: one path mixing numeric lines with
// non-numeric suffixes. Every input permutation of the same locations must
// sort to the same list — a sort whose result depends on the walk order is a
// latent nondeterminism in a committed manifest.
func TestSortedSites_LocationOrderInputIndependent(t *testing.T) {
	tests := []struct {
		name      string
		locs      []string
		wantPerms int
		want      []string
	}{
		{
			"numeric lines by value, then non-numeric suffixes",
			[]string{"p:1000", "p:5x", "p:999"},
			6,
			[]string{"p:999", "p:1000", "p:5x"},
		},
		{
			"two numerics, two non-numeric suffixes",
			[]string{"p:100", "p:12a", "p:9", "p:5x"},
			24,
			[]string{"p:9", "p:100", "p:12a", "p:5x"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			perms := permutations(tc.locs)
			if len(perms) != tc.wantPerms {
				t.Fatalf("got %d permutations of %v, want %d — the loop below would pass vacuously", len(perms), tc.locs, tc.wantPerms)
			}
			for i, perm := range perms {
				e := &extractor{sites: map[string]*Site{
					"x.f": {ID: "x.f", Locations: append([]string(nil), perm...)},
				}}
				if got := e.sortedSites()[0].Locations; !slices.Equal(got, tc.want) {
					t.Fatalf("permutation %d %v sorted to %v, want %v", i, perm, got, tc.want)
				}
			}
		})
	}
}

// permutations returns every ordering of locs, len(locs)! of them.
func permutations(locs []string) [][]string {
	if len(locs) <= 1 {
		return [][]string{append([]string(nil), locs...)}
	}
	var out [][]string
	for i, first := range locs {
		rest := append(append([]string(nil), locs[:i]...), locs[i+1:]...)
		for _, p := range permutations(rest) {
			out = append(out, append([]string{first}, p...))
		}
	}

	return out
}

// TestExtract_LocationsByPathThenLine is the defect end to end, through the
// public extraction: a function whose I/O calls sit on lines 3, 12 and 100
// reports exactly that order. The lexical sort reported 100, 12, 3.
func TestExtract_LocationsByPathThenLine(t *testing.T) {
	root := t.TempDir()
	writeGoFile(t, root, "internal/store/store.go", storeSource())
	writeGoFile(t, root, "cmd/app/main.go", appSource())

	sites, err := Extract(root, Options{})
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	tests := []struct {
		id   string
		want []string
	}{
		{
			"internal/store.Load",
			[]string{"internal/store/store.go:3", "internal/store/store.go:12", "internal/store/store.go:100"},
		},
		{"cmd/app.Save", []string{"cmd/app/main.go:9", "cmd/app/main.go:10"}},
	}
	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {
			s := siteByID(t, sites, tc.id)
			if !slices.Equal(s.Locations, tc.want) {
				t.Errorf("locations = %v, want %v", s.Locations, tc.want)
			}
		})
	}
}

// storeSource is internal/store/store.go: Load reads on line 3, stats on line
// 12 and writes on line 100 — one, two and three digits, in source order.
func storeSource() string {
	l := make([]string, 105) // line 104 closes Load; index 0 is unused
	l[1] = `package store`
	l[2] = `import "os"`
	l[3] = `func Load(p string) ([]byte, error) { b, err := os.ReadFile(p)`
	l[4] = `	if err != nil {`
	l[5] = `		return nil, err`
	l[6] = `	}`
	l[12] = `	if _, err := os.Stat(p); err != nil {`
	l[13] = `		return nil, err`
	l[14] = `	}`
	l[100] = `	if err := os.WriteFile(p+".copy", b, 0o644); err != nil {`
	l[101] = `		return nil, err`
	l[102] = `	}`
	l[103] = `	return b, nil`
	l[104] = `}`

	return linesSource(l)
}

// appSource is cmd/app/main.go: Save's calls sit on lines 9 and 10, the
// shortest digit boundary the lexical sort reversed.
func appSource() string {
	l := make([]string, 12) // line 11 closes Save
	l[1] = `package app`
	l[2] = `import "os"`
	l[3] = `func Save(p string) error {`
	l[9] = `	_ = os.MkdirAll(p, 0o755)`
	l[10] = `	return os.WriteFile(p, nil, 0o644)`
	l[11] = `}`

	return linesSource(l)
}

// linesSource joins numbered lines into a file: line n is lines[n], index 0
// is unused and an empty entry is a blank line. It keeps a fixture's call
// lines spelled as line numbers instead of a hundred-line literal nobody can
// count.
func linesSource(lines []string) string {
	return strings.Join(lines[1:], "\n") + "\n"
}

// writeGoFile writes src to the repo-relative path rel under root, creating
// its directories — the temp-tree layout the other extract tests use.
func writeGoFile(t *testing.T, root, rel, src string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}
