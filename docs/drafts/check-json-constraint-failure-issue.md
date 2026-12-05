> [!NOTE]
> This filing was drafted by GLM-5.4 via Crush from an AI-run investigation, not at my request. When the failure traces to an external report, that source is linked in the body.
>
> - [ ] MANUALLY REVIEWED by `@Lars Artmann` at `[<date-time>]`

## Problem

`--json` is meant to hold for every gate outcome. `runCheck` says so (`cmd/io-surface/commands.go:117-119` at `3f5cc203`):

```go
// A manifest that fails validation is not gated — it must be fixed — but
// the caller still gets a full report, so --json holds for every gate
// outcome and the exit-code decision happens after emission, uniformly.
```

That holds for the failures `m.Validate()` reports. It does not hold for the other failure class: a manifest whose `disciplines.cue` rules fire is rejected inside `manifest.Load` (`internal/manifest/manifest.go:274-281`, `constraintError` wrapping `ErrConstraints`), and `runCheck` returns that error before the emission switch (`commands.go:112-115`). No report exists at that point, so stdout stays empty and the text goes to stderr.

`TestRunCheck_ValidationFailureEmitsJSON` (`cmd/io-surface/main_test.go:89`) covers only the first class (it removes `schema.cue`).

## Repro (v0.7.0 at `3f5cc203`, Go 1.27.3)

dnsblockd's committed manifest at `76a5445125e3`, with the `claims` block of ONE site (`internal/server.atomicWriteFile`) deleted:

```text
$ io-surface check --root dnsblockd --json > out.json 2> err.txt; echo "exit=$? stdout=$(wc -c < out.json) stderr=$(wc -c < err.txt)"
exit=2 stdout=0 stderr=514

$ cat err.txt
ERROR
Manifest constraints failed in dnsblockd/docs/architecture/io-surface — 2 constraint violation(s):
 - internal/server.atomicWriteFile: raw file-write without the atomic-write discipline (declare discipline, or record an exception) (at violations[0])
 - internal/server.atomicWriteFile: no claims.resource — every site must say what it touches (at violations[1]).
```

Same for `--format json`. The exit is 2, not the 1 the `check` help text promises for error findings (`cmd/io-surface/main.go:67`).

## Ask

- [ ] a constraints failure becomes a report: one finding per violation (id + message), rule `io-surface/manifest-validation`, error severity
- [ ] `--json`, `--format json` and `--format sarif` emit it on stdout; exit 1
- [ ] `TestRunCheck_ValidationFailureEmitsJSON` gains a fixture whose `disciplines.cue` fires

💘 Generated with Crush
