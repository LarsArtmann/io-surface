package extract

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The two Call texts of a client-no-timeout finding: the literal origin, and
// the table's canonical text for the one tabled bare-client constructor.
const (
	literalCall = "http.Client{}"
	ctorCall    = "oauth2.NewClient"
)

// TestDetectClientNoTimeout_Flow pins the flow tier of client-no-timeout
// (GitHub #2) row by row against the issue's decision table: an http.Client
// created without a Timeout — an http.Client{…} literal, or a call to a
// tabled bare-client constructor — is flagged AT ITS ORIGIN unless the
// variable it is bound to receives a .Timeout assignment before its first
// request call in the same function.
//
// Every row is a complete Go package of its own under one temp root and ONE
// extractor run covers them all. Each case pins the COMPLETE list of the
// rule's findings in its package — Call text, function, and the origin's
// line (looked up in the source through a marker, never typed) — so a row
// that expects silence fails on any stray finding. The positive control
// shares the run: if the detector did not execute, the test stops before a
// single no-finding row could pass vacuously.
func TestDetectClientNoTimeout_Flow(t *testing.T) {
	tests := []clientFlowCase{
		{
			shape: "return &http.Client{} yields one finding at the literal, before and after the flow tier",
			fn:    "bareLiteralReturned",
			want:  []clientMark{{call: literalCall, at: "return &http.Client{}"}},
			src: `package control

import "net/http"

func bareLiteralReturned() *http.Client {
	return &http.Client{}
}
`,
		},
		{
			row:   1,
			shape: "return &http.Client{} — finding at the literal (today's behavior)",
			fn:    "literalReturned",
			want:  []clientMark{{call: literalCall, at: "return &http.Client{}"}},
			src: `package row01

import "net/http"

func literalReturned() *http.Client {
	return &http.Client{}
}
`,
		},
		{
			row:   2,
			shape: "return &http.Client{Timeout: t} — no finding",
			fn:    "literalWithTimeoutReturned",
			src: `package row02

import (
	"net/http"
	"time"
)

func literalWithTimeoutReturned(t time.Duration) *http.Client {
	return &http.Client{Timeout: t}
}
`,
		},
		{
			row:   3,
			shape: "client := &http.Client{} + client.Get(u) — finding at the literal",
			fn:    "literalThenRequest",
			want:  []clientMark{{call: literalCall, at: "client := &http.Client{}"}},
			src: `package row03

import "net/http"

func literalThenRequest(u string) {
	client := &http.Client{}
	client.Get(u)
}
`,
		},
		{
			row:   4,
			shape: "client := &http.Client{} + client.Timeout = t + client.Get(u) — no finding (the Timeout assignment precedes the first request call)",
			fn:    "literalTimeoutBeforeRequest",
			src: `package row04

import (
	"net/http"
	"time"
)

func literalTimeoutBeforeRequest(u string, t time.Duration) {
	client := &http.Client{}
	client.Timeout = t
	client.Get(u)
}
`,
		},
		{
			row:   5,
			shape: "client := &http.Client{} + client.Get(u) + client.Timeout = t — exactly one finding, at the literal (the first request is unbounded)",
			fn:    "literalTimeoutAfterRequest",
			want:  []clientMark{{call: literalCall, at: "client := &http.Client{}"}},
			src: `package row05

import (
	"net/http"
	"time"
)

func literalTimeoutAfterRequest(u string, t time.Duration) {
	client := &http.Client{}
	client.Get(u)
	client.Timeout = t
}
`,
		},
		{
			row:   6,
			shape: "client := oauth2.NewClient(ctx, src) + client.Get(u) — finding at the call (the real miss)",
			fn:    "ctorThenRequest",
			want:  []clientMark{{call: ctorCall, at: "oauth2.NewClient(ctx, src)"}},
			src: `package row06

import (
	"context"

	"golang.org/x/oauth2"
)

func ctorThenRequest(ctx context.Context, src oauth2.TokenSource, u string) {
	client := oauth2.NewClient(ctx, src)
	client.Get(u)
}
`,
		},
		{
			row:   7,
			shape: "client := oauth2.NewClient(ctx, src) + client.Timeout = t + client.Get(u) — no finding",
			fn:    "ctorTimeoutBeforeRequest",
			src: `package row07

import (
	"context"
	"time"

	"golang.org/x/oauth2"
)

func ctorTimeoutBeforeRequest(ctx context.Context, src oauth2.TokenSource, u string, t time.Duration) {
	client := oauth2.NewClient(ctx, src)
	client.Timeout = t
	client.Get(u)
}
`,
		},
		{
			row:   8,
			shape: "client := oauth2.NewClient(ctx, src) + client.Get(u) + client.Timeout = t — finding at the call",
			fn:    "ctorTimeoutAfterRequest",
			want:  []clientMark{{call: ctorCall, at: "oauth2.NewClient(ctx, src)"}},
			src: `package row08

import (
	"context"
	"time"

	"golang.org/x/oauth2"
)

func ctorTimeoutAfterRequest(ctx context.Context, src oauth2.TokenSource, u string, t time.Duration) {
	client := oauth2.NewClient(ctx, src)
	client.Get(u)
	client.Timeout = t
}
`,
		},
		{
			row:   9,
			shape: "return oauth2.NewClient(ctx, src) — finding at the call (a bare client is handed out)",
			fn:    "ctorReturned",
			want:  []clientMark{{call: ctorCall, at: "oauth2.NewClient(ctx, src)"}},
			src: `package row09

import (
	"context"
	"net/http"

	"golang.org/x/oauth2"
)

func ctorReturned(ctx context.Context, src oauth2.TokenSource) *http.Client {
	return oauth2.NewClient(ctx, src)
}
`,
		},
		{
			row:   10,
			shape: "oauth2.NewClient(ctx, src).Get(u) — one finding, at the call (no variable)",
			fn:    "ctorInlineRequest",
			want:  []clientMark{{call: ctorCall, at: "oauth2.NewClient(ctx, src)"}},
			src: `package row10

import (
	"context"

	"golang.org/x/oauth2"
)

func ctorInlineRequest(ctx context.Context, src oauth2.TokenSource, u string) {
	oauth2.NewClient(ctx, src).Get(u)
}
`,
		},
		{
			row:   11,
			shape: "client := newClient() + client.Get(u) — no finding in the caller (own-package constructor: type facts are out of scope); the helper's bare literal is row 1 and still fires",
			fn:    "ownPackageConstructor",
			want:  []clientMark{{call: literalCall, function: "newClient", at: "return &http.Client{}"}},
			src: `package row11

import "net/http"

// newClient is an own-package constructor: without type facts the scanner
// cannot see what it returns, so the call below is not an origin.
func newClient() *http.Client {
	return &http.Client{}
}

func ownPackageConstructor(u string) {
	client := newClient()
	client.Get(u)
}
`,
		},
		{
			row:   12,
			shape: "client := other.NewClient(ctx) + client.Get(u) — no finding (other imports example.com/x: not tabled)",
			fn:    "notTabledConstructor",
			src: `package row12

import (
	"context"

	other "example.com/x"
)

func notTabledConstructor(ctx context.Context, u string) {
	client := other.NewClient(ctx)
	client.Get(u)
}
`,
		},
		{
			row:   13,
			shape: "client := oauth2.Config{…}.Client(ctx) + client.Get(u) — no finding (a method, not a package function), in the inline form and in the two-step form a program compiles with",
			fn:    "configMethodClient",
			src: `package row13

import (
	"context"

	"golang.org/x/oauth2"
)

func configMethodClient(ctx context.Context, clientID, clientSecret, u string) {
	client := oauth2.Config{ClientID: clientID, ClientSecret: clientSecret}.Client(ctx)
	client.Get(u)
}

func configMethodClientTwoStep(ctx context.Context, clientID, clientSecret, u string) {
	cfg := oauth2.Config{ClientID: clientID, ClientSecret: clientSecret}
	client := cfg.Client(ctx)
	client.Get(u)
}
`,
		},
		{
			row:   14,
			shape: "c := oauth2.NewClient(ctx, src) + c.Timeout = t + c2 := &http.Client{} + c2.Get(u) — exactly ONE finding, at the http.Client{} literal of c2",
			fn:    "timeoutThenBareLiteral",
			want:  []clientMark{{call: literalCall, at: "c2 := &http.Client{}"}},
			src: `package row14

import (
	"context"
	"net/http"
	"time"

	"golang.org/x/oauth2"
)

func timeoutThenBareLiteral(ctx context.Context, src oauth2.TokenSource, u string, t time.Duration) {
	c := oauth2.NewClient(ctx, src)
	c.Timeout = t
	c2 := &http.Client{}
	c2.Get(u)
}
`,
		},
		{
			row:   15,
			shape: "client := &http.Client{Transport: http.DefaultTransport} + client.Get(u) — finding at the literal (today's behavior)",
			fn:    "literalWithTransport",
			want:  []clientMark{{call: literalCall, at: "client := &http.Client{Transport: http.DefaultTransport}"}},
			src: `package row15

import "net/http"

func literalWithTransport(u string) {
	client := &http.Client{Transport: http.DefaultTransport}
	client.Get(u)
}
`,
		},
		{
			row:   16,
			shape: "client := &http.Client{Timeout: 0} + client.Get(u) — no finding (a Timeout field is present, as today)",
			fn:    "literalWithZeroTimeout",
			src: `package row16

import "net/http"

func literalWithZeroTimeout(u string) {
	client := &http.Client{Timeout: 0}
	client.Get(u)
}
`,
		},
		{
			row:   17,
			shape: "f(&http.Client{}) — finding at the literal (an argument has no variable)",
			fn:    "literalAsArgument",
			want:  []clientMark{{call: literalCall, at: "f(&http.Client{})"}},
			src: `package row17

import "net/http"

// f takes over the client its caller built.
func f(c *http.Client) {
	c.CloseIdleConnections()
}

func literalAsArgument() {
	f(&http.Client{})
}
`,
		},
		{
			row:   18,
			shape: "x := &http.Client{} + x.Timeout = t — no finding (no request call at all)",
			fn:    "literalTimeoutNoRequest",
			src: `package row18

import (
	"net/http"
	"time"
)

func literalTimeoutNoRequest(t time.Duration) {
	x := &http.Client{}
	x.Timeout = t
}
`,
		},
		{
			row:   19,
			shape: "client := oauth2.NewClient(ctx, src), handed back without a Timeout — finding at the call (same logic as row 9: no request call needed)",
			fn:    "ctorWrapperNoTimeout",
			want:  []clientMark{{call: ctorCall, at: "oauth2.NewClient(ctx, src)"}},
			src: `package row19

import (
	"context"
	"net/http"

	"golang.org/x/oauth2"
)

func ctorWrapperNoTimeout(ctx context.Context, src oauth2.TokenSource) *http.Client {
	client := oauth2.NewClient(ctx, src)

	return client
}
`,
		},
		{
			row:      20,
			shape:    "row 1's function body in a _test.go file — unchanged: nothing without --include-tests, the same finding with it",
			fn:       "literalReturnedInTest",
			testFile: true,
			want:     []clientMark{{call: literalCall, at: "return &http.Client{}"}},
			src: `package row20

import "net/http"

func literalReturnedInTest() *http.Client {
	return &http.Client{}
}
`,
		},
	}

	root := t.TempDir()
	for _, tc := range tests {
		dir := filepath.Join(root, "internal", tc.dir())
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("%s: mkdir source: %v", tc.dir(), err)
		}
		if err := os.WriteFile(filepath.Join(dir, tc.file()), []byte(tc.src), 0o644); err != nil {
			t.Fatalf("%s: write source: %v", tc.dir(), err)
		}
	}

	// One run for every row: the no-finding rows share the control's fate.
	got := observationsBySite(t, root, RuleClientNoTimeout)
	if len(observationsUnder(got, "internal/control.")) == 0 {
		t.Fatalf("positive control produced no %q finding — the detector did not run on this tree (or the rule filter is wrong), so every no-finding row would pass vacuously", RuleClientNoTimeout)
	}

	// Row 20: lint reports test files only with --include-tests, so the same
	// tree is extracted once more with that option.
	withTests := map[string][]Observation{}
	_, obs, err := ExtractWithObservations(root, Options{IncludeTests: true})
	if err != nil {
		t.Fatalf("extract with IncludeTests: %v", err)
	}
	for _, o := range obs {
		if o.Rule == RuleClientNoTimeout {
			withTests[o.SiteID] = append(withTests[o.SiteID], o)
		}
	}

	for _, tc := range tests {
		pkgPrefix := "internal/" + tc.dir() + "."
		caseObs := observationsUnder(got, pkgPrefix)
		note := ""
		if tc.testFile {
			if n := len(caseObs); n != 0 {
				t.Errorf("%s: lint reports test files only with --include-tests — %d %q observation(s) without it: %+v", tc.label(), n, RuleClientNoTimeout, caseObs)
			}
			caseObs = observationsUnder(withTests, pkgPrefix)
			note = " [Options{IncludeTests: true}, i.e. lint --include-tests]"
		}

		// want: every finding of the rule in this package, its line read off
		// the source through the marker.
		want := make([]clientFinding, 0, len(tc.want))
		for _, m := range tc.want {
			function := m.function
			if function == "" {
				function = tc.fn
			}
			want = append(want, clientFinding{call: m.call, function: function, line: sourceLineOf(t, tc.src, m.at)})
		}
		slices.SortFunc(want, compareClientFindings)

		gotFindings := clientFindingsOf(t, caseObs, tc)
		if !sameClientFindings(want, gotFindings) {
			t.Errorf("%s%s:\n\trule: %q\n\tsite: internal/%s.%s (the whole package is pinned)\n\twant:%s\n\tgot:%s",
				tc.label(), note, RuleClientNoTimeout, tc.dir(), tc.fn, formatClientFindings(want), formatClientFindings(gotFindings))
		}
		// A constructor finding's evidence opens with its call text; the rest
		// of the sentence is the implementation's to word.
		for _, f := range gotFindings {
			if f.call == ctorCall && !strings.HasPrefix(f.evidence, ctorCall) {
				t.Errorf("%s: constructor finding at %s:%d — evidence must start with %q, got %q", tc.label(), f.function, f.line, ctorCall, f.evidence)
			}
		}
	}
}

