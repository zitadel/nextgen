import { ZitadelSealer } from "../src/credential/credential.ts";
import { ZitadelMemoryStore, ZitadelStoredSession } from "../src/session/sources.ts";
import { ZitadelAuth } from "../src/auth.ts";
import { ZitadelFakeIssuer } from "../src/testkit/issuer.ts";
import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import ts from "typescript";

import { ZitadelErrorCode } from "../src/failure/failure.ts";
import manifest from "../package.json" with { type: "json" };
import surface from "../public-api.json" with { type: "json" };

const at = (path: string) => fileURLToPath(new URL(`../${path}`, import.meta.url));

function exported(files: readonly string[]): readonly (readonly string[])[] {
  const program = ts.createProgram(files.map(at), {
    noEmit: true,
    allowImportingTsExtensions: true,
    module: ts.ModuleKind.NodeNext,
    moduleResolution: ts.ModuleResolutionKind.NodeNext,
    target: ts.ScriptTarget.ESNext,
  });
  const checker = program.getTypeChecker();
  return files.map((file) => {
    const symbol = checker.getSymbolAtLocation(program.getSourceFile(at(file)) as ts.SourceFile);
    return checker
      .getExportsOfModule(symbol as ts.Symbol)
      .map((found) => found.name)
      .sort();
  });
}

describe("the public names", () => {
  const entries = Object.entries(surface.entries);

  it("has one entry for each export of the package", () => {
    expect(Object.keys(surface.entries)).toEqual(Object.keys(manifest.exports));
  });

  it("lists each name of each entry", () => {
    const names = exported(entries.map(([, entry]) => entry.source));
    expect(Object.fromEntries(entries.map(([key, entry]) => [key, entry.extras]))).toEqual(
      Object.fromEntries(entries.map(([key], index) => [key, names[index]])),
    );
  }, 30_000);

  it("starts each type and class with Zitadel", () => {
    const names = entries.flatMap(([, entry]) => entry.extras);
    expect(names.filter((name) => /^[A-Z]/.test(name) && !name.startsWith("Zitadel"))).toEqual([]);
  });
});

