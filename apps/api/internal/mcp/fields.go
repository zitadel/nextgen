package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// maxFields bounds the paths one call may name, and maxFieldPath the bytes
// of one, so a call's paths cost the endpoint little to apply and a note
// that names them stays short.
const (
	maxFields    = 64
	maxFieldPath = 256
)

// fieldPath is one path of the fields argument, split once per call.
type fieldPath struct {
	path     string
	segments []string
}

// takesFields reports whether a tool takes the fields argument: its
// operation answers a resource or a page of them, and its answer holds no
// credential. A credential shown once (a new client secret, an invitation's
// link) and cut out by a path the agent named would be lost, as nothing reads
// it again (ADR 092 §2).
func (op operation) takesFields() bool {
	return op.answers.kind != answersOther && !op.returnsSecret
}

// readFields takes the fields argument out of a call's arguments: the
// dot-paths a resource, or each resource of a page, is cut to. A call that
// names none gets the response whole. The argument is the endpoint's own and
// never reaches the API, so it is gone from args once read.
func readFields(op operation, args map[string]json.RawMessage) ([]fieldPath, error) {
	raw, given := args[fieldsArgument]
	if !given || !op.takesFields() {
		// Left in args, an operation that takes no fields refuses it as any
		// argument it does not know.
		return nil, nil
	}
	delete(args, fieldsArgument)
	var paths []string
	// null decodes to no list at all, and is refused as one.
	if err := json.Unmarshal(raw, &paths); err != nil || paths == nil {
		return nil, errors.New("fields takes a list of dot-paths, such as [\"id\", \"payload.operation_id\"]")
	}
	if len(paths) == 0 {
		return nil, errors.New("fields names no path; leave it out to get every field")
	}
	if len(paths) > maxFields {
		return nil, fmt.Errorf("fields names %d paths, and takes at most %d", len(paths), maxFields)
	}
	read := make([]fieldPath, 0, len(paths))
	for _, path := range paths {
		if len(path) > maxFieldPath {
			return nil, fmt.Errorf("fields: a path is %d bytes long, and takes at most %d", len(path), maxFieldPath)
		}
		if path == "" || strings.HasPrefix(path, ".") || strings.HasSuffix(path, ".") || strings.Contains(path, "..") {
			return nil, fmt.Errorf("fields: %q is no dot-path, such as payload.operation_id", path)
		}
		read = append(read, fieldPath{path: path, segments: strings.Split(path, ".")})
	}
	// The shorter paths go first, so a path inside one kept whole (payload,
	// then payload.operation_id) finds it there.
	slices.SortStableFunc(read, func(a, b fieldPath) int { return len(a.segments) - len(b.segments) })
	return read, nil
}

// cut is a success response cut to the paths the call named: the resource,
// or each resource of a page, keeps those paths and loses the rest, and a
// page keeps its next_page_token. A path a resource does not carry is left
// out of it, as `zitadel ... --fields` leaves it out, and a path that
// matched nothing in the whole response is named in a note beside it, so a
// misspelt path does not read as data the project lacks. A body that is not
// the object the document declares is answered as it came.
func cut(op operation, body []byte, paths []fieldPath) *sdk.CallToolResult {
	var whole map[string]any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if decoder.Decode(&whole) != nil || whole == nil {
		return structured(body)
	}
	matched := map[string]bool{}
	var resources []map[string]any
	var kept any
	switch op.answers.kind {
	case answersPage:
		listed, ok := whole[op.answers.items].([]any)
		if !ok && whole[op.answers.items] != nil {
			return structured(body)
		}
		picked := make([]any, 0, len(listed))
		for _, item := range listed {
			resource, ok := item.(map[string]any)
			if !ok {
				picked = append(picked, item)
				continue
			}
			resources = append(resources, resource)
			picked = append(picked, pick(resource, paths, matched))
		}
		page := map[string]any{op.answers.items: picked}
		// Whatever else the page carries is its own, not a resource's:
		// next_page_token above all, without which the agent cannot page on.
		for key, value := range whole {
			if key != op.answers.items {
				page[key] = value
			}
		}
		kept = page
	default:
		resources = append(resources, whole)
		kept = pick(whole, paths, matched)
	}
	encoded, err := encode(kept)
	if err != nil {
		return structured(body)
	}
	result := structured([]byte(encoded))
	var unmatched []string
	for _, path := range paths {
		if !matched[path.path] && !slices.Contains(unmatched, path.path) {
			unmatched = append(unmatched, path.path)
		}
	}
	if len(resources) > 0 && len(unmatched) > 0 {
		misses := unmatchedPaths(unmatched, resources)
		result.Content = append(result.Content, &sdk.TextContent{Text: unmatchedNote(op, misses)})
		if result.Meta == nil {
			result.Meta = sdk.Meta{}
		}
		result.Meta[fieldsMetaKey] = fieldsMeta{Unmatched: misses}
	}
	return result
}

