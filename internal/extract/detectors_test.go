package extract

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// observationsBySite collects the observations for one rule, keyed by the
// enclosing symbol ID.
func observationsBySite(t *testing.T, root, rule string) map[string][]Observation {
	t.Helper()
	_, obs, err := ExtractWithObservations(root, Options{})
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	out := map[string][]Observation{}
	for _, o := range obs {
		if o.Rule == rule {
			out[o.SiteID] = append(out[o.SiteID], o)
		}
	}

	return out
}

// TestDetectErrDropped_ShapeTable is the positive/negative contract for the
// err-dropped rule (plan T3.6): exactly the bug shapes fire, exactly the
// deliberate/handled shapes stay silent.
func TestDetectErrDropped_ShapeTable(t *testing.T) {
	got := observationsBySite(t, "../../testdata/detectors", RuleErrDropped)

	tests := []struct {
		site      string
		wantCount int
		wantInEv  string
	}{
		{"cmd/app.positiveBare", 1, "os.Remove(path)"},
		{"cmd/app.positiveBlank", 1, "data, _ := os.ReadFile(path)"},
		{"cmd/app.positiveBlankStat", 1, "info, _ := os.Stat(path)"},
	}
	for _, tc := range tests {
		obs := got[tc.site]
		if len(obs) != tc.wantCount {
			t.Errorf("%s: %d observations, want %d (all: %+v)", tc.site, len(obs), tc.wantCount, obs)

			continue
		}
		if !strings.Contains(obs[0].Evidence, tc.wantInEv) {
			t.Errorf("%s: evidence %q, want it to contain %q", tc.site, obs[0].Evidence, tc.wantInEv)
		}
		if obs[0].Call != "os.Remove" && obs[0].Call != "os.ReadFile" && obs[0].Call != "os.Stat" {
			t.Errorf("%s: call = %q", tc.site, obs[0].Call)
		}
		if !strings.HasPrefix(obs[0].Location, "cmd/app/main.go:") {
			t.Errorf("%s: location %q not repo-relative main.go", tc.site, obs[0].Location)
		}
	}

	negatives := []string{
		"cmd/app.negativeDeliberate", // D8: _ = f()
		"cmd/app.negativeAllBlank",   // D8: _, _ = f()
		"cmd/app.negativeHandled",    // err kept
		"cmd/app.negativePropagate",  // return f()
		"cmd/app.negativeNamed",      // data, err := f()
		"cmd/app.negativeDeferred",   // defer cleanup
		"cmd/app.negativeExpression", // consumed by comparison
	}
	for _, site := range negatives {
		if obs := got[site]; len(obs) != 0 {
			t.Errorf("%s: must stay silent, got %+v", site, obs)
		}
	}
}

// TestDetectorRegistry_ParityPinsMetadata pins the two halves of the rule
// contract together: every registered detector has metadata and every
// metadata entry has a detector. A rule that ships without a message builder
// would crash the lint face; metadata without a detector would lie about the
// rule vocabulary.
func TestDetectorRegistry_ParityPinsMetadata(t *testing.T) {
	for _, d := range detectors {
		if _, ok := DetectorRule(d.rule); !ok {
			t.Errorf("detector %q has no detectorRules metadata", d.rule)
		}
	}
	for _, d := range fnDetectors {
		if _, ok := DetectorRule(d.rule); !ok {
			t.Errorf("fnDetector %q has no detectorRules metadata", d.rule)
		}
	}
	for _, r := range DetectorRules() {
		if r.MetadataOnly {
			continue
		}
		found := false
		for _, d := range detectors {
			if d.rule == r.Name {
				found = true

				break
			}
		}
		for _, d := range fnDetectors {
			if d.rule == r.Name {
				found = true

				break
			}
		}
		if !found {
			t.Errorf("detectorRules entry %q has no registered detector", r.Name)
		}
		if r.Severity != "info" {
			t.Logf("rule %s ships at %s (promotion recorded via T17 evidence)", r.Name, r.Severity)
		}
		if r.Message == nil {
			t.Errorf("rule %q has no Message builder", r.Name)
		}
	}
}

