use std::time::Duration;

use serde_json::json;
use tower_layer::Layer;
use tower_service::Service;

use super::*;
use crate::auth::ZitadelAuth;
use crate::config::ZitadelAuthConfig;
use crate::guard::{ZitadelAllGuards, ZitadelGuard, ZitadelGuardExt};
use crate::session::ZitadelMemoryStore;
use crate::testkit::{ZitadelFakeIssuer, ZitadelFakeUser, ZitadelFixedClock};

type Response = http::Response<ZitadelBody>;

#[derive(Clone)]
struct Handler;

impl Service<http::Request<ZitadelBody>> for Handler {
    type Response = Response;
    type Error = Infallible;
    type Future = std::future::Ready<std::result::Result<Response, Infallible>>;
    fn poll_ready(&mut self, _: &mut Context<'_>) -> Poll<std::result::Result<(), Infallible>> {
        Poll::Ready(Ok(()))
    }
    fn call(&mut self, _: http::Request<ZitadelBody>) -> Self::Future {
        let mut response = http::Response::new(ZitadelBody::empty());
        // An application sets cookies of its own.
        response.headers_mut().insert(
            http::header::SET_COOKIE,
            http::HeaderValue::from_static("csrf=1"),
        );
        std::future::ready(Ok(response))
    }
}

pub(crate) struct App {
    pub(crate) auth: ZitadelAuth,
    issuer: ZitadelFakeIssuer,
    pub(crate) clock: ZitadelFixedClock,
    /// The cookies of the browser.
    pub(crate) jar: std::collections::BTreeMap<String, String>,
}

impl App {
    pub(crate) fn new(store: bool) -> Self {
        let clock = ZitadelFixedClock::at(1_000_000);
        let issuer = ZitadelFakeIssuer::new(clock.clone());
        issuer.sign_in(ZitadelFakeUser::new("ada"));
        let secret = "s".repeat(32);
        let variables = [
            ("ZITADEL_ISSUER", ZitadelFakeIssuer::ISSUER),
            ("ZITADEL_CLIENT_ID", "client"),
            ("ZITADEL_REDIRECT_URL", "https://app.test/auth/callback"),
            ("ZITADEL_SECRET", &secret),
            ("ZITADEL_SESSION_IDLE", "86400"),
            ("ZITADEL_SESSION_MAX", "86400"),
        ]
        .map(|(k, v)| (k.into(), v.into()));
        let mut builder = ZitadelAuth::builder(ZitadelAuthConfig::from_env(variables).unwrap())
            .http_client(issuer.clone())
            .clock(clock.clone());
        if store {
            builder = builder.session_store(ZitadelMemoryStore::default());
        }
        Self {
            auth: builder.build().unwrap(),
            issuer,
            clock,
            jar: std::collections::BTreeMap::new(),
        }
    }

    /// Another server of the same application, with an empty cache of its own.
    fn other_server(&mut self) {
        let config = self.auth.config().clone();
        self.auth = ZitadelAuth::builder(config)
            .http_client(self.issuer.clone())
            .clock(self.clock.clone())
            .build()
            .unwrap();
    }

    fn request(&self, method: Method, uri: &str, body: String) -> http::Request<ZitadelBody> {
        let cookies: Vec<_> = self.jar.iter().map(|(k, v)| format!("{k}={v}")).collect();
        http::Request::builder()
            .method(method)
            .uri(uri)
            .header(http::header::ACCEPT, "text/html")
            .header(http::header::COOKIE, cookies.join("; "))
            .body(ZitadelBody::from(Bytes::from(body)))
            .unwrap()
    }

    fn keep(&mut self, response: &Response) {
        for cookie in response.headers().get_all(http::header::SET_COOKIE) {
            let pair = cookie.to_str().unwrap().split(';').next().unwrap();
            let (name, value) = pair.split_once('=').unwrap();
            if value.is_empty() {
                self.jar.remove(name);
            } else {
                self.jar.insert(name.to_owned(), value.to_owned());
            }
        }
    }

    /// A call to the routes, behind the session middleware as in an application.
    async fn route(&mut self, method: Method, uri: &str, body: String) -> Response {
        let mut service = self
            .auth
            .session_middleware()
            .unwrap()
            .layer(self.auth.routes().unwrap());
        let response = service.call(self.request(method, uri, body)).await.unwrap();
        self.keep(&response);
        response
    }

    pub(crate) async fn page(&mut self) -> Response {
        let guarded = self
            .auth
            .guards()
            .login()
            .unwrap()
            .into_layer()
            .layer(Handler);
        let mut service = self.auth.session_middleware().unwrap().layer(guarded);
        let response = service
            .call(self.request(Method::GET, "https://app.test/orders", String::new()))
            .await
            .unwrap();
        self.keep(&response);
        response
    }

    pub(crate) async fn log_in(&mut self) {
        let redirect = self.page().await;
        assert_eq!(redirect.status(), 302);
        let location = redirect.headers()[http::header::LOCATION].to_str().unwrap();
        let query = self.issuer.authorize(location);
        let back = self
            .route(
                Method::GET,
                &format!("/auth/callback?{query}"),
                String::new(),
            )
            .await;
        assert_eq!(back.headers()[http::header::LOCATION], "/orders");
    }

    fn session(&self) -> Option<&String> {
        self.jar.get("__Host-zitadel-session")
    }
}

/// The fake issuer, which can start to refuse each refresh token.
#[derive(Clone)]
struct Refusing(ZitadelFakeIssuer, Arc<std::sync::atomic::AtomicBool>);

