#![doc = include_str!("../README.md")]

#[cfg(feature = "actix")]
#[cfg_attr(docsrs, doc(cfg(feature = "actix")))]
pub mod actix;
pub mod auth;
pub mod authorize;
#[cfg(feature = "axum")]
#[cfg_attr(docsrs, doc(cfg(feature = "axum")))]
pub mod axum;
#[cfg(feature = "mcp-rmcp-3")]
#[cfg_attr(docsrs, doc(cfg(feature = "mcp")))]
pub mod client;
pub mod config;
pub mod credential;
pub mod dialect;
pub mod failure;
pub mod grant;
pub mod guard;
/// The session of the Zitadel web components, and the proxy that serves them.
pub mod hosted {
    pub use crate::proxy::{ZitadelHostedProxy, ZitadelProxyHeaders};
    pub use crate::session::{ZitadelHostedSession, ZitadelMe};
}
#[cfg(any(feature = "poem", feature = "salvo"))]
mod adapter;
pub mod identifier;
pub mod jose;
pub mod login;
pub mod logout;
pub mod metadata;
pub mod middleware;
mod options;
mod parts;
pub mod permission;
#[cfg(feature = "poem")]
#[cfg_attr(docsrs, doc(cfg(feature = "poem")))]
pub mod poem;
#[cfg(feature = "mcp-rmcp-3")]
#[cfg_attr(docsrs, doc(cfg(feature = "mcp")))]
pub mod policy;
pub mod port;
pub mod proof;
pub mod proxy;
pub mod resource;
#[cfg(feature = "rocket")]
#[cfg_attr(docsrs, doc(cfg(feature = "rocket")))]
pub mod rocket;
#[cfg(feature = "salvo")]
#[cfg_attr(docsrs, doc(cfg(feature = "salvo")))]
pub mod salvo;
pub mod session;
pub mod telemetry;
#[cfg(any(test, feature = "testkit"))]
pub mod testkit;
pub mod token;
#[cfg(feature = "warp")]
#[cfg_attr(docsrs, doc(cfg(feature = "warp")))]
pub mod warp;
pub mod webhook;

