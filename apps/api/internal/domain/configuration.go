package domain

import (
	"cmp"
	"slices"
)

// PrefixConfiguration is the error-code prefix of a project's live
// configuration: what its primary origins serve. It names no resource of its
// own, so nothing carries it as an ID.
const PrefixConfiguration ResourcePrefix = "cfg"

// ConfigurationConflictDetails carries the revision the project serves, nil
// when nothing has been applied to it.
type ConfigurationConflictDetails struct {
	Revision *string `json:"revision"`
}

// ErrConfigurationConflict reports a failed expected_revision check: the
// configuration the project serves is not the one the caller last read.
func ErrConfigurationConflict(details ConfigurationConflictDetails) Error {
	return newError(PrefixConfiguration.ErrorCodePrefix("conflict"), "configuration: the live configuration does not match expected_revision", details, nil)
}

// ExpectedRevision is the guard of an apply. The zero value guards nothing.
// Set with a nil Revision, it expects a project nothing was applied to.
type ExpectedRevision struct {
	Set      bool
	Revision *string
}

// CheckExpectedRevision fails with ErrConfigurationConflict unless expected
// guards nothing or names current, the content hash of the release the
// project's primary origins serve, nil when they serve none.
func CheckExpectedRevision(current *string, expected ExpectedRevision) error {
	if !expected.Set {
		return nil
	}
	if current == nil && expected.Revision == nil {
		return nil
	}
	if current != nil && expected.Revision != nil && *current == *expected.Revision {
		return nil
	}
	return ErrConfigurationConflict(ConfigurationConflictDetails{Revision: current})
}

// ConfigurationChangeKind is what an apply does to one resource.
type ConfigurationChangeKind string

const (
	// ConfigurationChangeAdded is a resource the new configuration serves and
	// the old one did not.
	ConfigurationChangeAdded ConfigurationChangeKind = "added"
	// ConfigurationChangeChanged is a resource both serve, at another revision.
	ConfigurationChangeChanged ConfigurationChangeKind = "changed"
	// ConfigurationChangeRemoved is a resource the old configuration served
	// and the new one does not.
	ConfigurationChangeRemoved ConfigurationChangeKind = "removed"
)

// ConfigurationChange is one resource an apply adds, changes or removes.
type ConfigurationChange struct {
	Kind   ReleasePointerKind
	Handle string
	Change ConfigurationChangeKind
}

// DiffConfiguration lists what serving next in place of previous changes, by
// the kind's name and then by handle. A resource both pin at the same revision is not
// listed.
func DiffConfiguration(previous, next []ReleasePointer) []ConfigurationChange {
	type key struct {
		kind   ReleasePointerKind
		handle string
	}
	before := make(map[key]string, len(previous))
	for _, pointer := range previous {
		before[key{pointer.Kind, pointer.Handle}] = pointer.RevisionID
	}
	changes := make([]ConfigurationChange, 0)
	seen := make(map[key]bool, len(next))
	for _, pointer := range next {
		k := key{pointer.Kind, pointer.Handle}
		seen[k] = true
		revision, held := before[k]
		switch {
		case !held:
			changes = append(changes, ConfigurationChange{Kind: pointer.Kind, Handle: pointer.Handle, Change: ConfigurationChangeAdded})
		case revision != pointer.RevisionID:
			changes = append(changes, ConfigurationChange{Kind: pointer.Kind, Handle: pointer.Handle, Change: ConfigurationChangeChanged})
		}
	}
	for _, pointer := range previous {
		if !seen[key{pointer.Kind, pointer.Handle}] {
			changes = append(changes, ConfigurationChange{Kind: pointer.Kind, Handle: pointer.Handle, Change: ConfigurationChangeRemoved})
		}
	}
	slices.SortFunc(changes, func(a, b ConfigurationChange) int {
		return cmp.Or(cmp.Compare(a.Kind.String(), b.Kind.String()), cmp.Compare(a.Handle, b.Handle))
	})
	return changes
}
