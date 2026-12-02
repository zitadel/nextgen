package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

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
		return text(string(body))
	}
	matched := map[string]bool{}
	var resources int
	var kept any
	switch op.answers.kind {
	case answersPage:
		listed, ok := whole[op.answers.items].([]any)
		if !ok && whole[op.answers.items] != nil {
			return text(string(body))
		}
		picked := make([]any, 0, len(listed))
		for _, item := range listed {
			resource, ok := item.(map[string]any)
			if !ok {
				picked = append(picked, item)
				continue
			}
			resources++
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
		resources = 1
		kept = pick(whole, paths, matched)
	}
	encoded, err := encode(kept)
	if err != nil {
		return text(string(body))
	}
	result := text(encoded)
	var unmatched []string
	for _, path := range paths {
		if !matched[path.path] && !slices.Contains(unmatched, path.path) {
			unmatched = append(unmatched, path.path)
		}
	}
	if resources > 0 && len(unmatched) > 0 {
		result.Content = append(result.Content, &sdk.TextContent{Text: fmt.Sprintf(
			"fields: %s matched nothing in this response. A path names a field of %s, such as id, and a nested one by its parents, such as metadata.client.ip.",
			strings.Join(unmatched, ", "), subject(op))})
	}
	return result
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
