package manifest

import (
	"errors"
	"fmt"
	"strings"
)

var (
	// ErrNotInitialized means the manifest directory does not exist.
	ErrNotInitialized = errors.New("no io-surface manifest")
	// ErrEmpty means the package loaded but declares no sites.
	ErrEmpty = errors.New("manifest declares no sites")
	// ErrConstraints means a disciplines.cue rule failed: the violations
	// list is non-empty (or conflicts with a declared default). Load reports
	// the actual id/msg entries alongside this sentinel.
	ErrConstraints = errors.New("manifest constraints failed")
	// ErrUnsupportedVersion means the manifest declares a contract version
	// this tool does not know (TODO #116). Loading it could mis-decode sites
	// the tool has no vocabulary for, so Load refuses instead.
	ErrUnsupportedVersion = errors.New("manifest contract version not supported")
)

// ConstraintError is the typed shape of a failed disciplines.cue rule: the
// manifest directory, the deduplicated violations, and the underlying CUE
// unification error when the non-empty list conflicted with a declared
// default. It wraps ErrConstraints, so errors.Is keeps matching.
type ConstraintError struct {
	Dir        string
	Violations []Violation
	Cause      error
}

func (e *ConstraintError) Error() string {
	var b strings.Builder
	_, _ = fmt.Fprintf(&b, "%s in %s", ErrConstraints, e.Dir)
	if e.Cause != nil {
		_, _ = fmt.Fprintf(&b, ": %v", e.Cause)
	}
	_, _ = fmt.Fprintf(&b, " — %d constraint violation(s):", len(e.Violations))
	for _, v := range e.Violations {
		where := ""
		if v.Path != "" {
			where = " (at " + v.Path + ")"
		}
		switch {
		case v.ID != "":
			_, _ = fmt.Fprintf(&b, "\n  - %s: %s%s", v.ID, v.Msg, where)
		case v.Msg != "":
			_, _ = fmt.Fprintf(&b, "\n  - %s%s", v.Msg, where)
		default:
			_, _ = fmt.Fprintf(&b, "\n  - constraint at %s", where)
		}
	}

	return b.String()
}

func (e *ConstraintError) Unwrap() error { return ErrConstraints }
