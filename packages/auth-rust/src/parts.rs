use crate::authorize::ZitadelAuthorizeStep;
use crate::credential::ZitadelCredential;
use crate::dialect::{ZitadelDialect, ZitadelTokenVerifier};
use crate::identifier::ZitadelIssuer;
use crate::jose::ZitadelAlgorithm;
use crate::login::ZitadelLoginHook;
use crate::permission::ZitadelDecider;
use crate::port::ZitadelServices;
use crate::session::ZitadelUserSessionSource;
use std::sync::Arc;

/// The replaceable parts after all settings, before the fixed parts are built from them. A
/// decorator can wrap any of them.
#[derive(Clone)]
#[non_exhaustive]
pub struct ZitadelParts {
    /// The configured issuer, for information. A change has no effect.
    pub issuer: ZitadelIssuer,
    /// The transport, the time, random values, the cache, the locker and the runtime.
    pub services: ZitadelServices,
    /// How the application proves its identity.
    pub credential: Arc<dyn ZitadelCredential>,
    /// Where sessions live. None without web login.
    pub session_source: Option<Arc<dyn ZitadelUserSessionSource>>,
    /// The claims and scopes of the login server.
    pub dialect: Arc<dyn ZitadelDialect>,
    /// Answers questions about actions, when one is set.
    pub decider: Option<Arc<dyn ZitadelDecider>>,
    /// Turns an access token into a caller, when another way than the own one is set.
    pub token_verifier: Option<Arc<dyn ZitadelTokenVerifier>>,
    /// Own steps after each login.
    pub login_hooks: Vec<Arc<dyn ZitadelLoginHook>>,
    /// Own steps of the login request.
    pub authorize_steps: Vec<Arc<dyn ZitadelAuthorizeStep>>,
    /// The accepted signature types.
    pub algorithms: Vec<Arc<dyn ZitadelAlgorithm>>,
}

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "parts_test.rs"]
mod tests;
