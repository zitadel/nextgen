//! `ZitadelAuth`: the one object of an application.

pub use crate::options::*;
pub use crate::parts::*;

use crate::authorize::ZitadelAssurance;
use crate::config::{ZitadelAuthConfig, ZitadelSignInOptions, ZitadelWebLogin};
use crate::credential::{
    ZitadelCredential, ZitadelPublicCredential, ZitadelSealer, ZitadelSecretCredential,
};
use crate::dialect::{
    ZitadelDialect, ZitadelPrincipal, ZitadelTokenVerifier, ZitadelV4Dialect, ZitadelV5Dialect,
};
use crate::failure::Invalid as _;
use crate::failure::{Result, ZitadelAuthError};
use crate::grant::{
    ZitadelAssertionGrant, ZitadelServiceGrant, ZitadelTokenClient, ZitadelTokenRenewer,
};
use crate::guard::{
    ZitadelActorGuard, ZitadelAssuranceGuard, ZitadelGuard, ZitadelLoginGuard,
    ZitadelPermissionGuard, ZitadelRejectGuard, ZitadelSignedOutGuard,
};
use crate::hosted::ZitadelHostedProxy;
use crate::identifier::{ZitadelResourceUrl, ZitadelRole, ZitadelScope, ZitadelUserId};
use crate::jose::{
    Keys, ZitadelAlgorithm, ZitadelKeySet, ZitadelSigner, ZitadelStandardAlgorithms,
};
use crate::login::{LoginParts, WebLoginParts, ZitadelAttemptCookie, ZitadelLogin};
use crate::logout::{
    LogoutParts, ZitadelBackChannelReceiver, ZitadelLogout, ZitadelLogoutReceiver,
};
use crate::metadata::{ZitadelDiscovery, ZitadelServerMetadata};
use crate::middleware::{Routes, ZitadelRouteHandler, ZitadelSessionMiddleware};
use crate::permission::{
    Deciders, ZitadelAction, ZitadelAnswer, ZitadelObjectRef, ZitadelQuestion, ZitadelSubject,
};
use crate::port::{
    ZitadelCache, ZitadelClock, ZitadelMemoryCache, ZitadelMemoryLocker, ZitadelRuntime,
    ZitadelServices,
};
use crate::proxy::ClientAddress;
use crate::resource::{
    DefaultVerifier, ZitadelLocalVerifier, ZitadelProtectedResource, ZitadelRemoteVerifier,
};
use crate::session::{
    LapsingSource, ZitadelCookieSession, ZitadelHostedSession, ZitadelMe, ZitadelSessionIndex,
    ZitadelSessions, ZitadelStoredSession, ZitadelUserSession, ZitadelUserSessionSource,
    ZitadelUserSessionStore,
};
use crate::token::{ZitadelServiceTokenSource, ZitadelTokens};
use std::future::Future;
use std::pin::Pin;
use std::sync::Arc;
use std::sync::atomic::{AtomicUsize, Ordering};
use std::time::Duration;
use url::Url;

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

