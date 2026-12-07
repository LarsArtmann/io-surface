Fixed in 0738352: a constraints failure is now a report, one `io-surface/manifest-validation` error finding per violation, on stdout for `--json`, `--format json` and `--format sarif`, exit 1 instead of 2.

Pinned by `TestRunCheck_ConstraintFailureEmitsReport` (text, json, sarif); the old error text is byte-identical for render/absorb/baseline add.

Closing as fixed.