#[async_trait::async_trait]
impl crate::port::ZitadelHttpClient for Refusing {
    async fn send(
        &self,
        request: http::Request<Bytes>,
    ) -> crate::failure::Result<http::Response<Bytes>> {
        let refresh = request.body().starts_with(b"grant_type=refresh_token");
        if refresh && self.1.load(std::sync::atomic::Ordering::SeqCst) {
            let body = Bytes::from_static(br#"{"error":"invalid_grant"}"#);
            return Ok(http::Response::builder().status(400).body(body).unwrap());
        }
        self.0.send(request).await
    }
}

/// The fake issuer, whose token endpoint fails each refresh with this status.
#[derive(Clone)]
struct Failing(ZitadelFakeIssuer, u16);

#[async_trait::async_trait]
impl crate::port::ZitadelHttpClient for Failing {
    async fn send(
        &self,
        request: http::Request<Bytes>,
    ) -> crate::failure::Result<http::Response<Bytes>> {
        if request.body().starts_with(b"grant_type=refresh_token") {
            let body = Bytes::from_static(br#"{"error":"invalid_grant"}"#);
            return Ok(http::Response::builder().status(self.1).body(body).unwrap());
        }
        self.0.send(request).await
    }
}

/// Answers with the ID of the caller and whether there is a session.
#[derive(Clone)]
struct Seen;

impl Service<http::Request<ZitadelBody>> for Seen {
    type Response = Response;
    type Error = Infallible;
    type Future = std::future::Ready<std::result::Result<Response, Infallible>>;
    fn poll_ready(&mut self, _: &mut Context<'_>) -> Poll<std::result::Result<(), Infallible>> {
        Poll::Ready(Ok(()))
    }
    fn call(&mut self, request: http::Request<ZitadelBody>) -> Self::Future {
        let extensions = request.extensions();
        let principal = extensions.get::<crate::dialect::ZitadelPrincipal>();
        let session = extensions.get::<crate::session::ZitadelUserSession>();
        let seen = format!("{},{}", principal.is_some(), session.is_some());
        let body = ZitadelBody::from(Bytes::from(seen));
        std::future::ready(Ok(http::Response::new(body)))
    }
}

/// What the handler sees when the renewal fails more than a minute after expiry.
async fn after_a_failed_renewal(status: u16) -> Bytes {
    use http_body_util::BodyExt as _;
    let mut app = App::new(false);
    app.log_in().await;
    app.auth = ZitadelAuth::builder(app.auth.config().clone())
        .http_client(Failing(app.issuer.clone(), status))
        .clock(app.clock.clone())
        .build()
        .unwrap();
    app.clock.advance(Duration::from_secs(3700));
    let mut service = app.auth.session_middleware().unwrap().layer(Seen);
    let request = app.request(Method::GET, "https://app.test/", String::new());
    let response = service.call(request).await.unwrap();
    response.into_body().collect().await.unwrap().to_bytes()
}

#[tokio::test]
async fn names_no_caller_after_a_refused_renewal_of_an_expired_token() {
    assert_eq!(after_a_failed_renewal(400).await, "false,false");
}

#[tokio::test]
async fn an_unavailable_server_after_expiry_names_no_caller() {
    assert_eq!(after_a_failed_renewal(500).await, "false,true");
}

/// Answers with the ID of the caller.
#[derive(Clone)]
struct Who;

impl Service<http::Request<ZitadelBody>> for Who {
    type Response = Response;
    type Error = Infallible;
    type Future = std::future::Ready<std::result::Result<Response, Infallible>>;
    fn poll_ready(&mut self, _: &mut Context<'_>) -> Poll<std::result::Result<(), Infallible>> {
        Poll::Ready(Ok(()))
    }
    fn call(&mut self, request: http::Request<ZitadelBody>) -> Self::Future {
        let id = request
            .extensions()
            .get::<crate::dialect::ZitadelPrincipal>()
            .map_or_else(String::new, |p| p.id.to_string());
        let body = ZitadelBody::from(Bytes::from(id));
        std::future::ready(Ok(http::Response::new(body)))
    }
}

/// Answers with the ID of the user of the session.
#[derive(Clone)]
struct Holding;

impl Service<http::Request<ZitadelBody>> for Holding {
    type Response = Response;
    type Error = Infallible;
    type Future = std::future::Ready<std::result::Result<Response, Infallible>>;
    fn poll_ready(&mut self, _: &mut Context<'_>) -> Poll<std::result::Result<(), Infallible>> {
        Poll::Ready(Ok(()))
    }
    fn call(&mut self, request: http::Request<ZitadelBody>) -> Self::Future {
        let user = request
            .extensions()
            .get::<crate::session::ZitadelUserSession>()
            .map_or_else(String::new, |s| s.user_id.to_string());
        let body = ZitadelBody::from(Bytes::from(user));
        std::future::ready(Ok(http::Response::new(body)))
    }
}

struct Nothing;

#[async_trait::async_trait]
impl crate::logout::ZitadelLogoutReceiver for Nothing {
    async fn receive(&self, _: http::Request<Bytes>) -> http::Response<Bytes> {
        http::Response::new(Bytes::new())
    }
}

/// Whether a logged in browser, or one without cookies, is known to the handler.
async fn reaches_the_handler(cookies: bool, want: &str) {
    use http_body_util::BodyExt as _;
    let mut app = App::new(false);
    app.log_in().await;
    if !cookies {
        app.jar.clear();
    }
    let mut service = app.auth.session_middleware().unwrap().layer(Who);
    let request = app.request(Method::GET, "https://app.test/", String::new());
    let response = service.call(request).await.unwrap();
    let body = response.into_body().collect().await.unwrap().to_bytes();
    assert_eq!(body, want);
}

fn build_error(paths: &[&str]) -> Option<&'static str> {
    let variables = [
        ("ZITADEL_ISSUER", "https://zitadel.test"),
        ("ZITADEL_CLIENT_ID", "client"),
        ("ZITADEL_REDIRECT_URL", "https://app.test/auth/callback"),
        ("ZITADEL_SECRET", &"s".repeat(32)),
        ("ZITADEL_SESSION_IDLE", "600"),
        ("ZITADEL_SESSION_MAX", "3600"),
    ]
    .map(|(k, v)| (k.into(), v.into()));
    let mut builder = ZitadelAuth::builder(ZitadelAuthConfig::from_env(variables).unwrap());
    for path in paths {
        builder = builder.logout_receiver(path, Nothing);
    }
    builder.build().err().map(|e| e.code().as_str())
}

/// The status of a logout that a browser sends with this header.
async fn logout_with(name: &str, value: &str) -> u16 {
    let mut app = App::new(false);
    app.log_in().await;
    let uri = "https://app.test/auth/logout";
    let mut request = app.request(Method::POST, uri, String::new());
    let value = http::HeaderValue::from_str(value).unwrap();
    let name = http::HeaderName::from_bytes(name.as_bytes()).unwrap();
    request.headers_mut().insert(name, value);
    let mut routes = app.auth.routes().unwrap();
    routes.call(request).await.unwrap().status().as_u16()
}

/// A browser that started a logout, and the address that finishes it.
async fn logging_out() -> (App, String) {
    let mut app = App::new(false);
    app.log_in().await;
    let out = app.route(Method::POST, "/auth/logout", String::new()).await;
    let location = out.headers()[http::header::LOCATION].to_str().unwrap();
    let state = url::Url::parse(location)
        .unwrap()
        .query_pairs()
        .find_map(|(k, v)| (k == "state").then(|| v.into_owned()))
        .unwrap();
    (app, format!("/auth/logout/callback?state={state}"))
}

/// An application without web login.
fn without_web_login() -> ZitadelAuth {
    let variables = [
        ("ZITADEL_ISSUER", "https://zitadel.test"),
        ("ZITADEL_CLIENT_ID", "client"),
    ]
    .map(|(k, v)| (k.into(), v.into()));
    ZitadelAuth::builder(ZitadelAuthConfig::from_env(variables).unwrap())
        .build()
        .unwrap()
}

fn invalid<T>(result: crate::failure::Result<T>) {
    let code = result.err().map(|e| e.code().as_str());
    assert_eq!(code, Some("config_invalid"));
}

/// An application with a hosted session.
fn hosted(transport: &crate::testkit::ZitadelScriptedTransport) -> ZitadelAuth {
    let clock = ZitadelFixedClock::at(1000);
    let secret = "s".repeat(32);
    let variables = [
        ("ZITADEL_ISSUER", "https://zitadel.test"),
        ("ZITADEL_CLIENT_ID", "client"),
        ("ZITADEL_REDIRECT_URL", "https://app.test/auth/callback"),
        ("ZITADEL_SECRET", &secret),
        ("ZITADEL_SESSION_IDLE", "600"),
        ("ZITADEL_SESSION_MAX", "3600"),
    ]
    .map(|(k, v)| (k.into(), v.into()));
    let hosted = crate::session::ZitadelHostedSession::new(
        "p1".parse().unwrap(),
        crate::credential::ZitadelSecret::new("project-secret"),
        Arc::new(transport.clone()),
        Arc::new(clock.clone()),
    );
    ZitadelAuth::builder(ZitadelAuthConfig::from_env(variables).unwrap())
        .http_client(transport.clone())
        .clock(clock)
        .session_source(hosted)
        .build()
        .unwrap()
}

/// A body that never comes.
struct Stalled;

impl http_body::Body for Stalled {
    type Data = Bytes;
    type Error = Infallible;

