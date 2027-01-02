use crate::dialect::{ZitadelDialect, ZitadelPrincipal, ZitadelV5Dialect};
use crate::failure::{Result, ZitadelAuthError};
use crate::guard::{
    Approved, ZitadelProceed, ZitadelRefuse, another_than_earlier, keep_session_caller, owner_of,
};
use crate::identifier::{ZitadelResourceUrl, ZitadelTeamId};
use crate::login::{ZitadelLogin, ZitadelLoginStartOptions, ZitadelRedirect};
use crate::logout::{ZitadelLogout, ZitadelLogoutReceiver, ZitadelLogoutStartOptions};
use crate::port::{BoxError, ZitadelBody, read_limited};
use crate::proxy::{PROXY_PATH, ZitadelHostedProxy};
use crate::session::{ZitadelSessions, ZitadelUserSession};
use bytes::Bytes;
use http::{Method, StatusCode};
use std::convert::Infallible;
use std::future::Future;
use std::pin::Pin;
use std::sync::Arc;
use std::task::{Context, Poll};

type Answer = Pin<
    Box<dyn Future<Output = std::result::Result<http::Response<ZitadelBody>, Infallible>> + Send>,
>;

/// Loads and renews the session before the handler runs, and puts it into the extensions.
#[derive(Clone)]
pub struct ZitadelSessionMiddleware {
    sessions: ZitadelSessions,
    dialect: Arc<dyn ZitadelDialect>,
}

impl ZitadelSessionMiddleware {
    /// Uses these sessions. The caller is read as Nextgen writes it.
    pub fn new(sessions: ZitadelSessions) -> Self {
        Self {
            sessions,
            dialect: Arc::new(ZitadelV5Dialect),
        }
    }

    /// Reads the caller of a session with this dialect.
    #[must_use]
    pub fn dialect(mut self, dialect: Arc<dyn ZitadelDialect>) -> Self {
        self.dialect = dialect;
        self
    }
}

impl<S> tower_layer::Layer<S> for ZitadelSessionMiddleware {
    type Service = ZitadelSessionService<S>;

    fn layer(&self, inner: S) -> Self::Service {
        ZitadelSessionService {
            sessions: self.sessions.clone(),
            dialect: Arc::clone(&self.dialect),
            inner,
        }
    }
}

