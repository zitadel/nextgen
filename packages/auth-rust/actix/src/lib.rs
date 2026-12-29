#![doc = include_str!("../README.md")]

use std::future::{Ready, ready};
use std::rc::Rc;
use std::sync::Arc;

use actix_web::body::{BoxBody, EitherBody, MessageBody};
use actix_web::dev::{Payload, Service, ServiceRequest, ServiceResponse, Transform, forward_ready};
use actix_web::error::PayloadError;
use actix_web::http::StatusCode;
use actix_web::http::header::{HeaderName, HeaderValue};
use actix_web::{FromRequest, HttpMessage, HttpRequest, HttpResponse, ResponseError, web};
use bytes::Bytes;
use http_body_util::{BodyExt, Full};
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::dialect::ZitadelPrincipal;
use zitadel_auth::failure::ZitadelAuthError;
use zitadel_auth::guard::{
    ZitadelGuard, ZitadelGuardRequest, ZitadelGuardResult, ZitadelProceed, ZitadelRefuse,
};
use zitadel_auth::identifier::ZitadelUserId;
use zitadel_auth::port::ZitadelBody;
use zitadel_auth::session::{ZitadelSessions, ZitadelUserSession};

type BoxedPayloadStream =
    std::pin::Pin<Box<dyn futures_util::Stream<Item = Result<Bytes, PayloadError>>>>;

/// Futures of Actix stay on one thread.
type LocalFuture<T> = std::pin::Pin<Box<dyn Future<Output = T>>>;

/// The largest body of a call to the login routes.
const ROUTE_LIMIT: usize = 1024 * 1024;

/// The request in the form of the `http` crate, without the body. Actix uses an older version.
fn parts(request: &HttpRequest) -> http::request::Parts {
    // `connection_info` trusts the forwarded headers of any caller, so it is not used.
    let config = request.app_config();
    let scheme = if config.secure() { "https" } else { "http" };
    let host = request
        .headers()
        .get(actix_web::http::header::HOST)
        .and_then(|h| h.to_str().ok())
        // HTTP/2 names the host in the address.
        .or_else(|| {
            request
                .uri()
                .authority()
                .map(actix_web::http::uri::Authority::as_str)
        })
        .unwrap_or_else(|| config.host());
    let path = request.uri().path_and_query().map_or("/", |p| p.as_str());
    let mut builder = http::Request::builder()
        .method(request.method().as_str())
        .uri(format!("{scheme}://{host}{path}"));
    for (name, value) in request.headers() {
        builder = builder.header(name.as_str(), value.as_bytes());
    }
    // An address that cannot be read gives an empty request, which every guard refuses.
    let mut parts = builder
        .body(())
        .unwrap_or_else(|_| http::Request::new(()))
        .into_parts()
        .0;
    let extensions = request.extensions();
    if let Some(principal) = extensions.get::<ZitadelPrincipal>() {
        parts.extensions.insert(principal.clone());
    }
    if let Some(session) = extensions.get::<ZitadelUserSession>() {
        parts.extensions.insert(session.clone());
    }
    if let Some(checked) = extensions.get::<Checked>() {
        checked.1.checked(&mut parts.extensions, checked.0.clone());
    }
    if let Some(peer) = request.peer_addr() {
        parts.extensions.insert(peer);
    }
    parts
}

/// The caller that an earlier guard of the request approved.
struct Approved(ZitadelPrincipal, Option<usize>);

/// The user of a session that named no caller.
struct SessionUser(ZitadelUserId);

/// The instance of the last guard that let the request on.
#[derive(Clone, Copy)]
struct GuardOwner(Option<usize>);

/// The session middleware asked about this request, with this outcome.
struct Checked(Option<ZitadelAuthError>, ZitadelSessions);

