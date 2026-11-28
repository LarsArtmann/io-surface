# io-surface Promotion Policy v1 (RATIFIED)

**Created:** 2026-11-07 (superb-verification plan T1)
**Status:** ✅ RATIFIED 2026-11-08 — numbers stand as written (Ratification §8
below); future amendments go through the owner editing §3/§4 directly.
No promotion has happened under this policy yet (the ledger in §9 shows zero
qualifying rules); promotion tasks may prepare evidence, and the first flip
that meets the gates may now execute without a further owner gate.
**Applies to:** detector rules emitted by `io-surface lint` (all currently
`info`), not to manifest gate rules (`internal/check`) — those are already
error-severity by manifest contract.

---

## 1. Why a policy

Severity is currently a judgment call ("FP≈0"), which is a vibe, not a bar.
This policy turns promotion into an evidence transaction: a rule earns
`warning` or `error` by **published numbers**, and loses severity the same way.
The numbers below are proposed by the superb-verification plan; the owner owns
their final values.

## 2. Vocabulary

- **Verified finding** — a lint hit where a human read the file + context and
  confirmed the flagged code exhibits the rule's bug class (the rule is right
  that something worth looking at is there). Documentation and code examples
  (`testdata/`, docs snippets) do not count.
- **FP (false positive)** — a lint hit where the flagged code is correct as
  written; firing is noise for that site.
- **Evidence run** — one fleet scan (`scripts/fleetscan.sh`) plus the manual
  verification sample taken from it, recorded in `docs/evidence/` and the
  current evidence status report.
- **Sample size N** — verified findings + FPs hand-checked for that rule in the
  evidence run. The rule's **FP rate** = FPs / N.

## 3. Promotion to `warning`

A rule promotes `info` → `warning` when **all** hold, measured on its most
recent evidence run:

| #  | Gate         | Threshold                                               | Rationale                                                                  |
| -- | ------------ | ------------------------------------------------------- | -------------------------------------------------------------------------- |
| W1 | Volume       | ≥ 30 verified findings fleet-wide                       | below this, the rate estimate is too noisy to trust                        |
| W2 | Precision    | FP rate < 5% over the sample                            | warning is the "fix this soon" tier; noise budget is small but nonzero     |
| W3 | Self-gate    | `io-surface lint --root . --enforce` green on this repo | the rule must not fail the tool's own tree before it may nag anyone else's |
| W4 | Sample floor | N ≥ 30 for the rule (verified + FP combined)            | 30 is the minimum for a 5% rate to mean anything                           |

## 4. Promotion to `error`

A rule promotes `warning` → `error` (or `info` → `error` for an exceptional
rule backed by claims) when **all** hold:

| #  | Gate              | Threshold                                                                                                                                             | Rationale                                                                                       |
| -- | ----------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------- |
| E1 | Precision         | FP rate < 1% over the sample (0 FPs in N ≥ 100 preferred; N ≥ 30 with 0 FPs acceptable at first promotion)                                            | error fails builds; the bar is near-perfection                                                  |
| E2 | Claims backing    | the rule's bug class is declared in at least one pilot repo's `claims.cue` with `criticality: "critical"` (or the owner grants an explicit exception) | error severity means "this class is unacceptable here"; the claims system is how a repo says so |
| E3 | Self-gate         | W3 holds (self-gate green under `--enforce`)                                                                                                          |                                                                                                 |
| E4 | Real-bug evidence | ≥ 1 confirmed real production bug found by this rule (existence proof that the class bites)                                                           | e.g. closer-missing: InboxClean pdf.go fd leak                                                  |

## 5. De-promotion (the path back down)

Severity is rented, not owned. A rule demotes one tier when any of:

- **FP regression:** in any later evidence run with N ≥ 30, its FP rate exceeds
  its tier's ceiling (warning: 5%, error: 1%).
- **Trust failure:** the owner or a pilot user reports an FP class the rule
  cards do not document, and the class is confirmed by a sample.
- **Mechanism:** demotion is a one-line severity change in the rule metadata +
  CHANGELOG entry + rule card note; it does **not** require removing the rule.
- **Who decides:** demotion is automatic-on-evidence (the next evidence run
  that violates the ceiling triggers it in the same session); the owner can
  demote any rule at any time without evidence (judgment outranks numbers).

## 6. Per-rule vs whole-suite

**Decision: per-rule.** Each rule promotes on its own evidence. Rationale: the
suite's rules have wildly different FP profiles (fleet scan: err-dropped 11
hits vs io-in-loop 349); a whole-suite gate would let the worst rule hold the
best hostage and let a strong rule ride on weak neighbors. The suite as a
whole has exactly one shared gate: W3/E3 (self-gate green under `--enforce`).

## 7. Cadence

- Every rule-changing task re-runs the fleet scan (plan D4) — that evidence
  run is the input for any promotion decision made that session.
- A standing re-verification: before any promotion, the rule's FP classes are
  re-sampled (N ≥ 30) from the **current** ruleset, not inherited from older
  runs.

## 8. Ratification

**Owner decision required (open question 2, carried since 2026-11-07):** do the
thresholds above stand as written?

- [x] Ratified as-is — `Lars Artmann, 2026-11-08`
- [ ] Amended — owner edits the tables in §3/§4 directly and initials here.