/// A service behind the session middleware.
#[derive(Clone)]
pub struct ZitadelSessionService<S> {
    sessions: ZitadelSessions,
    dialect: Arc<dyn ZitadelDialect>,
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
        let dialect = Arc::clone(&self.dialect);
        let clone = self.inner.clone();
        let mut inner = std::mem::replace(&mut self.inner, clone);
        Box::pin(async move {
            let (mut parts, body) = request.into_parts();
            let proxied = parts.uri.path().starts_with(PROXY_PATH);
            let skipped = proxied || sessions.is_route(parts.uri.path());
            let safe = matches!(parts.method, Method::GET | Method::HEAD | Method::OPTIONS);
            let origin = sessions.hosted().map(|hosted| hosted.origin(&parts));
            let crossed = !skipped && !safe && cross_site(&parts, origin.as_ref());
            let opened = if skipped || crossed {
                Ok((None, Vec::new()))
            } else {
                sessions.fresh(&parts).await
            };
            if !skipped && !crossed {
                sessions.checked(&mut parts.extensions, opened.as_ref().err().cloned());
            }
            let own = owner_of(dialect.as_ref());
            let approved = parts.extensions.get::<Approved>();
            if !skipped && approved.is_some_and(|a| a.1.is_some_and(|o| o != own)) {
                parts.extensions.remove::<ZitadelPrincipal>();
                parts.extensions.remove::<ZitadelUserSession>();
            }
            let cookies = match opened {
                Ok((Some(renewed), _)) => {
                    let token = renewed.session.access_token();
                    let found = token
                        .as_ref()
                        .ok()
                        .and_then(|_| renewed.session.principal(dialect.as_ref()).ok());
                    let checked = ZitadelProceed {
                        principal: found.clone(),
                        session: Some(renewed.session.clone()),
                        ..ZitadelProceed::default()
                    };
                    let another = another_than_earlier(&parts.extensions, &checked);
                    // In the minute after expiry another server can still be renewing.
                    let refused = if matches!(token, Err(ZitadelAuthError::TryAgain)) {
                        Some(ZitadelRefuse::from(ZitadelAuthError::TryAgain))
                    } else {
                        another
                    };
                    if let Some(refuse) = refused {
                        let refuse = with_cookies(refuse, renewed.cookies);
                        return Ok(refuse);
                    }
                    let user = &renewed.session.user_id;
                    keep_session_caller(&mut parts.extensions, found, user, own);
                    parts.extensions.insert(renewed.session);
                    renewed.cookies
                }
                // The session has ended: the guard sends the user to the login.
                Ok((None, cleared)) => cleared,
                Err(ZitadelAuthError::RenewalRefused) => Vec::new(),
                // A public page still renders. A guard answers 503.
                Err(ZitadelAuthError::ServerUnavailable { .. }) if sessions.is_hosted() => {
                    Vec::new()
                }
                Err(error) => return Ok(ZitadelRefuse::from(error).into_response()),
            };
            let mut response = inner
                .call(http::Request::from_parts(parts, body))
                .await
                .map_err(Into::into)?;
            // A cookie that the handler wrote itself, such as at logout, wins by its name.
            let name = |c: &http::HeaderValue| {
                c.as_bytes()
                    .split(|b| *b == b'=')
                    .next()
                    .map(<[u8]>::to_vec)
            };
            let own: Vec<_> = response
                .headers()
                .get_all(http::header::SET_COOKIE)
                .iter()
                .map(name)
                .collect();
            let mut cookies = cookies;
            cookies.retain(|c| !own.contains(&name(c)));
            if !cookies.is_empty() {
                crate::proxy::private(response.headers_mut());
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

/// A refusal that still carries the renewed session cookies.
fn with_cookies(
    refuse: ZitadelRefuse,
    cookies: Vec<http::HeaderValue>,
) -> http::Response<ZitadelBody> {
    let mut response = refuse.into_response();
    if !cookies.is_empty() {
        crate::proxy::private(response.headers_mut());
    }
    for cookie in cookies {
        response
            .headers_mut()
            .append(http::header::SET_COOKIE, cookie);
    }
    response
}

/// A receiver path is a plain path below the login routes, and each one has one receiver.
pub(crate) fn check_receivers(
    receivers: &[(String, Arc<dyn ZitadelLogoutReceiver>)],
) -> Result<()> {
    let mut seen = std::collections::HashSet::new();
    let plain = receivers.iter().all(|(path, _)| {
        !path.is_empty() && !path.contains(['{', '}', '?', '#']) && seen.insert(path)
    });
    if plain {
        Ok(())
    } else {
        Err(ZitadelAuthError::config_invalid("logout_receiver"))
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
    pub(crate) const MESSAGE_LIMIT: usize = 1024 * 1024;

    pub(crate) fn new(routes: Routes) -> Self {
        Self {
            routes: Arc::new(routes),
        }
    }

    /// The path that the routes are served under, such as `/auth/`. A request outside it is not
    /// one of the routes.
    pub fn base(&self) -> &str {
        &self.routes.base
    }

    /// The name of the route that a path asks for. A mount can strip the prefix.
    fn route<'a>(&'a self, path: &'a str) -> &'a str {
        path.strip_prefix(&self.routes.base)
            .or_else(|| path.strip_prefix('/'))
            .unwrap_or(path)
    }

    async fn handle<B>(&self, request: http::Request<B>) -> Result<http::Response<ZitadelBody>>
    where
        B: http_body::Body<Data = Bytes> + Send + 'static,
        B::Error: Into<BoxError>,
    {
        let path = request.uri().path().to_owned();
        if let Some(proxy) = &self.routes.proxy
            && ZitadelHostedProxy::serves(&path)
        {
            let (parts, body) = request.into_parts();
            let read = read_limited(body, ZitadelHostedProxy::BODY_LIMIT);
            let Ok(read) = proxy.limit(read).await else {
                return Ok(status(StatusCode::REQUEST_TIMEOUT));
            };
            let Ok(body) = read else {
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
        if route == callback && method == Method::GET {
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
            let Ok(body) = read_limited(body, Self::MESSAGE_LIMIT).await else {
                return Ok(failed(StatusCode::BAD_REQUEST, ""));
            };
            let response = receiver
                .receive(http::Request::from_parts(parts, body))
                .await;
            return Ok(response.map(ZitadelBody::from));
        }
        match (route, &method) {
            ("login", &Method::GET) => {
                let parts = request.into_parts().0;
                let mut options = ZitadelLoginStartOptions::new();
                if let Some(hint) = query(&parts, "login_hint").filter(|h| !h.is_empty()) {
                    options = options.login_hint(hint);
                }
                if let Some(path) = query(&parts, "return_to") {
                    options = options.return_to(path);
                }
                if let Some(team) =
                    query(&parts, "team").and_then(|t| t.parse::<ZitadelTeamId>().ok())
                {
                    options = options.team(team);
                }
                // The login server decides which APIs the application can ask for.
                if let Some(value) = query(&parts, "resource") {
                    let Ok(resource) = value.parse::<ZitadelResourceUrl>() else {
                        return Ok(failed(StatusCode::BAD_REQUEST, "config_invalid"));
                    };
                    options = options.resource(resource);
                }
                Ok(self.routes.login.start_for(&parts, options).await?.found())
            }
            // Logout changes state, so a link from another site cannot do it.
            ("logout", &Method::POST) => {
                let parts = request.into_parts().0;
                if self.routes.logout.cross_site(&parts) {
                    return Ok(status(StatusCode::FORBIDDEN));
                }
                let mut options = ZitadelLogoutStartOptions::new().revoke_tokens();
                if let Some(target) = query(&parts, "return_to") {
                    options = options.return_to(target);
                }
                Ok(self.routes.logout.start(&parts, options).await?.into())
            }
            ("logout/callback", &Method::GET) if login => {
                let parts = request.into_parts().0;
                Ok(self.routes.logout.finish(&parts)?.into())
            }
            _ => Ok(status(StatusCode::NOT_FOUND)),
        }
    }
}

fn query(parts: &http::request::Parts, name: &str) -> Option<String> {
    url::form_urlencoded::parse(parts.uri.query().unwrap_or_default().as_bytes())
        .find_map(|(k, v)| (k == name).then(|| v.into_owned()))
}

/// What `Sec-Fetch-Site` says, when the browser sends it.
pub(crate) fn fetch_site(parts: &http::request::Parts) -> Option<bool> {
    let site = parts
        .headers
        .get("sec-fetch-site")
        .filter(|v| !v.is_empty())?;
    Some(site == "same-origin" || site == "none")
}

pub(crate) fn sent_origin(parts: &http::request::Parts) -> Option<&str> {
    let origin = parts.headers.get(http::header::ORIGIN)?;
    (!origin.is_empty()).then(|| origin.to_str().unwrap_or_default())
}

/// True when the origin names this host. A host name has no case.
pub(crate) fn same_host(origin: &str, host: &str) -> bool {
    let Ok(origin) = url::Url::parse(origin) else {
        return false;
    };
    url::Url::parse(&format!("{}://{host}", origin.scheme())).is_ok_and(|own| {
        origin.host().is_some()
            && own.host() == origin.host()
            && own.port_or_known_default() == origin.port_or_known_default()
    })
}

/// True when the browser says that another origin sent the request. A browser without
/// `Sec-Fetch-Site` names the origin, whose host must be the one of the application.
pub(crate) fn cross_site(parts: &http::request::Parts, application: Option<&url::Url>) -> bool {
    if let Some(own) = fetch_site(parts) {
        return !own;
    }
    let Some(origin) = sent_origin(parts) else {
        return false;
    };
    let host = match application {
        Some(url) => Some(url.authority()),
        None => parts
            .headers
            .get(http::header::HOST)
            .and_then(|h| h.to_str().ok())
            .or_else(|| parts.uri.authority().map(http::uri::Authority::as_str)),
    };
    !host.is_some_and(|host| same_host(origin, host))
}

/// A refusal of a route: the code as text, which no cache keeps.
fn failed(code: StatusCode, text: &'static str) -> http::Response<ZitadelBody> {
    let mut response = http::Response::new(ZitadelBody::from(Bytes::from_static(text.as_bytes())));
    *response.status_mut() = code;
    response.headers_mut().insert(
        http::header::CACHE_CONTROL,
        http::HeaderValue::from_static("no-store"),
    );
    response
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
                .unwrap_or_else(|error| failed(error.status(), error.code().as_str())))
        })
    }
}

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "middleware_test.rs"]
pub(crate) mod tests;