/// Marks the cookies in the headers of an answer.
fn secure_headers(
    secure: &impl Fn(Vec<http::HeaderValue>) -> Vec<http::HeaderValue>,
    headers: &mut http::HeaderMap,
) {
    let cookies = headers.get_all(http::header::SET_COOKIE);
    let cookies: Vec<_> = cookies.iter().cloned().collect();
    if cookies.is_empty() {
        return;
    }
    headers.remove(http::header::SET_COOKIE);
    for cookie in secure(cookies) {
        headers.append(http::header::SET_COOKIE, cookie);
    }
}

/// Appends the cookies of a session. Such an answer is for one browser only.
fn set_cookies(headers: &mut actix_web::http::header::HeaderMap, cookies: &[http::HeaderValue]) {
    if cookies.is_empty() {
        return;
    }
    headers.insert(
        actix_web::http::header::CACHE_CONTROL,
        HeaderValue::from_static("private, no-store"),
    );
    append(
        headers,
        cookies.iter().map(|c| ("set-cookie", c.as_bytes())),
    );
}

/// A cookie that the handler wrote itself, such as at logout, wins by its name.
fn set_own_cookies<B>(answer: &mut ServiceResponse<B>, mut cookies: Vec<http::HeaderValue>) {
    let name = |c: &[u8]| c.split(|b| *b == b'=').next().map(<[u8]>::to_vec);
    let written: Vec<_> = answer
        .headers()
        .get_all(actix_web::http::header::SET_COOKIE)
        .map(|c| name(c.as_bytes()))
        .collect();
    cookies.retain(|c| !written.contains(&name(c.as_bytes())));
    set_cookies(answer.headers_mut(), &cookies);
}

fn append<'a>(
    headers: &mut actix_web::http::header::HeaderMap,
    values: impl IntoIterator<Item = (&'a str, &'a [u8])>,
) {
    for (name, value) in values {
        if let (Ok(name), Ok(value)) = (
            HeaderName::from_bytes(name.as_bytes()),
            HeaderValue::from_bytes(value),
        ) {
            headers.append(name, value);
        }
    }
}

async fn response(answer: http::Response<ZitadelBody>) -> HttpResponse {
    let (head, body) = answer.into_parts();
    let body = body
        .collect()
        .await
        .map_or_else(|_| Bytes::new(), http_body_util::Collected::to_bytes);
    let status =
        StatusCode::from_u16(head.status.as_u16()).unwrap_or(StatusCode::INTERNAL_SERVER_ERROR);
    let mut response = HttpResponse::new(status).set_body(BoxBody::new(body));
    append(
        response.headers_mut(),
        head.headers.iter().map(|(n, v)| (n.as_str(), v.as_bytes())),
    );
    response
}

async fn routes(
    auth: web::Data<ZitadelAuth>,
    request: HttpRequest,
    body: web::Payload,
) -> actix_web::Result<HttpResponse> {
    let body: Bytes = body
        .to_bytes_limited(ROUTE_LIMIT)
        .await
        .map_err(actix_web::error::ErrorPayloadTooLarge)??;
    let request = http::Request::from_parts(parts(&request), Full::new(body));
    let mut handler = auth.routes().map_err(ZitadelActixError)?;
    let answer = match tower_service::Service::call(&mut handler, request).await {
        Ok(answer) => answer,
        Err(never) => match never {},
    };
    Ok(response(answer).await)
}

/// Mounts login, callback, logout and the logout messages below `/auth`, and the path of a
/// hosted session.
pub fn configure(auth: ZitadelAuth) -> impl FnOnce(&mut web::ServiceConfig) {
    move |config| {
        config
            .app_data(web::Data::new(auth))
            .service(web::resource("/auth/{tail:.*}").to(routes))
            // The paths of a hosted session. They answer 404 without one.
            .service(web::resource("/__nextgen/{tail:.*}").to(routes))
            .service(
                web::resource("/.well-known/oauth-authorization-server/__nextgen/oauth/{tail:.*}")
                    .to(routes),
            );
    }
}

/// Puts a guard in front of a resource.
#[derive(Clone)]
pub struct ZitadelRequire {
    guard: Arc<dyn ZitadelGuard>,
}

