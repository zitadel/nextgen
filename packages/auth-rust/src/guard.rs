//! Guards decide whether a request proceeds, is redirected, or is refused.

use std::convert::Infallible;
use std::future::Future;
use std::pin::Pin;
use std::sync::Arc;
use std::task::{Context, Poll};

use async_trait::async_trait;
use bytes::Bytes;
use http::{HeaderMap, HeaderValue, StatusCode};

use crate::authorize::ZitadelAssurance;
use crate::dialect::{
    ZitadelDialect, ZitadelExpectation, ZitadelPrincipal, ZitadelPrincipalKind,
    ZitadelTokenVerifier,
};
use crate::failure::{
    Result, ZitadelAuthError, ZitadelChallenge, ZitadelErrorCode, ZitadelProblem,
};
use crate::identifier::ZitadelUserId;
use crate::login::{ZitadelLogin, ZitadelLoginStartOptions, ZitadelRedirect};
use crate::permission::{Deciders, ZitadelQuestion, ZitadelSubject};
use crate::port::{BoxError, ZitadelBody, ZitadelClock, read_limited};
use crate::session::{ZitadelSessions, ZitadelUserSession};
use crate::telemetry::{self, Operation};

/// The request that a guard sees.
#[non_exhaustive]
pub struct ZitadelGuardRequest {
    /// Method, address, headers and extensions.
    pub parts: http::request::Parts,
    /// The body, when a guard asked for it with `body_limit`.
    pub body: Option<Bytes>,
}

impl ZitadelGuardRequest {
    /// A request without a body.
    pub fn new(parts: http::request::Parts) -> Self {
        Self { parts, body: None }
    }

    pub(crate) fn copy(&self) -> Self {
        let mut parts = http::Request::new(()).into_parts().0;
        parts.method = self.parts.method.clone();
        parts.uri = self.parts.uri.clone();
        parts.version = self.parts.version;
        parts.headers = self.parts.headers.clone();
        parts.extensions = self.parts.extensions.clone();
        Self {
            parts,
            body: self.body.clone(),
        }
    }
}

/// What a guard decided.
#[derive(Debug)]
#[allow(clippy::large_enum_variant)]
pub enum ZitadelGuardResult {
    /// The handler runs.
    Proceed(ZitadelProceed),
    /// The browser goes elsewhere.
    Redirect(ZitadelRedirect),
    /// The request ends here.
    Refuse(ZitadelRefuse),
}

impl ZitadelGuardResult {
    /// The refusal that an error means.
    pub fn refuse(error: ZitadelAuthError) -> Self {
        Self::Refuse(ZitadelRefuse::from(error))
    }
}

/// The request proceeds.
#[derive(Debug, Clone, Default)]
#[non_exhaustive]
pub struct ZitadelProceed {
    /// The caller.
    pub principal: Option<ZitadelPrincipal>,
    /// The session.
    pub session: Option<ZitadelUserSession>,
    /// Cookies that the answer must carry, such as after a renewal.
    pub cookies: Vec<HeaderValue>,
    /// Other headers of the answer, such as of a proof check.
    pub headers: HeaderMap,
}

/// The request ends here.
#[derive(Debug)]
pub struct ZitadelRefuse {
    /// The status.
    pub status: StatusCode,
    /// The code.
    pub code: ZitadelErrorCode,
    /// Headers of the answer.
    pub headers: HeaderMap,
    /// The body.
    pub problem: Option<ZitadelProblem>,
    /// The error behind it, for logs.
    pub cause: Option<Arc<dyn std::error::Error + Send + Sync>>,
}

impl From<ZitadelAuthError> for ZitadelRefuse {
    fn from(error: ZitadelAuthError) -> Self {
        let mut headers = HeaderMap::new();
        if let Some(challenge) = ZitadelChallenge::for_error(&error) {
            headers.insert(http::header::WWW_AUTHENTICATE, challenge.header_value());
        }
        if error.status() == StatusCode::SERVICE_UNAVAILABLE {
            headers.insert(http::header::RETRY_AFTER, HeaderValue::from_static("1"));
        }
        Self {
            status: error.status(),
            code: error.code(),
            headers,
            problem: None,
            cause: Some(Arc::new(error)),
        }
    }
}

impl ZitadelRefuse {
    /// Writes the body in the form of RFC 9457.
    #[must_use]
    pub fn with_problem(mut self) -> Self {
        let mut problem = ZitadelProblem {
            problem_type: "about:blank".into(),
            title: self.status.canonical_reason().unwrap_or("Error").into(),
            status: self.status.as_u16(),
            detail: None,
            instance: None,
        };
        problem.detail = Some(self.code.to_string());
        self.problem = Some(problem);
        self
    }

    /// The answer.
    pub fn into_response(self) -> http::Response<ZitadelBody> {
        let mut response = match self.problem {
            Some(problem) => problem.to_response().map(ZitadelBody::from),
            None => http::Response::new(ZitadelBody::empty()),
        };
        *response.status_mut() = self.status;
        response.headers_mut().extend(self.headers);
        response
    }
}

