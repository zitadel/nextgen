package policy

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// message is the part of a JSON-RPC message that the endpoint decides on.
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

// known are the members that the endpoint reads. Another spelling of them could be
// read by the server and not by the endpoint.
var known = []string{"jsonrpc", "id", "method", "params", "name", "uri", "arguments", "ref", "type", "result", "error"}

// fold gives the same text for every key that a decoder without case can take
// for another one, such as U+017F for s.
func fold(s string) string {
	return strings.Map(func(r rune) rune {
		low := r
		for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
			low = min(low, next)
		}
		return low
	}, s)
}

// lookalike reports a letter outside ASCII that folds to an ASCII letter.
func lookalike(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r >= utf8.RuneSelf && fold(string(r))[0] < utf8.RuneSelf })
}

// exact reports a number that every reader understands the same way.
func exact(n json.Number) bool {
	if strings.ContainsAny(string(n), ".eE") {
		f, err := strconv.ParseFloat(string(n), 64)
		return err == nil && decimal(string(n)) == decimal(strconv.FormatFloat(f, 'g', -1, 64))
	}
	i, err := strconv.ParseInt(string(n), 10, 64)
	return err == nil && i >= -1<<53 && i <= 1<<53
}

// decimal is the value of a number as its significant digits and power of ten.
func decimal(number string) string {
	mantissa, power, _ := strings.Cut(strings.ToLower(strings.TrimPrefix(number, "-")), "e")
	whole, fraction, _ := strings.Cut(mantissa, ".")
	digits := strings.TrimLeft(whole+fraction, "0")
	significant := strings.TrimRight(digits, "0")
	if significant == "" {
		return "0"
	}
	exponent, _ := strconv.Atoi(power)
	return significant + "e" + strconv.Itoa(exponent-len(fraction)+len(digits)-len(significant))
}

// unambiguous refuses what two readers can read in two ways: repeated keys in
// any object, also in another letter case, and numbers of the parameters that
// lose digits.
func unambiguous(data []byte) error {
	if !utf8.Valid(data) {
		return errMessage
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var walk func(depth int, protected, params bool) error
	walk = func(depth int, protected, params bool) error {
		token, err := d.Token()
		if err != nil {
			return errMessage
		}
		// At most 64 levels of objects and arrays, also empty ones.
		if depth >= 64 && (token == json.Delim('{') || token == json.Delim('[')) {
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
				folded := fold(key)
				// The keys of tool arguments are data of the tool.
				if seen[folded] || lookalike(key) || (protected && slices.ContainsFunc(known, func(k string) bool {
					return key != k && folded == fold(k)
				})) {
					return errMessage
				}
				seen[folded] = true
				if err := walk(depth+1, protected && key != "arguments", params || key == "params"); err != nil {
					return err
				}
			}
			_, err = d.Token()
		case json.Delim('['):
			for d.More() {
				if err := walk(depth+1, protected, params); err != nil {
					return err
				}
			}
			_, err = d.Token()
		}
		if n, ok := token.(json.Number); ok && params && !exact(n) {
			return errMessage
		}
		if err != nil {
			return errMessage
		}
		return nil
	}
	if err := walk(0, true, false); err != nil {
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
	if _, err = text(params, "taskId"); err != nil {
		return m, err
	}
	if raw, ok := params["arguments"]; ok {
		if json.Unmarshal(raw, &m.arguments) != nil {
			return m, errMessage
		}
	}
	// Only a completion names its entry in ref. A server ignores it elsewhere,
	// so the endpoint must too.
	if m.method == "completion/complete" {
		ref, err := object(params["ref"])
		if err != nil {
			return m, err
		}
		m.name, m.uri = "", ""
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
	// A broken escape is replaced differently by different decoders.
	if strings.ContainsRune(m.name+m.uri, utf8.RuneError) {
		return m, errMessage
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

// listing reports the methods that show entries.
func listing(method string) bool {
	switch method {
	case "tools/list", "prompts/list", "resources/list", "resources/templates/list":
		return true
	}
	return false
}
