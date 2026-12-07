# Roadmap

> Long-term direction and raw ideas. Items here are NOT actionable tasks.
> When an idea is refined into bounded work, it moves to TODO_LIST.md.

## Themes

### 1. Prove the tool where it was born (adoption before features)

The gate has teeth, but a manifest that is not gated rots. Until real repos
block on it, io-surface is a very good documentation linter.

- Wire the gate into the pilot repos (dnsblockd reverse gate + Nix check —
  the reverse gate unblocks through GitHub issue #5, manifest-first
  `init --force`; InboxClean CI) and retire the duplicate extractor there
- One honest pass over dnsblockd's hand-ported manifest (regenerate facts,
  re-port the prose into claims)
- BuildFlow provider registration so `./bin/dev` runs the gate fleet-wide
- Register the repo in the fleet inventory (`meta` / stack-selection)
- Publish a real family distribution from ~10 daemon repos

### 2. Consumer outputs that justify keeping the manifest alive

Detection works; the reason for a second repo to keep the manifest alive does
not exist yet. Cheapest fix first.

- systemd hardening generator: `ReadWritePaths`/`ReadOnlyPaths`/`ProtectSystem`
  derived from `file-write`/`file-read`; `RestrictAddressFamilies` from
  `listener`/`outbound`/`ipc-subprocess`; diff against the live unit (evo-x2,
  read-only)
