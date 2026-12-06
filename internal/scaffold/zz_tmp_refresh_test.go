package scaffold

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/parser"

	errorfamily "github.com/larsartmann/go-error-family"

	"github.com/larsartmann/io-surface/internal/extract"
)

func tmpSite(id, family string, locs, calls []string) *extract.Site {
	return &extract.Site{ID: id, Locations: locs, Calls: calls, Families: []string{family}}
}

func TestTmpRefresh(t *testing.T) {
	existing := factsCUE([]*extract.Site{tmpSite("a.B", "file-read", []string{"a.go:1"}, []string{"os.ReadFile"})}, "2020-01-01", "aaa")
	existing = bytes.Replace(existing, []byte("\t\"a.B\": {\n"), []byte("\t\"a.B\": {\n\t\textractable: false\n"), 1)
	existing = bytes.Replace(existing, []byte("}\n\nsites: {"), []byte("}\n\nsites: {\n\t\"z.Declared\": {\n\t\textractable: false\n\t\tclaims: resource: \"x\"\n\t}\n"), 1)
	// missing audit subfield, one-line facts
	sites := []*extract.Site{
		tmpSite("a.B", "file-read", []string{"a.go:2", "a.go:3"}, []string{"os.ReadFile", "os.Stat"}),
		tmpSite("n.New", "ipc-subprocess", []string{"n.go:9"}, nil),
		tmpSite("weak", "", []string{"w.go:1"}, nil),
	}
	out, err := RefreshFacts(existing, sites, "2026-12-06", "fff", [][]byte{[]byte("package io_surface\nscope: in: [\"x\"]\n")})
	if err != nil {
		t.Fatal(err)
	}
	t.Log("\n" + string(out))
	out2, err := RefreshFacts(out, sites, "2026-12-06", "fff", nil)
	if err != nil {
		t.Fatal(err)
	}
	if idempotent := bytes.Equal(out2, out); !idempotent {
		t.Errorf("not idempotent:\n%s", out2)
	}
	// audit-only diff on the second pass
	out3, err := RefreshFacts(out, sites, "2026-12-07", "ggg", nil)
	if err != nil || !bytes.Contains(out3, []byte("date:   \"2026-12-07\"")) || bytes.Contains(out3, []byte("scope: {\n\tin: [\"x\"]")) {
		t.Errorf("audit/date refresh wrong: %v\n%s", err, out3)
	}
	for _, bad := range [][]byte{[]byte("sites: {"), []byte("sites: 3"), nil, []byte("package io_surface")} {
		_, err := RefreshFacts(bad, sites, "d", "c", nil)
		if !errors.Is(err, ErrFactsUnreadable) || errorfamily.Code(err) != "init.facts-unreadable" {
			t.Errorf("bad %q: %v", bad, err)
		}
	}
	if _, err := RefreshFacts(existing, sites, "d", "c", [][]byte{[]byte("scope: {")}); errorfamily.Code(err) != "init.sibling-unreadable" {
		t.Errorf("sibling: %v", err)
	}
}

func TestTmpRoundTripOwnManifest(t *testing.T) {
	existing, err := os.ReadFile("../../docs/architecture/io-surface/facts.cue")
	if err != nil {
		t.Fatal(err)
	}
	f, err := parser.ParseFile("facts.cue", existing)
	if err != nil {
		t.Fatal(err)
	}
	var sites []*extract.Site
	ast.Walk(f, func(n ast.Node) bool {
		field, ok := n.(*ast.Field)
		if !ok {
			return true
		}
		if name, _, _ := ast.LabelName(field.Label); name != "sites" {
			return true
		}
		body := field.Value.(*ast.StructLit)
		for _, d := range body.Elts {
			e := d.(*ast.Field)
			id, _, _ := ast.LabelName(e.Label)
			st := e.Value.(*ast.StructLit)
			s := &extract.Site{ID: id}
			lit := fieldOf(st, "location").Value.(*ast.ListLit)
			for _, el := range lit.Elts {
				s.Locations = append(s.Locations, strings.Trim(el.(*ast.BasicLit).Value, `"`))
			}
			fl := fieldOf(st, "facts")
			if fl != nil {
				if c := fieldOf(fl.Value.(*ast.StructLit), "call"); c != nil {
					for _, el := range c.Value.(*ast.ListLit).Elts {
						s.Calls = append(s.Calls, strings.Trim(el.(*ast.BasicLit).Value, `"`))
					}
				}
			}
			s.Families = []string{"x"}
			sites = append(sites, s)
		}
		return false
	}, nil)
	if len(sites) < 20 {
		t.Fatalf("only %d sites", len(sites))
	}
	out, err := RefreshFacts(existing, sites, "2026-12-05", "b0aba39-dirty", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, existing) {
		_ = os.WriteFile("/tmp/facts_refresh.cue", out, 0o644)
		cmd := exec.Command("diff", "-u", "../../docs/architecture/io-surface/facts.cue", "/tmp/facts_refresh.cue")
		d, _ := cmd.CombinedOutput()
		fmt.Print(string(d)[:min(len(d), 1500)])
		t.Fatal("byte identity failed")
	}
	sib, _ := os.ReadFile("../../docs/architecture/io-surface/claims.cue")
	out2, err := RefreshFacts(existing, sites, "2026-12-05", "b0aba39-dirty", [][]byte{sib, []byte("package io_surface\nenforcement: \"audit\"\n")})
	if err != nil || bytes.Contains(out2, []byte("enforcement:")) || !bytes.Contains(out2, []byte("scope: {")) {
		t.Fatalf("enforcement removal: %v", err)
	}
}