    fn poll_frame(
        self: std::pin::Pin<&mut Self>,
        _: &mut Context<'_>,
    ) -> Poll<Option<std::result::Result<http_body::Frame<Bytes>, Infallible>>> {
        Poll::Pending
    }
}

async fn has_no_route(path: &str) {
    let auth = hosted(&crate::testkit::ZitadelScriptedTransport::default());
    let request = http::Request::get(path).body(ZitadelBody::empty()).unwrap();
    let response = auth.routes().unwrap().call(request).await.unwrap();
    assert_eq!(response.status(), 404);
}

/// The query of the address to which the login route redirects.
async fn login_query(uri: &str) -> Vec<(String, String)> {
    let mut app = App::new(false);
    let response = app.route(Method::GET, uri, String::new()).await;
    let location = response.headers()[http::header::LOCATION].to_str().unwrap();
    let location = url::Url::parse(location).unwrap();
    location.query_pairs().into_owned().collect()
}

/// The values of this name in the query.
fn values<'a>(query: &'a [(String, String)], name: &str) -> Vec<&'a str> {
    query
        .iter()
        .filter(|(k, _)| k == name)
        .map(|(_, v)| v.as_str())
        .collect()
}

mod session_middleware {
    use super::*;

    #[tokio::test]
    async fn another_server_that_still_renews_asks_to_try_again() {
        let mut app = App::new(false);
        app.log_in().await;
        let refuse = Arc::new(std::sync::atomic::AtomicBool::new(true));
        let config = app.auth.config().clone();
        app.auth = ZitadelAuth::builder(config)
            .http_client(Refusing(app.issuer.clone(), refuse))
            .clock(app.clock.clone())
            .build()
            .unwrap();
        // Just after the expiry of the token of the fake issuer.
        app.clock.advance(Duration::from_secs(3601));

        let answer = app.page().await;

        assert_eq!(answer.status(), 503);
        assert_eq!(answer.headers()["retry-after"], "5");
    }

