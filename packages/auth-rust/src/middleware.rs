//! The session middleware and the handler of the login routes.

use std::convert::Infallible;
use std::future::Future;
use std::pin::Pin;
use std::sync::Arc;
use std::task::{Context, Poll};

use bytes::Bytes;
use http::{Method, StatusCode};

use crate::failure::{Result, ZitadelAuthError};
use crate::guard::ZitadelRefuse;
use crate::hosted::{PROXY_PATH, ZitadelHostedProxy};
use crate::identifier::{ZitadelResourceUrl, ZitadelTeamId};
use crate::login::{ZitadelLogin, ZitadelLoginStartOptions, ZitadelRedirect};
use crate::logout::{ZitadelLogout, ZitadelLogoutReceiver, ZitadelLogoutStartOptions};
use crate::port::{BoxError, ZitadelBody, read_limited};
use crate::session::ZitadelSessions;

type Answer = Pin<
    Box<dyn Future<Output = std::result::Result<http::Response<ZitadelBody>, Infallible>> + Send>,
>;

/// Loads and renews the session before the handler runs, and puts it into the extensions.
#[derive(Clone)]
pub struct ZitadelSessionMiddleware {
    sessions: ZitadelSessions,
}

impl ZitadelSessionMiddleware {
    /// Uses these sessions.
    pub fn new(sessions: ZitadelSessions) -> Self {
        Self { sessions }
    }
}

impl<S> tower_layer::Layer<S> for ZitadelSessionMiddleware {
    type Service = ZitadelSessionService<S>;

    fn layer(&self, inner: S) -> Self::Service {
        ZitadelSessionService {
            sessions: self.sessions.clone(),
            inner,
        }
    }
}

/// A service behind the session middleware.
#[derive(Clone)]
pub struct ZitadelSessionService<S> {
    sessions: ZitadelSessions,
    inner: S,
}

impl<S, B, R> tower_service::Service<http::Request<B>> for ZitadelSessionService<S>
where
    S: tower_service::Service<http::Request<B>, Response = http::Response<R>>,
    S: Clone + Send + 'static,
    S::Error: Into<Infallible>,
    S::Future: Send,
    B: Send + 'static,
    R: http_body::Body<Data = Bytes> + Send + 'static,
    R::Error: Into<BoxError>,
{
    type Response = http::Response<ZitadelBody>;
    type Error = Infallible;
    type Future = Answer;

    fn poll_ready(&mut self, cx: &mut Context<'_>) -> Poll<std::result::Result<(), Infallible>> {
        self.inner.poll_ready(cx).map_err(Into::into)
    }

    fn call(&mut self, request: http::Request<B>) -> Self::Future {
        let sessions = self.sessions.clone();
        let clone = self.inner.clone();
        let mut inner = std::mem::replace(&mut self.inner, clone);
        Box::pin(async move {
            let (mut parts, body) = request.into_parts();
            let proxied = parts.uri.path().starts_with(PROXY_PATH);
            let opened = if proxied || sessions.is_route(parts.uri.path()) {
                Ok(None)
            } else {
                sessions.open(&parts).await
            };
            let cookies = match opened {
                Ok(Some(renewed)) => {
                    parts.extensions.insert(renewed.session);
                    renewed.cookies
                }
                // The session has ended: the guard sends the user to the login.
                Ok(None) | Err(ZitadelAuthError::RenewalRefused) => Vec::new(),
                Err(error) => return Ok(ZitadelRefuse::from(error).into_response()),
            };
            let mut response = inner
                .call(http::Request::from_parts(parts, body))
                .await
                .map_err(Into::into)?;
            // A handler that wrote the session itself, such as at logout, wins.
            let own = ZitadelSessions::writes_cookie(
                response
                    .headers()
                    .get_all(http::header::SET_COOKIE)
                    .iter()
                    .map(http::HeaderValue::as_bytes),
            );
            if !own {
                for cookie in cookies {
                    response
                        .headers_mut()
                        .append(http::header::SET_COOKIE, cookie);
                }
            }
            Ok(response.map(ZitadelBody::new))
        })
    }
}

pub(crate) struct Routes {
    pub login: ZitadelLogin,
    pub logout: ZitadelLogout,
    /// The path of the callback address.
    pub callback: String,
    /// The path below which the other routes live, ending with `/`.
    pub base: String,
    pub receivers: Vec<(String, Arc<dyn ZitadelLogoutReceiver>)>,
    /// With a hosted session the web components log in, so there is no login route.
    pub proxy: Option<ZitadelHostedProxy>,
}

