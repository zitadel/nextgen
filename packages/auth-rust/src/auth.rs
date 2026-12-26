//! `ZitadelAuth`: the one object of an application.

use std::future::Future;
use std::pin::Pin;
use std::sync::Arc;
use std::sync::atomic::{AtomicUsize, Ordering};
use std::time::Duration;

use url::Url;

use crate::authorize::{ZitadelAssurance, ZitadelAuthorizeStep};
use crate::config::{ZitadelAuthConfig, ZitadelWebLogin};
use crate::credential::{
    ZitadelCredential, ZitadelPublicCredential, ZitadelSealer, ZitadelSecretCredential,
};
use crate::dialect::{ZitadelDialect, ZitadelPrincipal, ZitadelTokenVerifier, ZitadelV4Dialect};
use crate::failure::{Result, ZitadelAuthError};
use crate::grant::{
    ZitadelAssertionGrant, ZitadelServiceGrant, ZitadelTokenClient, ZitadelTokenRenewer,
};
use crate::guard::{
    ZitadelActorGuard, ZitadelAssuranceGuard, ZitadelGuard, ZitadelLoginGuard,
    ZitadelPermissionGuard, ZitadelRejectGuard,
};
use crate::hosted::ZitadelHostedProxy;
use crate::identifier::{ZitadelProjectId, ZitadelResourceUrl, ZitadelScope, ZitadelUserId};
use crate::jose::{
    ZitadelAlgorithm, ZitadelKeySet, ZitadelPublicKey, ZitadelSigner, ZitadelStandardAlgorithms,
};
use crate::login::{
    LoginParts, WebLoginParts, ZitadelAttemptCookie, ZitadelLogin, ZitadelLoginHook,
};
use crate::logout::{
    LogoutParts, ZitadelBackChannelReceiver, ZitadelLogout, ZitadelLogoutReceiver,
};
use crate::metadata::{ZitadelDiscovery, ZitadelServerMetadata};
use crate::middleware::{Routes, ZitadelRouteHandler, ZitadelSessionMiddleware};
use crate::permission::{
    Deciders, ZitadelAction, ZitadelAnswer, ZitadelDecider, ZitadelObjectRef, ZitadelQuestion,
    ZitadelSubject,
};
use crate::port::{
    ZitadelCache, ZitadelClock, ZitadelHttpClient, ZitadelLocker, ZitadelMemoryCache,
    ZitadelMemoryLocker, ZitadelRandom, ZitadelRuntime, ZitadelServices, ZitadelSystemClock,
    ZitadelSystemRandom,
};
use crate::proof::ZitadelProofSender;
use crate::resource::{
    DefaultVerifier, ZitadelLocalVerifier, ZitadelProtectedResource, ZitadelRemoteVerifier,
};
use crate::session::{
    ZitadelCookieSession, ZitadelSessionIndex, ZitadelSessions, ZitadelStoredSession,
    ZitadelUserSessionSource, ZitadelUserSessionStore,
};
use crate::token::{ZitadelServiceTokenSource, ZitadelTokens};

/// The path that starts a login.
pub const LOGIN_PATH: &str = "/auth/login";
/// The path that ends a session.
pub const LOGOUT_PATH: &str = "/auth/logout";
/// The path that the server returns to after a logout.
pub const LOGOUT_RETURN_PATH: &str = "/auth/logout/callback";
/// The path that receives back-channel logout messages.
pub const BACK_CHANNEL_LOGOUT_PATH: &str = "/auth/backchannel-logout";
/// The time limit of each call when none is set.
pub const DEFAULT_TIMEOUT: Duration = Duration::from_secs(10);

/// Counts background work, so that `close` can wait for it.
#[derive(Clone)]
struct TrackedRuntime {
    inner: Arc<dyn ZitadelRuntime>,
    running: Arc<AtomicUsize>,
}

struct Running(Arc<AtomicUsize>);

impl Drop for Running {
    fn drop(&mut self) {
        self.0.fetch_sub(1, Ordering::SeqCst);
    }
}

impl ZitadelRuntime for TrackedRuntime {
    fn spawn(&self, job: Pin<Box<dyn Future<Output = ()> + Send + 'static>>) {
        self.running.fetch_add(1, Ordering::SeqCst);
        let running = Running(Arc::clone(&self.running));
        self.inner.spawn(Box::pin(async move {
            let _running = running;
            job.await;
        }));
    }