#[cfg(feature = "actix")]
#[cfg_attr(docsrs, doc(cfg(feature = "actix")))]
pub use self::actix::{
    ZitadelActixError, ZitadelActixPrincipal, ZitadelActixRequire, ZitadelActixRoutes,
    ZitadelActixSession, ZitadelActixUserSession,
};
#[cfg(feature = "axum")]
#[cfg_attr(docsrs, doc(cfg(feature = "axum")))]
pub use self::axum::{ZitadelAxumPrincipal, ZitadelAxumUserSession};
#[cfg(all(feature = "poem", feature = "mcp-rmcp-3"))]
#[cfg_attr(docsrs, doc(cfg(all(feature = "poem", feature = "mcp"))))]
pub use self::poem::ZitadelPoemMcp;
#[cfg(feature = "poem")]
#[cfg_attr(docsrs, doc(cfg(feature = "poem")))]
pub use self::poem::{
    ZitadelPoemPrincipal, ZitadelPoemRefusal, ZitadelPoemRequire, ZitadelPoemRoutes,
    ZitadelPoemSession, ZitadelPoemSessionEndpoint,
};
#[cfg(feature = "rocket")]
#[cfg_attr(docsrs, doc(cfg(feature = "rocket")))]
pub use self::rocket::{
    ZitadelRocketFairing, ZitadelRocketPrincipal, ZitadelRocketRequire, ZitadelRocketSetupError,
};
#[cfg(all(feature = "salvo", feature = "mcp-rmcp-3"))]
#[cfg_attr(docsrs, doc(cfg(all(feature = "salvo", feature = "mcp"))))]
pub use self::salvo::ZitadelSalvoMcp;
#[cfg(feature = "salvo")]
#[cfg_attr(docsrs, doc(cfg(feature = "salvo")))]
pub use self::salvo::{
    ZitadelSalvoDepotExt, ZitadelSalvoPrincipal, ZitadelSalvoRequire, ZitadelSalvoRoutes,
    ZitadelSalvoSession,
};
#[cfg(feature = "warp")]
#[cfg_attr(docsrs, doc(cfg(feature = "warp")))]
pub use self::warp::{ZitadelWarpPrincipal, ZitadelWarpRefusal, ZitadelWarpRequire};
pub use auth::{ZitadelAuth, ZitadelAuthBuilder, ZitadelGuards, ZitadelParts};
pub use authorize::{
    ZitadelAssurance, ZitadelAssuranceStep, ZitadelAuthorizeAnswer, ZitadelAuthorizeRequest,
    ZitadelAuthorizeStep, ZitadelIssuerStep, ZitadelPkceStep, ZitadelResourceStep,
    ZitadelStateStep,
};
pub use config::{
    DEFAULT_LOGIN_PATH, DEFAULT_PROXY_TIMEOUT, ZitadelAuthConfig, ZitadelLifetime,
    ZitadelSignInOptions, ZitadelWebLogin, parse_local_path,
};
pub use credential::{
    ZitadelAccessToken, ZitadelCredential, ZitadelIdToken, ZitadelPublicCredential,
    ZitadelRefreshToken, ZitadelSealer, ZitadelSecret, ZitadelSecretCredential,
    ZitadelSignedCredential, ZitadelTokenRequest,
};
pub use dialect::{
    ZitadelDialect, ZitadelExpectation, ZitadelPrincipal, ZitadelPrincipalKind,
    ZitadelTokenVerifier, ZitadelV4Dialect, ZitadelV5Dialect,
};
pub use failure::{ZitadelAuthError, ZitadelChallenge, ZitadelErrorCode, ZitadelProblem};
pub use grant::{
    ZitadelAssertionGrant, ZitadelCodeGrant, ZitadelGrant, ZitadelRefreshGrant, ZitadelRevocation,
    ZitadelServiceGrant, ZitadelTokenClient, ZitadelTokenRenewer, ZitadelTokenSet,
};
pub use guard::{
    ZitadelActorGuard, ZitadelAllGuards, ZitadelAssuranceGuard, ZitadelFnGuard, ZitadelGuard,
    ZitadelGuardExt, ZitadelGuardLayer, ZitadelGuardRequest, ZitadelGuardResult,
    ZitadelGuardService, ZitadelLoginGuard, ZitadelPermissionGuard, ZitadelProceed, ZitadelRefuse,
    ZitadelRejectGuard, ZitadelSignedOutGuard,
};
pub use hosted::{ZitadelHostedProxy, ZitadelHostedSession, ZitadelMe, ZitadelProxyHeaders};
pub use identifier::{
    ZitadelAudience, ZitadelClientId, ZitadelIdpId, ZitadelIssuer, ZitadelKeyId, ZitadelProjectId,
    ZitadelResourceUrl, ZitadelRole, ZitadelScope, ZitadelServerSessionId, ZitadelSessionId,
    ZitadelTeamId, ZitadelUserId,
};
pub use jose::{
    ZitadelAlgorithm, ZitadelClaims, ZitadelDecrypter, ZitadelJwt, ZitadelKeyFileSigner,
    ZitadelKeySet, ZitadelPemDecrypter, ZitadelPemSigner, ZitadelPublicKey, ZitadelSigner,
    ZitadelStandardAlgorithms, ZitadelThumbprint,
};
pub use login::{
    ATTEMPT_COOKIE, ZitadelLogin, ZitadelLoginHook, ZitadelLoginResult, ZitadelLoginStartOptions,
    ZitadelPrompt, ZitadelRedirect, ZitadelReturnTo,
};
#[cfg(feature = "tokio")]
pub use login::{ZitadelLoopbackLogin, ZitadelLoopbackRequest};
pub use logout::{
    ZitadelLogout, ZitadelLogoutReceiver, ZitadelLogoutStartOptions, ZitadelLogoutTarget,
};
pub use metadata::{ZitadelDiscovery, ZitadelServerMetadata};
pub use middleware::{ZitadelRouteHandler, ZitadelSessionMiddleware, ZitadelSessionService};
pub use permission::{
    ZitadelAction, ZitadelAnswer, ZitadelDecider, ZitadelObjectRef, ZitadelQuestion,
    ZitadelRoleDecider, ZitadelScopeDecider, ZitadelSubject,
};
#[cfg(feature = "reqwest")]
pub use port::ZitadelReqwestClient;
#[cfg(feature = "tokio")]
pub use port::ZitadelTokioRuntime;
pub use port::{
    BoxError, ZitadelAddOutcome, ZitadelBody, ZitadelCache, ZitadelClock, ZitadelHttpClient,
    ZitadelLease, ZitadelLocker, ZitadelMemoryCache, ZitadelMemoryLocker, ZitadelQuota,
    ZitadelRandom, ZitadelRuntime, ZitadelServices, ZitadelSystemClock, ZitadelSystemRandom,
};
pub use proof::{
    ZitadelDPoPChecker, ZitadelDPoPSender, ZitadelHttpSignatureChecker, ZitadelHttpSignatureSender,
    ZitadelProofChecker, ZitadelProofSender, ZitadelReplayGuard,
};
pub use resource::{
    ZitadelLocalVerifier, ZitadelProtectedResource, ZitadelRemoteVerifier, ZitadelResourceDocument,
};
#[cfg(feature = "mcp-rmcp-3")]
#[cfg_attr(docsrs, doc(cfg(feature = "mcp")))]
pub use rmcp;
pub use session::{
    SESSION_COOKIE, ZitadelCookieSession, ZitadelMemoryStore, ZitadelRenewedSession,
    ZitadelSessionIndex, ZitadelSessions, ZitadelStoredSession, ZitadelUserSession,
    ZitadelUserSessionRecord, ZitadelUserSessionSource, ZitadelUserSessionStore,
};
pub use token::{
    ZitadelAuthorizedClient, ZitadelResourceTokenError, ZitadelServiceTokenSource,
    ZitadelTokenSource, ZitadelTokens,
};
pub use webhook::ZitadelWebhookVerifier;

/// Compiles the snippets of `README.md` and `SKILL.md`.
#[cfg(all(doctest, feature = "mcp", feature = "reqwest", feature = "testkit"))]
mod documents {
    #[doc = include_str!("../README.md")]
    struct Readme;
    #[doc = include_str!("../SKILL.md")]
    struct Skill;
}
