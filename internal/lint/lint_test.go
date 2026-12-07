package lint

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/larsartmann/io-surface/internal/check"
	"github.com/larsartmann/io-surface/internal/extract"
)

// TestRun_FixtureReport pins the package-level contract: the bug fixture
// produces exactly the err-dropped findings, the report is Enforcement "lint",
// and severity conversion maps the registry strings to check.Severity.
func TestRun_FixtureReport(t *testing.T) {
	rep, err := Run("../../testdata/detectors", Options{})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if rep.Enforcement != "lint" {
		t.Errorf("enforcement = %q, want lint", rep.Enforcement)
	}
	if rep.Stats.Infos != 41 || rep.Stats.Errors != 0 || rep.Stats.Warnings != 0 {
		t.Errorf("stats = %+v, want 41 infos", rep.Stats)
	}
	if rep.Stats.Extracted != 56 || rep.Stats.Resolved != 54 {
		t.Errorf("stats = %+v, want 56 extracted / 54 resolved", rep.Stats)
	}
	if len(rep.Findings) != 41 {
		t.Fatalf("findings = %d, want 41", len(rep.Findings))
	}
	allowed := map[string]bool{
		RuleID("err-dropped"):       true,
		RuleID("closer-missing"):    true,
		RuleID("ctx-dropped"):       true,
		RuleID("defer-in-loop"):     true,
		RuleID("io-in-loop"):        true,
		RuleID("client-no-timeout"): true,
		RuleID("stat-then-open"):    true,
		RuleID("write-non-atomic"):  true,
		RuleID("tiny-buffer"):       true,
		RuleID("ignore-invalid"):    true,
	}
	for _, f := range rep.Findings {
		if !allowed[f.Rule] {
			t.Errorf("unexpected rule %q (vocabulary drift)", f.Rule)
		}
		if f.Severity != check.SeverityInfo {
			t.Errorf("severity = %q, want info (D4: rules ship at info)", f.Severity)
		}
		if f.ID == "" || f.Location == "" || f.Message == "" {
			t.Errorf("finding missing ID/location/message: %+v", f)
		}
	}
}

