package main

import (
	"fmt"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

var (
	operationKeyLine = regexp.MustCompile(`^(get|put|post|delete|patch|options|head|trace):\s*$`)
	operationIDLine  = regexp.MustCompile(`^( +)operationId:\s*(\S+)\s*$`)
	responseKeyLine  = regexp.MustCompile(`^ *['"]?(\d{3}|[1-5]XX|default)['"]?:\s*$`)
)

// statusSlug names a status by its reason phrase in kebab case, so the type the
// client generator makes from the file reads as the status does: "not-found"
// becomes GetProjectNotFound.
func statusSlug(status int) string {
	return strings.ToLower(strings.ReplaceAll(http.StatusText(status), " ", "-"))
}

// removeStaleErrorResponses deletes the operation's generated response files
// that this run did not write: those of the old layouts beside methods.yaml, and
// the file of a status the operation no longer answers. A file without the
// generator's header is never touched.
func removeStaleErrorResponses(dir, operationID string, written map[int]string) {
	keep := map[string]bool{}
	for _, ref := range written {
		keep[filepath.Clean(filepath.Join(dir, filepath.FromSlash(ref)))] = true
	}
	var candidates []string
	for _, pattern := range []string{
		filepath.Join(dir, operationID+"-*.yaml"),
		filepath.Join(dir, errorsDir, operationID+"-*.yaml"),
	} {
		matches, _ := filepath.Glob(pattern)
		candidates = append(candidates, matches...)
	}
	for _, candidate := range candidates {
		if keep[filepath.Clean(candidate)] {
			continue
		}
		if head, err := os.ReadFile(candidate); err == nil && strings.HasPrefix(string(head), generatedHeader) {
			_ = os.Remove(candidate)
		}
	}
}

// generatedFile reports whether ref, relative to dir, names a file this
// generator writes: one that carries its header, or, when a previous pass has
// removed it, one at a path the generator writes for operationID or shares
// between operations. A hand-written file is never one, wherever it sits.
func generatedFile(dir, operationID, ref string) bool {
	if head, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(ref))); err == nil {
		return strings.HasPrefix(string(head), generatedHeader)
	}
	return strings.HasPrefix(path.Base(ref), operationID+"-") || strings.Contains(ref, sharedResponsesDir+"/")
}

type responseEntry struct {
	key   string
	lines []string
}

// generatedRef reports whether the response is a reference to a file this
// generator writes, even one a later pass has removed.
func (e responseEntry) generatedRef(dir, operationID string) bool {
	if e.key == "" {
		return false
	}
	for _, line := range e.lines {
		ref, ok := strings.CutPrefix(strings.TrimSpace(line), "$ref:")
		if !ok {
			continue
		}
		return generatedFile(dir, operationID, strings.Trim(strings.TrimSpace(ref), `'"`))
	}
	return false
}

// customized reports whether a hand-written response says more than the plain
// error body: a schema of its own, a content type other than JSON, headers, or
// `x-zitadel-status-override: true`, which marks a status the operation's
// handler answers differently from the server-wide mapping. Such a response is
// the operation's answer for its status
// and is left as written. Only a reference to the shared error details, or to
// a file this generator wrote, counts as plain and is replaced: its examples
// are written again for every error code the status lists.
func (e responseEntry) customized(dir, operationID string) (bool, error) {
	text := strings.Join(e.lines, "\n")
	var parsed map[string]struct {
		Override bool           `yaml:"x-zitadel-status-override"`
		Ref      string         `yaml:"$ref"`
		Headers  map[string]any `yaml:"headers"`
		Content  map[string]struct {
			Schema map[string]any `yaml:"schema"`
		} `yaml:"content"`
	}
	if err := yaml.Unmarshal([]byte(text), &parsed); err != nil {
		return true, nil
	}
	for key, response := range parsed {
		if response.Override && response.Ref != "" && generatedFile(dir, operationID, response.Ref) {
			return false, fmt.Errorf("operation %s, %s: x-zitadel-status-override marks a response written by hand, not a reference to a generated one", operationID, key)
		}
		if response.Override || len(response.Headers) > 0 {
			return true, nil
		}
		if response.Ref != "" {
			if !generatedFile(dir, operationID, response.Ref) {
				return true, nil
			}
			continue
		}
		for mediaType, media := range response.Content {
			if mediaType != "application/json" {
				return true, nil
			}
			ref, _ := media.Schema["$ref"].(string)
			if len(media.Schema) != 1 || !strings.HasSuffix(ref, "error-details.yaml") {
				return true, nil
			}
		}
	}
	return false, nil
}

