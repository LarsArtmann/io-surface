# Fleet evidence provenance

Provenance contract for the `dirs` field
Since v0.6.0 `scripts/fleetscan.sh` records a per-repo `dirs` field in its
aggregate JSON: `"default"` (the lint face scanned `cmd/` and `internal/`,
its default dirs) or `"."` (the script rescans with `--dirs .` when the
repo has neither `cmd/` nor `internal/`). Site counts of two repos are
comparable only through that field: a `default` scan of a repo whose code
lives elsewhere reports zero sites, and that zero means "not scanned",
not "no I/O". The aggregates predating the field
(fleetscan-2026-11-07-v031.json, fleetscan-2026-11-07-t16-refined.json)
carry no `dirs` field, so their zeros are uninterpreted.

fleetscan-2026-11-07-v031.json
Produced by: `./scripts/fleetscan.sh docs/evidence/fleetscan-2026-11-07-v031.json`
(from repo root, io-surface @ master 2026-11-07, post-v0.4.0 tree with the
full 10-rule detector ruleset; version const 0.4.0).
Corpus: all 160 pma-discovered Go projects (read-only scan; `lint` face,
report-only, no manifest required).
Headline: 160/160 scanned, 91 with findings.
Per rule: io-in-loop 351, write-non-atomic 340, stat-then-open 50,
client-no-timeout 13, err-dropped 11, ctx-dropped 3, defer-in-loop 1,
tiny-buffer 0.

Policy: every fleet-scanned number cited anywhere in the repo must live here
(or be re-derivable by the named command). /tmp is not evidence.

Privacy: the `fleetscan-*.json` artifacts themselves are gitignored. They
carry absolute `/home/lars/projects/...` paths and 160+ local project names,
and the GitHub remote is a public mirror. The committed record is this file
(provenance + aggregate numbers), not the JSON; regenerate locally with the
command named per entry.

fleetscan-2026-11-07-t16-refined.json
Produced by: `./scripts/fleetscan.sh docs/evidence/fleetscan-2026-11-07-t16-refined.json`
(post-T16 same-path refinement). io-in-loop 351 -> 248 (-103, the per-item
range-bound class); all other rules byte-identical to v031; 88 repos with
findings.