/// Serves login, callback, logout and the logout messages. It is a `tower` service
/// that can be mounted below a path, such as with axum `nest_service`.
#[derive(Clone)]
pub struct ZitadelRouteHandler {
    routes: Arc<Routes>,
}

impl ZitadelRouteHandler {
    /// The largest body of a logout message.
    const MESSAGE_LIMIT: usize = 1024 * 1024;

    pub(crate) fn new(routes: Routes) -> Self {
        Self {
            routes: Arc::new(routes),
        }
    }

    /// The name of the route that a path asks for. A mount can strip the prefix.
    fn route<'a>(&'a self, path: &'a str) -> &'a str {
        let base = self.routes.base.trim_end_matches('/');
        let rest = path.strip_prefix(base).unwrap_or(path);
        rest.trim_matches('/')
    }

    async fn handle<B>(&self, request: http::Request<B>) -> Result<http::Response<ZitadelBody>>
    where
        B: http_body::Body<Data = Bytes> + Send + 'static,
        B::Error: Into<BoxError>,
    {
        let path = request.uri().path().to_owned();
        if let Some(proxy) = &self.routes.proxy
            && path.starts_with(PROXY_PATH)
        {
            let (parts, body) = request.into_parts();
            let Ok(body) = read_limited(body, ZitadelHostedProxy::BODY_LIMIT).await else {
                return Ok(status(StatusCode::PAYLOAD_TOO_LARGE));
            };
            return Ok(proxy.handle(parts, body).await.map(ZitadelBody::from));
        }
        let route = self.route(&path);
        let method = request.method().clone();
        let callback = self.route(&self.routes.callback);
        let login = self.routes.proxy.is_none();
        if !login && (route == callback || route == "login") {
            return Ok(status(StatusCode::NOT_FOUND));
        }
        if route == callback && matches!(method, Method::GET | Method::POST) {
            let result = self.routes.login.finish(request).await?;
            let redirect = ZitadelRedirect {
                location: result.return_to,
                cookies: result.cookies,
            };
            return Ok(redirect.into());
        }
        if let Some((_, receiver)) = self.routes.receivers.iter().find(|(p, _)| p == route) {
            let receiver = Arc::clone(receiver);
            let (parts, body) = request.into_parts();
            let body = read_limited(body, Self::MESSAGE_LIMIT).await?;
            let response = receiver
                .receive(http::Request::from_parts(parts, body))
                .await;
            return Ok(response.map(ZitadelBody::from));
        }
        match (route, &method) {
            ("login", &Method::GET) => {
                let parts = request.into_parts().0;
                let mut options = ZitadelLoginStartOptions::new();
                if let Some(path) = query(&parts, "return_to") {
                    options = options.return_to(path);
                }
                if let Some(team) =
                    query(&parts, "team").and_then(|t| t.parse::<ZitadelTeamId>().ok())
                {
                    options = options.team(team);
                }
                // The login server decides which APIs the application can ask for.
                if let Some(resource) =
                    query(&parts, "resource").and_then(|r| r.parse::<ZitadelResourceUrl>().ok())
                {
                    options = options.resource(resource);
                }
                Ok(self.routes.login.start_for(&parts, options).await?.found())
            }
            // Logout changes state, so a link from another site cannot do it.
            ("logout", &Method::POST) => {
                let parts = request.into_parts().0;
                if cross_site(&parts) {
                    return Ok(status(StatusCode::FORBIDDEN));
                }
                let options = ZitadelLogoutStartOptions::new().revoke_tokens();
                Ok(self.routes.logout.start(&parts, options).await?.into())
            }
            ("logout/callback", &Method::GET) => {
                let parts = request.into_parts().0;
                Ok(self.routes.logout.finish(&parts)?.into())
            }
            ("login" | "logout" | "logout/callback", _) => {
                Ok(status(StatusCode::METHOD_NOT_ALLOWED))
            }
            _ => Ok(status(StatusCode::NOT_FOUND)),
        }
    }
}

fn query(parts: &http::request::Parts, name: &str) -> Option<String> {
    url::form_urlencoded::parse(parts.uri.query().unwrap_or_default().as_bytes())
        .find_map(|(k, v)| (k == name).then(|| v.into_owned()))
}

/// True when the browser says that another site sent the request.
fn cross_site(parts: &http::request::Parts) -> bool {
    parts
        .headers
        .get("sec-fetch-site")
        .is_some_and(|v| v == "cross-site")
}

