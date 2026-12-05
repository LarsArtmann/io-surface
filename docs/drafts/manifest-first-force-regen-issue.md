## Problem

`init --force` never reads the manifest it refreshes. `runInit` extracts the tree from scratch and hands the result straight to the writer (`cmd/io-surface/commands.go:191-204` at `3f5cc203`):

```go
sites, err := extract.Extract(root.Root, extract.Options{Dirs: dirs, Ignore: parseGlobs(root.Ignore)})
// ...
dir, err := scaffold.Write(root.Root, sites, time.Now().UTC().Format("2006-01-02"), flags.Force)
```

`factsCUE` renders only what extraction found (location, family, `facts.call`, `facts.testinfra`) and stamps `enforcement: "gate"` plus the scaffold-default `scope:` on every write (`internal/scaffold/scaffold.go:90-153`). Whatever the committed manifest declares beyond that is not carried over.

| declared in the manifest                                    | after `init --force`                    |
| ----------------------------------------------------------- | --------------------------------------- |
| site with `extractable: false`                              | gone                                    |
| declared site the extractor does not see (not marked blind) | gone                                    |
| inline `claims` block                                       | gone                                    |
| own `scope:`                                                | overridden, conflicts under unification |

## Repro (v0.7.0 at `3f5cc203`, Go 1.27.3)

A `git archive HEAD` copy of dnsblockd at `76a5445125e3`, the pilot with the richest manifest:

```text
$ io-surface check --root dnsblockd
io-surface: 152 declared, 122 extracted (50 resolved, 72 token), 0 baselined — 0 errors, 0 warnings, 15 infos

$ io-surface init --root dnsblockd --force
io-surface: wrote dnsblockd/docs/architecture/io-surface (122 sites, 10 families)

$ io-surface check --root dnsblockd
Manifest constraints failed in dnsblockd/docs/architecture/io-surface: scope.in.0: conflicting values
"file system (reads, writes, embeds)" and "file system reads/writes" (and 1 more errors) — 120 constraint violation(s)
```

|                      | committed | after `init --force`                                     |
| -------------------- | --------- | -------------------------------------------------------- |
| site entries         | 152       | 113                                                      |
| `extractable: false` | 33        | 0                                                        |
| inline `claims`      | 152       | 0                                                        |
| `cue vet`            | exit 0    | exit 1 (`scope.in: incompatible list lengths (8 and 9)`) |

The 39 dropped entries are the 33 sites marked `extractable: false` plus 6 more the fleet extractor does not see, the `extraction-blind` infos of the first run: `internal/dns.Server.recoverCacheFromPeer`, `internal/dns.Server.refreshOneURL`, `internal/journal.New`, `internal/middleware.generateNonce`, `internal/server.dnsQueryObserver.dispatchTrackCommand`, `internal/tracking.Middleware.trackRequest`. The 120 violations are what the stripped `claims` leave behind: 113 x `no claims.resource — every site must say what it touches`, 7 x `raw file-write without the atomic-write discipline`.

On the same tree, dnsblockd's own `tools/io-extract -mode emit` reproduces the committed `facts.cue` byte-for-byte, because it seeds from the manifest. That fork is the workaround this replaces.

## Ask

`init --force` seeds from the existing manifest instead of the bare extraction:

- [ ] an extracted site: refresh `location` and `facts.call`, keep every other declared field (family, `extractable`, `claims`)
- [ ] a declared site with nothing extracted stays as declared, marked or not
- [ ] `scope:` is not written when another file in the package declares one; same for `enforcement:`
- [ ] `claims.cue`, `baseline.cue`, `schema.cue` stay untouched, as today

## To verify

Round-trip on the dnsblockd manifest: `init --force` then `check` exits 0 with 152 declared preserved, and `git diff` shows location-only changes. Fixture test: one blind site and a custom `scope` survive a forced refresh.

Tracked as `TODO_LIST.md` #27 (BLOCKED upstream). `docs/planning/2026-11-15_dnsblockd-manifest-first-regen-packet.md` asked for the A/B/C call; this issue is option A (its recommendation, T24 in the 2026-11-22 plan).

💘 Generated with Crush