describe("the names that all libraries share", () => {
  const shared: {
    errorCodes: string[];
    environment: string[];
    settings: string[];
    routes: Record<string, string>;
    cookies: Record<string, string>;
    seal: string;
    specs: unknown;
    behaviour: unknown;
    cacheKeys: string[];
  } = {
    errorCodes: [
      "assurance_required",
      "callback_invalid",
      "config_invalid",
      "credential_failed",
      "issuer_mismatch",
      "issuer_not_allowed",
      "login_refused",
      "login_required",
      "permission_missing",
      "proof_invalid",
      "proof_limit_reached",
      "proof_repeated",
      "renewal_refused",
      "server_refused",
      "server_unavailable",
      "session_too_large",
      "store_unavailable",
      "token_expired",
      "token_invalid",
      "try_again",
      "webhook_invalid",
    ],
    environment: [
      "ZITADEL_ISSUER",
      "ZITADEL_CLIENT_ID",
      "ZITADEL_CLIENT_SECRET",
      "ZITADEL_REDIRECT_URL",
      "ZITADEL_SECRET",
      "ZITADEL_SESSION_IDLE",
      "ZITADEL_SESSION_MAX",
      "ZITADEL_URL",
      "ZITADEL_PROJECT_ID",
      "ZITADEL_PROJECT_SECRET",
    ],
    settings: [
      "issuer",
      "clientId",
      "clientSecret",
      "redirectUrl",
      "secrets",
      "lifetime",
      "scopes",
      "defaultReturnTo",
      "leeway",
      "timeout",
      "mfaAcrValues",
      "projectId",
      "projectSecret",
      "loginPath",
      "signIn",
      "trustForwardedHeaders",
      "proxyTimeout",
    ],
    routes: {
      login: "/auth/login",
      callback: "/auth/callback",
      logout: "/auth/logout",
      logoutReturn: "/auth/logout/callback",
      backChannelLogout: "/auth/backchannel-logout",
      hostedProxy: "/__nextgen",
    },
    cookies: {
      session: "__Host-zitadel-session",
      sessionChunks: "__Host-zitadel-session.1 to .9, at most 4000 bytes each",
      attempt: "__Host-zitadel-attempt",
      logoutState: "__Host-zitadel-logout",
      loopbackHttp: "the same names without __Host-",
    },
    seal: 'base64url(0x01 || nonce(12) || AES-256-GCM ciphertext and tag), additional data = purpose, key = HKDF-SHA256(secret, no salt, info "zitadel/v1/"+purpose, 32 bytes)',
    cacheKeys: [
      "zitadel:keys:",
      "zitadel:metadata:",
      "zitadel:token:",
      "zitadel:renewal:",
      "zitadel:introspection:",
      "zitadel:attempt:",
      "zitadel:replay:",
      "zitadel:mcp:",
      "zitadel:mcp:question:",
    ],
    specs: [
      "api_introspect",
      "api_local",
      "assertion_token",
      "back_channel_logout",
      "client_document",
      "cookie_renewal",
      "cookie_session",
      "dependency_injection",
      "discovery",
      "guard",
      "hosted_session",
      "http_signature",
      "issuer",
      "login",
      "logout",
      "loopback",
      "mcp_client",
      "mcp_server",
      "middleware",
      "own_transport",
      "permission",
      "problem_details",
      "refresh",
      "resource_token",
      "revoke",
      "server_refusal",
      "service_token",
      "signed_credential",
      "step_up",
      "stored_session",
      "team_login",
      "team_switch",
      "webhook",
    ],
    behaviour: [
      "Building the library does no network call.",
      "A v4 token is a user token when client_id is not equal to sub, nor to username in a token without sid, and either it has a login claim (auth_time, acr, amr or sid) or its aud contains its client_id. A signed access token of v4.2.0 has no login claim.",
      "A wrong client credential at the token or introspection endpoint is server_refused. invalid_grant or invalid_request on renewal is renewal_refused.",
      "A login attempt is valid for 10 minutes and is used one time.",
      "Metadata issuer equals the configured issuer, character for character. All endpoints are https, or http on a loopback address.",
      "The MCP gate refuses repeated keys, keys in another letter case, batches and invalid UTF-8 before it reads rules.",
      "The MCP gate checks the token before it checks the rules.",
      'The scopes of a session are those of the token set. A login answer without scope means that all asked scopes were granted. A renewal answer without scope keeps the earlier ones. The login attempt cookie holds the asked scopes in "scopes".',
      "An action or a question about an object needs a decider, else config_invalid at start. No session: the answer of the login guard. Allowed: pass. Denied or a decider error: 403 permission_missing, the error is the cause. server_unavailable or store_unavailable: 503.",
      "A session with another actor is refused with 403, unless the function of the application allows that actor. A session without an actor passes.",
      'webhookReplayKey: the replay value of a webhook call is base64url(SHA-256("<t>." + body)), never the signature header.',
      "sharedKeyCache: keys that come from the shared cache do not stop a fetch for an unknown key ID.",
      "authzenMetadataURL: /.well-known/authzen-configuration goes between the host and the path of the decision point identifier (AuthZEN 1.0 section 9.2). A trailing slash of the path is removed.",
      "signatureReplayKey: the replay value of an HTTP message signature is the signature base (the signed data), never the signature bytes.",
      "dpopCheck (vectors/dpop.json): a proof is checked in this order: one DPoP header of at most 4096 bytes and one Authorization header with the DPoP scheme; typ dpop+jwt, a public jwk without private members, an allowed algorithm and the signature; htm, htu (the public address of the API plus the path of the request, never the Host header; at an MCP gate the resource address), iat within the window, jti, ath; cnf.jkt equal to the key thumbprint; the nonce; the replay guard last, so that a refused proof is not used up. A key or binding mismatch is invalid_token, every other refusal of a proof is invalid_dpop_proof, both with code proof_invalid; a repeat is proof_repeated and invalid_dpop_proof; a failing cache is 503 store_unavailable.",
      'dpopReplayKey: the replay value of a proof is "<key thumbprint>.<jti>" with kind dpop, kept until iat plus the window plus one second.',
      "dpopLimit: one user and client, by the sub and client_id of the token (the key thumbprint in place of a missing sub), hold at most 5000 unexpired proofs by default. A new proof over the limit is proof_limit_reached with status 429; a used proof is still proof_repeated. No unexpired proof is removed to make room.",
      "dpopScheme: with a DPoP checker a token with any cnf claim is never accepted as Bearer, a token without cnf is accepted as Bearer only with allowBearer, and the DPoP scheme needs cnf.jkt. Without a DPoP checker the DPoP scheme is invalid_token. Without allowBearer every challenge is one DPoP challenge with algs; with it there is a Bearer and a DPoP challenge, and the one of the used scheme comes first and carries the error.",
      "dpopNonce: the nonce is the seal of the current unix time in seconds with purpose dpop-nonce. It passes while it is at most one window old; after half a window the answer of a passing request carries a new one.",
      "dpopSend: every token endpoint request carries a proof, and no other endpoint does. The server metadata must list the algorithm in dpop_signing_alg_values_supported (else server_refused) and the answer must have token_type DPoP (else proof_invalid and the token is dropped). use_dpop_nonce is retried once, with fresh grant parameters at the token endpoint, and at an API only when the body can be read again. The last nonce is kept for each endpoint. The cache key of a service token includes the key thumbprint.",
      'requestedResources (vectors/resources.json): accessTokenFor serves only a resource that the login asked for, compared as text, else config_invalid. The login attempt cookie holds them in "resources" and their ZITADEL v4 projects in "projects" (resource to project ID). The session has one entry in "resources" for each one, with no access_token until it is fetched, and the v4 project in "project". A new JWT must name the resource in "aud", or with the v4 dialect the project of the resource when there is one, else token_invalid: the token is not kept for the resource, but the returned session holds the rotated refresh token and the application saves it. An opaque token is not checked. With the v4 dialect the new access token also replaces the access token of the login, also when it is refused for the resource, because v4 cancels the old one.',
      "loginScopes: a login asks for openid, the configured scopes or, when none are configured, offline_access, then the scopes of the login and of the dialect. Configured scopes replace offline_access.",
      "A refusal of a guard has an empty body, unless the problem details option is set.",
      'nextgenResourceWithoutGrant: with any dialect but v4, an invalid_target answer to the renewal of accessTokenFor gives login_required. Its loginUrl is the login route with "resource=<the resource>", and the login route sends each "resource" value of its query as a resource of the login. With v4 the answer stays server_refused. Without web routes the loginUrl is empty.',
      "visibleToEveryone (vectors/mcp_gate.json): a gate setting, off by default, and a rule field and _meta key that overrides it for its entry, in the casing of the language. It shows an entry in lists to every caller who can list and never allows a call. false shows it only to callers that the rule of kind, role and team allows. A policy is not asked about an entry that everyone sees.",
      "anonymousListing (vectors/mcp_gate.json): on by default. A caller without a token sees in lists the public entries, the entries without a rule and without a mapping, and the visibleToEveryone entries, with or without a policy engine. Restricted and mapped entries are hidden unless visible to everyone, and the engine is not asked. Listing never allows a call.",
      "sessionClaim (vectors/mcp_gate.json): the first caller with a token claims a session that was opened without one. After that any other caller gets 404, and a request without a token that needs one gets 401. While a session has no owner, a GET or DELETE without a token passes, unless anonymousListing is off. The claim closes a stream that was opened without a token.",
      "addresses and uris (vectors/mcp_gate.json): a default port in the resource URL or an allowed origin equals the portless form. A user before the host, a default port or a final dot does not step around the rule of a single resource.",
      "Hosted mode: ZITADEL_PROJECT_ID without ZITADEL_CLIENT_ID. ZITADEL_URL and ZITADEL_PROJECT_SECRET are required, no OIDC setting is read. There are no login, callback, logout-callback or back-channel routes, and ready needs no network call. loginPath (default /login) is a relative path (vectors/hosted.json loginPaths). proxyTimeout is 5 seconds and limits each call to ZITADEL.",
      'Hosted proxy: it serves /__nextgen/ and /.well-known/oauth-authorization-server/__nextgen/oauth/{project} (vectors/hosted.json proxyPaths, forwardedFor). Another issuer gets 404 {"error":"invalid_request","error_description":"no authorization server at this issuer"}. It sends x-zitadel-login-path (the path of loginPath), x-forwarded-prefix, -host, -proto and -for, keeps the Authorization of the caller, and adds the project secret only to a POST of the session exchange without an Authorization, and then only when: Sec-Fetch-Site is present and is same-origin; else Origin is present and its host equals the application host; else (neither header) always. A failed or slow call is 502.',
      "Hosted session probe (GET /api/v1/projects/{project}/sessions/me): vectors/hosted.json probe. Only a refused cookie is cleared. undecided (no answer): public pages render, the login guard answers 503 with the cookie kept, the signed-out guard passes. A request is probed once.",
      "Hosted cookies (vectors/hosted.json cookieNames): __Host-zitadel_session_{project}, without __Host- only over http on loopback. Without it, the cookie zitadel_session of the server is probed, and copied when it is live and of this project. At sign-in and sign-out it is cleared when it is dead or of this project (sign-out also ends it), also when the DELETE of the caller was refused. A JWT-shaped shared cookie stays. A response that writes a session cookie has Cache-Control private, no-store.",
      "Hosted guards (vectors/hosted.json loginRedirects, pendingSignIn): GET and HEAD without a session redirect to loginPath with next, account_name, flow_purpose and team_id; other methods get 401. A guard on loginPath is 500 config_invalid. StepUp refuses. The signed-out guard (redirectTo default /, local path only) passes anonymous and pending sign-ins, else 302; redirectTo equal to the request path is 500. Team switch goes to loginPath with team_id.",
      "Hosted logout: no probe. The session and a shared one of the project end at ZITADEL with the CSRF token, the cookies are cleared also when ZITADEL does not answer, and the redirect goes to the local return path.",
      "Hosted identity and me reads: the session has identifier, identifierProperty and display from user in the probe answer. me has ten reads (vectors/hosted.json meReads) that send the session cookie __Host-zitadel_session, take extra query values (project_id replaces the project of the path) and fail with server_unavailable (5xx, no answer) or server_refused.",
      "Session tokens of the hosted mode are opaque. JWT session tokens are not read: ZITADEL serves no keys for them.",
    ],
  };
  const source = (readdirSync(at("src"), { recursive: true }) as string[])
    .filter((name) => name.endsWith(".ts"))
    .map((name) => readFileSync(at(`src/${name}`), "utf8"))
    .join("\n");

  it("has the same error codes", () => {
    expect(Object.values(ZitadelErrorCode).sort()).toEqual([...shared.errorCodes].sort());
  });

  it("reads the same variables", () => {
    for (const name of shared.environment) {
      expect(source).toContain(`"${name}"`);
    }
  });

  it("has the same settings", () => {
    const config = readFileSync(at("src/config/config.ts"), "utf8");
    const options = readFileSync(at("src/options.ts"), "utf8");
    // A duration names its unit in Node.
    const unit: Readonly<Record<string, string>> = {
      leeway: "leewaySeconds",
      timeout: "timeoutMs",
      proxyTimeout: "proxyTimeoutMs",
    };
    for (const name of shared.settings) {
      expect(config + options).toContain(` ${unit[name] ?? name}?:`.replace("?:", ""));
    }
  });

  it.each([
    ["login", "GET", 302],
    ["callback", "GET", 400],
    ["logout", "POST", 303],
    ["logoutReturn", "GET", 400],
    ["backChannelLogout", "POST", 400],
  ])("serves the route %s", async (name, method, status) => {
    const issuer = await ZitadelFakeIssuer.create();
    const sessionSource = new ZitadelStoredSession({
      store: new ZitadelMemoryStore(),
      sealer: new ZitadelSealer(issuer.config().secrets ?? []),
      lifetime: { idleSeconds: 3600, maxSeconds: 3600 },
      clock: issuer.clock,
    });
    const auth = new ZitadelAuth(issuer.config(), {
      fetch: issuer.fetch,
      clock: issuer.clock,
      sessionSource,
    });
    const address = `https://app.example.com${shared.routes[name]}`;
    const response = await auth.routes()(new Request(address, { method }));
    expect(response.status).toBe(status);
  });

  it("serves the hosted proxy under the same path", () => {
    expect(source).toContain(`"${shared.routes.hostedProxy}"`);
  });

  it("splits the session cookie in the same way", () => {
    expect(source).toContain("4000");
  });

  it("names the cookies the same", () => {
    for (const name of ["session", "attempt", "logoutState"]) {
      const cookie = (shared.cookies[name] as string).replace("__Host-", "");
      expect(source).toContain(`"${cookie.replace("zitadel-", "")}"`);
    }
  });

  it("uses the same cache keys", () => {
    for (const prefix of shared.cacheKeys) {
      expect(source).toContain(prefix);
    }
  });
});

