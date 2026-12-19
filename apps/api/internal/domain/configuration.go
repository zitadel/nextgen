package domain

import (
	"cmp"
	"slices"
)

// ConfigurationChangeKind is what a save does to one resource.
type ConfigurationChangeKind string

const (
	// ConfigurationChangeAdded is a resource the new configuration serves and
	// the old one did not.
	ConfigurationChangeAdded ConfigurationChangeKind = "added"
	// ConfigurationChangeChanged is a resource both serve, at another revision.
	ConfigurationChangeChanged ConfigurationChangeKind = "changed"
)

// ConfigurationChange is one resource a save adds or changes.
type ConfigurationChange struct {
	Kind   ReleasePointerKind
	Handle string
	Change ConfigurationChangeKind
}

// DiffConfiguration lists what serving next in place of previous adds or
// changes, by the kind's name and then by handle. A resource both pin at the
// same revision is not listed, and neither is one only previous pins: a save
// carries every live resource it does not hold, so it removes none.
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
	for _, pointer := range next {
		revision, held := before[key{pointer.Kind, pointer.Handle}]
		switch {
		case !held:
			changes = append(changes, ConfigurationChange{Kind: pointer.Kind, Handle: pointer.Handle, Change: ConfigurationChangeAdded})
		case revision != pointer.RevisionID:
			changes = append(changes, ConfigurationChange{Kind: pointer.Kind, Handle: pointer.Handle, Change: ConfigurationChangeChanged})
		}
	}
	slices.SortFunc(changes, func(a, b ConfigurationChange) int {
		return cmp.Or(cmp.Compare(a.Kind.String(), b.Kind.String()), cmp.Compare(a.Handle, b.Handle))
	})
	return changes
}