// TestErrResults_CoversWatchedFamilies is a smoke table: the calls the fleet
// scan named as dominant (os.ReadFile 821, os.Stat 825, os.WriteFile 405,
// os.MkdirAll 350, http.Get, sql.Open) must all be in the error table.
func TestErrResults_CoversWatchedFamilies(t *testing.T) {
	for _, call := range []string{
		"os.ReadFile", "os.Stat", "os.WriteFile", "os.MkdirAll", "os.Create",
		"io.ReadFull", "http.Get", "sql.Open", "net.Listen", "net.Dial", "filepath.WalkDir",
	} {
		if _, ok := errResults[call]; !ok {
			t.Errorf("errResults missing %q", call)
		}
	}
	if _, ok := errResults["os.TempDir"]; ok {
		t.Errorf("os.TempDir returns no error and must not be in errResults")
	}
	if _, ok := errResults["io.ReadAll"]; ok {
		t.Errorf("io.ReadAll must stay out of errResults (T11 evidence: capped-LimitReader best-effort reads dominate)")
	}
}

// TestExtractWithObservations_TokenSitesNeverObserved pins D3 on the
// detectors tree too: no observation may attach to a token-tier site.
func TestExtractWithObservations_TokenSitesNeverObserved(t *testing.T) {
	sites, obs, err := ExtractWithObservations("../../testdata/extract", Options{})
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	token := map[string]bool{}
	for _, s := range sites {
		if s.Confidence == ConfidenceToken {
			token[s.ID] = true
		}
	}
	for _, o := range obs {
		if token[o.SiteID] {
			t.Errorf("D3 violated: %s/%s on token site %s", o.Rule, o.Location, o.SiteID)
		}
	}
}

// TestDetectCloserMissing_OwnershipTable pins the closer-missing contract:
// never-closed-and-never-handed-off fires (even when the value is used),
// while Close, return, call-argument hand-off, storage, and blank slots stay
// silent.
func TestDetectCloserMissing_OwnershipTable(t *testing.T) {
	got := observationsBySite(t, "../../testdata/detectors", RuleCloserMissing)

	positives := []string{"internal/store.leakNeverUsed", "internal/store.leakUsedNotClosed"}
	for _, site := range positives {
		if len(got[site]) != 1 {
			t.Errorf("%s: %d closer-missing observations, want 1 (all: %+v)", site, len(got[site]), got[site])
		}
	}

	negatives := []string{
		"internal/store.positiveDeferred",
		"internal/store.positivePlainClose",
		"internal/store.negativeReturned",
		"internal/store.negativeHandedOff",
		"internal/store.negativeStored",
		"internal/store.negativeBlank",
		"internal/store.negativeDBOpen",
	}
	for _, site := range negatives {
		if obs := got[site]; len(obs) != 0 {
			t.Errorf("%s: must stay silent, got %+v", site, obs)
		}
	}
}

// TestDetectCloserMissing_HttpBody pins the resp.Body variant: body reads
// alone are the classic leak (io.ReadAll does not close), defer and plain
// Close silence, whole-response return or hand-off transfers ownership.
func TestDetectCloserMissing_HttpBody(t *testing.T) {
	got := observationsBySite(t, "../../testdata/detectors", RuleCloserMissing)

	positives := []string{"cmd/app.leakBody", "cmd/app.statusOnlyLeak"}
	for _, site := range positives {
		if len(got[site]) != 1 {
			t.Errorf("%s: %d observations, want 1 (all: %+v)", site, len(got[site]), got[site])
		}
	}

	negatives := []string{
		"cmd/app.closedBody",
		"cmd/app.plainCloseBody",
		"cmd/app.transferredResp",
		"cmd/app.handedOffResp",
	}
	for _, site := range negatives {
		if obs := got[site]; len(obs) != 0 {
			t.Errorf("%s: must stay silent, got %+v", site, obs)
		}
	}
}

