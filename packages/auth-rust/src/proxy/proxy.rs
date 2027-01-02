use crate::config::DEFAULT_LOGIN_PATH;
use crate::failure::Invalid as _;
use crate::failure::{Result, ZitadelAuthError, ZitadelProblem};
use crate::session::{CSRF_HEADER, ZitadelHostedSession, hosted_cookie, path_segment};
use bytes::Bytes;
use http::request::Parts;
use http::{HeaderMap, HeaderValue, Method, StatusCode, header};
use std::net::{IpAddr, SocketAddr};
use std::sync::Arc;
use url::Url;

/// The reserved path of the web components.
pub(crate) const PROXY_PATH: &str = "/__nextgen";

/// Where a client looks for the metadata of the issuer below the reserved path.
pub(crate) const WELL_KNOWN_PATH: &str = "/.well-known/oauth-authorization-server/__nextgen/oauth/";

pub(crate) const SERVER_COOKIE: &str = "zitadel_session";

/// The answer for an issuer that is not the one of the project.
const FOREIGN: &str =
    r#"{"error":"invalid_request","error_description":"no authorization server at this issuer"}"#;

/// A cookie name without the `__Host-` prefix.
pub(crate) fn bare(name: &str) -> &str {
    name.strip_prefix("__Host-").unwrap_or(name)
}

/// A session cookie of the server or of any application.
pub(crate) fn is_session_cookie(name: &str) -> bool {
    let name = bare(name);
    name == SERVER_COOKIE || name.starts_with("zitadel_session_")
}

/// The percent escapes of a path, as the characters that they stand for. A bad escape or a
/// result that is not UTF-8 is none, as `decodeURIComponent` refuses it.
fn decoded(path: &str) -> Option<String> {
    let bytes = path.as_bytes();
    let mut out = Vec::with_capacity(bytes.len());
    let mut at = 0;
    while at < bytes.len() {
        if bytes[at] == b'%' {
            let hex = path.get(at + 1..at + 3)?;
            if !hex.bytes().all(|digit| digit.is_ascii_hexdigit()) {
                return None;
            }
            out.push(u8::from_str_radix(hex, 16).ok()?);
            at += 3;
        } else {
            out.push(bytes[at]);
            at += 1;
        }
    }
    String::from_utf8(out).ok()
}

/// True for a path that a server reads the way that it is written.
fn plain(path: &str) -> bool {
    let Some(read) = decoded(path) else {
        return false;
    };
    let segments = read.strip_prefix('/').unwrap_or(&read);
    let segments = segments.strip_suffix('/').unwrap_or(segments);
    !path.to_ascii_lowercase().contains("%2f")
        && !read.contains('\\')
        && !segments.split('/').any(|s| matches!(s, "" | "." | ".."))
}

