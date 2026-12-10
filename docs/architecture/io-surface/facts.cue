// facts.cue — extracted from code by `io-surface init`.
//
// Mechanical file: regenerate with `io-surface init --force` after an
// I/O-adding change; never hand-edit locations. Judgment lives in claims.cue.
package io_surface

audit: {
	commit: "5edb98f-dirty"
	date:   "2026-12-10"
	claims: 27
	method: "io-surface extract (AST, stdlib-only)"
}

enforcement: "gate"

scope: {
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
	"cmd/io-surface.applyDoc": {
		location: [
			"cmd/io-surface/commands.go:374",
		]
		family: "file-read"
		facts: {
			call: ["os.ReadFile"]
		}
	}
	"cmd/io-surface.runAbsorb": {
		location: [
			"cmd/io-surface/commands.go:237",
			"cmd/io-surface/commands.go:266",
		]
		family: "file-write"
		facts: {
			call: ["atomicwrite.WriteWithPerm", "os.ReadFile"]
		}
	}
	"cmd/io-surface.runRender": {
		location: [
			"cmd/io-surface/commands.go:338",
		]
		family: "file-write"
		facts: {
			call: ["atomicwrite.WriteWithPerm"]
		}
	}
	"cmd/io-surface.writeDocVerified": {
		location: [
			"cmd/io-surface/commands.go:359",
		]
		family: "file-write"
		facts: {
			call: ["atomicwrite.WriteVerified"]
		}
	}
	"internal/absorb.ModulePath": {
		location: [
			"internal/absorb/absorb.go:80",
		]
		family: "file-read"
		facts: {
			call: ["os.ReadFile"]
		}
	}
	"internal/absorb.gitHead": {
		location: [
			"internal/absorb/absorb.go:167",
			"internal/absorb/absorb.go:174",
		]
		family: "ipc-subprocess"
		facts: {
			call: ["exec.Command"]
		}
	}
	"internal/check.symbolVisible": {
		location: [
			"internal/check/location.go:29",
		]
		family: "file-read"
		facts: {
			call: ["os.ReadFile"]
		}
	}
	"internal/extract.extractor.collectSeamDecl": {
		location: [
			"internal/extract/extract.go:171",
		]
		family: "file-read"
		facts: {
			call: ["os.ReadFile"]
		}
	}
	"internal/extract.extractor.parseFile": {
		location: [
			"internal/extract/extract.go:234",
		]
		family: "file-read"
		facts: {
			call: ["os.ReadFile"]
		}
	}
	"internal/extract.extractor.walk": {
		location: [
			"internal/extract/extract.go:94",
		]
		family: "file-read"
		facts: {
			call: ["filepath.Walk"]
		}
	}
	"internal/extract.runExtract": {
		location: [
			"internal/extract/tables.go:104",
			"internal/extract/tables.go:115",
		]
		family: "file-read"
		facts: {
			call: ["os.Stat"]
		}
	}
	"internal/manifest.AppendBaseline": {
		location: [
			"internal/manifest/baseline_write.go:41",
			"internal/manifest/baseline_write.go:62",
		]
		family: "file-write"
		facts: {
			call: ["atomicwrite.WriteVerified", "os.ReadFile"]
		}
	}
	"internal/manifest.Load": {
		location: [
			"internal/manifest/manifest.go:257",
		]
		family: "file-read"
		facts: {
			call: ["os.Stat"]
		}
	}
	"internal/manifest.Manifest.Validate": {
		location: [
			"internal/manifest/manifest.go:528",
		]
		family: "file-read"
		facts: {
			call: ["os.Stat"]
		}
	}
	"internal/scaffold.Write": {
		location: [
			"internal/scaffold/scaffold.go:117",
			"internal/scaffold/scaffold.go:121",
			"internal/scaffold/scaffold.go:91",
			"internal/scaffold/scaffold.go:94",
		]
		family: "file-write"
		facts: {
			call: ["atomicwrite.WriteWithPerm", "os.MkdirAll", "os.Stat"]
		}
	}
	"internal/scaffold.git": {
		location: [
			"internal/scaffold/scaffold.go:328",
		]
		family: "ipc-subprocess"
		facts: {
			call: ["exec.Command"]
		}
	}
	"internal/scaffold.schemaCUE": {
		location: [
			"internal/scaffold/scaffold.go:50",
		]
		family: "embed"
		facts: {
			call: ["go:embed schema.cue"]
		}
	}
	"internal/scaffold.refreshExistingFacts": {
		location: [
			"internal/scaffold/scaffold.go:135",
			"internal/scaffold/scaffold.go:145",
			"internal/scaffold/scaffold.go:155",
		]
		family: "file-read"
		facts: {
			call: ["filepath.Glob", "os.ReadFile"]
		}
	}
}