describe("the node section of the shared names", () => {
  it("lists the public names by area", () => {
    const node: Readonly<Record<string, readonly string[]>> = {
      auth: [
        "ZitadelAuth",
        "ZitadelAuthConfig",
        "ZitadelAuthError",
        "ZitadelAuthOptions",
        "ZitadelErrorCode",
        "ZitadelLifetime",
      ],
      authorize: [
        "ZitadelAssurance",
        "ZitadelAssuranceStep",
        "ZitadelAuthorizeAnswer",
        "ZitadelAuthorizeRequest",
        "ZitadelAuthorizeStep",
        "ZitadelIssuerStep",
        "ZitadelPkceStep",
        "ZitadelResourceStep",
        "ZitadelStateStep",
        "checkAssurance",
        "meetsAssurance",
      ],
      authzen: [
        "ZitadelAuthZenConfig",
        "ZitadelAuthZenDecider",
        "ZitadelAuthZenSource",
        "ZitadelCelSubset",
        "ZitadelCoazEvaluation",
        "ZitadelCoazEvaluator",
        "ZitadelCoazResource",
        "ZitadelEntity",
        "ZitadelEvaluation",
        "ZitadelExpressionEvaluator",
        "ZitadelIdEncoding",
      ],
      client: [
        "ZitadelClientDocument",
        "ZitadelClientInfo",
        "ZitadelFixedRegistration",
        "ZitadelMcpClient",
        "ZitadelMcpClientOptions",
        "ZitadelMemoryTokenStore",
        "ZitadelRegisteredClient",
        "ZitadelRegistration",
        "ZitadelTokenStore",
        "ZitadelTokenStoreOptions",
      ],
      "client/testkit": ["ZitadelContractCase", "registrationContract", "tokenStoreContract"],
      config: [
        "ZitadelAuthConfig",
        "ZitadelLifetime",
        "ZitadelSignInOptions",
        "defaultLoginPath",
        "defaultProxyTimeout",
        "parseLocalPath",
      ],
      credential: [
        "ZitadelAccessToken",
        "ZitadelCredential",
        "ZitadelIdToken",
        "ZitadelPublicCredential",
        "ZitadelRefreshToken",
        "ZitadelSealer",
        "ZitadelSecret",
        "ZitadelSecretCredential",
        "ZitadelSignedCredential",
        "ZitadelTokenRequest",
      ],
      dialect: [
        "ZitadelDialect",
        "ZitadelExpectation",
        "ZitadelPrincipal",
        "ZitadelPrincipalKind",
        "ZitadelTokenVerifier",
        "ZitadelV4Dialect",
        "ZitadelV5Dialect",
        "checkExpectation",
      ],
      failure: [
        "ZitadelAuthError",
        "ZitadelChallenge",
        "ZitadelChallengeFields",
        "ZitadelErrorCode",
        "ZitadelErrorDetails",
        "ZitadelErrorInfo",
        "ZitadelProblem",
        "ZitadelProblemFields",
      ],
      grant: [
        "ZitadelAssertionGrant",
        "ZitadelCodeGrant",
        "ZitadelGrant",
        "ZitadelRefreshGrant",
        "ZitadelRevocation",
        "ZitadelServiceGrant",
        "ZitadelTokenClient",
        "ZitadelTokenRenewer",
        "ZitadelTokenSet",
        "ZitadelWireTokens",
        "fromWireTokens",
        "toWireTokens",
      ],
      guard: [
        "ZitadelActorGuard",
        "ZitadelAllGuards",
        "ZitadelAssuranceGuard",
        "ZitadelGuard",
        "ZitadelGuardContext",
        "ZitadelGuardParts",
        "ZitadelGuardResult",
        "ZitadelGuards",
        "ZitadelLoginGuard",
        "ZitadelPermissionGuard",
        "ZitadelProceed",
        "ZitadelRefuse",
        "ZitadelRejectGuard",
        "ZitadelRejectOptions",
        "ZitadelSignedOutGuard",
        "bearerToken",
        "openSession",
        "refusal",
        "refuse",
        "sessionCookies",
        "wrap",
      ],
      identifier: [
        "ZitadelAudience",
        "ZitadelClientId",
        "ZitadelIdpId",
        "ZitadelIssuer",
        "ZitadelKeyId",
        "ZitadelProjectId",
        "ZitadelResourceUrl",
        "ZitadelRole",
        "ZitadelScope",
        "ZitadelServerSessionId",
        "ZitadelSessionId",
        "ZitadelTeamId",
        "ZitadelUserId",
      ],
      jose: [
        "ZitadelAlgorithm",
        "ZitadelClaims",
        "ZitadelDecrypter",
        "ZitadelJwt",
        "ZitadelJwtExpectation",
        "ZitadelKeyFileSigner",
        "ZitadelKeySet",
        "ZitadelPemDecrypter",
        "ZitadelPemSigner",
        "ZitadelPublicKey",
        "ZitadelSigner",
        "ZitadelStandardAlgorithms",
        "ZitadelThumbprint",
      ],
      login: [
        "ZitadelLogin",
        "ZitadelLoginHook",
        "ZitadelLoginParts",
        "ZitadelLoginResult",
        "ZitadelLoginStartOptions",
        "ZitadelPrompt",
        "ZitadelRedirect",
        "ZitadelReturnTo",
        "loginPageUrl",
        "pendingSignIn",
      ],
      logout: [
        "ZitadelLogout",
        "ZitadelLogoutReceiver",
        "ZitadelLogoutStartOptions",
        "ZitadelLogoutTarget",
      ],
      metadata: ["ZitadelDiscovery", "ZitadelServerMetadata", "isSecureUrl", "parseServerMetadata"],
      middleware: ["ZitadelSessionMiddleware"],
      node: [
        "ZitadelFakeIssuer",
        "ZitadelKeyFileSigner",
        "ZitadelLoopbackLogin",
        "ZitadelLoopbackOptions",
        "nodeClientAddress",
        "nodeContext",
        "toNodeHandler",
        "toNodeMiddleware",
      ],
      permission: [
        "ZitadelAction",
        "ZitadelAnswer",
        "ZitadelDecider",
        "ZitadelObjectRef",
        "ZitadelPermissions",
        "ZitadelQuestion",
        "ZitadelRoleDecider",
        "ZitadelScopeDecider",
        "ZitadelSubject",
      ],
      policy: [
        "ZitadelCoazEvaluation",
        "ZitadelCoazEvaluator",
        "ZitadelCoazMapping",
        "ZitadelCoazResource",
        "ZitadelLoginRule",
        "ZitadelMcpAuthInfo",
        "ZitadelMcpEndpoint",
        "ZitadelMcpEndpointOptions",
        "ZitadelMcpHandler",
        "ZitadelPolicy",
        "ZitadelPolicyMeta",
        "ZitadelProof",
        "ZitadelQuestionResult",
        "ZitadelServerCard",
        "ZitadelTeamRule",
        "ZitadelToolContext",
        "ZitadelUrlAnswer",
        "ZitadelUrlQuestion",
        "ZitadelUrlQuestionState",
        "arg",
        "caller",
        "coaz",
        "create",
        "mcp",
        "parsePolicy",
        "roles",
        "scopes",
      ],
      port: [
        "ZitadelAddOutcome",
        "ZitadelCache",
        "ZitadelCallOptions",
        "ZitadelClock",
        "ZitadelLocker",
        "ZitadelMemoryCache",
        "ZitadelMemoryLocker",
        "ZitadelQuota",
        "ZitadelServices",
        "createServices",
        "systemClock",
      ],
      proof: [
        "ZitadelDPoPChecker",
        "ZitadelDPoPSender",
        "ZitadelHttpSignatureChecker",
        "ZitadelHttpSignatureSender",
        "ZitadelProofChecker",
        "ZitadelProofSender",
        "ZitadelReplayGuard",
      ],
      proxy: ["ZitadelHostedProxy", "ZitadelProxyHeaders", "hostedProxyPath", "wellKnownPath"],
      resource: [
        "ZitadelLocalVerifier",
        "ZitadelProtectedResource",
        "ZitadelProtectedResourceOptions",
        "ZitadelRemoteVerifier",
        "ZitadelResourceDocument",
        "ZitadelTokenFormVerifier",
      ],
      session: [
        "ZitadelCookieSession",
        "ZitadelHostedSession",
        "ZitadelHostedSessionOptions",
        "ZitadelMe",
        "ZitadelMemoryStore",
        "ZitadelOpenedSession",
        "ZitadelSessionIndex",
        "ZitadelSessions",
        "ZitadelStoredSession",
        "ZitadelUserSession",
        "ZitadelUserSessionFields",
        "ZitadelUserSessionRecord",
        "ZitadelUserSessionSource",
        "ZitadelUserSessionStore",
        "cookieName",
        "decodeSession",
        "encodeSession",
        "readCookies",
        "setCookie",
        "withCookies",
      ],
      telemetry: ["ZitadelAttributes", "instrument"],
      testkit: [
        "ZitadelContractCase",
        "ZitadelFakeIssuer",
        "ZitadelFakeRequest",
        "ZitadelFakeUser",
        "ZitadelFixedClock",
        "ZitadelFixedRandom",
        "ZitadelIndexedStore",
        "ZitadelScriptedTransport",
        "algorithmContract",
        "authorizeStepContract",
        "cacheContract",
        "clockContract",
        "credentialContract",
        "deciderContract",
        "decrypterContract",
        "dialectContract",
        "fakeOpaqueToken",
        "fakeSigner",
        "grantContract",
        "guardContract",
        "lockerContract",
        "loginHookContract",
        "logoutReceiverContract",
        "proofCheckerContract",
        "proofSenderContract",
        "sessionIndexContract",
        "sessionSourceContract",
        "sessionStoreContract",
        "signerContract",
        "tokenSourceContract",
        "tokenVerifierContract",
      ],
      token: [
        "ZitadelResourceTokenError",
        "ZitadelServiceTokenSource",
        "ZitadelTokenSource",
        "ZitadelTokens",
        "authorizedFetch",
      ],
      webhook: ["ZitadelWebhookOptions", "ZitadelWebhookVerifier"],
    };
    const areas = Object.entries(surface.entries).map(
      ([key, entry]) => [key === "." ? "auth" : key.slice(2), entry.extras] as const,
    );
    expect(node).toEqual(Object.fromEntries(areas));
  });
});