    fn sleep(&self, duration: Duration) -> Pin<Box<dyn Future<Output = ()> + Send + 'static>> {
        self.inner.sleep(duration)
    }
}

/// Collects the settings and the replaceable parts.
#[must_use]
pub struct ZitadelAuthBuilder {
    config: ZitadelAuthConfig,
    http_client: Option<Arc<dyn ZitadelHttpClient>>,
    timeout: Duration,
    clock: Arc<dyn ZitadelClock>,
    random: Arc<dyn ZitadelRandom>,
    runtime: Option<Arc<dyn ZitadelRuntime>>,
    cache: Option<Arc<dyn ZitadelCache>>,
    locker: Option<Arc<dyn ZitadelLocker>>,
    session_source: Option<Arc<dyn ZitadelUserSessionSource>>,
    session_store: Option<(
        Arc<dyn ZitadelUserSessionStore>,
        Arc<dyn ZitadelSessionIndex>,
    )>,
    credential: Option<Arc<dyn ZitadelCredential>>,
    algorithms: Vec<Arc<dyn ZitadelAlgorithm>>,
    steps: Vec<Arc<dyn ZitadelAuthorizeStep>>,
    proof_sender: Option<Arc<dyn ZitadelProofSender>>,
    hooks: Vec<Arc<dyn ZitadelLoginHook>>,
    receivers: Vec<(String, Arc<dyn ZitadelLogoutReceiver>)>,
    verifier: Option<Arc<dyn ZitadelTokenVerifier>>,
    decider: Option<Arc<dyn ZitadelDecider>>,
    default_guard: Option<Arc<dyn ZitadelGuard>>,
    dialect: Arc<dyn ZitadelDialect>,
    mfa_values: Vec<String>,
    private_hosts: Vec<String>,
    metadata: Option<ZitadelServerMetadata>,
    signing_keys: Vec<ZitadelPublicKey>,
    projects: Vec<ZitadelProjectId>,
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
    fn new(config: ZitadelAuthConfig) -> Self {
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
            hooks: Vec::new(),
            receivers: Vec::new(),
            verifier: None,
            decider: None,
            default_guard: None,
            dialect: Arc::new(ZitadelV4Dialect),
            mfa_values: vec!["mfa".to_owned()],
            private_hosts: Vec::new(),
            metadata: None,
            signing_keys: Vec::new(),
            projects: Vec::new(),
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

    /// Serves a logout message at `path` below the login routes.
    pub fn logout_receiver(
        mut self,
        path: &str,
        receiver: impl ZitadelLogoutReceiver + 'static,
    ) -> Self {
        self.receivers
            .push((path.trim_matches('/').to_owned(), Arc::new(receiver)));
        self
    }

    /// Reads the claims of another ZITADEL version.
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

    fn services(&self) -> Result<(ZitadelServices, Arc<AtomicUsize>)> {
        let http_client = match &self.http_client {
            Some(client) => Arc::clone(client),
            #[cfg(feature = "reqwest")]
            None => {
                Arc::new(crate::port::ZitadelReqwestClient::new()?) as Arc<dyn ZitadelHttpClient>
            }
            #[cfg(not(feature = "reqwest"))]
            None => return Err(ZitadelAuthError::config_invalid("http_client")),
        };
        let runtime = match &self.runtime {
            Some(runtime) => Arc::clone(runtime),
            #[cfg(feature = "tokio")]
            None => Arc::new(crate::port::ZitadelTokioRuntime) as Arc<dyn ZitadelRuntime>,
            #[cfg(not(feature = "tokio"))]
            None => return Err(ZitadelAuthError::config_invalid("runtime")),
        };
        let running = Arc::new(AtomicUsize::new(0));
        let runtime: Arc<dyn ZitadelRuntime> = Arc::new(TrackedRuntime {
            inner: runtime,
            running: Arc::clone(&running),
        });
        let services = ZitadelServices {
            http_client,
            random: Arc::clone(&self.random),
            cache: Arc::new(crate::telemetry::CountingCache(
                self.cache
                    .clone()
                    .unwrap_or_else(|| Arc::new(ZitadelMemoryCache::new(Arc::clone(&self.clock)))),
            )),
            locker: self.locker.clone().unwrap_or_else(|| {
                Arc::new(ZitadelMemoryLocker::new(
                    Arc::clone(&runtime),
                    Arc::clone(&self.clock),
                ))
            }),
            clock: Arc::clone(&self.clock),
            runtime,
            timeout: self.timeout,
        };
        Ok((services, running))
    }

    /// Checks the settings. It makes no network call.
    #[allow(clippy::too_many_lines)]
    pub fn build(self) -> Result<ZitadelAuth> {
        let (services, running) = self.services()?;
        #[cfg(all(feature = "mcp", feature = "reqwest"))]
        let own_transport = self.http_client.is_some();
        let config = self.config;
        let issuer = config.issuer.clone();
        let discovery = match self.metadata {
            Some(metadata) => ZitadelDiscovery::given(issuer.clone(), services.clone(), metadata)?,
            None => ZitadelDiscovery::new(issuer.clone(), services.clone()),
        };
        let confidential = self.credential.is_some() || config.client_secret.is_some();
        let credential: Arc<dyn ZitadelCredential> = match (self.credential, &config.client_secret)
        {
            (Some(credential), _) => credential,
            (None, Some(secret)) => Arc::new(ZitadelSecretCredential::new(secret.clone())),
            (None, None) => Arc::new(ZitadelPublicCredential),
        };
        let mut client = ZitadelTokenClient::new(
            issuer.clone(),
            config.client_id.clone(),
            credential,
            discovery.clone(),
            services.clone(),
        );
        if let Some(proof) = self.proof_sender {
            client = client.proof_sender(proof);
        }
        let algorithms = if self.algorithms.is_empty() {
            ZitadelStandardAlgorithms::all()
        } else {
            self.algorithms
        };
        let keys = Arc::new(tokio::sync::OnceCell::new_with(
            (!self.signing_keys.is_empty()).then(|| ZitadelKeySet::fixed(self.signing_keys)),
        ));
        let leeway = config.leeway.as_secs();
        let sealer = config
            .web_login
            .as_ref()
            .map(|web| ZitadelSealer::with_random(web.secrets(), Arc::clone(&services.random)))
            .transpose()?;
        let renewer = ZitadelTokenRenewer::new(client.clone(), sealer.clone(), services.clone());
        let verifier = self.verifier.unwrap_or_else(|| {
            Arc::new(DefaultVerifier {
                local: ZitadelLocalVerifier::new(
                    discovery.clone(),
                    Arc::clone(&keys),
                    algorithms.clone(),
                    Arc::clone(&self.dialect),
                    services.clone(),
                    leeway,
                ),
                remote: confidential.then(|| {
                    ZitadelRemoteVerifier::new(
                        client.clone(),
                        Arc::clone(&self.dialect),
                        services.clone(),
                        leeway,
                    )
                }),
            })
        });
        let deciders = Deciders {
            actions: self.decider,
        };

        let web = match (config.web_login.clone(), sealer.clone()) {
            (Some(web), Some(sealer)) => Some(WebDraft::build(
                &web,
                sealer,
                WebParts {
                    session_source: self.session_source,
                    session_store: self.session_store,
                    receivers: self.receivers,
                    issuer: issuer.clone(),
                    client_id: config.client_id.clone(),
                    leeway,
                    discovery: discovery.clone(),
                    keys: Arc::clone(&keys),
                    algorithms: algorithms.clone(),
                    client: client.clone(),
                    renewer: renewer.clone(),
                    services: services.clone(),
                },
            )?),
            _ => None,
        };
        let login = ZitadelLogin::new(LoginParts {
            issuer: issuer.clone(),
            client_id: config.client_id.clone(),
            web: web.as_ref().map(|w| w.parts.clone()),
            scopes: config.scopes.clone(),
            projects: self.projects,
            leeway,
            mfa_values: self.mfa_values.clone(),
            discovery: discovery.clone(),
            keys: Arc::clone(&keys),
            algorithms,
            dialect: Arc::clone(&self.dialect),
            client: client.clone(),
            steps: self.steps,
            hooks: self.hooks,
            services: services.clone(),
        });
        let web = web.map(|w| w.finish(login.clone()));
        let login_guard = web.as_ref().map(|w| {
            ZitadelLoginGuard::new(w.sessions.clone(), login.clone(), Arc::clone(&self.dialect))
        });
        let default_guard = self.default_guard.or_else(|| {
            login_guard
                .clone()
                .map(|guard| Arc::new(guard) as Arc<dyn ZitadelGuard>)
        });
        Ok(ZitadelAuth {
            inner: Arc::new(Inner {
                config,
                services,
                running,
                discovery,
                client,
                renewer,
                sealer,
                verifier,
                deciders,
                dialect: self.dialect,
                mfa_values: self.mfa_values,
                default_guard,
                login_guard,
                private_hosts: self.private_hosts,
                #[cfg(all(feature = "mcp", feature = "reqwest"))]
                own_transport,
                web,
                login,
            }),
        })
    }
}

struct Web {
    logout: ZitadelLogout,
    sessions: ZitadelSessions,
    routes: ZitadelRouteHandler,
}

struct WebParts {
    session_source: Option<Arc<dyn ZitadelUserSessionSource>>,
    session_store: Option<(
        Arc<dyn ZitadelUserSessionStore>,
        Arc<dyn ZitadelSessionIndex>,
    )>,
    receivers: Vec<(String, Arc<dyn ZitadelLogoutReceiver>)>,
    issuer: crate::identifier::ZitadelIssuer,
    client_id: crate::identifier::ZitadelClientId,
    leeway: u64,
    discovery: ZitadelDiscovery,
    keys: Arc<tokio::sync::OnceCell<ZitadelKeySet>>,
    algorithms: Vec<Arc<dyn ZitadelAlgorithm>>,
    client: ZitadelTokenClient,
    renewer: ZitadelTokenRenewer,
    services: ZitadelServices,
}

/// The web parts before the login exists.
struct WebDraft {
    parts: WebLoginParts,
    logout: ZitadelLogout,
    callback: String,
    base: String,
    receivers: Vec<(String, Arc<dyn ZitadelLogoutReceiver>)>,
    proxy: Option<ZitadelHostedProxy>,
}

impl WebDraft {
    fn build(web: &ZitadelWebLogin, sealer: ZitadelSealer, parts: WebParts) -> Result<Self> {
        let redirect_url = web.redirect_url().clone();
        let services = parts.services;
        let mut receivers = parts.receivers;
        let mut proxy = None;
        let source: Arc<dyn ZitadelUserSessionSource> =
            match (parts.session_source, parts.session_store) {
                (Some(_), Some(_)) => {
                    return Err(ZitadelAuthError::config_invalid("session_source"));
                }
                (Some(source), None) => match source.hosted() {
                    Some(hosted) => {
                        let server = Url::parse(parts.issuer.as_str())?;
                        let secure = redirect_url.scheme() == "https";
                        let hosted = hosted.for_server(server, secure)?.limited(&services);
                        proxy = Some(ZitadelHostedProxy::with(
                            hosted.clone(),
                            redirect_url.clone(),
                        ));
                        Arc::new(hosted)
                    }
                    None => source,
                },
                (None, Some((store, index))) => {
                    if receivers.is_empty() {
                        let receiver = ZitadelBackChannelReceiver::new(
                            parts.issuer,
                            parts.client_id.clone(),
                            parts.discovery.clone(),
                            parts.keys,
                            parts.algorithms,
                            index,
                            services.clone(),
                            parts.leeway,
                        );
                        receivers.push(("backchannel-logout".into(), Arc::new(receiver)));
                    }
                    Arc::new(ZitadelStoredSession::new(
                        store,
                        sealer.clone(),
                        web.lifetime(),
                        &redirect_url,
                        services.clone(),
                    ))
                }
                (None, None) => Arc::new(ZitadelCookieSession::new(
                    sealer.clone(),
                    web.lifetime(),
                    &redirect_url,
                    services.clone(),
                )),
            };
        let callback = redirect_url.path().to_owned();
        let base = callback
            .rsplit_once('/')
            .map_or("/", |(base, _)| base)
            .to_owned()
            + "/";
        let sessions =
            ZitadelSessions::new(source, parts.renewer, services, redirect_url.join("login")?);
        let logout = ZitadelLogout::new(LogoutParts {
            client_id: parts.client_id,
            redirect_url: redirect_url.clone(),
            default_return_to: web.default_return_to.clone(),
            discovery: parts.discovery,
            client: parts.client,
            sessions: sessions.clone(),
            sealer: sealer.clone(),
        });
        Ok(Self {
            parts: WebLoginParts {
                settings: web.clone(),
                attempts: ZitadelAttemptCookie::new(sealer, &redirect_url),
                sessions,
            },
            logout,
            callback,
            base,
            receivers,
            proxy,
        })
    }