/// Where a call of the reserved path goes.
enum Target<'a> {
    /// The same path below ZITADEL, without the reserved part.
    Path(&'a str),
    /// The metadata of the issuer, which lives outside the reserved path.
    Metadata(&'a str),
    /// Another issuer.
    Foreign,
    /// Not a path of the proxy.
    Outside,
}

/// Reads the address of the caller from a request.
pub(crate) type ClientAddress = Arc<dyn Fn(&Parts) -> Option<IpAddr> + Send + Sync>;

/// Serves the reserved path `/__nextgen` and passes the calls to ZITADEL.
#[derive(Clone)]
pub struct ZitadelHostedProxy {
    hosted: ZitadelHostedSession,
    app: Option<Url>,
    login_path: String,
    client_address: Option<ClientAddress>,
}

impl ZitadelHostedProxy {
    /// The largest request that is passed on.
    pub const BODY_LIMIT: usize = 1 << 20;

    /// The hosted session, the address of ZITADEL and the public address of the application.
    /// Without that address, each request names it.
    ///
    /// # Errors
    /// `config_invalid` for an address that is not secure, or has no host.
    pub fn new(hosted: &ZitadelHostedSession, server: Url, app: Option<Url>) -> Result<Self> {
        if app.as_ref().is_some_and(|app| app.host_str().is_none()) {
            return Err(ZitadelAuthError::config_invalid("redirect_url"));
        }
        let secure = app.as_ref().is_none_or(|app| app.scheme() == "https");
        let mut hosted = hosted.for_server(server, secure)?;
        if app.is_none() {
            hosted = hosted.per_request_origin();
        }
        Ok(Self::with(hosted, app))
    }

    /// For a hosted session that already knows its server.
    pub(crate) fn with(hosted: ZitadelHostedSession, app: Option<Url>) -> Self {
        Self {
            hosted,
            app,
            login_path: DEFAULT_LOGIN_PATH.to_owned(),
            client_address: None,
        }
    }

    /// The page of the application with the login web component. The default is `/login`.
    #[must_use]
    pub fn login_path(mut self, path: &str) -> Self {
        let end = path.find(['?', '#']).unwrap_or(path.len());
        path[..end].clone_into(&mut self.login_path);
        self
    }

    /// The address of the caller, such as from a header that a load balancer sets. Without
    /// one, the address of the connection is used.
    #[must_use]
    pub fn client_address(
        mut self,
        read: impl Fn(&Parts) -> Option<IpAddr> + Send + Sync + 'static,
    ) -> Self {
        self.client_address = Some(Arc::new(read));
        self
    }

    pub(crate) fn with_client_address(mut self, read: Option<ClientAddress>) -> Self {
        self.client_address = read;
        self
    }

    /// True for the paths that the proxy answers.
    pub(crate) fn serves(path: &str) -> bool {
        path.starts_with(PROXY_PATH) || path.starts_with(WELL_KNOWN_PATH)
    }

    fn is_call(&self, rest: &str, operation: &str) -> bool {
        let project = path_segment(self.hosted.project_id.as_str());
        rest.strip_prefix("/api/v1").unwrap_or(rest) == format!("/projects/{project}{operation}")
    }

    /// Only the exchange of a login that the application itself makes carries the secret.
    fn needs_secret(&self, parts: &Parts, rest: &str, app: &Url) -> bool {
        if parts.method != Method::POST || !self.is_call(rest, "/sessions/exchange") {
            return false;
        }
        let text = |name: &str| parts.headers.get(name).and_then(|v| v.to_str().ok());
        if let Some(site) = text("sec-fetch-site") {
            return site == "same-origin";
        }
        text("origin").is_none_or(|origin| {
            Url::parse(origin)
                .is_ok_and(|u| u.host_str() == app.host_str() && u.port() == app.port())
        })
    }

    /// The API, the login providers and the OAuth paths of the own project only.
    fn target<'a>(&self, path: &'a str) -> Target<'a> {
        let project = self.hosted.project_id.as_str();
        if let Some(rest) = path.strip_prefix(WELL_KNOWN_PATH) {
            return if plain(path) && decoded(rest).as_deref() == Some(project) {
                Target::Metadata(rest)
            } else {
                Target::Foreign
            };
        }
        let Some(rest) = path.strip_prefix(PROXY_PATH).filter(|r| r.starts_with('/')) else {
            return Target::Outside;
        };
        let issuer = [
            "/.well-known/oauth-authorization-server",
            "/.well-known/openid-configuration",
        ]
        .iter()
        .find_map(|prefix| rest.strip_prefix(prefix))
        .unwrap_or(rest);
        let first = issuer.trim_start_matches('/').split('/').next();
        let first = first.unwrap_or_default();
        if let Some(read) = decoded(first)
            && read != first
            && ["oauth", ".well-known"]
                .iter()
                .any(|name| read.eq_ignore_ascii_case(name))
        {
            return Target::Foreign;
        }
        let issuer = decoded(issuer).unwrap_or_default();
        let good = if issuer == "/oauth" || issuer.starts_with("/oauth/") {
            let own = format!("/oauth/{project}");
            issuer == own || issuer.starts_with(&format!("{own}/"))
        } else {
            rest.starts_with("/api/v1/") || rest.starts_with("/idp/")
        };
        match (good && plain(rest), issuer.starts_with("/oauth")) {
            (true, _) => Target::Path(rest),
            (false, true) => Target::Foreign,
            (false, false) => Target::Outside,
        }
    }

    /// Runs the read of a request body with the time limit of a call.
    pub(crate) async fn limit<F: Future>(&self, future: F) -> Result<F::Output> {
        self.hosted.limit(future).await
    }

    /// Passes a call of the reserved path to ZITADEL.
    pub async fn handle(&self, parts: Parts, body: Bytes) -> http::Response<Bytes> {
        let (rest, path) = match self.target(parts.uri.path()) {
            Target::Path(rest) => (rest, rest.to_owned()),
            Target::Metadata(issuer) => (
                "",
                format!("/.well-known/oauth-authorization-server/oauth/{issuer}"),
            ),
            Target::Foreign => return foreign(),
            Target::Outside => {
                let mut response = http::Response::new(Bytes::new());
                *response.status_mut() = StatusCode::NOT_FOUND;
                return response;
            }
        };
        match self.forward(&parts, rest, &path, body).await {
            Ok(response) => response,
            Err(_) => ZitadelProblem::new("ZITADEL is not reachable", 502).map_or_else(
                |_| http::Response::new(Bytes::new()),
                |problem| problem.to_response(),
            ),
        }
    }

    async fn forward(
        &self,
        parts: &Parts,
        rest: &str,
        path: &str,
        body: Bytes,
    ) -> Result<http::Response<Bytes>> {
        let server = self
            .hosted
            .server
            .as_ref()
            .ok_or_else(|| ZitadelAuthError::config_invalid("server"))?;
        let app = self
            .app
            .clone()
            .unwrap_or_else(|| self.hosted.origin(parts));
        let (own, shared) = self.hosted.cookies(parts);
        let jar = crate::session::Cookies::read(parts);
        let token = |name: &str| jar.get(name).copied().filter(|t| !t.is_empty());
        let probe = parts.method == Method::GET && self.is_call(rest, "/sessions/me");
        let sends_shared = probe && token(&own).is_none() && token(&shared).is_some();
        let headers = ZitadelProxyHeaders {
            app_cookie: own.clone(),
            shared_cookie: if sends_shared {
                shared.clone()
            } else {
                String::new()
            },
            app: app.clone(),
            login_path: self.login_path.clone(),
            peer: self
                .client_address
                .as_ref()
                .and_then(|read| read(parts))
                .or_else(|| parts.extensions.get::<SocketAddr>().map(SocketAddr::ip)),
            trusted: self.hosted.trusts_forwarded_headers(),
        };
        let query = parts
            .uri
            .query()
            .map_or_else(String::new, |q| format!("?{q}"));
        let address = format!("{}{path}{query}", server.as_str().trim_end_matches('/'));
        let mut request = http::Request::builder()
            .method(parts.method.clone())
            .uri(address)
            .body(body)
            .invalid("http")?;
        *request.headers_mut() = headers.request(&parts.headers)?;
        if !request.headers().contains_key(header::AUTHORIZATION)
            && self.needs_secret(parts, rest, &app)
        {
            let mut value =
                HeaderValue::from_str(&format!("Bearer {}", self.hosted.secret.reveal()))
                    .invalid("header")?;
            value.set_sensitive(true);
            request.headers_mut().insert(header::AUTHORIZATION, value);
        }
        let mut response = self.hosted.send(request).await?;
        if probe && response.body().len() > Self::BODY_LIMIT {
            return Err(ZitadelAuthError::ServerUnavailable { source: None });
        }
        headers.response(response.headers_mut(), parts.uri.path())?;
        let Some(old) = token(&shared) else {
            return Ok(response);
        };
        let signed_in = response
            .headers()
            .get_all(header::SET_COOKIE)
            .iter()
            .any(|v| v.as_bytes().starts_with(format!("{own}=").as_bytes()));
        let signs_out = parts.method == Method::DELETE && self.is_call(rest, "/sessions/me");
        let signs_in = parts.method == Method::POST
            && self.is_call(rest, "/sessions/exchange")
            && response.status().as_u16() < 300
            && signed_in;
        let cookie = if signs_out || signs_in {
            if self.hosted.retire(old, signs_out).await {
                Some(hosted_cookie(&shared, "", Some(0))?)
            } else {
                None
            }
        } else if sends_shared && response.status() == StatusCode::OK && !signed_in {
            self.hosted
                .copy(parts, old, response.status(), response.body())
        } else {
            None
        };
        if let Some(cookie) = cookie {
            response.headers_mut().append(header::SET_COOKIE, cookie);
            private(response.headers_mut());
        }
        Ok(response)
    }
}

