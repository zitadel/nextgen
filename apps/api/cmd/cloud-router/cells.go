package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
)

// A deployment with cells (ADR 103 §8, §11) is routed by a URL map that
// cells-urlmap generates from one list of cells, deploy/cells/cells.json.
// Google's global external Application Load Balancer runs it on Google
// Cloud (deploy/cloud/cells-trial), and this router runs the same file
// locally (ROUTER_URLMAP, cellsrouter.go), so both route by the same rules.
//
// The URL map can only match what the global load balancer matches: full
// paths, path prefixes and path templates (* one segment, ** the rest),
// headers by exact value, prefix or presence (:method included), and query
// parameters by exact value or presence. There are no regular expressions.
// So a project's cell is read from its id's prefix (proj_us1_…), and a
// project secret's cell from the clear-text prefix the server gives it
// (zs_us1_…, domain.CellSecretPrefix).

// CellsConfig is deploy/cells/cells.json: the platform, with the cell it
// runs in its own process, and the remote cells.
type CellsConfig struct {
	Platform PlatformConfig `json:"platform"`
	Cells    []CellConfig   `json:"cells"`
}

// PlatformConfig is the platform's server: the service that runs it and
// its built-in cell.
type PlatformConfig struct {
	Service      string `json:"service"`
	BuiltinCell  string `json:"builtin_cell"`
	Jurisdiction string `json:"jurisdiction"`
	Region       string `json:"region"`
}

// CellConfig is a remote cell (NEXTGEN_ROLE=cell). Its service and backend
// are named after its id. Nearest puts it among the cells a create without
// a residency may land in; a new cell stays out until it is verified and
// active on the platform.
type CellConfig struct {
	ID           string `json:"id"`
	Jurisdiction string `json:"jurisdiction"`
	Region       string `json:"region"`
	Nearest      bool   `json:"nearest"`
}

// The backends every URL map has besides one per remote cell.
const (
	// platformBackend is the platform's server, its built-in cell included.
	platformBackend = "platform"
	// nearestBackend holds the platform's built-in cell and every remote
	// cell marked nearest; the load balancer picks the nearest healthy one.
	nearestBackend = "cells-nearest"
)

// cellsRequestHeadersToRemove are the headers a server takes only from
// another server, never from a client (ADR 103 §7, §8). The servers verify
// them anyway (the assertion's signature and its vouch_sha256); removing
// them at the edge is defence in depth. A URL map removes headers by exact
// name only.
var cellsRequestHeadersToRemove = []string{"X-Zitadel-Cell-Assertion", "X-Zitadel-Cell-Vouch", "X-Zitadel-Invoked-By"}

// The API's prefix and the root alias: every API rule is written for both.
var apiPrefixes = []string{"/api/v1", ""}

// CellsURLMap is what cells-urlmap prints and what the load balancer and
// the router read.
type CellsURLMap struct {
	// Cells are every cell the map routes to, the platform's built-in
	// cell first.
	Cells []URLMapCell `json:"cells"`
	// Backends are the backend services the rules name, each with the
	// cells it holds.
	Backends               []URLMapBackend `json:"backends"`
	DefaultService         string          `json:"default_service"`
	RequestHeadersToRemove []string        `json:"request_headers_to_remove"`
	// RouteRules are tried by ascending priority; the first whose match
	// rules (any of them) match takes the request.
	RouteRules []RouteRule `json:"route_rules"`
}

// URLMapCell is one cell and the service that runs it.
type URLMapCell struct {
	ID           string `json:"id"`
	Service      string `json:"service"`
	Region       string `json:"region"`
	Jurisdiction string `json:"jurisdiction"`
}

// URLMapBackend is one backend service: the cells' services it holds.
type URLMapBackend struct {
	Name  string   `json:"name"`
	Cells []string `json:"cells"`
}

// RouteRule is one route rule: a backend (Service) or an answer of the load
// balancer's own (AbortStatus).
type RouteRule struct {
	Priority    int         `json:"priority"`
	Description string      `json:"description"`
	MatchRules  []MatchRule `json:"match_rules"`
	Service     string      `json:"service,omitempty"`
	AbortStatus int         `json:"abort_status,omitempty"`
}