fn status(code: StatusCode) -> http::Response<ZitadelBody> {
    let mut response = http::Response::new(ZitadelBody::empty());
    *response.status_mut() = code;
    response
}

impl<B> tower_service::Service<http::Request<B>> for ZitadelRouteHandler
where
    B: http_body::Body<Data = Bytes> + Send + 'static,
    B::Error: Into<BoxError>,
{
    type Response = http::Response<ZitadelBody>;
    type Error = Infallible;
    type Future = Answer;

    fn poll_ready(&mut self, _: &mut Context<'_>) -> Poll<std::result::Result<(), Infallible>> {
        Poll::Ready(Ok(()))
    }

    fn call(&mut self, request: http::Request<B>) -> Self::Future {
        let handler = self.clone();
        Box::pin(async move {
            Ok(handler
                .handle(request)
                .await
                .unwrap_or_else(|error| ZitadelRefuse::from(error).into_response()))
        })
    }
}

#[cfg(test)]
#[cfg(feature = "tokio")]
pub(crate) mod tests {
    use std::time::Duration;

    use serde_json::json;
    use tower_layer::Layer;
    use tower_service::Service;

    use super::*;
    use crate::auth::ZitadelAuth;
    use crate::config::ZitadelAuthConfig;
    use crate::guard::ZitadelGuardExt;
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
    async fn only_the_browser_that_started_a_logout_finishes_it() {
        let mut app = App::new(false);
        app.log_in().await;
        let out = app.route(Method::POST, "/auth/logout", String::new()).await;
        let location = out.headers()[http::header::LOCATION].to_str().unwrap();
        let state = url::Url::parse(location)
            .unwrap()
            .query_pairs()
            .find_map(|(k, v)| (k == "state").then(|| v.into_owned()))
            .unwrap();
        let cookies = app.jar.clone();
        let back = format!("/auth/logout/callback?state={state}");

        let forged = app
            .route(
                Method::GET,
                "/auth/logout/callback?state=other",
                String::new(),
            )
            .await;
        assert_eq!(forged.status(), 400);
        app.jar.clear();
        let elsewhere = app.route(Method::GET, &back, String::new()).await;
        assert_eq!(elsewhere.status(), 400);
        app.jar = cookies;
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

    #[tokio::test]
    async fn a_hosted_session_has_a_proxy_and_no_login_route() {
        use crate::testkit::ZitadelScriptedTransport;
        let transport = ZitadelScriptedTransport::default();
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
        let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(variables).unwrap())
            .http_client(transport.clone())
            .clock(clock)
            .session_source(hosted)
            .build()
            .unwrap();
        let routes = auth.routes().unwrap();
        for (path, status) in [("/auth/login", 404), ("/auth/callback", 404)] {
            let request = http::Request::get(path).body(ZitadelBody::empty()).unwrap();
            let response = routes.clone().call(request).await.unwrap();
            assert_eq!(response.status(), status, "{path}");
        }
        transport.answer(200, &serde_json::json!({"ok": true}));
        let request = http::Request::post("/__nextgen/api/v1/projects/p1/sessions/exchange")
            .header("sec-fetch-site", "same-origin")
            .body(ZitadelBody::empty())
            .unwrap();
        let response = routes.clone().call(request).await.unwrap();
        assert_eq!(response.status(), 200);
        let requests = transport.requests();
        let (_, address, _) = requests.last().unwrap();
        assert_eq!(
            address,
            "https://zitadel.test/api/v1/projects/p1/sessions/exchange"
        );
    }

    #[tokio::test]
    async fn the_web_methods_fail_without_web_login() {
        let variables = [
            ("ZITADEL_ISSUER", "https://zitadel.test"),
            ("ZITADEL_CLIENT_ID", "client"),
        ]
        .map(|(k, v)| (k.into(), v.into()));
        let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(variables).unwrap())
            .build()
            .unwrap();
        let code = |e: ZitadelAuthError| e.code().as_str();
        assert_eq!(auth.routes().err().map(code), Some("config_invalid"));
        assert_eq!(auth.logout().err().map(code), Some("config_invalid"));
        assert_eq!(auth.sessions().err().map(code), Some("config_invalid"));
        assert_eq!(
            auth.session_middleware().err().map(code),
            Some("config_invalid")
        );
        assert!(auth.guards().login().is_err());
    }
}
