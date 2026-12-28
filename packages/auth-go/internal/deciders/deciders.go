// Package deciders reads which kinds of subject a decider of the application
// answers.
package deciders

import "slices"

// Answers reports whether the decider answers the kind: "role", "scope" or
// "action". It names its kinds with a method `Answers() []string`, and answers
// actions only without one.
func Answers(own any, kind string) bool {
	if own == nil {
		return false
	}
	named, ok := own.(interface{ Answers() []string })
	if !ok {
		return kind == "action"
	}
	return slices.Contains(named.Answers(), kind)
}
