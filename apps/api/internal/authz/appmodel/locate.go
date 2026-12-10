package appmodel

import (
	"regexp"
	"strings"

	"github.com/zitadel/nextgen/internal/authz/profile"
)

// locator finds where a profile diagnostic sits in the DSL. The parsed
// model keeps no positions, so it reads the source the way the grammar
// lays it out: `type <name>` starts a type, `define <relation>:` a relation
// within it, `condition <name>(` a condition.
type locator struct {
	lines []string
}

func newLocator(dsl string) locator {
	lines := strings.Split(dsl, "\n")
	for i, line := range lines {
		// A comment runs from " #" (or a leading #) to the end of the line.
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			lines[i] = ""
			continue
		}
		if before, _, ok := strings.Cut(line, " #"); ok {
			lines[i] = before
		}
	}
	return locator{lines: lines}
}

var (
	typeLine      = regexp.MustCompile(`^\s*type\s+(\S+)\s*$`)
	defineLine    = regexp.MustCompile(`^\s*define\s+([^\s:]+)\s*:`)
	conditionLine = regexp.MustCompile(`^\s*condition\s+([^\s(]+)`)
)

// position is the 1-based line and column of d, or 0, 0 when it names no
// place in the source.
func (l locator) position(d profile.Diagnostic) (int, int) {
	switch {
	case d.Type != "" && d.Relation != "":
		line := l.relationLine(d.Type, d.Relation)
		if line < 0 {
			return l.typePosition(d.Type)
		}
		return line + 1, l.column(line, d.Code) + 1
	case d.Type != "":
		return l.typePosition(d.Type)
	case d.Condition != "":
		for i, text := range l.lines {
			if m := conditionLine.FindStringSubmatch(text); m != nil && m[1] == d.Condition {
				return i + 1, indent(text) + 1
			}
		}
	}
	return 0, 0
}

func (l locator) typePosition(name string) (int, int) {
	line := l.typeLine(name)
	if line < 0 {
		return 0, 0
	}
	return line + 1, indent(l.lines[line]) + 1
}

func (l locator) typeLine(name string) int {
	for i, text := range l.lines {
		if m := typeLine.FindStringSubmatch(text); m != nil && m[1] == name {
			return i
		}
	}
	return -1
}

func (l locator) relationLine(typeName, relation string) int {
	start := l.typeLine(typeName)
	if start < 0 {
		return -1
	}
	for i := start + 1; i < len(l.lines); i++ {
		text := l.lines[i]
		if typeLine.MatchString(text) || conditionLine.MatchString(text) {
			return -1
		}
		if m := defineLine.FindStringSubmatch(text); m != nil && m[1] == relation {
			return i
		}
	}
	return -1
}

// column is where on the relation's line the construct d refuses starts:
// the operator, the wildcard, the condition or the `from`, and else the
// `define`.
func (l locator) column(line int, code profile.Code) int {
	text := l.lines[line]
	var needles []string
	switch code {
	case profile.CodeUnsupportedOperator:
		needles = []string{" but not ", " and "}
	case profile.CodeUnsupportedWildcard:
		needles = []string{":*"}
	case profile.CodeUnsupportedCondition:
		needles = []string{" with "}
	case profile.CodeUnboundedTupleToUserset, CodeTooDeep:
		needles = []string{" from "}
	case CodeUnsupportedUserset:
		needles = []string{"#"}
	}
	for _, needle := range needles {
		if at := strings.Index(text, needle); at >= 0 {
			// Point at the word, not the space before it.
			return at + len(needle) - len(strings.TrimLeft(needle, " "))
		}
	}
	return indent(text)
}

func indent(text string) int {
	return len(text) - len(strings.TrimLeft(text, " \t"))
}
