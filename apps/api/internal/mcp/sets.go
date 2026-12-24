package mcp

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// A client chooses which tools it is shown by the URL it connects to (ADR 092
// §3), as a person sets it once in the client's configuration: a client that
// can set a URL and nothing else, such as a claude.ai connector, can narrow
// its list too.
//
//	{endpoint}                     every tool set, writes included
//	{endpoint}/readonly            every tool set, reads only
//	{endpoint}/x/{set,...}         the sets named, writes included
//	{endpoint}/x/{set,...}/readonly
//
// A set is the operations of one of the spec's tags, named in snake_case
// (connections), or all of them (all). A tool too heavy for a list
// every session carries (toolBudget) is in no tag's set: it is in a set of
// its own, named after its operation (build_release), and listed only where
// the URL names that set. The platform's own operations (platform,
// platform_accounts) are listed only where the URL names their set too, but
// for a person's own, such as getMyPlatformUser (operation.optIn).
//
// What the URL chooses narrows what a client is offered and may call. The
// credential's scopes still decide what the API allows: a token issued for a
// narrowed URL is the endpoint's own (the issuer reads its resource as the
// endpoint), so the URL is a choice of the person who configured the client,
// not a boundary of authorization.

const (
	setsSegment     = "/x/"
	readOnlySegment = "readonly"
	// allSets names every tag's set, which is also what a URL that names no
	// set lists.
	allSets = "all"
	// platformSet and platformAccountsSet are the sets of the platform's own
	// operations (the tags api/cmd/gen_platform_paths gives them).
	platformSet         = "platform"
	platformAccountsSet = "platform_accounts"
)

// selection is what a URL chooses.
type selection struct {
	// sets are the set names the URL lists, nil when it names none: every
	// tag's set then, and no set of a heavy tool.
	sets []string
	// readOnly says the URL lists only tools that read, and refuses a call
	// to any other.
	readOnly bool
}

// narrowed reports whether the selection lists less than a plain
// connection.
func (s selection) narrowed() bool {
	return s.sets != nil || s.readOnly
}

// includes reports whether the selection lists a tool, and lets it be
// called.
func (s selection) includes(o offering) bool {
	if s.readOnly && !o.op.readOnly {
		return false
	}
	if s.sets == nil {
		return !o.heavy && !o.op.optIn()
	}
	return slices.Contains(s.sets, o.set) || (!o.heavy && !o.op.optIn() && slices.Contains(s.sets, allSets))
}

// path is the selection as a URL spells it below the endpoint.
func (s selection) path() string {
	var path string
	if s.sets != nil {
		path = setsSegment + strings.Join(s.sets, ",")
	}
	if s.readOnly {
		path += "/" + readOnlySegment
	}
	return path
}

// readSelection reads the part of a URL below the endpoint. A set it does not
// know, or a path the grammar has no place for, is refused with what it does
// take, never ignored: a person who misspelt a set would otherwise be shown
// a list they did not ask for. Without known sets it checks the grammar
// alone, and takes any name a set could have.
func readSelection(below string, known []string) (selection, error) {
	rest := strings.TrimSuffix(below, "/")
	var chosen selection
	if r, ok := strings.CutSuffix(rest, "/"+readOnlySegment); ok {
		chosen.readOnly = true
		rest = r
	}
	if rest == "" {
		return chosen, nil
	}
	names, ok := strings.CutPrefix(rest, setsSegment)
	if !ok || strings.Contains(names, "/") {
		return selection{}, fmt.Errorf("the MCP endpoint takes no path %q: it takes {endpoint}%s{set,...}, and /%s after it or alone",
			printable(below), setsSegment, readOnlySegment)
	}
	for name := range strings.SplitSeq(names, ",") {
		switch {
		case known == nil && !setNameSyntax(name):
			return selection{}, fmt.Errorf("the MCP endpoint has no tool set %q: a set's name is lowercase letters, digits and underscores",
				printable(name))
		case known != nil && name != allSets && !slices.Contains(known, name):
			return selection{}, fmt.Errorf("the MCP endpoint has no tool set %q: its tool sets are %s, and %s for every one of them",
				printable(name), strings.Join(known, ", "), allSets)
		}
		if !slices.Contains(chosen.sets, name) {
			chosen.sets = append(chosen.sets, name)
		}
	}
	return chosen, nil
}

// setNameSyntax reports a name a set could have, whichever sets exist.
func setNameSyntax(name string) bool {
	return name != "" && strings.Trim(name, "abcdefghijklmnopqrstuvwxyz0123456789_") == ""
}

// printable is a name from a URL as a refusal repeats it: short, and without
// what a terminal or a page would read as other than text.
func printable(name string) string {
	if len(name) > 64 {
		name = name[:64] + "…"
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
}

// setName is a tag, or an operation's ID, as a URL names its set: snake_case,
// as the API names everything on the wire.
func setName(name string) string {
	var b strings.Builder
	previousLower := false
	for _, r := range name {
		switch {
		case r == ' ' || r == '-':
			b.WriteRune('_')
			previousLower = false
		case unicode.IsUpper(r):
			if previousLower {
				b.WriteRune('_')
			}
			b.WriteRune(unicode.ToLower(r))
			previousLower = false
		default:
			b.WriteRune(r)
			previousLower = unicode.IsLower(r) || unicode.IsDigit(r)
		}
	}
	return b.String()
}

// setNote is what the server's instructions add for a selection: which sets
// a connection lists, which it does not, and how the person gets them, so an
// agent that misses a tool can tell them. heavy are the heavy tools the
// credential's scopes cover and the URL does not list, each named with the
// URL that lists it beside what this one lists, so an agent learns that it
// exists.
func setNote(chosen selection, mount string, sets []string, heavy []offering) string {
	var note strings.Builder
	switch {
	case chosen.sets == nil && !chosen.readOnly:
		note.WriteString("This connection lists every tool set.")
	case chosen.sets == nil:
		note.WriteString("This connection lists every tool set, and only the tools that read: a write is refused.")
	default:
		fmt.Fprintf(&note, "This connection lists the tool sets %s", strings.Join(chosen.sets, ", "))
		if chosen.readOnly {
			note.WriteString(", and only the tools that read: a write is refused")
		}
		note.WriteString(".")
	}
	fmt.Fprintf(&note, " The tool sets are %s.", strings.Join(sets, ", "))
	for _, tool := range heavy {
		fmt.Fprintf(&note, " %s is too large for every session to carry, so it is listed only where the URL names its set, %s: %s%s.",
			tool.op.id, tool.set, mount, chosen.widened(tool).path())
	}
	// A project's own endpoint serves neither set, and refuses a URL that
	// names one: projectNote says where they are.
	if slices.Contains(sets, platformSet) && slices.Contains(sets, platformAccountsSet) {
		fmt.Fprintf(&note, " The platform's own tools, which act on the people who use Zitadel and on the console's sign-in rather than on a project, are listed only where the URL names their sets, %s and %s: %s%s%s,%s,%s.",
			platformSet, platformAccountsSet, mount, setsSegment, allSets, platformSet, platformAccountsSet)
	}
	fmt.Fprintf(&note, " The person chooses sets in the URL the client connects to: %s%s{set,...} lists those sets (%s for all), and /%s after it, or alone, lists only the tools that read.",
		mount, setsSegment, allSets, readOnlySegment)
	return note.String()
}

// widened is the selection that lists what this one lists, and a tool's set
// beside it.
func (s selection) widened(o offering) selection {
	widened := s
	widened.sets = append(slices.Clone(s.sets), o.set)
	if s.sets == nil {
		widened.sets = []string{allSets, o.set}
	}
	return widened
}