    fn finish(self, login: ZitadelLogin) -> Web {
        let routes = ZitadelRouteHandler::new(Routes {
            login,
            logout: self.logout.clone(),
            callback: self.callback,
            base: self.base,
            receivers: self.receivers,
            proxy: self.proxy,
        });
        Web {
            logout: self.logout,
            sessions: self.parts.sessions,
            routes,
        }
    }
}

struct Inner {
    login_guard: Option<ZitadelLoginGuard>,
    config: ZitadelAuthConfig,
    services: ZitadelServices,
    running: Arc<AtomicUsize>,
    discovery: ZitadelDiscovery,
    client: ZitadelTokenClient,
    renewer: ZitadelTokenRenewer,
    sealer: Option<ZitadelSealer>,
    verifier: Arc<dyn ZitadelTokenVerifier>,
    deciders: Deciders,
    dialect: Arc<dyn ZitadelDialect>,
    mfa_values: Vec<String>,
    default_guard: Option<Arc<dyn ZitadelGuard>>,
    #[cfg_attr(not(feature = "mcp-rmcp-3"), allow(dead_code))]
    private_hosts: Vec<String>,
    #[cfg_attr(not(feature = "reqwest"), allow(dead_code))]
    #[cfg(all(feature = "mcp", feature = "reqwest"))]
    own_transport: bool,
    web: Option<Web>,
    login: ZitadelLogin,
}

/// Guards with the settings of one application.
pub struct ZitadelGuards<'a> {
    auth: &'a ZitadelAuth,
}