// examples reports whether the entry carries hand-written examples, which a
// reference to the generated response cannot keep.
func (e responseEntry) examples() bool {
	var parsed map[string]struct {
		Content map[string]struct {
			Examples map[string]any `yaml:"examples"`
			Example  any            `yaml:"example"`
		} `yaml:"content"`
	}
	if err := yaml.Unmarshal([]byte(strings.Join(e.lines, "\n")), &parsed); err != nil {
		return false
	}
	for _, response := range parsed {
		for _, media := range response.Content {
			if len(media.Examples) > 0 || media.Example != nil {
				return true
			}
		}
	}
	return false
}

// leading is the comment and blank lines written above the entry's key.
func (e responseEntry) leading() []string {
	for i, line := range e.lines {
		if responseKeyLine.MatchString(line) {
			return e.lines[:i]
		}
	}
	return nil
}

// description is the entry's own description, its key line and the block
// below it, at the given indent: OpenAPI 3.1 lets a reference carry one that overrides
// the referenced response's, so an author's explanation of a status survives
// the generated list of its errors.
func (e responseEntry) description(at int) []string {
	prefix := strings.Repeat(" ", at) + "description:"
	for i, line := range e.lines {
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		block := []string{line}
		for _, next := range e.lines[i+1:] {
			if strings.TrimSpace(next) != "" && indent(next) <= at {
				break
			}
			block = append(block, next)
		}
		for len(block) > 1 && strings.TrimSpace(block[len(block)-1]) == "" {
			block = block[:len(block)-1]
		}
		return block
	}
	return nil
}

// operationResponses locates the operation's responses block in the lines of a
// methods.yaml: the block spans lines[start+1:end], its entries sit at
// indent+2.
func operationResponses(lines []string, operationID string) (start, end, base int, entries []responseEntry, err error) {
	operationStart, operationEnd := -1, len(lines)
	for i, line := range lines {
		if !operationKeyLine.MatchString(line) {
			continue
		}
		next := len(lines)
		for j := i + 1; j < len(lines); j++ {
			if operationKeyLine.MatchString(lines[j]) {
				next = j
				break
			}
		}
		// The operation's own fields sit at the indent of its first one; an
		// operationId deeper down (a response link's) names another operation.
		fieldIndent := -1
		for j := i + 1; j < next; j++ {
			trimmed := strings.TrimSpace(lines[j])
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			if fieldIndent < 0 {
				fieldIndent = indent(lines[j])
			}
			if m := operationIDLine.FindStringSubmatch(lines[j]); m != nil && m[2] == operationID && len(m[1]) == fieldIndent {
				operationStart, operationEnd, base = i, next, len(m[1])
			}
		}
	}
	if operationStart < 0 {
		return 0, 0, 0, nil, fmt.Errorf("operation %s not found", operationID)
	}

	start = -1
	for i := operationStart; i < operationEnd; i++ {
		if lines[i] == strings.Repeat(" ", base)+"responses:" {
			start = i
			break
		}
	}
	if start < 0 {
		return 0, 0, 0, nil, fmt.Errorf("operation %s has no responses", operationID)
	}
	end = operationEnd
	for i := start + 1; i < operationEnd; i++ {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			continue
		}
		if indent(line) <= base && !strings.HasPrefix(strings.TrimSpace(line), "#") {
			end = i
			break
		}
	}
	// Trailing blank lines belong after the section, not to its last entry.
	for end > start+1 && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}

	var pending []string
	for i := start + 1; i < end; i++ {
		line := lines[i]
		if m := responseKeyLine.FindStringSubmatch(line); m != nil && indent(line) == base+2 {
			e := responseEntry{key: m[1], lines: append(pending, line)}
			pending = nil
			for i+1 < end && (strings.TrimSpace(lines[i+1]) == "" || indent(lines[i+1]) > base+2) {
				i++
				e.lines = append(e.lines, lines[i])
			}
			entries = append(entries, e)
			continue
		}
		if trimmed := strings.TrimSpace(line); trimmed != "" && !strings.HasPrefix(trimmed, "#") && indent(line) == base+2 {
			return 0, 0, 0, nil, fmt.Errorf("operation %s: cannot read the response entry %q: write each status on a line of its own, with no comment after it", operationID, trimmed)
		}
		pending = append(pending, line)
	}
	// Comments after the last entry stay where they are, as an entry of their
	// own that nothing replaces.
	if len(pending) > 0 {
		entries = append(entries, responseEntry{lines: pending})
	}
	return start, end, base, entries, nil
}