// fieldsMetaKey names, in a result's _meta, what fields made of the call:
// the paths that matched nothing, with the paths each likely meant. The note
// beside the result says the same to a model; this says it to a client that
// reads results as data, which need not parse the note.
const fieldsMetaKey = "zitadel.com/fields"

type fieldsMeta struct {
	Unmatched []unmatchedPath `json:"unmatched"`
}

// unmatchedPath is a fields path that matched nothing in the answer, and the
// answer's paths it likely meant, if any.
type unmatchedPath struct {
	Path  string   `json:"path"`
	Meant []string `json:"meant"`
}

// unmatchedPaths pairs each path that matched nothing with the paths of this
// response it most likely meant: those whose last name, or whole path, reads
// the same without case, underscores, hyphens and dots (object_type for
// schema.objectType). The response is the only source, so the hint holds for
// every operation and an open object (a schema document, an event's payload)
// alike.
func unmatchedPaths(unmatched []string, resources []map[string]any) []unmatchedPath {
	present := presentPaths(resources)
	misses := make([]unmatchedPath, 0, len(unmatched))
	for _, path := range unmatched {
		meant := likelyMeant(path, present)
		if meant == nil {
			meant = []string{}
		}
		misses = append(misses, unmatchedPath{Path: path, Meant: meant})
	}
	return misses
}

// unmatchedNote says which paths matched nothing and what each likely
// meant. Where every path found one, the general advice is left out: the hint
// says more.
func unmatchedNote(op operation, misses []unmatchedPath) string {
	paths := make([]string, 0, len(misses))
	var hints []string
	for _, miss := range misses {
		paths = append(paths, miss.Path)
		if len(miss.Meant) > 0 {
			hints = append(hints, fmt.Sprintf("%s for %s", strings.Join(miss.Meant, " or "), miss.Path))
		}
	}
	note := fmt.Sprintf("fields: %s matched nothing in this response.", strings.Join(paths, ", "))
	if len(hints) > 0 {
		note += " Did you mean " + strings.Join(hints, "; ") + "?"
	}
	if len(hints) < len(misses) {
		note += fmt.Sprintf(" A path names a field of %s, such as id, and a nested one by its parents, such as metadata.client.ip.", subject(op))
	}
	return note
}

// maxHints bounds the paths suggested for one that matched nothing;
// maxInspectedKeys the keys of a response read for them, duplicates across
// resources included, and maxPresentDepth how deep, so a large open object (a
// schema document) costs the note little whatever its size.
const (
	maxHints         = 3
	maxPresentDepth  = 8
	maxInspectedKeys = 4096
)