Until one of those boxes is checked: **no rule promotes**, regardless of what
the evidence says. Promotion tasks may _prepare_ (gather evidence, fill the
table in §9), but the severity flip is owner-gated.

## 9. Standing promotion ledger

| Rule              | Current | Evidence run                                                      | N           | FPs                  | FP rate          | Verdict under this policy                                                                                                                                                                                                                                                                   |
| ----------------- | ------- | ----------------------------------------------------------------- | ----------- | -------------------- | ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| err-dropped       | info    | 2026-11-07 fleet                                                  | 11          | ~2 (post-carve)      | ~18%*            | stays info (W1 volume unmet)                                                                                                                                                                                                                                                                |
| closer-missing    | info    | 2026-11-07 pilots                                                 | 2           | 0                    | 0% (N too small) | stays info (W1/W4 unmet)                                                                                                                                                                                                                                                                    |
| ctx-dropped       | info    | 2026-11-07 fleet                                                  | 3           | 3 (force-kill class) | 100%*            | stays info (W1/W2 unmet)                                                                                                                                                                                                                                                                    |
| defer-in-loop     | info    | 2026-11-07 fleet                                                  | 1           | 0                    | 0% (N too small) | stays info (W1/W4 unmet)                                                                                                                                                                                                                                                                    |
| client-no-timeout | info    | 2026-11-07 T3 protocol                                            | 13          | 10                   | 76.9%            | stays info (W2 unmet; classes: test harnesses, documented ctx-deadline/stream designs, one post-construction Timeout assignment)                                                                                                                                                            |
| stat-then-open    | info    | 2026-11-07 T3 protocol                                            | 30          | 17                   | 56.7%            | stays info (W2 unmet; dominant class: redundant existence pre-checks)                                                                                                                                                                                                                       |
| io-in-loop        | info    | 2026-11-07 fleet                                                  | 351         | 3/3 sampled FP       | TBD              | refinement first (T16)                                                                                                                                                                                                                                                                      |
| write-non-atomic  | info    | 2026-11-22 fp-sample (fp-sample.sh, first §7-compliant re-sample) | 30          | 27                   | 90%              | stays info (W2 grossly unmet; fresh N=30 supersedes the 2026-11-07 16.7%: dominant FP classes are adapter write-through contracts, setup scaffolding, cache/derived sidecars, test tooling; 3 verified = persistent stores without temp+rename — Cyberdom memory ×2, DiscordSync blobstore) |
| tiny-buffer       | info    | 2026-11-07 fleet (0 hits) + mutation corpus                       | 10 mutators | 0                    | recall 100%      | stays info (preventive value)                                                                                                                                                                                                                                                               |

\* small-N rates are estimates; the ledger keeps them only for trend
visibility, never for a decision on their own (W4 blocks that).

**W3 self-gate status (2026-11-08, N21.3):** GREEN —
`io-surface lint --root . --enforce` exits 0 (17 sites, 17 resolved, 0 token,
0 findings) on the post-M10/M11 ruleset (`.Listen`/`.ListenPacket` token-tier
entries + site-level ignore directives).

**Re-scan owed (2026-11-08, N21.1 — plan for the next evidence run):** the
M10/M11 rule changes (new token-tier entries; ignore-directive suppression)
shift fleet numbers, so the 2026-11-07 ledger rows above are stale for
trend purposes. Re-scan protocol: `./scripts/fleetscan.sh
docs/evidence/fleetscan-2026-11-XX.json` (pma discovery → per-repo v0.5.0
lint JSON → aggregate; committed outputs live in docs/evidence/, never
/tmp). Expected shifts to verify: io-in-loop volume (go-taskqueue alone went
37 → 53 findings under the final ruleset), write-non-atomic classes after
the durability modulation, and the first ignore-directive suppression counts
(the self-tree carries 2+). When it runs, refresh the N/FP columns above and
re-sample FP classes N ≥ 30 per §7 before any promotion decision.

**Re-scan RUN (2026-11-15, v0.5.1 binary — `docs/evidence/fleetscan-2026-11-15.json`):**
170 repos scanned (fleet grew 160 → 170), 115 with findings (was 91; the #157
`--dirs .` silent-zero fix unlocked previously unscanned root-package repos).
Volumes (vs 2026-11-07): write-non-atomic 340 → **412** (76 → 99 repos),
io-in-loop 351 → **320** across MORE repos (62 → 67 — per-repo density down;
the T16 refinement held as the fleet grew), stat-then-open 50 → **71**
(29 → 40), err-dropped 11 → **28** (17 of 28 concentrate in `template-readme`
— a cluster, not a fleet trend), client-no-timeout 13 → 12, ctx-dropped 3 → 5,
defer-in-loop 1 → 1. The FP columns in the ledger above are still the
2026-11-07 samples — this run refreshes N/volume only; a §7-compliant N ≥ 30
re-sample per rule is owed before any severity decision. **Verdict: nothing
promotes** — the D4 bar (FP ≈ 0) is unmet by every rule and the volume trends
move away from it, not toward it. Scan-hygiene note: `discordsync` and
`DiscordSync` appear as two discovery entries with identical site counts
(294) — verify whether pma double-lists a case-variant path before the next
run treats them as distinct repos.

The ledger is updated by every evidence run. It is the single table the owner
reads to see whether anything _could_ promote.
