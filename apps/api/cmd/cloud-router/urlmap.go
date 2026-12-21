package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// The urlmap command turns vercel.json's top-level rules into the rules of a
// Google Cloud load balancer's URL map, for a deployment where each service
// runs as a Cloud Run service of its own behind the load balancer (staging
// and production, deploy/cloud/base/lb.tf) instead of behind this router. It reads
// the file with the router's own rules, so the two can't route apart, and
// main_test.go checks every route against the router.
//
// A URL map has no path-to-regexp. Each source becomes full-path, prefix or
// path-template matches: a parameter that lists literal alternatives, such as
// :resource(projects|users), becomes one match per alternative, a trailing
// (.*) a prefix, a trailing segment made optional by ? a full-path and a
// prefix match, and a plain :name a template variable. A source that needs
// more stops the command, as the router stops at start.

// URLMap is what the urlmap command prints: the routes in the order Vercel
// tries them, the service that answers what no route matches, and the
// headers every response gets.
type URLMap struct {
	Routes         []URLMapRoute  `json:"routes"`
	DefaultService string         `json:"default_service"`
	Headers        []URLMapHeader `json:"headers"`
}

// URLMapRoute is one vercel.json redirect or rewrite. Exactly one of
// Service and Redirect is set.
type URLMapRoute struct {
	Source   string          `json:"source"`
	Matches  []URLMapMatch   `json:"matches"`
	Service  string          `json:"service,omitempty"`
	Redirect *URLMapRedirect `json:"redirect,omitempty"`
}

// URLMapMatch is one match rule; exactly one field is set.
type URLMapMatch struct {
	Full     string `json:"full,omitempty"`
	Prefix   string `json:"prefix,omitempty"`
	Template string `json:"template,omitempty"`
}

// URLMapRedirect replaces the whole path (Path) or the matched prefix
// (Prefix).
type URLMapRedirect struct {
	Path      string `json:"path,omitempty"`
	Prefix    string `json:"prefix,omitempty"`
	Permanent bool   `json:"permanent"`
}

// URLMapHeader is a response header.
type URLMapHeader struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// buildURLMap translates vercel.json for the deployed services. backends maps
// a vercel.json service to the backend that serves it, such as
// console=server for the console the server embeds; a rewrite to a service
// it doesn't name is skipped, as the router skips it.
func buildURLMap(data []byte, backends map[string]string) (*URLMap, error) {
	var c config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("vercel.json: %w", err)
	}
	if len(c.DropRequestHeaders) > 0 {
		// A URL map removes named headers only: dropping by prefix would
		// silently let the rest through.
		return nil, errors.New("dropRequestHeaders is not supported for a deployed service")
	}
	m := &URLMap{}
	for _, h := range c.Headers {
		// Load balancer headers apply to every response of a path matcher,
		// so only rules for every path translate.
		if h.Source != "/(.*)" {
			return nil, fmt.Errorf("header source %s: only /(.*) is supported", h.Source)
		}
		for _, kv := range h.Headers {
			m.Headers = append(m.Headers, URLMapHeader{Key: kv.Key, Value: kv.Value})
		}
	}
	for _, d := range c.Redirects {
		matches, err := translate(d.Source)
		if err != nil {
			return nil, err
		}
		target, err := redirectTarget(d.Source, d.Destination, matches)
		if err != nil {
			return nil, err
		}
		target.Permanent = d.Permanent
		m.Routes = append(m.Routes, URLMapRoute{Source: d.Source, Matches: matches, Redirect: target})
	}
	for _, w := range c.Rewrites {
		dest, err := parseDestination(w.Source, w.Destination)
		if err != nil {
			return nil, err
		}
		if dest.Status != 0 {
			return nil, fmt.Errorf("rewrite %s: a status destination is not supported for a deployed service", w.Source)
		}
		backend, ok := backends[dest.Service]
		if !ok {
			continue
		}
		if len(w.Has) > 0 || len(w.Methods) > 0 {
			return nil, fmt.Errorf("rewrite %s: has conditions and methods are not supported for a deployed service", w.Source)
		}
		if w.Source == "/(.*)" {
			// Everything left: the URL map's default service. Rules after
			// it could never match.
			m.DefaultService = backend
			break
		}
		matches, err := translate(w.Source)
		if err != nil {
			return nil, err
		}
		m.Routes = append(m.Routes, URLMapRoute{Source: w.Source, Matches: matches, Service: backend})
	}
	if m.DefaultService == "" {
		return nil, errors.New("no rewrite of /(.*) names a deployed service for the default")
	}
	return m, nil
}