// MatchRule is one match rule: exactly one of Full, Prefix and Template,
// and every header and query match.
type MatchRule struct {
	Full     string        `json:"full,omitempty"`
	Prefix   string        `json:"prefix,omitempty"`
	Template string        `json:"template,omitempty"`
	Headers  []HeaderMatch `json:"headers,omitempty"`
	Query    []QueryMatch  `json:"query,omitempty"`
}

// HeaderMatch matches one header: exactly one of Exact, Prefix and Present.
type HeaderMatch struct {
	Name    string `json:"name"`
	Exact   string `json:"exact,omitempty"`
	Prefix  string `json:"prefix,omitempty"`
	Present bool   `json:"present,omitempty"`
}

// QueryMatch matches one query parameter: exactly one of Exact and Present.
type QueryMatch struct {
	Name    string `json:"name"`
	Exact   string `json:"exact,omitempty"`
	Present bool   `json:"present,omitempty"`
}

// The route rules' priorities, in blocks, so that adding a cell adds rules
// without moving any other: the load balancer wants each priority once.
const (
	priorityRefused       = 1000
	priorityPlatformQuery = 2000
	prioritySecret        = 3000
	priorityAccess        = 4000
	priorityProject       = 5000
	priorityResidency     = 6000
	priorityCreate        = 7000
	maxCells              = 999
)

// reservedBackends are names no cell can take.
var reservedBackends = []string{platformBackend, nearestBackend, domain.DefaultCellID}

// parseCellsConfig reads and checks cells.json.
func parseCellsConfig(data []byte) (*CellsConfig, error) {
	var c CellsConfig
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("cells.json: %w", err)
	}
	p := c.Platform
	if p.Service == "" || p.Region == "" || p.Jurisdiction == "" {
		return nil, errors.New("cells.json: the platform needs a service, a region and a jurisdiction")
	}
	if !domain.ValidCellID(p.BuiltinCell) || slices.Contains(reservedBackends, p.BuiltinCell) {
		return nil, fmt.Errorf("cells.json: the platform's builtin_cell %q is not a cell id", p.BuiltinCell)
	}
	if len(c.Cells) > maxCells {
		return nil, fmt.Errorf("cells.json: %d cells, at most %d", len(c.Cells), maxCells)
	}
	seen := map[string]bool{p.BuiltinCell: true, p.Service: true}
	for _, cell := range c.Cells {
		if !domain.ValidCellID(cell.ID) || slices.Contains(reservedBackends, cell.ID) {
			return nil, fmt.Errorf("cells.json: %q is not a cell id", cell.ID)
		}
		if seen[cell.ID] {
			return nil, fmt.Errorf("cells.json: cell %s is listed twice or names the platform", cell.ID)
		}
		seen[cell.ID] = true
		if cell.Region == "" || cell.Jurisdiction == "" {
			return nil, fmt.Errorf("cells.json: cell %s needs a region and a jurisdiction", cell.ID)
		}
	}
	return &c, nil
}