    #[tokio::test]
    async fn the_caller_reaches_the_handler() {
        reaches_the_handler(true, "ada").await;
    }

    #[tokio::test]
    async fn hands_the_session_to_the_handler() {
        use http_body_util::BodyExt as _;
        let mut app = App::new(false);
        app.log_in().await;
        let mut service = app.auth.session_middleware().unwrap().layer(Holding);
        let request = app.request(Method::GET, "https://app.test/", String::new());
        let response = service.call(request).await.unwrap();
        let body = response.into_body().collect().await.unwrap().to_bytes();
        assert_eq!(body, "ada");
    }

    #[tokio::test]
    async fn a_cross_site_write_gets_no_caller() {
        use http_body_util::BodyExt as _;
        let mut app = App::new(false);
        app.log_in().await;
        let mut service = app.auth.session_middleware().unwrap().layer(Holding);
        let mut request = app.request(Method::POST, "https://app.test/", String::new());
        request.headers_mut().insert(
            "sec-fetch-site",
            http::HeaderValue::from_static("cross-site"),
        );
        let response = service.call(request).await.unwrap();
        let body = response.into_body().collect().await.unwrap().to_bytes();
        assert_eq!(body, "");
    }

    #[tokio::test]
    async fn no_caller_without_a_session() {
        reaches_the_handler(false, "").await;
    }

    #[tokio::test]
    async fn a_renewed_cookie_reaches_the_browser_next_to_other_cookies() {
        let mut app = App::new(false);
        app.log_in().await;
        let before = app.session().cloned();
        app.clock.advance(Duration::from_secs(3590));

        assert_eq!(app.page().await.status(), 200);

        assert_ne!(app.session().cloned(), before);
        assert_eq!(app.jar["csrf"], "1");
    }

    #[tokio::test]
    async fn a_refused_renewal_never_locks_the_user_out() {
        let mut app = App::new(false);
        app.log_in().await;
        let old = app.jar.clone();
        app.clock.advance(Duration::from_secs(3590));
        app.page().await;
        // Another server, without the cached tokens, sends the used refresh token.
        app.jar = old;
        app.clock.advance(Duration::from_secs(70));
        app.other_server();

        let response = app.page().await;

        assert_ne!(response.status(), 200);
        let login = app.route(Method::GET, "/auth/login", String::new()).await;
        assert_eq!(login.status(), 302);
    }

    #[tokio::test]
    async fn a_refused_renewal_clears_the_cookie_of_a_stored_session() {
        let mut app = App::new(true);
        let refuse = Arc::new(std::sync::atomic::AtomicBool::new(false));
        app.auth = ZitadelAuth::builder(app.auth.config().clone())
            .http_client(Refusing(app.issuer.clone(), Arc::clone(&refuse)))
            .clock(app.clock.clone())
            .session_store(ZitadelMemoryStore::default())
            .build()
            .unwrap();
        app.log_in().await;
        refuse.store(true, std::sync::atomic::Ordering::SeqCst);
        app.clock.advance(Duration::from_secs(3590));

        let response = app.page().await;

        assert_eq!(response.status(), 302);
        assert!(app.session().is_none());
    }

    /// A handler that ends the session cookie itself.
    #[derive(Clone)]
    struct Clearing;

    impl Service<http::Request<ZitadelBody>> for Clearing {
        type Response = Response;
        type Error = Infallible;
        type Future = std::future::Ready<std::result::Result<Response, Infallible>>;
        fn poll_ready(&mut self, _: &mut Context<'_>) -> Poll<std::result::Result<(), Infallible>> {
            Poll::Ready(Ok(()))
        }
        fn call(&mut self, _: http::Request<ZitadelBody>) -> Self::Future {
            let mut response = http::Response::new(ZitadelBody::empty());
            response.headers_mut().insert(
                http::header::SET_COOKIE,
                http::HeaderValue::from_static("__Host-zitadel-session=mine"),
            );
            std::future::ready(Ok(response))
        }
    }

    #[tokio::test]
    async fn a_cookie_of_the_handler_wins_by_its_name() {
        let mut app = App::new(false);
        app.log_in().await;
        app.clock.advance(Duration::from_secs(3590));
        let mut service = app.auth.session_middleware().unwrap().layer(Clearing);
        let request = app.request(Method::GET, "https://app.test/orders", String::new());

        let response = service.call(request).await.unwrap();

        let cookies = response.headers().get_all(http::header::SET_COOKIE);
        assert_eq!(cookies.iter().count(), 1);
    }
}

mod route_configuration {
    use super::*;

    #[tokio::test]
    async fn refuses_a_logout_of_another_site_of_the_same_domain() {
        assert_eq!(logout_with("sec-fetch-site", "cross-site").await, 403);
    }