describe("the guides", () => {
  const headings = (file: string) =>
    [
      ...readFileSync(at(file), "utf8")
        .replaceAll(/```[\s\S]*?```/g, "")
        .matchAll(/^## (.+)$/gm),
    ].map((found) => found[1]);

  it("README.md has the sections of all libraries", () => {
    expect(headings("README.md")).toEqual([
      "Install",
      "Supported frameworks",
      "Quick start",
      "Login",
      "Protect routes",
      "Protect an API",
      "Protect an MCP server",
      "Sessions and logout",
      "Hosted login",
      "Permissions",
      "Configuration",
      "Testing",
      "Examples",
      "License",
    ]);
  });

  it("SKILL.md has the sections of all libraries", () => {
    expect(headings("SKILL.md")).toEqual([
      "Rules",
      "Getting started",
      "Login",
      "Protect routes",
      "Protect an API",
      "Protect an MCP server",
      "Sessions and logout",
      "Hosted login",
      "Permissions",
      "Errors",
      "Testing",
    ]);
  });

  it("SKILL.md has no deeper headings, as in the other libraries", () => {
    expect(readFileSync(at("SKILL.md"), "utf8")).not.toMatch(/^###/m);
  });

  it("README.md names each setting that the library reads", () => {
    const readme = readFileSync(at("README.md"), "utf8");
    const read = readFileSync(at("src/config/config.ts"), "utf8").match(/ZITADEL_[A-Z_]+/g) ?? [];
    const options =
      readFileSync(at("src/options.ts"), "utf8").match(/(?<=readonly )\w+(?=\??:)/g) ?? [];
    const missing = [...read.filter((name) => name !== "ZITADEL_"), ...options].filter(
      (name) => !readme.includes(`\`${name}\``),
    );
    expect(missing).toEqual([]);
  });
});
