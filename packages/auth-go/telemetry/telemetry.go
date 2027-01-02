// Package telemetry holds the names of the spans, metrics and attributes of the
// library. They are the same in every language. No value of them ever holds a
// token, a secret, an account name or a query string.
package telemetry

// ZitadelAttribute is one value of a span or a metric.
type ZitadelAttribute struct {
	Key   string
	Value any
}

// The spans of the library.
const (
	SpanLoginStart      = "zitadel.login.start"
	SpanLoginCallback   = "zitadel.login.callback"
	SpanSessionRenew    = "zitadel.session.renew"
	SpanLogoutStart     = "zitadel.logout.start"
	SpanLogoutReceive   = "zitadel.logout.receive"
	SpanTokenVerify     = "zitadel.token.verify"
	SpanTokenIntrospect = "zitadel.token.introspect"
	SpanKeysFetch       = "zitadel.keys.fetch"
	SpanMetadataFetch   = "zitadel.metadata.fetch"
	SpanTokenRequest    = "zitadel.token.request"
	SpanGuardDecide     = "zitadel.guard.decide"
	SpanMCPCall         = "zitadel.mcp.call"
)

// The attributes of the spans and metrics.
const (
	AttributeOperation      = "zitadel.operation"
	AttributeErrorCode      = "zitadel.error.code"
	AttributeServerAddress  = "server.address"
	AttributeStatusCode     = "http.response.status_code"
	AttributeAuthorizeSteps = "zitadel.authorize.steps"
	AttributeRenewalResult  = "zitadel.renewal.result"
	AttributeLogoutRevoke   = "zitadel.logout.revoke"
	AttributeLogoutKind     = "zitadel.logout.kind"
	AttributeTokenKind      = "zitadel.token.kind"
	AttributeKeysReason     = "zitadel.keys.reason"
	AttributeGrantType      = "zitadel.grant.type"
	AttributeServerError    = "zitadel.server.error"
	AttributeGuardName      = "zitadel.guard.name"
	AttributeGuardResult    = "zitadel.guard.result"
	AttributeMCPMethod      = "mcp.method.name"
	AttributeMCPTool        = "zitadel.mcp.tool"
	AttributeCacheKind      = "zitadel.cache.kind"
	AttributeCacheResult    = "zitadel.cache.result"
	AttributeProofKind      = "zitadel.proof.kind"
)

// The metrics of the library.
const (
	MetricDuration        = "zitadel.auth.duration"
	MetricTokenRequests   = "zitadel.auth.token.requests"
	MetricSessionRenewals = "zitadel.auth.session.renewals"
	MetricGuardResults    = "zitadel.auth.guard.results"
	MetricKeysFetches     = "zitadel.auth.keys.fetches"
	MetricCacheLookups    = "zitadel.auth.cache.lookups"
	MetricProofsRepeated  = "zitadel.auth.proofs.repeated"
)
