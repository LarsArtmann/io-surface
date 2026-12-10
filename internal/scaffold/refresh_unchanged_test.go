package scaffold

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/larsartmann/io-surface/internal/extract"
)

// These cases pin the other half of the contract of RefreshFacts: it keeps
// every byte it does not have to change. A location list or a facts.call
// list that already holds the extracted items, in the extracted order,
// stays as written, in whatever layout, so refreshing an unchanged tree
// leaves every entry alone. A list in another order is stale presentation:
// the extractor's order is the canonical one, so the list is rendered once
// in the standard form and order and is stable from then on. Like the cases
// in refresh_test.go, every input and expectation is written as the CUE
// text of the file.

const (
	// unchangedDate and unchangedCommit are the stamp every refresh here
	// writes.
	unchangedDate   = "2026-12-10"
	unchangedCommit = "aaa111"

	// committedLongAgo is the audit block of the committed files. Its stamp
	// is stale, so it is the one block a refresh rewrites in every case.
	committedLongAgo = `audit: {
	commit: "old"
	date:   "2020-01-01"
	claims: 1
	method: "hand"
}`

	// oneLineRead carries its single location on one line, the way cue fmt
	// writes it and most committed manifests carry it.
	oneLineRead = `	"a.Read": {
		location: ["a.go:1"]
		family: "file-read"
	}
`

	// standardRead is oneLineRead in the layout the scaffold writes.
	standardRead = `	"a.Read": {
		location: [
			"a.go:1",
		]
		family: "file-read"
	}
`

	// ascendingRead holds two locations in ascending order, one per line.
	ascendingRead = `	"a.Read": {
		location: [
			"a.go:1",
			"a.go:2",
		]
		family: "file-read"
	}
`

	// shuffledOneLineRead holds the locations of ascendingRead in another
	// order, on one line.
	shuffledOneLineRead = `	"a.Read": {
		location: ["a.go:2", "a.go:1"]
		family: "file-read"
	}
`

	// shuffledRead holds them one per line, in another order.
	shuffledRead = `	"a.Read": {
		location: [
			"a.go:2",
			"a.go:1",
		]
		family: "file-read"
	}
`

	// doubledRead has the length of ascendingRead but another count per
	// item.
	doubledRead = `	"a.Read": {
		location: [
			"a.go:1",
			"a.go:1",
		]
		family: "file-read"
	}
`

	// numberedRead holds a list element that is not a string.
	numberedRead = `	"a.Read": {
		location: ["a.go:1", 7]
		family: "file-read"
	}
`

	// referenceRead holds a location that is a reference, not a list. The
	// file of the case declares the reference next to the sites struct.
	referenceRead = `	"a.Read": {
		location: readLocations
		family: "file-read"
	}
`

	// inlineRead carries its location and its call the way the scaffold
	// writes them.
	inlineRead = `	"a.Read": {
		location: ["a.go:1"]
		family: "file-read"
		facts: {
			call: ["os.ReadFile"]
		}
	}
`

	// shuffledCallRead lists two calls in another order than the extractor
	// would.
	shuffledCallRead = `	"a.Read": {
		location: ["a.go:1"]
		family: "file-read"
		facts: {
			call: ["os.Stat", "os.ReadFile"]
		}
	}
`

	// twoCallsRead lists the calls of shuffledCallRead in the extractor's
	// order.
	twoCallsRead = `	"a.Read": {
		location: ["a.go:1"]
		family: "file-read"
		facts: {
			call: ["os.ReadFile", "os.Stat"]
		}
	}
`

	// openCallRead is shuffledCallRead with another call.
	openCallRead = `	"a.Read": {
		location: ["a.go:1"]
		family: "file-read"
		facts: {
			call: ["os.Open"]
		}
	}
`

	// testinfraRead adds a fact the refresh does not touch.
	testinfraRead = `	"a.Read": {
		location: ["a.go:1"]
		family: "file-read"
		facts: {
			call: ["os.ReadFile"]
			testinfra: true
		}
	}
`

	// movedRead is testinfraRead with the moved location, in the layout the
	// scaffold writes.
	movedRead = `	"a.Read": {
		location: [
			"a.go:9",
		]
		family: "file-read"
		facts: {
			call: ["os.ReadFile"]
			testinfra: true
		}
	}
`

	// claimedRead is an entry as a committed manifest carries it: a one-line
	// location next to a hand-written claims block.
	claimedRead = `	"a.Read": {
		location: ["a.go:1"]
		family: "file-read"
		facts: {
			call: ["os.ReadFile"]
		}
		claims: {
			resource: "cfg.CategoriesFile JSON"
			trigger:  "serve startup"
		}
	}
`
)

// stampedAudit is committedLongAgo after a refresh that saw claims
// locations.
func stampedAudit(claims int) string {
	return fmt.Sprintf(`audit: {
	commit: %q
	date:   %q
	claims: %d
	method: %q
}`, unchangedCommit, unchangedDate, claims, auditMethod)
}

// oneSiteFile assembles a facts.cue around one site entry: package clause,
// audit block, sites struct.
func oneSiteFile(audit, entry string) string {
	return "package io_surface\n\n" + audit + "\n\nsites: {\n" + entry + "}\n"
}

// referenceFile assembles the facts.cue that declares readLocations, the
// reference the entry of the reference case points at.
func referenceFile(audit, entry string) string {
	return "package io_surface\n\n" + audit + "\n\nlet readLocations = [\"a.go:1\"]\n\nsites: {\n" + entry + "}\n"
}

