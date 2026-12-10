# Status: fleetscan 3-repo run + first FULL code review (2026-11-11 12:58)

> **Scope line — what this report VERIFIED:** everything below was verified this
> session against this working tree with: `go build ./...`, `go vet ./...`,
> `go test -race ./...` (12/12 packages), `gofmt -l .` (empty),
> `go run ./cmd/io-surface check --root .` (0 errors / 0 warnings / 0 infos),
> facts-freshness via the CI-filtered diff
> (`git diff -I'^commit:' -I'^date:' --quiet docs/architecture/io-surface/facts.cue`),
> `render --doc docs/architecture/io-surface/INVENTORY.md --check` (fresh),
> `lint --root . --format json` (0 findings), `dprint check INVENTORY.md` (pass),
> `bash -n scripts/fleetscan.sh`, and a real 3-repo fleetscan re-run
> (`docs/evidence/fleetscan-2026-11-11.json`).
> **What this report did NOT verify:** remote state (nothing pushed this
> session — daemon commits are local-only, CI on origin/github is unverified
> for the new HEAD), the flake gates (`nix flake check` / `nix build`, still
> TODO #144), the BuildFlow provider end-to-end after this session's
> provider.go edits (unit tests pass; no `nix run BuildFlow#buildflow -- -s
> io-surface` replay), a full 182-repo fleet re-scan with the FIXED fleetscan
> script (only 3 repos re-scanned), and the non-Go review surface (ci.yml,
> flake.nix, .githooks/pre-commit, .buildflow.yml, README were NOT part of the
> full review's scope).

## Session summary (one paragraph)

Ran `scripts/fleetscan.sh` against three requested repos
(overview, project-discovery-sdk, project-discovery-daemon) and caught a real
tooling bug on the way: project-discovery-sdk reported a **silent zero**
because it has no top-level `cmd/`+`internal/` (its packages live at the
root — the truth is 62 sites / 37 findings via `--dirs .`). The follow-up
FULL REVIEW then visited **all 65 Go files (~11.5k LOC) + fleetscan.sh +
both schema.cue copies**, produced a Pareto plan and an HTML review report,
fixed **14 findings on the spot** (2 of them split brains), harvested
4 TODO rows (#157 born DONE, #158–160 open), updated CHANGELOG + AGENTS.md,
and finished with the full gate battery green.

---

## a) FULLY DONE (verified, with evidence)

| #  | Work                                                                                                                                                                                                                                                                          | Evidence                                                                                          |
| -- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------- |
| ~~1~~  | ~~3-repo fleetscan run + aggregate written to docs/evidence (per convention, never /tmp)~~ done — aggregate added `cdeca44`, fixed 3-repo re-run `e948ed1` | ~~`docs/evidence/fleetscan-2026-11-11.json`; 3/3 scanned, exit 0~~ |
| ~~2~~  | ~~Root-caused the SDK zero-scan artifact (default dirs `cmd`+`internal` hardcoded; SDK has neither)~~ done — analysis recorded in this report (§Session summary); the scanning fix is `a3ba99a` | ~~`internal/extract/tables.go`, supplemental `lint --dirs .` → 62 sites / 57 resolved / 37 findings~~ |
| ~~3~~  | ~~Pareto review plan (tiers 1%/4%/20%, task table, risk register, inlined D2 graph)~~ done at `dd37091` | ~~`docs/planning/2026-11-11_11-45_io-surface-full-code-review-plan.html`~~ |
| ~~4~~  | ~~**Severity-sort correctness fix**: findings sorted lexically (`error < info < warning`) — warnings buried under infos; now strongest-first via `Severity.rank()` + `sortFindings` + pin test~~ done at `fd45171` | ~~`internal/check/check.go`, `TestSortFindings_StrongestFirst` green~~ |
| ~~5~~  | ~~**Split brain #1 closed**: default scan dirs existed as literals in extract AND check → single source `extract.DefaultDirs()`~~ done at `59e54c5` | ~~`internal/extract/tables.go`, `internal/check/check.go` (`effectiveDirs` reads it)~~ |
| ~~6~~  | ~~**Split brain #2 closed**: BuildFlow provider hardcoded `"docs","architecture","io-surface"` instead of `manifest.Dir` (the once-only invariant)~~ done at `a3ba99a` | ~~`provider/provider.go:55`; provider tests green~~ |
| ~~7~~  | ~~**fleetscan silent-zero fix**: rescans with `--dirs .` when NEITHER default dir exists on disk; aggregate records `dirs` per repo; re-run verified (SDK 62/37, others unchanged)~~ done at `a3ba99a` | ~~`scripts/fleetscan.sh`, 3-repo re-run output~~ |
| ~~8~~  | ~~`init` fixed: output through the swappable `stdout` sink (was raw `fmt.Printf`, invisible to the e2e seam); error message names the dirs actually scanned instead of always claiming cmd/internal~~ done at `61b393b` | ~~`cmd/io-surface/commands.go` `runInit`~~ |
| ~~9~~  | ~~`--format` validation added to both faces (check: text/json/sarif; lint: + github) — unknown values now error instead of silently rendering text~~ done at `61b393b` | ~~`runCheck`/`runLint`; test suite green~~ |
| ~~10~~ | ~~`baseline add --manifest` flag added (was the only manifest command hardwired to the default dir)~~ done at `61b393b` | ~~`baselineAddFlags` + threading; contract test green~~ |
| ~~11~~ | ~~SARIF trailing-newline now follows its data into the sink; the lint-sarif golden gained exactly the one newline real stdout always had (deliberate `-update`, diff reviewed: `1328a1329`)~~ done at `61b393b` | ~~`cmd/io-surface/testdata/lint-sarif.golden`~~ |
| ~~12~~ | ~~`absorb` CUE rendering escapes strings (`strconv.Quote`) — an `--engine-version` containing `"` can no longer produce invalid CUE~~ done at `a3ba99a` | ~~`internal/absorb/absorb.go` `quote()`~~ |
| ~~13~~ | ~~Wrapper cleanup: `join`/`hasString` (check) and `contains` (extract, 10 sites incl. tests) deleted in favor of `strings.Join`/`slices.Contains`; lint.go duplicate criticality condition unified; provider odd `if n := 0;` init cleaned; seam-match precedence parenthesized~~ done at `59e54c5` + `23cd6f0` + `a3ba99a` | ~~go build + full suite green~~ |
| ~~14~~ | ~~Stale/lying comments fixed: phantom `ContractVersionMax` symbol, `ids`→`IDs`, scaffold's 4-file list missing `capabilities.cue`, duplicated `Dir` comment sentence~~ done at `23cd6f0` + `a3ba99a` | ~~`manifest.go`, `scaffold.go`~~ |
| ~~15~~ | ~~Full gate battery green AFTER all fixes: build, vet, `test -race` (12/12), gofmt-empty, self-check 0/0/0, facts refreshed + CI-filtered diff clean, INVENTORY re-rendered + `--check` fresh, self-lint 0 findings, dprint pass~~ done — in-session gate battery run (build / vet / test -race 12/12 / gofmt / self-check / lint / dprint outputs in the session log); no commit carries a gate run | ~~command outputs in session log~~ |
| ~~16~~ | ~~Review report + harvest: TODO_LIST §"Full code review" (#157 DONE, #158–160 open), CHANGELOG Unreleased (3 Added / 5 Fixed), AGENTS.md invariant extended (default dirs once; provider joins `manifest.Dir`)~~ done at `ab3eeac` | ~~`docs/reviews/2026-11-11_11-42_full-code-review.html`, TODO_LIST, CHANGELOG, AGENTS.md~~ |
| ~~17~~ | ~~schema.cue copies byte-identical re-verified (`diff` clean) — the frozen contract was not touched~~ done — in-session `diff` re-verification (no commit); the copies stayed byte-identical | ~~`diff internal/scaffold/schema.cue docs/architecture/io-surface/schema.cue`~~ |

## b) PARTIALLY DONE

| # | Work                                                  | Done                                                                           | Missing                                                                                                                                                          |
| - | ----------------------------------------------------- | ------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| ~~1~~ | ~~fleetscan evidence for 2026-11-11~~ done — `docs/evidence/fleetscan-2026-11-15.json` (170 repos, `dirs`-aware; provenance in `docs/evidence/README.md`) | ~~3 requested repos scanned with the FIXED script~~ | ~~The full 182-repo fleet is NOT re-scanned; the aggregate shape changed (new `dirs` field), so fleet-wide evidence from 2026-11-07/08 is now shape-stale~~ |
| 2 | Full code review coverage                             | 100% of Go files + fleetscan.sh + schema.cue copies                            | Non-Go surface NOT reviewed: `.github/workflows/ci.yml`, `flake.nix`, `.githooks/pre-commit`, `.buildflow.yml`, README (its rule-card count was not re-verified) |
| ~~3~~ | ~~Provider two-face health after edits~~ done — CHANGELOG purge bullet "lint face prints findings in walk order" DONE 2026-11-15 | ~~Unit tests (`provider_test.go`) green~~ | ~~No end-to-end replay through a real BuildFlow run (`nix run … -- -s io-surface`) — the #125 evidence pattern was not repeated~~ |
| 4 | Downstream impact check for the severity-order change | Self-tree gates green; check JSON/SARIF/JSON-consumers on THIS repo unaffected | Pilot repos (InboxClean/gogenfilter/dnsblockd gates) not re-run; anything that assumed the old findings order in text/JSON output was not surveyed               |
| ~~5~~ | ~~Lint presentation parity~~ done — CHANGELOG purge bullet "lint face prints findings in walk order" DONE 2026-11-15 | ~~check face now sorts strongest-first~~ | ~~lint face still prints in walk order (tracked as TODO #159, goldens would need a deliberate re-pin)~~ |

## c) NOT STARTED (noticed this session, consciously not begun)

| # | Item                                                                                                                               | Why it surfaced                                                                   |
| - | ---------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------- |
| ~~1~~ | ~~TODO #158 — honest SARIF shape for empty-location findings (currently anchored at pseudo-file `io-surface`)~~ done — CHANGELOG purge bullet "`emit.positionOf`: an empty location anchors SARIF at the pseudo-file" DONE 2026-11-15 | ~~Found in `emit.positionOf`; needs go-finding's empty-path contract verified first~~ |
| ~~2~~ | ~~TODO #159 — lint-face finding ordering to match check's strongest-first~~ done — CHANGELOG purge bullet "lint face prints findings in walk order" DONE 2026-11-15 | ~~Presentation inconsistency between the two faces~~ |
| ~~3~~ | ~~TODO #160 — typed enum for `extract.RuleDef.Severity` (a registry typo silently degrades to info)~~ done — CHANGELOG purge bullet "`extract.RuleDef.Severity` is a raw string … make it a typed enum" DONE 2026-11-15 | ~~Type-safety gap in the detector registry API~~ |
| ~~4~~ | ~~Full-fleet re-scan + evidence report refresh with the fixed fleetscan~~ done — `docs/evidence/fleetscan-2026-11-15.json` (170 repos) with provenance in `docs/evidence/README.md` | ~~Direct consequence of the fleetscan fix~~ |
| 5 | Review of the CI workflow / hooks / flake (non-Go surface)                                                                         | Out of the declared review scope, still unreviewed                                |
| ~~6~~ | ~~Push of the daemon's local commits to BOTH remotes + CI watch~~ done — CHANGELOG purge bullet "Push the 13 unpushed master commits to BOTH remotes" DONE 2026-11-08; later sessions pushed through `86e2ebe` with CI green (report 2026-11-22_20-31) | ~~I never push without an explicit ask~~ |
| ~~7~~ | ~~The open 2026-11-08 backlog observed in TODO_LIST (#127, #132–136 v1.3 train, #139–146 dnsblockd/go-taskqueue, #147–156 remainder)~~ done — 159 rows purged 2026-11-21 into `CHANGELOG.md` as `TODO_LIST purge` bullets (165 struck total; the 6 purge-eaten OPEN rows were recovered per report 2026-11-22_14-57 §d1); survivors #27/#135/#136/#142/#143/#155 live in `TODO_LIST.md` | ~~Pre-existing; none touched this session~~ |

## d) TOTALLY FUCKED UP (honest incidents, all caught in-session)

Nothing shipped broken — but three things went wrong and deserve recording:

1. ~~**I published false evidence before catching it.** The FIRST fleetscan~~ done — the marker exists: per-repo `dirs` field in `scripts/fleetscan.sh:87`; the `suspectZero` half is §f item 4 (still open)
   aggregate (`SDK = 0 sites`) was written to `docs/evidence/fleetscan-2026-11-11.json`
   and committed by the daemon before I noticed the zero was an artifact and
   overwrote it with the fixed run. Both versions live in git history; the
   current file is the honest one (verified: `dirs` field + 62/37 for SDK).
   Lesson: fleetscan should have refused to record a bare 0/0 without a
   "default dirs missing" marker — that marker NOW exists (the `dirs` field),
   which is the fix.
2. ~~**Two editing accidents during fixes** (both caught immediately by the~~ done — both repaired in-session; `scripts/self-gate.sh` (`d47c395` script, `579cc6a` docs/row) is the guard
   gates, both repaired in the same minute): (a) my lint-face edit dropped the
   second `switch flags.Format {` line → syntax error caught by `go build`;
   (b) my TODO_LIST insertion consumed the "Remainder plan" section heading →
   caught on read-back and restored. No damage escaped the session, but both
   were preventable with smaller edit granularity.
3. ~~**I made user-facing behavior changes during a "review"** (`--format`~~ done at `86e2ebe` — all three shipped unreverted in v0.6.0; the batching convention is §f item 49 (still open)
   strictness, severity ordering, baseline-add flag). Each is justified as
   fix-on-sight and documented in CHANGELOG, but strictly speaking a review
   session changed the CLI contract — an owner might have wanted those batched
   into a feature release decision first. Flagging it as process debt, not
   hidden work: all three are in CHANGELOG Unreleased.

## e) WHAT WE SHOULD IMPROVE

1. ~~**Evidence guards over evidence review.** The fleetscan zero was only~~ done — the `dirs` per-repo field (`scripts/fleetscan.sh:87`) is the self-describing marker; the `suspectZero` flag half is NOT done (row 48/§f4)
   caught because I happened to look at per-repo detail. Aggregates should
   self-describe their scan scope (done) AND flag suspicious zeros (not done —
   a `suspectZero: true` when 0 sites AND default dirs were missing would have
   been impossible to miss).
2. ~~**One local command for the whole gate battery.** I hand-ran the~~ done at `d47c395` (script) + `579cc6a` (docs/row) — `scripts/self-gate.sh`
   8-command battery three times this session. TODO #156 (`scripts/self-gate.sh`)
   exists for exactly this — it would have made every verification step a
   single auditable command.
3. **Behavior-change discipline in review sessions.** Fix-on-sight is right
   for internal defects; CLI-contract changes (`--format` strictness) deserve
   an explicit owner nod even when small. Proposal: review sessions may fix,
   but contract-facing changes land in a separate commit batch with its own
   CHANGELOG paragraph — easy to revert as a unit if the owner disagrees.
4. **Fleet-shape migration care.** The `dirs` field changes the aggregate
   schema; the fleet evidence chain (docs/evidence/README.md provenance
   contract) should record that 2026-11-11 is the first `dirs`-aware report.
5. ~~**Test the sink, not stdout.** The SARIF-newline bug existed because the~~ done — the swappable `stdout` sink seam exists (`cmd/io-surface/main_test.go` `runApp` swaps `stdout = sink`, restore `os.Stdout`) and per-handler tests exercise it; NO test asserts that handlers write ONLY via the sink (nothing enumerates handlers or catches a raw-stdout bypass) — the invariant test itself goes to NEEDS ROW
   ("every handler writes ONLY to the sink") would have caught the runInit
   bypass without a review.
6. ~~**Verify inherited claims mechanically.** The full review re-verified code~~ done — CHANGELOG purge bullet "Living-docs VERIFY + polish pass" DONE 2026-11-15, commit `7d9e97d`
   claims against source (per brutal-self-review Q12), but README prose claims
   (rule-card counts, version status line) were NOT re-verified — docs remain
   the least-verified surface in this session.

## f) Up to 50 things we should get done next

> Brainstorm ranked by impact, not a commitment list. Session-emerging items
> first (S#), then the open TODO backlog rows I noticed this session (T#row).
> Items marked ⚑ are owner decisions.

**Session-emerging (this report's direct descendants)**

| #  | Task                                                                                                                                                               | Impact | Effort |
| -- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------ | ------ |
| ~~1~~  | ~~Cut the release train: version const + CHANGELOG heading + README status line + full gates + tag both remotes (this session's CLI changes are release-worthy)~~ done at `86e2ebe` | ~~High~~ | ~~60min~~ |
| ~~2~~  | ~~Push both remotes + confirm CI green on the new HEAD ⚑~~ done — report 2026-11-22_20-31 records "pushed both remotes (`86e2ebe`), CI green (run `45044551330`)" | ~~High~~ | ~~10min~~ |
| ~~3~~  | ~~Full 182-repo fleetscan re-run with the fixed script; refresh the evidence report + FP aggregates~~ done — `docs/evidence/fleetscan-2026-11-15.json` (170 repos discovered by pma; `dirs`-aware) | ~~High~~ | ~~45min~~ |
| 4  | Add `suspectZero` flagging to fleetscan (0 sites + missing default dirs) so silent zeros are loud                                                                  | Med    | 15min  |
| ~~5~~  | ~~Provider end-to-end replay: `nix run BuildFlow#buildflow -- -s io-surface` after this session's provider.go edits~~ done — TODO_LIST #170 struck DONE 2026-11-22 (BuildFlow gate-loop e2e proven on buildflow be700ae) | ~~Med~~ | ~~20min~~ |
| 6  | Re-run the three pilot gates (InboxClean, gogenfilter, dnsblockd) against the severity-order change                                                                | Med    | 20min  |
| 7  | Survey fleet consumers of text/JSON finding order (does anything assume info-before-warning?)                                                                      | Med    | 30min  |
| 8  | Record the `dirs`-field schema change in docs/evidence/README.md provenance contract                                                                               | Low    | 10min  |
| ~~9~~  | ~~Sink-invariant test: assert every handler writes only via the `stdout` sink (kills the runInit-bypass class)~~ done — the seam exists (`cmd/io-surface/main_test.go` `runApp` swaps `stdout = sink`, restore `os.Stdout`) and per-handler tests go through it (check/lint/init/absorb/render/extract/baseline/version all exercised); the invariant assertion (every handler writes ONLY via the sink) does not exist in any test — goes to NEEDS ROW ~~Med~~ | ~~30min~~ |
| ~~10~~ | ~~Non-Go review pass: ci.yml, flake.nix, .githooks/pre-commit, .buildflow.yml~~ **NOT-DO — DUPLICATE — same ask as §c row 5 and the Missing cell of §b row 2 above; the non-Go surface (ci.yml, flake.nix, .githooks/pre-commit, .buildflow.yml) is unreviewed and remains carried by those two rows, never separately actioned.** | ~~Low~~ | ~~45min~~ |
| ~~11~~ | ~~Verify README claims against code (rule-card count, status line, lint --help link)~~ done — CHANGELOG purge bullet "Living-docs VERIFY + polish pass" DONE 2026-11-15, commit `7d9e97d` | ~~Low~~ | ~~20min~~ |
| ~~12~~ | ~~TODO #156: `scripts/self-gate.sh` — one local command mirroring ci.yml's battery~~ done at `d47c395` (script) + `579cc6a` (docs/row)
| ~~13~~ | ~~TODO #158: decide + implement the honest SARIF shape for empty-location findings (verify go-finding's empty-path contract first)~~ done — CHANGELOG purge bullet "`emit.positionOf`: an empty location anchors SARIF" DONE 2026-11-15 | ~~Low~~ | ~~15min~~ |
| ~~14~~ | ~~TODO #159: align lint-face finding order with check (deliberate golden re-pin)~~ done — CHANGELOG purge bullet "lint face prints findings in walk order" DONE 2026-11-15 | ~~Low~~ | ~~30min~~ |
| ~~15~~ | ~~TODO #160: typed severity enum for `RuleDef` (owner-gated API change) ⚑~~ done — CHANGELOG purge bullet "`extract.RuleDef.Severity` is a raw string … make it a typed enum" DONE 2026-11-15 | ~~Low~~ | ~~30min~~ |
| ~~16~~ | ~~fleetscan: also record resolved/token split per repo in the summary line (richer fleet signal)~~ done — per-repo `sites` + `resolved` recorded (`scripts/fleetscan.sh:88`); the stdout summary stays per-rule only | ~~Low~~ | ~~15min~~ |
| 17 | facts.cue location-drift: consider auto-refresh hint in the finding message naming `init --force` exactly (it does; verify the hint survived this session's edits) | Low    | 10min  |

**Open backlog noticed this session (pre-existing, untouched)**

| #  | Task (TODO row)                                                                                                                                                                           | Impact | Effort |
| -- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------ | ------ |
| 18 | #142 InboxClean gate confirm (blocked on GitHub billing or the Forgejo pivot) **→ routed to TODO_LIST Medium Impact #142 row (InboxClean gate confirm: SCOPE SHIFT 2026-11-08)** | High   | 5min   |
| 19 | #155 Forgejo CI migration: enable runner (needs Forgejo admin token), port io-surface ci.yml first (drop windows jobs) **→ routed to TODO_LIST Medium Impact #155 row (Migrate fleet CI from GitHub Actions to Forgejo CI)** | Med    | 3h     |
| 20 | #136 schema v1.3 train: runtime-power capabilities first-class + claims.ownership (one combined session, ratified) **→ routed to TODO_LIST Medium Impact #136 row (Schema v1.3 session: runtime-power capabilities first-class)** | Med    | 4h     |
| 21 | #135 implement ownership v1.3 closer-missing semantics (same train as #136) **→ routed to TODO_LIST Medium Impact #135 row (ownership v1.3 implementation, schema-v1.3 train with #136)** | Med    | 2h     |
| 22 | #143 root-cause fleet tooling deployment: refresh system buildflow/docs-gates pins so ~/.local/bin shims become unnecessary **→ routed to TODO_LIST Medium Impact #143 row (Root-cause the fleet tooling deployment)** | Med    | 30min  |
| ~~23~~ | ~~#144 exercise `nix flake check` (never run) + settle the vendorHash mtime false-positive question~~ done — CHANGELOG purge bullet "Exercise the flake's test check: `nix flake check`" DONE 2026-11-15 | ~~Med~~ | ~~20min~~ |
| ~~24~~ | ~~#150 sweep BuildFlow's io-surface provider pin to v0.5.1 (go-ecosystem-upgrade loop)~~ done — CHANGELOG purge bullet "Sweep BuildFlow's io-surface provider pin to v0.5.1" DONE 2026-11-15 | ~~Med~~ | ~~40min~~ |
| ~~25~~ | ~~#148 post-billing blast-radius audit: enumerate silently blocked fleet jobs (superseded for the fix by #155, survives as inventory)~~ done — CHANGELOG purge bullet "GitHub billing blast-radius audit" DONE 2026-11-21 | ~~High~~ | ~~20min~~ |
| ~~26~~ | ~~#147 purge follow-through: confirm old GitHub Releases resolve on rewritten tags; proxy `@master` serves post-purge zip~~ done — CHANGELOG purge bullet "Purge follow-through" DONE 2026-11-21 | ~~Low~~ | ~~20min~~ |
| ~~27~~ | ~~#139 dnsblockd owner diff review of the v1.2 port + resolve 3 claim-conflicts~~ done — CHANGELOG purge bullet "dnsblockd owner diff review of the mechanical v1.2 port" DONE 2026-11-15; commit `41ecbd3` | ~~Med~~ | ~~1h~~ |
| ~~28~~ | ~~#146 append the 3 live claim-conflicts to dnsblockd MIGRATION-v1.2.md §5~~ done — CHANGELOG purge bullet "dnsblockd MIGRATION-v1.2.md §5: append the 3 live `claim-conflict`" DONE 2026-11-15 | ~~Med~~ | ~~15min~~ |
| ~~29~~ | ~~#140 go-taskqueue claims judgment hour (230 empty claims + 20 wna triage)~~ done — CHANGELOG purge bullet "go-taskqueue claims judgment hour" DONE 2026-11-15; commit `4dace11` | ~~Med~~ | ~~90min~~ |
| ~~30~~ | ~~#145 explain go-taskqueue BuildFlow +1 finding delta (53 vs 52)~~ done — CHANGELOG purge bullet "Root-cause the go-taskqueue BuildFlow fan-out count" DONE 2026-11-15 | ~~Low~~ | ~~30min~~ |
| 31 | #133 file the go-finding run-level propertyBag capability request, then migrate emit's enforcement key **→ routed to TODO_LIST Low Impact #133 row (File the go-finding capability request: run-level SARIF propertyBag)** | Low    | 30min  |
| ~~32~~ | ~~#132 M20 ROADMAP Q5 promotion evidence summary → owner decision~~ done — CHANGELOG purge bullet "M20 ROADMAP Q5 decision input" DONE 2026-11-15; commit `7d38e0f` | ~~Med~~ | ~~60min~~ |
| ~~33~~ | ~~#151 W3 promotion re-scan per promotion-policy §9~~ done — CHANGELOG purge bullet "W3 promotion re-scan" DONE 2026-11-15 | ~~Low~~ | ~~1h~~ |
| ~~34~~ | ~~#152 AGENTS.md slim to ≤220 lines (preflight warning fires every hook run; I added 8 lines this session, making it marginally worse)~~ done — CHANGELOG purge bullet "AGENTS.md slim to ≤220 lines" DONE 2026-11-15, commit `a8889d8` | ~~Low~~ | ~~1h~~ |
| ~~35~~ | ~~#153 `render --lint` appendix option (one doc, both faces)~~ done — shipped 2026-11-15: sources `3c0359e`, tests + ci.yml `aaf0f6e`, docs/goldens `291071f`, row + INVENTORY `c4c10e1` ~~Low~~ | ~~2h~~ |
| ~~36~~ | ~~#154 decide `--json` vs `--format` consolidation (shorthand keep/deprecate)~~ done — CHANGELOG purge bullet "Decide `--json` vs `--format` consolidation" DONE 2026-11-15; commit `37f21a0` | ~~Low~~ | ~~15min~~ |
| ~~37~~ | ~~#149 cmd-level e2e tests for `--strict-weak` (and now `--strict-dirs`) flag parsing/exit codes~~ done at `0b70495` | ~~Low~~ | ~~30min~~ |
| ~~38~~ | ~~#127 audit rendering checks: mobile 320px + visual pass of the .md reports on GitHub~~ done — CHANGELOG purge bullet "Audit rendering checks: mobile check" DONE 2026-11-21 | ~~Low~~ | ~~30min~~ |
| 39 | #27 dnsblockd reverse-mode script retirement (blocked on the v1.2 migration session, #139 unblocks) **→ routed to TODO_LIST Medium Impact #27 row (dnsblockd: reverse mode in `check-io-surface.sh` + Nix check; retire `tools/io-extract`)** | Med    | 30min  |
| 40 | #40–42 Forgejo token provisioning (unlocks push mirror + visibility flip) ⚑ **→ routed to TODO_LIST Low Impact #40 row (Provision a Forgejo API token on this machine (unlocks #41/#42 + fleet automation))** | Med    | 15min  |

**Nice-to-haves surfaced by the review (not yet tracked as rows)**

| #  | Task                                                                                                                                                           | Impact | Effort |
| -- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------ | ------ |
| ~~41~~ | ~~Extract `RuleDef.Severity` validation into a registry parity test (catch typos without the enum change)~~ done — `TestDetectorRuleSeverities` (`internal/extract/detectors_test.go`) is the registry-time validation, on top of the typed enum | ~~Low~~ | ~~15min~~ |
| ~~42~~ | ~~Consider `severityOf` in lint becoming total (panic-free lookup with registry test instead of silent default)~~ **NOT-DO — kept non-total by the #160 implementation: commit `4815f3b` retains the info fallback of `severityOf` and pins it in `TestSeverityOf` ("Off-vocabulary values (including the empty string) degrade to info — the same default the registry ships at"); the typo guard is the registry-time `TestDetectorRuleSeverities`.** | ~~Low~~ | ~~15min~~ |
| 43 | Add fleetscan `--dirs` override passthrough for ad-hoc scans                                                                                                   | Low    | 10min  |
| ~~44~~ | ~~Report-level golden for check text output (today only lint has byte goldens)~~ done — CHANGELOG purge bullet "Report-level golden for the `check` text output" DONE 2026-11-21; `cmd/io-surface/testdata/check-text.golden` | ~~Low~~ | ~~45min~~ |
| 45 | Document the `dirs` fallback behavior in README's fleetscan mention (if README mentions fleetscan at all — verify first)                                       | Low    | 10min  |
| 46 | Sweep `//nolint` usage in provider.go (gochecknoglobals) — still needed with cmdguard's lint posture?                                                          | Low    | 10min  |
| 47 | `absorb --check` drift lines could carry file:line anchors like other findings                                                                                 | Low    | 30min  |
| 48 | Consider a `--dirs` autodetect warning when the default dirs are missing entirely (mirror of the fleetscan fix, CLI-side)                                      | Med    | 30min  |
| 49 | Record "review sessions may batch contract changes" convention in AGENTS.md once decided ⚑                                                                     | Low    | 10min  |
| 50 | Annotate the first fleetscan-2026-11-11.json git revision as the documented false-evidence incident (provenance hygiene, matches the evidence-README contract) | Low    | 10min  |

## g) Three questions I cannot figure out myself

1. ~~**Release vs. batch:** the session changed CLI behavior (strongest-first~~ done at `86e2ebe` — tag `v0.6.0` shipped all three CLI changes unreverted (CHANGELOG 0.6.0)
   finding order, `--format` validation erroring on unknown values,
   `baseline add --manifest`). Do you want these shipped as **v0.6.0 on the
   next release train**, or should any of the three be **reverted/softened**
   (e.g. unknown `--format` → warning instead of exit-2 error)? I cannot
   decide the false-positive budget for other people's scripts.
2. **Fleet scan scope policy:** with the fix, fleetscan scans narrow
   (cmd/internal) when those dirs exist and whole-tree (`--dirs .`) when they
   don't. Do you want narrow-first to stay the policy, or should the fleet
   standardize on whole-tree with `testutil`-style exclusions — accepting
   that fixture trees then enter the numbers?
3. ~~**Push timing:** the daemon's commits from this session (review fixes,~~ done — report 2026-11-22_20-31: pushed both remotes (`86e2ebe`), CI green (run `45044551330`)
   report, evidence) are local-only on `master`; nothing is pushed and CI has
   not seen them. Push to both remotes now (origin + github) and let CI run,
   or hold until the release train / Forgejo CI pivot (#155) so the fleet's
   CI churn happens once?