    #[tokio::test]
    async fn a_logout_of_another_origin_is_refused() {
        assert_eq!(logout_with("origin", "https://evil.test").await, 403);
    }

    #[tokio::test]
    async fn a_logout_of_the_own_origin_passes() {
        assert_eq!(logout_with("origin", "https://app.test").await, 303);
        assert_eq!(logout_with("origin", "https://APP.test").await, 303);
        // The scheme is part of the origin of the redirect address.
        assert_eq!(logout_with("origin", "http://app.test").await, 403);
    }

    #[test]
    fn receivers_with_paths_of_their_own() {
        assert_eq!(build_error(&["/a", "/b"]), None);
    }

    #[test]
    fn a_receiver_path_with_a_pattern() {
        assert_eq!(build_error(&["/{x}"]), Some("config_invalid"));
    }

    #[test]
    fn a_receiver_at_the_root() {
        assert_eq!(build_error(&["/"]), Some("config_invalid"));
    }

    #[test]
    fn a_receiver_path_without_a_slash() {
        assert_eq!(build_error(&["a"]), Some("config_invalid"));
    }

    #[test]
    fn two_receivers_of_one_path() {
        assert_eq!(build_error(&["/a", "/a/"]), Some("config_invalid"));
    }

    #[tokio::test]
    async fn maps_a_bad_callback_to_400() {
        let mut app = App::new(false);
        let response = app
            .route(Method::GET, "/auth/callback?state=x", String::new())
            .await;
        assert_eq!(response.status(), 400);
    }

    #[tokio::test]
    async fn answers_a_refused_login_with_403() {
        let mut app = App::new(false);
        let start = app.route(Method::GET, "/auth/login", String::new()).await;
        let location = start.headers()[http::header::LOCATION].to_str().unwrap();
        let state = url::Url::parse(location)
            .unwrap()
            .query_pairs()
            .find_map(|(k, v)| (k == "state").then(|| v.into_owned()))
            .unwrap();
        let refused = app
            .route(
                Method::GET,
                &format!(
                    "/auth/callback?error=access_denied&iss=https%3A%2F%2Fissuer.test&state={state}"
                ),
                String::new(),
            )
            .await;
        assert_eq!(refused.status(), 403);
    }

    #[tokio::test]
    async fn passes_the_login_hint_on() {
        let query = login_query("/auth/login?login_hint=ada%40acme.test").await;
        assert_eq!(values(&query, "login_hint"), ["ada@acme.test"]);
    }

    #[tokio::test]
    async fn the_login_route_leaves_out_an_empty_hint() {
        let query = login_query("/auth/login?login_hint=").await;
        assert_eq!(values(&query, "login_hint").len(), 0);
    }

    #[tokio::test]
    async fn the_login_route_passes_the_first_resource() {
        let uri = "/auth/login?resource=https%3A%2F%2Fa.test&resource=https%3A%2F%2Fb.test";
        let query = login_query(uri).await;
        assert_eq!(values(&query, "resource"), ["https://a.test"]);
    }

    #[tokio::test]
    async fn an_invalid_resource_is_answered_with_the_code() {
        let mut app = App::new(false);
        let answer = app
            .route(Method::GET, "/auth/login?resource=nonsense", String::new())
            .await;
        assert_eq!(answer.status(), 400);
        assert_eq!(answer.headers()["cache-control"], "no-store");
    }

    #[tokio::test]
    async fn another_method_finds_no_route() {
        let mut app = App::new(false);
        for (method, uri) in [
            (Method::GET, "/auth/logout"),
            (Method::POST, "/auth/callback"),
            (Method::GET, "/auth/login/"),
        ] {
            let answer = app.route(method, uri, String::new()).await;
            assert_eq!(answer.status(), 404, "{uri}");
        }
    }

    #[test]
    fn no_routes_without_web_login() {
        invalid(without_web_login().routes());
    }

    #[test]
    fn no_logout_without_web_login() {
        invalid(without_web_login().logout());
    }

    #[test]
    fn no_sessions_without_web_login() {
        invalid(without_web_login().sessions());
    }

    #[test]
    fn no_session_middleware_without_web_login() {
        invalid(without_web_login().session_middleware());
    }

    #[test]
    fn no_login_guard_without_web_login() {
        assert!(without_web_login().guards().login().is_err());
    }

    #[tokio::test]
    async fn a_hosted_session_has_no_login_route() {
        has_no_route("/auth/login").await;
    }

    #[tokio::test]
    async fn a_hosted_session_sends_to_the_login_page() {
        let transport = crate::testkit::ZitadelScriptedTransport::default();
        let auth = hosted(&transport);
        let guard = auth.guards().login().unwrap();
        let request = http::Request::get("/orders")
            .header("accept", "text/html")
            .body(())
            .unwrap()
            .into_parts()
            .0;

        let found = guard
            .decide(crate::guard::ZitadelGuardRequest::new(request))
            .await;

        let crate::guard::ZitadelGuardResult::Redirect(redirect) = found else {
            panic!("{found:?}");
        };
        assert_eq!(redirect.location.to_string(), "/login?next=%2Forders");
        assert!(!auth.has_web_login());
        auth.ready().await.unwrap();
        assert_eq!(transport.requests().len(), 0);
    }

    #[tokio::test]
    async fn a_hosted_session_has_no_callback() {
        has_no_route("/auth/callback").await;
    }