// TestSeverityOf pins the promotion vocabulary mapping. Off-vocabulary
// values (including the empty string) degrade to info — the same default
// the registry ships at.
func TestSeverityOf(t *testing.T) {
	cases := map[extract.Severity]check.Severity{
		extract.SeverityError:     check.SeverityError,
		extract.SeverityWarning:   check.SeverityWarning,
		extract.SeverityInfo:      check.SeverityInfo,
		"":                        check.SeverityInfo,
		extract.Severity("bogus"): check.SeverityInfo,
	}
	for in, want := range cases {
		if got := severityOf(in); got != want {
			t.Errorf("severityOf(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestRun_ClaimSeverityModulation pins the v1.2 escalation (plan T20): a
// finding on a site whose claims declare criticality=critical escalates
// info→warning, and a missing manifest degrades to no modulation.
func TestRun_ClaimSeverityModulation(t *testing.T) {
	dir := t.TempDir()
	manifestFiles := map[string]string{
		"schema.cue": schemaOf(t),
		"facts.cue": `package io_surface

sites: "cmd/app.positiveBlank": {
	location: ["cmd/app/main.go:16"]
	family:   "file-read"
}
`,
		"claims.cue": `package io_surface

sites: "cmd/app.positiveBlank": claims: {
	resource:    "hot config"
	criticality: "critical"
	durability:  "durable"
}
`,
		"baseline.cue": "package io_surface\n\nbaseline: []\n",
		"meta.cue": `package io_surface

audit: {commit: "abc", date: "2026-11-07", claims: 1, method: "test audit"}
scope: {in: [], out: []}
`,
	}
	manifestPath := filepath.Join(dir, "docs", "architecture", "io-surface")
	if err := os.MkdirAll(manifestPath, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	for name, body := range manifestFiles {
		if err := os.WriteFile(filepath.Join(manifestPath, name), []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	rep, err := Run("../../testdata/detectors", Options{Manifest: manifestPath})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	escalated := 0
	for _, f := range rep.Findings {
		if f.ID == "cmd/app.positiveBlank" && f.Rule == RuleID("err-dropped") {
			if f.Severity != check.SeverityWarning {
				t.Fatalf("critical site finding severity = %q, want warning", f.Severity)
			}
			if !strings.Contains(f.Message, "escalated") {
				t.Errorf("escalated finding must say so: %q", f.Message)
			}
			escalated++
		}
	}
	if escalated != 1 {
		t.Fatalf("escalated findings = %d, want 1", escalated)
	}
	if rep.Stats.Warnings != 1 {
		t.Errorf("warnings = %d, want 1", rep.Stats.Warnings)
	}

	// No manifest: the same finding stays info.
	plain, err := Run("../../testdata/detectors", Options{})
	if err != nil {
		t.Fatalf("run without manifest: %v", err)
	}
	for _, f := range plain.Findings {
		if f.ID == "cmd/app.positiveBlank" && f.Rule == RuleID("err-dropped") && f.Severity != check.SeverityInfo {
			t.Fatalf("without a manifest the finding must stay info, got %q", f.Severity)
		}
	}
}

// uncoveredClause is the bracket clause a kept finding carries when a
// `caller` claim is contradicted by the code (HandleEscapes false).
const uncoveredClause = " [claims.ownership=caller does not cover this site: the handle is neither returned nor stored here]"

// TestRun_OwnershipModulation pins the v1.3 Q6 semantics on real detector
// trees. A `caller` claim is corroborated, not trusted: it drops
// closer-missing only when the detector saw the handle escape (returned or
// stored); when the handle never leaves the function the finding is KEPT
// and its message names the uncovered claim, because a claim the code
// contradicts must not silence the detector. A `helper` claim drops only
// when the named helper is really called in the enclosing function, and a
// helper claim that names a call the function never makes KEEPS the
// finding. Unclaimed sites keep the finding (self default).
//
// The escape case needs its own tiny tree: none of the shared fixture's
// closer-missing sites hands the handle off, and the detector already
// suppresses the direct shapes (return f, sink = f), so the stored-into-a-
// slice shape below is the one that still fires with HandleEscapes true.
func TestRun_OwnershipModulation(t *testing.T) {
	fixtureRoot := "../../testdata/detectors"
	fixtureClaims := `package io_surface

sites: {
	"internal/store.leakUsedNotClosed": claims: ownership: "caller"
	"cmd/app.leakBody": claims: {
		ownership: "helper"
		helper:    "io.ReadAll"
	}
	"internal/store.leakNeverUsed": claims: {
		ownership: "helper"
		helper:    "store.drain"
	}
}
`
	fixtureMeta := `package io_surface

audit: {commit: "abc", date: "2026-11-22", claims: 3, method: "test audit"}
scope: {in: [], out: []}
`
	factsOf := func(siteLines string) string {
		return "package io_surface\n\nsites: {\n" + siteLines + "}\n"
	}

	escapeRoot := t.TempDir()
	escapeSrc := `package store

import "os"

var registry []*os.File

// handedOff stores the handle in a package-level registry: the AST sees the
// store, so a caller claim is corroborated.
func handedOff(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	registry = []*os.File{f}

	return nil
}

// keptLocally only reads the handle: nothing is returned or stored, so a
// caller claim here is contradicted by the code.
func keptLocally(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	_ = len(f.Name())

	return nil
}
`
	if err := os.MkdirAll(filepath.Join(escapeRoot, "internal", "store"), 0o755); err != nil {
		t.Fatalf("mkdir source: %v", err)
	}
	if err := os.WriteFile(filepath.Join(escapeRoot, "internal", "store", "closers.go"), []byte(escapeSrc), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	escapeFacts := factsOf(`	"internal/store.handedOff": {
		location: ["internal/store/closers.go:11"]
		family:   "file-read"
	}
	"internal/store.keptLocally": {
		location: ["internal/store/closers.go:22"]
		family:   "file-read"
	}
`)
	fixtureFacts := factsOf(`	"internal/store.leakUsedNotClosed": {
		location: ["internal/store/closers.go:21"]
		family:   "file-read"
	}
	"internal/store.leakNeverUsed": {
		location: ["internal/store/closers.go:11"]
		family:   "file-read"
	}
	"cmd/app.leakBody": {
		location: ["cmd/app/http.go:11"]
		family:   "outbound"
	}
`)
	escapeClaims := `package io_surface

sites: {
	"internal/store.handedOff": claims: ownership: "caller"
	"internal/store.keptLocally": claims: ownership: "caller"
}
`
	escapeMeta := `package io_surface

audit: {commit: "abc", date: "2026-11-22", claims: 2, method: "test audit"}
scope: {in: [], out: []}
`

	tests := []struct {
		name        string
		root        string
		files       map[string]string
		site        string
		wantPresent bool
		wantClause  bool
	}{
		{
			name:  "caller claim, handle stored (HandleEscapes true) drops the finding",
			root:  escapeRoot,
			files: manifestFiles("schema.cue", schemaOf(t), "facts.cue", escapeFacts, "claims.cue", escapeClaims, "baseline.cue", "package io_surface\n\nbaseline: []\n", "meta.cue", escapeMeta),
			site:  "internal/store.handedOff",
		},
		{
			name:        "caller claim, handle never returned or stored (HandleEscapes false) keeps the finding with the clause",
			root:        escapeRoot,
			files:       manifestFiles("schema.cue", schemaOf(t), "facts.cue", escapeFacts, "claims.cue", escapeClaims, "baseline.cue", "package io_surface\n\nbaseline: []\n", "meta.cue", escapeMeta),
			site:        "internal/store.keptLocally",
			wantPresent: true,
			wantClause:  true,
		},
		{
			name:        "caller claim on the shared fixture, handle only read, keeps the finding with the clause",
			root:        fixtureRoot,
			files:       manifestFiles("schema.cue", schemaOf(t), "facts.cue", fixtureFacts, "claims.cue", fixtureClaims, "baseline.cue", "package io_surface\n\nbaseline: []\n", "meta.cue", fixtureMeta),
			site:        "internal/store.leakUsedNotClosed",
			wantPresent: true,
			wantClause:  true,
		},
		{
			name:  "helper claim whose helper is really called (io.ReadAll) drops the finding",
			root:  fixtureRoot,
			files: manifestFiles("schema.cue", schemaOf(t), "facts.cue", fixtureFacts, "claims.cue", fixtureClaims, "baseline.cue", "package io_surface\n\nbaseline: []\n", "meta.cue", fixtureMeta),
			site:  "cmd/app.leakBody",
		},
		{
			name:        "helper claim naming an uncalled helper (store.drain) keeps the finding",
			root:        fixtureRoot,
			files:       manifestFiles("schema.cue", schemaOf(t), "facts.cue", fixtureFacts, "claims.cue", fixtureClaims, "baseline.cue", "package io_surface\n\nbaseline: []\n", "meta.cue", fixtureMeta),
			site:        "internal/store.leakNeverUsed",
			wantPresent: true,
		},
		{
			name:        "unclaimed site keeps the finding (self default)",
			root:        fixtureRoot,
			files:       manifestFiles("schema.cue", schemaOf(t), "facts.cue", fixtureFacts, "claims.cue", fixtureClaims, "baseline.cue", "package io_surface\n\nbaseline: []\n", "meta.cue", fixtureMeta),
			site:        "cmd/app.statusOnlyLeak",
			wantPresent: true,
		},
	}

	// Reports are cached per root so the table shares one run per tree.
	reports := map[string]*check.Report{}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rep, ok := reports[tc.root]
			if !ok {
				dir := filepath.Join(t.TempDir(), "docs", "architecture", "io-surface")
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatalf("mkdir manifest: %v", err)
				}
				for name, body := range tc.files {
					if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
						t.Fatalf("write %s: %v", name, err)
					}
				}
				var err error
				if rep, err = Run(tc.root, Options{Manifest: dir}); err != nil {
					t.Fatalf("run: %v", err)
				}
				reports[tc.root] = rep
			}
			var got *check.Finding
			for i := range rep.Findings {
				f := &rep.Findings[i]
				if f.Rule == RuleID("closer-missing") && f.ID == tc.site {
					got = f
				}
			}
			switch {
			case !tc.wantPresent && got != nil:
				t.Errorf("site %s must drop closer-missing, got %q", tc.site, got.Message)
			case !tc.wantPresent:
				return
			case tc.wantPresent && got == nil:
				t.Fatalf("site %s must keep closer-missing, finding absent", tc.site)
			}
			if has := strings.Contains(got.Message, uncoveredClause); has != tc.wantClause {
				t.Errorf("site %s clause present = %v, want %v (message %q)", tc.site, has, tc.wantClause, got.Message)
			}
		})
	}
}

// manifestFiles builds a manifest directory's file bodies from name/body
// pairs; an odd tail is a bug in the caller, so it panics like a bad key.
func manifestFiles(pairs ...string) map[string]string {
	if len(pairs)%2 != 0 {
		panic("manifestFiles: odd number of arguments")
	}
	out := make(map[string]string, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		out[pairs[i]] = pairs[i+1]
	}

	return out
}

// schemaOf reads the real standard schema (cycle-free, like the manifest
// package's own v1.2 test).
func schemaOf(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../../internal/scaffold/schema.cue")
	if err != nil {
		t.Fatalf("read standard schema: %v", err)
	}

	return string(data)
}