/// Decides about a request.
#[async_trait]
pub trait ZitadelGuard: Send + Sync {
    /// Decides.
    async fn decide(&self, request: ZitadelGuardRequest) -> ZitadelGuardResult;

    /// How much of the body the guard reads. Zero means none.
    fn body_limit(&self) -> usize {
        0
    }

    /// The name of a built-in guard in traces. The decisions of other guards have no span.
    #[doc(hidden)]
    fn telemetry_name(&self) -> Option<&'static str> {
        None
    }
}

#[async_trait]
impl<G: ZitadelGuard + ?Sized> ZitadelGuard for Arc<G> {
    async fn decide(&self, request: ZitadelGuardRequest) -> ZitadelGuardResult {
        (**self).decide(request).await
    }
    fn body_limit(&self) -> usize {
        (**self).body_limit()
    }
    fn telemetry_name(&self) -> Option<&'static str> {
        (**self).telemetry_name()
    }
}

/// Makes layers and shared guards.
pub trait ZitadelGuardExt: ZitadelGuard + Sized + 'static {
    /// A `tower` layer.
    fn into_layer(self) -> ZitadelGuardLayer<Self> {
        ZitadelGuardLayer {
            guard: Arc::new(self),
        }
    }
    /// A guard that can be combined with others.
    fn into_shared(self) -> Arc<dyn ZitadelGuard> {
        Arc::new(self)
    }
}

impl<G: ZitadelGuard + 'static> ZitadelGuardExt for G {}

/// Every guard must let the request proceed. They run in order.
pub struct ZitadelAllGuards {
    guards: Vec<Arc<dyn ZitadelGuard>>,
}

impl ZitadelAllGuards {
    /// Needs at least one guard.
    pub fn new(guards: impl IntoIterator<Item = Arc<dyn ZitadelGuard>>) -> Result<Self> {
        let guards: Vec<_> = guards.into_iter().collect();
        if guards.is_empty() {
            return Err(ZitadelAuthError::config_invalid("guards"));
        }
        Ok(Self { guards })
    }
}

#[async_trait]
impl ZitadelGuard for ZitadelAllGuards {
    async fn decide(&self, mut request: ZitadelGuardRequest) -> ZitadelGuardResult {
        let mut proceed = ZitadelProceed::default();
        for guard in &self.guards {
            match guard.decide(request.copy()).await {
                ZitadelGuardResult::Proceed(next) => {
                    // Later guards see the caller that an earlier one found.
                    if let Some(principal) = next.principal {
                        request.parts.extensions.insert(principal.clone());
                        proceed.principal = Some(principal);
                    }
                    proceed.cookies.extend(next.cookies);
                    proceed.headers.extend(next.headers);
                    if let Some(session) = next.session {
                        request.parts.extensions.insert(session.clone());
                        proceed.session = Some(session);
                    }
                }
                ZitadelGuardResult::Redirect(mut redirect) => {
                    redirect.cookies.extend(proceed.cookies);
                    return ZitadelGuardResult::Redirect(redirect);
                }
                ZitadelGuardResult::Refuse(refuse) => {
                    return refused(refuse, proceed.cookies);
                }
            }
        }
        ZitadelGuardResult::Proceed(proceed)
    }

    fn body_limit(&self) -> usize {
        self.guards
            .iter()
            .map(|g| g.as_ref().body_limit())
            .max()
            .unwrap_or(0)
    }
}

/// A guard from an async closure.
pub struct ZitadelFnGuard<F> {
    decide: F,
}

/// A small guard from an async closure, like `tower::service_fn`.
pub fn from_fn<F, Fut>(decide: F) -> ZitadelFnGuard<F>
where
    F: Fn(ZitadelGuardRequest) -> Fut + Send + Sync + 'static,
    Fut: Future<Output = ZitadelGuardResult> + Send + 'static,
{
    ZitadelFnGuard { decide }
}

#[async_trait]
impl<F, Fut> ZitadelGuard for ZitadelFnGuard<F>
where
    F: Fn(ZitadelGuardRequest) -> Fut + Send + Sync + 'static,
    Fut: Future<Output = ZitadelGuardResult> + Send + 'static,
{
    async fn decide(&self, request: ZitadelGuardRequest) -> ZitadelGuardResult {
        (self.decide)(request).await
    }
}

/// Lets only requests with a session proceed. A page load is sent to the login page.
#[derive(Clone)]
pub struct ZitadelLoginGuard {
    sessions: ZitadelSessions,
    login: ZitadelLogin,
    dialect: Arc<dyn ZitadelDialect>,
}

impl ZitadelLoginGuard {
    /// The sessions, the login, and the dialect that reads the caller of a session.
    pub fn new(
        sessions: ZitadelSessions,
        login: ZitadelLogin,
        dialect: Arc<dyn ZitadelDialect>,
    ) -> Self {
        Self {
            sessions,
            login,
            dialect,
        }
    }