    #[tokio::test]
    async fn a_hosted_session_proxies_the_exchange() {
        let transport = crate::testkit::ZitadelScriptedTransport::default();
        transport.answer(200, &serde_json::json!({"ok": true}));
        let request = http::Request::post("/__nextgen/api/v1/projects/p1/sessions/exchange")
            .header("sec-fetch-site", "same-origin")
            .body(ZitadelBody::empty())
            .unwrap();
        let routes = hosted(&transport).routes();
        let response = routes.unwrap().call(request).await.unwrap();
        assert_eq!(response.status(), 200);
        let requests = transport.requests();
        let (_, address, _) = requests.last().unwrap();
        assert_eq!(
            address,
            "https://zitadel.test/api/v1/projects/p1/sessions/exchange"
        );
    }

    #[tokio::test(start_paused = true)]
    async fn a_body_that_stalls_is_given_up_after_the_time_limit() {
        let transport = crate::testkit::ZitadelScriptedTransport::default();
        let request = http::Request::post("/__nextgen/api/v1/a")
            .body(ZitadelBody::new(Stalled))
            .unwrap();
        let routes = hosted(&transport).routes();
        let response = routes.unwrap().call(request).await.unwrap();
        assert_eq!(response.status(), 408);
        assert_eq!(transport.requests().len(), 0);
    }

    #[tokio::test]
    async fn a_logout_answer_with_another_state_is_refused() {
        let (mut app, _) = logging_out().await;
        let uri = "/auth/logout/callback?state=other";
        let forged = app.route(Method::GET, uri, String::new()).await;
        assert_eq!(forged.status(), 400);
    }

    #[tokio::test]
    async fn another_browser_does_not_finish_the_logout() {
        let (mut app, back) = logging_out().await;
        app.jar.clear();
        let elsewhere = app.route(Method::GET, &back, String::new()).await;
        assert_eq!(elsewhere.status(), 400);
    }

    #[tokio::test]
    async fn the_browser_that_started_a_logout_finishes_it() {
        let (mut app, back) = logging_out().await;
        let done = app.route(Method::GET, &back, String::new()).await;
        assert_eq!(done.status(), 303);
        assert!(!app.jar.contains_key("__Host-zitadel-logout"));
    }

    #[tokio::test]
    async fn logout_ends_the_session() {
        let mut app = App::new(false);
        app.log_in().await;

        let response = app.route(Method::POST, "/auth/logout", String::new()).await;

        assert_eq!(response.status(), 303);
        assert!(app.session().is_none());
        assert_ne!(app.issuer.revoked().len(), 0);
    }

    #[tokio::test]
    async fn a_logout_message_ends_a_stored_session_once() {
        let mut app = App::new(true);
        app.log_in().await;
        assert_eq!(app.page().await.status(), 200);
        let claims = json!({
            "iss": ZitadelFakeIssuer::ISSUER, "aud": "client", "sub": "ada", "jti": "1",
            "iat": 1_000_000, "exp": 1_000_120,
            "events": {"http://schemas.openid.net/event/backchannel-logout": {}}
        });
        let token = app.issuer.sign("logout+jwt", &claims).await;
        let message = format!("logout_token={token}");
        let uri = "/auth/backchannel-logout";

        let first = app.route(Method::POST, uri, message.clone()).await;
        let second = app.route(Method::POST, uri, message).await;

        assert_eq!(first.status(), 200);
        assert_eq!(second.status(), 400);
        assert_eq!(app.page().await.status(), 302);
    }
}

use crate::session::source_tests::{LIVE, OWN, SHARED, Zitadel};

async fn through(
    zitadel: &Zitadel,
    cookie: &str,
    target: &str,
    guarded: bool,
) -> http::Response<ZitadelBody> {
    let auth = zitadel.auth();
    let guard = auth.guards().login().unwrap();
    let request = http::Request::get(target)
        .header("host", "app.test")
        .header("accept", "text/html")
        .header("cookie", format!("{cookie}=tok"))
        .body(ZitadelBody::empty())
        .unwrap();
    let layer = auth.session_middleware().unwrap();
    if guarded {
        let inner = crate::guard::ZitadelGuardExt::into_layer(guard).layer(Page);
        run(layer.layer(inner), request).await
    } else {
        run(layer.layer(Page), request).await
    }
}

/// An empty page.
#[derive(Clone)]
struct Page;

impl<B: Send + 'static> tower_service::Service<http::Request<B>> for Page {
    type Response = http::Response<ZitadelBody>;
    type Error = Infallible;
    type Future = std::future::Ready<std::result::Result<Self::Response, Infallible>>;

    fn poll_ready(
        &mut self,
        _: &mut std::task::Context<'_>,
    ) -> std::task::Poll<std::result::Result<(), Infallible>> {
        std::task::Poll::Ready(Ok(()))
    }

    fn call(&mut self, _: http::Request<B>) -> Self::Future {
        std::future::ready(Ok(http::Response::new(ZitadelBody::empty())))
    }
}

async fn run<S>(mut service: S, request: http::Request<ZitadelBody>) -> S::Response
where
    S: tower_service::Service<http::Request<ZitadelBody>, Error = Infallible>,
{
    std::future::poll_fn(|cx| service.poll_ready(cx))
        .await
        .unwrap();
    service.call(request).await.unwrap()
}

#[tokio::test]
async fn a_public_page_renders_without_a_verdict() {
    let zitadel = Zitadel::answering(500, "{}");

    let response = through(&zitadel, OWN, "/", false).await;

    assert_eq!(response.status(), 200);
    assert!(!response.headers().contains_key("set-cookie"));
}

