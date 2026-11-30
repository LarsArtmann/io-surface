# Status — detector fix-should-name-the-fix (go-atomic-write pointers) + gate triage

**Scope of this report.** This session executed ONE directive: detector findings like
`stat-then-open` should suggest `github.com/larsartmann/go-atomic-write` as the fix. It
also triaged every gate red that surfaced along the way.

**VERIFIED** (with commands, final state @ `944391a`):
- Full CI-equivalent gate: `./scripts/self-gate.sh` → exit 0 (build, vet, all 12 packages,
  gofmt, self-check, facts-fresh, self-render, doc-fresh, SARIF, docs-gates battery 10/10 PASS).
- Live lint output: `go run ./cmd/io-surface lint --root testdata/detectors` carries exactly
  4 `go-atomic-write` mentions (3 write-non-atomic + 1 stat-then-open write shape; the
  read shape stays library-free).
- Regression pin: `go test ./internal/extract -run TestDetectLoopAndTimeoutRules` passes
  (write-shape-must-have-pointer / read-shape-must-not assertions).
- Goldens: `go test ./cmd/io-surface -run TestGolden -update` regenerated both
  `lint-text.golden` and `lint-sarif.golden`; content inspected by diff grep, not by count.
- go-atomic-write API: read from source at `/home/lars/projects/go-atomic-write`
  (`Write`, `WriteWithPerm`, `WriteVerified`, `WriteIfChanged`, `WriteFunc{,WithPerm,Verified}`,
  `Fingerprint*` — **write-only, no read face**) — this grounds the read-shape decision.
- Verdicts I struck in TODO_LIST verified on disk before striking: `scripts/320px-probe.sh`
  exists (Nov 22), `/home/lars/projects/SKILLS/docs-health/SKILL.md` carries the matcher
  facts (lines 142-144).

**NOT verified** (and why):
- The audit-all gate flip (64 unharvested → green) was authored by a CONCURRENT session
  (`pgrep` shows 4× `crush -y` live). I verified the gate result, NOT their 64 verdicts.
- go-atomic-write runtime behavior (no test program executed; API read statically).
- `internal/crm/client.go` from the user's quoted finding: does not exist in this repo —
  the quote is from an external tree; I fixed the tool's messages, not that file.

---

## a) FULLY DONE

1. **`write-non-atomic` names the sanctioned fix** (`internal/extract/detectors.go` Message
   builder): "…use github.com/larsartmann/go-atomic-write (atomicwrite.Write/WriteVerified:
   temp+fsync+rename under a fingerprint check)". Also removed a latent bug: the clause
   "a crash mid-write tears the file" appeared TWICE in every composed finding (once in
   `Evidence`, once in the builder) — Evidence now carries only the observed fact.
2. **`stat-then-open` is call-aware** (`internal/extract/detectors_fn.go`, new
   `statThenAdvice` helper): write-shaped openers (`os.WriteFile`, `os.Create`,
   creating `os.OpenFile` via the existing `openFileCreates` classifier) get
   "…or write via github.com/larsartmann/go-atomic-write (its fingerprint check replaces
   the stat)"; read-shaped openers (`os.Open`, `os.ReadFile`, read-flag `os.OpenFile`)
   keep "open and handle the error instead" — go-atomic-write has no read face, so
   naming it there would fabricate a capability.
3. **Regression pin added** (`internal/extract/detectors_test.go`): the stat-then-open
   branch now asserts write-shape evidence contains `go-atomic-write` and read-shape
   evidence does not. This exists because goldens CANNOT catch this bug class (see d1).
4. **Goldens regenerated** (`cmd/io-surface/testdata/lint-{text,sarif}.golden`): 4
   mentions total; read-shape line byte-identical to before (verified in diff).
5. **README + CHANGELOG**: rule-table `stat-then-open` fix cell now mentions the library
   for writes (write-non-atomic row already did); `[Unreleased] > Changed` carries both
   message changes (user-visible SARIF text).
6. **Foreign gate reds triaged and the bounded ones fixed**:
   - `facts.cue` stale (manifest.go location drift from a concurrent session's refactor —
     NOT from my edits; detector files hold zero I/O sites): refreshed via
     `init --force` (diff reviewed first: pure location drift + header stamp, families
     unchanged, 17 sites before and after).
   - `INVENTORY.md` stale: re-embedded via `render --root . --doc … --lint` (the gate's
     own named fix); diff = the same foreign location drift.
   - `cadence` SHIFTED STRIKE ×2 (TODO_LIST rows #181/#179 — `~~ DONE … ~~` fragments in
     Evidence cells of OPEN rows, the documented purge trap): converted to house shape
     (Task cell struck, `🟢 DONE` status, verdict as plain prose) after verifying both
     verdicts on disk. Assert-guarded content-anchored edits, count==1 each.
   - `freshness` DRIFT ×1 (2026-11-22 report §f40, T27 re-score unharvested): harvested
     as TODO_LIST row 185.
   - `annotate` ×1 (evidence README stripped spaces around inline code): fixed ×2 spots.
