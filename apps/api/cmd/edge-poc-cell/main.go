// Command edge-poc-cell is a stub cell for the edge routing POC (Dec 2026).
// It is not part of the server: it answers with what it saw, so a test can
// tell which cell a request reached, whether the routing middleware's key
// arrived, and what path and headers the cell observed.
//
// Lanes (vercel.json):
//   - /edge-poc-cell/{cell}/... : the routing middleware's rewrite target. The
//     path is public, so the stub requires the middleware's key header.
//   - /edge-poc-static/...      : a static rewrite that picks the cell from a
//     cell code inside the project id. No middleware, no key.
//   - /edge-poc-origin/placements/{id} : the placement lookup the middleware
//     reads, guarded by the same key.
//
// The service's request.path transform turns those into /__cell/...,
// /__static/... and /__origin/...; the stub also accepts the raw paths, so a
// missing transform shows up in the answer instead of as a failure.
package main

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

// POC only: not a secret. A real deployment reads it from the environment.
const defaultKey = "edge-poc-not-a-secret"

const (
	projectEU   = "proj_EDGEPOCEU10000000000000000"
	projectUS   = "proj_EDGEPOCUS10000000000000000"
	projectFlip = "proj_EDGEPOCFLIP000000000000000"
)

func main() {
	key := os.Getenv("EDGE_POC_KEY")
	if key == "" {
		key = defaultKey
	}
	region := os.Getenv("VERCEL_REGION")
	cell := "eu1"
	if region == "iad1" {
		cell = "us1"
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	h := &handler{key: key, region: region, cell: cell}
	log.Printf("edge-poc-cell %s (%s) listening on %s", cell, region, port)
	log.Fatal(http.ListenAndServe(":"+port, h))
}

type handler struct {
	key, region, cell string
}

// placementOf is the stub directory. The flip project changes cell every
// minute, to time how fast a move reaches the middleware.
func placementOf(id string, now time.Time) string {
	switch id {
	case projectEU:
		return "eu1"
	case projectUS:
		return "us1"
	case projectFlip:
		if now.Unix()/60%2 == 0 {
			return "eu1"
		}
		return "us1"
	}
	return ""
}

func (h *handler) keyOK(r *http.Request, header string) bool {
	got := r.Header.Get(header)
	return got != "" && subtle.ConstantTimeCompare([]byte(got), []byte(h.key)) == 1
}

// lane splits the observed path into the lane and the path the cell serves.
func lane(path string) (name, rest string, transformed bool) {
	for _, l := range []struct{ name, transformed, raw string }{
		{"cell", "/__cell/", "/edge-poc-cell/"},
		{"static", "/__static/", "/edge-poc-static/"},
		{"origin", "/__origin/", "/edge-poc-origin/"},
	} {
		if strings.HasPrefix(path, l.transformed) {
			return l.name, "/" + strings.TrimPrefix(path, l.transformed), true
		}
		if strings.HasPrefix(path, l.raw) {
			rest = "/" + strings.TrimPrefix(path, l.raw)
			if l.name == "cell" { // drop the {cell} segment
				if i := strings.Index(rest[1:], "/"); i >= 0 {
					rest = rest[i+1:]
				} else {
					rest = "/"
				}
			}
			return l.name, rest, false
		}
	}
	return "", path, false
}

func projectOf(rest string, r *http.Request) string {
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	switch {
	case len(parts) >= 4 && parts[0] == "api" && parts[1] == "v1" && parts[2] == "projects":
		return parts[3]
	case len(parts) >= 2 && parts[0] == "oauth":
		return parts[1]
	case len(parts) >= 3 && parts[0] == "idp" && parts[2] == "callback":
		state, _, _ := strings.Cut(r.URL.Query().Get("state"), ".")
		return state
	}
	return ""
}

func (h *handler) write(w http.ResponseWriter, status int, body map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Zitadel-Cell", h.cell)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	name, rest, transformed := lane(r.URL.Path)

	if name == "origin" {
		if !h.keyOK(r, "X-Zitadel-Placement-Key") {
			h.write(w, http.StatusNotFound, map[string]any{"code": "not_found"})
			return
		}
		id := strings.TrimPrefix(rest, "/placements/")
		placed := placementOf(id, time.Now())
		if placed == "" {
			h.write(w, http.StatusNotFound, map[string]any{"code": "project.not_found"})
			return
		}
		h.write(w, http.StatusOK, map[string]any{"project_id": id, "cell": placed, "served_by": h.cell})
		return
	}

	keyOK := h.keyOK(r, "X-Zitadel-Edge-Key")
	if name == "cell" && !keyOK {
		// Only the routing middleware may reach a cell through this lane.
		h.write(w, http.StatusNotFound, map[string]any{"code": "cell.direct", "cell": h.cell})
		return
	}
	if name == "" {
		h.write(w, http.StatusNotFound, map[string]any{"code": "not_found", "path": r.URL.Path})
		return
	}

	bodyBytes, _ := io.Copy(io.Discard, r.Body)
	project := projectOf(rest, r)
	answer := map[string]any{
		"lane":              name,
		"region":            h.region,
		"cell":              h.cell,
		"path_seen":         r.URL.Path,
		"path_served":       rest,
		"query":             r.URL.RawQuery,
		"path_transformed":  transformed,
		"method":            r.Method,
		"body_bytes":        bodyBytes,
		"edge_key_ok":       keyOK,
		"edge_cell_header":  r.Header.Get("X-Zitadel-Edge-Cell"),
		"x_forwarded_host":  r.Header.Get("X-Forwarded-Host"),
		"x_forwarded_for":   r.Header.Get("X-Forwarded-For"),
		"x_real_ip":         r.Header.Get("X-Real-Ip"),
		"project_id":        project,
		"handler_micros":    time.Since(started).Microseconds(),
		"server_time_milli": time.Now().UnixMilli(),
	}
	if project != "" {
		if placed := placementOf(project, time.Now()); placed != "" && placed != h.cell {
			// Never relay: tell the caller where the project lives.
			answer["code"] = "cell.misdirected"
			answer["project_cell"] = placed
			w.Header().Set("X-Zitadel-Project-Cell", placed)
			h.write(w, http.StatusMisdirectedRequest, answer)
			return
		}
	}
	h.write(w, http.StatusOK, answer)
}