    /// Sends a page load to the login page, and back to the same page afterwards.
    async fn send_to_login(
        &self,
        parts: &http::request::Parts,
        assurance: Option<ZitadelAssurance>,
    ) -> ZitadelGuardResult {
        let mut options = ZitadelLoginStartOptions::new();
        if let Some(path) = parts.uri.path_and_query() {
            options = options.return_to(path.as_str());
        }
        if let Some(assurance) = assurance {
            options = options.assurance(assurance);
        }
        match self.login.start_for(parts, options).await {
            Ok(redirect) => ZitadelGuardResult::Redirect(redirect),
            Err(error) => ZitadelGuardResult::refuse(error),
        }
    }

    /// Only a page load can go to the login page and come back.
    fn navigation(parts: &http::request::Parts) -> bool {
        matches!(parts.method, http::Method::GET | http::Method::HEAD)
    }
}

/// The session that the middleware loaded, or else loads and renews it.
async fn session_of(
    sessions: &ZitadelSessions,
    parts: &http::request::Parts,
) -> Result<Option<(ZitadelUserSession, Vec<HeaderValue>)>> {
    if let Some(session) = parts.extensions.get::<ZitadelUserSession>() {
        return Ok(Some((session.clone(), Vec::new())));
    }
    match sessions.open(parts).await {
        // The session has ended, so the request goes on as one without a session.
        Err(ZitadelAuthError::RenewalRefused) => Ok(None),
        found => Ok(found?.map(|r| (r.session, r.cookies))),
    }
}

#[async_trait]
impl ZitadelGuard for ZitadelLoginGuard {
    fn telemetry_name(&self) -> Option<&'static str> {
        Some("login")
    }

    async fn decide(&self, request: ZitadelGuardRequest) -> ZitadelGuardResult {
        match session_of(&self.sessions, &request.parts).await {
            Ok(Some((session, cookies))) => match session.principal(self.dialect.as_ref()) {
                Ok(principal) => ZitadelGuardResult::Proceed(ZitadelProceed {
                    principal: Some(principal),
                    session: Some(session),
                    cookies,
                    headers: HeaderMap::new(),
                }),
                Err(error) => ZitadelGuardResult::refuse(error),
            },
            Ok(None) if Self::navigation(&request.parts) => {
                self.send_to_login(&request.parts, None).await
            }
            Ok(None) => ZitadelGuardResult::refuse(ZitadelAuthError::login_required(None)),
            Err(error) => ZitadelGuardResult::refuse(error),
        }
    }
}

/// The caller of the request: from a token, or from the claims of the session.
fn caller(parts: &http::request::Parts, dialect: &dyn ZitadelDialect) -> Result<ZitadelPrincipal> {
    if let Some(principal) = parts.extensions.get::<ZitadelPrincipal>() {
        return Ok(principal.clone());
    }
    parts
        .extensions
        .get::<ZitadelUserSession>()
        .ok_or_else(|| ZitadelAuthError::login_required(None))?
        .principal(dialect)
}

/// A refusal that still carries cookies, such as those of a renewed session.
fn refused(mut refuse: ZitadelRefuse, cookies: Vec<HeaderValue>) -> ZitadelGuardResult {
    for cookie in cookies {
        refuse.headers.append(http::header::SET_COOKIE, cookie);
    }
    ZitadelGuardResult::Refuse(refuse)
}

/// The caller that an outer guard passed, or else the decision of the guard inside.
async fn current(
    inner: Option<&ZitadelLoginGuard>,
    request: &ZitadelGuardRequest,
    dialect: &dyn ZitadelDialect,
) -> ZitadelGuardResult {
    let extensions = &request.parts.extensions;
    let found = extensions.get::<ZitadelPrincipal>().is_some()
        || extensions.get::<ZitadelUserSession>().is_some();
    if let Some(inner) = inner.filter(|_| !found) {
        let again = ZitadelGuardRequest {
            parts: request.parts.clone(),
            body: request.body.clone(),
        };
        return inner.decide(again).await;
    }
    match caller(&request.parts, dialect) {
        Ok(principal) => ZitadelGuardResult::Proceed(ZitadelProceed {
            principal: Some(principal),
            session: extensions.get::<ZitadelUserSession>().cloned(),
            ..ZitadelProceed::default()
        }),
        Err(error) => ZitadelGuardResult::refuse(error),
    }
}

/// Asks a question about the caller. It runs after a guard that finds the caller.
pub struct ZitadelPermissionGuard {
    inner: Option<ZitadelLoginGuard>,
    subject: ZitadelSubject,
    deciders: Deciders,
    dialect: Arc<dyn ZitadelDialect>,
}

impl ZitadelPermissionGuard {
    pub(crate) fn new(
        subject: ZitadelSubject,
        deciders: Deciders,
        dialect: Arc<dyn ZitadelDialect>,
    ) -> Result<Self> {
        if matches!(subject, ZitadelSubject::Action(_))
            && !deciders
                .actions
                .as_ref()
                .is_some_and(|d| d.answers_actions())
        {
            return Err(ZitadelAuthError::config_invalid("decider"));
        }
        Ok(Self {
            inner: None,
            subject,
            deciders,
            dialect,
        })
    }

    /// Finds the caller with this guard when no guard before did it.
    #[must_use]
    pub fn after(mut self, inner: ZitadelLoginGuard) -> Self {
        self.inner = Some(inner);
        self
    }