7. **Final state**: self-gate exit 0, docs-gates 10/10 PASS, working tree clean (daemon
   committed all intermediate states).

## b) PARTIALLY DONE

1. **Review b13 ("README atomic-writes guidance")**: delivered as one rule-table cell
   edit, not the review's sketched dedicated guidance section. Probably sufficient —
   the finding messages themselves now carry the pointer everywhere users look.
2. **audit-all harvest**: flipped 64 → green by a concurrent session while I worked.
   Green is verified; the QUALITY of their 64 verdicts is not (see g3).
3. **Message-builder test coverage**: stat-then-open got a targeted pin; the
   write-non-atomic composed message is still only golden-pinned (no registry-level
   unit test). Same silent-regression hole, different rule.
4. **My gate-green claim for MY slice**: all code stages + 9/10 doc gates green before
   the concurrent harvest closed audit-all; I cannot claim credit for the tenth, and I
   did not re-verify the other four crush sessions didn't revert anything after my
   final run (tree was clean and gate exit 0 at that moment).

## c) NOT STARTED

1. **Release train**: `[Unreleased] > Changed` now holds user-visible message changes;
   no version bump, no tag, no CHANGELOG release-cut (protocol:
   `docs/release-protocol.md`; 0.x SemVer — 0.7.1 vs 0.8.0 is an owner call).
2. **OpenFile-creating stat-then-open fixture**: `statThenAdvice`'s third branch
   (`os.OpenFile` + `openFileCreates`) has NO fixture case in `testdata/detectors`
   (only WriteFile/ReadFile pairs exist). The classifier is shared with
   detectWriteNonAtomic (which does test OpenFile), but the stat-then-open path to it
   is untested.
3. **Pilot ripple (review b14)**: InboxClean + gogenfilter write-non-atomic sweeps with
   the library swap — owner-gated per D6.
4. **Review b15**: confirm the buildflow io-surface provider needs no pin bump
   (provider unchanged — verify, don't assume).
5. **Review b16**: FEATURES family-coverage row (third-party seams teachable via tables).
6. **Review b17**: AGENTS testing-patterns note (third-party teaching ritual worked example).
7. **Review b18**: err-dropped fixture for `atomicwrite.WriteIfChanged`.
8. **§7 FP re-samples**: stat-then-open (71 fleet hits) and io-in-loop severity ledgers
   stale per the 2026-11-22 report; `scripts/fp-sample.sh` exists.
9. **T27 post-fix health re-score** (harvested as TODO row 185; baseline 7.25/5.35).
10. **SARIF Description fields**: the rule registry's `Description` (SARIF rule
    descriptions) does not name go-atomic-write — only the per-finding Message does.

## d) TOTALLY FUCKED UP

1. **I shipped a silent no-op and the golden tool certified it.** First version of
   `statThenAdvice` compared the import path (`key == "os.WriteFile"`) — `key` is
   `"os"`, so the write branch never fired. The real sin: after
   `go test -run TestGolden -update` I read "6 lines changed" as success WITHOUT
   checking WHICH lines. `-update` regenerates whatever the binary emits — it is an
   auto-accepting recorder, not a test; it will happily pin the wrong output. I caught
   it only by grepping the live lint output. Fix landed, and the new detector-level pin
   exists precisely so this class cannot recur silently.
2. **Reached for `git restore` on the facts.cue stamp rewrite** — hook-blocked (rightly;
   destructive-class discard). The rewrite was my own mechanical `init --force` output,
   harmless to keep; the correct move was "leave it, daemon commits" and I knew that.
   One wasted step on a tool I've been blocked by before.
3. **Refreshed facts.cue while a foreign writer was mid-edit in the same file.** I
   reviewed the drift diff before refreshing (correct), but ran the first `init --force`
   BEFORE checking `pgrep -af "crush -y"` (4 live sessions) — my first refresh recorded
   a transient state (Validate at 542 vs the settled 518). The repo's own 2026-11-07
   multi-writer trap, applied late. Second refresh after a 20s stability probe landed
   clean; the other session's committed facts.cue turned out to already match the
   settled tree, so my noise was a header-stamp-only diff.