// coverage is what a hand-written response admits: the error codes its schema
// fixes, or any code at all when it leaves the code open.
type coverage struct {
	codes map[string]bool
	open  bool
}

// admits reports whether a body with code decodes into the response.
func (c coverage) admits(code string) bool {
	return c.open || c.codes[code]
}

// customizedStatuses are the statuses the operation answers with a response of
// its own, which the generator leaves alone, each with what that response
// admits.
func customizedStatuses(path, operationID string) (map[int]coverage, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	_, _, _, entries, err := operationResponses(strings.Split(string(content), "\n"), operationID)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	dir := filepath.Dir(path)
	custom := map[int]coverage{}
	for _, e := range entries {
		status, convErr := strconv.Atoi(e.key)
		if convErr != nil {
			continue
		}
		isCustom, err := e.customized(dir, operationID)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if !isCustom {
			continue
		}
		var node any
		if err := yaml.Unmarshal([]byte(strings.Join(e.lines, "\n")), &node); err != nil {
			return nil, fmt.Errorf("%s: %s %d: %w", path, operationID, status, err)
		}
		codes, open := admitted(dir, node, 0)
		custom[status] = coverage{codes: codes, open: open}
	}
	return custom, nil
}

// admitted walks a response or schema and returns the error codes it fixes,
// and whether it leaves the code open: it declares a code without fixing it,
// or reaches the shared error details without a part beside it that fixes the
// code. References to files are
// followed from dir.
func admitted(dir string, node any, depth int) (map[string]bool, bool) {
	codes := map[string]bool{}
	if depth > 32 {
		return codes, true
	}
	switch value := node.(type) {
	case []any:
		open := false
		for _, item := range value {
			itemCodes, itemOpen := admitted(dir, item, depth+1)
			maps.Copy(codes, itemCodes)
			open = open || itemOpen
		}
		return codes, open
	case map[string]any:
		if ref, ok := value["$ref"].(string); ok {
			if strings.HasSuffix(ref, "error-details.yaml") {
				return codes, true
			}
			target := filepath.Join(dir, ref)
			raw, err := os.ReadFile(target)
			if err != nil {
				return codes, true
			}
			var next any
			if err := yaml.Unmarshal(raw, &next); err != nil {
				return codes, true
			}
			return admitted(filepath.Dir(target), next, depth+1)
		}
		open := false
		if properties, ok := value["properties"].(map[string]any); ok {
			if code, ok := properties["code"].(map[string]any); ok {
				constant, fixed := code["const"].(string)
				enum, listed := code["enum"].([]any)
				switch {
				case fixed:
					codes[constant] = true
				case listed:
					for _, value := range enum {
						if listedCode, ok := value.(string); ok {
							codes[listedCode] = true
						}
					}
				default:
					open = true
				}
			}
		}
		if parts, ok := value["allOf"].([]any); ok {
			partCodes, partOpen := admitted(dir, parts, depth+1)
			maps.Copy(codes, partCodes)
			open = open || (partOpen && len(codes) == 0)
		}
		for key, child := range value {
			if key == "allOf" || key == "properties" || key == "examples" || key == "example" {
				continue
			}
			childCodes, childOpen := admitted(dir, child, depth+1)
			maps.Copy(codes, childCodes)
			open = open || childOpen
		}
		return codes, open
	}
	return codes, false
}

