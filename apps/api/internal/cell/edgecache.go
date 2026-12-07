package cell

import (
	"net/http"
	"strings"
)

// The home cell stamps the project's cache policy on every answer, so a hop
// that relays it (another cell, the control plane) enforces the policy from
// the answer itself, whatever its own copy of the placements says.
const (
	EdgeCacheHeader    = "X-Zitadel-Edge-Cache"
	JurisdictionHeader = "X-Zitadel-Jurisdiction"
)

// Edge cache policies a placement carries (Placement.EdgeCache).
const (
	EdgeCacheNone         = "none"
	EdgeCacheJurisdiction = "jurisdiction"
	EdgeCacheGlobal       = "global"
)

// MayCacheIn reports whether a cache in jurisdiction may keep an answer of a
// project with the given policy and jurisdiction. An unknown policy or an
// unknown jurisdiction on either side is "none": only the home cell keeps it.
// Vercel's CDN caches in whatever region a request entered and cannot be
// held to one, so it counts as outside every jurisdiction (jurisdiction "").
func MayCacheIn(policy, projectJurisdiction, jurisdiction string) bool {
	switch policy {
	case EdgeCacheGlobal:
		return true
	case EdgeCacheJurisdiction:
		return projectJurisdiction != "" && projectJurisdiction == jurisdiction
	default:
		return false
	}
}

// credentialed reports whether an answer belongs to one caller: a session,
// a credential or a cookie went in or comes out. No edge keeps such an
// answer, whatever the project allows.
func credentialed(r *http.Request, h http.Header) bool {
	return r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || len(h.Values("Set-Cookie")) > 0
}

// limitEdgeCaching rewrites an answer's caching headers so no shared cache
// (Vercel's CDN, a proxy) keeps it, unless the project's policy is global
// and the answer is nobody's own. A browser may still keep its own copy.
// It runs before the headers are written.
func limitEdgeCaching(r *http.Request, h http.Header, policy, projectJurisdiction string) {
	if policy != "" {
		h.Set(EdgeCacheHeader, policy)
	}
	if projectJurisdiction != "" {
		h.Set(JurisdictionHeader, projectJurisdiction)
	}
	if MayCacheIn(policy, projectJurisdiction, "") && !credentialed(r, h) {
		return
	}
	h.Del("Vercel-CDN-Cache-Control")
	h.Del("Surrogate-Control")
	if cc := h.Get("Cache-Control"); cc != "" {
		h.Set("Cache-Control", privateCacheControl(cc))
	}
	h.Set("CDN-Cache-Control", "no-store")
}

// privateCacheControl keeps what a Cache-Control value tells a browser and
// drops what lets a shared cache keep the answer.
func privateCacheControl(cc string) string {
	var out []string
	private := false
	for _, d := range strings.Split(cc, ",") {
		d = strings.TrimSpace(d)
		name, _, _ := strings.Cut(strings.ToLower(d), "=")
		switch name {
		case "", "public", "s-maxage", "proxy-revalidate":
			continue
		case "private", "no-store":
			private = true
		}
		out = append(out, d)
	}
	if !private {
		out = append([]string{"private"}, out...)
	}
	return strings.Join(out, ", ")
}

// policyFromAnswer is the policy a home cell stamped on its answer; an
// answer without one (a cell of an older version, the control plane's own)
// is "none".
func policyFromAnswer(h http.Header) (policy, jurisdiction string) {
	policy = h.Get(EdgeCacheHeader)
	switch policy {
	case EdgeCacheNone, EdgeCacheJurisdiction, EdgeCacheGlobal:
	default:
		policy = EdgeCacheNone
	}
	return policy, h.Get(JurisdictionHeader)
}

// policyWriter applies a project's edge cache policy to the answer a cell
// gives for it, when the answer starts.
type policyWriter struct {
	http.ResponseWriter
	r            *http.Request
	policy       string
	jurisdiction string
	wrote        bool
}

func (w *policyWriter) WriteHeader(code int) {
	if !w.wrote {
		w.wrote = true
		limitEdgeCaching(w.r, w.Header(), w.policy, w.jurisdiction)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *policyWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

func (w *policyWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *policyWriter) Flush() {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
