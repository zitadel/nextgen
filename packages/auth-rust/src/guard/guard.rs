use crate::dialect::ZitadelPrincipal;
use crate::failure::{ZitadelAuthError, ZitadelChallenge, ZitadelErrorCode, ZitadelProblem};
use crate::identifier::ZitadelUserId;
use crate::login::ZitadelRedirect;
use crate::port::{BoxError, ZitadelBody, read_limited};
use crate::session::ZitadelUserSession;
use crate::telemetry::{self, Operation};
use async_trait::async_trait;
use bytes::Bytes;
use http::{HeaderMap, HeaderValue, StatusCode};
use std::convert::Infallible;
use std::future::Future;
use std::pin::Pin;
use std::sync::Arc;
use std::task::{Context, Poll};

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

impl ZitadelProceed {
    /// The refusal of a chain that already approved another caller than this one. It carries
    /// the cookies of this decision.
    #[doc(hidden)]
    pub fn another_caller(&self, earlier: &ZitadelPrincipal) -> Option<ZitadelRefuse> {
        let same = match (&self.principal, &self.session) {
            (Some(principal), _) => earlier.same_caller(principal),
            (None, Some(session)) => earlier.id() == &session.user_id,
            (None, None) => true,
        };
        if same {
            return None;
        }
        Some(self.refused_caller())
    }

    /// The refusal of a chain whose session named no caller, when this one is of another user.
    #[doc(hidden)]
    pub fn another_user(&self, user: &ZitadelUserId) -> Option<ZitadelRefuse> {
        let found = self.principal.as_ref().map(ZitadelPrincipal::id);
        let found = found.or_else(|| self.session.as_ref().map(|s| &s.user_id));
        found
            .is_some_and(|found| found != user)
            .then(|| self.refused_caller())
    }

    fn refused_caller(&self) -> ZitadelRefuse {
        let error = ZitadelAuthError::permission_missing(Vec::new());
        let mut refuse = ZitadelRefuse::from(error);
        for cookie in &self.cookies {
            refuse
                .headers
                .append(http::header::SET_COOKIE, cookie.clone());
        }
        refuse
    }

    /// The cookie of a guard as the answer to this host carries it. It only travels over
    /// `https`, except to the own machine, where development runs on `http`.
    #[doc(hidden)]
    #[doc(hidden)]
    pub fn secure_cookie(request: &http::request::Parts, cookie: HeaderValue) -> HeaderValue {
        secure(own_machine(request), cookie)
    }
}

fn own_machine(request: &http::request::Parts) -> bool {
    let host = request
        .headers
        .get(http::header::HOST)
        .and_then(|h| h.to_str().ok())
        .or_else(|| request.uri.authority().map(http::uri::Authority::as_str));
    host.and_then(|host| url::Url::parse(&format!("http://{host}")).ok())
        .is_some_and(|url| match url.host() {
            // Wider than for configured addresses, as in the other libraries.
            Some(url::Host::Domain(host)) => host == "localhost" || host.ends_with(".localhost"),
            Some(url::Host::Ipv4(ip)) => ip.is_loopback(),
            Some(url::Host::Ipv6(ip)) => ip.is_loopback(),
            None => false,
        })
}

fn secure(own_machine: bool, cookie: HeaderValue) -> HeaderValue {
    let marked = |text: &str| {
        text.split(';')
            .any(|p| p.trim().eq_ignore_ascii_case("secure"))
    };
    let secured = match cookie.to_str() {
        Ok(text) if !own_machine && !marked(text) => {
            HeaderValue::from_str(&format!("{text}; Secure")).ok()
        }
        _ => None,
    };
    let Some(mut secured) = secured else {
        return cookie;
    };
    secured.set_sensitive(cookie.is_sensitive());
    secured
}

