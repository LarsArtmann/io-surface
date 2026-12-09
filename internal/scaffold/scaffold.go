// Package scaffold writes a starter io-surface/v1 package into a repo, so
// adopting the gate costs one command: `io-surface init`.
//
// What it writes (in <root>/docs/architecture/io-surface/):
//
//	schema.cue         the standard (embedded copy; do not edit per repo)
//	facts.cue          every extracted site, as a committed snapshot
//	claims.cue         an empty, documented place for human judgment
//	baseline.cue       empty; add entries only for findings you refuse to declare
//	capabilities.cue   empty; written ONLY by `absorb` (reachability facts)
//
// A forced refresh (--force) rewrites facts.cue only; the other three files
// survive once they exist. The rewrite is manifest-first: the existing
// facts.cue is the base and only what extraction can see is refreshed (site
// locations, facts and the audit block). Entries the extractor no longer
// reports stay, because they are declarations rather than facts; regenerating
// the file from the bare extraction would drop them (issue #5).
//
// All sibling .cue files of the same package (schema.cue, claims.cue,
// baseline.cue, capabilities.cue, anything else hand-added) are handed to the
// refresh. A sibling takes a top-level scope or enforcement field away from
// facts.cue only when it binds that field to a value: a non-optional field
// whose value is a basic literal, a struct literal or a list literal. The
// sibling then wins under unification and a second copy can only conflict.
// A constraint is not a value: schema.cue rules over both fields
// (enforcement?: "gate" | "audit", scope: #Scope) in every standard manifest
// and leaves them in facts.cue. In every other case the existing
// declarations stay.
//
// Green-by-construction: the snapshot IS the current tree, so the first
// `check` passes and can only fail on I/O added afterwards.
package scaffold

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	atomicwrite "github.com/larsartmann/go-atomic-write"

	"github.com/larsartmann/io-surface/internal/extract"
	"github.com/larsartmann/io-surface/internal/manifest"
)

//go:embed schema.cue
var schemaCUE []byte

// Dir is the conventional manifest location inside a repository — aliased
// from the manifest package, which owns the fact (one constant, one home).
const Dir = manifest.Dir

// Files returns the scaffold file set as path->content (paths relative to the
// manifest dir). root names the repository the snapshot is taken from and only
// feeds the audit provenance line.
func Files(root string, sites []*extract.Site, date string) map[string][]byte {
	return map[string][]byte{
		"schema.cue":       schemaCUE,
		"facts.cue":        factsCUE(sites, date, auditCommit(root)),
		"claims.cue":       claimsCUE(),
		"baseline.cue":     baselineCUE(),
		"capabilities.cue": capabilitiesCUE(),
	}
}