// segment is one piece of a source: a literal, or a parameter with its regex
// ("" for a plain :name), which a / before it makes optional when optional.
type segment struct {
	literal  string
	param    bool
	name     string
	regex    string
	optional bool
}

var alternatives = regexp.MustCompile(`^[A-Za-z0-9_.-]+(\|[A-Za-z0-9_.-]+)*$`)

// translate turns one source into the matches that select the same paths.
func translate(source string) ([]URLMapMatch, error) {
	segs, err := split(source)
	if err != nil {
		return nil, err
	}
	paths := [][]segment{nil}
	for _, s := range segs {
		if s.param && alternatives.MatchString(s.regex) {
			// One path per alternative: the parameter becomes a literal.
			var next [][]segment
			for alt := range strings.SplitSeq(s.regex, "|") {
				for _, p := range paths {
					lit := segment{literal: alt}
					if s.optional {
						return nil, fmt.Errorf("source %s: an optional list of alternatives is not supported", source)
					}
					next = append(next, append(append([]segment(nil), p...), lit))
				}
			}
			paths = next
			continue
		}
		for i := range paths {
			paths[i] = append(paths[i], s)
		}
	}
	var out []URLMapMatch
	for _, p := range paths {
		ms, err := matchesFor(source, p)
		if err != nil {
			return nil, err
		}
		out = append(out, ms...)
	}
	return out, nil
}

// matchesFor turns a path with no alternatives left into matches.
func matchesFor(source string, segs []segment) ([]URLMapMatch, error) {
	var b strings.Builder
	template := false
	for i, s := range segs {
		last := i == len(segs)-1
		switch {
		case !s.param:
			b.WriteString(s.literal)
		case s.regex == ".*" && last:
			// A trailing catch-all after a literal / is a prefix; with ?
			// the / and all after it are optional, so the path without
			// them matches too.
			prefix := b.String()
			if s.optional {
				if template {
					return nil, fmt.Errorf("source %s: an optional catch-all after a :name is not supported", source)
				}
				return []URLMapMatch{{Full: prefix}, {Prefix: prefix + "/"}}, nil
			}
			if template {
				return nil, fmt.Errorf("source %s: a catch-all after a :name is not supported", source)
			}
			if !strings.HasSuffix(prefix, "/") {
				return nil, fmt.Errorf("source %s: a catch-all must follow a /", source)
			}
			return []URLMapMatch{{Prefix: prefix}}, nil
		case s.regex == "" && !s.optional:
			if !strings.HasSuffix(b.String(), "/") {
				return nil, fmt.Errorf("source %s: a :name must take a whole segment", source)
			}
			b.WriteString("{" + s.name + "}")
			template = true
		default:
			return nil, fmt.Errorf("source %s: parameter %q (%s) is not supported", source, s.name, s.regex)
		}
	}
	if template {
		return []URLMapMatch{{Template: b.String()}}, nil
	}
	return []URLMapMatch{{Full: b.String()}}, nil
}