    async fn check(
        &self,
        principal: &ZitadelPrincipal,
    ) -> std::result::Result<(), Box<ZitadelRefuse>> {
        let question = ZitadelQuestion::new(principal.clone(), self.subject.clone());
        let scopes = match &self.subject {
            ZitadelSubject::Scope(scope) => vec![scope.to_string()],
            _ => Vec::new(),
        };
        let denied = ZitadelRefuse::from(ZitadelAuthError::permission_missing(scopes));
        match self.deciders.ask(question).await {
            Ok(answer) if answer.allowed => Ok(()),
            Ok(_) => Err(Box::new(denied)),
            // A decider that cannot answer means no. An outage is not a denial.
            Err(error) if error.status() == StatusCode::SERVICE_UNAVAILABLE => {
                Err(Box::new(error.into()))
            }
            Err(error) => Err(Box::new(ZitadelRefuse {
                cause: Some(Arc::new(error)),
                ..denied
            })),
        }
    }
}

#[async_trait]
impl ZitadelGuard for ZitadelPermissionGuard {
    fn telemetry_name(&self) -> Option<&'static str> {
        Some("role")
    }

    async fn decide(&self, request: ZitadelGuardRequest) -> ZitadelGuardResult {
        let dialect = self.dialect.as_ref();
        let proceed = match current(self.inner.as_ref(), &request, dialect).await {
            ZitadelGuardResult::Proceed(proceed) => proceed,
            other => return other,
        };
        let Some(principal) = proceed.principal.as_ref() else {
            return ZitadelGuardResult::refuse(ZitadelAuthError::login_required(None));
        };
        match self.check(principal).await {
            Ok(()) => ZitadelGuardResult::Proceed(proceed),
            Err(refuse) => refused(*refuse, proceed.cookies),
        }
    }
}

/// Requires a strong or new enough login (RFC 9470).
pub struct ZitadelAssuranceGuard {
    inner: Option<ZitadelLoginGuard>,
    assurance: ZitadelAssurance,
    mfa_values: Vec<String>,
    clock: Arc<dyn ZitadelClock>,
    dialect: Arc<dyn ZitadelDialect>,
}

impl ZitadelAssuranceGuard {
    pub(crate) fn new(
        assurance: ZitadelAssurance,
        mfa_values: Vec<String>,
        clock: Arc<dyn ZitadelClock>,
        dialect: Arc<dyn ZitadelDialect>,
    ) -> Self {
        Self {
            inner: None,
            assurance,
            mfa_values,
            clock,
            dialect,
        }
    }
}

#[async_trait]
impl ZitadelGuard for ZitadelAssuranceGuard {
    fn telemetry_name(&self) -> Option<&'static str> {
        Some("step_up")
    }

    async fn decide(&self, request: ZitadelGuardRequest) -> ZitadelGuardResult {
        let dialect = self.dialect.as_ref();
        let proceed = match current(self.inner.as_ref(), &request, dialect).await {
            ZitadelGuardResult::Proceed(proceed) => proceed,
            other => return other,
        };
        let Some(principal) = proceed.principal.as_ref() else {
            return ZitadelGuardResult::refuse(ZitadelAuthError::login_required(None));
        };
        let now = crate::port::unix_seconds(self.clock.now());
        let Err(error) = self
            .assurance
            .check(&principal.claims, &self.mfa_values, now)
        else {
            return ZitadelGuardResult::Proceed(proceed);
        };
        // A page load of a session can log in again. A token gets the challenge of RFC 9470.
        match &self.inner {
            Some(login)
                if proceed.session.is_some() && ZitadelLoginGuard::navigation(&request.parts) =>
            {
                let result = login
                    .send_to_login(&request.parts, Some(self.assurance.clone()))
                    .await;
                match result {
                    ZitadelGuardResult::Redirect(mut redirect) => {
                        redirect.cookies.extend(proceed.cookies);
                        ZitadelGuardResult::Redirect(redirect)
                    }
                    ZitadelGuardResult::Refuse(refuse) => refused(refuse, proceed.cookies),
                    other @ ZitadelGuardResult::Proceed(_) => other,
                }
            }
            _ => refused(error.into(), proceed.cookies),
        }
    }
}

impl ZitadelAssuranceGuard {
    /// Finds the caller with this guard when no guard before did it, and sends a page load of
    /// a session to a stronger login.
    #[must_use]
    pub fn after(mut self, inner: ZitadelLoginGuard) -> Self {
        self.inner = Some(inner);
        self
    }
}

/// Which actors can act for a user.
type AllowActor = Arc<dyn Fn(&ZitadelUserId) -> bool + Send + Sync>;

/// Refuses or allows a caller that acts for another person, such as a support employee. A
/// caller without an actor passes.
pub struct ZitadelActorGuard {
    inner: Option<ZitadelLoginGuard>,
    allow: AllowActor,
    dialect: Arc<dyn ZitadelDialect>,
}

