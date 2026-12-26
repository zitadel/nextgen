<?php

declare(strict_types=1);

namespace Zitadel\Auth\Telemetry;

/**
 * The span, metric and attribute names, equal in all Zitadel auth libraries.
 */
final readonly class ZitadelAttributes
{
    public const string SPAN_LOGIN_START = 'zitadel.login.start';
    public const string SPAN_LOGIN_CALLBACK = 'zitadel.login.callback';
    public const string SPAN_SESSION_RENEW = 'zitadel.session.renew';
    public const string SPAN_LOGOUT_START = 'zitadel.logout.start';
    public const string SPAN_LOGOUT_RECEIVE = 'zitadel.logout.receive';
    public const string SPAN_TOKEN_VERIFY = 'zitadel.token.verify';
    public const string SPAN_TOKEN_INTROSPECT = 'zitadel.token.introspect';
    public const string SPAN_KEYS_FETCH = 'zitadel.keys.fetch';
    public const string SPAN_METADATA_FETCH = 'zitadel.metadata.fetch';
    public const string SPAN_TOKEN_REQUEST = 'zitadel.token.request';
    public const string SPAN_GUARD_DECIDE = 'zitadel.guard.decide';
    public const string SPAN_MCP_CALL = 'zitadel.mcp.call';

    public const string METRIC_DURATION = 'zitadel.auth.duration';
    public const string METRIC_TOKEN_REQUESTS = 'zitadel.auth.token.requests';
    public const string METRIC_SESSION_RENEWALS = 'zitadel.auth.session.renewals';
    public const string METRIC_GUARD_RESULTS = 'zitadel.auth.guard.results';
    public const string METRIC_KEY_FETCHES = 'zitadel.auth.keys.fetches';
    public const string METRIC_CACHE_LOOKUPS = 'zitadel.auth.cache.lookups';
    public const string METRIC_REPEATED_PROOFS = 'zitadel.auth.proofs.repeated';

    public const string OPERATION = 'zitadel.operation';
    public const string ERROR_CODE = 'zitadel.error.code';
    public const string SERVER_ADDRESS = 'server.address';
    public const string STATUS_CODE = 'http.response.status_code';
    public const string GRANT_TYPE = 'zitadel.grant.type';
    public const string SERVER_ERROR = 'zitadel.server.error';
    public const string RENEWAL_RESULT = 'zitadel.renewal.result';
    public const string GUARD_NAME = 'zitadel.guard.name';
    public const string GUARD_RESULT = 'zitadel.guard.result';
    public const string KEYS_REASON = 'zitadel.keys.reason';
    public const string CACHE_KIND = 'zitadel.cache.kind';
    public const string CACHE_RESULT = 'zitadel.cache.result';
    public const string PROOF_KIND = 'zitadel.proof.kind';
    public const string AUTHORIZE_STEPS = 'zitadel.authorize.steps';
    public const string LOGOUT_REVOKE = 'zitadel.logout.revoke';
    public const string LOGOUT_KIND = 'zitadel.logout.kind';
    public const string TOKEN_KIND = 'zitadel.token.kind';
    public const string MCP_METHOD = 'mcp.method.name';
    public const string MCP_TOOL = 'zitadel.mcp.tool';
}