/// An answer that writes a session cookie is for one browser only.
pub(crate) fn private(headers: &mut HeaderMap) {
    headers.insert(
        header::CACHE_CONTROL,
        HeaderValue::from_static("private, no-store"),
    );
}

fn foreign() -> http::Response<Bytes> {
    let mut response = http::Response::new(Bytes::from_static(FOREIGN.as_bytes()));
    *response.status_mut() = StatusCode::NOT_FOUND;
    let headers = response.headers_mut();
    headers.insert(
        header::CONTENT_TYPE,
        HeaderValue::from_static("application/json"),
    );
    headers.insert(header::CACHE_CONTROL, HeaderValue::from_static("no-store"));
    response
}

/// What the proxy changes in the headers, for a proxy of the application's own.
#[derive(Debug, Clone)]
pub struct ZitadelProxyHeaders {
    /// The name of the session cookie of the application.
    pub app_cookie: String,
    /// The name of the session cookie of ZITADEL, when its value goes up without one of the
    /// application. Empty otherwise.
    pub shared_cookie: String,
    /// The public address of the application.
    pub app: Url,
    /// The path of the login page.
    pub login_path: String,
    /// The address of the caller.
    pub peer: Option<IpAddr>,
    /// Keeps the `X-Forwarded-For` of a proxy in front of the application.
    pub trusted: bool,
}