// TestDetectCtxDropped_ScopeGate pins the ctx rule: variant pairs fire only
// when the enclosing function takes a context.Context; no-ctx functions,
// receiver-typed params, and already-context-aware calls stay silent.
func TestDetectCtxDropped_ScopeGate(t *testing.T) {
	got := observationsBySite(t, "../../testdata/detectors", RuleCtxDropped)

	positives := []string{"cmd/app.positiveExec", "cmd/app.positiveDial", "cmd/app.positiveDialTimeout", "cmd/app.positiveGet"}
	for _, site := range positives {
		if len(got[site]) != 1 {
			t.Errorf("%s: %d observations, want 1 (all: %+v)", site, len(got[site]), got[site])
		}
	}
	for _, site := range positives {
		for _, o := range got[site] {
			if !strings.Contains(o.Evidence, "context.Context") {
				t.Errorf("%s: evidence lacks the variant hint: %q", site, o.Evidence)
			}
		}
	}

	negatives := []string{
		"cmd/app.negativeNoCtx",       // no ctx in scope
		"cmd/app.negativeReceiverCtx", // param is not context.Context
		"cmd/app.negativeCtxVariant",  // already uses DialContext
	}
	for _, site := range negatives {
		if obs := got[site]; len(obs) != 0 {
			t.Errorf("%s: must stay silent, got %+v", site, obs)
		}
	}
}

// TestDetectLoopAndTimeoutRules pins the 20%-tier four: defer-in-loop,
// io-in-loop, bare-helper client-no-timeout, and the declaration-shaped
// client-literal + stat-then-open rules.
func TestDetectLoopAndTimeoutRules(t *testing.T) {
	deferInLoop := observationsBySite(t, "../../testdata/detectors", RuleDeferInLoop)
	for _, site := range []string{"cmd/app.deferCloseInLoop", "cmd/app.deferIOInLoop"} {
		if len(deferInLoop[site]) != 1 {
			t.Errorf("%s: %d defer-in-loop observations, want 1", site, len(deferInLoop[site]))
		}
	}
	for _, site := range []string{"cmd/app.deferOutsideLoop", "cmd/app.closeInsideLoopNoDefer"} {
		if obs := deferInLoop[site]; len(obs) != 0 {
			t.Errorf("%s: must stay silent for defer-in-loop, got %+v", site, obs)
		}
	}

	ioInLoop := observationsBySite(t, "../../testdata/detectors", RuleIOInLoop)
	// Same-path refinement (superb T16): a range-bound target opened once
	// per iteration is per-item I/O and stays silent; the same file opened
	// twice in one loop body (fixed target) is the N+1 shape and fires.
	if len(ioInLoop["cmd/app.closeInsideLoopNoDefer"]) != 0 {
		t.Errorf("closeInsideLoopNoDefer: io-in-loop = %d, want 0 (range-bound target, per-item class)", len(ioInLoop["cmd/app.closeInsideLoopNoDefer"]))
	}
	if len(ioInLoop["cmd/app.repeatTargetInLoop"]) != 2 {
		t.Errorf("repeatTargetInLoop: io-in-loop = %d, want 2 (fixed target ReadFile+Stat)", len(ioInLoop["cmd/app.repeatTargetInLoop"]))
	}
	if len(ioInLoop["cmd/app.distinctTargetsInLoop"]) != 0 {
		t.Errorf("distinctTargetsInLoop: io-in-loop = %d, want 0 (range-bound target)", len(ioInLoop["cmd/app.distinctTargetsInLoop"]))
	}
	if obs := ioInLoop["cmd/app.deferOutsideLoop"]; len(obs) != 0 {
		t.Errorf("deferOutsideLoop: io-in-loop must stay silent, got %+v", obs)
	}

	noTimeout := observationsBySite(t, "../../testdata/detectors", RuleClientNoTimeout)
	if len(noTimeout["cmd/app.defaultsInFunc"]) != 1 {
		t.Errorf("defaultsInFunc: %d bare-helper findings, want 1", len(noTimeout["cmd/app.defaultsInFunc"]))
	}
	if obs := noTimeout["cmd/app.clientWithTimeout"]; len(obs) != 0 {
		t.Errorf("clientWithTimeout: literal finding must stay silent, got %+v", obs)
	}

	// The literal rules are declaration-shaped: look them up by location file.
	_, obs, err := ExtractWithObservations("../../testdata/detectors", Options{})
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	literals, statPairs := 0, 0
	for _, o := range obs {
		switch o.Rule {
		case RuleClientNoTimeout:
			if strings.Contains(o.Location, "loops.go") && strings.Contains(o.Evidence, "no Timeout field") {
				literals++
			}
		case RuleStatThenOpen:
			statPairs++
			if !strings.Contains(o.Evidence, "stat'd at") {
				t.Errorf("stat-then-open evidence lacks both locations: %q", o.Evidence)
			}
			// Fix-should-name-the-fix: write-shaped openers point at the
			// first-party atomic-write library; read-shaped ones must not
			// (it has no read face). The golden update cannot catch this —
			// it regenerates whatever the binary emits.
			hasLib := strings.Contains(o.Evidence, "go-atomic-write")
			writeShape := strings.Contains(o.Call, "WriteFile") || strings.Contains(o.Call, "Create") ||
				strings.Contains(o.Call, "OpenFile")
			if writeShape && !hasLib {
				t.Errorf("write-shaped stat-then-open lacks the atomic-write pointer: %q", o.Evidence)
			}
			if !writeShape && hasLib {
				t.Errorf("read-shaped stat-then-open must not name go-atomic-write: %q", o.Evidence)
			}
		}
	}
	if literals != 2 { // clientWithoutTimeout + clientWithTransport
		t.Errorf("client literals flagged = %d, want 2", literals)
	}
	if statPairs != 2 { // statThenReadFile + statLstatThenWrite(WriteFile pair only; Lstat is not an opener)
		t.Errorf("stat-then-open pairs = %d, want 2", statPairs)
	}
}