impl ZitadelRequire {
    /// Every request must pass the guard.
    pub fn new(guard: impl ZitadelGuard + 'static) -> Self {
        Self {
            guard: Arc::new(guard),
        }
    }
}

impl<S, B> Transform<S, ServiceRequest> for ZitadelRequire
where
    S: Service<ServiceRequest, Response = ServiceResponse<B>, Error = actix_web::Error> + 'static,
    B: MessageBody + 'static,
{
    type Response = ServiceResponse<EitherBody<B>>;
    type Error = actix_web::Error;
    type Transform = RequireService<S>;
    type InitError = ();
    type Future = Ready<Result<Self::Transform, ()>>;

    fn new_transform(&self, service: S) -> Self::Future {
        ready(Ok(RequireService {
            guard: Arc::clone(&self.guard),
            service: Rc::new(service),
        }))
    }
}

#[doc(hidden)]
pub struct RequireService<S> {
    guard: Arc<dyn ZitadelGuard>,
    service: Rc<S>,
}

impl<S, B> Service<ServiceRequest> for RequireService<S>
where
    S: Service<ServiceRequest, Response = ServiceResponse<B>, Error = actix_web::Error> + 'static,
    B: MessageBody + 'static,
{
    type Response = ServiceResponse<EitherBody<B>>;
    type Error = actix_web::Error;
    type Future = LocalFuture<Result<Self::Response, Self::Error>>;

    forward_ready!(service);

    fn call(&self, mut request: ServiceRequest) -> Self::Future {
        let guard = Arc::clone(&self.guard);
        let service = Rc::clone(&self.service);
        Box::pin(async move {
            let owner = guard.owner();
            let mut seen = ZitadelGuardRequest::new(parts(request.request()));
            // A caller that a guard of another instance let on is no input of this guard.
            if request
                .request()
                .extensions()
                .get::<GuardOwner>()
                .is_some_and(|found| found.0 != owner)
            {
                seen.parts.extensions.remove::<ZitadelPrincipal>();
                seen.parts.extensions.remove::<ZitadelUserSession>();
            }
            let limit = guard.body_limit();
            if limit > 0 {
                let mut payload = request.take_payload();
                let body = web::Payload::from_request(request.request(), &mut payload)
                    .await?
                    .to_bytes_limited(limit)
                    .await
                    .map_err(actix_web::error::ErrorPayloadTooLarge)??;
                seen.body = Some(body.clone());
                // The handler reads the body again.
                let again = futures_util::stream::once(ready(Ok::<_, PayloadError>(body)));
                let again: BoxedPayloadStream = Box::pin(again);
                request.set_payload(again.into());
            }
            // Cookies of a guard travel over `https` only, except to the own machine.
            let asked = seen.parts.clone();
            let secure = |cookies: Vec<http::HeaderValue>| {
                cookies
                    .into_iter()
                    .map(|c| ZitadelProceed::secure_cookie(&asked, c))
                    .collect::<Vec<_>>()
            };
            match guard.decide(seen).await {
                ZitadelGuardResult::Proceed(proceed) => {
                    // Guards that run after each other are one chain, so they approve one caller.
                    let another = {
                        let extensions = request.extensions();
                        match extensions.get::<Approved>() {
                            Some(earlier) => proceed.another_caller(&earlier.0),
                            None => extensions
                                .get::<SessionUser>()
                                .and_then(|user| proceed.another_user(&user.0)),
                        }
                    };
                    if let Some(refuse) = another {
                        let mut answer = refuse.into_response();
                        secure_headers(&secure, answer.headers_mut());
                        let answer = response(answer).await;
                        return Ok(request.into_response(answer).map_into_right_body());
                    }
                    request.extensions_mut().insert(GuardOwner(owner));
                    // A caller of a token is not the user of a session cookie.
                    if proceed.principal.is_some() && proceed.session.is_none() {
                        request.extensions_mut().remove::<ZitadelUserSession>();
                    }
                    if let Some(principal) = proceed.principal {
                        let first = request.extensions().get::<Approved>().and_then(|a| a.1);
                        request
                            .extensions_mut()
                            .insert(Approved(principal.clone(), first.or(owner)));
                        request.extensions_mut().insert(principal);
                    }
                    if let Some(session) = proceed.session {
                        request.extensions_mut().insert(session);
                    }
                    let mut answer = service.call(request).await?;
                    append(
                        answer.headers_mut(),
                        proceed
                            .headers
                            .iter()
                            .map(|(n, v)| (n.as_str(), v.as_bytes())),
                    );
                    set_own_cookies(&mut answer, secure(proceed.cookies));
                    Ok(answer.map_into_left_body())
                }
                ZitadelGuardResult::Redirect(mut redirect) => {
                    redirect.cookies = secure(redirect.cookies);
                    let answer = response(redirect.found()).await;
                    Ok(request.into_response(answer).map_into_right_body())
                }
                ZitadelGuardResult::Refuse(refuse) => {
                    let mut answer = refuse.into_response();
                    secure_headers(&secure, answer.headers_mut());
                    let answer = response(answer).await;
                    Ok(request.into_response(answer).map_into_right_body())
                }
            }
        })
    }
}