impl ZitadelGuards<'_> {
    /// The default guard: a session, or else the login page.
    ///
    /// # Errors
    /// `config_invalid` without `web_login` and without an own default guard.
    pub fn login(&self) -> Result<Arc<dyn ZitadelGuard>> {
        self.auth.default_guard()
    }

    /// A role, a scope or an action.
    pub fn permission(&self, subject: impl Into<ZitadelSubject>) -> Result<ZitadelPermissionGuard> {
        self.auth.permission_guard(subject)
    }

    /// A stronger or newer login.
    pub fn step_up(&self, assurance: ZitadelAssurance) -> Result<ZitadelAssuranceGuard> {
        if assurance == ZitadelAssurance::new() {
            return Err(ZitadelAuthError::config_invalid("assurance"));
        }
        Ok(self.auth.assurance_guard(assurance))
    }

    /// A session passes. Other requests get 401 or 403, not the login page.
    pub fn reject(&self) -> ZitadelRejectGuard {
        self.auth.reject_guard()
    }

    /// Refuses a user that another person acts for, unless `allow` says yes.
    pub fn actor(
        &self,
        allow: impl Fn(&ZitadelUserId) -> bool + Send + Sync + 'static,
    ) -> ZitadelActorGuard {
        self.auth.actor_guard(allow)
    }
}

