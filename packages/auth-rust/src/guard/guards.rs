use super::guard::{
    ZitadelGuard, ZitadelGuardRequest, ZitadelGuardResult, ZitadelProceed, ZitadelRefuse, refused,
};
use crate::authorize::ZitadelAssurance;
use crate::config::{ZitadelSignInOptions, parse_local_path};
use crate::credential::ZitadelAccessToken;
use crate::dialect::{
    ZitadelDialect, ZitadelExpectation, ZitadelPrincipal, ZitadelPrincipalKind,
    ZitadelTokenVerifier,
};
use crate::failure::ZitadelChallenge;
use crate::failure::{Result, ZitadelAuthError};
use crate::identifier::ZitadelResourceUrl;
use crate::identifier::{ZitadelTeamId, ZitadelUserId};
use crate::login::{
    ZitadelLogin, ZitadelLoginStartOptions, ZitadelRedirect, login_page_url, pending_sign_in,
};
use crate::permission::{Deciders, ZitadelObjectRef, ZitadelQuestion, ZitadelSubject};
use crate::port::ZitadelClock;
use crate::proof::ZitadelProofChecker;
use crate::proof::dpop::{self, Scheme, Unreadable};
use crate::session::{Checked, Entry, ZitadelSessions, ZitadelUserSession};
use async_trait::async_trait;
use http::{HeaderMap, HeaderValue, StatusCode};
use std::future::Future;
use std::sync::Arc;

/// Every guard must let the request proceed, and all of them for one caller. They run in order,
/// and a guard that finds another caller than an earlier one refuses with 403.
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

/// The identity of the auth instance of a guard: its dialect is made once for each instance.
#[doc(hidden)]
pub fn owner_of(dialect: &dyn ZitadelDialect) -> usize {
    std::ptr::from_ref(dialect).cast::<()>() as usize
}

/// The caller that an earlier guard of [`ZitadelAllGuards`] has found, and the instance of
/// that guard. Only that guard sets it: a principal that a middleware put into the request never
/// replaces a guard.
#[derive(Clone)]
struct CheckedCaller {
    owner: Option<usize>,
    principal: ZitadelPrincipal,
    session: Option<ZitadelUserSession>,
}

#[async_trait]
impl ZitadelGuard for ZitadelAllGuards {
    fn owner(&self) -> Option<usize> {
        self.guards.iter().find_map(ZitadelGuard::owner)
    }