impl ZitadelActorGuard {
    /// `allow` says which actors can act for a user.
    pub fn new(
        allow: impl Fn(&ZitadelUserId) -> bool + Send + Sync + 'static,
        dialect: Arc<dyn ZitadelDialect>,
    ) -> Self {
        Self {
            inner: None,
            allow: Arc::new(allow),
            dialect,
        }
    }

    /// Finds the caller with this guard when no guard before did it.
    #[must_use]
    pub fn after(mut self, inner: ZitadelLoginGuard) -> Self {
        self.inner = Some(inner);
        self
    }
}

#[async_trait]
impl ZitadelGuard for ZitadelActorGuard {
    fn telemetry_name(&self) -> Option<&'static str> {
        Some("actor")
    }

    async fn decide(&self, request: ZitadelGuardRequest) -> ZitadelGuardResult {
        let dialect = self.dialect.as_ref();
        let proceed = match current(self.inner.as_ref(), &request, dialect).await {
            ZitadelGuardResult::Proceed(proceed) => proceed,
            other => return other,
        };
        let actor = proceed.principal.as_ref().and_then(|p| p.actor.as_ref());
        if actor.is_none_or(|actor| (self.allow)(actor)) {
            return ZitadelGuardResult::Proceed(proceed);
        }
        let error = ZitadelAuthError::permission_missing(Vec::new());
        refused(error.into(), proceed.cookies)
    }
}

/// Answers 401 or 403 instead of sending a browser to the login page. It passes a session, and
/// an access token when [`tokens`](Self::tokens) says which.
pub struct ZitadelRejectGuard {
    callers: Vec<ZitadelPrincipalKind>,
    tokens: Option<(Arc<dyn ZitadelTokenVerifier>, ZitadelExpectation)>,
    sessions: Option<ZitadelSessions>,
    dialect: Arc<dyn ZitadelDialect>,
}

impl ZitadelRejectGuard {
    /// Passes users with a session. The dialect reads the caller of a session.
    pub fn new(dialect: Arc<dyn ZitadelDialect>) -> Self {
        Self {
            callers: vec![ZitadelPrincipalKind::User],
            tokens: None,
            sessions: None,
            dialect,
        }
    }

    /// Opens the session when no middleware did it.
    #[must_use]
    pub fn sessions(mut self, sessions: ZitadelSessions) -> Self {
        self.sessions = Some(sessions);
        self
    }

    /// Also passes access tokens of this issuer and these audiences.
    #[must_use]
    pub fn tokens(
        mut self,
        verifier: Arc<dyn ZitadelTokenVerifier>,
        expectation: ZitadelExpectation,
    ) -> Self {
        self.tokens = Some((verifier, expectation));
        self
    }

    /// The kinds of callers that pass. The default is users only.
    ///
    /// # Errors
    /// `config_invalid` for no kind, and for services without [`tokens`](Self::tokens).
    pub fn callers(
        mut self,
        callers: impl IntoIterator<Item = ZitadelPrincipalKind>,
    ) -> Result<Self> {
        self.callers = callers.into_iter().collect();
        if self.callers.is_empty() {
            return Err(ZitadelAuthError::config_invalid("callers"));
        }
        if self.tokens.is_none() && self.callers.contains(&ZitadelPrincipalKind::Service) {
            return Err(ZitadelAuthError::config_invalid("expectation"));
        }
        Ok(self)
    }

    /// A refusal for a token, with the `error` of RFC 6750.
    fn unauthorized(error: ZitadelAuthError, name: &str) -> ZitadelGuardResult {
        let mut refuse = ZitadelRefuse::from(error);
        refuse.status = StatusCode::UNAUTHORIZED;
        if name == "invalid_request" {
            refuse.status = StatusCode::BAD_REQUEST;
        }
        if let Ok(value) = HeaderValue::from_str(&format!("Bearer error=\"{name}\"")) {
            refuse.headers.insert(http::header::WWW_AUTHENTICATE, value);
        }
        ZitadelGuardResult::Refuse(refuse)
    }

    /// Passes only the accepted kinds of callers.
    fn pass(&self, proceed: ZitadelProceed) -> ZitadelGuardResult {
        match &proceed.principal {
            Some(principal) if self.callers.contains(&principal.kind) => {
                ZitadelGuardResult::Proceed(proceed)
            }
            _ => refused(
                ZitadelAuthError::permission_missing(Vec::new()).into(),
                proceed.cookies,
            ),
        }
    }
}

