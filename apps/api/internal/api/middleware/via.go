package middleware

import "context"

// ViaMCP is the surface a request came through when the MCP endpoint made it
// for its caller (ADR 092 §2): a tool call, replayed in-process as the
// operation's own request.
const ViaMCP = "mcp"

type viaKey struct{}

// WithVia marks ctx as a request that reached the API through via, a surface
// of the server's own and no client's HTTP request. The mark is a context
// value, so no header a client sends sets it.
func WithVia(ctx context.Context, via string) context.Context {
	return context.WithValue(ctx, viaKey{}, via)
}

// ViaFromContext is the surface WithVia marked ctx with, empty for a request
// a client sent the API itself.
func ViaFromContext(ctx context.Context) string {
	via, _ := ctx.Value(viaKey{}).(string)
	return via
}