    async fn decide(&self, mut request: ZitadelGuardRequest) -> ZitadelGuardResult {
        let mut proceed = ZitadelProceed::default();
        // The instance of the guard that found the caller of `proceed`.
        let mut found_by = None;
        for guard in &self.guards {
            match guard.decide(request.copy()).await {
                ZitadelGuardResult::Proceed(next) => {
                    if let Some(first) = &proceed.principal
                        && let Some(refuse) = next.another_caller(first)
                    {
                        return refused(refuse, proceed.cookies);
                    }
                    // A caller from a token is no session, so it removes an earlier cookie session.
                    if next.principal.is_some()
                        && next.session.is_none()
                        && proceed.session.is_some()
                    {
                        proceed.session = None;
                        request.parts.extensions.remove::<ZitadelUserSession>();
                    }
                    if proceed.principal.is_none() && next.principal.is_some() {
                        proceed.principal = next.principal;
                        proceed.session = next.session;
                        found_by = guard.owner();
                    }
                    proceed.cookies.extend(next.cookies);
                    crate::proof::dpop::append(&mut proceed.headers, next.headers);
                    if let Some(principal) = proceed.principal.clone() {
                        request.parts.extensions.insert(CheckedCaller {
                            owner: found_by,
                            principal,
                            session: proceed.session.clone(),
                        });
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

/// Lets only requests with a session proceed. A page load of a browser without one is sent to the
/// login page. Any other request without one is refused with 401 and a `WWW-Authenticate` header.
#[derive(Clone)]
pub struct ZitadelLoginGuard {
    sessions: ZitadelSessions,
    login: ZitadelLogin,
    dialect: Arc<dyn ZitadelDialect>,
    sign_in: Option<ZitadelSignInOptions>,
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
            sign_in: None,
        }
    }

    /// What the login page of the hosted login is asked to show, for this guard.
    ///
    /// # Errors
    /// `config_invalid` without the hosted login, which alone reads these options.
    pub fn sign_in(mut self, sign_in: ZitadelSignInOptions) -> Result<Self> {
        if !matches!(self.sessions.entry(), Entry::Page { .. }) {
            return Err(ZitadelAuthError::config_invalid("signIn"));
        }
        self.sign_in = Some(sign_in);
        Ok(self)
    }

    /// Sends a page load to the page of the application with the web components.
    fn send_to_page(
        &self,
        parts: &http::request::Parts,
        path: &str,
        configured: &ZitadelSignInOptions,
    ) -> ZitadelGuardResult {
        let sign_in = self.sign_in.as_ref().unwrap_or(configured);
        if let Err(error) = sign_in.validate() {
            return ZitadelGuardResult::refuse(error);
        }
        let page = login_page_url(path, &parts.uri, sign_in);
        let target = page.split('?').next().unwrap_or_default();
        if same_path(target, parts.uri.path()) {
            return ZitadelGuardResult::refuse(ZitadelAuthError::config_invalid("login_path"));
        }
        match ZitadelRedirect::new(&page, Vec::new()) {
            Ok(redirect) => ZitadelGuardResult::Redirect(redirect),
            Err(error) => ZitadelGuardResult::refuse(error),
        }
    }

    /// Sends a page load to the login page, and back to the same page afterwards.
    async fn send_to_login(
        &self,
        parts: &http::request::Parts,
        assurance: Option<ZitadelAssurance>,
    ) -> ZitadelGuardResult {
        if let Entry::Page { path, sign_in } = self.sessions.entry() {
            return self.send_to_page(parts, path, sign_in);
        }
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

/// Why the access token of a session cannot be used. A session with none has its own reason.
fn expired(session: &ZitadelUserSession) -> Option<ZitadelAuthError> {
    session.access_token().err()
}

/// The session that the middleware loaded, or else loads and renews it. Without a session, the
/// cookies are those that clear one which has ended.
async fn session_of(
    sessions: &ZitadelSessions,
    parts: &http::request::Parts,
) -> Result<(Option<ZitadelUserSession>, Vec<HeaderValue>)> {
    if crate::proof::dpop::carries_token(parts) {
        return Ok((None, Vec::new()));
    }
    let own = sessions.identity();
    if let Some(session) = parts.extensions.get::<ZitadelUserSession>()
        && (session.owner == 0 || session.owner == own)
    {
        return Ok((Some(session.clone()), Vec::new()));
    }
    if let Some(checked) = parts.extensions.get::<Checked>()
        && checked.owner == own
    {
        return match &checked.outcome {
            Some(error) => Err(error.clone()),
            None => Ok((None, Vec::new())),
        };
    }
    match sessions.fresh(parts).await {
        // The session has ended, so the request goes on as one without a session.
        Err(ZitadelAuthError::RenewalRefused) => Ok((None, Vec::new())),
        found => Ok(match found? {
            (Some(renewed), _) => (Some(renewed.session), renewed.cookies),
            (None, cleared) => (None, cleared),
        }),
    }
}

/// The result of a request without a session, which also clears an ended one.
fn clearing(result: ZitadelGuardResult, cleared: Vec<HeaderValue>) -> ZitadelGuardResult {
    match result {
        ZitadelGuardResult::Redirect(mut redirect) => {
            redirect.cookies.extend(cleared);
            ZitadelGuardResult::Redirect(redirect)
        }
        ZitadelGuardResult::Refuse(refuse) => refused(refuse, cleared),
        proceed @ ZitadelGuardResult::Proceed(_) => proceed,
    }
}

#[async_trait]
impl ZitadelGuard for ZitadelLoginGuard {
    fn owner(&self) -> Option<usize> {
        Some(owner_of(self.dialect.as_ref()))
    }

    fn telemetry_name(&self) -> Option<&'static str> {
        Some("login")
    }

    async fn decide(&self, request: ZitadelGuardRequest) -> ZitadelGuardResult {
        let page = browser_page(&request.parts);
        self.decide_for(request, page).await
    }
}

impl ZitadelLoginGuard {
    /// The decision of the login guard. `page` says whether a request without a session may go to
    /// the login page; otherwise it is refused with 401.
    async fn decide_for(&self, request: ZitadelGuardRequest, page: bool) -> ZitadelGuardResult {
        match session_of(&self.sessions, &request.parts).await {
            Ok((Some(session), cookies)) if expired(&session).is_some() => {
                match expired(&session) {
                    Some(
                        ZitadelAuthError::LoginRequired { .. } | ZitadelAuthError::RenewalRefused,
                    )
                    | None
                        if page =>
                    {
                        clearing(self.send_to_login(&request.parts, None).await, cookies)
                    }
                    error => refused(error.unwrap_or(ZitadelAuthError::TryAgain).into(), cookies),
                }
            }
            Ok((Some(session), cookies)) => match session.principal(self.dialect.as_ref()) {
                Ok(principal) => own_write(
                    &request.parts,
                    Some(&self.sessions),
                    ZitadelProceed {
                        principal: Some(principal),
                        session: Some(session),
                        cookies,
                        headers: HeaderMap::new(),
                    },
                ),
                Err(error) => ZitadelGuardResult::refuse(error),
            },
            Ok((None, cleared)) if page => {
                clearing(self.send_to_login(&request.parts, None).await, cleared)
            }
            Ok((None, cleared)) => clearing(
                ZitadelGuardResult::refuse(ZitadelAuthError::login_required(None)),
                cleared,
            ),
            Err(error) if self.sessions.is_hosted() => ZitadelGuardResult::refuse(error),
            Err(error) => ZitadelGuardResult::refuse(error),
        }
    }
}

/// Lets only requests without a session proceed, such as the page with the login web
/// component. A sign-in that is under way passes too.
pub struct ZitadelSignedOutGuard {
    sessions: ZitadelSessions,
    redirect_to: String,
}

impl ZitadelSignedOutGuard {
    /// `redirect_to` is the path where a signed-in user goes. An empty one means `/`.
    ///
    /// # Errors
    /// `config_invalid` for an address that is not a path of this application.
    pub fn new(sessions: ZitadelSessions, redirect_to: &str) -> Result<Self> {
        let redirect_to = if redirect_to.is_empty() {
            "/"
        } else {
            redirect_to
        };
        let redirect_to = parse_local_path(redirect_to)
            .map_err(|_| ZitadelAuthError::config_invalid("redirect_to"))?;
        Ok(Self {
            sessions,
            redirect_to,
        })
    }
}

#[async_trait]
impl ZitadelGuard for ZitadelSignedOutGuard {
    fn telemetry_name(&self) -> Option<&'static str> {
        Some("signed_out")
    }

    async fn decide(&self, request: ZitadelGuardRequest) -> ZitadelGuardResult {
        let pass = |cookies| {
            ZitadelGuardResult::Proceed(ZitadelProceed {
                cookies,
                ..ZitadelProceed::default()
            })
        };
        let parts = &request.parts;
        let cookies = match session_of(&self.sessions, parts).await {
            Ok((None, cleared)) => return pass(cleared),
            Ok((Some(session), cookies)) => match expired(&session) {
                None => cookies,
                Some(ZitadelAuthError::LoginRequired { .. } | ZitadelAuthError::RenewalRefused) => {
                    return pass(cookies);
                }
                Some(ZitadelAuthError::ServerUnavailable { .. }) if self.sessions.is_hosted() => {
                    return pass(cookies);
                }
                Some(error) => return refused(error.into(), cookies),
            },
            Err(ZitadelAuthError::ServerUnavailable { .. }) if self.sessions.is_hosted() => {
                return pass(Vec::new());
            }
            Err(error) => return ZitadelGuardResult::refuse(error),
        };
        if pending_sign_in(parts.uri.query().unwrap_or_default()) {
            return pass(cookies);
        }
        let target = self
            .redirect_to
            .split(['?', '#'])
            .next()
            .unwrap_or_default();
        if same_path(target, parts.uri.path()) {
            return ZitadelGuardResult::refuse(ZitadelAuthError::config_invalid("redirect_to"));
        }
        match ZitadelRedirect::new(&self.redirect_to, cookies) {
            Ok(redirect) => ZitadelGuardResult::Redirect(redirect),
            Err(error) => ZitadelGuardResult::refuse(error),
        }
    }
}

/// True for the same page, with or without a slash at the end.
fn same_path(one: &str, other: &str) -> bool {
    one.trim_end_matches('/') == other.trim_end_matches('/')
}

/// Refuses a write that a browser sends for another origin. A browser adds the cookie of a
/// session by itself, so the cookie alone does not show that the application asked. `GET`,
/// `HEAD` and `OPTIONS` pass, and so does a client that is no browser.
fn own_write(
    parts: &http::request::Parts,
    sessions: Option<&ZitadelSessions>,
    proceed: ZitadelProceed,
) -> ZitadelGuardResult {
    let safe = matches!(
        parts.method,
        http::Method::GET | http::Method::HEAD | http::Method::OPTIONS
    );
    let origin = sessions.and_then(|s| s.hosted().map(|hosted| hosted.origin(parts)));
    if safe || !crate::middleware::cross_site(parts, origin.as_ref()) {
        return ZitadelGuardResult::Proceed(proceed);
    }
    let error = ZitadelAuthError::permission_missing(Vec::new());
    refused(error.into(), proceed.cookies)
}

/// A page load of a browser: a `GET` or `HEAD` that accepts `text/html` and carries no
/// `Authorization` header. Only such a request is sent to the login page. Any other request
/// without a caller is refused with 401.
fn browser_page(parts: &http::request::Parts) -> bool {
    ZitadelLoginGuard::navigation(parts)
        && !parts.headers.contains_key(http::header::AUTHORIZATION)
        && accepts_html(&parts.headers)
}

/// True when one of the `Accept` headers names `text/html`, with or without parameters.
fn accepts_html(headers: &HeaderMap) -> bool {
    headers
        .get_all(http::header::ACCEPT)
        .iter()
        .filter_map(|value| value.to_str().ok())
        .flat_map(|value| value.split(','))
        .any(|range| {
            range
                .split(';')
                .next()
                .unwrap_or_default()
                .trim()
                .eq_ignore_ascii_case("text/html")
        })
}

/// The caller that an earlier guard of [`ZitadelAllGuards`] found, or else the decision of the
/// guard inside. Without a guard inside, the caller comes from the request. `page` says whether
/// the login guard inside may send the request to the login page.
async fn current(
    inner: Option<&ZitadelLoginGuard>,
    request: &ZitadelGuardRequest,
    dialect: &dyn ZitadelDialect,
    page: bool,
) -> ZitadelGuardResult {
    let extensions = &request.parts.extensions;
    let own = Some(owner_of(dialect));
    if let Some(checked) = extensions
        .get::<CheckedCaller>()
        .filter(|checked| checked.owner.is_none() || checked.owner == own)
    {
        return ZitadelGuardResult::Proceed(ZitadelProceed {
            principal: Some(checked.principal.clone()),
            session: checked.session.clone(),
            ..ZitadelProceed::default()
        });
    }
    if let Some(inner) = inner {
        return inner.decide_for(request.copy(), page).await;
    }
    let session = extensions.get::<ZitadelUserSession>();
    let principal = match (extensions.get::<ZitadelPrincipal>(), session) {
        (Some(principal), _) => Ok(principal.clone()),
        (None, Some(session)) => session.principal(dialect),
        (None, None) => Err(ZitadelAuthError::login_required(None)),
    };
    match principal {
        Ok(principal) => {
            let proceed = ZitadelProceed {
                principal: Some(principal),
                session: session.cloned(),
                ..ZitadelProceed::default()
            };
            match session {
                Some(session) => match expired(session) {
                    None => own_write(&request.parts, None, proceed),
                    Some(error) => ZitadelGuardResult::refuse(error),
                },
                None => ZitadelGuardResult::Proceed(proceed),
            }
        }
        Err(error) => ZitadelGuardResult::refuse(error),
    }
}

/// Asks a question about the caller. It runs after a guard that finds the caller. A page load of a
/// browser without a caller goes to the login page. Any other request without a caller gets 401 with
/// a `WWW-Authenticate` header, and a caller without the permission gets 403.
pub struct ZitadelPermissionGuard {
    inner: Option<ZitadelLoginGuard>,
    subject: ZitadelSubject,
    object: Option<ZitadelObjectRef>,
    team: Option<ZitadelTeamId>,
    deciders: Deciders,
    dialect: Arc<dyn ZitadelDialect>,
}

impl ZitadelPermissionGuard {
    pub(crate) fn new(
        subject: ZitadelSubject,
        deciders: Deciders,
        dialect: Arc<dyn ZitadelDialect>,
    ) -> Result<Self> {
        if matches!(&subject, ZitadelSubject::Role(role) if role.as_str().is_empty()) {
            return Err(ZitadelAuthError::config_invalid("role"));
        }
        if matches!(subject, ZitadelSubject::Action(_))
            && !deciders
                .actions
                .as_ref()
                .is_some_and(|d| d.answers_actions())
        {
            return Err(ZitadelAuthError::config_invalid("decider"));
        }
        if matches!(&subject, ZitadelSubject::Action(a) if a.as_str().is_empty()) {
            return Err(ZitadelAuthError::config_invalid("action"));
        }
        Ok(Self {
            inner: None,
            subject,
            object: None,
            team: None,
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

    /// Asks about a role in this team, not in the team of the caller. A question about an
    /// object goes to the decider of the application, which gets the team too.
    ///
    /// # Errors
    /// `config_invalid` for a scope without an [`object`](Self::object), which no team changes.
    /// Call `object` first.
    pub fn team(mut self, team: ZitadelTeamId) -> Result<Self> {
        let replaced = self
            .deciders
            .actions
            .as_ref()
            .is_some_and(|d| d.answers_scopes());
        if matches!(self.subject, ZitadelSubject::Scope(_)) && self.object.is_none() && !replaced {
            return Err(ZitadelAuthError::config_invalid("team"));
        }
        self.team = Some(team);
        Ok(self)
    }

    /// Asks about one object.
    ///
    /// # Errors
    /// `config_invalid` without a decider of the application.
    pub fn object(mut self, object: ZitadelObjectRef) -> Result<Self> {
        if self.deciders.actions.is_none() {
            return Err(ZitadelAuthError::config_invalid("decider"));
        }
        if object.kind.is_empty() || object.id.is_empty() {
            return Err(ZitadelAuthError::config_invalid("object"));
        }
        self.object = Some(object);
        Ok(self)
    }

    async fn check(
        &self,
        principal: &ZitadelPrincipal,
    ) -> std::result::Result<(), Box<ZitadelRefuse>> {
        let mut question = ZitadelQuestion::new(principal.clone(), self.subject.clone());
        question.object.clone_from(&self.object);
        question.team.clone_from(&self.team);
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
    fn owner(&self) -> Option<usize> {
        Some(owner_of(self.dialect.as_ref()))
    }

    fn telemetry_name(&self) -> Option<&'static str> {
        Some("role")
    }

    async fn decide(&self, request: ZitadelGuardRequest) -> ZitadelGuardResult {
        let dialect = self.dialect.as_ref();
        let proceed = match current(
            self.inner.as_ref(),
            &request,
            dialect,
            browser_page(&request.parts),
        )
        .await
        {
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
    fn owner(&self) -> Option<usize> {
        Some(owner_of(self.dialect.as_ref()))
    }

    fn telemetry_name(&self) -> Option<&'static str> {
        Some("step_up")
    }

    async fn decide(&self, request: ZitadelGuardRequest) -> ZitadelGuardResult {
        let dialect = self.dialect.as_ref();
        let page = browser_page(&request.parts);
        let proceed = match current(self.inner.as_ref(), &request, dialect, page).await {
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
            // The hosted login has no stronger login to send the browser to.
            Some(login)
                if proceed.session.is_some()
                    && !login.sessions.is_hosted()
                    && browser_page(&request.parts) =>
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
    /// Finds the caller with this guard when no guard before did it, and sends a browser page load
    /// of a session to a stronger login.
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
    fn owner(&self) -> Option<usize> {
        Some(owner_of(self.dialect.as_ref()))
    }

    fn telemetry_name(&self) -> Option<&'static str> {
        Some("actor")
    }

    async fn decide(&self, request: ZitadelGuardRequest) -> ZitadelGuardResult {
        let dialect = self.dialect.as_ref();
        let page = browser_page(&request.parts);
        let proceed = match current(self.inner.as_ref(), &request, dialect, page).await {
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
/// an access token when [`tokens`](Self::tokens) says which. With tokens, it takes a session
/// only when [`sessions`](Self::sessions) says which.
pub struct ZitadelRejectGuard {
    callers: Vec<ZitadelPrincipalKind>,
    tokens: Option<(Arc<dyn ZitadelTokenVerifier>, ZitadelExpectation)>,
    address: Option<ZitadelResourceUrl>,
    proofs: Vec<Arc<dyn ZitadelProofChecker>>,
    sessions: Option<ZitadelSessions>,
    dialect: Arc<dyn ZitadelDialect>,
}

impl ZitadelRejectGuard {
    /// Passes users with a session. The dialect reads the caller of a session.
    pub fn new(dialect: Arc<dyn ZitadelDialect>) -> Self {
        Self {
            callers: vec![ZitadelPrincipalKind::User],
            tokens: None,
            address: None,
            proofs: Vec::new(),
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

    /// Also passes access tokens of this issuer and these audiences. A token that is bound to a
    /// key (`cnf`) is refused without a checker of [`proofs`](Self::proofs) for that key.
    #[must_use]
    pub fn tokens(
        mut self,
        verifier: Arc<dyn ZitadelTokenVerifier>,
        expectation: ZitadelExpectation,
    ) -> Self {
        self.tokens = Some((verifier, expectation));
        self
    }

    /// Checks proofs, such as DPoP, on the access tokens. It needs the public address of the
    /// API, and [`tokens`](Self::tokens) first.
    ///
    /// # Errors
    /// `config_invalid` for no checker, and for a guard without `tokens`.
    pub fn proofs(
        mut self,
        address: ZitadelResourceUrl,
        checkers: impl IntoIterator<Item = Arc<dyn ZitadelProofChecker>>,
    ) -> Result<Self> {
        self.proofs.extend(checkers);
        if self.tokens.is_none() || self.proofs.is_empty() {
            return Err(ZitadelAuthError::config_invalid("proofs"));
        }
        self.address = Some(address);
        Ok(self)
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
    fn unauthorized(&self, error: ZitadelAuthError, scheme: Scheme, name: &str) -> ZitadelRefuse {
        let mut refuse = ZitadelRefuse::from(error);
        refuse.status = StatusCode::UNAUTHORIZED;
        if name == "invalid_request" {
            refuse.status = StatusCode::BAD_REQUEST;
        }
        let challenge = ZitadelChallenge::bearer().with("error", name);
        dpop::write(
            &mut refuse.headers,
            &dpop::challenges(challenge, Some(scheme), &self.proofs),
        );
        refuse
    }

    /// The decision about a request with a token.
    async fn token(
        &self,
        request: &ZitadelGuardRequest,
        verifier: &Arc<dyn ZitadelTokenVerifier>,
        expectation: &ZitadelExpectation,
        scheme: Scheme,
        token: &ZitadelAccessToken,
    ) -> ZitadelGuardResult {
        let principal = match verifier.verify(token, expectation).await {
            Ok(principal) => principal,
            Err(error) if error.status() == StatusCode::SERVICE_UNAVAILABLE => {
                return ZitadelGuardResult::refuse(error);
            }
            Err(error) => {
                return ZitadelGuardResult::Refuse(self.unauthorized(
                    error,
                    scheme,
                    "invalid_token",
                ));
            }
        };
        let (headers, refusal) = dpop::check(
            &request.parts,
            &request.body.clone().unwrap_or_default(),
            self.address.as_ref().map(ZitadelResourceUrl::as_str),
            scheme,
            &principal.claims,
            &self.proofs,
        )
        .await;
        let Some(refusal) = refusal else {
            return self.pass(ZitadelProceed {
                principal: Some(principal),
                headers,
                ..ZitadelProceed::default()
            });
        };
        if refusal.status != StatusCode::UNAUTHORIZED {
            return ZitadelGuardResult::refuse(refusal.error);
        }
        let mut refuse = self.unauthorized(refusal.error, scheme, &refusal.name);
        dpop::append(&mut refuse.headers, headers);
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
    fn owner(&self) -> Option<usize> {
        Some(owner_of(self.dialect.as_ref()))
    }

    fn telemetry_name(&self) -> Option<&'static str> {
        Some("reject")
    }

    // A DPoP proof does not need the body.
    fn body_limit(&self) -> usize {
        if self.proofs.iter().all(|p| p.dpop().is_some()) {
            0
        } else {
            1024 * 1024
        }
    }

    async fn decide(&self, request: ZitadelGuardRequest) -> ZitadelGuardResult {
        if let Some((verifier, expectation)) = &self.tokens {
            match dpop::token(&request.parts) {
                Err(Unreadable { scheme, error }) => {
                    let refuse = self.unauthorized(error, scheme, "invalid_request");
                    return ZitadelGuardResult::Refuse(refuse);
                }
                Ok(Some((scheme, token))) => {
                    return self
                        .token(&request, verifier, expectation, scheme, &token)
                        .await;
                }
                Ok(None) => {}
            }
        }
        let found = match &self.sessions {
            Some(sessions) => session_of(sessions, &request.parts).await,
            // A guard for tokens takes no session that a middleware put there.
            None if self.tokens.is_some() => Ok((None, Vec::new())),
            None => Ok((
                request
                    .parts
                    .extensions
                    .get::<ZitadelUserSession>()
                    .cloned(),
                Vec::new(),
            )),
        };
        // A session without a usable token is no caller. One that ended asks for a login.
        let found = match found {
            Ok((Some(session), cookies)) => match expired(&session) {
                None => Ok((Some(session), cookies)),
                Some(ZitadelAuthError::LoginRequired { .. } | ZitadelAuthError::RenewalRefused) => {
                    Ok((None, cookies))
                }
                Some(error) => Err(error),
            },
            other => other,
        };
        match found {
            Ok((Some(session), cookies)) => match session.principal(self.dialect.as_ref()) {
                Ok(principal) => match self.pass(ZitadelProceed {
                    principal: Some(principal),
                    session: Some(session),
                    cookies,
                    headers: HeaderMap::new(),
                }) {
                    ZitadelGuardResult::Proceed(proceed) => {
                        own_write(&request.parts, self.sessions.as_ref(), proceed)
                    }
                    refusal => refusal,
                },
                Err(error) => ZitadelGuardResult::refuse(error),
            },
            Ok((None, cleared)) => {
                let mut refuse = ZitadelRefuse::from(ZitadelAuthError::login_required(None));
                dpop::write(
                    &mut refuse.headers,
                    &dpop::challenges(ZitadelChallenge::bearer(), None, &self.proofs),
                );
                refused(refuse, cleared)
            }
            Err(error)
                if self
                    .sessions
                    .as_ref()
                    .is_some_and(ZitadelSessions::is_hosted) =>
            {
                ZitadelGuardResult::refuse(error)
            }
            Err(error) => ZitadelGuardResult::refuse(error),
        }
    }
}

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "guards_test.rs"]
mod tests;