impl ZitadelAuthBuilder {
    fn services(&self) -> Result<(ZitadelServices, Arc<AtomicUsize>)> {
        let http_client = match &self.http_client {
            Some(client) => Arc::clone(client),
            #[cfg(feature = "reqwest")]
            None => Arc::new(crate::port::ZitadelReqwestClient::new()?)
                as Arc<dyn crate::port::ZitadelHttpClient>,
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

    /// The paths of the logout receivers without their slashes, each one once.
    fn receiver_paths(&mut self) -> Result<Vec<(String, Arc<dyn ZitadelLogoutReceiver>)>> {
        let mut paths: Vec<(String, Arc<dyn ZitadelLogoutReceiver>)> = Vec::new();
        for (path, receiver) in std::mem::take(&mut self.receivers) {
            let name = path.trim_matches('/').to_owned();
            if !path.starts_with('/') || paths.iter().any(|(other, _)| *other == name) {
                return Err(ZitadelAuthError::config_invalid("logout_receiver"));
            }
            paths.push((name, receiver));
        }
        Ok(paths)
    }

    /// Checks the settings. It makes no network call.
    #[allow(clippy::too_many_lines)]
    pub fn build(mut self) -> Result<ZitadelAuth> {
        let mut receivers = self.receiver_paths()?;
        let (services, running) = self.services()?;
        #[cfg(all(feature = "mcp-rmcp-3", feature = "reqwest"))]
        let own_transport = self.http_client.is_some();
        let config = self.config;
        if config.leeway > ZitadelAuthConfig::MAX_LEEWAY {
            return Err(ZitadelAuthError::config_invalid("leeway"));
        }
        let issuer = config.issuer.clone();
        let confidential = self.credential.is_some() || config.client_secret.is_some();
        let credential: Arc<dyn ZitadelCredential> = match (self.credential, &config.client_secret)
        {
            // Two ways to prove the application: one of them is a mistake.
            (Some(_), Some(_)) => {
                return Err(ZitadelAuthError::config_invalid("client_secret"));
            }
            (Some(credential), None) => credential,
            (None, Some(secret)) if secret.reveal().is_empty() => {
                return Err(ZitadelAuthError::config_invalid("client_secret"));
            }
            (None, Some(secret)) => Arc::new(ZitadelSecretCredential::new(secret.clone())),
            (None, None) => Arc::new(ZitadelPublicCredential),
        };
        let algorithms = if self.algorithms.is_empty() {
            ZitadelStandardAlgorithms::all()
        } else {
            self.algorithms
        };
        let session_store = self.session_store;
        let (session_source, session_index, lapsing) = match &config.web_login {
            _ if config.is_hosted() => {
                if session_store.is_some() {
                    return Err(ZitadelAuthError::config_invalid("session_source"));
                }
                (
                    Some(hosted_source(&config, self.session_source, &services)?),
                    None,
                    None,
                )
            }
            Some(web) => {
                let (source, index, lapsing) =
                    session_source(web, self.session_source, session_store, &services)?;
                (Some(source), index, lapsing)
            }
            None => (self.session_source, None, None),
        };
        let hosted_login = session_source.as_ref().and_then(|s| s.hosted()).is_some()
            && (config.is_hosted() || config.web_login.is_some());
        let dialect = self.dialect.unwrap_or_else(|| {
            if hosted_login {
                Arc::new(ZitadelV5Dialect)
            } else {
                Arc::new(ZitadelV4Dialect)
            }
        });
        let mut parts = ZitadelParts {
            issuer: issuer.clone(),
            services,
            credential,
            session_source,
            dialect,
            decider: self.decider,
            token_verifier: self.verifier,
            login_hooks: self.hooks,
            authorize_steps: self.steps,
            algorithms,
        };
        for decorate in self.decorators {
            parts = decorate(parts);
        }
        // The source that the application ends with decides between the two logins.
        let found = parts.session_source.as_ref().and_then(|s| s.hosted());
        let hosted = match found {
            Some(source) if config.is_hosted() || config.web_login.is_some() => {
                Some(configure_hosted(source, &config, &parts.services)?)
            }
            None if config.is_hosted() => {
                return Err(ZitadelAuthError::config_invalid("session_source"));
            }
            _ => None,
        };
        if let Some(session) = &hosted {
            parts.session_source = Some(Arc::new(session.clone()));
        }
        #[cfg(test)]
        let resolved = parts.clone();
        let services = parts.services;
        let algorithms = parts.algorithms;
        let dialect = parts.dialect;
        let discovery = match self.metadata {
            Some(metadata) => ZitadelDiscovery::given(issuer.clone(), services.clone(), metadata)?,
            None => ZitadelDiscovery::new(issuer.clone(), services.clone()),
        };
        let mut client = ZitadelTokenClient::new(
            issuer.clone(),
            config.client_id.clone(),
            parts.credential,
            discovery.clone(),
            services.clone(),
        );
        match (self.dpop, self.proof_sender) {
            (Some(_), Some(_)) => return Err(ZitadelAuthError::config_invalid("proof_sender")),
            (Some(sender), None) => {
                let sender = sender?.clock(Arc::clone(&services.clock));
                client = client.proof_sender(Arc::new(sender));
            }
            (None, Some(proof)) => client = client.proof_sender(proof),
            (None, None) => {}
        }
        let keys = Arc::new(Keys::new(
            (!self.signing_keys.is_empty()).then(|| ZitadelKeySet::fixed(self.signing_keys)),
        ));
        let leeway = config.leeway.as_secs();
        let sealer = config
            .web_login
            .as_ref()
            .map(|web| ZitadelSealer::with_random(web.secrets(), Arc::clone(&services.random)))
            .transpose()?;
        let renewer = ZitadelTokenRenewer::new(client.clone(), sealer.clone(), services.clone());
        let verifier = parts.token_verifier.unwrap_or_else(|| {
            Arc::new(DefaultVerifier {
                local: ZitadelLocalVerifier::with_keys(
                    discovery.clone(),
                    Arc::clone(&keys),
                    algorithms.clone(),
                    Arc::clone(&dialect),
                    services.clone(),
                    leeway,
                ),
                remote: confidential.then(|| {
                    ZitadelRemoteVerifier::new(
                        client.clone(),
                        Arc::clone(&dialect),
                        services.clone(),
                        leeway,
                    )
                }),
            })
        });
        let deciders = Deciders {
            actions: parts.decider,
        };

        let mut receivers_left = Vec::new();
        if hosted.is_some() {
            receivers_left = std::mem::take(&mut receivers);
        }
        let web = match (
            config.web_login.clone().filter(|_| hosted.is_none()),
            sealer.clone(),
            parts.session_source,
        ) {
            (Some(web), Some(sealer), Some(source)) => Some(WebDraft::build(
                &web,
                sealer,
                WebParts {
                    source,
                    session_index,
                    lapsing,
                    receivers,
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
            dialect: Arc::clone(&dialect),
            client: client.clone(),
            steps: parts.authorize_steps,
            hooks: parts.login_hooks,
            services: services.clone(),
        });
        let web = web.map(|w| w.finish(login.clone())).or_else(|| {
            hosted.map(|session| {
                hosted_web(
                    &config,
                    session,
                    &login,
                    &renewer,
                    &services,
                    receivers_left,
                    self.client_address,
                )
            })
        });
        let login_guard = web.as_ref().map(|w| {
            ZitadelLoginGuard::new(w.sessions.clone(), login.clone(), Arc::clone(&dialect))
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
                keys: Arc::clone(&keys),
                client,
                renewer,
                sealer,
                verifier,
                deciders,
                dialect,
                #[cfg(test)]
                parts: resolved,
                mfa_values: self.mfa_values,
                default_guard,
                login_guard,
                private_hosts: self.private_hosts,
                #[cfg(all(feature = "mcp-rmcp-3", feature = "reqwest"))]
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
    source: Arc<dyn ZitadelUserSessionSource>,
    /// Set for the library's own sources, which clear the cookie of an ended session.
    lapsing: Option<Arc<dyn LapsingSource>>,
    /// Set for a session store, which can end sessions on a logout message.
    session_index: Option<Arc<dyn ZitadelSessionIndex>>,
    receivers: Vec<(String, Arc<dyn ZitadelLogoutReceiver>)>,
    issuer: crate::identifier::ZitadelIssuer,
    client_id: crate::identifier::ZitadelClientId,
    leeway: u64,
    discovery: ZitadelDiscovery,
    keys: Arc<Keys>,
    algorithms: Vec<Arc<dyn ZitadelAlgorithm>>,
    client: ZitadelTokenClient,
    renewer: ZitadelTokenRenewer,
    services: ZitadelServices,
}

type SessionSource = (
    Arc<dyn ZitadelUserSessionSource>,
    Option<Arc<dyn ZitadelSessionIndex>>,
    Option<Arc<dyn LapsingSource>>,
);

/// The session source of the hosted settings, or the one of the application.
fn hosted_source(
    config: &ZitadelAuthConfig,
    source: Option<Arc<dyn ZitadelUserSessionSource>>,
    services: &ZitadelServices,
) -> Result<Arc<dyn ZitadelUserSessionSource>> {
    config.check_hosted()?;
    match (source, &config.project_id, &config.project_secret) {
        (Some(source), _, _) => Ok(source),
        (None, Some(project), Some(secret)) => Ok(Arc::new(configure_hosted(
            &ZitadelHostedSession::new(
                project.clone(),
                secret.clone(),
                Arc::clone(&services.http_client),
                Arc::clone(&services.clock),
            ),
            config,
            services,
        )?)),
        _ => Err(ZitadelAuthError::config_invalid("project_id")),
    }
}

/// A hosted session with the settings of the application.
fn configure_hosted(
    session: &ZitadelHostedSession,
    config: &ZitadelAuthConfig,
    services: &ZitadelServices,
) -> Result<ZitadelHostedSession> {
    config.check_pages()?;
    let app = public_address(config);
    let server = Url::parse(config.issuer.as_str()).invalid("url")?;
    let secure = app.is_none_or(|url| url.scheme() == "https");
    let mut session = session
        .for_server(server, secure)?
        .with_runtime(Arc::clone(&services.runtime))
        .call_timeout(config.proxy_timeout);
    if app.is_none() {
        session = session.per_request_origin();
    }
    if config.trust_forwarded_headers {
        session = session.trust_forwarded_headers();
    }
    Ok(session)
}

/// The fixed public address of the application, when the settings name one.
fn public_address(config: &ZitadelAuthConfig) -> Option<&Url> {
    config
        .web_login
        .as_ref()
        .map(ZitadelWebLogin::redirect_url)
        .or(config.redirect_url.as_ref())
}

/// The sessions, the logout and the proxy of the hosted login.
fn hosted_web(
    config: &ZitadelAuthConfig,
    session: ZitadelHostedSession,
    login: &ZitadelLogin,
    renewer: &ZitadelTokenRenewer,
    services: &ZitadelServices,
    receivers: Vec<(String, Arc<dyn ZitadelLogoutReceiver>)>,
    client_address: Option<ClientAddress>,
) -> Web {
    let sessions = ZitadelSessions::with_page(
        Arc::new(session.clone()),
        renewer.clone(),
        services.clone(),
        config.login_path.clone(),
        config.sign_in.clone(),
    );
    let default_return_to = config.web_login.as_ref().map_or_else(
        || config.default_return_to.clone(),
        |web| web.default_return_to.clone(),
    );
    let logout = ZitadelLogout::hosted(
        session.clone(),
        default_return_to,
        config.issuer.as_str().to_owned(),
    );
    let proxy = ZitadelHostedProxy::with(session, public_address(config).cloned())
        .login_path(&config.login_path)
        .with_client_address(client_address);
    let routes = ZitadelRouteHandler::new(Routes {
        login: login.clone(),
        logout: logout.clone(),
        callback: "/auth/callback".to_owned(),
        base: "/auth/".to_owned(),
        receivers,
        proxy: Some(proxy),
    });
    Web {
        logout,
        sessions,
        routes,
    }
}

/// The own source, the store of the application, or else the cookie.
fn session_source(
    web: &ZitadelWebLogin,
    source: Option<Arc<dyn ZitadelUserSessionSource>>,
    store: Option<(
        Arc<dyn ZitadelUserSessionStore>,
        Arc<dyn ZitadelSessionIndex>,
    )>,
    services: &ZitadelServices,
) -> Result<SessionSource> {
    let redirect_url = web.redirect_url();
    let sealer = || ZitadelSealer::with_random(web.secrets(), Arc::clone(&services.random));
    Ok(match (source, store) {
        (Some(_), Some(_)) => return Err(ZitadelAuthError::config_invalid("session_source")),
        (Some(source), None) => (source, None, None),
        (None, Some((store, index))) => {
            let source = Arc::new(ZitadelStoredSession::new(
                store,
                sealer()?,
                web.lifetime(),
                redirect_url,
                services.clone(),
            ));
            (source.clone(), Some(index), Some(source))
        }
        (None, None) => {
            let source = Arc::new(ZitadelCookieSession::new(
                sealer()?,
                web.lifetime(),
                redirect_url,
                services.clone(),
            ));
            (source.clone(), None, Some(source))
        }
    })
}

/// The web parts before the login exists.
struct WebDraft {
    parts: WebLoginParts,
    logout: ZitadelLogout,
    callback: String,
    base: String,
    receivers: Vec<(String, Arc<dyn ZitadelLogoutReceiver>)>,
}

impl WebDraft {
    fn build(web: &ZitadelWebLogin, sealer: ZitadelSealer, parts: WebParts) -> Result<Self> {
        let redirect_url = web.redirect_url().clone();
        let services = parts.services;
        let mut receivers = parts.receivers;
        crate::middleware::check_receivers(&receivers)?;
        let source = parts.source;
        if receivers.is_empty()
            && let Some(index) = parts.session_index
        {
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
        let callback = redirect_url.path().to_owned();
        let base = callback
            .rsplit_once('/')
            .map_or("/", |(base, _)| base)
            .to_owned()
            + "/";
        let sessions = ZitadelSessions::new(
            source,
            parts.renewer,
            services,
            redirect_url.join("login").invalid("url")?,
        )
        .with_lapsing(parts.lapsing);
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
        })
    }

    fn finish(self, login: ZitadelLogin) -> Web {
        let routes = ZitadelRouteHandler::new(Routes {
            login,
            logout: self.logout.clone(),
            callback: self.callback,
            base: self.base,
            receivers: self.receivers,
            proxy: None,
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
    keys: Arc<Keys>,
    client: ZitadelTokenClient,
    renewer: ZitadelTokenRenewer,
    sealer: Option<ZitadelSealer>,
    verifier: Arc<dyn ZitadelTokenVerifier>,
    deciders: Deciders,
    dialect: Arc<dyn ZitadelDialect>,
    #[cfg(test)]
    parts: ZitadelParts,
    mfa_values: Vec<String>,
    default_guard: Option<Arc<dyn ZitadelGuard>>,
    #[cfg_attr(not(feature = "mcp-rmcp-3"), allow(dead_code))]
    private_hosts: Vec<String>,
    #[cfg_attr(not(feature = "reqwest"), allow(dead_code))]
    #[cfg(all(feature = "mcp-rmcp-3", feature = "reqwest"))]
    own_transport: bool,
    web: Option<Web>,
    login: ZitadelLogin,
}

/// Guards with the settings of one application.
pub struct ZitadelGuards<'a> {
    auth: &'a ZitadelAuth,
}

impl ZitadelGuards<'_> {
    /// A session, or else the login page.
    ///
    /// # Errors
    /// `config_invalid` without `web_login`.
    pub fn login(&self) -> Result<Arc<dyn ZitadelGuard>> {
        self.auth
            .inner
            .login_guard
            .clone()
            .map(|guard| Arc::new(guard) as Arc<dyn ZitadelGuard>)
            .ok_or_else(|| ZitadelAuthError::config_invalid("web_login"))
    }

    /// The login guard with its own options of the login page of the hosted login.
    ///
    /// # Errors
    /// `config_invalid` without a login guard or the hosted login, or for a value that is not
    /// accepted.
    pub fn login_with(&self, sign_in: ZitadelSignInOptions) -> Result<ZitadelLoginGuard> {
        sign_in.validate()?;
        self.auth
            .inner
            .login_guard
            .clone()
            .ok_or_else(|| ZitadelAuthError::config_invalid("web_login"))?
            .sign_in(sign_in)
    }

    /// Keeps signed-in users away from a page, such as the login page. They go to
    /// `redirect_to`, a path of this application.
    ///
    /// # Errors
    /// `config_invalid` without sessions, or for an address that is not a local path.
    pub fn signed_out(&self, redirect_to: &str) -> Result<ZitadelSignedOutGuard> {
        ZitadelSignedOutGuard::new(self.auth.sessions()?.clone(), redirect_to)
    }

    /// A role, a scope or an action. Only a browser page load goes to the login page; other requests
    /// without a caller get 401.
    pub fn permission(&self, subject: impl Into<ZitadelSubject>) -> Result<ZitadelPermissionGuard> {
        self.auth.permission_guard(subject)
    }

    /// A role that the caller holds in its team. Short for [`permission`](Self::permission).
    ///
    /// # Errors
    /// `config_invalid` for an empty role.
    pub fn role(&self, role: &str) -> Result<ZitadelPermissionGuard> {
        self.permission(ZitadelRole::new(role))
    }

    /// A scope that the token carries. Short for [`permission`](Self::permission).
    ///
    /// # Errors
    /// `config_invalid` for an empty scope.
    pub fn scope(&self, scope: &str) -> Result<ZitadelPermissionGuard> {
        if scope.is_empty() {
            return Err(ZitadelAuthError::config_invalid("scope"));
        }
        self.permission(ZitadelScope::new(scope))
    }

    /// A stronger or newer login.
    pub fn step_up(&self, assurance: ZitadelAssurance) -> Result<ZitadelAssuranceGuard> {
        if assurance == ZitadelAssurance::new() {
            return Err(ZitadelAuthError::config_invalid("assurance"));
        }
        if assurance.max_age_seconds == Some(0) {
            return Err(ZitadelAuthError::config_invalid("maxAgeSeconds"));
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
        self.inner
            .web
            .as_ref()
            .is_some_and(|w| !w.sessions.is_hosted())
    }

    /// The reads of the user of a session about their own account. Only the hosted login has
    /// them.
    ///
    /// # Errors
    /// `config_invalid` without the hosted login, and `login_required` for a session without
    /// a token.
    pub fn me(&self, session: &ZitadelUserSession) -> Result<ZitadelMe> {
        self.web()?
            .sessions
            .hosted()
            .ok_or_else(|| ZitadelAuthError::config_invalid("project_id"))?
            .me(session)
            .ok_or_else(|| ZitadelAuthError::login_required(None))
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
        Ok(ZitadelSessionMiddleware::new(self.web()?.sessions.clone())
            .dialect(Arc::clone(&self.inner.dialect)))
    }

    /// The guard of a route that names none: the own one, or else the login guard. Without
    /// `web_login` there is no login page, so it refuses a request without a session.
    ///
    /// # Errors
    /// None today.
    pub fn default_guard(&self) -> Result<Arc<dyn ZitadelGuard>> {
        Ok(self
            .inner
            .default_guard
            .clone()
            .unwrap_or_else(|| Arc::new(self.reject_guard())))
    }

    /// The replaceable parts as the decorator left them.
    #[cfg(test)]
    pub(crate) fn parts(&self) -> &ZitadelParts {
        &self.inner.parts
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

    /// True only when the caller may do this with every object. True for no objects.
    pub async fn can_all(
        &self,
        principal: &ZitadelPrincipal,
        action: ZitadelAction,
        objects: impl IntoIterator<Item = ZitadelObjectRef>,
    ) -> Result<bool> {
        let answers = self.decide_all(principal, action, objects).await?;
        Ok(answers.iter().all(|answer| answer.allowed))
    }

    /// One answer for each object, in order.
    pub async fn decide_all(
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
    ) -> Result<bool> {
        Ok(self.decide(principal, subject).await?.allowed)
    }

    /// The same question as [`Self::can`], with the reason of the answer.
    pub async fn decide(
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

    /// The deciders of the application, which the endpoint asks.
    #[cfg(feature = "mcp-rmcp-3")]
    pub(crate) fn deciders(&self) -> Deciders {
        self.inner.deciders.clone()
    }

    /// An API at this address.
    pub fn resource(&self, address: ZitadelResourceUrl) -> ZitadelProtectedResource {
        ZitadelProtectedResource::new(
            address,
            self.inner.config.issuer.clone(),
            Arc::clone(&self.inner.verifier),
            crate::guard::owner_of(self.inner.dialect.as_ref()),
        )
        .deciders(self.inner.deciders.clone())
    }

    /// Tokens of the application itself, for these scopes and APIs.
    pub fn service_tokens(
        &self,
        scopes: Vec<ZitadelScope>,
        resources: Vec<ZitadelResourceUrl>,
    ) -> ZitadelServiceTokenSource {
        // The identity of all libraries: issuer, client, API and scopes.
        let join = |parts: Vec<&str>| parts.join(" ");
        let head = format!(
            "{}\n{}",
            self.inner.config.issuer.as_str(),
            self.inner.config.client_id
        );
        let tail = format!(
            "\0{}\0{}",
            join(resources.iter().map(ZitadelResourceUrl::as_str).collect()),
            join(scopes.iter().map(ZitadelScope::as_str).collect())
        );
        ZitadelServiceTokenSource::bound(
            self.inner.client.clone(),
            ZitadelServiceGrant::new(scopes, resources),
            self.inner.sealer.clone(),
            self.inner.services.clone(),
            &head,
            &tail,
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
        let public = signer.public_key();
        let identity = [
            format!("assertion:{subject}"),
            public.key_id().map_or("", |id| id.as_str()).to_owned(),
            public.thumbprint().as_str().to_owned(),
            self.inner.config.issuer.as_str().to_owned(),
            self.inner.config.client_id.to_string(),
        ]
        .join("\n");
        let join = |parts: Vec<&str>| parts.join(" ");
        let key = format!(
            "{identity}\0{}\0{}",
            join(resources.iter().map(ZitadelResourceUrl::as_str).collect()),
            join(scopes.iter().map(ZitadelScope::as_str).collect())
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
            Ok(web) => match web.sessions.login_url() {
                Some(url) => tokens.login_url(url.clone()),
                None => tokens,
            },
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

    /// The resolved transport, time, cache and locker.
    #[cfg(any(test, feature = "mcp-rmcp-3"))]
    pub(crate) fn services(&self) -> &ZitadelServices {
        &self.inner.services
    }

    /// The cache that the library uses, for own parts such as a replay guard.
    pub fn cache(&self) -> Arc<dyn ZitadelCache> {
        Arc::clone(&self.inner.services.cache)
    }

    /// The clock that the library uses, for own parts.
    pub fn clock(&self) -> Arc<dyn ZitadelClock> {
        Arc::clone(&self.inner.services.clock)
    }

    /// The dialect.
    pub fn dialect(&self) -> &Arc<dyn ZitadelDialect> {
        &self.inner.dialect
    }

    /// Fails when the login server cannot be read, such as at startup.
    pub async fn ready(&self) -> Result<()> {
        // The hosted login has no metadata to read.
        if self
            .inner
            .web
            .as_ref()
            .is_some_and(|w| w.sessions.is_hosted())
        {
            return Ok(());
        }
        self.metadata().await?;
        self.inner
            .keys
            .get(&self.inner.discovery, &self.inner.services)
            .await?
            .load()
            .await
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

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "auth_test.rs"]
mod tests;