#[tokio::test]
async fn a_guard_behind_the_middleware_asks_once() {
    for (status, wanted) in [(200, 200), (401, 302), (500, 503)] {
        let body = LIVE;
        let zitadel = Zitadel::answering(status, body);

        let response = through(&zitadel, OWN, "/a", true).await;

        assert_eq!(response.status(), wanted);
        assert_eq!(zitadel.calls().len(), 1, "{status}");
        if status == 401 {
            assert_eq!(response.headers()["cache-control"], "private, no-store");
        }
    }
}

#[tokio::test]
async fn a_copied_session_is_not_cached() {
    let zitadel = Zitadel::live();

    let response = through(&zitadel, SHARED, "/", false).await;

    assert!(response.headers().contains_key("set-cookie"));
    assert_eq!(response.headers()["cache-control"], "private, no-store");
}

#[tokio::test]
async fn sets_the_cookie_once_guarded_or_not() {
    for guarded in [false, true] {
        let zitadel = Zitadel::live();

        let response = through(&zitadel, SHARED, "/", guarded).await;

        let cookies = response.headers().get_all(http::header::SET_COOKIE);
        assert_eq!(cookies.iter().count(), 1, "{guarded}");
        assert_eq!(
            response.headers()["cache-control"],
            "private, no-store",
            "{guarded}"
        );
    }
}

#[test]
fn adds_each_cookie() {
    let cookies = vec![
        http::HeaderValue::from_static("a=1"),
        http::HeaderValue::from_static("b=2"),
    ];
    let response = with_cookies(ZitadelRefuse::from(ZitadelAuthError::TryAgain), cookies);
    let values: Vec<_> = response
        .headers()
        .get_all(http::header::SET_COOKIE)
        .iter()
        .map(|v| v.to_str().unwrap())
        .collect();
    assert_eq!(values, ["a=1", "b=2"]);
}

#[tokio::test]
async fn the_proxied_calls_are_not_probed() {
    for target in [
        "/__nextgen/api/v1/x",
        "/.well-known/oauth-authorization-server/__nextgen/oauth/abc",
        "/auth/logout",
    ] {
        let zitadel = Zitadel::live();

        through(&zitadel, OWN, target, false).await;

        assert!(zitadel.calls().is_empty(), "{target}");
    }
}

#[tokio::test]
async fn refuses_two_instances_that_find_different_callers() {
    use crate::dialect::ZitadelDialect as _;
    let mut app = App::new(false);
    app.log_in().await;
    let claims = json!({"sub": "bob", "sid": "s"});
    let claims = claims.as_object().cloned().unwrap_or_default();
    let bob = crate::dialect::ZitadelV5Dialect
        .principal(&claims.into())
        .unwrap();
    let mut request = app.request(Method::GET, "https://app.test/", String::new());
    request.extensions_mut().insert(bob.clone());
    request
        .extensions_mut()
        .insert(crate::guard::Approved(bob, None));
    let mut service = app.auth.session_middleware().unwrap().layer(Who);

    let response = service.call(request).await.unwrap();

    assert_eq!(response.status(), 403);
}

fn another_instance(app: &App) -> ZitadelAuth {
    let secret = "o".repeat(32);
    let variables = [
        ("ZITADEL_ISSUER", ZitadelFakeIssuer::ISSUER),
        ("ZITADEL_CLIENT_ID", "client"),
        ("ZITADEL_REDIRECT_URL", "https://app.test/auth/callback"),
        ("ZITADEL_SECRET", &secret),
        ("ZITADEL_SESSION_IDLE", "86400"),
        ("ZITADEL_SESSION_MAX", "86400"),
    ]
    .map(|(k, v)| (k.into(), v.into()));
    ZitadelAuth::builder(ZitadelAuthConfig::from_env(variables).unwrap())
        .http_client(app.issuer.clone())
        .clock(app.clock.clone())
        .build()
        .unwrap()
}

const API: &str = "https://api.example.com";

fn api(auth: &ZitadelAuth) -> Arc<dyn ZitadelGuard> {
    Arc::new(auth.resource(API.parse().unwrap()).guard())
}

async fn bearer(app: &App) -> String {
    let bob = ZitadelFakeUser::new("bob");
    format!("Bearer {}", app.issuer.access_token(&bob, API, 300).await)
}

async fn status_of<S>(app: &App, mut service: S) -> u16
where
    S: Service<http::Request<ZitadelBody>, Response = Response, Error = Infallible>,
{
    let mut request = app.request(Method::GET, "https://app.test/orders", String::new());
    let token = bearer(app).await.parse().unwrap();
    request
        .headers_mut()
        .insert(http::header::AUTHORIZATION, token);
    service.call(request).await.unwrap().status().as_u16()
}

#[tokio::test]
async fn ignores_a_session_of_another_user_behind_the_guards_of_two_instances() {
    let mut app = App::new(false);
    app.log_in().await;
    let other = another_instance(&app);
    let session = app.auth.session_middleware().unwrap().layer(Who);
    let second = api(&other).into_layer().layer(session);
    let service = api(&app.auth).into_layer().layer(second);

    assert_eq!(status_of(&app, service).await, 200);
}