// TestDetectWriteNonAtomic pins the final-path write rule (plan T21): a
// direct write without temp+rename fires, the rename-present function and
// the sanctioned atomic-write seam stay silent.
func TestDetectWriteNonAtomic(t *testing.T) {
	_, obs, err := ExtractWithObservations("../../testdata/detectors", Options{})
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	bySite := map[string][]Observation{}
	for _, o := range obs {
		if o.Rule == RuleWriteNonAtomic {
			bySite[o.SiteID] = append(bySite[o.SiteID], o)
		}
	}
	if len(bySite["cmd/app.statLstatThenWrite"]) != 1 {
		t.Errorf("statLstatThenWrite: %d write-non-atomic observations, want 1", len(bySite["cmd/app.statLstatThenWrite"]))
	}
	if len(bySite["cmd/app.atomicWriteDoneRight"]) != 0 {
		t.Errorf("atomicWriteDoneRight (temp+rename) must stay silent, got %+v", bySite["cmd/app.atomicWriteDoneRight"])
	}
	if len(bySite["internal.store.atomicWriteFile"]) != 0 && len(bySite["cmd/app.atomicWriteFile"]) != 0 {
		// the seam function itself is exempt wherever it lands
		t.Errorf("the atomic-write seam must be exempt from its own rule: %+v", bySite)
	}
	for site := range bySite {
		if strings.HasSuffix(site, ".atomicWriteFile") {
			t.Errorf("seam function %s must be exempt from write-non-atomic", site)
		}
	}
}

// TestDetectTinyBuffer pins the sub-page buffer rule (plan T22): sub-page
// buffers feeding resolved read helpers INSIDE loops fire; page-size
// buffers and once-called uses stay silent.
func TestDetectTinyBuffer(t *testing.T) {
	_, obs, err := ExtractWithObservations("../../testdata/detectors", Options{})
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	var tiny []Observation
	for _, o := range obs {
		if o.Rule == RuleTinyBuffer {
			tiny = append(tiny, o)
		}
	}
	// tinyBufferReadFull (512) fires; tinyReaderSize (256) stays silent —
	// the reader is built once outside any loop, and the uniform inLoop
	// gate (plan T22: ".Read in loop") treats it as not-yet-amplified;
	// onceTinyBuffer (512, single ReadFull) is silent for the same reason.
	if len(tiny) != 1 {
		t.Errorf("tiny-buffer observations = %d (%+v), want 1 loop-carried hit", len(tiny), tiny)
	}
	for _, o := range tiny {
		if !strings.Contains(o.Evidence, "amplify syscalls") {
			t.Errorf("tiny-buffer evidence lacks the fix hint: %q", o.Evidence)
		}
	}
	for _, o := range tiny {
		if strings.Contains(o.Evidence, "65536") {
			t.Errorf("page-size buffer must stay silent, got %q", o.Evidence)
		}
	}
}