// oneRead is the extracted site every case hands to RefreshFacts.
func oneRead(locs, calls []string) *extract.Site {
	return &extract.Site{ID: "a.Read", Locations: locs, Calls: calls, Families: []string{"file-read"}}
}

// textWhere names the first line on which two CUE texts differ and shows
// both of its lines.
func textWhere(want, got string) string {
	wl, gl := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < len(wl) || i < len(gl); i++ {
		var w, g string
		if i < len(wl) {
			w = wl[i]
		}
		if i < len(gl) {
			g = gl[i]
		}
		if w != g {
			return fmt.Sprintf("first difference at line %d:\n want: %q\n  got: %q", i+1, w, g)
		}
	}

	return "the texts differ in length only"
}

func TestRefreshFacts_UnchangedListsStay(t *testing.T) {
	oneLoc := []string{"a.go:1"}
	twoLocs := []string{"a.go:1", "a.go:2"}
	read := []string{"os.ReadFile"}

	tests := []struct {
		name     string
		existing string
		sites    []*extract.Site
		want     string
	}{
		{
			name:     "a one-line location list with the same item stays",
			existing: oneSiteFile(committedLongAgo, oneLineRead),
			sites:    []*extract.Site{oneRead(oneLoc, nil)},
			want:     oneSiteFile(stampedAudit(1), oneLineRead),
		},
		{
			name:     "a list in another order is rendered once in the standard form and order",
			existing: oneSiteFile(committedLongAgo, shuffledOneLineRead),
			sites:    []*extract.Site{oneRead(twoLocs, nil)},
			want:     oneSiteFile(stampedAudit(2), ascendingRead),
		},
		{
			name:     "a list one item per line in another order is rendered in the extracted order",
			existing: oneSiteFile(committedLongAgo, shuffledRead),
			sites:    []*extract.Site{oneRead(twoLocs, nil)},
			want:     oneSiteFile(stampedAudit(2), ascendingRead),
		},
		{
			name:     "identical calls in the inline form stay, and with them the whole entry",
			existing: oneSiteFile(committedLongAgo, inlineRead),
			sites:    []*extract.Site{oneRead(oneLoc, read)},
			want:     oneSiteFile(stampedAudit(1), inlineRead),
		},
		{
			name:     "calls in another order are rendered in the extracted order",
			existing: oneSiteFile(committedLongAgo, shuffledCallRead),
			sites:    []*extract.Site{oneRead(oneLoc, []string{"os.ReadFile", "os.Stat"})},
			want:     oneSiteFile(stampedAudit(1), twoCallsRead),
		},
		{
			name:     "an entry with a hand-written claims block stays byte for byte",
			existing: oneSiteFile(committedLongAgo, claimedRead),
			sites:    []*extract.Site{oneRead(oneLoc, read)},
			want:     oneSiteFile(stampedAudit(1), claimedRead),
		},
		{
			name:     "a moved location is rendered in the standard form, the rest of the entry stays",
			existing: oneSiteFile(committedLongAgo, testinfraRead),
			sites:    []*extract.Site{oneRead([]string{"a.go:9"}, read)},
			want:     oneSiteFile(stampedAudit(1), movedRead),
		},
		{
			name:     "a moved call is rendered in the standard form, the one-line location stays",
			existing: oneSiteFile(committedLongAgo, shuffledCallRead),
			sites:    []*extract.Site{oneRead(oneLoc, []string{"os.Open"})},
			want:     oneSiteFile(stampedAudit(1), openCallRead),
		},
		{
			name:     "a list with another number of items is rendered in the standard form",
			existing: oneSiteFile(committedLongAgo, oneLineRead),
			sites:    []*extract.Site{oneRead(twoLocs, nil)},
			want:     oneSiteFile(stampedAudit(2), ascendingRead),
		},
		{
			name:     "the same items in another count are another list and are rendered in the standard form",
			existing: oneSiteFile(committedLongAgo, doubledRead),
			sites:    []*extract.Site{oneRead(twoLocs, nil)},
			want:     oneSiteFile(stampedAudit(2), ascendingRead),
		},
		{
			name:     "a committed location that is a reference is replaced",
			existing: referenceFile(committedLongAgo, referenceRead),
			sites:    []*extract.Site{oneRead(oneLoc, nil)},
			want:     referenceFile(stampedAudit(1), standardRead),
		},
		{
			name:     "a committed list with an element that is not a string is replaced",
			existing: oneSiteFile(committedLongAgo, numberedRead),
			sites:    []*extract.Site{oneRead(twoLocs, nil)},
			want:     oneSiteFile(stampedAudit(2), ascendingRead),
		},
		{
			name:     "a refresh of an already refreshed file changes nothing",
			existing: oneSiteFile(stampedAudit(1), oneLineRead),
			sites:    []*extract.Site{oneRead(oneLoc, nil)},
			want:     oneSiteFile(stampedAudit(1), oneLineRead),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := RefreshFacts([]byte(tc.existing), tc.sites, unchangedDate, unchangedCommit, nil)
			if err != nil {
				t.Fatalf("RefreshFacts() error: %v", err)
			}
			if string(got) != tc.want {
				t.Errorf("RefreshFacts() text differs from the expectation\n%s", textWhere(tc.want, string(got)))
			}

			// A refresh is its own fixed point: over its own output, with
			// the same extraction and the same stamp, it changes nothing.
			again, err := RefreshFacts(got, tc.sites, unchangedDate, unchangedCommit, nil)
			if err != nil {
				t.Fatalf("RefreshFacts() over its own output: %v", err)
			}
			if !bytes.Equal(again, got) {
				t.Errorf("a second refresh changed the file\n%s", textWhere(string(got), string(again)))
			}
		})
	}
}
