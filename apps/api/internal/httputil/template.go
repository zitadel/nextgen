package httputil

import "strings"

// TemplateMatches reports whether segs (a path split at "/") is template's,
// an OpenAPI path: a {parameter} segment matches any non-empty one.
func TemplateMatches(template string, segs []string) bool {
	tsegs := strings.Split(template, "/")
	if len(tsegs) != len(segs) {
		return false
	}
	for i, t := range tsegs {
		if strings.HasPrefix(t, "{") {
			if segs[i] == "" {
				return false
			}
			continue
		}
		if t != segs[i] {
			return false
		}
	}
	return true
}