// presentPaths are the dot-paths the resources carry, objects and their
// fields alike, without going into a list, as a fields path cannot. Only a
// path a fields argument could name is kept: none longer than maxFieldPath,
// and none through a key that is empty or holds a dot, which lookup would
// split. Past maxInspectedKeys the walk stops, wherever it is; likelyMeant
// orders what it found.
func presentPaths(resources []map[string]any) []string {
	seen := map[string]bool{}
	var paths []string
	budget := maxInspectedKeys
	var walk func(node map[string]any, prefix string, depth int)
	walk = func(node map[string]any, prefix string, depth int) {
		for key, value := range node {
			if budget == 0 {
				return
			}
			budget--
			if key == "" || strings.Contains(key, ".") {
				continue
			}
			path := key
			if prefix != "" {
				path = prefix + "." + key
			}
			if len(path) > maxFieldPath {
				continue
			}
			if !seen[path] {
				seen[path] = true
				paths = append(paths, path)
			}
			if child, ok := value.(map[string]any); ok && depth < maxPresentDepth {
				walk(child, path, depth+1)
			}
		}
	}
	for _, resource := range resources {
		if budget == 0 {
			break
		}
		walk(resource, "", 1)
	}
	return paths
}

// likelyMeant are the present paths that path likely meant, shortest first:
// the same last name, or the same whole path, once case, underscores,
// hyphens and dots are set aside.
func likelyMeant(path string, present []string) []string {
	leaf, whole := squash(lastSegment(path)), squash(path)
	var meant []string
	for _, candidate := range present {
		if squash(lastSegment(candidate)) == leaf || squash(candidate) == whole {
			meant = append(meant, candidate)
		}
	}
	slices.SortStableFunc(meant, func(a, b string) int {
		if depth := strings.Count(a, ".") - strings.Count(b, "."); depth != 0 {
			return depth
		}
		return strings.Compare(a, b)
	})
	if len(meant) > maxHints {
		meant = meant[:maxHints]
	}
	return meant
}

func lastSegment(path string) string {
	return path[strings.LastIndex(path, ".")+1:]
}

// squash is a name without case, underscores, hyphens and dots, as an agent
// that guessed its spelling might have written it.
func squash(name string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '_', '-', '.':
			return -1
		}
		return unicode.ToLower(r)
	}, name)
}

func subject(op operation) string {
	if op.answers.kind == answersPage {
		return "each resource the page lists"
	}
	return "the resource"
}

// pick is the part of resource that paths name, nested as it is in resource.
// matched records each path resource carries. paths come shortest first, as
// readFields orders them.
func pick(resource map[string]any, paths []fieldPath, matched map[string]bool) partial {
	kept := partial{}
	for _, path := range paths {
		value, ok := lookup(resource, path.segments)
		if !ok {
			continue
		}
		matched[path.path] = true
		place(kept, path.segments, value)
	}
	return kept
}

// lookup follows segments through nested objects.
func lookup(node map[string]any, segments []string) (any, bool) {
	var value any = node
	for _, segment := range segments {
		object, ok := value.(map[string]any)
		if !ok {
			return nil, false
		}
		value, ok = object[segment]
		if !ok {
			return nil, false
		}
	}
	return value, true
}

// partial is an object pick builds, which a longer path may add to, as
// against an object of the resource's own, which it never writes to.
type partial map[string]any

// place sets value at segments in kept, making the objects on the way. A
// path inside a value kept whole is there already, and kept is left as it is:
// that value is the resource's own, never written to.
func place(kept partial, segments []string, value any) {
	node := kept
	for _, segment := range segments[:len(segments)-1] {
		existing, taken := node[segment]
		if !taken {
			next := partial{}
			node[segment] = next
			node = next
			continue
		}
		next, built := existing.(partial)
		if !built {
			return
		}
		node = next
	}
	last := segments[len(segments)-1]
	if _, taken := node[last]; !taken {
		node[last] = value
	}
}

// encode writes value as the API would: no HTML escaping of what users wrote.
func encode(value any) (string, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return "", err
	}
	return strings.TrimSuffix(out.String(), "\n"), nil
}
