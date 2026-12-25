package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp/syntax"
	"strings"
	"time"

	"github.com/ianlancetaylor/jsonschema"
	"github.com/ianlancetaylor/jsonschema/draft202012"
	"github.com/ianlancetaylor/jsonschema/types"
)

const (
	// attributeCheckTime is how long the checks of one [AttributeCheck] may
	// take together. An ordinary user takes well below a millisecond.
	attributeCheckTime = time.Second

	// maxAttributeFailures is how many failures a check may collect, and
	// maxFailureText how much of the text of each it keeps: the library quotes
	// the whole value that failed.
	maxAttributeFailures = 1000
	maxFailureText       = 1000

	// maxKeywordSteps is how many steps one keyword may take, up to half a
	// second: the time is only looked at between two keywords.
	maxKeywordSteps = 50_000_000
)

// errAttributeCheckTooLong reports a check that ran into one of the limits.
var errAttributeCheckTooLong = errors.New("checking the attributes against their schema takes too long")

// AttributeCheck checks user attributes against their schema, within limits
// that no ordinary schema comes near.
type AttributeCheck struct {
	deadline time.Time
	// programs holds the [programSize] of the patterns met so far.
	programs map[string]int
	ended    bool
}

// NewAttributeCheck starts a check. All its validations share the time, so code
// that checks attributes one by one starts one for all of them.
func NewAttributeCheck() *AttributeCheck {
	return &AttributeCheck{deadline: time.Now().Add(attributeCheckTime), programs: make(map[string]int)}
}

// Validate checks value against schema, a user schema or a part of one, with
// `format` asserted.
func (c *AttributeCheck) Validate(schema *jsonschema.Schema, value any) error {
	return c.validate(schema, value, attributeValidation)
}

// Err is the error of the validation that reached a limit, and nil when none
// did. That one and all after it fail, whatever their value.
func (c *AttributeCheck) Err() error {
	if c.ended {
		return errAttributeCheckTooLong
	}
	return nil
}

// validate is schema.ValidateWithOpts, ended with [errAttributeCheckTooLong]
// at the first limit it reaches.
func (c *AttributeCheck) validate(schema *jsonschema.Schema, value any, opts *jsonschema.ValidateOpts) (err error) {
	if err := c.Err(); err != nil {
		return err
	}
	// The library goes on after an error, so a limit ends it with a panic.
	defer func() {
		if ended := recover(); ended == errAttributeCheckTooLong {
			c.ended = true
			err = errAttributeCheckTooLong
		} else if ended != nil {
			panic(ended)
		}
	}()
	var versionData any
	state := &types.ValidationState{Root: schema, VersionData: &versionData, Opts: opts}
	state.RootState = state
	state.Notes.Set(attributeCheckNote, c)
	err = schema.ValidateSubSchema(value, state)
	// Every keyword stayed within the limit. Together they may still pass it.
	if len(ValidationFailures(err)) > maxAttributeFailures {
		panic(errAttributeCheckTooLong)
	}
	return err
}

// attributeCheckNote names the note on the root state of a validation that
// holds its [AttributeCheck]. Documents checked against one of our own schemas
// have none, and no limits.
const attributeCheckNote = "zitadel.attributeCheck"

func init() {
	for name, keyword := range draft202012.Vocabulary.Keywords {
		validate := keyword.Validate
		if validate == nil {
			continue
		}
		if name == "uniqueItems" {
			validate = validateUniqueItems(validate)
		}
		keyword.Validate = func(arg types.PartValue, value any, state *types.ValidationState) error {
			note, _ := state.RootState.Notes.Get(attributeCheckNote)
			check, limited := note.(*AttributeCheck)
			if limited && check.keywordSteps(name, arg, value, state) > maxKeywordSteps {
				panic(errAttributeCheckTooLong)
			}
			err := validate(arg, value, state)
			if !limited {
				return err
			}
			failures := ValidationFailures(err)
			for _, failure := range failures {
				if len(failure.Msg) > maxFailureText {
					failure.Msg = strings.Clone(failure.Msg[:maxFailureText])
				}
			}
			if len(failures) > maxAttributeFailures || time.Now().After(check.deadline) {
				panic(errAttributeCheckTooLong)
			}
			return err
		}
	}
}

// compileLength is the length of text whose matching costs as much as compiling
// the pattern, which every check does again.
const compileLength = 1000

// keywordSteps estimates the steps of a keyword whose cost grows faster than
// the schema and the value are long. It is zero for all others.
func (c *AttributeCheck) keywordSteps(name string, arg types.PartValue, value any, state *types.ValidationState) int {
	switch name {
	case "pattern":
		pattern, _ := arg.(types.PartString)
		text, _ := value.(string)
		return c.programSize(string(pattern)) * (compileLength + len(text))
	case "patternProperties":
		length := compileLength
		object, _ := value.(map[string]any)
		for property := range object {
			length += len(property)
		}
		steps := 0
		patterns, _ := arg.(types.PartMapSchema)
		for pattern := range patterns {
			steps += c.programSize(pattern) * length
		}
		return steps
	case "unevaluatedItems":
		// Looks every item behind those of prefixItems up in the list of those
		// that contains matched, unless another keyword covered them all.
		for _, keyword := range []string{"items", "unevaluatedItems"} {
			if all, _ := state.Notes.Get(keyword); all == true {
				return 0
			}
		}
		items, _ := value.([]any)
		contains, _ := state.Notes.Get("contains")
		matched, _ := contains.([]int)
		prefix, _ := state.Schema.LookupKeyword("prefixItems")
		positions, _ := prefix.(types.PartSchemas)
		return max(0, len(items)-len(positions)) * len(matched)
	}
	return 0
}

// programSize estimates how many instructions a regular expression compiles
// to. Matching may try every one of them at every character.
func (c *AttributeCheck) programSize(pattern string) int {
	size, known := c.programs[pattern]
	if !known {
		// The keyword itself reports a pattern that does not parse.
		if expression, err := syntax.Parse(pattern, syntax.Perl); err == nil {
			size = expressionSize(expression)
		}
		c.programs[pattern] = size
	}
	return size
}

func expressionSize(expression *syntax.Regexp) int {
	size := 1
	if expression.Op == syntax.OpLiteral {
		size = len(expression.Rune)
	}
	for _, sub := range expression.Sub {
		size += expressionSize(sub)
	}
	if expression.Op == syntax.OpRepeat {
		// x{1,1000} compiles to a thousand copies of x.
		size *= max(expression.Min+1, expression.Max)
	}
	return size
}

// validateUniqueItems replaces the library's check of a JSON array, which
// compares every pair of items, with one pass over them.
func validateUniqueItems(library func(types.PartValue, any, *types.ValidationState) error) func(types.PartValue, any, *types.ValidationState) error {
	return func(arg types.PartValue, value any, state *types.ValidationState) error {
		items, isArray := value.([]any)
		if unique, _ := arg.(types.PartBool); !bool(unique) || !isArray {
			return library(arg, value, state)
		}
		seen := make(map[string]bool, len(items))
		for _, item := range items {
			// The encoding sorts an object's names, so equal items encode equally.
			// shortcut: 0 and -0 do not, so a list may hold both. Encode a
			// number's value once that matters to somebody.
			encoded, err := json.Marshal(item)
			if err != nil {
				return err
			}
			if seen[string(encoded)] {
				return &types.ValidationError{Msg: fmt.Sprintf(`"uniqueItems" failure: %v appears more than once`, item)}
			}
			seen[string(encoded)] = true
		}
		return nil
	}
}