// Write writes the scaffold for root into <root>/<Dir>. On a manifest dir
// without schema.cue it writes the full four-file set (or errors without
// force). With force it refreshes ONLY facts.cue: claims.cue, baseline.cue
// and schema.cue are never overwritten once present, because they carry human
// judgment and the standard schema; regeneration is for the mechanical file.
//
// A forced refresh over an existing facts.cue is manifest-first: the file is
// read back and merged with the extraction through RefreshFacts, so declared
// sites the extractor cannot see survive (issue #5). Every other .cue file
// of the package is handed over as a sibling. A sibling that binds the
// top-level scope or enforcement to a value (a non-optional field whose value
// is a basic literal, a struct literal or a list literal) wins and that field
// is dropped from facts.cue; a constraint never does, so the schema file of
// every standard manifest (enforcement?: "gate" | "audit", scope: #Scope)
// leaves the manifest's own policy and scope in place. A sibling that cannot
// be read, or a refresh error, fails Write before anything is written: there
// is deliberately no fallback to the bare regeneration, since that fallback
// is exactly the data loss the merge prevents. A directory without
// facts.cue (a fresh init, forced or not) gets the bare extraction.
func Write(root string, sites []*extract.Site, date string, force bool) (string, error) {
	dir := filepath.Join(root, Dir)
	if _, err := os.Stat(filepath.Join(dir, "schema.cue")); err == nil && !force {
		return dir, fmt.Errorf("%w: %s (use --force to overwrite facts.cue)", ErrExists, dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return dir, err
	}
	commit := auditCommit(root)
	files := Files(root, sites, date)
	if force {
		refreshed, ok, err := refreshExistingFacts(dir, sites, date, commit)
		if err != nil {
			return dir, err
		}
		if ok {
			files["facts.cue"] = refreshed
		}
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		path := filepath.Join(dir, name)
		if name != "facts.cue" {
			//io-surface:ignore io-in-loop the loop trips once per scaffold file (schema, facts, claims, baseline — 4) — not a per-site N+1
			if _, err := os.Stat(path); err == nil {
				continue // judgment/standard file already present: never clobber
			}
		}
		if err := atomicwrite.WriteWithPerm(path, files[name], 0o644); err != nil {
			return dir, err
		}
	}

	return dir, nil
}

// refreshExistingFacts merges a committed facts.cue in dir with the current
// extraction. It reports ok=false when dir has no facts.cue, which is a
// fresh init rather than a refresh, so the caller writes the bare scaffold.
// Any other failure is returned as is: falling back to the bare scaffold
// would silently delete every declared site the extractor cannot see.
func refreshExistingFacts(dir string, sites []*extract.Site, date, commit string) ([]byte, bool, error) {
	existing, err := os.ReadFile(filepath.Join(dir, "facts.cue"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}

	// Deterministic order: RefreshFacts only asks the siblings yes/no
	// questions, but a stable input keeps the output reproducible.
	paths, err := filepath.Glob(filepath.Join(dir, "*.cue"))
	if err != nil {
		return nil, false, err
	}
	siblings := make([][]byte, 0, len(paths))
	for _, path := range paths {
		//io-surface:ignore io-in-loop one read per .cue file of the manifest package (about five), not a per-site N+1
		if filepath.Base(path) == "facts.cue" {
			continue // the file being refreshed is not its own sibling
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, false, err
		}
		siblings = append(siblings, data)
	}

	refreshed, err := RefreshFacts(existing, sites, date, commit, siblings)
	if err != nil {
		return nil, false, err
	}

	return refreshed, true, nil
}

// factsCUE renders the committed extraction snapshot.
func factsCUE(sites []*extract.Site, date, commit string) []byte {
	var b strings.Builder
	b.WriteString(`// facts.cue — extracted from code by ` + "`io-surface init`" + `.
//
// Mechanical file: regenerate with ` + "`io-surface init --force`" + ` after an
// I/O-adding change; never hand-edit locations. Judgment lives in claims.cue.
package io_surface

`)
	_, _ = fmt.Fprintf(&b, "audit: {\n\tcommit: %q\n\tdate:   %q\n\tclaims: %d\n\tmethod: %q\n}\n\n",
		commit, date, countLocations(sites), "io-surface extract (AST, stdlib-only)")

	b.WriteString("enforcement: \"gate\"\n\n")

	b.WriteString(`scope: {
	in: [
		"file system (reads, writes, embeds)",
		"databases (SQLite/engine handles)",
		"network listeners",
		"outbound network",
		"stream copies",
		"entropy",
		"subprocess / local IPC",
		"environment reads",
	]
	out: [
		"timers and tickers (scheduling)",
		"memory pooling",
		"kernel-internal I/O (epoll, page cache)",
		"process stdio (stdout/stderr — user feedback, not durable state; DECIDED 2026-11-08, TODO #49)",
	]
}

sites: {
`)
	for _, s := range sites {
		writeSiteEntry(&b, s)
	}
	b.WriteString("}\n")

	return []byte(b.String())
}

// writeSiteEntry renders one entry of the sites struct exactly as the
// committed snapshot carries it: the id, its locations, the family and the
// facts the extractor saw. It is the single renderer for both the bare
// scaffold and the manifest-first refresh, so a refreshed entry and a freshly
// written one cannot drift apart. Sites with no family write nothing: they
// are the weak tier (a token hit without a family hint), advisory only, so
// they do not belong in the committed snapshot.
func writeSiteEntry(b *strings.Builder, s *extract.Site) {
	family := s.Family()
	if family == "" {
		return // weak-tier token with no family hint; advisory only
	}
	_, _ = fmt.Fprintf(b, "\t%q: {\n", s.ID)
	b.WriteString("\t\tlocation: [\n")
	for _, loc := range s.Locations {
		_, _ = fmt.Fprintf(b, "\t\t\t%q,\n", loc)
	}
	b.WriteString("\t\t]\n")
	_, _ = fmt.Fprintf(b, "\t\tfamily: %q\n", family)
	b.WriteString("\t\tfacts: {\n")
	if len(s.Calls) > 0 {
		b.WriteString("\t\t\tcall: " + quotedList(s.Calls) + "\n")
	}
	if s.Testinfra {
		b.WriteString("\t\t\ttestinfra: true\n")
	}
	b.WriteString("\t\t}\n\t}\n")
}

// quotedList renders a CUE inline list of quoted strings, e.g. ["a", "b"].
func quotedList(items []string) string {
	quoted := make([]string, len(items))
	for i, c := range items {
		quoted[i] = fmt.Sprintf("%q", c)
	}

	return "[" + strings.Join(quoted, ", ") + "]"
}

// claimsCUE renders the empty, documented judgment file.
func claimsCUE() []byte {
	return []byte(`// claims.cue — human judgment. Tooling never overwrites this file.
//
// Both files contribute to the same ` + "`sites`" + ` value (CUE unification), so an entry
// here only needs the claim fields:
//
//	sites: "internal/server.AllowlistManager.Save": claims: {
//		resource:   "temp_allowlist_path JSON"
//		trigger:    "every grant/revoke/expiry sweep/shutdown"
//		discipline: ["atomic-write"]
//		rationale:  "why this posture is right, in prose"
//	}
//
// A decided exception is data, not a comment:
//
//	sites: "internal/dns.timedCacheWrite": claims: {
//		exception: "no-fsync"
//		rationale: "the cache is re-fetched unconditionally after a crash, so a torn file is never parsed"
//	}
package io_surface
`)
}

// baselineCUE renders the empty baseline file.
func baselineCUE() []byte {
	return []byte(`// baseline.cue — grandfathered undeclared sites (the adoption escape hatch).
//
// The baseline only shrinks: every entry needs a note and a date, and a new
// entry needs a reason in the commit message. Never use it for a site you are
// about to fix "later" without a date.
package io_surface

baseline: []
`)
}

// capabilitiesCUE renders the empty capability-facts file. It is the one file
// `absorb` owns: reachability facts are mechanical (engine-derived), so they
// live apart from the human-owned claims and baseline.
func capabilitiesCUE() []byte {
	return []byte(`// capabilities.cue — reachability facts observed by an external engine.
//
// Written ONLY by ` + "`io-surface absorb`" + ` (from pinned Capslock output);
// never hand-edit locations, and never let another tool touch this file.
// Advisory tier: capability findings never fail the gate by themselves.
package io_surface

capabilities: []
`)
}

// auditCommit resolves the commit the facts were extracted at: the short
// HEAD hash of the repo containing root, suffixed -dirty when the worktree
// carries uncommitted changes (the snapshot then spans unextracted edits).
// Outside a git repo — a tarball, a sandbox checkout without .git — it falls
// back to the literal "working-tree" so scaffolded manifests stay valid.
func auditCommit(root string) string {
	head, err := git(root, "rev-parse", "--short", "HEAD")
	if err != nil {
		return "working-tree"
	}
	dirty, err := git(root, "status", "--porcelain")
	if err != nil {
		return head
	}
	if strings.TrimSpace(dirty) != "" {
		return head + "-dirty"
	}

	return head
}

// git runs one git invocation in dir and returns trimmed stdout.
func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

func countLocations(sites []*extract.Site) int {
	seen := map[string]bool{}
	for _, s := range sites {
		for _, loc := range s.Locations {
			seen[loc] = true
		}
	}

	return len(seen)
}
