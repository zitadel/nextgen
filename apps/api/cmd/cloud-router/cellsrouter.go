package main

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"

	"go.opentelemetry.io/otel/trace"
)

// CellsRouter runs a cells URL map (cells.go) the way Google's global load
// balancer runs it, for a deployment without one: Docker Compose and the
// cells e2e lane. Each backend's cells are reached at the service URL
// ROUTER_SERVICES names for them.
//
// The load balancer sends a create naming no residency to the nearest
// healthy cell of cells-nearest. Compose has no geography, so the router
// takes the client's X-Client-Region as the region: the first of the
// backend's cells whose jurisdiction it names, else the first cell, the
// platform's own.
type CellsRouter struct {
	m        *CellsURLMap
	backends map[string][]URLMapCell
	proxies  map[string]http.Handler
}

func loadCellsRouter(path, services string) (*CellsRouter, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	m, err := readCellsURLMap(data)
	if err != nil {
		return nil, err
	}
	upstreams, err := parseServices(services)
	if err != nil {
		return nil, err
	}
	return newCellsRouter(m, upstreams)
}

// newCellsRouter refuses a URL map naming a cell whose service upstreams
// lacks: a request for it would have nowhere to go.
func newCellsRouter(m *CellsURLMap, upstreams map[string]*url.URL) (*CellsRouter, error) {
	if err := m.check(); err != nil {
		return nil, err
	}
	cells := map[string]URLMapCell{}
	r := &CellsRouter{m: m, backends: map[string][]URLMapCell{}, proxies: map[string]http.Handler{}}
	remove := func(h http.Header) {
		for _, name := range m.RequestHeadersToRemove {
			h.Del(name)
		}
	}
	for _, c := range m.Cells {
		u, ok := upstreams[c.Service]
		if !ok {
			return nil, fmt.Errorf("ROUTER_SERVICES names no URL for %s, which serves cell %s", c.Service, c.ID)
		}
		cells[c.ID] = c
		if _, ok := r.proxies[c.Service]; !ok {
			r.proxies[c.Service] = newProxy(u, remove, nil)
		}
	}
	for _, b := range m.Backends {
		for _, id := range b.Cells {
			r.backends[b.Name] = append(r.backends[b.Name], cells[id])
		}
	}
	return r, nil
}

// cell is the cell of backend that takes req.
func (r *CellsRouter) cell(backend string, req *http.Request) URLMapCell {
	cells := r.backends[backend]
	if region := req.Header.Get("X-Client-Region"); region != "" && len(cells) > 1 {
		if i := slices.IndexFunc(cells, func(c URLMapCell) bool { return strings.EqualFold(c.Jurisdiction, region) }); i >= 0 {
			return cells[i]
		}
	}
	return cells[0]
}

func (r *CellsRouter) serviceNames() []string {
	names := make([]string, 0, len(r.proxies))
	for name := range r.proxies {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func (r *CellsRouter) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	span := trace.SpanFromContext(req.Context())
	rule, backend, status := r.m.decide(req)
	route := "default"
	if rule != nil {
		route = rule.Description
	}
	if status != 0 {
		name(span, req, route, "refused")
		http.Error(w, http.StatusText(status), status)
		return
	}
	cell := r.cell(backend, req)
	name(span, req, route, cell.Service)
	r.proxies[cell.Service].ServeHTTP(w, req)
}