/// Loads and renews the session before the handler runs.
#[derive(Clone)]
pub struct ZitadelSessionMiddleware {
    auth: ZitadelAuth,
}

impl ZitadelSessionMiddleware {
    /// Uses the sessions of the application.
    pub fn new(auth: ZitadelAuth) -> Self {
        Self { auth }
    }
}

impl<S, B> Transform<S, ServiceRequest> for ZitadelSessionMiddleware
where
    S: Service<ServiceRequest, Response = ServiceResponse<B>, Error = actix_web::Error> + 'static,
    B: MessageBody + 'static,
{
    type Response = ServiceResponse<EitherBody<B>>;
    type Error = actix_web::Error;
    type Transform = SessionService<S>;
    type InitError = ();
    type Future = Ready<Result<Self::Transform, ()>>;

    fn new_transform(&self, service: S) -> Self::Future {
        ready(Ok(SessionService {
            auth: self.auth.clone(),
            service: Rc::new(service),
        }))
    }
}

#[doc(hidden)]
pub struct SessionService<S> {
    auth: ZitadelAuth,
    service: Rc<S>,
}

impl<S, B> Service<ServiceRequest> for SessionService<S>
where
    S: Service<ServiceRequest, Response = ServiceResponse<B>, Error = actix_web::Error> + 'static,
    B: MessageBody + 'static,
{
    type Response = ServiceResponse<EitherBody<B>>;
    type Error = actix_web::Error;
    type Future = LocalFuture<Result<Self::Response, Self::Error>>;

    forward_ready!(service);

    fn call(&self, request: ServiceRequest) -> Self::Future {
        let auth = self.auth.clone();
        let service = Rc::clone(&self.service);
        Box::pin(async move {
            let found = match auth.sessions() {
                // The routes of the library need no session.
                Ok(sessions) if sessions.is_route(request.path()) => Ok((None, Vec::new())),
                Ok(sessions) => {
                    let found = sessions.fresh(&parts(request.request())).await;
                    let outcome = Checked(found.as_ref().err().cloned(), sessions.clone());
                    request.extensions_mut().insert(outcome);
                    found
                }
                Err(error) => Err(error),
            };
            let own = zitadel_auth::guard::owner_of(auth.dialect().as_ref());
            let elsewhere = request
                .extensions()
                .get::<Approved>()
                .is_some_and(|a| a.1.is_some_and(|o| o != own));
            if elsewhere {
                request.extensions_mut().remove::<ZitadelPrincipal>();
                request.extensions_mut().remove::<ZitadelUserSession>();
            }
            let hosted = auth.sessions().is_ok_and(ZitadelSessions::is_hosted);
            let cookies = match found {
                Ok((Some(renewed), _)) => {
                    let token = renewed.session.access_token();
                    let found = token
                        .as_ref()
                        .ok()
                        .and_then(|_| renewed.session.principal(auth.dialect().as_ref()).ok());
                    let mut checked = ZitadelProceed::default();
                    checked.principal.clone_from(&found);
                    checked.session = Some(renewed.session.clone());
                    let another = {
                        let extensions = request.extensions();
                        match extensions.get::<Approved>() {
                            Some(earlier) => checked.another_caller(&earlier.0),
                            None => extensions
                                .get::<SessionUser>()
                                .and_then(|user| checked.another_user(&user.0)),
                        }
                    };
                    // In the minute after expiry another server can still be renewing.
                    let refused = if matches!(token, Err(ZitadelAuthError::TryAgain { .. })) {
                        token.err().map(ZitadelRefuse::from)
                    } else {
                        another
                    };
                    if let Some(refuse) = refused {
                        let mut answer = response(refuse.into_response()).await;
                        set_cookies(answer.headers_mut(), &renewed.cookies);
                        return Ok(request.into_response(answer).map_into_right_body());
                    }
                    if let Some(principal) = found {
                        if request.extensions().get::<Approved>().is_none() {
                            let approved = Approved(principal.clone(), Some(own));
                            request.extensions_mut().insert(approved);
                        }
                        request.extensions_mut().insert(principal);
                    } else if request.extensions().get::<Approved>().is_none()
                        && request.extensions().get::<SessionUser>().is_none()
                    {
                        let user = SessionUser(renewed.session.user_id.clone());
                        request.extensions_mut().insert(user);
                    }
                    request.extensions_mut().insert(renewed.session);
                    renewed.cookies
                }
                // The session has ended: the guard sends the user to the login.
                Ok((None, cleared)) => cleared,
                Err(ZitadelAuthError::RenewalRefused { .. }) => Vec::new(),
                // A public page still renders. A guard answers 503.
                Err(ZitadelAuthError::ServerUnavailable { .. }) if hosted => Vec::new(),
                Err(error) => {
                    let answer = response(ZitadelRefuse::from(error).into_response()).await;
                    return Ok(request.into_response(answer).map_into_right_body());
                }
            };
            let mut answer = service.call(request).await?;
            set_own_cookies(&mut answer, cookies);
            Ok(answer.map_into_left_body())
        })
    }
}