// clientFlowCase is one row of the decision table: a complete Go package
// whose client-no-timeout findings the test pins in full.
type clientFlowCase struct {
	// row is the decision-table row (0 = the positive control). It names the
	// package directory, so every row's findings stay its own.
	row int
	// shape restates the row and its verdict the way the table words them.
	shape string
	// fn is the function that carries the row's shape; its site is
	// internal/<row>.<fn>.
	fn string
	// want lists EVERY client-no-timeout finding of the package. A mark with
	// an empty function names the row's own function; no mark at all means
	// the package must yield zero observations of the rule.
	want []clientMark
	// testFile writes src as a _test.go file instead (row 20).
	testFile bool
	src      string
}

func (c clientFlowCase) dir() string {
	if c.row == 0 {
		return "control"
	}

	return fmt.Sprintf("row%02d", c.row)
}

func (c clientFlowCase) file() string {
	if c.testFile {
		return "client_test.go"
	}

	return "client.go"
}

func (c clientFlowCase) label() string {
	if c.row == 0 {
		return "positive control: " + c.shape
	}

	return fmt.Sprintf("row %d: %s", c.row, c.shape)
}

// clientMark is a wanted finding located by a marker: its line is looked up
// in the case's source at compare time, so no row carries a magic number.
type clientMark struct {
	call     string // the observation's Call text
	function string // empty = the row's own function
	at       string // substring that occurs on exactly one line: the origin's
}

