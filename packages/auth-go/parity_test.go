package auth_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/login"
	"go.zitadel.com/auth/proxy"
	"go.zitadel.com/auth/session"
)

// publicNames lists the exported types, functions, constants and variables of
// each package, also of the nested modules.
func publicNames(t *testing.T) map[string][]string {
	t.Helper()
	names := map[string][]string{}
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if slices.Contains([]string{"internal", "spec", "examples", "testdata"}, d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		area := filepath.ToSlash(filepath.Dir(path))
		if area == "." {
			area = "auth"
		}
		add := func(name *ast.Ident) {
			if name.IsExported() {
				names[area] = append(names[area], name.Name)
			}
		}
		for _, declaration := range file.Decls {
			switch d := declaration.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					add(d.Name)
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						add(s.Name)
					case *ast.ValueSpec:
						for _, name := range s.Names {
							add(name)
						}
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, list := range names {
		slices.Sort(list)
	}
	return names
}

// The public names of each area are listed here. A new name changes this list.
func TestPublicNamesMatchParity(t *testing.T) {
	t.Parallel()
	want := map[string][]string{
		"auth": {
			"BackChannelLogoutPath",
			"ErrAssuranceRequired",
			"ErrCallbackInvalid",
			"ErrConfigInvalid",
			"ErrCredentialFailed",
			"ErrIssuerMismatch",
			"ErrIssuerNotAllowed",
			"ErrLoginRefused",
			"ErrLoginRequired",
			"ErrPermissionMissing",
			"ErrProofInvalid",
			"ErrProofLimitReached",
			"ErrProofRepeated",
			"ErrRenewalRefused",
			"ErrServerRefused",
			"ErrServerUnavailable",
			"ErrSessionTooLarge",
			"ErrStoreUnavailable",
			"ErrTokenExpired",
			"ErrTokenInvalid",
			"ErrTryAgain",
			"ErrWebhookInvalid",
			"LoginPath",
			"LogoutPath",
			"LogoutReturnPath",
			"New",
			"WithAlgorithms",
			"WithAllowedPrivateHosts",
			"WithAuthorizeSteps",
			"WithCache",
			"WithClientAddress",
			"WithClock",
			"WithCredential",
			"WithDPoP",
			"WithDecider",
			"WithDecorator",
			"WithDefaultGuard",
			"WithDialect",
			"WithHTTPClient",
			"WithLocker",
			"WithLogger",
			"WithLoginHooks",
			"WithLogoutReceiver",
			"WithProofSender",
			"WithRandom",
			"WithServerMetadata",
			"WithSessionSource",
			"WithSigningKeys",
			"WithTokenVerifier",
			"ZitadelAuth",
			"ZitadelAuthError",
			"ZitadelOption",
			"ZitadelParts",
		},
		"authorize": {
			"Challenge",
			"NewAssuranceStep",
			"NewIssuerStep",
			"NewPKCEStep",
			"NewResourceStep",
			"NewStateStep",
			"ZitadelAssurance",
			"ZitadelAssuranceStep",
			"ZitadelAuthorizeAnswer",
			"ZitadelAuthorizeRequest",
			"ZitadelAuthorizeStep",
			"ZitadelIssuerStep",
			"ZitadelPKCEStep",
			"ZitadelResourceStep",
			"ZitadelStateStep",
		},
		"authzen": {
			"IDEncodingNone",
			"IDEncodingOpenFGA",
			"New",
			"ZitadelAuthZenConfig",
			"ZitadelAuthZenDecider",
			"ZitadelCELSubset",
			"ZitadelEntity",
			"ZitadelEvaluation",
			"ZitadelExpressionEvaluator",
			"ZitadelIDEncoding",
		},
		"client": {
			"NewClient",
			"NewClientDocument",
			"NewFixedRegistration",
			"NewMemoryTokenStore",
			"WithAllowedIssuers",
			"WithAppClientServers",
			"WithCacheFor",
			"WithLoginScopes",
			"WithMaxStepUps",
			"WithRedirectURL",
			"WithRegistrations",
			"WithServerScopes",
			"WithSigner",
			"WithStore",
			"ZitadelClientDocument",
			"ZitadelClientInfo",
			"ZitadelClientOption",
			"ZitadelDocumentOption",
			"ZitadelFixedRegistration",
			"ZitadelMCPClient",
			"ZitadelMemoryTokenStore",
			"ZitadelRegisteredClient",
			"ZitadelRegistration",
			"ZitadelTokenStore",
		},
		"client/testkit": {
			"TestRegistration",
			"TestTokenStore",
		},
		"config": {
			"DefaultLeeway",
			"DefaultLoginPath",
			"DefaultProxyTimeout",
			"FromEnv",
			"NoLeeway",
			"ParseLocalPath",
			"ZitadelAuthConfig",
			"ZitadelLifetime",
			"ZitadelSignInOptions",
		},
		"credential": {
			"MinSecretLength",
			"NewAccessToken",
			"NewIDToken",
			"NewPublicCredential",
			"NewRefreshToken",
			"NewSealer",
			"NewSecret",
			"NewSecretCredential",
			"NewSignedCredential",
			"SecretInBody",
			"ZitadelAccessToken",
			"ZitadelCredential",
			"ZitadelIDToken",
			"ZitadelPublicCredential",
			"ZitadelRefreshToken",
			"ZitadelSealer",
			"ZitadelSecret",
			"ZitadelSecretCredential",
			"ZitadelSecretOption",
			"ZitadelSignedCredential",
			"ZitadelTokenRequest",
		},
		"dialect": {
			"NewV4",
			"NewV5",
			"ServiceKind",
			"UserKind",
			"ZitadelDialect",
			"ZitadelExpectation",
			"ZitadelPrincipal",
			"ZitadelPrincipalKind",
			"ZitadelTokenVerifier",
			"ZitadelV4Dialect",
			"ZitadelV5Dialect",
		},
		"failure": {
			"Cause",
			"CodeAssuranceRequired",
			"CodeCallbackInvalid",
			"CodeConfigInvalid",
			"CodeCredentialFailed",
			"CodeIssuerMismatch",
			"CodeIssuerNotAllowed",
			"CodeLoginRefused",
			"CodeLoginRequired",
			"CodeOf",
			"CodePermissionMissing",
			"CodeProofInvalid",
			"CodeProofLimitReached",
			"CodeProofRepeated",
			"CodeRenewalRefused",
			"CodeServerRefused",
			"CodeServerUnavailable",
			"CodeSessionTooLarge",
			"CodeStoreUnavailable",
			"CodeTokenExpired",
			"CodeTokenInvalid",
			"CodeTryAgain",
			"CodeWebhookInvalid",
			"Field",
			"LoginRefused",
			"LoginURL",
			"New",
			"ParseChallenge",
			"Server",
			"Standard",
			"ZitadelAuthError",
			"ZitadelChallenge",
			"ZitadelErrorCode",
			"ZitadelErrorOption",
			"ZitadelProblem",
		},
		"gin": {
			"CurrentPrincipal",
			"CurrentSession",
			"Register",
			"Require",
			"Routes",
			"Session",
		},
		"gin/ginauthtest": {
			"NewFakeUser",
			"ZitadelFakeUser",
		},
		"grant": {
			"MetadataSource",
			"NewRevocation",
			"NewTokenClient",
			"NewTokenRenewer",
			"ZitadelAssertionGrant",
			"ZitadelCodeGrant",
			"ZitadelGrant",
			"ZitadelRefreshGrant",
			"ZitadelRevocation",
			"ZitadelServiceGrant",
			"ZitadelTokenClient",
			"ZitadelTokenRenewer",
			"ZitadelTokenSet",
		},
		"guard": {
			"All",
			"BearerToken",
			"InTeam",
			"Middleware",
			"NewActor",
			"NewGuards",
			"NewLogin",
			"NewLoginWithSignIn",
			"NewPermission",
			"NewReject",
			"NewRole",
			"NewSessionReject",
			"NewSignedOut",
			"NewStepUp",
			"PrincipalFrom",
			"Proceed",
			"Redirect",
			"Refuse",
			"WithCallers",
			"WithCause",
			"WithChallenge",
			"WithExpectation",
			"WithHeader",
			"WithProblem",
			"WithProofs",
			"ZitadelActorGuard",
			"ZitadelAllGuards",
			"ZitadelAssuranceGuard",
			"ZitadelBodyLimiter",
			"ZitadelGuard",
			"ZitadelGuardOption",
			"ZitadelGuardParts",
			"ZitadelGuardResult",
			"ZitadelGuards",
			"ZitadelLoginGuard",
			"ZitadelPermissionGuard",
			"ZitadelRefuseOption",
			"ZitadelRejectGuard",
			"ZitadelSignedOutGuard",
		},
		"identifier": {
			"ZitadelAudience",
			"ZitadelClientID",
			"ZitadelIdpID",
			"ZitadelIssuer",
			"ZitadelKeyID",
			"ZitadelProjectID",
			"ZitadelResourceURL",
			"ZitadelRole",
			"ZitadelScope",
			"ZitadelServerSessionID",
			"ZitadelSessionID",
			"ZitadelTeamID",
			"ZitadelUserID",
		},
		"jose": {
			"Claim",
			"ES256",
			"ES384",
			"EdDSA",
			"FromCryptoSigner",
			"MarshalJWK",
			"NewFixedKeySet",
			"NewKeyFileSigner",
			"NewKeySet",
			"NewPEMDecrypter",
			"NewPEMSigner",
			"OpenKeyFile",
			"PS256",
			"Parse",
			"RS256",
			"Sign",
			"StandardAlgorithms",
			"Thumbprint",
			"ZitadelAlgorithm",
			"ZitadelClaims",
			"ZitadelDecrypter",
			"ZitadelJWT",
			"ZitadelKeyFileSigner",
			"ZitadelKeySet",
			"ZitadelPEMDecrypter",
			"ZitadelPEMSigner",
			"ZitadelPublicKey",
			"ZitadelSigner",
			"ZitadelStandardAlgorithms",
			"ZitadelThumbprint",
		},
		"login": {
			"AttemptName",
			"KeySource",
			"LoginPageURL",
			"NewLogin",
			"NewLoopbackLogin",
			"ParseReturnTo",
			"PendingSignIn",
			"PromptConsent",
			"PromptCreate",
			"PromptLogin",
			"PromptNone",
			"PromptSelectAccount",
			"WithRequest",
			"WithTimeout",
			"ZitadelLogin",
			"ZitadelLoginHook",
			"ZitadelLoginParts",
			"ZitadelLoginResult",
			"ZitadelLoginStartOptions",
			"ZitadelLoopbackLogin",
			"ZitadelLoopbackOption",
			"ZitadelPrompt",
			"ZitadelRedirect",
			"ZitadelReturnTo",
		},
		"logout": {
			"NewLogout",
			"ZitadelLogout",
			"ZitadelLogoutParts",
			"ZitadelLogoutReceiver",
			"ZitadelLogoutStartOptions",
			"ZitadelLogoutTarget",
		},
		"metadata": {
			"NewDiscovery",
			"Parse",
			"ZitadelDiscovery",
			"ZitadelServerMetadata",
		},
		"middleware": {
			"NewSessionMiddleware",
			"ZitadelSessionMiddleware",
		},
		"otelauth": {
			"Instrument",
		},
		"permission": {
			"Action",
			"Decide",
			"Role",
			"Scope",
			"WithObject",
			"WithTeam",
			"ZitadelAction",
			"ZitadelAnswer",
			"ZitadelDecider",
			"ZitadelObjectRef",
			"ZitadelQuestion",
			"ZitadelQuestionOption",
			"ZitadelRoleDecider",
			"ZitadelScopeDecider",
			"ZitadelSubject",
		},
		"policy": {
			"AccessKey",
			"Arg",
			"CallerFrom",
			"Coaz",
			"CoazKey",
			"Create",
			"MCP",
			"ProofDPoP",
			"Roles",
			"Scopes",
			"Serve",
			"WithAllowedOrigins",
			"WithAnonymousListing",
			"WithAudiences",
			"WithAuthZen",
			"WithBodyLimit",
			"WithCallers",
			"WithConsentOrigins",
			"WithDecider",
			"WithExpressionEvaluator",
			"WithHosts",
			"WithIntrospection",
			"WithMFAAcrValues",
			"WithProofs",
			"WithResourceURL",
			"WithScopes",
			"WithStreamableHTTPOptions",
			"WithVisibleToEveryone",
			"ZitadelCoazEvaluation",
			"ZitadelCoazEvaluator",
			"ZitadelCoazResource",
			"ZitadelLoginRule",
			"ZitadelMCPEndpoint",
			"ZitadelPolicy",
			"ZitadelPolicyOption",
			"ZitadelProof",
			"ZitadelServerCard",
			"ZitadelTeamRule",
			"ZitadelURLAnswer",
			"ZitadelURLQuestion",
			"ZitadelURLQuestionState",
		},
		"port": {
			"DefaultMaxEntries",
			"DefaultTimeout",
			"NewMemoryCache",
			"NewMemoryLocker",
			"OutcomeAdded",
			"OutcomeOverLimit",
			"OutcomePresent",
			"ZitadelAddOutcome",
			"ZitadelCache",
			"ZitadelLocker",
			"ZitadelMemoryCache",
			"ZitadelMemoryLocker",
			"ZitadelObserver",
			"ZitadelOperationEnd",
			"ZitadelQuota",
			"ZitadelServices",
		},
		"proof": {
			"NewDPoPChecker",
			"NewDPoPSender",
			"NewHTTPSignatureChecker",
			"NewHTTPSignatureSender",
			"NewReplayGuard",
			"WithAllowBearer",
			"WithDPoPAlgorithms",
			"WithMaxAge",
			"WithMaxProofsPerUser",
			"WithNonce",
			"WithReplayGuard",
			"WithSenderClock",
			"WithTag",
			"WithWindow",
			"ZitadelBindingChecker",
			"ZitadelCheckerOption",
			"ZitadelDPoPChecker",
			"ZitadelDPoPOption",
			"ZitadelDPoPSender",
			"ZitadelHTTPSignatureChecker",
			"ZitadelHTTPSignatureSender",
			"ZitadelProofChecker",
			"ZitadelProofSender",
			"ZitadelReplayGuard",
			"ZitadelSignatureOption",
		},
		"proxy": {
			"NewHostedProxy",
			"Path",
			"WellKnownPath",
			"WithClientAddress",
			"WithLoginPath",
			"ZitadelHostedProxy",
			"ZitadelProxyHeaders",
			"ZitadelProxyOption",
		},
		"resource": {
			"CacheFor",
			"NewLocalVerifier",
			"NewLocalVerifierFrom",
			"NewProtectedResource",
			"NewRemoteVerifier",
			"PrincipalFrom",
			"WithAudiences",
			"WithCallers",
			"WithIntrospection",
			"WithProblemDetails",
			"WithProofs",
			"WithRoles",
			"WithScopes",
			"ZitadelIntrospectionOption",
			"ZitadelLocalVerifier",
			"ZitadelProtectedResource",
			"ZitadelRemoteVerifier",
			"ZitadelResourceDocument",
			"ZitadelResourceGuard",
			"ZitadelResourceOption",
			"ZitadelResourceParts",
		},
		"session": {
			"CallTimeout",
			"CookieName",
			"From",
			"Insecure",
			"NewCookie",
			"NewHosted",
			"NewMemoryStore",
			"NewSessions",
			"NewStored",
			"PerRequestOrigin",
			"TrustForwardedHeaders",
			"ZitadelCookieOption",
			"ZitadelCookieSession",
			"ZitadelHostedOption",
			"ZitadelHostedSession",
			"ZitadelMe",
			"ZitadelMemoryStore",
			"ZitadelSessionIndex",
			"ZitadelSessions",
			"ZitadelStoredSession",
			"ZitadelUserSession",
			"ZitadelUserSessionRecord",
			"ZitadelUserSessionSource",
			"ZitadelUserSessionStore",
		},
		"telemetry": {
			"AttributeAuthorizeSteps",
			"AttributeCacheKind",
			"AttributeCacheResult",
			"AttributeErrorCode",
			"AttributeGrantType",
			"AttributeGuardName",
			"AttributeGuardResult",
			"AttributeKeysReason",
			"AttributeLogoutKind",
			"AttributeLogoutRevoke",
			"AttributeMCPMethod",
			"AttributeMCPTool",
			"AttributeOperation",
			"AttributeProofKind",
			"AttributeRenewalResult",
			"AttributeServerAddress",
			"AttributeServerError",
			"AttributeStatusCode",
			"AttributeTokenKind",
			"MetricCacheLookups",
			"MetricDuration",
			"MetricGuardResults",
			"MetricKeysFetches",
			"MetricProofsRepeated",
			"MetricSessionRenewals",
			"MetricTokenRequests",
			"SpanGuardDecide",
			"SpanKeysFetch",
			"SpanLoginCallback",
			"SpanLoginStart",
			"SpanLogoutReceive",
			"SpanLogoutStart",
			"SpanMCPCall",
			"SpanMetadataFetch",
			"SpanSessionRenew",
			"SpanTokenIntrospect",
			"SpanTokenRequest",
			"SpanTokenVerify",
			"ZitadelAttribute",
		},
		"testkit": {
			"AsService",
			"NewFakeIssuer",
			"NewFakeUser",
			"NewFixedClock",
			"NewFixedRandom",
			"NewScriptedTransport",
			"TestAlgorithm",
			"TestAuthorizeStep",
			"TestCache",
			"TestClock",
			"TestCredential",
			"TestDecider",
			"TestDecrypter",
			"TestDialect",
			"TestGrant",
			"TestGuard",
			"TestLocker",
			"TestLoginHook",
			"TestLogoutReceiver",
			"TestProofChecker",
			"TestProofSender",
			"TestSessionIndex",
			"TestSessionSource",
			"TestSessionStore",
			"TestSigner",
			"TestTokenSource",
			"TestTokenVerifier",
			"WithMFA",
			"WithRole",
			"WithScope",
			"WithTeam",
			"ZitadelFakeIssuer",
			"ZitadelFakeUser",
			"ZitadelFakeUserOption",
			"ZitadelFixedClock",
			"ZitadelFixedRandom",
			"ZitadelIndexedStore",
			"ZitadelScriptedTransport",
		},
		"token": {
			"Client",
			"NewTokens",
			"WithBaseTransport",
			"WithProjects",
			"WithProof",
			"WithResource",
			"WithScopes",
			"ZitadelClientOption",
			"ZitadelServiceTokenSource",
			"ZitadelSourceOption",
			"ZitadelTokenSource",
			"ZitadelTokens",
			"ZitadelTokensParts",
		},
		"webhook": {
			"NewVerifier",
			"SignatureHeader",
			"WithBodyLimit",
			"WithDecrypter",
			"WithIssuerKeys",
			"WithReplayGuard",
			"WithTolerance",
			"WithoutReplayGuard",
			"ZitadelWebhookOption",
			"ZitadelWebhookVerifier",
		},
	}
	got := publicNames(t)
	for area := range got {
		if !slices.Equal(got[area], want[area]) {
			t.Error("public names differ in", area)
		}
	}
	for area := range want {
		if _, ok := got[area]; !ok {
			t.Error("the public names have an unknown area", area)
		}
	}
}

func TestSharedErrorCodesMatchTheVectors(t *testing.T) {
	t.Parallel()
	want := []string{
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
	}
	var codes []string
	for _, c := range []struct{ Code string }{
		{
			Code: "assurance_required",
		},
		{
			Code: "callback_invalid",
		},
		{
			Code: "config_invalid",
		},
		{
			Code: "credential_failed",
		},
		{
			Code: "issuer_mismatch",
		},
		{
			Code: "issuer_not_allowed",
		},
		{
			Code: "login_refused",
		},
		{
			Code: "login_required",
		},
		{
			Code: "permission_missing",
		},
		{
			Code: "proof_invalid",
		},
		{
			Code: "proof_limit_reached",
		},
		{
			Code: "proof_repeated",
		},
		{
			Code: "renewal_refused",
		},
		{
			Code: "server_refused",
		},
		{
			Code: "server_unavailable",
		},
		{
			Code: "session_too_large",
		},
		{
			Code: "store_unavailable",
		},
		{
			Code: "token_expired",
		},
		{
			Code: "token_invalid",
		},
		{
			Code: "try_again",
		},
		{
			Code: "webhook_invalid",
		},
	} {
		codes = append(codes, c.Code)
	}
	if !slices.Equal(codes, want) {
		t.Fatal(want)
	}
}

// The names that every library shares are those of the code.
func TestSharedNamesMatchParity(t *testing.T) {
	t.Parallel()
	shared := struct {
		Environment, Settings, Specs []string
		Routes, Cookies              map[string]string
	}{
		Environment: []string{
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
		},
		Settings: []string{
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
		},
		Specs: []string{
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
			"team_login",
			"team_switch",
			"webhook",
		},
		Routes: map[string]string{
			"login":             "/auth/login",
			"callback":          "/auth/callback",
			"logout":            "/auth/logout",
			"logoutReturn":      "/auth/logout/callback",
			"backChannelLogout": "/auth/backchannel-logout",
			"hostedProxy":       "/__nextgen",
		},
		Cookies: map[string]string{
			"session":       "__Host-zitadel-session",
			"sessionChunks": "__Host-zitadel-session.1 to .9, at most 4000 bytes each",
			"attempt":       "__Host-zitadel-attempt",
			"logoutState":   "__Host-zitadel-logout",
			"loopbackHttp":  "the same names without __Host-",
		},
	}

	source, err := os.ReadFile("config/config.go")
	if err != nil {
		t.Fatal(err)
	}
	environment := regexp.MustCompile(`ZITADEL_[A-Z_]*[A-Z]`).FindAllString(string(source), -1)
	slices.Sort(environment)
	want := slices.Sorted(slices.Values(shared.Environment))
	if !slices.Equal(slices.Compact(environment), want) {
		t.Error("environment", environment)
	}

	var settings []string
	for field := range reflect.TypeFor[config.ZitadelAuthConfig]().Fields() {
		if field.IsExported() {
			settings = append(settings, strings.ToLower(field.Name))
		}
	}
	var listed []string
	for _, name := range shared.Settings {
		listed = append(listed, strings.ToLower(name))
	}
	slices.Sort(settings)
	slices.Sort(listed)
	if !slices.Equal(settings, listed) {
		t.Error("settings", settings)
	}

	files, err := filepath.Glob("spec/*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	var specs []string
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), "_test.go")
		if name != "main" && name != "fixture" {
			specs = append(specs, name)
		}
	}
	if !slices.Equal(specs, slices.Sorted(slices.Values(shared.Specs))) {
		t.Error("specs", specs)
	}
	for name, path := range map[string]string{
		"login": auth.LoginPath, "logout": auth.LogoutPath, "logoutReturn": auth.LogoutReturnPath,
		"backChannelLogout": auth.BackChannelLogoutPath, "hostedProxy": proxy.Path,
	} {
		if shared.Routes[name] != path {
			t.Error("route", name, path)
		}
	}
	for name, cookie := range map[string]string{"session": session.CookieName, "attempt": login.AttemptName} {
		if shared.Cookies[name] != cookie {
			t.Error("cookie", name, cookie)
		}
	}
}

