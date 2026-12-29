package com.zitadel.auth.telemetry

/**
 * The names of the spans, the attributes and the metrics of the library. They are equal in all
 * Zitadel auth libraries, so a dashboard built for one language reads the others. The span names
 * start with `zitadel.`, the attribute names that come from the HTTP and MCP standards keep the
 * names those standards give, and every metric name starts with `zitadel.auth.`.
 */
object ZitadelAttributes {
    const val SPAN_LOGIN_START = "zitadel.login.start"
    const val SPAN_LOGIN_CALLBACK = "zitadel.login.callback"
    const val SPAN_SESSION_RENEW = "zitadel.session.renew"
    const val SPAN_LOGOUT_START = "zitadel.logout.start"
    const val SPAN_LOGOUT_RECEIVE = "zitadel.logout.receive"
    const val SPAN_TOKEN_VERIFY = "zitadel.token.verify"
    const val SPAN_TOKEN_INTROSPECT = "zitadel.token.introspect"
    const val SPAN_KEYS_FETCH = "zitadel.keys.fetch"
    const val SPAN_METADATA_FETCH = "zitadel.metadata.fetch"
    const val SPAN_TOKEN_REQUEST = "zitadel.token.request"
    const val SPAN_GUARD_DECIDE = "zitadel.guard.decide"
    const val SPAN_MCP_CALL = "zitadel.mcp.call"
    const val OPERATION = "zitadel.operation"
    const val ERROR_CODE = "zitadel.error.code"
    const val SERVER_ADDRESS = "server.address"
    const val STATUS_CODE = "http.response.status_code"
    const val AUTHORIZE_STEPS = "zitadel.authorize.steps"
    const val RENEWAL_RESULT = "zitadel.renewal.result"
    const val LOGOUT_REVOKE = "zitadel.logout.revoke"
    const val LOGOUT_KIND = "zitadel.logout.kind"
    const val TOKEN_KIND = "zitadel.token.kind"
    const val KEYS_REASON = "zitadel.keys.reason"
    const val GRANT_TYPE = "zitadel.grant.type"
    const val SERVER_ERROR = "zitadel.server.error"
    const val GUARD_NAME = "zitadel.guard.name"
    const val GUARD_RESULT = "zitadel.guard.result"
    const val MCP_METHOD = "mcp.method.name"
    const val MCP_TOOL = "zitadel.mcp.tool"
    const val CACHE_KIND = "zitadel.cache.kind"
    const val CACHE_RESULT = "zitadel.cache.result"
    const val PROOF_KIND = "zitadel.proof.kind"
    const val METRIC_DURATION = "zitadel.auth.duration"
    const val METRIC_TOKEN_REQUESTS = "zitadel.auth.token.requests"
    const val METRIC_SESSION_RENEWALS = "zitadel.auth.session.renewals"
    const val METRIC_GUARD_RESULTS = "zitadel.auth.guard.results"
    const val METRIC_KEYS_FETCHES = "zitadel.auth.keys.fetches"
    const val METRIC_CACHE_LOOKUPS = "zitadel.auth.cache.lookups"
    const val METRIC_PROOFS_REPEATED = "zitadel.auth.proofs.repeated"
}