#[tokio::test]
async fn does_not_use_the_cookie_of_a_login_guard_next_to_a_valid_token() {
    let mut app = App::new(false);
    app.log_in().await;
    let login = app.auth.guards().login().unwrap();
    let mut service = login
        .into_layer()
        .layer(app.auth.session_middleware().unwrap().layer(Who));
    let mut request = app.request(Method::GET, "https://app.test/orders", String::new());
    let token = bearer(&app).await.parse().unwrap();
    request
        .headers_mut()
        .insert(http::header::AUTHORIZATION, token);
    let response = service.call(request).await.unwrap();

    assert_eq!(response.status(), StatusCode::UNAUTHORIZED);
}

#[tokio::test]
async fn refuses_a_bad_token_next_to_a_good_cookie() {
    let mut app = App::new(false);
    app.log_in().await;
    let login = app.auth.guards().login().unwrap();
    let mut service = login
        .into_layer()
        .layer(app.auth.session_middleware().unwrap().layer(Who));
    let mut request = app.request(Method::GET, "https://app.test/orders", String::new());
    request.headers_mut().insert(
        http::header::AUTHORIZATION,
        "Bearer nonsense".parse().unwrap(),
    );
    let response = service.call(request).await.unwrap();

    assert_eq!(response.status(), StatusCode::UNAUTHORIZED);
}

#[tokio::test]
async fn hands_the_handler_the_token_caller_instead_of_a_session_without_a_principal() {
    let mut app = App::new(false);
    app.log_in().await;
    app.auth = ZitadelAuth::builder(app.auth.config().clone())
        .http_client(Failing(app.issuer.clone(), 500))
        .clock(app.clock.clone())
        .build()
        .unwrap();
    app.clock.advance(Duration::from_secs(3700));
    let resource = api(&app.auth).into_layer().layer(Who);
    let service = app.auth.session_middleware().unwrap().layer(resource);

    assert_eq!(status_of(&app, service).await, 200);
}

#[tokio::test]
async fn hands_the_handler_the_token_caller_next_to_a_session_of_another_user() {
    use http_body_util::BodyExt as _;
    let mut app = App::new(false);
    app.log_in().await;
    let session = app.auth.session_middleware().unwrap().layer(Who);
    let mut service = api(&app.auth).into_layer().layer(session);
    let mut request = app.request(Method::GET, "https://app.test/orders", String::new());
    let token = bearer(&app).await.parse().unwrap();
    request
        .headers_mut()
        .insert(http::header::AUTHORIZATION, token);

    let response = service.call(request).await.unwrap();

    let body = response.into_body().collect().await.unwrap().to_bytes();
    assert_eq!(body, "bob");
}

#[tokio::test]
async fn does_not_expose_the_first_session_to_another_instance_behind_all_guards() {
    use http_body_util::BodyExt as _;
    let mut app = App::new(false);
    app.log_in().await;
    let other = another_instance(&app);
    let guest: Arc<dyn ZitadelGuard> = Arc::new(other.guards().signed_out("/home").unwrap());
    let login: Arc<dyn ZitadelGuard> = Arc::new(app.auth.guards().login().unwrap());
    let all: Arc<dyn ZitadelGuard> = Arc::new(ZitadelAllGuards::new([guest, login]).unwrap());
    let mut service = all
        .into_layer()
        .layer(other.session_middleware().unwrap().layer(Seen));
    let request = app.request(Method::GET, "https://app.test/orders", String::new());

    let response = service.call(request).await.unwrap();

    let body = response.into_body().collect().await.unwrap().to_bytes();
    assert_eq!(body, "false,false");
}

#[tokio::test]
async fn refuses_a_token_of_another_user_behind_the_session_middleware_of_another_instance() {
    let mut app = App::new(false);
    app.log_in().await;
    let other = another_instance(&app);
    let resource = api(&other).into_layer().layer(Who);
    let session = other.session_middleware().unwrap().layer(resource);
    let login: Arc<dyn ZitadelGuard> = Arc::new(app.auth.guards().login().unwrap());
    let service = login.into_layer().layer(session);

    assert_eq!(status_of(&app, service).await, 401);
}

#[tokio::test]
async fn does_not_take_the_caller_of_this_one() {
    use http_body_util::BodyExt as _;
    let mut app = App::new(false);
    app.log_in().await;
    let secret = "o".repeat(32);
    let variables = [
        ("ZITADEL_ISSUER", ZitadelFakeIssuer::ISSUER),
        ("ZITADEL_CLIENT_ID", "client"),
        ("ZITADEL_REDIRECT_URL", "https://app.test/auth/callback"),
        ("ZITADEL_SECRET", &secret),
        ("ZITADEL_SESSION_IDLE", "86400"),
        ("ZITADEL_SESSION_MAX", "86400"),
    ]
    .map(|(k, v)| (k.into(), v.into()));
    let other = ZitadelAuth::builder(ZitadelAuthConfig::from_env(variables).unwrap())
        .http_client(app.issuer.clone())
        .clock(app.clock.clone())
        .build()
        .unwrap();
    let login: Arc<dyn ZitadelGuard> = Arc::new(app.auth.guards().login().unwrap());
    let all = ZitadelAllGuards::new([Arc::clone(&login), Arc::clone(&login)]).unwrap();
    let guards: [Arc<dyn ZitadelGuard>; 2] = [login, Arc::new(all)];
    for guard in guards {
        let inner = other.session_middleware().unwrap().layer(Seen);
        let mut service = guard.into_layer().layer(inner);
        let request = app.request(Method::GET, "https://app.test/orders", String::new());

        let response = service.call(request).await.unwrap();

        let body = response.into_body().collect().await.unwrap().to_bytes();
        assert_eq!(body, "false,false");
    }
}