impl ZitadelProxyHeaders {
    /// Removes what must not reach ZITADEL, renames the session cookie, and says how the
    /// application was reached.
    ///
    /// # Errors
    /// `config_invalid` for a value that cannot be a header.
    pub fn request(&self, given: &HeaderMap) -> Result<HeaderMap> {
        // `Connection` names more headers that belong to this hop only (RFC 9110).
        let hop: Vec<String> = given
            .get_all(header::CONNECTION)
            .iter()
            .filter_map(|v| v.to_str().ok())
            .flat_map(|v| v.split(','))
            .map(|v| v.trim().to_ascii_lowercase())
            .collect();
        let mut out = HeaderMap::new();
        for (name, value) in given {
            let lower = name.as_str();
            let dropped = matches!(
                lower,
                "proxy-authorization"
                    | "accept-encoding"
                    | "cookie"
                    | "forwarded"
                    | "host"
                    | "connection"
                    | "content-length"
                    | "keep-alive"
                    | "te"
                    | "trailer"
                    | "transfer-encoding"
                    | "upgrade"
            ) || (lower.starts_with("x-zitadel-") && lower != CSRF_HEADER)
                || lower.starts_with("x-forwarded-")
                || hop.iter().any(|h| h == lower);
            if !dropped {
                out.append(name.clone(), value.clone());
            }
        }
        let mut cookies = Vec::new();
        let (mut own, mut shared) = (None, None);
        for (name, value) in given
            .get_all(header::COOKIE)
            .iter()
            .filter_map(|v| v.to_str().ok())
            .flat_map(|v| v.split(';'))
            .filter_map(|pair| pair.trim().split_once('='))
        {
            if name == self.app_cookie {
                own = Some(value);
            } else if name == self.shared_cookie {
                shared = Some(value);
            // Only the cookies of ZITADEL go up: those of the application stay with it.
            } else if bare(name).starts_with("_z") {
                cookies.push(format!("{name}={value}"));
            }
        }
        if let Some(token) = own.or(shared) {
            cookies.push(format!("__Host-{SERVER_COOKIE}={token}"));
        }
        if !cookies.is_empty() {
            out.insert(
                header::COOKIE,
                HeaderValue::from_str(&cookies.join("; ")).invalid("header")?,
            );
        }
        let host = self.app.host_str().unwrap_or_default();
        let host = self
            .app
            .port()
            .map_or_else(|| host.to_owned(), |port| format!("{host}:{port}"));
        out.insert("x-forwarded-prefix", HeaderValue::from_static(PROXY_PATH));
        out.insert(
            "x-forwarded-host",
            HeaderValue::from_str(&host).invalid("header")?,
        );
        out.insert(
            "x-forwarded-proto",
            HeaderValue::from_str(self.app.scheme()).invalid("header")?,
        );
        out.insert(
            "x-zitadel-login-path",
            HeaderValue::from_str(&self.login_path).invalid("header")?,
        );
        let chain: Vec<&str> = given
            .get_all("x-forwarded-for")
            .iter()
            .filter(|_| self.trusted)
            .filter_map(|v| v.to_str().ok())
            .filter(|v| !v.is_empty())
            .collect();
        let peer = self.peer.map(|peer| peer.to_string());
        let forwarded: Vec<&str> = chain.into_iter().chain(peer.as_deref()).collect();
        if !forwarded.is_empty() {
            out.insert(
                "x-forwarded-for",
                HeaderValue::from_str(&forwarded.join(", ")).invalid("header")?,
            );
        }
        Ok(out)
    }