/// The answer to a handler that asks for something that no guard has put there.
#[derive(Debug)]
pub struct ZitadelActixError(ZitadelAuthError);

impl std::fmt::Display for ZitadelActixError {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        self.0.fmt(f)
    }
}

impl ResponseError for ZitadelActixError {
    fn status_code(&self) -> StatusCode {
        StatusCode::from_u16(self.0.status().as_u16()).unwrap_or(StatusCode::INTERNAL_SERVER_ERROR)
    }

    /// The text of the error stays on the server.
    fn error_response(&self) -> HttpResponse {
        HttpResponse::new(self.status_code())
    }
}

macro_rules! current {
    ($(#[$doc:meta])* $name:ident, $type:ty) => {
        $(#[$doc])*
        pub struct $name(pub $type);

        impl $name {
            /// The value.
            pub fn into_inner(self) -> $type {
                self.0
            }
        }

        impl std::ops::Deref for $name {
            type Target = $type;
            fn deref(&self) -> &$type {
                &self.0
            }
        }

        impl FromRequest for $name {
            type Error = ZitadelActixError;
            type Future = Ready<Result<Self, Self::Error>>;

            fn from_request(request: &HttpRequest, _: &mut Payload) -> Self::Future {
                ready(
                    request
                        .extensions()
                        .get::<$type>()
                        .cloned()
                        .map($name)
                        .ok_or_else(|| ZitadelActixError(ZitadelAuthError::login_required(None))),
                )
            }
        }
    };
}

current!(
    /// The caller that a guard found.
    ZitadelCurrentPrincipal,
    ZitadelPrincipal
);
current!(
    /// The session of the request.
    ZitadelCurrentSession,
    ZitadelUserSession
);

/// Helpers for the tests of an application.
#[cfg(any(test, feature = "testkit"))]
pub mod test {
    use actix_web::HttpMessage;
    use zitadel_auth::testkit::ZitadelFakeUser;

    /// Makes a test request the request of this user or service, without a login.
    ///
    /// Use it on `TestRequest::to_request()`.
    pub fn fake_user<R: HttpMessage>(request: R, user: &ZitadelFakeUser) -> R {
        let mut held = http::Extensions::new();
        user.attach(&mut held);
        if let Some(session) = held.remove::<zitadel_auth::session::ZitadelUserSession>() {
            request.extensions_mut().insert(session);
        }
        if let Some(principal) = held.remove::<zitadel_auth::dialect::ZitadelPrincipal>() {
            request.extensions_mut().insert(principal);
        }
        request
    }
}

/// Compiles the snippets of `SKILL.md`.
#[cfg(doctest)]
#[doc = include_str!("../SKILL.md")]
struct Skill;

#[cfg(test)]
mod tests {
    use super::*;
    use actix_web::{App, test};
    use std::sync::Arc;
    use zitadel_auth::dialect::{ZitadelDialect as _, ZitadelV5Dialect};
    use zitadel_auth::guard::ZitadelRejectGuard;

    async fn handler(_: ZitadelCurrentPrincipal) -> &'static str {
        "ok"
    }

    #[actix_web::test]
    async fn a_fake_user_or_service_reaches_the_handler() {
        let app = test::init_service(App::new().service(web::resource("/open").to(handler))).await;
        let user = zitadel_auth::testkit::ZitadelFakeUser::new("robot").as_service();
        let request =
            crate::test::fake_user(test::TestRequest::get().uri("/open").to_request(), &user);
        assert_eq!(
            test::call_service(&app, request).await.status().as_u16(),
            200
        );
    }

    #[actix_web::test]
    async fn a_guard_and_a_missing_caller_refuse() {
        let app = test::init_service(
            App::new()
                .service(
                    web::resource("/closed")
                        .wrap(ZitadelRequire::new(ZitadelRejectGuard::new(Arc::new(
                            ZitadelV5Dialect,
                        ))))
                        .to(handler),
                )
                .service(web::resource("/open").to(handler)),
        )
        .await;
        for (path, status) in [("/closed", 401), ("/open", 401)] {
            let request = test::TestRequest::get().uri(path).to_request();
            let answer = test::call_service(&app, request).await;
            assert_eq!(answer.status().as_u16(), status, "{path}");
            assert_eq!(test::read_body(answer).await, "", "{path}");
        }
    }

    /// A guard that finds this caller.
    struct Finds(&'static str);

    /// Written out as `async_trait` writes it, which this crate does not depend on.
    impl ZitadelGuard for Finds {
        fn decide<'life, 'call>(
            &'life self,
            _: ZitadelGuardRequest,
        ) -> std::pin::Pin<Box<dyn Future<Output = ZitadelGuardResult> + Send + 'call>>
        where
            'life: 'call,
            Self: 'call,
        {
            Box::pin(ready(self.result()))
        }
    }

    impl Finds {
        fn result(&self) -> ZitadelGuardResult {
            let claims = serde_json::json!({"sub": self.0, "sid": "s"});
            let claims = claims.as_object().cloned().unwrap_or_default();
            match ZitadelV5Dialect.principal(&claims.into()) {
                Ok(principal) => {
                    let mut proceed = ZitadelProceed::default();
                    proceed.principal = Some(principal);
                    ZitadelGuardResult::Proceed(proceed)
                }
                Err(error) => ZitadelGuardResult::Refuse(error.into()),
            }
        }
    }

    #[actix_web::test]
    async fn refuses_stacked_guards_that_find_different_callers() {
        let app = test::init_service(
            App::new().service(
                web::resource("/both")
                    .wrap(ZitadelRequire::new(Finds("ada")))
                    .wrap(ZitadelRequire::new(Finds("bob")))
                    .to(handler),
            ),
        )
        .await;

        let request = test::TestRequest::get().uri("/both").to_request();
        let answer = test::call_service(&app, request).await;

        assert_eq!(answer.status().as_u16(), 403);
    }
}
