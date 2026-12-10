package main

// The plural contract for the user-facing summary lines: the table test for
// the plural helper, plus one real runApp run per changed line pinning the
// singular AND the plural wording. runApp swaps the process-global stdout
// sink, so none of these tests may call t.Parallel().

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/larsartmann/io-surface/internal/scaffold"
)

// writeFileAt drops one fixture file under root, creating its directories —
// the smallest tree that drives a summary line through runApp.
func writeFileAt(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestPlural(t *testing.T) {
	cases := []struct {
		n    int
		one  string
		many string
		want string
	}{
		{0, "site", "sites", "0 sites"},
		{1, "site", "sites", "1 site"},
		{2, "site", "sites", "2 sites"},
		{12, "site", "sites", "12 sites"},
		{0, "family", "families", "0 families"},
		{1, "family", "families", "1 family"},
		{2, "family", "families", "2 families"},
		{12, "family", "families", "12 families"},
		{0, "info", "infos", "0 infos"},
		{1, "info", "infos", "1 info"},
		{2, "info", "infos", "2 infos"},
		{12, "info", "infos", "12 infos"},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%d %s/%s", tc.n, tc.one, tc.many), func(t *testing.T) {
			if got := plural(tc.n, tc.one, tc.many); got != tc.want {
				t.Errorf("plural(%d, %q, %q) = %q, want %q", tc.n, tc.one, tc.many, got, tc.want)
			}
		})
	}
}

// readSite, writeSite and droppedRemove are one-call fixture files: an
// os.ReadFile resolves to a file-read site, an os.WriteFile to a file-write
// site (two families when both are present), and a discarded os.Remove is
// the smallest err-dropped finding.
const (
	readSite      = "package pack\n\nimport \"os\"\n\nfunc Read(p string) ([]byte, error) {\n\treturn os.ReadFile(p)\n}\n"
	writeSite     = "package writer\n\nimport \"os\"\n\nfunc Write(p string) error {\n\treturn os.WriteFile(p, nil, 0o644)\n}\n"
	lateSite      = "package late\n\nimport \"os\"\n\nfunc Late() ([]byte, error) {\n\treturn os.ReadFile(\"late.bin\")\n}\n"
	droppedRemove = "package app\n\nimport \"os\"\n\nfunc Clean(p string) {\n\tos.Remove(p)\n}\n"
)

// TestSummary_InitLine pins init's count line in both forms. The count is
// what the extractor saw (not what the manifest declares after a
// manifest-first refresh), hence "extracted".
func TestSummary_InitLine(t *testing.T) {
	t.Run("singular", func(t *testing.T) {
		root := t.TempDir()
		writeFileAt(t, root, "internal/pack/reader.go", readSite)
		out, err := runApp(t, "init", "--root", root)
		if err != nil {
			t.Fatalf("init: %v\n%s", err, out)
		}
		want := "io-surface: wrote " + filepath.Join(root, scaffold.Dir) + " (1 extracted site in 1 family)\n"
		if !strings.Contains(out, want) {
			t.Errorf("init summary lost the singular line:\nwant: %s\ngot:  %s", want, out)
		}
	})

	t.Run("plural", func(t *testing.T) {
		root := t.TempDir()
		writeFileAt(t, root, "internal/pack/reader.go", readSite)
		writeFileAt(t, root, "cmd/writer/writer.go", writeSite)
		out, err := runApp(t, "init", "--root", root)
		if err != nil {
			t.Fatalf("init: %v\n%s", err, out)
		}
		want := "io-surface: wrote " + filepath.Join(root, scaffold.Dir) + " (2 extracted sites in 2 families)\n"
		if !strings.Contains(out, want) {
			t.Errorf("init summary lost the plural line:\nwant: %s\ngot:  %s", want, out)
		}
	})
}