    /// Removes encodings, moves redirects onto the application, and renames the session cookie
    /// of the server.
    pub fn response(&self, headers: &mut HeaderMap, request_path: &str) -> Result<()> {
        headers.remove(header::CONTENT_ENCODING);
        headers.remove(header::CONTENT_LENGTH);
        headers.remove(header::TRANSFER_ENCODING);
        headers.remove(header::CONNECTION);
        let given: Vec<HeaderValue> = headers
            .get_all(header::SET_COOKIE)
            .iter()
            .cloned()
            .collect();
        headers.remove(header::SET_COOKIE);
        for cookie in given {
            let Ok(text) = cookie.to_str() else {
                continue;
            };
            let name = text.split('=').next().unwrap_or_default().trim();
            if bare(name) == SERVER_COOKIE {
                headers.append(header::SET_COOKIE, self.rename(text)?);
                private(headers);
            } else if !is_session_cookie(name) {
                headers.append(header::SET_COOKIE, cookie);
            }
        }
        let location = headers
            .remove(header::LOCATION)
            .and_then(|v| v.to_str().ok().and_then(|v| moved(v, request_path)));
        if let Some(location) = location {
            headers.insert(
                header::LOCATION,
                HeaderValue::from_str(&location).invalid("header")?,
            );
        }
        Ok(())
    }

    fn rename(&self, cookie: &str) -> Result<HeaderValue> {
        let mut parts = cookie.split(';');
        let value = parts
            .next()
            .and_then(|p| p.split_once('='))
            .map_or("", |(_, v)| v);
        let mut out = format!("{}={value}; Path=/", self.app_cookie);
        for attribute in parts {
            let name = attribute.split('=').next().unwrap_or_default().trim();
            let ours = ["path", "domain", "httponly", "samesite", "secure"];
            if !name.is_empty() && !ours.iter().any(|o| name.eq_ignore_ascii_case(o)) {
                out.push(';');
                out.push_str(attribute);
            }
        }
        out.push_str("; HttpOnly; SameSite=Lax");
        if self.app_cookie.starts_with("__Host-") {
            out.push_str("; Secure");
        }
        let mut header = HeaderValue::from_str(&out).invalid("header")?;
        header.set_sensitive(true);
        Ok(header)
    }
}

/// Only the path, the query and the fragment of a redirect survive. A relative address resolves
/// against the path of the request.
fn moved(value: &str, request_path: &str) -> Option<String> {
    if value.is_empty() || value.contains(['\\', '\r', '\n']) {
        return None;
    }
    let base = Url::parse("http://proxy.invalid")
        .ok()?
        .join(request_path)
        .ok()?;
    let target = base.join(value).ok()?;
    if !matches!(target.scheme(), "http" | "https") {
        return None;
    }
    let mut out = format!("/{}", target.path().trim_start_matches('/'));
    if let Some(query) = target.query() {
        out.push('?');
        out.push_str(query);
    }
    if let Some(fragment) = target.fragment() {
        out.push('#');
        out.push_str(fragment);
    }
    Some(out)
}

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "proxy_test.rs"]
mod tests;