/// Login and API protection for one application. Clones share everything.
#[derive(Clone)]
pub struct ZitadelAuth {
    inner: Arc<Inner>,
}

impl ZitadelAuth {
    /// Starts with the settings.
    pub fn builder(config: ZitadelAuthConfig) -> ZitadelAuthBuilder {
        ZitadelAuthBuilder::new(config)
    }

    fn web(&self) -> Result<&Web> {
        self.inner
            .web
            .as_ref()
            .ok_or_else(|| ZitadelAuthError::config_invalid("web_login"))
    }

    /// The `acr` values that count as MFA.
    #[cfg(feature = "mcp-rmcp-3")]
    pub(crate) fn mfa_values(&self) -> &[String] {
        &self.inner.mfa_values
    }

    /// Host names that may resolve to a private address, for the MCP client.
    #[cfg(feature = "mcp-rmcp-3")]
    pub(crate) fn private_hosts(&self) -> &[String] {
        &self.inner.private_hosts
    }

    /// The transport of the application, when it replaced the default one.
    #[cfg(all(feature = "mcp-rmcp-3", feature = "reqwest"))]
    pub(crate) fn own_transport(&self) -> bool {
        self.inner.own_transport
    }

    /// True when the settings have web login, which the web methods need.
    pub fn has_web_login(&self) -> bool {
        self.inner.web.is_some()
    }

