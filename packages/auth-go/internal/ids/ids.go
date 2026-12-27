// Package ids converts between identifiers and wire strings.
package ids

// Strings converts identifiers to plain wire strings.
func Strings[T ~string](values []T) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = string(v)
	}
	return out
}

// From converts wire strings to identifiers.
func From[T ~string](values []string) []T {
	out := make([]T, len(values))
	for i, v := range values {
		out[i] = T(v)
	}
	return out
}