// The cookie vectors name the cookies and every purpose that the code seals.
func TestSharedCookieVectorsMatchTheCode(t *testing.T) {
	t.Parallel()
	v := struct {
		Names    map[string]string
		Purposes []string
	}{
		Names: map[string]string{
			"session": "__Host-zitadel-session",
			"chunk":   "__Host-zitadel-session.{1..9}",
			"attempt": "__Host-zitadel-attempt",
			"logout":  "__Host-zitadel-logout",
		},
		Purposes: []string{
			"session",
			"session-id",
			"attempt",
			"logout",
			"renewal",
			"service-token",
			"mcp-question",
			"mcp-client",
			"dpop-nonce",
		},
	}
	if v.Names["session"] != session.CookieName || v.Names["attempt"] != login.AttemptName {
		t.Error(v.Names)
	}
	declared := regexp.MustCompile(`(?m)\b\w*[Pp]urpose\s*=\s*"([^"]+)"`)
	var purposes []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		source, err := os.ReadFile(path)
		for _, found := range declared.FindAllStringSubmatch(string(source), -1) {
			purposes = append(purposes, found[1])
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(purposes)
	if !slices.Equal(slices.Compact(purposes), slices.Sorted(slices.Values(v.Purposes))) {
		t.Error("purposes", purposes)
	}
}

// No exported function, method or field names a type of an internal package,
// which a user could call but never write.
func TestNoPublicSignatureNamesAnInternalPackage(t *testing.T) {
	t.Parallel()
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if slices.Contains([]string{"internal", "spec", "examples", "testdata", "dist"}, d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		internal := map[string]bool{}
		for _, spec := range file.Imports {
			if name := strings.Trim(spec.Path.Value, `"`); strings.Contains(name, "/internal/") {
				internal[name[strings.LastIndex(name, "/")+1:]] = true
			}
		}
		check := func(name string, node ast.Node) {
			ast.Inspect(node, func(n ast.Node) bool {
				switch found := n.(type) {
				case *ast.Field:
					// An unexported field of a struct is not part of the surface.
					if len(found.Names) > 0 && !slices.ContainsFunc(found.Names, (*ast.Ident).IsExported) {
						return false
					}
				case *ast.SelectorExpr:
					if pkg, ok := found.X.(*ast.Ident); ok && internal[pkg.Name] {
						t.Error(path, name, "names", pkg.Name+"."+found.Sel.Name)
					}
				}
				return true
			})
		}
		for _, declaration := range file.Decls {
			switch d := declaration.(type) {
			case *ast.FuncDecl:
				if d.Name.IsExported() {
					if d.Type.Results != nil {
						check(d.Name.Name, d.Type.Results)
					}
					for _, param := range d.Type.Params.List {
						check(d.Name.Name, param.Type)
					}
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					if s, ok := spec.(*ast.TypeSpec); ok && s.Name.IsExported() {
						check(s.Name.Name, s.Type)
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The plumbing between the packages is no method that a user can call.
func TestThePlumbingIsNotExported(t *testing.T) {
	t.Parallel()
	for value, methods := range map[any][]string{
		&grant.ZitadelTokenClient{}: {"Post"},
		&session.ZitadelHostedSession{}: {"ProjectID", "ProjectSecret", "Timeout", "TrustsForwardedHeaders", "Origin",
			"Cookies", "Cookie", "CookieName", "Copy", "Retire", "SignOut", "Me"},
		&auth.ZitadelAuth{}: {"Services", "Parts", "AllowedPrivateHosts"},
	} {
		for _, method := range methods {
			if _, found := reflect.TypeOf(value).MethodByName(method); found {
				t.Errorf("%T.%s is exported", value, method)
			}
		}
	}
}
