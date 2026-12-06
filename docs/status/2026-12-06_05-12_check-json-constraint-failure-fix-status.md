# Status — `check --json` on constraint failure (GitHub #6) fixed, uncommitted

Session 2026-12-05 → 2026-12-06 05:12, io-surface at `b0aba39` (v0.7.0 line), Go 1.27.4.
Scope: the single open gate-reporting bug from `gh issue list` (#6). Issue #5
(`init --force` manifest-first refresh) and #2 (constructor-returned clients)
were NOT touched.

> **Live remainder:** everything below is UNCOMMITTED working-tree state (9
> files). The auto-commit daemon has not swept it yet. `scripts/self-gate.sh`
> stays red on its last step until the refreshed `facts.cue` is committed.

## What was done

| Change                                                                                                      | File                                             |
| ----------------------------------------------------------------------------------------------------------- | ------------------------------------------------ |
| `constraintError` now returns a typed `*ConstraintError{Dir, Violations, Cause}` (wraps `ErrConstraints`)  | `internal/manifest/manifest.go`, `errors.go`     |
| `check.ConstraintReport(dir, violations)`: one `io-surface/manifest-validation` error finding per violation | `internal/check/check.go`                       |
| `runCheck` turns a `*ConstraintError` into a report before the emission switch; exit 1 via `errFindings`   | `cmd/io-surface/commands.go:112`                 |
| E2E test: json (`--json` + `--format json`), sarif, text — each asserting rule/severity/site id/exit 1     | `cmd/io-surface/main_test.go`                   |
| Unit test: `Load` surfaces `*ConstraintError`, `errors.Is(ErrConstraints)` still true                       | `internal/manifest/manifest_errors_test.go`     |
| `facts.cue` refreshed with `init --force` (9 location lines, nothing else)                                   | `docs/architecture/io-surface/facts.cue`        |
| CHANGELOG `[Unreleased]` Fixed entry + README JSON-contract paragraph                                        | `CHANGELOG.md`, `README.md`                     |

Verification (all run this session):

```text
go test ./...            → all packages ok (11 ok, 0 FAIL)
go vet ./...             → clean
gofmt -l .               → empty
go run ./cmd/io-surface check --root .   → 0 errors, 0 warnings, 7 infos
real-binary repro (scaffolded fixture + firing disciplines.cue):
  check --json  → exit=1, stdout 1654 B, stderr 153 B (cmdguard's error banner)
  check (text)  → one `error io-surface/manifest-validation <siteID>` line per violation
scripts/self-gate.sh     → FAILS at "facts freshness": diff is against COMMITTED facts.cue
```

## a) FULLY DONE

1. Issue #6 ask 1: constraints failure becomes a report, one finding per
   violation, rule `io-surface/manifest-validation`, error severity.
2. Issue #6 ask 2: `--json`, `--format json`, `--format sarif` (and text)
   emit it on stdout; exit is 1.
3. Issue #6 ask 3: `TestRunCheck_ConstraintFailureEmitsReport` with a
   fixture whose `disciplines.cue` fires (separate test, the existing
   `TestRunCheck_ValidationFailureEmitsJSON` is unchanged).
4. The old error TEXT is preserved byte-for-byte for non-check callers of
   `manifest.Load` (render, absorb, baseline add): `ConstraintError.Error()`
   reproduces the previous message; the four existing `errors.Is(err,
   ErrConstraints)` tests pass unchanged.
5. CHANGELOG + README updated.

## b) PARTIALLY DONE

1. **Self-gate green.** 6 of 7 stages pass; the facts-freshness stage
   compares `init --force` output against the committed blob, so it can only
   go green once the refreshed `facts.cue` is in HEAD. The refresh itself is
   done and on disk.
2. **Real-world repro (dnsblockd).** The issue's transcript used dnsblockd's
   manifest at `76a5445125e3` with one claims block deleted. dnsblockd on
   this machine is clean today (`check` → 0 errors, exit 0), so I could not
   reproduce against it without editing a foreign repo; the repro was done
   on an io-surface scaffolded fixture with a firing rule instead. Same code
   path (`manifest.Load` → `constraintError`), different manifest.
3. **Lint goldens / docs-gates battery.** `go test ./cmd/io-surface` covers
   the goldens (no change — lint face untouched). The pinned docs-gates
   battery and the non-blocking `capabilities`/`public-install` CI jobs were
   not run locally (they run on GitHub push only).

## c) NOT STARTED

1. Commit (not requested; daemon owns it). Issue #6 is still OPEN — no
   closing comment, no push.
2. Issue #5 — `init --force` drops declared-but-unextracted sites (same
   root as TODO #27, dnsblockd BLOCKED-upstream). Not looked at.
3. Issue #2 — `client-no-timeout` misses constructor-returned clients
   (`oauth2.NewClient`). Not looked at.
4. Open TODO_LIST rows needing an owner call, noticed while reading the list:
   #182 (tripwire WARN vs FAIL), #184 (two upload-only artifacts), #180
   (daemon commit intent), #174 (Renovate app).
5. TODO #185 — post-fix health re-score (brutal-self-review re-run).

## d) TOTALLY FUCKED UP

Nothing broke, but three session stumbles worth recording:

1. **Two avoidable test-debugging rounds on the SARIF assertion.** I wrote
   the anonymous decode struct from memory (`kind` instead of `level`) and
   under `encoding/json/v2` untagged nested fields (`Text`, `URI`) decode
   case-sensitively to zero values. Cost three extra test runs; reading the
   real output first (which I did only on round 3) would have cost one.
2. **A `sed` edit silently missed** because gofmt had realigned the struct
   literal after my first write (`Kind` column widths changed). Build red
   for one round. Lesson: after any `gofmt -w`, re-read before exact-match
   editing — that is already a written rule in AGENTS.md and I skipped it.
3. **Left a `/tmp/x_test.go` scratch file** (empty, outside the repo, never
   imported). Harmless, but the repo's own rule says evidence never lives
   in /tmp; scratch should not either.
4. **`facts.cue` refresh was late.** I ran the self-gate before refreshing
   facts, got a red I could have predicted (I moved code in
   `manifest.go`/`commands.go`). Order should be: edit → `init --force` →
   gate.

## e) WHAT WE SHOULD IMPROVE

1. **Location of constraint findings is the absolute manifest directory**
   (`/tmp/x/docs/architecture/io-surface`), copied from the existing
   `ValidationReport` shape. In SARIF that becomes a directory URI, not a
   clickable file. The honest anchor is `claims.cue` (discipline/resource
   fixes) or the file that declares the rule. `emit.anchorFor` already
   special-cases baseline rules; add a case for violations.
2. **`stats.declared` is 0 in a constraint report** — the manifest never
   decoded, so the count is unknown, but a consumer reading `declared: 0`
   cannot tell "zero sites" from "not loaded". Either omit or document.
3. **Enforcement policy is dropped for constraint reports** (`enforcement:
   ""`): an `enforcement: "audit"` manifest still fails on constraint
   violations, while the same manifest passes `Validate()` failures in
   audit mode. I chose fail-always (a broken manifest is not a gate
   outcome), but the asymmetry is undocumented except in a code comment.
   Decide: decode `enforcement` from the conflicting value, or write the
   asymmetry down.
4. **`runCheck` nesting grew** (`if rep == nil { if ... else { if ... } }`).
   Extracting `buildReport(root, flags, m) (*check.Report, error)` would
   flatten it and make the three report sources (constraint, validation,
   run) read as one list.
5. **`ConstraintError` field alignment** in `errors.go` was fixed by gofmt
   only; the doc comment should name the consumers (`check`, tests).
6. **`manifest.Load` still couples "load" and "enforce constraints".** The
   package doc says so, but every non-check caller (render, absorb, baseline
   add) still dies with exit 2 on a firing manifest. A `LoadOptions{
   SkipConstraints bool }` would let `render` show the inventory of a
   violating manifest. Not needed for #6; worth a ROADMAP line.
7. **Self-gate's freshness step cannot pass on uncommitted work** by design.
   A one-line hint in the FAIL message ("if you just ran init --force, this
   clears once the daemon commits") would have saved me a re-run.
8. **No CHANGELOG line for the facts refresh** — correct per repo policy
   (mechanical), stated here so the next reader does not hunt for one.

## f) Up to 50 things we should get done next

1. Let the daemon commit the 9 files, then re-run `scripts/self-gate.sh` →
   expect all 7 stages green.
2. Comment on GitHub #6 with the fix summary + the real-binary repro, then
   close it (or leave the close to the owner's manual review box).
3. Push both remotes and confirm CI green on the commit (the self-gate
   facts-freshness job and the docs-gates battery).
4. Decide the constraint-finding SARIF anchor: extend `emit.anchorFor` for
   `manifest-validation` findings to `claims.cue` (30 min).
5. Decide the audit asymmetry (e3 above): either honor `enforcement:
   "audit"` for constraint failures or document fail-always in
   `docs/check-semantics.md`.
6. Make `stats.declared` honest when the manifest did not decode (omit or
   `-1` + doc note).
7. Extract `buildReport` from `runCheck` to flatten the nesting (e4).
8. Add `LoadOptions.SkipConstraints` so `render` can run on a violating
   manifest (ROADMAP or TODO row).
9. Issue #5: manifest-first `init --force` — read the packet
   `docs/planning/2026-11-15_dnsblockd-manifest-first-regen-packet.md`,
   implement option A, close TODO #27 with it.
10. Issue #2: `client-no-timeout` flow-based detection for
    `oauth2.NewClient` — scope it with a fixture first.
11. TODO #185: brutal-self-review re-score vs the 7.25/5.35 baseline.
12. TODO #182: owner call on the docs-gates tripwire severity (WARN vs FAIL).
13. TODO #184: owner call on the two upload-only CI artifacts.
14. TODO #180: confirm the daemon's io-surface pin-bump + vendorHash commits
    in BuildFlow match intent.
15. TODO #174: install the Renovate GitHub App (owner-gated).
16. TODO #167: `portfolio-io-insights.html` — confirm deletion intent, then
    remove.
17. TODO #143: bump the home-manager input so the stale buildflow/docs-gates
    shim stops resurrecting.
18. TODO #155 / #40: Forgejo CI port — needs the admin token (owner).
19. TODO #142: re-confirm InboxClean's gate once billing clears.
20. TODO #172 / #151: N≥30 FP re-sample per rule with
    `scripts/fp-sample.sh` before any promotion talk (owner-only routing).
21. TODO #135 + #136: schema v1.3 session (ownership + runtime-power) per
    the spike doc.
22. TODO #133: publish the go-finding run-propertyBag packet (already
    landed in go-finding v1.16.0 per CHANGELOG 0.7.0 — VERIFY the row can be
    struck).
23. TODO #166: `.go-structure-linter.yaml` dated re-evaluation (2027-02-11).
24. Update AGENTS.md: `internal/check` says "14 finding rules" while
    DOMAIN_LANGUAGE says 15 IDs — reconcile the count.
25. Update AGENTS.md "Self-hosting" section with the edit → `init --force`
    → gate ordering (the d4 lesson).
26. Add the json/v2 lesson (untagged nested fields decode to zero values,
    case-sensitive) to AGENTS.md testing patterns — it cost two rounds.
27. Add a `check.ConstraintReport` unit test in `internal/check` (currently
    only covered through the e2e test).
28. Add a text-golden for the constraint report in `cmd/io-surface`
    goldens (byte-pinned like lint-*.golden).
29. Consider a `manifest.ConstraintError` round-trip through
    `errors.Join`/wrapping (callers wrap with `fmt.Errorf("%w")`) — one
    test row.
30. Run `scripts/self-gate.sh` once more AFTER the commit lands; record the
    green run ID in this report's Live remainder banner.
31. Purge this report's struck items via docs-gates harvest when done.

## g) Questions I can NOT figure out myself

1. **Close #6 or leave it for your manual-review checkbox?** The fix is
   complete and tested locally, but the issue body carries an unchecked
   "MANUALLY REVIEWED by @Lars Artmann" box — I did not comment or close.
2. **Audit posture for constraint failures.** Today an `enforcement: "audit"`
   manifest FAILS on `disciplines.cue` violations but only WARNS on
   `Validate()` failures. Keep that asymmetry (fail-always, my choice) or
   make both honor audit?
3. **Commit ownership.** The 9 files are sitting uncommitted; should I let
   the auto-commit daemon sweep them (its message would be the generic
   "auto-commit N changed file(s)") or do you want a real commit message
   ("fix: report manifest constraint failures as gate findings in every
   format")?