// buildCellsURLMap writes the route rules for c, in this order:
//
//  1. the cells' calls (/_cp, /_cell) answer 404: a cell reaches the
//     platform directly;
//  2. a search naming its project in the query is the platform's, which
//     answers 421 naming the project's cell when that is another one;
//  3. a remote cell's project secret (zs_<cell>_…) takes its project's
//     paths, the list of its own project (/projects/query) and its search
//     (/platform/search) to its cell, which alone can open it and forwards
//     the access requests to the platform with its word for it (ADR 103 §5);
//  4. every project's access (role_assignments, members, invitations) is
//     the platform's;
//  5. a remote cell's project paths, issuer, metadata and IdP callbacks go
//     to the cell;
//  6. a create names its cell in ?residency=, the platform's own and any
//     unknown one going to the platform; without one it goes to the
//     nearest cell;
//  7. everything else goes to the platform.
//
// api.SideOfPath and api.SideOfRequest are the servers' side of the same
// split; cells_test.go checks the two agree.
func buildCellsURLMap(c *CellsConfig) *CellsURLMap {
	m := &CellsURLMap{
		DefaultService:         platformBackend,
		RequestHeadersToRemove: cellsRequestHeadersToRemove,
	}
	m.Cells = append(m.Cells, URLMapCell{ID: c.Platform.BuiltinCell, Service: c.Platform.Service, Region: c.Platform.Region, Jurisdiction: c.Platform.Jurisdiction})
	m.Backends = append(m.Backends, URLMapBackend{Name: platformBackend, Cells: []string{c.Platform.BuiltinCell}})
	nearest := URLMapBackend{Name: nearestBackend, Cells: []string{c.Platform.BuiltinCell}}
	for _, cell := range c.Cells {
		m.Cells = append(m.Cells, URLMapCell{ID: cell.ID, Service: cell.ID, Region: cell.Region, Jurisdiction: cell.Jurisdiction})
		m.Backends = append(m.Backends, URLMapBackend{Name: cell.ID, Cells: []string{cell.ID}})
		if cell.Nearest {
			nearest.Cells = append(nearest.Cells, cell.ID)
		}
	}
	m.Backends = append(m.Backends, nearest)

	var refused []MatchRule
	for _, p := range []string{"/_cp", "/_cell"} {
		refused = append(refused, MatchRule{Full: p}, MatchRule{Prefix: p + "/"})
	}
	m.RouteRules = append(m.RouteRules, RouteRule{
		Priority: priorityRefused, Description: "the cells' calls: a cell reaches the platform directly",
		MatchRules: refused, AbortStatus: http.StatusNotFound,
	})

	var namedSearch []MatchRule
	for _, api := range apiPrefixes {
		namedSearch = append(namedSearch, MatchRule{Full: api + "/platform/search", Query: []QueryMatch{{Name: "project_id", Present: true}}})
	}
	m.RouteRules = append(m.RouteRules, RouteRule{
		Priority: priorityPlatformQuery, Description: "a search naming its project in the query: the platform's",
		MatchRules: namedSearch, Service: platformBackend,
	})

	for i, cell := range c.Cells {
		secret := []HeaderMatch{{Name: "Authorization", Prefix: "Bearer " + domain.CellSecretPrefix + cell.ID + "_"}}
		var matches []MatchRule
		for _, api := range apiPrefixes {
			matches = append(matches,
				MatchRule{Prefix: api + "/projects/" + projectPrefix(cell.ID), Headers: secret},
				MatchRule{Full: api + "/projects/query", Headers: secret},
				MatchRule{Full: api + "/platform/search", Headers: secret},
			)
		}
		m.RouteRules = append(m.RouteRules, RouteRule{
			Priority: prioritySecret + i, Description: "a secret of a " + cell.ID + " project: " + cell.ID + " opens it",
			MatchRules: matches, Service: cell.ID,
		})
	}

	var access []MatchRule
	for _, api := range apiPrefixes {
		for _, path := range []string{"role_assignments", "members", "invitations"} {
			t := api + "/projects/*/" + path
			access = append(access, MatchRule{Template: t}, MatchRule{Template: t + "/**"})
		}
	}
	m.RouteRules = append(m.RouteRules, RouteRule{
		Priority: priorityAccess, Description: "a project's access: the platform's",
		MatchRules: access, Service: platformBackend,
	})

	for i, cell := range c.Cells {
		id := projectPrefix(cell.ID)
		var matches []MatchRule
		for _, api := range apiPrefixes {
			matches = append(matches, MatchRule{Prefix: api + "/projects/" + id})
		}
		for _, prefix := range []string{
			"/oauth/",
			"/.well-known/oauth-authorization-server/oauth/",
			"/.well-known/openid-configuration/oauth/",
			"/.well-known/oauth-protected-resource/api/v1/projects/",
			"/.well-known/oauth-protected-resource/projects/",
			// Its IdP callbacks: the SDK's proxy strips its prefix, the
			// instance as the browser's origin keeps it.
			"/idp/",
			httputil.ProxyPrefix + "/idp/",
		} {
			matches = append(matches, MatchRule{Prefix: prefix + id})
		}
		m.RouteRules = append(m.RouteRules, RouteRule{
			Priority: priorityProject + i, Description: "a " + cell.ID + " project's paths, issuer, metadata and IdP callbacks",
			MatchRules: matches, Service: cell.ID,
		})
	}

	post := HeaderMatch{Name: ":method", Exact: http.MethodPost}
	for i, cell := range c.Cells {
		var matches []MatchRule
		for _, api := range apiPrefixes {
			matches = append(matches, MatchRule{Full: api + "/projects", Headers: []HeaderMatch{post}, Query: []QueryMatch{{Name: "residency", Exact: cell.ID}}})
		}
		m.RouteRules = append(m.RouteRules, RouteRule{
			Priority: priorityResidency + i, Description: "a create in " + cell.ID,
			MatchRules: matches, Service: cell.ID,
		})
	}
	var named, unnamed []MatchRule
	for _, api := range apiPrefixes {
		named = append(named, MatchRule{Full: api + "/projects", Headers: []HeaderMatch{post}, Query: []QueryMatch{{Name: "residency", Present: true}}})
		unnamed = append(unnamed, MatchRule{Full: api + "/projects", Headers: []HeaderMatch{post}})
	}
	m.RouteRules = append(m.RouteRules,
		RouteRule{
			Priority: priorityCreate, Description: "a create in the platform's cell, or in a residency no cell here serves, which the platform refuses",
			MatchRules: named, Service: platformBackend,
		},
		RouteRule{
			Priority: priorityCreate + 1, Description: "a create naming no residency: the nearest cell",
			MatchRules: unnamed, Service: nearestBackend,
		},
	)
	return m
}