#[async_trait]
impl ZitadelGuard for ZitadelRejectGuard {
    fn telemetry_name(&self) -> Option<&'static str> {
        Some("reject")
    }

    async fn decide(&self, request: ZitadelGuardRequest) -> ZitadelGuardResult {
        if let Some((verifier, expectation)) = &self.tokens {
            match crate::resource::bearer_token(&request.parts) {
                Err(error) => return Self::unauthorized(error, "invalid_request"),
                Ok(Some(token)) => {
                    return match verifier.verify(&token, expectation).await {
                        Ok(principal) => self.pass(ZitadelProceed {
                            principal: Some(principal),
                            ..ZitadelProceed::default()
                        }),
                        Err(error) if error.status() == StatusCode::SERVICE_UNAVAILABLE => {
                            ZitadelGuardResult::refuse(error)
                        }
                        Err(error) => Self::unauthorized(error, "invalid_token"),
                    };
                }
                Ok(None) => {}
            }
        }
        let found = match &self.sessions {
            Some(sessions) => session_of(sessions, &request.parts).await,
            None => Ok(request
                .parts
                .extensions
                .get::<ZitadelUserSession>()
                .map(|session| (session.clone(), Vec::new()))),
        };
        match found {
            Ok(Some((session, cookies))) => match session.principal(self.dialect.as_ref()) {
                Ok(principal) => self.pass(ZitadelProceed {
                    principal: Some(principal),
                    session: Some(session),
                    cookies,
                    headers: HeaderMap::new(),
                }),
                Err(error) => ZitadelGuardResult::refuse(error),
            },
            Ok(None) => {
                let mut refuse = ZitadelRefuse::from(ZitadelAuthError::login_required(None));
                refuse.headers.insert(
                    http::header::WWW_AUTHENTICATE,
                    HeaderValue::from_static("Bearer"),
                );
                ZitadelGuardResult::Refuse(refuse)
            }
            Err(error) => ZitadelGuardResult::refuse(error),
        }
    }
}

/// The `tower` layer of a guard.
pub struct ZitadelGuardLayer<G: ?Sized> {
    guard: Arc<G>,
}

impl<G: ?Sized> Clone for ZitadelGuardLayer<G> {
    fn clone(&self) -> Self {
        Self {
            guard: Arc::clone(&self.guard),
        }
    }
}

impl<G: ZitadelGuard + ?Sized, S> tower_layer::Layer<S> for ZitadelGuardLayer<G> {
    type Service = ZitadelGuardService<G, S>;

    fn layer(&self, inner: S) -> Self::Service {
        ZitadelGuardService {
            guard: Arc::clone(&self.guard),
            inner,
        }
    }
}

/// A service behind a guard.
pub struct ZitadelGuardService<G: ?Sized, S> {
    guard: Arc<G>,
    inner: S,
}

impl<G: ?Sized, S: Clone> Clone for ZitadelGuardService<G, S> {
    fn clone(&self) -> Self {
        Self {
            guard: Arc::clone(&self.guard),
            inner: self.inner.clone(),
        }
    }
}

/// The decision of a guard, with its span.
async fn observed<G: ZitadelGuard + ?Sized>(
    guard: &G,
    request: ZitadelGuardRequest,
) -> ZitadelGuardResult {
    let Some(name) = guard.telemetry_name() else {
        return guard.decide(request).await;
    };
    let mut operation = Operation::new(
        telemetry::SPAN_GUARD_DECIDE,
        telemetry::span!(
            telemetry::SPAN_GUARD_DECIDE,
            zitadel.guard.name,
            zitadel.guard.result
        ),
    );
    operation.set(telemetry::ATTRIBUTE_GUARD_NAME, name);
    let decision = operation.run(guard.decide(request)).await;
    let result = match &decision {
        ZitadelGuardResult::Proceed(_) => "proceed",
        ZitadelGuardResult::Redirect(_) => "redirect",
        ZitadelGuardResult::Refuse(_) => "refuse",
    };
    operation.set(telemetry::ATTRIBUTE_GUARD_RESULT, result);
    operation.end(&Ok::<(), ZitadelAuthError>(()));
    decision
}

impl<G, S, B, R> tower_service::Service<http::Request<B>> for ZitadelGuardService<G, S>
where
    G: ZitadelGuard + ?Sized + 'static,
    S: tower_service::Service<http::Request<ZitadelBody>, Response = http::Response<R>>,
    S: Clone + Send + 'static,
    S::Error: Into<Infallible>,
    S::Future: Send,
    B: http_body::Body<Data = Bytes> + Send + 'static,
    B::Error: Into<BoxError>,
    R: http_body::Body<Data = Bytes> + Send + 'static,
    R::Error: Into<BoxError>,
{
    type Response = http::Response<ZitadelBody>;
    type Error = Infallible;
    type Future =
        Pin<Box<dyn Future<Output = std::result::Result<Self::Response, Infallible>> + Send>>;

    fn poll_ready(&mut self, cx: &mut Context<'_>) -> Poll<std::result::Result<(), Infallible>> {
        self.inner.poll_ready(cx).map_err(Into::into)
    }

    fn call(&mut self, request: http::Request<B>) -> Self::Future {
        let guard = Arc::clone(&self.guard);
        // The service that was polled ready takes this call.
        let clone = self.inner.clone();
        let mut inner = std::mem::replace(&mut self.inner, clone);
        Box::pin(async move {
            let (parts, body) = request.into_parts();
            let limit = guard.body_limit();
            let (body, buffered) = if limit == 0 {
                (ZitadelBody::new(body), None)
            } else {
                #[allow(clippy::single_match_else)]
                match read_limited(body, limit).await {
                    Ok(bytes) => (ZitadelBody::from(bytes.clone()), Some(bytes)),
                    Err(_) => {
                        let mut response = http::Response::new(ZitadelBody::empty());
                        *response.status_mut() = StatusCode::PAYLOAD_TOO_LARGE;
                        return Ok(response);
                    }
                }
            };
            let mut seen = ZitadelGuardRequest {
                parts,
                body: buffered,
            };
            let copy = seen.copy();
            let decision = observed(guard.as_ref(), copy).await;
            match decision {
                ZitadelGuardResult::Proceed(proceed) => {
                    let extensions = &mut seen.parts.extensions;
                    if let Some(principal) = proceed.principal {
                        extensions.insert(principal);
                    }
                    if let Some(session) = proceed.session {
                        extensions.insert(session);
                    }
                    let request = http::Request::from_parts(seen.parts, body);
                    let mut response = inner.call(request).await.map_err(Into::into)?;
                    response.headers_mut().extend(proceed.headers);
                    for cookie in proceed.cookies {
                        response
                            .headers_mut()
                            .append(http::header::SET_COOKIE, cookie);
                    }
                    Ok(response.map(ZitadelBody::new))
                }
                ZitadelGuardResult::Redirect(redirect) => Ok(redirect.found()),
                ZitadelGuardResult::Refuse(refuse) => Ok(refuse.into_response()),
            }
        })
    }
}

