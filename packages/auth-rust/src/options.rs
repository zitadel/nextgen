use super::auth::DEFAULT_TIMEOUT;
use super::parts::ZitadelParts;
use crate::authorize::ZitadelAuthorizeStep;
use crate::config::ZitadelAuthConfig;
use crate::credential::ZitadelCredential;
use crate::dialect::{ZitadelDialect, ZitadelTokenVerifier, ZitadelV5Dialect};
use crate::failure::Result;
use crate::guard::ZitadelGuard;
use crate::identifier::ZitadelProjectId;
use crate::jose::{ZitadelAlgorithm, ZitadelPublicKey, ZitadelSigner};
use crate::login::ZitadelLoginHook;
use crate::logout::ZitadelLogoutReceiver;
use crate::metadata::ZitadelServerMetadata;
use crate::permission::ZitadelDecider;
use crate::port::{
    ZitadelCache, ZitadelClock, ZitadelHttpClient, ZitadelLocker, ZitadelRandom, ZitadelRuntime,
    ZitadelSystemClock, ZitadelSystemRandom,
};
use crate::proof::{ZitadelDPoPSender, ZitadelProofSender};
use crate::proxy::ClientAddress;
use crate::session::{ZitadelSessionIndex, ZitadelUserSessionSource, ZitadelUserSessionStore};
use http::request::Parts;
use std::net::IpAddr;
use std::sync::Arc;
use std::time::Duration;

type Decorator = Box<dyn FnOnce(ZitadelParts) -> ZitadelParts + Send>;

/// Collects the settings and the replaceable parts.
#[must_use]
pub struct ZitadelAuthBuilder {
    pub(crate) config: ZitadelAuthConfig,
    pub(crate) http_client: Option<Arc<dyn ZitadelHttpClient>>,
    pub(crate) timeout: Duration,
    pub(crate) clock: Arc<dyn ZitadelClock>,
    pub(crate) random: Arc<dyn ZitadelRandom>,
    pub(crate) runtime: Option<Arc<dyn ZitadelRuntime>>,
    pub(crate) cache: Option<Arc<dyn ZitadelCache>>,
    pub(crate) locker: Option<Arc<dyn ZitadelLocker>>,
    pub(crate) session_source: Option<Arc<dyn ZitadelUserSessionSource>>,
    pub(crate) session_store: Option<(
        Arc<dyn ZitadelUserSessionStore>,
        Arc<dyn ZitadelSessionIndex>,
    )>,
    pub(crate) credential: Option<Arc<dyn ZitadelCredential>>,
    pub(crate) algorithms: Vec<Arc<dyn ZitadelAlgorithm>>,
    pub(crate) steps: Vec<Arc<dyn ZitadelAuthorizeStep>>,
    pub(crate) proof_sender: Option<Arc<dyn ZitadelProofSender>>,
    pub(crate) dpop: Option<Result<ZitadelDPoPSender>>,
    pub(crate) hooks: Vec<Arc<dyn ZitadelLoginHook>>,
    pub(crate) receivers: Vec<(String, Arc<dyn ZitadelLogoutReceiver>)>,
    pub(crate) verifier: Option<Arc<dyn ZitadelTokenVerifier>>,
    pub(crate) decider: Option<Arc<dyn ZitadelDecider>>,
    pub(crate) default_guard: Option<Arc<dyn ZitadelGuard>>,
    pub(crate) dialect: Arc<dyn ZitadelDialect>,
    pub(crate) mfa_values: Vec<String>,
    pub(crate) private_hosts: Vec<String>,
    pub(crate) metadata: Option<ZitadelServerMetadata>,
    pub(crate) signing_keys: Vec<ZitadelPublicKey>,
    pub(crate) projects: Vec<ZitadelProjectId>,
    pub(crate) decorators: Vec<Decorator>,
    pub(crate) client_address: Option<ClientAddress>,
}