/// Marks every cookie of an answer that a guard wrote alone.
fn secure_cookies(own_machine: bool, headers: &mut HeaderMap) {
    let cookies: Vec<_> = headers
        .get_all(http::header::SET_COOKIE)
        .iter()
        .cloned()
        .collect();
    if cookies.is_empty() {
        return;
    }
    headers.remove(http::header::SET_COOKIE);
    for cookie in cookies {
        headers.append(http::header::SET_COOKIE, secure(own_machine, cookie));
    }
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
        if error.is_temporary() {
            headers.insert(http::header::RETRY_AFTER, HeaderValue::from_static("5"));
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

impl From<ZitadelAuthError> for http::Response<ZitadelBody> {
    fn from(error: ZitadelAuthError) -> Self {
        ZitadelRefuse::from(error).into_response()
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
            extensions: std::collections::BTreeMap::new(),
        };
        problem.detail = Some(self.code.to_string());
        self.problem = Some(problem);
        self
    }

    /// The answer.
    pub fn into_response(mut self) -> http::Response<ZitadelBody> {
        // A refusal is never a success, also when a guard of the application says so.
        if !(self.status.is_client_error() || self.status.is_server_error()) {
            self.status = StatusCode::INTERNAL_SERVER_ERROR;
        }
        let mut response = match self.problem {
            Some(problem) => problem.to_response().map(ZitadelBody::from),
            None => http::Response::new(ZitadelBody::empty()),
        };
        *response.status_mut() = self.status;
        response.headers_mut().extend(self.headers);
        if response.headers().contains_key(http::header::SET_COOKIE) {
            crate::proxy::private(response.headers_mut());
        }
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

    /// The auth instance that the guard belongs to. A caller that one instance found is reused
    /// only by guards of that instance.
    #[doc(hidden)]
    fn owner(&self) -> Option<usize> {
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
    fn owner(&self) -> Option<usize> {
        (**self).owner()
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

/// A refusal that still carries cookies, such as those of a renewed session.
pub(super) fn refused(mut refuse: ZitadelRefuse, cookies: Vec<HeaderValue>) -> ZitadelGuardResult {
    for cookie in cookies {
        refuse.headers.append(http::header::SET_COOKIE, cookie);
    }
    ZitadelGuardResult::Refuse(refuse)
}

/// The caller that an earlier guard layer of the request approved.
#[derive(Clone)]
pub(crate) struct Approved(pub(crate) ZitadelPrincipal, pub(crate) Option<usize>);

/// The user of a session that named no caller.
#[derive(Clone)]
pub(crate) struct SessionUser(pub(crate) ZitadelUserId);

/// A guard let the request proceed. An extractor that finds no caller then answers `None`, and
/// not an error, because the guard ran.
#[derive(Clone, Copy)]
pub(crate) struct GuardRan;

/// The refusal of a decision for another caller than the request already has.
pub(crate) fn another_than_earlier(
    extensions: &http::Extensions,
    proceed: &ZitadelProceed,
) -> Option<ZitadelRefuse> {
    match extensions.get::<Approved>() {
        Some(earlier) => proceed.another_caller(&earlier.0),
        None => extensions
            .get::<SessionUser>()
            .and_then(|user| proceed.another_user(&user.0)),
    }
}

/// Keeps the caller of a session. A session without a principal names it by the user.
pub(crate) fn keep_session_caller(
    extensions: &mut http::Extensions,
    principal: Option<ZitadelPrincipal>,
    user: &ZitadelUserId,
    own: usize,
) {
    if let Some(principal) = principal {
        if extensions.get::<Approved>().is_none() {
            extensions.insert(Approved(principal.clone(), Some(own)));
        }
        extensions.insert(principal);
    } else if extensions.get::<Approved>().is_none() && extensions.get::<SessionUser>().is_none() {
        extensions.insert(SessionUser(user.clone()));
    }
}

/// Guards that run after each other are one chain, so they approve one caller.
fn chained(extensions: &http::Extensions, decision: ZitadelGuardResult) -> ZitadelGuardResult {
    let another = match &decision {
        ZitadelGuardResult::Proceed(proceed) => another_than_earlier(extensions, proceed),
        _ => None,
    };
    another.map_or(decision, ZitadelGuardResult::Refuse)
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
    let cause = match &decision {
        ZitadelGuardResult::Refuse(refuse) => refuse
            .cause
            .as_deref()
            .and_then(|cause| cause.downcast_ref::<ZitadelAuthError>()),
        _ => None,
    };
    operation.end(&cause.map_or(Ok(()), |cause| Err(cause.clone())));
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
            let local = own_machine(&parts);
            let limit = guard.body_limit();
            let instance = guard.owner();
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
            let decision = chained(&seen.parts.extensions, decision);
            match decision {
                ZitadelGuardResult::Proceed(proceed) => {
                    let extensions = &mut seen.parts.extensions;
                    // A caller from a token is no session: an earlier cookie session is removed.
                    if proceed.principal.is_some() && proceed.session.is_none() {
                        extensions.remove::<ZitadelUserSession>();
                    }
                    if let Some(principal) = proceed.principal {
                        let first = extensions.get::<Approved>().and_then(|a| a.1);
                        extensions.insert(Approved(principal.clone(), first.or(instance)));
                        extensions.insert(principal);
                    }
                    if let Some(session) = proceed.session {
                        extensions.insert(session);
                    }
                    extensions.insert(GuardRan);
                    let request = http::Request::from_parts(seen.parts, body);
                    let mut response = inner.call(request).await.map_err(Into::into)?;
                    crate::proof::dpop::append(response.headers_mut(), proceed.headers);
                    if !proceed.cookies.is_empty() {
                        crate::proxy::private(response.headers_mut());
                    }
                    // A cookie that the handler wrote itself wins by its name.
                    let name = |c: &HeaderValue| {
                        c.as_bytes()
                            .split(|b| *b == b'=')
                            .next()
                            .map(<[u8]>::to_vec)
                    };
                    let written = response.headers().get_all(http::header::SET_COOKIE);
                    let written: Vec<_> = written.iter().map(name).collect();
                    let mut cookies = proceed.cookies;
                    cookies.retain(|c| !written.contains(&name(c)));
                    for cookie in cookies {
                        response
                            .headers_mut()
                            .append(http::header::SET_COOKIE, secure(local, cookie));
                    }
                    Ok(response.map(ZitadelBody::new))
                }
                ZitadelGuardResult::Redirect(redirect) => {
                    let mut response: http::Response<ZitadelBody> = redirect.found();
                    secure_cookies(local, response.headers_mut());
                    Ok(response)
                }
                ZitadelGuardResult::Refuse(refuse) => {
                    tracing::warn!(
                        code = %refuse.code,
                        status = refuse.status.as_u16(),
                        "a request was refused"
                    );
                    let mut response = refuse.into_response();
                    secure_cookies(local, response.headers_mut());
                    Ok(response)
                }
            }
        })
    }
}

#[cfg(any(
    feature = "warp",
    feature = "rocket",
    feature = "poem",
    feature = "salvo"
))]
/// What a framework adapter does with the decision of a guard.
#[allow(clippy::large_enum_variant)]
pub(crate) enum Decided {
    /// The handler runs, with these headers in its answer.
    Proceed {
        /// The caller.
        principal: Option<ZitadelPrincipal>,
        /// The headers of the answer: cookies of the guard and the other ones.
        headers: HeaderMap,
    },
    /// The browser goes elsewhere, with the answer of the redirect.
    Redirect(http::Response<ZitadelBody>),
    /// The request ends here with the answer of the refusal.
    Refuse(http::Response<ZitadelBody>),
}