// projectPrefix is what every id of a project in cell starts with.
func projectPrefix(cell string) string {
	return string(domain.PrefixProject) + "_" + cell + "_"
}

// decide is where the URL map sends req, as the load balancer decides it:
// the first route rule by priority with a match rule that matches, else the
// default service. It answers the rule (nil for the default) and its
// backend, or the status the rule aborts with.
func (m *CellsURLMap) decide(req *http.Request) (*RouteRule, string, int) {
	path := req.URL.EscapedPath()
	for i := range m.RouteRules {
		rule := &m.RouteRules[i]
		for _, match := range rule.MatchRules {
			if match.matches(req, path) {
				return rule, rule.Service, rule.AbortStatus
			}
		}
	}
	return nil, m.DefaultService, 0
}

func (match MatchRule) matches(req *http.Request, path string) bool {
	switch {
	case match.Full != "":
		if path != match.Full {
			return false
		}
	case match.Prefix != "":
		if !strings.HasPrefix(path, match.Prefix) {
			return false
		}
	case match.Template != "":
		re, err := templateRegexp(match.Template)
		if err != nil || !re.MatchString(path) {
			return false
		}
	default:
		return false
	}
	for _, h := range match.Headers {
		value, present := req.Header.Get(h.Name), len(req.Header.Values(h.Name)) > 0
		if h.Name == ":method" {
			value, present = req.Method, true
		}
		switch {
		case h.Present:
			if !present {
				return false
			}
		case h.Exact != "":
			if !present || value != h.Exact {
				return false
			}
		case h.Prefix != "":
			if !present || !strings.HasPrefix(value, h.Prefix) {
				return false
			}
		}
	}
	query := req.URL.Query()
	for _, q := range match.Query {
		values, present := query[q.Name]
		switch {
		case q.Present:
			if !present {
				return false
			}
		case !present || values[0] != q.Exact:
			return false
		}
	}
	return true
}

// templates are the templates read so far, by template: the router reads
// them while it serves.
var templates sync.Map

// templateRegexp reads a path template as the load balancer does: * is one
// non-empty segment, ** (last only) zero or more characters, slashes
// included, and every other segment a literal.
func templateRegexp(template string) (*regexp.Regexp, error) {
	if re, ok := templates.Load(template); ok {
		return re.(*regexp.Regexp), nil
	}
	if !strings.HasPrefix(template, "/") {
		return nil, fmt.Errorf("template %s does not start with /", template)
	}
	segments := strings.Split(template[1:], "/")
	var b strings.Builder
	b.WriteString("^")
	for i, s := range segments {
		b.WriteString("/")
		switch s {
		case "*":
			b.WriteString("[^/]+")
		case "**":
			if i != len(segments)-1 {
				return nil, fmt.Errorf("template %s: ** must be last", template)
			}
			b.WriteString(".*")
		default:
			if strings.ContainsAny(s, "*{}") {
				return nil, fmt.Errorf("template %s: segment %q is not supported", template, s)
			}
			b.WriteString(regexp.QuoteMeta(s))
		}
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil, err
	}
	templates.Store(template, re)
	return re, nil
}

