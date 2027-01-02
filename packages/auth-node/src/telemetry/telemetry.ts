/**
 * The names of the spans, metrics and attributes. They are the same in every
 * language. No value of them holds a token, a secret, an account name or a
 * query string.
 *
 * @example
 * ```ts
 * subscribeToSpan(ZitadelAttributes.spanLoginStart);
 * ```
 */
export const ZitadelAttributes: Readonly<{
  readonly spanLoginStart: "zitadel.login.start";
  readonly spanLoginCallback: "zitadel.login.callback";
  readonly spanSessionRenew: "zitadel.session.renew";
  readonly spanLogoutStart: "zitadel.logout.start";
  readonly spanLogoutReceive: "zitadel.logout.receive";
  readonly spanTokenVerify: "zitadel.token.verify";
  readonly spanTokenIntrospect: "zitadel.token.introspect";
  readonly spanKeysFetch: "zitadel.keys.fetch";
  readonly spanMetadataFetch: "zitadel.metadata.fetch";
  readonly spanTokenRequest: "zitadel.token.request";
  readonly spanGuardDecide: "zitadel.guard.decide";
  readonly spanMcpCall: "zitadel.mcp.call";
  readonly operation: "zitadel.operation";
  readonly errorCode: "zitadel.error.code";
  readonly serverAddress: "server.address";
  readonly statusCode: "http.response.status_code";
  readonly authorizeSteps: "zitadel.authorize.steps";
  readonly renewalResult: "zitadel.renewal.result";
  readonly logoutRevoke: "zitadel.logout.revoke";
  readonly logoutKind: "zitadel.logout.kind";
  readonly tokenKind: "zitadel.token.kind";
  readonly keysReason: "zitadel.keys.reason";
  readonly grantType: "zitadel.grant.type";
  readonly serverError: "zitadel.server.error";
  readonly guardName: "zitadel.guard.name";
  readonly guardResult: "zitadel.guard.result";
  readonly mcpMethod: "mcp.method.name";
  readonly mcpTool: "zitadel.mcp.tool";
  readonly cacheKind: "zitadel.cache.kind";
  readonly cacheResult: "zitadel.cache.result";
  readonly proofKind: "zitadel.proof.kind";
  readonly metricDuration: "zitadel.auth.duration";
  readonly metricTokenRequests: "zitadel.auth.token.requests";
  readonly metricSessionRenewals: "zitadel.auth.session.renewals";
  readonly metricGuardResults: "zitadel.auth.guard.results";
  readonly metricKeysFetches: "zitadel.auth.keys.fetches";
  readonly metricCacheLookups: "zitadel.auth.cache.lookups";
  readonly metricProofsRepeated: "zitadel.auth.proofs.repeated";
}> = Object.freeze({
  spanLoginStart: "zitadel.login.start",
  spanLoginCallback: "zitadel.login.callback",
  spanSessionRenew: "zitadel.session.renew",
  spanLogoutStart: "zitadel.logout.start",
  spanLogoutReceive: "zitadel.logout.receive",
  spanTokenVerify: "zitadel.token.verify",
  spanTokenIntrospect: "zitadel.token.introspect",
  spanKeysFetch: "zitadel.keys.fetch",
  spanMetadataFetch: "zitadel.metadata.fetch",
  spanTokenRequest: "zitadel.token.request",
  spanGuardDecide: "zitadel.guard.decide",
  spanMcpCall: "zitadel.mcp.call",

  operation: "zitadel.operation",
  errorCode: "zitadel.error.code",
  serverAddress: "server.address",
  statusCode: "http.response.status_code",
  authorizeSteps: "zitadel.authorize.steps",
  renewalResult: "zitadel.renewal.result",
  logoutRevoke: "zitadel.logout.revoke",
  logoutKind: "zitadel.logout.kind",
  tokenKind: "zitadel.token.kind",
  keysReason: "zitadel.keys.reason",
  grantType: "zitadel.grant.type",
  serverError: "zitadel.server.error",
  guardName: "zitadel.guard.name",
  guardResult: "zitadel.guard.result",
  mcpMethod: "mcp.method.name",
  mcpTool: "zitadel.mcp.tool",
  cacheKind: "zitadel.cache.kind",
  cacheResult: "zitadel.cache.result",
  proofKind: "zitadel.proof.kind",

  metricDuration: "zitadel.auth.duration",
  metricTokenRequests: "zitadel.auth.token.requests",
  metricSessionRenewals: "zitadel.auth.session.renewals",
  metricGuardResults: "zitadel.auth.guard.results",
  metricKeysFetches: "zitadel.auth.keys.fetches",
  metricCacheLookups: "zitadel.auth.cache.lookups",
  metricProofsRepeated: "zitadel.auth.proofs.repeated",
});