impl Default for ZitadelBody {
    fn default() -> Self {
        Self::empty()
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::dialect::ZitadelV5Dialect;
    use serde_json::json;
    use tower_layer::Layer;
    use tower_service::Service;

    fn request(actor: Option<&str>) -> ZitadelGuardRequest {
        let mut claims = json!({"sub": "u"});
        if let Some(actor) = actor {
            claims["act"] = json!({"sub": actor});
        }
        let principal = ZitadelV5Dialect
            .principal(&serde_json::from_value(claims).unwrap())
            .unwrap();
        let mut parts = http::Request::new(()).into_parts().0;
        parts.extensions.insert(principal);
        ZitadelGuardRequest::new(parts)
    }

    fn reject() -> ZitadelRejectGuard {
        ZitadelRejectGuard::new(Arc::new(ZitadelV5Dialect))
    }

    fn proceeds(result: &ZitadelGuardResult) -> bool {
        matches!(result, ZitadelGuardResult::Proceed(_))
    }

    #[tokio::test]
    async fn a_reject_guard_answers_tokens_by_their_kind() {
        let guard = reject().tokens(
            Arc::new(Fixed),
            ZitadelExpectation::new(
                "https://issuer.test".parse().unwrap(),
                vec![crate::identifier::ZitadelAudience::new("api")],
            )
            .unwrap(),
        );
        for (value, status) in [
            ("Bearer user", None),
            ("Bearer bad", Some(401)),
            ("Basic x", Some(400)),
        ] {
            let mut given = request(None);
            given.parts.extensions.clear();
            given
                .parts
                .headers
                .insert(http::header::AUTHORIZATION, value.parse().unwrap());

            let result = guard.decide(given).await;

            match (status, result) {
                (None, ZitadelGuardResult::Proceed(_)) => {}
                (Some(status), ZitadelGuardResult::Refuse(r)) => assert_eq!(r.status, status),
                (_, result) => panic!("{value}: {result:?}"),
            }
        }
    }

    struct Fixed;

    #[async_trait]
    impl ZitadelTokenVerifier for Fixed {
        async fn verify(
            &self,
            token: &crate::credential::ZitadelAccessToken,
            _: &ZitadelExpectation,
        ) -> Result<ZitadelPrincipal> {
            if token.reveal() != "user" {
                return Err(ZitadelAuthError::token_invalid("unknown"));
            }
            let claims =
                serde_json::from_value(serde_json::json!({"sub": "u", "sid": "s"})).unwrap();
            ZitadelV5Dialect.principal(&claims)
        }
    }

    #[test]
    fn services_need_a_token_expectation() {
        assert!(reject().callers([ZitadelPrincipalKind::Service]).is_err());
        assert!(reject().callers([]).is_err());
    }

    #[tokio::test]
    async fn actors_and_all_guards() {
        let guard = ZitadelActorGuard::new(
            |actor: &ZitadelUserId| actor.as_str() == "support",
            Arc::new(ZitadelV5Dialect),
        );
        assert!(proceeds(&guard.decide(request(None)).await));
        assert!(proceeds(&guard.decide(request(Some("support"))).await));
        assert!(!proceeds(&guard.decide(request(Some("other"))).await));
        let all = ZitadelAllGuards::new([guard.into_shared(), reject().into_shared()]).unwrap();
        assert!(!proceeds(&all.decide(request(None)).await));
        assert!(ZitadelAllGuards::new([]).is_err());
    }

    #[derive(Clone)]
    struct Ok200;

    impl Service<http::Request<ZitadelBody>> for Ok200 {
        type Response = http::Response<ZitadelBody>;
        type Error = Infallible;
        type Future = std::future::Ready<std::result::Result<Self::Response, Infallible>>;
        fn poll_ready(&mut self, _: &mut Context<'_>) -> Poll<std::result::Result<(), Infallible>> {
            Poll::Ready(Ok(()))
        }
        fn call(&mut self, _: http::Request<ZitadelBody>) -> Self::Future {
            std::future::ready(Ok(http::Response::new(ZitadelBody::empty())))
        }
    }

    #[tokio::test]
    async fn the_layer_writes_refusals() {
        let mut service = reject().into_layer().layer(Ok200);
        let response = service
            .call(http::Request::new(ZitadelBody::empty()))
            .await
            .unwrap();
        assert_eq!(response.status(), 401);
        assert_eq!(response.headers()["www-authenticate"], "Bearer");
    }
}

#[cfg(test)]
#[cfg(feature = "tokio")]
mod session_tests {
    use std::time::Duration;