## e) WHAT WE SHOULD IMPROVE

1. **Content-verify every `-update`, never trust counts.** A regen tool that
   auto-accepts output certifies nothing; after every golden refresh, grep the diff
   for the EXPECTED new text. Candidate lesson for crush-config `references/lessons.md`
   (cross-project: applies to go-snaps, treefmt, any `-w`-style regen).
2. **`pgrep -af "crush -y"` BEFORE touching shared state** (TODO_LIST, facts.cue,
   anything manifest-adjacent). The AGENTS sharp edge exists; I applied it after the
   first wasted refresh, not before.
3. **Registry-level Message-builder pins for every rule whose advice names a library** —
   the composed finding surface needs expectations independent of auto-accepting goldens.
4. **Attribute gate failures before acting**: when a gate names a file I never touched,
   `git log -1 -- <file>` first — attribution would have framed the facts-fresh FAIL as
   foreign immediately and saved a refresh-into-a-moving-tree.
5. **Fix-should-name-the-fix should span the whole finding surface**: Message AND the
   SARIF Description (rule registry), or adopters reading rule docs miss the pointer.
6. **Anchor diffs to a sha when the daemon is live**: `git diff --stat` deltas between
   my verification steps shrank (6→2 lines) because the daemon COMMITTED, nearly
   misread as a revert. `git diff <known-sha>` removes the ambiguity.

## f) Up to 50 things we should get done next

(brainstorm per the skill's rule — a larger N is ROADMAP fuel, not a commitment list;
rows referencing `TODO #n` already live in TODO_LIST — do not double-enter them)

**Direct from this session:**
1. Cut the release (v0.8.0 or v0.7.1 — owner call): CHANGELOG `[Unreleased] > Changed`
   carries the user-visible message changes; follow `docs/release-protocol.md`.
2. Add an OpenFile-creating stat-then-open fixture case to `testdata/detectors` +
   refresh goldens — covers `statThenAdvice`'s third branch (only untested path).
3. Registry-level unit test for the write-non-atomic Message builder (mirror of the
   stat-then-open pin; closes the same golden-blind hole).
4. Name go-atomic-write in the write-non-atomic SARIF `Description` too (rule registry).
5. Audit the concurrent session's 64 audit-all harvest verdicts (I verified green, not
   their content — 10 reports' §f items got verdicts I never read).
6. Push both remotes (Forgejo + GitHub mirror) — the daemon commits, never pushes; HEAD
   has moved ~10 commits past the last human push.
7. Verify an `os.Open` read-shape stat-pair fixture exists in `testdata/detectors`
   (statOpeners includes os.Open; I confirmed ReadFile and WriteFile pairs, not Open).
8. Add one AGENTS.md conventions line: detector messages name go-atomic-write as the
   sanctioned write fix; read shapes deliberately excluded (no read face) — so future
   sessions don't re-derive the decision.
