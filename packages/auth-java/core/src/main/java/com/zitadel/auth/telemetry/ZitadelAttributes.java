package com.zitadel.auth.telemetry;

/** The names of spans, attributes and metrics. They are equal in all Zitadel auth libraries. */
public final class ZitadelAttributes {
    public static final String SPAN_LOGIN_START = "zitadel.login.start";
    public static final String SPAN_LOGIN_CALLBACK = "zitadel.login.callback";
    public static final String SPAN_SESSION_RENEW = "zitadel.session.renew";
    public static final String SPAN_LOGOUT_START = "zitadel.logout.start";
    public static final String SPAN_LOGOUT_RECEIVE = "zitadel.logout.receive";
    public static final String SPAN_TOKEN_VERIFY = "zitadel.token.verify";
    public static final String SPAN_TOKEN_INTROSPECT = "zitadel.token.introspect";
    public static final String SPAN_KEYS_FETCH = "zitadel.keys.fetch";
    public static final String SPAN_METADATA_FETCH = "zitadel.metadata.fetch";
    public static final String SPAN_TOKEN_REQUEST = "zitadel.token.request";
    public static final String SPAN_GUARD_DECIDE = "zitadel.guard.decide";
    public static final String SPAN_MCP_CALL = "zitadel.mcp.call";
    public static final String OPERATION = "zitadel.operation";
    public static final String ERROR_CODE = "zitadel.error.code";
    public static final String SERVER_ADDRESS = "server.address";
    public static final String STATUS_CODE = "http.response.status_code";
    public static final String AUTHORIZE_STEPS = "zitadel.authorize.steps";
    public static final String RENEWAL_RESULT = "zitadel.renewal.result";
    public static final String LOGOUT_REVOKE = "zitadel.logout.revoke";
    public static final String LOGOUT_KIND = "zitadel.logout.kind";
    public static final String TOKEN_KIND = "zitadel.token.kind";
    public static final String KEYS_REASON = "zitadel.keys.reason";
    public static final String GRANT_TYPE = "zitadel.grant.type";
    public static final String SERVER_ERROR = "zitadel.server.error";
    public static final String GUARD_NAME = "zitadel.guard.name";
    public static final String GUARD_RESULT = "zitadel.guard.result";
    public static final String MCP_METHOD = "mcp.method.name";
    public static final String MCP_TOOL = "zitadel.mcp.tool";
    public static final String CACHE_KIND = "zitadel.cache.kind";
    public static final String CACHE_RESULT = "zitadel.cache.result";
    public static final String PROOF_KIND = "zitadel.proof.kind";
    public static final String METRIC_DURATION = "zitadel.auth.duration";
    public static final String METRIC_TOKEN_REQUESTS = "zitadel.auth.token.requests";
    public static final String METRIC_SESSION_RENEWALS = "zitadel.auth.session.renewals";
    public static final String METRIC_GUARD_RESULTS = "zitadel.auth.guard.results";
    public static final String METRIC_KEYS_FETCHES = "zitadel.auth.keys.fetches";
    public static final String METRIC_CACHE_LOOKUPS = "zitadel.auth.cache.lookups";
    public static final String METRIC_PROOFS_REPEATED = "zitadel.auth.proofs.repeated";

    private ZitadelAttributes() {
    }
}
