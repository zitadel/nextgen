package middleware

import "context"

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