- Published `io-surface.json` + JSON Schema export, freshness-gated
- `io-surface diff a.cue b.cue` → release-note changelogs
- `io-surface explain <id>`: family, calls, claims, what would change the verdict
- D2 diagram rendering (families → containers, sites → nodes)
- Test-gap map: durable `file-write` sites ↔ crash-recovery tests (the v1.2
  `durability` field and the `write-non-atomic` detector are this theme's data
  source: `durable` write sites without a temp+rename are the test-gap list —
  see README's write-non-atomic rule card for the decided semantics)
- Baseline burn-down section in `render` (count, oldest entry, age)
- Lint-summary count of closer-missing findings dropped by `claims.ownership`
  (how often the caller/helper hand-off policy actually absorbs a finding)
- The errorfamily code in `--format json` failure outputs

### 3. Raise the extraction ceiling

Candidate: `render --format json` (inventory as data).

Consumer side of this theme: standing idea from the cmdguard-adoption
sprint (2026-11-06, row 18) — queued behind the lint face's JSON, which
already covers the machine-readable need for findings; render-as-data waits
for a consumer that wants the inventory itself as JSON.

Every "complete inventory" claim is bounded by what resolved imports can see
(the token tier is 67% of dnsblockd's sites). Either add the precise tier or
stop calling the inventory complete.

- Opt-in `--precise` tier using `golang.org/x/tools/go/packages` (boundary
  recorded in Theme 5: the v0.3.0 detector layer consumes resolved-tier AST
  captures only — precise stays this theme's own track)
- Confidence distribution visible in every report (the `extract --stats`
  histogram shipped 2026-11-15; per-site confidence is still not extracted)
- `manifest.LoadOptions.SkipConstraints` so `render` can show the inventory
  of a violating manifest (today every non-check caller of `manifest.Load`
  still dies at load)
- Per-site (not per-function) error-coding audit

(Shipped out of this theme: seams declared as data — manifest `via` values
override the built-in table, TODO 20 — and cross-package seams, TODO 21,
both 2026-11-06.)

### 4. Unified I/O insights: sites (hermetic) × reachability (Capslock)

Decision record for the io-surface × Capslock unification (plan:
`docs/planning/2026-11-06_06-02_unified-io-insights-pareto-plan.md`; evidence:
`docs/status/archived/2026-11-06_06-45_capslock-v034-blind-spot-run.md`). io-surface
answers **where** I/O sits — per-call-site, hermetic, error-tier. Capslock
answers **what is reachable** — SSA callgraph through dependencies, transitive,
noisy. The unified project keeps ONE manifest with TWO fact classes: `sites`
(where, declared, gateable) and `capabilities` (pkg → reachable capability set,
advisory). Claims justify both — including I/O that hides behind wrappers, the
hole neither engine fills alone.

Landing sequence: pinned external capslock binary (CI-only + local dev shells,
never imported) → `io-surface absorb` ingests its JSON → manifest gains a
closed-enum `capabilities` section (schema v1.1) → advisory rules
`shadow-capability` (capability with zero declared sites, not baselined) and
`capability-drift` (absorbed set ≠ committed set) → GitHub-only CI job keeps
the facts fresh. Every graph-tier finding starts info/warning and never exits 1;
promotion to gate goes through an explicit `enforcement` policy decision.
Landed 2026-11-22 (unreleased until v0.8.0): `absorb` ingests the capslock
JSON, the scaffold writes `capabilities.cue`, the `shadow-capability` rule
fires, and advisory drift reports via `absorb --check`.

Deliberately NOT this theme: embedding capslock's analyzer (unstable internal
API, heavyweight deps would break hermeticity), and a dashboard (render stays
markdown). The first blind-spot run validated the shape: 10/11 real direct
sinks were already declared by the hermetic extractor; the false-positive
classes observed (phantom NETWORK edges from SSA conflation) are exactly why
the capability tier must be advisory.

Note the boundary with Theme 3: `--precise` would add _in-tree type facts_ to
the hermetic extractor; Capslock adds _transitive reachability including
dependencies_ from an external engine. Different economics, different trust
tiers, different tools — neither subsumes the other.

### 5. Detector composition boundary + SARIF policy (ADR, T24)

Decision record for how the io-bug-radar detector layer composes with heavier
analyzers, and when SARIF output reaches a consumer (plan
`docs/planning/2026-11-07_05-02_io-bug-radar-pareto-plan.md` T24; evidence:
`docs/status/2026-11-07_08-08_io-bug-radar-p0-p2-detectors-fleet-proven.md`).

**Considered:**

1. **golangci-lint plugin / focus-filter** — surface detector findings through
   golangci's pipeline. Costs: an interlock dependency on the fleet's
   golangci versions, a plugin build per version matrix, and zero new
   information (the findings already exist as SARIF). Rejected.
2. **Audit module** (go-finding consumer reading io-surface SARIF) — viable
   later, but today there is no audit-module deployment to feed; building the
   bridge before the consumer is YAGNI. Deferred.
3. **Standalone CLI + SARIF as THE integration contract** (chosen, and what
   v0.3.0 shipped): `io-surface lint --format sarif` emits stable rule IDs
   (`io-surface/err-dropped`, …), confidence 1.0, severities from the
   evidence-gated registry. Any consumer (LSP, go-finding pipeline, code
   scanning) integrates without io-surface caring. The Theme 3 `--precise`
   boundary stays untouched: detectors are AST-pattern observations on
   already-resolved call sites; type-fact work remains Theme 3's own track.

**SARIF upload policy (unblocks TODO #61):** upload findings to a
code-scanning-style consumer only for rules promoted ABOVE info (T17 bar:
FP≈0 on the fleet run). Until then, SARIF goes to CI artifacts, not gates —
an info-severity flood in a scanning UI trains people to ignore the UI. The
promotion evidence table in the status report is the gate for flipping any
rule: today, zero rules qualify, so the policy resolves to "artifact-only"
for every current rule. Revisit per rule, not per release.

**Owner decision recorded:** standalone + artifact-only now; audit-module
bridge deferred until a consumer exists; golangci composition rejected.

## Open questions (owner decisions, not tasks)

- **Q1 — which repo gets the first _blocking_ gate?** dnsblockd has the richest
  manifest but was lock-held; InboxClean is free but claim-less (a smoke test,
  not a proof). (Birth report §g-Q1)
  - **Decision recorded 2026-11-08 (owner, N19 batch): InboxClean takes the
    first blocking gate** — free now and already on the v1.2 schema; a
    claim-ful smoke gate is the right first enforcement target. dnsblockd
    enforces after its owner diff review (3 claim-conflicts + 21 UNREVIEWED
    fills from the mechanical port); go-taskqueue onboards advisory-first.
    **Executed 2026-11-08:** InboxClean already declares
    `enforcement: "gate"` (errors block CI structurally — no --enforce flag
    needed); the ratification landed as the pin upgrade to v0.5.1
    (InboxClean commit `7147b75c`, `.github/workflows/ci.yml`), removing the
    retraction-warning version from the fleet's first blocking gate.
- **Q2 — flake now, or stay Go-module-only until a second repo gates on it?**
  A flake buys `nix build` + sandbox-native gating and costs a row in the
  fleet's pin matrix. GitHub CI already satisfies "own CI so it can't rot"
  for the tool itself. (Birth report §g-Q2)
  - **Decision recorded 2026-11-08 (owner, N19 batch): flake NOW.** Scope: a
    minimal flake (build + tests + the self-hosting gate), hermetic by the
    extractor's design. Cost accepted: the pin-matrix row.
    **Implemented 2026-11-08:** fleet `go-standard` module (go_1_27,
    linux-only, proxyVendor); verified `nix build .#io-surface` and
    `nix run .# -- check --root .` → 0 errors (the sandbox-native gate the
    extractor was designed for). Quality gates stay BuildFlow's — the flake
    owns distribution only.
- **Q3 — may the weak (heuristic) tier ever fail a build, or is it advisory
  forever?** Opt-in `--strict-weak` per repo is the compromise candidate; this
  is a false-positive-budget policy call. (Birth report §g-Q3) For the
  DETECTOR tier the answer already shipped (D3/D4, v0.3.0): token-tier sites
  never produce detector findings structurally, and every rule ships at info
  with fleet-evidence-gated promotion (Theme 5's SARIF policy keys off the
  same promotion bar).
  - **Decision recorded 2026-11-08 (owner, N19 batch): build `--strict-weak`.**
    The structural guarantee holds by default (token tier advisory forever);
    a repo that passes the flag opts in and gets weak-tier undeclared sites
    as errors. The false-positive budget moves to the adopting repo, not
    the tool. **Implemented 2026-11-08:** `check --strict-weak`
    (`Options.StrictWeak`, one severity flip in the pairing pass); verified
    by `TestRun_StrictWeakEscalates` (`go test ./internal/check
    -run TestRun_StrictWeakEscalates`) — default run stays non-failing,
    escalated run fails with identical finding count.
- **Q4 — purge the ~67 MB binary blobs from git history, or keep them?** The
  auto-commit daemon committed a compiled `cmd/io-surface/io-surface` twice
  (blobs of 35,180,278 and 35,181,139 bytes, commits `05874f3` / `e15bf62`,
  2026-11-06 05:10/05:13). The forward leak is closed: untracked + gitignored
  (`/cmd/io-surface/io-surface`, `/bin/`), rebuild-proven. Tagged `v0.1.0`
  predates the blobs, so tagged module zips are clean; but `@latest`/`@master`
  resolves to HEAD, and a tracked 35 MB file ships in every proxy zip of
  master. **Purge:** `git filter-repo --invert-paths --path
  cmd/io-surface/io-surface` — rewrites every SHA from `05874f3` onward,
  requires force-push to both remotes and fresh clones everywhere; status
  reports citing those SHAs go stale. **Keep:** ~67 MB one-time clone cost,
  zero SHA breakage, but every zip of master carries the binary forever.
  - **Decision recorded 2026-11-08 (owner, N19 batch): PURGE now** —
    force-push explicitly approved. Accepted costs: proxy-cached zips for
    already-published versions (v0.2.0, v0.4.0, v0.5.0) are immutable and
    retain the blob (the first post-purge tag gives `@latest` a clean zip);
    archived status reports citing pre-purge SHAs stay stale by design.
- **Q5 — do Capslock's runtime-power capabilities ever become first-class
  vocabulary, or stay out-of-scope forever?** The blind-spot run showed
  REFLECT / RUNTIME / SYSTEM_CALLS / UNSAFE_POINTER / OPERATING_SYSTEM /
  READ_SYSTEM_STATE / MODIFY_SYSTEM_STATE reach into every package
  transitively — noise as per-site disciplines, but real information as
  package-level reachability. Deciding "new discipline = schema version bump"
  (taxonomy freeze applies) vs "permanently out-of-scope" gates whether
  `absorb` stores or drops them. First-class would also answer MODIFY/READ
  _SYSTEM_STATE for systemd-hardening consumers (Theme 2).
  - **Decision recorded 2026-11-08 (owner, via session question batch):
    FIRST-CLASS — the runtime-power set joins as package-level vocabulary in
    a schema-v1.3 session.** Scope: `absorb` stores them as package-level
    facts (never per-site disciplines — the transitive-everywhere noise
    class stays out of the site contract); the shadow-capability rule may
    gain advisory direct-edge tiers for them. Cost accepted: schema version
    bump + taxonomy-freeze process (the #CapabilityName enum and the
    `internal/capability` mapping grow together, same train as Q6's
    ownership field — one v1.3 session can carry both).
    **Implemented 2026-11-22 (combined v1.3 train, unreleased until
    v0.8.0):** `absorb` stores the seven runtime-power names as package-level
    facts, `#CapabilityName` in `internal/scaffold/schema.cue` is a closed
    ten, and the advisory rule `runtime-power-direct` (info,
    baseline-suppressible, never gate-failing) is the 16th gate rule
    (`internal/check/check.go`).
- **Q6 (ADR, superb plan T18) — should claims grow an `ownership` field
  (v1.3) so `closer-missing` understands handle hand-off?** The closer-missing
  detector already suppresses the obvious transfer shapes (passing the handle
  into a call, storing it), but the fleet triage shows the remaining FP class
  is _semantic_ ownership the AST cannot see: a handle returned to a
  registry, a body handed to a streaming decoder, a connection owned by a
  pool. Proposed vocabulary — `claims.ownership: "self" | "caller" |
  "helper"` — with per-rule semantics:
  - `self` (default): this function must close it (current behavior).
  - `caller`: the function deliberately hands the handle to its caller;
    closer-missing drops the finding when the handle is returned or stored.
  - `helper`: a named helper owns closing (e.g. `defer util.Drain(b)`); the
    claim names the helper, and closer-missing drops findings on sites whose
    handle reaches that helper call.
  - **Schema impact (D7 gate):** one optional enum field on claims — a v1.3
    bump with additive defaults (absent = `self`), no site-shape change, no
    family change. v1/v1.2 manifests load unchanged.
  - **FP mapping:** the closer-missing FP classes from the fleet runs map
    1:1 — cache stores → `caller`, pool hand-off → `helper`, long-lived
    session handles → `caller`. The suppression directive stays the
    fine-grained tool for one-off sites; ownership is the _policy_ tool for
    a class of sites.
  - **Decision recorded 2026-11-08 (owner):** v1.3 scope RATIFIED —
    `claims.ownership: "self" | "caller" | "helper"` as designed, additive
    default-on-absent, helper-naming mechanism included.
    **Implemented 2026-11-22 in the same combined v1.3 train as Q5
    (unreleased until v0.8.0; final semantics owner-decided 2026-12-06):**
    a `caller` claim drops the closer-missing finding only when the AST sees
    the handle returned or stored, otherwise the finding stays and names the
    uncovered claim; a `helper` claim drops it only when the named helper is
    really called in the function.
  - **Session shape ratified 2026-11-08 (owner, N19 batch): ONE combined
    v1.3 train** carrying both scopes (runtime-power capabilities +
    claims.ownership).

## Non-goals

Things we are deliberately NOT pursuing and why:

- **Benchmark suite / perf gate:** load-sensitive numbers must never share an
  exit code with a deterministic gate. Separate tool, separate economics.
- **Auto-fixer:** disciplines classify; they never rewrite code.
- **Dashboard:** the manifest is data; render it however you like.
- **Multi-language extractors (today):** the taxonomy and manifest contract
  generalize; the extractor is Go-first. Revisit on a real demand signal.