// clientFinding is a finding as compared: Call text, the function it is
// attributed to, and the origin's line.
type clientFinding struct {
	call     string
	function string
	line     int
	// evidence is set on got findings only, so a mismatch prints the message
	// that was emitted; it never takes part in the comparison.
	evidence string
}

// sourceLineOf returns the 1-based line holding the single occurrence of
// marker in src. A missing or ambiguous marker is a broken table, not a
// detector failure.
func sourceLineOf(t *testing.T, src, marker string) int {
	t.Helper()
	if n := strings.Count(src, marker); n != 1 {
		t.Fatalf("marker %q occurs %d times in the case source, want exactly 1", marker, n)
	}

	return 1 + strings.Count(src[:strings.Index(src, marker)], "\n")
}

// observationsUnder returns the observations whose site sits in one package
// (a site ID is <package>.<function>).
func observationsUnder(bySite map[string][]Observation, pkgPrefix string) []Observation {
	var out []Observation
	for site, obs := range bySite {
		if strings.HasPrefix(site, pkgPrefix) {
			out = append(out, obs...)
		}
	}

	return out
}

// clientFindingsOf converts a case's observations into the compared form,
// sorted. The location must be the case's own file: locOf is repo-relative.
func clientFindingsOf(t *testing.T, obs []Observation, tc clientFlowCase) []clientFinding {
	t.Helper()
	pkg := "internal/" + tc.dir()
	locationPrefix := pkg + "/" + tc.file() + ":"
	out := make([]clientFinding, 0, len(obs))
	for _, o := range obs {
		line, err := strconv.Atoi(strings.TrimPrefix(o.Location, locationPrefix))
		if err != nil {
			t.Errorf("%s: %q finding at %q — location is not %q<line>", tc.label(), o.Call, o.Location, locationPrefix)

			continue
		}
		out = append(out, clientFinding{
			call:     o.Call,
			function: strings.TrimPrefix(o.SiteID, pkg+"."),
			line:     line,
			evidence: o.Evidence,
		})
	}
	slices.SortFunc(out, compareClientFindings)

	return out
}

// compareClientFindings orders findings by the three pinned fields, so want
// and got are compared irrespective of emission order.
func compareClientFindings(a, b clientFinding) int {
	return cmp.Or(
		strings.Compare(a.function, b.function),
		cmp.Compare(a.line, b.line),
		strings.Compare(a.call, b.call),
	)
}

func sameClientFindings(a, b []clientFinding) bool {
	return slices.EqualFunc(a, b, func(x, y clientFinding) bool {
		return x.call == y.call && x.function == y.function && x.line == y.line
	})
}

// formatClientFindings prints every finding on its own line, nothing
// elided; " (none)" when there are zero.
func formatClientFindings(fs []clientFinding) string {
	if len(fs) == 0 {
		return " (none)"
	}
	lines := make([]string, 0, len(fs))
	for _, f := range fs {
		line := fmt.Sprintf("{call:%q function:%s line:%d", f.call, f.function, f.line)
		if f.evidence != "" {
			line += fmt.Sprintf(" evidence:%q", f.evidence)
		}
		lines = append(lines, line+"}")
	}

	return "\n\t\t" + strings.Join(lines, "\n\t\t")
}