#[cfg(any(feature = "warp", feature = "rocket"))]
/// Runs a guard for a framework adapter with the rules of the `tower` layer.
pub(crate) async fn decide(
    guard: &dyn ZitadelGuard,
    parts: http::request::Parts,
    body: Option<Bytes>,
) -> Decided {
    decide_with(guard, parts, body).await.0
}

#[cfg(any(
    feature = "warp",
    feature = "rocket",
    feature = "poem",
    feature = "salvo"
))]
/// Runs a guard like [`decide`], and also returns the extensions of the request after the guard.
/// An adapter that runs guards one after another gives the extensions of one guard to the next,
/// so that the guards approve one caller.
pub(crate) async fn decide_with(
    guard: &dyn ZitadelGuard,
    parts: http::request::Parts,
    body: Option<Bytes>,
) -> (Decided, http::Extensions) {
    let local = own_machine(&parts);
    let instance = guard.owner();
    let mut seen = ZitadelGuardRequest { parts, body };
    let copy = seen.copy();
    let decision = observed(guard, copy).await;
    let decision = chained(&seen.parts.extensions, decision);
    let decided = match decision {
        ZitadelGuardResult::Proceed(proceed) => {
            let extensions = &mut seen.parts.extensions;
            if proceed.principal.is_some() && proceed.session.is_none() {
                extensions.remove::<ZitadelUserSession>();
            }
            if let Some(principal) = &proceed.principal {
                let first = extensions.get::<Approved>().and_then(|a| a.1);
                extensions.insert(Approved(principal.clone(), first.or(instance)));
                extensions.insert(principal.clone());
            }
            if let Some(session) = &proceed.session {
                extensions.insert(session.clone());
            }
            let mut headers = proceed.headers;
            if !proceed.cookies.is_empty() {
                crate::proxy::private(&mut headers);
            }
            for cookie in proceed.cookies {
                headers.append(http::header::SET_COOKIE, secure(local, cookie));
            }
            Decided::Proceed {
                principal: proceed.principal,
                headers,
            }
        }
        ZitadelGuardResult::Redirect(redirect) => {
            let mut response: http::Response<ZitadelBody> = redirect.found();
            secure_cookies(local, response.headers_mut());
            Decided::Redirect(response)
        }
        ZitadelGuardResult::Refuse(refuse) => {
            tracing::warn!(
                code = %refuse.code,
                status = refuse.status.as_u16(),
                "a request was refused"
            );
            let mut response = refuse.into_response();
            secure_cookies(local, response.headers_mut());
            Decided::Refuse(response)
        }
    };
    (decided, seen.parts.extensions)
}

#[cfg(any(
    feature = "actix",
    feature = "warp",
    feature = "rocket",
    feature = "poem",
    feature = "salvo"
))]
/// The answer with its body in memory, for a framework that writes bytes.
pub(crate) async fn buffered(response: http::Response<ZitadelBody>) -> http::Response<Bytes> {
    let (parts, body) = response.into_parts();
    let bytes = http_body_util::BodyExt::collect(body)
        .await
        .map_or_else(|_| Bytes::new(), http_body_util::Collected::to_bytes);
    http::Response::from_parts(parts, bytes)
}

impl Default for ZitadelBody {
    fn default() -> Self {
        Self::empty()
    }
}

#[cfg(test)]
#[path = "guard_test.rs"]
mod tests;