// split cuts a source into literals and parameters, with the same reading
// of path-to-regexp as compile. A / before an optional parameter belongs to
// the parameter.
func split(source string) ([]segment, error) {
	var segs []segment
	var lit strings.Builder
	flush := func() {
		if lit.Len() > 0 {
			segs = append(segs, segment{literal: lit.String()})
			lit.Reset()
		}
	}
	for i := 0; i < len(source); {
		c := source[i]
		if c == ':' || c == '(' {
			name, regex, n, err := paramParts(source[i:])
			if err != nil {
				return nil, fmt.Errorf("source %s: %w", source, err)
			}
			j := i + n
			optional := j < len(source) && source[j] == '?'
			if optional {
				// The / before it is part of what is optional.
				s := lit.String()
				if !strings.HasSuffix(s, "/") {
					return nil, fmt.Errorf("source %s: ? must follow a /parameter", source)
				}
				lit.Reset()
				lit.WriteString(strings.TrimSuffix(s, "/"))
				j++
			}
			flush()
			segs = append(segs, segment{param: true, name: name, regex: regex, optional: optional})
			i = j
			continue
		}
		if c == '?' || c == '*' || c == '+' || c == '{' || c == ')' {
			return nil, fmt.Errorf("source %s: %q at %d is not supported", source, c, i)
		}
		lit.WriteByte(c)
		i++
	}
	flush()
	return segs, nil
}

// paramParts reads one :name, :name(regex) or (regex) at the start of s.
func paramParts(s string) (name, regex string, n int, err error) {
	group, n, err := param(s)
	if err != nil {
		return "", "", 0, err
	}
	if strings.HasPrefix(s, ":") {
		i := 1
		for i < len(s) && isWord(s[i]) {
			i++
		}
		name = s[1:i]
	}
	switch {
	case strings.HasPrefix(group, "(?P<"):
		body := group[strings.Index(group, ">")+1 : len(group)-1]
		if body == "[^/]+" && !strings.Contains(s[:n], "(") {
			body = ""
		}
		return name, body, n, nil
	default:
		return name, group[1 : len(group)-1], n, nil
	}
}

// redirectTarget turns a redirect's destination into a load balancer
// redirect: a literal path for a full-path source, the destination's literal
// part for a prefix source whose catch-all it ends with.
func redirectTarget(source, destination string, matches []URLMapMatch) (*URLMapRedirect, error) {
	if len(matches) != 1 {
		return nil, fmt.Errorf("redirect %s: a source with %d matches is not supported", source, len(matches))
	}
	switch m := matches[0]; {
	case m.Full != "":
		if strings.ContainsAny(destination, ":(") {
			return nil, fmt.Errorf("redirect %s: a full-path source can't fill %s", source, destination)
		}
		return &URLMapRedirect{Path: destination}, nil
	case m.Prefix != "":
		at := strings.LastIndex(destination, ":")
		if at < 0 || strings.ContainsAny(destination[at+1:], "/(") || strings.ContainsAny(destination[:at], ":(") {
			return nil, fmt.Errorf("redirect %s: destination %s must end with the catch-all", source, destination)
		}
		return &URLMapRedirect{Prefix: destination[:at]}, nil
	default:
		return nil, fmt.Errorf("redirect %s: a template source is not supported", source)
	}
}

// parseBackends reads name=backend pairs, comma-separated.
func parseBackends(value string) (map[string]string, error) {
	backends := map[string]string{}
	for pair := range strings.SplitSeq(value, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		name, backend, ok := strings.Cut(pair, "=")
		if !ok || name == "" || backend == "" {
			return nil, fmt.Errorf("%q is not service=backend", pair)
		}
		backends[name] = backend
	}
	if len(backends) == 0 {
		return nil, errors.New("no service=backend pair")
	}
	return backends, nil
}

// printURLMap runs `nextgen-router urlmap VERCEL_JSON SERVICE=BACKEND,...`
// and prints the URL map as indented JSON.
func printURLMap(args []string) error {
	if len(args) != 2 {
		return errors.New("usage: nextgen-router urlmap VERCEL_JSON SERVICE=BACKEND,...")
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	backends, err := parseBackends(args[1])
	if err != nil {
		return err
	}
	m, err := buildURLMap(data, backends)
	if err != nil {
		return err
	}
	out, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(os.Stdout, "%s\n", out)
	return err
}