9. Rewrite the mangled paragraph at `docs/evidence/README.md` (~line 99: "…by one repo.
   30\` then hand adjudication…" — stray backtick, looks like a bad fp-sample splice;
   not gate-flagged, noticed and left).
10. Fix the pre-existing gopls `stringscut` hint in `isSeamSymbol`
    (`detectors_fn.go:242`, `strings.CutLast`) — hint-only, file I touched, low value.
11. Pilot ripple (review b14): sweep InboxClean + gogenfilter write-non-atomic hits with
    the swap (owner-gated per D6).
12. Review b15: verify the buildflow io-surface provider needs no description/pin bump.
13. Review b16: FEATURES family-coverage row ("third-party seams are teachable via
    tables — go-atomic-write landed").
14. Review b17: AGENTS testing-patterns note — third-party teaching ritual reference.
15. Review b18: err-dropped fixture for `atomicwrite.WriteIfChanged`.
16. §7 FP re-sample for stat-then-open (71 hits; ledger row dates to 2026-11-07).
17. §7 FP re-sample for io-in-loop (320+ hits per the 2026-11-22 report §f16).
18. T27 post-fix health re-score (TODO row 185; baseline 7.25/5.35 as-found).
19. Verify the SARIF parity test pins Description ↔ SARIF ruleDescription (if not, the
    Description edits in #4 need their own guard).
20. Post-release: re-run fleetscan to confirm rule volumes are unchanged (message prose
    cannot affect detection — assert it, don't assume).
21. Decide whether read-shaped stat-then-open should name the exact idiom
    (`os.Open` + `errors.Is(err, os.ErrNotExist)`) instead of the generic clause.
22. Sweep remaining detector messages for first-party-cure gaps (client-no-timeout,
    closer-missing, io-in-loop, tiny-buffer → nothing first-party today; document none).
23. README write-non-atomic row: lead the fix cell with go-atomic-write (currently DIY
    temp+rename first) to match the message's lead.
24. Consider a read-face sibling in go-atomic-write so read-shape findings can name a
    first-party fix too (separate repo, owner-gated; see g2).
25. Confirm `provider/` (toolsdk) surfaces rule IDs only — message prose changes must
    not ripple into provider consumers (stable-contract check).
26. Confirm the check-semantics doc needs no touch (detector messages are radar-face
    prose, not gate semantics — verify once, then stop thinking about it).

**Already parked in TODO_LIST (cited, not new):**
27. TODO row 185 (from this session's harvest): T27 re-score — same as #18 above.
28. TODO row 27: dnsblockd reverse mode in `check-io-surface.sh` + nix check; retire
    `tools/io-extract`.
29. TODO row 41: server-side push mirror Forgejo → GitHub (kills manual dual-push; #6
    is the manual stopgap).
30. TODO row 184: decide the two upload-only CI artifacts (lint SARIF artifact shape).
31. TODO row 143: root-cause the fleet tooling deployment pin refresh.
32. TODO row 133: go-finding capability request — run-level SARIF propertyBag.
33. TODO row 63: wire cmdguard-lint into CI once the lint module ships without replace.
34. TODO row 166: `.go-structure-linter.yaml` re-evaluation by 2027-02-11 (suppression
    expiry).
35. TODO row 167: archive `portfolio-io-insights.html` out of the repo root.
36. Review b4 (from 2026-11-07 review): ErrConcurrentModification branch test via
    read-func seam injection (AppendBaseline first).
37. Review b5: applyDoc seam test for concurrent modification.
38. Review b19: document in scaffold.go why `WriteIfChanged` is rejected for facts.cue
    refresh (audit commit line changes every run) — verify it is actually documented.
39. Keep the docs-gates ratchet discipline: audit_max stays 0, never raises (cadence
    currently healthy; the fleet default did the work this run).
40. Next `docs-gates purge` will collect the newly-struck rows 179/181 — verify the
    CHANGELOG purge entry carries full task text, not the fragment-only shape that hit
    6 open rows on 2026-11-21.
41. At release: prune `[Unreleased] > Added/Fixed` "Nothing yet." placeholders.
42. Verify the release protocol pointer (version const in `cmd/io-surface/main.go`)
    survived the foreign manifest.go refactor untouched (it was internal/manifest, so
    likely — verify at release time).
43. Archived status reports quoting the OLD message text: leave per annotate-only
    policy; add no rewrites.
44. DOMAIN_LANGUAGE.md detector-vocabulary line: confirm still accurate at release
    (it lists rule IDs, not message prose — expect no change).
45. Baseline discipline: this change added zero sites — assert no baseline growth
    happened in any concurrent session's manifest edits.
46. Schedule the next fleetscan re-baseline post-release (`scripts/fleetscan.sh`,
    outputs to docs/evidence/ per its provenance contract).
47. Evaluate whether any consumer width-parses finding text (goldens are internal;
    external consumers parse by rule ID — confirm on the pilots before release).
48. lessons.md candidate (crush-config, by commit): "content-verify regen output; an
    auto-accepting updater is not a test".
49. lessons.md candidate (crush-config, by commit): "pgrep concurrent writers before
    shared-state edits" — already an AGENTS sharp edge here; generalize only if it
    recurred in another repo.
50. After any future rule-severity promotion: re-check the message policy (severity and
    suggestion text travel together in the registry — one edit site, keep it that way).

## g) Questions I can NOT figure out myself

1. **Release cadence**: cut v0.8.0 now (the message changes are user-visible and the
   CHANGELOG is staged), or hold the train until the stat-then-open/io-in-loop §7 FP
   re-samples land so the release notes carry fresh severity evidence too?
2. **Read-face for go-atomic-write**: your quoted finding was `os.ReadFile`-shaped, and
   the library is write-only — do you want a read-safe sibling API there someday (so
   read-shape findings can name a first-party fix), or is stdlib `os.Open` +
   `errors.Is(err, os.ErrNotExist)` the accepted permanent answer for reads?
3. **The audit-all harvest I didn't do**: a concurrent session adjudicated 64 past-due
   §f items while this session ran — audit their verdicts (I can diff-replay the
   reports), or trust the green gate and move on?
