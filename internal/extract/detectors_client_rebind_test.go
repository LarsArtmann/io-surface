package extract

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestDetectClientNoTimeout_Rebind pins the two precision rules of the
// client-no-timeout flow tier that TestDetectClientNoTimeout_Flow cannot
// show — each needs a SECOND client behind the same variable name, or a var
// declaration, to become observable:
//
//   - the origin is the lower bound. Only what follows the origin can bound
//     or use that client: a .Timeout assignment positioned before the origin
//     set the Timeout of the value the variable held earlier and must not
//     silence it (row 21), and a request call positioned before the origin is
//     not its first use, so a Timeout assigned after the origin still bounds
//     the client (row 24). A bare client handed out after an earlier request
//     on the same name still fires (row 23).
//   - `var client = …` binds the variable exactly like `client := …`
//     (rows 25 and 26).
//
// Rows are numbered from 21 to extend the flow test's table; row 22 (the
// Timeout set between origin and request stays silent) and the positive
// control are the unchanged shapes. Harness as there: every case is a
// complete Go package under one temp root, ONE extractor run covers them all,
// each case pins the COMPLETE list of the rule's findings in its package, and
// the control stops the test before a no-finding case could pass vacuously.
func TestDetectClientNoTimeout_Rebind(t *testing.T) {
	tests := []clientFlowCase{
		{
			shape: "client := oauth2.NewClient(ctx, src) + client.Get(u) yields one finding at the call (the detector ran)",
			fn:    "ctorThenRequest",
			want:  []clientMark{{call: ctorCall, at: "client := oauth2.NewClient(ctx, src)"}},
			src: `package control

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
			row:   21,
			shape: "client := &http.Client{Timeout: t} + client.Timeout = t + client = &http.Client{} + client.Get(u) — exactly one finding, at the re-bound literal: the Timeout set before the origin bounded the earlier client, not this one",
			fn:    "timeoutBeforeReboundLiteral",
			want:  []clientMark{{call: literalCall, at: "client = &http.Client{}"}},
			src: `package row21

import (
	"net/http"
	"time"
)

func timeoutBeforeReboundLiteral(t time.Duration, u string) {
	client := &http.Client{Timeout: t}
	client.Timeout = t
	client = &http.Client{}
	client.Get(u)
}
`,
		},
		{
			row:   22,
			shape: "client := oauth2.NewClient(ctx, src) + client.Timeout = t + client.Get(u) — no finding (the control: a Timeout set between the origin and the request still silences)",
			fn:    "ctorTimeoutBeforeRequest",
			src: `package row22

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
			row:   23,
			shape: "client.Get(u) + client = oauth2.NewClient(ctx, src) + return client — one finding at the call: the earlier request ran on the client the variable held before, so this one is handed out bare",
			fn:    "requestBeforeReboundCtor",
			want:  []clientMark{{call: ctorCall, at: "client = oauth2.NewClient(ctx, src)"}},
			src: `package row23

import (
	"context"
	"net/http"
	"time"

	"golang.org/x/oauth2"
)

func requestBeforeReboundCtor(ctx context.Context, src oauth2.TokenSource, u string) *http.Client {
	client := &http.Client{Timeout: time.Second}
	client.Get(u)
	client = oauth2.NewClient(ctx, src)

	return client
}
`,
		},
		{
			row:   24,
			shape: "client.Get(u) + client = oauth2.NewClient(ctx, src) + client.Timeout = time.Second + return client — no finding: the request before the origin is not this client's first use, and the Timeout after the origin bounds it before it leaves",
			fn:    "requestBeforeReboundCtorBoundedAfter",
			src: `package row24

import (
	"context"
	"net/http"
	"time"

	"golang.org/x/oauth2"
)

func requestBeforeReboundCtorBoundedAfter(ctx context.Context, src oauth2.TokenSource, u string) *http.Client {
	client := &http.Client{Timeout: time.Second}
	client.Get(u)
	client = oauth2.NewClient(ctx, src)
	client.Timeout = time.Second

	return client
}
`,
		},
		{
			row:   25,
			shape: "var client = &http.Client{} + client.Timeout = t + client.Get(u) — no finding (a var declaration binds the variable like := does)",
			fn:    "varLiteralTimeoutBeforeRequest",
			src: `package row25

import (
	"net/http"
	"time"
)

func varLiteralTimeoutBeforeRequest(u string, t time.Duration) {
	var client = &http.Client{}
	client.Timeout = t
	client.Get(u)
}
`,
		},
		{
			row:   26,
			shape: "var client = &http.Client{} + client.Get(u) — one finding, at the literal",
			fn:    "varLiteralThenRequest",
			want:  []clientMark{{call: literalCall, at: "var client = &http.Client{}"}},
			src: `package row26

import "net/http"

func varLiteralThenRequest(u string) {
	var client = &http.Client{}
	client.Get(u)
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
		t.Fatalf("positive control produced no %q finding — the detector did not run on this tree, so every no-finding row would pass vacuously", RuleClientNoTimeout)
	}

	for _, tc := range tests {
		want := make([]clientFinding, 0, len(tc.want))
		for _, m := range tc.want {
			want = append(want, clientFinding{call: m.call, function: tc.fn, line: sourceLineOf(t, tc.src, m.at)})
		}
		slices.SortFunc(want, compareClientFindings)

		gotFindings := clientFindingsOf(t, observationsUnder(got, "internal/"+tc.dir()+"."), tc)
		if !sameClientFindings(want, gotFindings) {
			t.Errorf("%s:\n\trule: %q\n\tsite: internal/%s.%s (the whole package is pinned)\n\twant:%s\n\tgot:%s",
				tc.label(), RuleClientNoTimeout, tc.dir(), tc.fn, formatClientFindings(want), formatClientFindings(gotFindings))
		}
	}
}