cv-manual-verification-2026-11-17 (the CV repo's hand-adjudicated sample)
Source: the 2026-11-17 io-surface review waves in the CV repo (lint over all
11 Go modules, 284 sites), every hit hand-read and adjudicated; the full
triage lives in CV's docs/architecture/io-surface/claims.cue and
docs/status/2026-11-17_16-45_io-surface-review-wave-status.md. This is a
MANUAL verification sample (policy §2 vocabulary), not a fleetscan run.
Per rule (hits / FP-by-policy-definition / verified-fixed):

- io-in-loop 18 / 18 / 0 — every hit correct as written: distinct-target
  per-item loops 13 (retention sweep, per-document validation, fixture
  materializer, import/export loops, env overrides, parent-walk root
  finders, tmp sweep, asset paths), deliberate retry loops 5 (HTTP retry
  ×4, connect-with-backoff 1). Confirms the card's known-FP classes at
  100% of the sample; the one genuinely hoistable site (a per-iteration
  MkdirAll) had already been fixed pre-sample in wave 1.
- write-non-atomic 9 / 9 / 0 — every hit a DECIDED semantic, not a torn-
  state bug: O_EXCL refuse-overwrite 3 (lease claim = mutual exclusion,
  session/shortlist exports = never-clobber), O_APPEND journal 1,
  ephemeral scratch 4 (debug dumps ×2, empty-file perm seeding, mock
  fixture), dev generator 1 (perm-preserving stat-then-write). Strengthens
  the carve-out evidence for the pending classes below.
- stat-then-open 1 / 1 / 0 — the boundary-table generator's stat preserves
  the input file's permission bits before writing; removing the stat is
  the WRONG fix there (perm must be read before write).
  Caveat: N per rule is below the policy's W4 floor (30) — this sample
  strengthens the FP-class taxonomy, it does not qualify any promotion.

provider DAG e2e through BuildFlow (TODO #170, 2026-11-22)
Reproduced by: scratch module (module e2e-dag, go 1.27, git init, one
`cmd/e2e/main.go` carrying an undeclared `os.WriteFile` final-path write,
`.buildflow.yml` with `version: 1` + `max_file_size: 650`), then
`buildflow run` (binary be700ae, go1.27.3). The provider pipeline reported:
`providers: 130 total` → `✔ io-surface` → `⚠ io-surface 1 finding reported`,
and `buildflow --format finding` carries the finding in BuildFlow's own
model: `"id": "io-surface:io-surface/write-non-atomic:cmd/e2e/main.go:8"`,
rule `io-surface/write-non-atomic`, severity info, SARIF-anchored position.
That is the whole chain the unit tests only mock: toolsdk Detect face
(manifestless module → radar-only) → io-surface lint → go-finding findings
→ BuildFlow report. The scratch repo is throwaway; this paragraph + the
four-file recipe are the committed proof.

template-readme err-dropped triage (TODO #177, 2026-11-22)
Reproduced by: `/tmp build of io-surface; lint --root
/home/lars/projects/template-readme --dirs .` → 17 err-dropped hits
(the 11-15 aggregate's 17/28 cluster, still exact).
Verdict: a CARVE-OUT class, not real bugs — 15/17 are best-effort
cleanup/removal on cache/temp/test paths (`os.Remove` of temp files after
use or rename-failure, cache auto-repair eviction, `os.RemoveAll` of test
temp dirs; a failed removal is harmless there — the cache read already
treats the entry as invalid and the next run re-creates), 2/17 are explicit
deliberate ignores (`// Ignore errors` on the preferences save + dir
create in config/config/defaults.go). One borderline site worth a
second look: defaults.go:496 `os.WriteFile(preferencesPath, …)` — the
deliberate ignore hides user-visible behavior (preferences silently not
persisted); recommended fix is a site-level
`//io-surface:ignore err-dropped best-effort preferences save` (mandatory
reason) rather than a rule change. No production bug found; the
rule-carve-out (cleanup-removal on cache/temp paths) is a candidate
detector refinement, NOT minted as a TODO (detector work rides the
schema-v1.3 train's test plan).

fleetscan-2026-11-15.json
Produced by: `./scripts/fleetscan.sh docs/evidence/fleetscan-2026-11-15.json` (io-surface @ master 2026-11-15, v0.5.1 binary, 170 repos).
Headline: 170/170 scanned, 115 with findings.
Hygiene note resolved (TODO #176, verified 2026-11-22): the aggregate lists `DiscordSync` (/home/lars/projects/DiscordSync) AND `discordsync` (/home/lars/projects/discordsync) with identical 294-site counts — two
real paths on disk that day, not a pma discovery bug; the lowercase
duplicate checkout has since been removed from disk, so the next fleetscan
sees exactly one entry (pma today: 247 entries, one DiscordSync). The
double-counted 294 sites inflated this aggregate's totals by one repo.

fleetscan-2026-11-11.json (the false-evidence incident, 2026-11-11)
Produced by: `./scripts/fleetscan.sh docs/evidence/fleetscan-2026-11-11.json`
(3-repo run: overview, project-discovery-sdk, project-discovery-daemon;
the false first revision was committed by the daemon before the zero was
noticed, and both versions live in git history — the JSON itself is
gitignored today by `/docs/evidence/fleetscan-*.json`, so the committed
record is this file). Verdict: its first committed revision was false
evidence — the script scanned only the default dirs `cmd/`+`internal/`
and project-discovery-sdk has neither (its packages live at the repo
root), so SDK was recorded at 0 sites, a silent zero; the truth is
62 sites / 37 findings via `--dirs .`. The fix is the fleetscan
silent-zero change in `scripts/fleetscan.sh` — rescan with `--dirs .`
when neither default dir exists on disk and record the scanned dirs per
repo — per the CHANGELOG 0.6.0 entry ("fleetscan.sh rescans a repo with
`--dirs .` when neither `cmd/` nor `internal/` exists …; the aggregate
records the scanned dirs per repo"). Superseded by
fleetscan-2026-11-15.json (170 repos, `dirs`-aware). Rule: a zero-site
repo is not evidence of no I/O until the `dirs` field says what was
scanned.

fp-sample-write-non-atomic-2026-11-22 (the first §7-compliant N≥30 re-sample)
Produced by: `./scripts/fp-sample.sh io-surface/write-non-atomic docs/evidence/fleetscan-2026-11-15.json 30` then hand adjudication of all
30 sites (every flagged location read in its repo, policy §2 vocabulary).
Verdict: 3 verified / 27 FP = 90% FP rate — stays info under W2 by a wide
margin. The FP mass sits in four classes the rule card does not yet carve
out: repository-adapter write-through contracts (5 sites), setup/scaffolding
writers (7), cache/derived sidecars (4), test/golden tooling (4); plus
timestamped/regenerable artifacts (7). The 3 verified sites are persistent
stores writing final paths without temp+rename (Cyberdom memory store
Write+Append, DiscordSync blobstore Store — the blobstore has no read-path
checksum, so a crash mid-copy persists a truncated blob undetected).
Ledger row: docs/planning/2026-11-07_promotion-policy.md §9 (updated).

320px-audit/ (2026-11-21, TODO #127 — mobile render evidence)
Produced by: `scripts/320px-shot.sh <page.html>` (repo root; chrome-headless-shell
152.0.7977.30, shared libs resolved from nixpkgs per soname — no /tmp recipe).
Per page: the page rendered at 320x2400; the horizontal scrollbar arrows in a
PNG are the overflow detector (scrollWidth measured 305 <= 320 for all three
after the fix, via the CDP-less iframe probe used during the audit —
reproduced 2026-11-22 by `scripts/320px-probe.sh docs/review/libs/index.html`
→ `document scrollWidth 305 <= 320`, the probe is now a committed script).

- index-320.png — docs/review/libs/index.html (library-audit landing page)
- 2026-11-11_11-42_full-code-review-320.png — the full-code-review report
- 2026-11-11_11-45_io-surface-full-code-review-plan-320.png — its plan page
  Verdict: legible, no page-level horizontal overflow; the wide comparison
  tables scroll inside their .table-wrap. Pre-fix PNGs (which showed the
  overflow) were superseded and removed; re-render any page with the script.
