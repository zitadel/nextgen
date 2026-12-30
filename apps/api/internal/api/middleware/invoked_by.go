package middleware

import (
	"context"
	"strings"

	"github.com/zitadel/nextgen/internal/domain"
)

// What a request came in through, as its events record it. A direct API call
// has none.
const (
	// InvokedByMCP is the MCP endpoint: a tool call it replays in-process as
	// the operation's own request, for its caller (ADR 092 §2).
	InvokedByMCP = "mcp"
	// InvokedByConsole is a browser session of the platform project.
	InvokedByConsole = "console"
	// InvokedByCLI is the zitadel CLI, by its User-Agent: its own word.
	InvokedByCLI = "cli"
)

type invokedByKey struct{}

// WithInvokedBy marks ctx as a request the server's own invoker made for its
// caller, as CloudTrail's invokedBy names the service that made a call on
// someone's behalf. The mark is a context value, so no header a client sends
// sets it.
func WithInvokedBy(ctx context.Context, invoker string) context.Context {
	return context.WithValue(ctx, invokedByKey{}, invoker)
}

// InvokedByFromContext is the invoker WithInvokedBy marked ctx with, else the
// CLI when the request names it, and empty for any other client's.
func InvokedByFromContext(ctx context.Context) string {
	if invoker, ok := ctx.Value(invokedByKey{}).(string); ok {
		return invoker
	}
	if ua, ok := UserAgentFromContext(ctx); ok {
		if header, _ := ua.Info["user_agent"].(string); strings.HasPrefix(header, "zitadel-cli/") {
			return InvokedByCLI
		}
	}
	return ""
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