// setErrorResponses makes the operation's responses in methods.yaml answer
// every status in written with its generated file, and every other status with
// the shared default. An existing `default` entry and any
// plain hand-written entry for a generated status are replaced; every other
// entry is left as it is. The edit is textual so the file's comments and
// layout survive.
func setErrorResponses(path, operationID string, written map[int]string, defaultRef string) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(content), "\n")
	start, end, base, entries, err := operationResponses(lines, operationID)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	generated := map[string]bool{"default": true}
	for status := range written {
		generated[strconv.Itoa(status)] = true
	}

	// Entries keep their place, so an operation's responses read in the order
	// its author wrote them; a status the operation did not answer before is
	// added after them, and the default comes last.
	pad := strings.Repeat(" ", base+2)
	reference := func(key, ref string, e *responseEntry) []string {
		var replaced []string
		if e != nil {
			replaced = append(replaced, e.leading()...)
		}
		replaced = append(replaced, fmt.Sprintf("%s%s:", pad, key), fmt.Sprintf("%s  $ref: %s", pad, ref))
		if e != nil {
			replaced = append(replaced, e.description(base+4)...)
		}
		return replaced
	}
	var out []string
	placed := map[int]bool{}
	var previousDefault *responseEntry
	for i := range entries {
		e := entries[i]
		status, isStatus := strconv.Atoi(e.key)
		switch {
		case e.key == "default":
			previousDefault = &entries[i]
		case isStatus == nil && written[status] != "":
			if e.examples() {
				return fmt.Errorf("%s: operation %s, %d: the generated response replaces this entry's hand-written examples; remove them, or give the response a schema of its own", path, operationID, status)
			}
			out = append(out, reference(fmt.Sprintf("'%d'", status), written[status], &entries[i])...)
			placed[status] = true
		case generated[e.key] || e.generatedRef(filepath.Dir(path), operationID):
			// A status the operation no longer answers with a generated file.
		default:
			out = append(out, e.lines...)
		}
	}
	statuses := make([]int, 0, len(written))
	for status := range written {
		if !placed[status] {
			statuses = append(statuses, status)
		}
	}
	sort.Ints(statuses)
	for _, status := range statuses {
		out = append(out, reference(fmt.Sprintf("'%d'", status), written[status], nil)...)
	}
	if previousDefault != nil {
		out = append(out, previousDefault.leading()...)
	}
	out = append(out,
		pad+"default:",
		pad+"  description: Any other error, with the shared error body.",
		pad+"  content:",
		pad+"    application/json:",
		pad+"      schema:",
		fmt.Sprintf("%s        $ref: %s", pad, defaultRef),
	)

	rebuilt := append([]string{}, lines[:start+1]...)
	rebuilt = append(rebuilt, out...)
	rebuilt = append(rebuilt, lines[end:]...)
	return os.WriteFile(path, []byte(strings.Join(rebuilt, "\n")), 0o644)
}

// errorCodesKey lists, on a hand-written response, the error codes the server
// sends with its status that the response's schema does not name.
const errorCodesKey = "x-zitadel-error-codes:"

// setErrorCodeLists writes each status's codes onto its hand-written response in
// methods.yaml, and removes a list no status in codes still needs. The rest of
// the response is left as written.
func setErrorCodeLists(path, operationID string, codes map[int][]string) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(content), "\n")
	start, end, base, entries, err := operationResponses(lines, operationID)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	pad := strings.Repeat(" ", base+4)
	rebuilt := append([]string{}, lines[:start+1]...)
	for _, e := range entries {
		status, _ := strconv.Atoi(e.key)
		listing := false
		for _, line := range e.lines {
			if listing && indent(line) > base+4 {
				continue
			}
			listing = line == pad+errorCodesKey
			if listing {
				continue
			}
			rebuilt = append(rebuilt, line)
			if len(codes[status]) > 0 && responseKeyLine.MatchString(line) && indent(line) == base+2 {
				rebuilt = append(rebuilt, pad+errorCodesKey)
				for _, code := range slices.Sorted(slices.Values(codes[status])) {
					rebuilt = append(rebuilt, pad+"  - "+code)
				}
			}
		}
	}
	rebuilt = append(rebuilt, lines[end:]...)
	return os.WriteFile(path, []byte(strings.Join(rebuilt, "\n")), 0o644)
}

func indent(line string) int {
	return len(line) - len(strings.TrimLeft(line, " "))
}