macro_rules! part {
    ($(#[$doc:meta])* $name:ident, $field:ident, $trait_name:path) => {
        $(#[$doc])*
        pub fn $name(mut self, value: impl $trait_name + 'static) -> Self {
            self.$field = Some(Arc::new(value));
            self
        }
    };
}

impl ZitadelAuthBuilder {
    pub(crate) fn new(config: ZitadelAuthConfig) -> Self {
        Self {
            config,
            http_client: None,
            timeout: DEFAULT_TIMEOUT,
            clock: Arc::new(ZitadelSystemClock),
            random: Arc::new(ZitadelSystemRandom),
            runtime: None,
            cache: None,
            locker: None,
            session_source: None,
            session_store: None,
            credential: None,
            algorithms: Vec::new(),
            steps: Vec::new(),
            proof_sender: None,
            dpop: None,
            hooks: Vec::new(),
            receivers: Vec::new(),
            verifier: None,
            decider: None,
            default_guard: None,
            dialect: Arc::new(ZitadelV5Dialect),
            mfa_values: vec!["mfa".to_owned()],
            private_hosts: Vec::new(),
            metadata: None,
            signing_keys: Vec::new(),
            projects: Vec::new(),
            decorators: Vec::new(),
            client_address: None,
        }
    }

    part!(
        /// The transport of every outgoing call.
        http_client,
        http_client,
        ZitadelHttpClient
    );
    part!(
        /// Runs background work and time limits.
        runtime,
        runtime,
        ZitadelRuntime
    );
    part!(
        /// Holds metadata, keys and tokens.
        cache,
        cache,
        ZitadelCache
    );
    part!(
        /// Lets one worker renew a session.
        locker,
        locker,
        ZitadelLocker
    );
    part!(
        /// Where sessions live.
        session_source,
        session_source,
        ZitadelUserSessionSource
    );
    part!(
        /// How the application proves its identity.
        credential,
        credential,
        ZitadelCredential
    );
    part!(
        /// Adds a proof to each call to the login server.
        proof_sender,
        proof_sender,
        ZitadelProofSender
    );
    /// Binds the tokens to the key of this signer (RFC 9449). Token, introspection and
    /// revocation requests and the authorized clients then send DPoP proofs. The key must sign with `ES256` or `EdDSA`, and
    /// it cannot be used together with [`proof_sender`](Self::proof_sender).
    pub fn dpop(mut self, signer: impl ZitadelSigner + 'static) -> Self {
        self.dpop = Some(ZitadelDPoPSender::new(signer));
        self
    }
    part!(
        /// Turns an access token into a caller.
        token_verifier,
        verifier,
        ZitadelTokenVerifier
    );
    part!(
        /// Answers questions about actions.
        decider,
        decider,
        ZitadelDecider
    );
    part!(
        /// The guard of a route that names none.
        default_guard,
        default_guard,
        ZitadelGuard
    );

    /// Keeps sessions in this store, and ends them on a logout message.
    pub fn session_store<S>(mut self, store: S) -> Self
    where
        S: ZitadelUserSessionStore + ZitadelSessionIndex + Clone + 'static,
    {
        self.session_store = Some((Arc::new(store.clone()), Arc::new(store)));
        self
    }

    /// Wraps the parts after all settings are resolved. Decorators run in the order of the
    /// calls.
    pub fn decorator(
        mut self,
        decorate: impl FnOnce(ZitadelParts) -> ZitadelParts + Send + 'static,
    ) -> Self {
        self.decorators.push(Box::new(decorate));
        self
    }

    /// The address of the caller that the hosted proxy tells ZITADEL. Without one, the address
    /// of the connection is used.
    pub fn client_address(
        mut self,
        read: impl Fn(&Parts) -> Option<IpAddr> + Send + Sync + 'static,
    ) -> Self {
        self.client_address = Some(Arc::new(read));
        self
    }

    /// The time limit of each call.
    pub fn timeout(mut self, timeout: Duration) -> Self {
        self.timeout = timeout;
        self
    }

    /// The time for every expiry check.
    pub fn clock(mut self, clock: impl ZitadelClock + 'static) -> Self {
        self.clock = Arc::new(clock);
        self
    }

    /// The source of random values.
    pub fn random(mut self, random: impl ZitadelRandom + 'static) -> Self {
        self.random = Arc::new(random);
        self
    }

    /// Accepts a signature type. The first call replaces the default list.
    pub fn algorithm(mut self, algorithm: impl ZitadelAlgorithm + 'static) -> Self {
        self.algorithms.push(Arc::new(algorithm));
        self
    }

    /// Adds an own step of the login request.
    pub fn authorize_step(mut self, step: impl ZitadelAuthorizeStep + 'static) -> Self {
        self.steps.push(Arc::new(step));
        self
    }

    /// Adds an own step after each login.
    pub fn login_hook(mut self, hook: impl ZitadelLoginHook + 'static) -> Self {
        self.hooks.push(Arc::new(hook));
        self
    }

    /// Serves a logout message at `path` below the login routes. The path starts with `/`.
    pub fn logout_receiver(
        mut self,
        path: &str,
        receiver: impl ZitadelLogoutReceiver + 'static,
    ) -> Self {
        self.receivers.push((path.to_owned(), Arc::new(receiver)));
        self
    }

    /// Reads the claims of another ZITADEL version. Without it the library reads Nextgen; pass
    /// [`ZitadelV4Dialect`](crate::ZitadelV4Dialect) for ZITADEL v4.
    pub fn dialect(mut self, dialect: impl ZitadelDialect + 'static) -> Self {
        self.dialect = Arc::new(dialect);
        self
    }

    /// The `acr` values that count as MFA.
    pub fn mfa_acr_values(mut self, values: impl IntoIterator<Item = impl Into<String>>) -> Self {
        self.mfa_values = values.into_iter().map(Into::into).collect();
        self
    }

    /// Host names that may resolve to a loopback, private or link-local address when a remote
    /// document names them. For development only.
    pub fn allowed_private_hosts(
        mut self,
        hosts: impl IntoIterator<Item = impl Into<String>>,
    ) -> Self {
        self.private_hosts = hosts.into_iter().map(Into::into).collect();
        self
    }

    /// The addresses of the login server, instead of discovery.
    pub fn server_metadata(mut self, metadata: ZitadelServerMetadata) -> Self {
        self.metadata = Some(metadata);
        self
    }

    /// The signing keys, instead of `jwks_uri`.
    pub fn signing_keys(mut self, keys: impl IntoIterator<Item = ZitadelPublicKey>) -> Self {
        self.signing_keys = keys.into_iter().collect();
        self
    }

    /// Projects whose ID the tokens of a login must have in their audience.
    pub fn projects(mut self, projects: impl IntoIterator<Item = ZitadelProjectId>) -> Self {
        self.projects = projects.into_iter().collect();
        self
    }
}

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "options_test.rs"]
mod tests;