    /// Login. Without `web_login` in the settings, only `ZitadelLoopbackLogin` works with it.
    pub fn login(&self) -> &ZitadelLogin {
        &self.inner.login
    }

    /// Logout.
    ///
    /// # Errors
    /// `config_invalid` without `web_login` in the settings.
    pub fn logout(&self) -> Result<&ZitadelLogout> {
        Ok(&self.web()?.logout)
    }

    /// Sessions.
    ///
    /// # Errors
    /// `config_invalid` without `web_login` in the settings.
    pub fn sessions(&self) -> Result<&ZitadelSessions> {
        Ok(&self.web()?.sessions)
    }

    /// The login, callback and logout routes.
    ///
    /// # Errors
    /// `config_invalid` without `web_login` in the settings.
    pub fn routes(&self) -> Result<ZitadelRouteHandler> {
        Ok(self.web()?.routes.clone())
    }

    /// The session middleware.
    ///
    /// # Errors
    /// `config_invalid` without `web_login` in the settings.
    pub fn session_middleware(&self) -> Result<ZitadelSessionMiddleware> {
        Ok(ZitadelSessionMiddleware::new(self.web()?.sessions.clone()))
    }

    /// The default guard.
    ///
    /// # Errors
    /// `config_invalid` without `web_login` and without an own default guard.
    pub fn default_guard(&self) -> Result<Arc<dyn ZitadelGuard>> {
        self.inner
            .default_guard
            .clone()
            .ok_or_else(|| ZitadelAuthError::config_invalid("web_login"))
    }

    /// A guard for a role, a scope or an action.
    pub fn permission_guard(
        &self,
        subject: impl Into<ZitadelSubject>,
    ) -> Result<ZitadelPermissionGuard> {
        let guard = ZitadelPermissionGuard::new(
            subject.into(),
            self.inner.deciders.clone(),
            Arc::clone(&self.inner.dialect),
        )?;
        Ok(match self.inner.login_guard.clone() {
            Some(login) => guard.after(login),
            None => guard,
        })
    }

    fn reject_guard(&self) -> ZitadelRejectGuard {
        let guard = ZitadelRejectGuard::new(Arc::clone(&self.inner.dialect));
        match self.web() {
            Ok(web) => guard.sessions(web.sessions.clone()),
            Err(_) => guard,
        }
    }

    fn actor_guard(
        &self,
        allow: impl Fn(&ZitadelUserId) -> bool + Send + Sync + 'static,
    ) -> ZitadelActorGuard {
        let guard = ZitadelActorGuard::new(allow, Arc::clone(&self.inner.dialect));
        match self.inner.login_guard.clone() {
            Some(login) => guard.after(login),
            None => guard,
        }
    }

    /// A guard for a stronger or newer login.
    pub fn assurance_guard(&self, assurance: ZitadelAssurance) -> ZitadelAssuranceGuard {
        let guard = ZitadelAssuranceGuard::new(
            assurance,
            self.inner.mfa_values.clone(),
            Arc::clone(&self.inner.services.clock),
            Arc::clone(&self.inner.dialect),
        );
        match self.inner.login_guard.clone() {
            Some(login) => guard.after(login),
            None => guard,
        }
    }

