package middleware

import (
	"context"

	"github.com/zitadel/nextgen/internal/domain"
)

// InvokedByMCP names the MCP endpoint as what invoked a request: a tool call
// it replays in-process as the operation's own request, for its caller
// (ADR 092 §2).
const InvokedByMCP = "mcp"

type invokedByKey struct{}

// WithInvokedBy marks ctx as a request the server's own invoker made for its
// caller, as CloudTrail's invokedBy names the service that made a call on
// someone's behalf. The mark is a context value, so no header a client sends
// sets it.
func WithInvokedBy(ctx context.Context, invoker string) context.Context {
	return context.WithValue(ctx, invokedByKey{}, invoker)
}

// InvokedByFromContext is the invoker WithInvokedBy marked ctx with, empty
// for a request a client sent the API itself.
func InvokedByFromContext(ctx context.Context) string {
	invoker, _ := ctx.Value(invokedByKey{}).(string)
	return invoker
}

type mcpCallKey struct{}

// WithMCPCall records on ctx the MCP client behind a tool call the endpoint
// makes, for the request's event. Like the invoker, it is a context value
// that no header sets.
func WithMCPCall(ctx context.Context, call domain.EventMCPMetadata) context.Context {
	return context.WithValue(ctx, mcpCallKey{}, call)
}

// MCPCallFromContext is the client WithMCPCall recorded on ctx, if any.
func MCPCallFromContext(ctx context.Context) (domain.EventMCPMetadata, bool) {
	call, ok := ctx.Value(mcpCallKey{}).(domain.EventMCPMetadata)
	return call, ok
}