// TestSummary_CheckLine pins the gate summary's error/warning/info words:
// one undeclared site is the smallest error, two are the plural.
func TestSummary_CheckLine(t *testing.T) {
	t.Run("singular", func(t *testing.T) {
		root := t.TempDir()
		scaffoldFixture(t, root)
		writeFileAt(t, root, "cmd/late/late.go", lateSite)
		out, err := runApp(t, "check", "--root", root)
		if !errors.Is(err, errFindings) {
			t.Fatalf("check: %v (an undeclared site must fail the gate)\n%s", err, out)
		}
		if !strings.Contains(out, "— 1 error, 0 warnings, 0 infos\n") {
			t.Errorf("check summary lost the singular line:\n%s", out)
		}
	})

	t.Run("plural", func(t *testing.T) {
		root := t.TempDir()
		scaffoldFixture(t, root)
		writeFileAt(t, root, "cmd/late/late.go", lateSite)
		writeFileAt(t, root, "cmd/late2/later.go", "package late2\n\nimport \"os\"\n\nfunc Later() ([]byte, error) {\n\treturn os.ReadFile(\"later.bin\")\n}\n")
		out, err := runApp(t, "check", "--root", root)
		if !errors.Is(err, errFindings) {
			t.Fatalf("check: %v (undeclared sites must fail the gate)\n%s", err, out)
		}
		if !strings.Contains(out, "— 2 errors, 0 warnings, 0 infos\n") {
			t.Errorf("check summary lost the plural line:\n%s", out)
		}
	})
}

// TestSummary_LintLine pins the lint face's text summary in both forms; the
// tier words "resolved"/"token" are vocabulary and stay fixed.
func TestSummary_LintLine(t *testing.T) {
	t.Run("singular", func(t *testing.T) {
		root := t.TempDir()
		writeFileAt(t, root, "cmd/app/main.go", droppedRemove)
		out, err := runApp(t, "lint", "--root", root)
		if err != nil {
			t.Fatalf("lint: %v\n%s", err, out)
		}
		want := "io-surface lint: 1 site (1 resolved, 0 token) — 0 errors, 0 warnings, 1 info (report only; pass --enforce to fail on errors)\n"
		if !strings.Contains(out, want) {
			t.Errorf("lint summary lost the singular line:\nwant: %s\ngot:  %s", want, out)
		}
	})

	t.Run("plural", func(t *testing.T) {
		root := t.TempDir()
		writeFileAt(t, root, "cmd/app/main.go", droppedRemove+"func Clean2(p string) {\n\tos.Remove(p)\n}\n")
		out, err := runApp(t, "lint", "--root", root)
		if err != nil {
			t.Fatalf("lint: %v\n%s", err, out)
		}
		want := "io-surface lint: 2 sites (2 resolved, 0 token) — 0 errors, 0 warnings, 2 infos (report only; pass --enforce to fail on errors)\n"
		if !strings.Contains(out, want) {
			t.Errorf("lint summary lost the plural line:\nwant: %s\ngot:  %s", want, out)
		}
	})
}

// TestSummary_LintGitHubLine pins the same summary inside the ::notice
// workflow annotation — CI logs consume that line too.
func TestSummary_LintGitHubLine(t *testing.T) {
	t.Run("singular", func(t *testing.T) {
		root := t.TempDir()
		writeFileAt(t, root, "cmd/app/main.go", droppedRemove)
		out, err := runApp(t, "lint", "--root", root, "--format", "github")
		if err != nil {
			t.Fatalf("lint --format github: %v\n%s", err, out)
		}
		want := "::notice title=io-surface lint::1 site (1 resolved, 0 token) — 0 errors, 0 warnings, 1 info (report only; pass --enforce to fail on errors)\n"
		if !strings.Contains(out, want) {
			t.Errorf("lint ::notice lost the singular line:\nwant: %s\ngot:  %s", want, out)
		}
	})

	t.Run("plural", func(t *testing.T) {
		root := t.TempDir()
		writeFileAt(t, root, "cmd/app/main.go", droppedRemove+"func Clean2(p string) {\n\tos.Remove(p)\n}\n")
		out, err := runApp(t, "lint", "--root", root, "--format", "github")
		if err != nil {
			t.Fatalf("lint --format github: %v\n%s", err, out)
		}
		want := "::notice title=io-surface lint::2 sites (2 resolved, 0 token) — 0 errors, 0 warnings, 2 infos (report only; pass --enforce to fail on errors)\n"
		if !strings.Contains(out, want) {
			t.Errorf("lint ::notice lost the plural line:\nwant: %s\ngot:  %s", want, out)
		}
	})
}