    use async_trait::async_trait;
    use http::Method;

    use super::*;
    use crate::middleware::tests::App;
    use crate::permission::{ZitadelAction, ZitadelAnswer, ZitadelDecider};

    fn request(app: &App, method: Method) -> ZitadelGuardRequest {
        let cookies: Vec<_> = app.jar.iter().map(|(k, v)| format!("{k}={v}")).collect();
        let (parts, ()) = http::Request::builder()
            .method(method)
            .uri("https://app.test/orders")
            .header(http::header::COOKIE, cookies.join("; "))
            .body(())
            .unwrap()
            .into_parts();
        ZitadelGuardRequest::new(parts)
    }

    fn cookies(result: &ZitadelGuardResult) -> usize {
        match result {
            ZitadelGuardResult::Refuse(refuse) => refuse
                .headers
                .get_all(http::header::SET_COOKIE)
                .iter()
                .count(),
            ZitadelGuardResult::Redirect(redirect) => redirect.cookies.len(),
            ZitadelGuardResult::Proceed(proceed) => proceed.cookies.len(),
        }
    }

    /// A logged in browser whose access token is due for renewal.
    async fn due() -> App {
        let mut app = App::new(false);
        app.log_in().await;
        app.clock.advance(Duration::from_secs(3590));
        app
    }

    #[tokio::test]
    async fn a_refusal_for_a_role_keeps_the_renewed_cookie() {
        let app = due().await;
        let role = crate::identifier::ZitadelRole::new("admin");
        let guard = app.auth.guards().permission(role).unwrap();

        let result = guard.decide(request(&app, Method::GET)).await;

        assert!(matches!(&result, ZitadelGuardResult::Refuse(r) if r.status == 403));
        assert!(cookies(&result) > 0);
    }

    #[tokio::test]
    async fn a_refusal_for_a_weak_login_keeps_the_renewed_cookie() {
        let app = due().await;
        let assurance = ZitadelAssurance::new().mfa();
        let guard = app.auth.guards().step_up(assurance).unwrap();

        let result = guard.decide(request(&app, Method::POST)).await;

        assert!(matches!(&result, ZitadelGuardResult::Refuse(r) if r.status == 401));
        assert!(cookies(&result) > 0);
    }

    #[tokio::test]
    async fn a_page_load_with_a_weak_login_goes_to_a_stronger_one() {
        let app = due().await;
        let assurance = ZitadelAssurance::new().mfa();
        let guard = app.auth.guards().step_up(assurance).unwrap();

        let result = guard.decide(request(&app, Method::GET)).await;

        assert!(matches!(result, ZitadelGuardResult::Redirect(_)));
    }

    #[tokio::test]
    async fn only_a_page_load_without_a_session_goes_to_the_login() {
        let app = App::new(false);
        let guard = app.auth.guards().login().unwrap();

        for method in [Method::GET, Method::HEAD] {
            let result = guard.decide(request(&app, method)).await;
            assert!(matches!(result, ZitadelGuardResult::Redirect(_)));
        }
        let result = guard.decide(request(&app, Method::POST)).await;
        assert!(matches!(&result, ZitadelGuardResult::Refuse(r) if r.status == 401));
    }

    struct Down(bool);

    #[async_trait]
    impl ZitadelDecider for Down {
        async fn decide(&self, _: &[ZitadelQuestion]) -> Result<Vec<ZitadelAnswer>> {
            Err(if self.0 {
                ZitadelAuthError::unavailable()
            } else {
                ZitadelAuthError::config_invalid("decider")
            })
        }
    }

    #[tokio::test]
    async fn a_decider_that_is_down_is_not_a_denial() {
        for (down, status) in [(true, 503), (false, 403)] {
            let mut app = App::new(false);
            app.log_in().await;
            let deciders = Deciders {
                actions: Some(Arc::new(Down(down))),
            };
            let guard = ZitadelPermissionGuard::new(
                ZitadelAction::new("edit").into(),
                deciders,
                Arc::new(crate::dialect::ZitadelV4Dialect),
            )
            .unwrap()
            .after(ZitadelLoginGuard::new(
                app.auth.sessions().unwrap().clone(),
                app.auth.login().clone(),
                Arc::new(crate::dialect::ZitadelV4Dialect),
            ));

            let result = guard.decide(request(&app, Method::GET)).await;

            assert!(
                matches!(&result, ZitadelGuardResult::Refuse(r) if r.status == status),
                "{down}: {result:?}"
            );
        }
    }
}
