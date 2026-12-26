//! Login and API protection for applications that use Zitadel.

pub mod auth;
pub mod authorize;
pub mod authzen;
#[cfg(feature = "axum-core-0_5")]
mod axum;
pub mod config;
pub mod credential;
pub mod dialect;
pub mod failure;
pub mod grant;
pub mod guard;
pub mod hosted;
pub mod identifier;
pub mod jose;
pub mod login;
pub mod logout;
#[cfg(feature = "mcp-rmcp-3")]
#[cfg_attr(docsrs, doc(cfg(feature = "mcp")))]
pub mod mcp;
pub mod metadata;
pub mod middleware;
pub mod permission;
pub mod port;
pub mod proof;
pub mod resource;
pub mod session;
pub mod telemetry;
#[cfg(any(test, feature = "testkit"))]
pub mod testkit;
pub mod token;
pub mod webhook;

pub use auth::{ZitadelAuth, ZitadelAuthBuilder, ZitadelGuards};
pub use authorize::{
    ZitadelAssurance, ZitadelAssuranceStep, ZitadelAuthorizeAnswer, ZitadelAuthorizeRequest,
    ZitadelAuthorizeStep, ZitadelIssuerStep, ZitadelPkceStep, ZitadelResourceStep,
    ZitadelStateStep,
};
#[cfg(test)]
mod vectors;
pub use authzen::{
    ZitadelAuthZenDecider, ZitadelAuthZenDeciderBuilder, ZitadelCelSubset, ZitadelEntity,
    ZitadelEvaluation, ZitadelExpressionEvaluator, ZitadelIdEncoding,
};
pub use config::{ZitadelAuthConfig, ZitadelLifetime, ZitadelWebLogin};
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
    ZitadelRejectGuard,
};
pub use hosted::{ZitadelHostedProxy, ZitadelProxyHeaders};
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
    ATTEMPT_COOKIE, ZitadelAttemptCookie, ZitadelLogin, ZitadelLoginAttempt, ZitadelLoginHook,
    ZitadelLoginResult, ZitadelLoginStartOptions, ZitadelPrompt, ZitadelRedirect, ZitadelReturnTo,
};
#[cfg(feature = "tokio")]
pub use login::{ZitadelLoopbackLogin, ZitadelLoopbackRequest};
pub use logout::{
    ZitadelBackChannelReceiver, ZitadelLogout, ZitadelLogoutReceiver, ZitadelLogoutStartOptions,
    ZitadelLogoutTarget,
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
    BoxError, ZitadelBody, ZitadelCache, ZitadelClock, ZitadelHttpClient, ZitadelLease,
    ZitadelLocker, ZitadelMemoryCache, ZitadelMemoryLocker, ZitadelRandom, ZitadelRuntime,
    ZitadelServices, ZitadelSystemClock, ZitadelSystemRandom,
};
pub use proof::{
    ZitadelHttpSignatureChecker, ZitadelHttpSignatureSender, ZitadelProofChecker,
    ZitadelProofSender, ZitadelReplayGuard,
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
#[cfg(all(
    doctest,
    feature = "axum",
    feature = "mcp",
    feature = "reqwest",
    feature = "testkit"
))]
mod documents {
    #[doc = include_str!("../README.md")]
    struct Readme;
    #[doc = include_str!("../SKILL.md")]
    struct Skill;
}
