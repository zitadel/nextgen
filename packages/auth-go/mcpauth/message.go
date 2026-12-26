package mcpauth

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

// message is the part of a JSON-RPC message that the gate decides on.
type message struct {
	method    string
	name      string
	uri       string
	refType   string
	arguments map[string]any
	id        json.RawMessage
	params    map[string]any
}

var errMessage = errors.New("not one JSON-RPC message")

// known are the members that the gate reads. Another spelling of them could be
// read by the server and not by the gate.
var known = []string{"jsonrpc", "id", "method", "params", "name", "uri", "arguments", "ref", "type", "result", "error"}

// unambiguous refuses repeated keys in any object, also in another letter case.
func unambiguous(data []byte) error {
	if !utf8.Valid(data) {
		return errMessage
	}
	d := json.NewDecoder(bytes.NewReader(data))
	var walk func(depth int, protected bool) error
	walk = func(depth int, protected bool) error {
		if depth > 100 {
			return errMessage
		}
		token, err := d.Token()
		if err != nil {
			return errMessage
		}
		switch token {
		case json.Delim('{'):
			seen := map[string]bool{}
			for d.More() {
				t, err := d.Token()
				key, ok := t.(string)
				if err != nil || !ok {
					return errMessage
				}
				folded := strings.ToLower(key)
				// The keys of tool arguments are data of the tool.
				if seen[folded] || (protected && key != folded && slices.Contains(known, folded)) {
					return errMessage
				}
				seen[folded] = true
				if err := walk(depth+1, protected && key != "arguments"); err != nil {
					return err
				}
			}
			_, err = d.Token()
		case json.Delim('['):
			for d.More() {
				if err := walk(depth+1, protected); err != nil {
					return err
				}
			}
			_, err = d.Token()
		}
		if err != nil {
			return errMessage
		}
		return nil
	}
	if err := walk(0, true); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errMessage
	}
	return nil
}

func text(m map[string]json.RawMessage, key string) (string, error) {
	raw, ok := m[key]
	if !ok {
		return "", nil
	}
	var v string
	if json.Unmarshal(raw, &v) != nil {
		return "", errMessage
	}
	return v, nil
}

func object(raw json.RawMessage) (map[string]json.RawMessage, error) {
	if raw == nil {
		return nil, nil
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return nil, errMessage
	}
	return m, nil
}

// parse reads one message. Batches are not part of MCP.
func parse(data []byte) (message, error) {
	var m message
	if err := unambiguous(data); err != nil {
		return m, err
	}
	top, err := object(json.RawMessage(data))
	if err != nil || top == nil {
		return m, errMessage
	}
	if m.method, err = text(top, "method"); err != nil {
		return m, err
	}
	m.id = top["id"]
	if raw, ok := top["params"]; ok {
		if json.Unmarshal(raw, &m.params) != nil {
			return m, errMessage
		}
	}
	params, err := object(top["params"])
	if err != nil {
		return m, err
	}
	if m.name, err = text(params, "name"); err != nil {
		return m, err
	}
	if m.uri, err = text(params, "uri"); err != nil {
		return m, err
	}
	if raw, ok := params["arguments"]; ok {
		if json.Unmarshal(raw, &m.arguments) != nil {
			return m, errMessage
		}
	}
	ref, err := object(params["ref"])
	if err != nil {
		return m, err
	}
	if ref != nil {
		if m.refType, err = text(ref, "type"); err != nil {
			return m, err
		}
		if m.name, err = text(ref, "name"); err != nil {
			return m, err
		}
		if m.uri, err = text(ref, "uri"); err != nil {
			return m, err
		}
	}
	return m, nil
}

// open reports the methods that a caller without a token can use when listing
// is anonymous.
func open(method string) bool {
	switch method {
	case "initialize", "ping", "server/discover", "tools/list", "prompts/list", "resources/list", "resources/templates/list":
		return true
	}
	return strings.HasPrefix(method, "notifications/")
}