// TestDetectorRuleSeverities is the registry-time validation for the typed
// promotion vocabulary (D4): every published rule ships at a Severity the
// lint face can map, and the named type makes an off-vocabulary literal a
// compile error at the assignment site. This test additionally covers
// data-driven construction (a table generated by tooling cannot sneak a
// "infoo" past the constants).
func TestDetectorRuleSeverities(t *testing.T) {
	valid := map[Severity]bool{
		SeverityInfo:    true,
		SeverityWarning: true,
		SeverityError:   true,
	}
	for _, def := range detectorRules {
		if def.Name == "" {
			t.Fatalf("registry entry with empty Name: %+v", def)
		}
		if !valid[def.Severity] {
			t.Errorf("rule %s ships off-vocabulary severity %q (want one of the Severity constants)", def.Name, string(def.Severity))
		}
	}
}

// TestDetectCloserMissing_HandleEscapes pins the escape flag's contract: it
// is true only when the handle value itself leaves the function (returned,
// stored on an assignment's right-hand side, nested in a stored composite
// literal, or sent), and false when the handle is merely used inside such a
// statement. The direct shapes (return f, registry = f) are already
// silenced by the conservative ownership classifier, so they never reach an
// observation; the rows below are the shapes that still fire and whose flag
// the lint face reads to corroborate a claims.ownership="caller" claim.
func TestDetectCloserMissing_HandleEscapes(t *testing.T) {
	root := t.TempDir()
	src := `package store

import (
	"errors"
	"io"
	"net/http"
	"os"
)

var (
	ch       = make(chan *os.File, 1)
	bodies   = map[string]io.ReadCloser{}
	registry = map[string]*os.File{}
	closers  []*os.File
	errNil   = errors.New("nil")
)

type server2 struct{ body io.ReadCloser }

const key = "k"

func drain(io.Reader) {}

func returnedInSlice(path string) ([]io.Closer, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	return []io.Closer{f}, nil
}

func storedInSlice(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	closers = []*os.File{f}

	return nil
}

func sentOnChannel(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	ch <- f

	return nil
}

func readThroughHandle(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	buf := make([]byte, 32)
	n, _ := f.Read(buf)

	return buf[:n], nil
}

func methodNameLogged(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	_ = f.Name()

	return nil
}

func usedInIfCondition(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	if f == nil {
		return errNil
	}

	return nil
}

func bodyStoredInMap(url string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	bodies[key] = resp.Body

	return nil
}

func bodyInStructKeyValue(url string) (any, error) {
	resp, err := http.Get(url)
	if err != nil {
		return nil, err
	}

	return &server2{body: resp.Body}, nil
}

func bodyDrained(url string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	_, _ = io.ReadAll(resp.Body)

	return nil
}

func bodyPassedToHelper(url string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	drain(resp.Body)

	return nil
}

func directReturn(path string) (io.Closer, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	return f, nil
}

func directStore(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	registry[key] = f

	return nil
}
`
	dir := filepath.Join(root, "internal", "store")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir source: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "closers.go"), []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	got := observationsBySite(t, root, RuleCloserMissing)

	tests := []struct {
		name string
		// wantObs is false for shapes the conservative classifier silences.
		wantObs     bool
		wantEscapes bool
	}{
		// A composite literal is the only store shape the conservative
		// classifier lets through for the plain ident (return f, m[k] = f
		// and ch <- f are silenced as transfers); the body variant is
		// neutral to field access, so it covers the other store shapes.
		{"internal/store.returnedInSlice", true, true},
		{"internal/store.storedInSlice", true, true},
		{"internal/store.readThroughHandle", true, false},
		{"internal/store.methodNameLogged", true, false},
		{"internal/store.usedInIfCondition", true, false},
		{"internal/store.bodyStoredInMap", true, true},
		{"internal/store.bodyInStructKeyValue", true, true},
		{"internal/store.bodyDrained", true, false},
		{"internal/store.bodyPassedToHelper", true, false},
		{"internal/store.sentOnChannel", false, false},
		{"internal/store.directReturn", false, false},
		{"internal/store.directStore", false, false},
	}
	for _, tc := range tests {
		obs := got[tc.name]
		if !tc.wantObs {
			if len(obs) != 0 {
				t.Errorf("%s: the conservative classifier must silence it, got %+v", tc.name, obs)
			}

			continue
		}
		if len(obs) != 1 {
			t.Errorf("%s: %d observations, want 1 (all: %+v)", tc.name, len(obs), obs)

			continue
		}
		if obs[0].HandleEscapes != tc.wantEscapes {
			t.Errorf("%s: HandleEscapes = %v, want %v", tc.name, obs[0].HandleEscapes, tc.wantEscapes)
		}
	}
}
