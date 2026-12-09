package middleware

import "slices"

import "net/http"

// Chain applies mws to h so the first listed runs outermost — first to see the
// request, last to see the response — matching the top-to-bottom reading order
// of the equivalent nested wrapping.
func Chain(h http.Handler, mws ...func(http.Handler) http.Handler) http.Handler {
	for _, mw := range slices.Backward(mws) {
		h = mw(h)
	}
	return h
}