    /// Makes guards with the settings of this application.
    pub fn guards(&self) -> ZitadelGuards<'_> {
        ZitadelGuards { auth: self }
    }

    /// One answer for each object, in order.
    pub async fn can_all(
        &self,
        principal: &ZitadelPrincipal,
        action: ZitadelAction,
        objects: impl IntoIterator<Item = ZitadelObjectRef>,
    ) -> Result<Vec<ZitadelAnswer>> {
        let questions: Vec<_> = objects
            .into_iter()
            .map(|o| ZitadelQuestion::new(principal.clone(), action.clone()).object(o))
            .collect();
        self.inner
            .services
            .limit(self.inner.deciders.ask_all(&questions))
            .await?
    }

    /// May the caller do this? A role in the team of the caller, a scope or an action.
    pub async fn can(
        &self,
        principal: &ZitadelPrincipal,
        subject: impl Into<ZitadelSubject>,
    ) -> Result<ZitadelAnswer> {
        self.ask(ZitadelQuestion::new(principal.clone(), subject))
            .await
    }

    /// A question with an object or a team.
    pub async fn ask(&self, question: ZitadelQuestion) -> Result<ZitadelAnswer> {
        self.inner
            .services
            .limit(self.inner.deciders.ask(question))
            .await?
    }

    /// An API at this address.
    pub fn resource(&self, address: ZitadelResourceUrl) -> ZitadelProtectedResource {
        ZitadelProtectedResource::new(
            address,
            self.inner.config.issuer.clone(),
            Arc::clone(&self.inner.verifier),
        )
    }

    /// Tokens of the application itself, for these scopes and APIs.
    pub fn service_tokens(
        &self,
        scopes: Vec<ZitadelScope>,
        resources: Vec<ZitadelResourceUrl>,
    ) -> ZitadelServiceTokenSource {
        // The identity of all libraries: client, API and scopes.
        let join = |parts: Vec<&str>| parts.join(" ");
        let key = format!(
            "{}\0{}\0{}",
            self.inner.config.client_id,
            join(resources.iter().map(ZitadelResourceUrl::as_str).collect()),
            join(scopes.iter().map(ZitadelScope::as_str).collect())
        );
        ZitadelServiceTokenSource::new(
            self.inner.client.clone(),
            ZitadelServiceGrant::new(scopes, resources),
            self.inner.sealer.clone(),
            self.inner.services.clone(),
            &key,
        )
    }

    /// Tokens with the key of a service account (RFC 7523). `subject` is the user of the key.
    pub fn assertion_tokens(
        &self,
        subject: &ZitadelUserId,
        signer: impl ZitadelSigner + 'static,
        scopes: Vec<ZitadelScope>,
        resources: Vec<ZitadelResourceUrl>,
    ) -> ZitadelServiceTokenSource {
        let key = format!(
            "assertion:{subject}:{}",
            signer.public_key().key_id().map_or("", |id| id.as_str())
        );
        let grant = ZitadelAssertionGrant::new(
            signer,
            subject.to_string(),
            self.inner.config.issuer.clone(),
            scopes,
            self.inner.services.clone(),
        )
        .resources(resources);
        ZitadelServiceTokenSource::new(
            self.inner.client.clone(),
            grant,
            self.inner.sealer.clone(),
            self.inner.services.clone(),
            &key,
        )
    }

    /// Checks tokens at the server, for `ZitadelProtectedResource::verifier`.
    pub fn remote_verifier(&self) -> ZitadelRemoteVerifier {
        ZitadelRemoteVerifier::new(
            self.inner.client.clone(),
            Arc::clone(&self.inner.dialect),
            self.inner.services.clone(),
            self.inner.config.leeway.as_secs(),
        )
    }

    /// Tokens for single APIs of a logged-in user.
    pub fn tokens(&self) -> ZitadelTokens {
        let tokens = ZitadelTokens::new(
            self.inner.renewer.clone(),
            self.inner.services.clone(),
            self.inner.dialect.as_ref(),
        );
        match self.web() {
            Ok(web) => tokens.login_url(web.sessions.login_url().clone()),
            Err(_) => tokens,
        }
    }

    /// The client of the token, revocation and introspection endpoints.
    pub fn token_client(&self) -> &ZitadelTokenClient {
        &self.inner.client
    }

    /// The addresses of the login server.
    pub async fn metadata(&self) -> Result<Arc<ZitadelServerMetadata>> {
        self.inner.discovery.metadata().await
    }

    /// The settings.
    pub fn config(&self) -> &ZitadelAuthConfig {
        &self.inner.config
    }

    /// The resolved parts.
    pub fn services(&self) -> &ZitadelServices {
        &self.inner.services
    }

    /// The dialect.
    pub fn dialect(&self) -> &Arc<dyn ZitadelDialect> {
        &self.inner.dialect
    }

    /// Fails when the login server cannot be read, such as at startup.
    pub async fn ready(&self) -> Result<()> {
        self.metadata().await.map(|_| ())
    }

    /// Waits for running background work, such as a started renewal.
    pub async fn close(&self) {
        while self.inner.running.load(Ordering::SeqCst) > 0 {
            self.inner
                .services
                .runtime
                .sleep(Duration::from_millis(10))
                .await;
        }
    }
}
