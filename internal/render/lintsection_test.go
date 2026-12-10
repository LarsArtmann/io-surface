package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/larsartmann/io-surface/internal/check"
)

// lintSectionReport is a hand-built radar report in the order lint.Run
// delivers (check.SortFindings: severity rank, then rule, then ID) — the
// renderer trusts that order, so the golden pins the sorted contract. It
// exercises every cell: three severities, a location-less finding (gate
// rules can lack locations), and a message containing a pipe (must not
// break the GFM table).
func lintSectionReport() *check.Report {
	return &check.Report{
		Enforcement: "lint",
		Stats:       check.Stats{Extracted: 12, Resolved: 7, Token: 5, Errors: 1, Warnings: 1, Infos: 2},
		Findings: []check.Finding{
			{Rule: "io-surface/stale-declaration", Severity: check.SeverityError, ID: "docs/x.Declared", Message: "declared site no longer extracted"},
			{Rule: "io-surface/write-non-atomic", Severity: check.SeverityWarning, ID: "internal/c.Three", Location: "internal/c/c.go:8", Message: "os.WriteFile|truncate risk"},
			{Rule: "io-surface/err-dropped", Severity: check.SeverityInfo, ID: "internal/a.One", Location: "internal/a/a.go:12", Message: "error from Close dropped"},
			{Rule: "io-surface/io-in-loop", Severity: check.SeverityInfo, ID: "internal/b.Two", Location: "internal/b/b.go:30", Message: "per-item Read inside range loop"},
		},
	}
}

func TestLintSection_Golden(t *testing.T) {
	got := LintSection(lintSectionReport())
	golden := filepath.Join("testdata", "lint-section.golden")
	if *update {
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatalf("write golden: %v", err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	if got != string(want) {
		t.Errorf("lint section drifted from golden; re-run `go test ./internal/render -update` only after word-by-word review")
	}
}

func TestLintSection_EmptyReport(t *testing.T) {
	got := LintSection(&check.Report{Enforcement: "lint"})
	if !strings.Contains(got, "## Lint radar (findings)") {
		t.Error("empty report lost the section heading")
	}
	if !strings.Contains(got, "No detector findings.") {
		t.Error("empty report must say so explicitly (absence is indistinguishable from staleness)")
	}
	if strings.Contains(got, "| Severity") {
		t.Errorf("empty report rendered an empty table:\n%s", got)
	}
}

func TestLintSection_DoesNotMutateReport(t *testing.T) {
	rep := lintSectionReport()
	want := len(rep.Findings)
	_ = LintSection(rep)
	if len(rep.Findings) != want {
		t.Errorf("rendering mutated the report: %d findings remain, want %d", len(rep.Findings), want)
	}
}

// TestEsc pins the GFM-table cell escaping directly (the byte golden only
// witnesses it via one fixture message). esc escapes every bare pipe with a
// single backslash and touches nothing else: no whitespace collapsing, no
// code-span awareness, and — the contract the last two cases pin — an
// already-escaped pipe keeps its single backslash (a blanket rewrite used to
// double it into `\\|`, which renders as a literal backslash), while an
// escaped backslash followed by a raw pipe keeps the pair and still gets its
// pipe escaped.
func TestEsc(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain message stays byte-identical", "declared site no longer extracted", "declared site no longer extracted"},
		{"one pipe becomes the escaped form", "os.WriteFile|truncate risk", "os.WriteFile\\|truncate risk"},
		{"every pipe in one message is escaped", "a|b|c", "a\\|b\\|c"},
		{"code-span pipe is escaped like any other (no code-span awareness)", "`a|b`", "`a\\|b`"},
		{"newline and tab pass through untouched (esc only rewrites pipes)", "line one\nline two\tend", "line one\nline two\tend"},
		{"empty message stays empty", "", ""},
		{"backslash before a pipe stays escaped exactly once (was doubled)", "a\\|b", "a\\|b"},
		{"an escaped backslash followed by a raw pipe keeps the pair and escapes the pipe", "\\\\|", "\\\\\\|"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := esc(tc.in); got != tc.want {
				t.Errorf("esc(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