// check refuses a URL map the load balancer or the router cannot run:
// unknown backends, a priority twice, a match rule with no path or two,
// a template with more than the five operators the load balancer takes.
func (m *CellsURLMap) check() error {
	cells := map[string]bool{}
	for _, c := range m.Cells {
		if c.ID == "" || c.Service == "" || cells[c.ID] {
			return fmt.Errorf("urlmap: cell %q is unnamed or listed twice", c.ID)
		}
		cells[c.ID] = true
	}
	backends := map[string]bool{}
	for _, b := range m.Backends {
		if b.Name == "" || backends[b.Name] || len(b.Cells) == 0 {
			return fmt.Errorf("urlmap: backend %q is unnamed, listed twice or empty", b.Name)
		}
		for _, c := range b.Cells {
			if !cells[c] {
				return fmt.Errorf("urlmap: backend %s holds the unknown cell %s", b.Name, c)
			}
		}
		backends[b.Name] = true
	}
	if !backends[m.DefaultService] {
		return fmt.Errorf("urlmap: the default service %q is no backend", m.DefaultService)
	}
	priorities := map[int]bool{}
	for _, r := range m.RouteRules {
		if priorities[r.Priority] {
			return fmt.Errorf("urlmap: priority %d is used twice", r.Priority)
		}
		priorities[r.Priority] = true
		if (r.Service == "") == (r.AbortStatus == 0) {
			return fmt.Errorf("urlmap: rule %d needs a service or an abort status, not both", r.Priority)
		}
		if r.Service != "" && !backends[r.Service] {
			return fmt.Errorf("urlmap: rule %d names the unknown backend %s", r.Priority, r.Service)
		}
		if len(r.MatchRules) == 0 {
			return fmt.Errorf("urlmap: rule %d has no match rule", r.Priority)
		}
		for _, match := range r.MatchRules {
			paths := 0
			for _, p := range []string{match.Full, match.Prefix, match.Template} {
				if p != "" {
					paths++
				}
			}
			if paths != 1 {
				return fmt.Errorf("urlmap: rule %d has a match rule with %d paths", r.Priority, paths)
			}
			if match.Template != "" {
				if _, err := templateRegexp(match.Template); err != nil {
					return fmt.Errorf("urlmap: rule %d: %w", r.Priority, err)
				}
				if strings.Count(match.Template, "*")-strings.Count(match.Template, "**") > 5 {
					return fmt.Errorf("urlmap: rule %d: template %s has more than 5 operators", r.Priority, match.Template)
				}
			}
			for _, h := range match.Headers {
				if h.Name == "" || countSet(h.Exact != "", h.Prefix != "", h.Present) != 1 {
					return fmt.Errorf("urlmap: rule %d: header match %+v", r.Priority, h)
				}
			}
			for _, q := range match.Query {
				if q.Name == "" || countSet(q.Exact != "", q.Present) != 1 {
					return fmt.Errorf("urlmap: rule %d: query match %+v", r.Priority, q)
				}
			}
		}
	}
	return nil
}

func countSet(bs ...bool) int {
	n := 0
	for _, b := range bs {
		if b {
			n++
		}
	}
	return n
}

// readCellsURLMap reads a URL map that cells-urlmap printed.
func readCellsURLMap(data []byte) (*CellsURLMap, error) {
	var m CellsURLMap
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("urlmap: %w", err)
	}
	slices.SortStableFunc(m.RouteRules, func(a, b RouteRule) int { return a.Priority - b.Priority })
	return &m, m.check()
}

// marshalCellsURLMap is the URL map as cells-urlmap prints it.
func marshalCellsURLMap(m *CellsURLMap) ([]byte, error) {
	out, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// printCellsURLMap runs `nextgen-router cells-urlmap CELLS_JSON` and
// prints the URL map as indented JSON.
func printCellsURLMap(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: nextgen-router cells-urlmap CELLS_JSON")
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	c, err := parseCellsConfig(data)
	if err != nil {
		return err
	}
	m := buildCellsURLMap(c)
	if err := m.check(); err != nil {
		return err
	}
	out, err := marshalCellsURLMap(m)
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(out)
	return err
}
