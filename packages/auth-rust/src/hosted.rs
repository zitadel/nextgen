//! The session of the Zitadel web components, and the proxy that serves them on the origin of
//! the application.

use std::sync::Arc;

use async_trait::async_trait;
use bytes::Bytes;
use http::request::Parts;
use http::{HeaderMap, HeaderValue, Method, StatusCode, header};
use serde::Deserialize;
use url::Url;

use crate::credential::{ZitadelAccessToken, ZitadelSecret};
use crate::failure::{Result, ZitadelAuthError, ZitadelProblem};
use crate::grant::ZitadelTokenSet;
use crate::identifier::{ZitadelProjectId, is_loopback};
use crate::jose::ZitadelClaims;
use crate::port::ZitadelServices;
use crate::port::{ZitadelClock, ZitadelHttpClient, unix_seconds};
use crate::session::{Cookies, ZitadelUserSession, ZitadelUserSessionSource};

/// The reserved path of the web components.
pub(crate) const PROXY_PATH: &str = "/__nextgen";
const SERVER_COOKIE: &str = "zitadel_session";
const CSRF_HEADER: &str = "x-zitadel-csrf";

/// A cookie name without the `__Host-` prefix.
fn bare(name: &str) -> &str {
    name.strip_prefix("__Host-").unwrap_or(name)
}

/// A session cookie of the server or of any application.
fn is_session_cookie(name: &str) -> bool {
    let name = bare(name);
    name == SERVER_COOKIE || name.starts_with("zitadel_session_")
}

/// The session lives at ZITADEL, and the cookie holds its token.
#[derive(Clone)]
pub struct ZitadelHostedSession {
    project_id: ZitadelProjectId,
    secret: ZitadelSecret,
    client: Arc<dyn ZitadelHttpClient>,
    clock: Arc<dyn ZitadelClock>,
    server: Option<Url>,
    secure: bool,
    /// The time limit of the application.
    limit: Option<ZitadelServices>,
}

/// The answer about a session.
#[derive(Deserialize)]
struct Answer {
    session_id: String,
    project_id: String,
    user_id: String,
    #[serde(default)]
    expires_at: Option<String>,
}

#[derive(Deserialize)]
struct Csrf {
    csrf_token: String,
}

/// The RFC 3339 form in UTC, as the other libraries write it.
pub(crate) fn rfc3339_text(seconds: u64) -> String {
    let days = seconds / 86_400 + 719_468;
    let of_era = days % 146_097;
    let year_of_era = (of_era - of_era / 1460 + of_era / 36524 - of_era / 146_096) / 365;
    let of_year = of_era - (365 * year_of_era + year_of_era / 4 - year_of_era / 100);
    let shifted = (5 * of_year + 2) / 153;
    let day = of_year - (153 * shifted + 2) / 5 + 1;
    let month = if shifted < 10 {
        shifted + 3
    } else {
        shifted - 9
    };
    let year = year_of_era + days / 146_097 * 400 + u64::from(month <= 2);
    let time = seconds % 86_400;
    format!(
        "{year:04}-{month:02}-{day:02}T{:02}:{:02}:{:02}Z",
        time / 3600,
        time / 60 % 60,
        time % 60
    )
}

/// Seconds since 1970 of an RFC 3339 time.
pub(crate) fn rfc3339(text: &str) -> Option<u64> {
    let number = |range: std::ops::Range<usize>| text.get(range)?.parse::<i64>().ok();
    let (year, month, day) = (number(0..4)?, number(5..7)?, number(8..10)?);
    let (hour, minute, second) = (number(11..13)?, number(14..16)?, number(17..19)?);
    let mut rest = text.get(19..)?;
    if let Some(fraction) = rest.strip_prefix('.') {
        rest = fraction.trim_start_matches(|c: char| c.is_ascii_digit());
    }
    let offset = match rest {
        "Z" | "z" => 0,
        zone => {
            let sign = match zone.get(..1)? {
                "+" => 1,
                "-" => -1,
                _ => return None,
            };
            let part = |range: std::ops::Range<usize>| zone.get(range)?.parse::<i64>().ok();
            sign * (part(1..3)? * 3600 + part(4..6)? * 60)
        }
    };
    // Days of the proleptic Gregorian calendar, with years that start in March.
    let year = if month <= 2 { year - 1 } else { year };
    let era = year.div_euclid(400);
    let of_era = year.rem_euclid(400);
    let of_year = (153 * ((month + 9) % 12) + 2) / 5 + day - 1;
    let days = era * 146_097 + of_era * 365 + of_era / 4 - of_era / 100 + of_year - 719_468;
    u64::try_from(days * 86_400 + hour * 3600 + minute * 60 + second - offset).ok()
}

impl ZitadelHostedSession {
    /// Needs the project and its secret. The address of the server comes from the issuer of the
    /// application that uses this session source.
    pub fn new(
        project_id: ZitadelProjectId,
        secret: ZitadelSecret,
        http_client: Arc<dyn ZitadelHttpClient>,
        clock: Arc<dyn ZitadelClock>,
    ) -> Self {
        Self {
            project_id,
            secret,
            client: http_client,
            clock,
            server: None,
            limit: None,
            secure: true,
        }
    }

    /// A copy that asks this server. Over `http` on a loopback address the cookie has no
    /// `__Host-` prefix, so pass `secure` as `false` for such an application.
    ///
    /// # Errors
    /// `config_invalid` for an empty secret or a server without `https`.
    pub fn for_server(&self, server: Url, secure: bool) -> Result<Self> {
        if self.secret.reveal().is_empty() {
            return Err(ZitadelAuthError::config_invalid("project_secret"));
        }
        if server.scheme() != "https" && !is_loopback(&server) {
            return Err(ZitadelAuthError::config_invalid("issuer"));
        }
        let mut copy = self.clone();
        copy.server = Some(server);
        copy.secure = secure;
        Ok(copy)
    }

    /// The same, with the time limit of the application.
    pub(crate) fn limited(mut self, services: &ZitadelServices) -> Self {
        self.limit = Some(services.clone());
        self
    }

    /// The name of the cookie of the application.
    pub fn cookie_name(&self) -> String {
        let name = format!("__Host-{SERVER_COOKIE}_{}", self.project_id);
        if self.secure {
            name
        } else {
            bare(&name).to_owned()
        }
    }

    async fn call(
        &self,
        method: Method,
        path: &str,
        token: &str,
        csrf: Option<&str>,
    ) -> Result<http::Response<Bytes>> {
        let server = self
            .server
            .as_ref()
            .ok_or_else(|| ZitadelAuthError::config_invalid("server"))?;
        let project: String =
            url::form_urlencoded::byte_serialize(self.project_id.as_str().as_bytes()).collect();
        let address = format!(
            "{}/api/v1/projects/{project}/{path}",
            server.as_str().trim_end_matches('/')
        );
        let mut request = http::Request::builder()
            .method(method)
            .uri(address)
            .header(header::COOKIE, format!("__Host-{SERVER_COOKIE}={token}"));
        if let Some(csrf) = csrf {
            request = request.header(CSRF_HEADER, csrf);
        }
        self.send(request.body(Bytes::new())?).await
    }

    /// Sends with the time limit, so that a server that stalls does not hang a page.
    async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        let call = self.client.send(request);
        match &self.limit {
            Some(services) => services.limit(call).await?,
            None => call.await,
        }
    }
}

fn refused(response: &http::Response<Bytes>) -> ZitadelAuthError {
    if response.status().is_server_error() || response.status() == StatusCode::TOO_MANY_REQUESTS {
        ZitadelAuthError::unavailable()
    } else {
        ZitadelAuthError::server_refused(None, None)
    }
}

fn read<T: serde::de::DeserializeOwned>(response: &http::Response<Bytes>) -> Result<T> {
    if response.status() != StatusCode::OK {
        return Err(refused(response));
    }
    serde_json::from_slice(response.body())
        .map_err(|_| ZitadelAuthError::server_refused(None, None))
}

#[async_trait]
impl ZitadelUserSessionSource for ZitadelHostedSession {
    async fn load(&self, request: &Parts) -> Result<Option<ZitadelUserSession>> {
        let name = self.cookie_name();
        let Some(token) = Cookies::read(request)
            .get(name.as_str())
            .copied()
            .filter(|t| !t.is_empty())
        else {
            return Ok(None);
        };
        let response = self.call(Method::GET, "sessions/me", token, None).await?;
        if matches!(
            response.status(),
            StatusCode::UNAUTHORIZED | StatusCode::FORBIDDEN | StatusCode::NOT_FOUND
        ) {
            return Ok(None);
        }
        let answer: Answer = read(&response)?;
        let now = unix_seconds(self.clock.now());
        let expires = match &answer.expires_at {
            Some(text) => {
                rfc3339(text).ok_or_else(|| ZitadelAuthError::server_refused(None, None))?
            }
            None => u64::MAX,
        };
        // A session of another project does not count.
        if answer.project_id != self.project_id.as_str() || now >= expires {
            return Ok(None);
        }
        let (Ok(id), Ok(user_id), Ok(sid)) = (
            answer.session_id.parse(),
            answer.user_id.parse(),
            answer.session_id.parse(),
        ) else {
            return Ok(None);
        };
        Ok(Some(ZitadelUserSession {
            id,
            user_id,
            server_session_id: Some(sid),
            team: None,
            auth_time: None,
            acr: None,
            amr: Vec::new(),
            actor: None,
            claims: ZitadelClaims::default(),
            tokens: ZitadelTokenSet::new(ZitadelAccessToken::new(token), expires),
            resources: std::collections::BTreeMap::new(),
            created_at: now,
            last_used: now,
            checked_at: now,
            chunks: 0,
            stored: true,
        }))
    }

    /// Changes nothing, because ZITADEL holds the session.
    async fn save(&self, _: &ZitadelUserSession) -> Result<Vec<HeaderValue>> {
        Ok(Vec::new())
    }

    async fn end(&self, session: ZitadelUserSession) -> Result<Vec<HeaderValue>> {
        let cookies = Cookies::for_secure(self.secure);
        let clear = vec![cookies.clear(&self.cookie_name())?];
        let token = session.tokens.access_token.reveal();
        if token.is_empty() {
            return Ok(clear);
        }
        let response = self
            .call(Method::GET, "sessions/me/csrf", token, None)
            .await?;
        if response.status() == StatusCode::UNAUTHORIZED {
            return Ok(clear);
        }
        let csrf: Csrf = read(&response)?;
        let response = self
            .call(Method::DELETE, "sessions/me", token, Some(&csrf.csrf_token))
            .await?;
        let gone = matches!(
            response.status(),
            StatusCode::UNAUTHORIZED | StatusCode::NOT_FOUND
        );
        if !response.status().is_success() && !gone {
            return Err(refused(&response));
        }
        Ok(clear)
    }

    fn keeps_sessions(&self) -> bool {
        true
    }

    fn hosted(&self) -> Option<&ZitadelHostedSession> {
        Some(self)
    }
}

/// Serves the reserved path `/__nextgen` and passes the calls to ZITADEL.
#[derive(Clone)]
pub struct ZitadelHostedProxy {
    hosted: ZitadelHostedSession,
    app: Url,
}

impl ZitadelHostedProxy {
    /// The largest request that is passed on.
    pub const BODY_LIMIT: usize = 1 << 20;

    /// The hosted session, the address of ZITADEL and the public address of the application.
    ///
    /// # Errors
    /// `config_invalid` for an address that is not secure, or has no host.
    pub fn new(hosted: &ZitadelHostedSession, server: Url, app: Url) -> Result<Self> {
        if app.host_str().is_none() {
            return Err(ZitadelAuthError::config_invalid("redirect_url"));
        }
        let hosted = hosted.for_server(server, app.scheme() == "https")?;
        Ok(Self::with(hosted, app))
    }

    /// For a hosted session that already knows its server.
    pub(crate) fn with(hosted: ZitadelHostedSession, app: Url) -> Self {
        Self { hosted, app }
    }

    fn headers(&self) -> ZitadelProxyHeaders {
        ZitadelProxyHeaders {
            app_cookie: self.hosted.cookie_name().clone(),
            app: self.app.clone(),
        }
    }

    /// Only the exchange of a login that the application itself makes carries the secret.
    fn needs_secret(&self, parts: &Parts, rest: &str) -> bool {
        let project: String =
            url::form_urlencoded::byte_serialize(self.hosted.project_id.as_str().as_bytes())
                .collect();
        let path = rest.strip_prefix("/api/v1").unwrap_or(rest);
        if parts.method != Method::POST || path != format!("/projects/{project}/sessions/exchange")
        {
            return false;
        }
        let text = |name: &str| parts.headers.get(name).and_then(|v| v.to_str().ok());
        if let Some(site) = text("sec-fetch-site") {
            return site == "same-origin";
        }
        text("origin").is_none_or(|origin| {
            Url::parse(origin).is_ok_and(|u| {
                u.host_str() == self.app.host_str()
                    && u.port_or_known_default() == self.app.port_or_known_default()
            })
        })
    }

    /// The API, the login providers and the OAuth paths of the own project only.
    fn allowed<'a>(&self, path: &'a str) -> Option<&'a str> {
        let rest = path.strip_prefix(PROXY_PATH)?;
        let lower = rest.to_ascii_lowercase();
        let decoded = lower.replace("%2e", ".");
        let segments = decoded.strip_prefix('/')?.strip_suffix('/');
        let segments = segments.unwrap_or_else(|| decoded.trim_start_matches('/'));
        if lower.contains("%2f")
            || lower.contains("%5c")
            || rest.contains('\\')
            || segments.split('/').any(|s| matches!(s, "" | "." | ".."))
        {
            return None;
        }
        let own = format!("/oauth/{}", self.hosted.project_id);
        let metadata = format!("/.well-known/oauth-authorization-server{own}");
        ["/api/v1/", "/idp/", &format!("{own}/"), &metadata]
            .iter()
            .any(|prefix| rest.starts_with(prefix))
            .then_some(rest)
    }

    /// Passes a call of the reserved path to ZITADEL.
    pub async fn handle(&self, parts: Parts, body: Bytes) -> http::Response<Bytes> {
        let Some(rest) = self.allowed(parts.uri.path()) else {
            let mut response = http::Response::new(Bytes::new());
            *response.status_mut() = StatusCode::NOT_FOUND;
            return response;
        };
        match self.forward(&parts, rest, body).await {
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
        body: Bytes,
    ) -> Result<http::Response<Bytes>> {
        let server = self
            .hosted
            .server
            .as_ref()
            .ok_or_else(|| ZitadelAuthError::config_invalid("server"))?;
        let query = parts
            .uri
            .query()
            .map_or_else(String::new, |q| format!("?{q}"));
        let address = format!("{}{rest}{query}", server.as_str().trim_end_matches('/'));
        let mut request = http::Request::builder()
            .method(parts.method.clone())
            .uri(address)
            .body(body)?;
        *request.headers_mut() = self.headers().request(&parts.headers)?;
        if self.needs_secret(parts, rest) {
            let mut value =
                HeaderValue::from_str(&format!("Bearer {}", self.hosted.secret.reveal()))?;
            value.set_sensitive(true);
            request.headers_mut().insert(header::AUTHORIZATION, value);
        }
        let mut response = self.hosted.send(request).await?;
        self.headers()
            .response(response.headers_mut(), parts.uri.path())?;
        Ok(response)
    }
}

/// What the proxy changes in the headers, for a proxy of the application's own.
#[derive(Debug, Clone)]
pub struct ZitadelProxyHeaders {
    /// The name of the session cookie of the application.
    pub app_cookie: String,
    /// The public address of the application.
    pub app: Url,
}

impl ZitadelProxyHeaders {
    /// Removes what must not reach ZITADEL, and renames the session cookie.
    ///
    /// # Errors
    /// `config_invalid` for a value that cannot be a header.
    pub fn request(&self, given: &HeaderMap) -> Result<HeaderMap> {
        let mut out = HeaderMap::new();
        for (name, value) in given {
            let lower = name.as_str();
            let dropped = matches!(
                lower,
                "authorization"
                    | "proxy-authorization"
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
                || lower.starts_with("x-forwarded-");
            if !dropped {
                out.append(name.clone(), value.clone());
            }
        }
        let app_cookie = self.app_cookie.as_str();
        let cookies: Vec<String> = given
            .get_all(header::COOKIE)
            .iter()
            .filter_map(|v| v.to_str().ok())
            .flat_map(|v| v.split(';'))
            .filter_map(|pair| pair.trim().split_once('='))
            .filter_map(|(name, value)| {
                if name == app_cookie {
                    Some(format!("__Host-{SERVER_COOKIE}={value}"))
                } else if is_session_cookie(name) || bare(name).starts_with("zitadel-") {
                    None
                } else {
                    Some(format!("{name}={value}"))
                }
            })
            .collect();
        if !cookies.is_empty() {
            out.insert(header::COOKIE, HeaderValue::from_str(&cookies.join("; "))?);
        }
        let host = self.app.host_str().unwrap_or_default();
        let host = self
            .app
            .port()
            .map_or_else(|| host.to_owned(), |port| format!("{host}:{port}"));
        out.insert("x-forwarded-prefix", HeaderValue::from_static(PROXY_PATH));
        out.insert("x-forwarded-host", HeaderValue::from_str(&host)?);
        out.insert(
            "x-forwarded-proto",
            HeaderValue::from_str(self.app.scheme())?,
        );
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
            } else if !is_session_cookie(name) {
                headers.append(header::SET_COOKIE, cookie);
            }
        }
        let location = headers
            .remove(header::LOCATION)
            .and_then(|v| v.to_str().ok().and_then(|v| moved(v, request_path)));
        if let Some(location) = location {
            headers.insert(header::LOCATION, HeaderValue::from_str(&location)?);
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
            if name.eq_ignore_ascii_case("max-age") || name.eq_ignore_ascii_case("expires") {
                out.push(';');
                out.push_str(attribute);
            }
        }
        out.push_str("; HttpOnly; SameSite=Lax");
        if self.app_cookie.starts_with("__Host-") {
            out.push_str("; Secure");
        }
        let mut header = HeaderValue::from_str(&out)?;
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
mod tests {
    use super::*;
    use crate::testkit::{ZitadelFixedClock, ZitadelScriptedTransport};
    use serde_json::json;

    fn hosted(transport: &ZitadelScriptedTransport) -> ZitadelHostedSession {
        ZitadelHostedSession::new(
            "p1".parse().unwrap(),
            ZitadelSecret::new("top-secret"),
            Arc::new(transport.clone()),
            Arc::new(ZitadelFixedClock::at(1000)),
        )
        .for_server("https://zitadel.test".parse().unwrap(), true)
        .unwrap()
        .limited(&crate::testkit::services(
            transport.clone(),
            ZitadelFixedClock::at(1000),
        ))
    }

    fn parts(method: &str, uri: &str, headers: &[(&str, &str)]) -> Parts {
        let mut request = http::Request::builder().method(method).uri(uri);
        for (name, value) in headers {
            request = request.header(*name, *value);
        }
        request.body(()).unwrap().into_parts().0
    }

    fn proxy(transport: &ZitadelScriptedTransport) -> ZitadelHostedProxy {
        ZitadelHostedProxy::with(
            hosted(transport),
            "https://app.test/auth/callback".parse().unwrap(),
        )
    }

    #[test]
    fn times_are_read() {
        assert_eq!(rfc3339("1970-01-01T00:00:00Z"), Some(0));
        assert_eq!(rfc3339("2027-01-15T08:00:00.5Z"), Some(1_800_000_000));
        assert_eq!(rfc3339("2027-01-15T09:00:00+01:00"), Some(1_800_000_000));
        assert_eq!(rfc3339("yesterday"), None);
        for seconds in [0, 951_782_400, 1_800_000_000, 4_102_444_799] {
            assert_eq!(rfc3339(&rfc3339_text(seconds)), Some(seconds));
        }
    }

    #[tokio::test]
    async fn only_a_live_session_of_the_project_counts() {
        let transport = ZitadelScriptedTransport::default();
        let source = hosted(&transport);
        let request = parts("GET", "/", &[("cookie", "__Host-zitadel_session_p1=tok")]);
        for (project, expires, found) in [
            ("p1", "2999-01-01T00:00:00Z", true),
            ("p2", "2999-01-01T00:00:00Z", false),
            ("p1", "1970-01-01T00:00:01Z", false),
        ] {
            transport.answer(
                200,
                &json!({"session_id": "s", "project_id": project, "user_id": "u", "expires_at": expires}),
            );
            let session = source.load(&request).await.unwrap();
            assert_eq!(session.is_some(), found, "{project} {expires}");
        }
        transport.answer(401, &json!({}));
        assert!(source.load(&request).await.unwrap().is_none());
        assert_eq!(transport.requests().len(), 4);
    }

    #[test]
    fn credentials_and_session_cookies_of_others_do_not_pass() {
        let proxy = proxy(&ZitadelScriptedTransport::default());
        let request = parts(
            "GET",
            "/__nextgen/api/v1/x",
            &[
                ("authorization", "Bearer mine"),
                ("x-zitadel-user", "me"),
                ("x-zitadel-csrf", "c"),
                ("x-forwarded-for", "1.2.3.4"),
                (
                    "cookie",
                    "__Host-zitadel_session_p1=tok; zitadel_session=other; zitadel-attempt=a; a=1",
                ),
            ],
        );
        let out = proxy.headers().request(&request.headers).unwrap();
        assert!(out.get("authorization").is_none());
        assert!(out.get("x-zitadel-user").is_none());
        assert!(out.get("x-forwarded-for").is_none());
        assert_eq!(out["x-zitadel-csrf"], "c");
        assert_eq!(out["cookie"], "__Host-zitadel_session=tok; a=1");
        assert_eq!(out["x-forwarded-host"], "app.test");
    }

    #[test]
    fn the_secret_goes_with_the_own_exchange_only() {
        let proxy = proxy(&ZitadelScriptedTransport::default());
        let path = "/api/v1/projects/p1/sessions/exchange";
        let needs = |method: &str, headers: &[(&str, &str)], rest: &str| {
            proxy.needs_secret(&parts(method, "/", headers), rest)
        };
        assert!(needs("POST", &[("sec-fetch-site", "same-origin")], path));
        assert!(needs("POST", &[("origin", "https://app.test")], path));
        assert!(needs("POST", &[], path));
        assert!(!needs("POST", &[("sec-fetch-site", "cross-site")], path));
        assert!(!needs("POST", &[("origin", "https://evil.test")], path));
        assert!(!needs("GET", &[], path));
        assert!(!needs("POST", &[], "/api/v1/projects/p2/sessions/exchange"));
    }

    #[test]
    fn only_known_paths_of_the_own_project_are_served() {
        let proxy = proxy(&ZitadelScriptedTransport::default());
        for good in [
            "/__nextgen/api/v1/x",
            "/__nextgen/idp/start/",
            "/__nextgen/oauth/p1/token",
            "/__nextgen/.well-known/oauth-authorization-server/oauth/p1",
        ] {
            assert!(proxy.allowed(good).is_some(), "{good}");
        }
        for bad in [
            "/__nextgen/oauth/p2/token",
            "/__nextgen/api/v1/../../admin",
            "/__nextgen/api/v1/%2e%2e/admin",
            "/__nextgen/api/v1/a%2fb",
            "/__nextgen/api/v1//x",
            "/__nextgen/admin",
            "/other",
        ] {
            assert!(proxy.allowed(bad).is_none(), "{bad}");
        }
    }

    #[test]
    fn redirects_and_the_session_cookie_move_to_the_application() {
        let proxy = proxy(&ZitadelScriptedTransport::default());
        let mut headers = HeaderMap::new();
        headers.append(
            "set-cookie",
            HeaderValue::from_static("__Host-zitadel_session=t; Domain=z.test; Max-Age=60"),
        );
        headers.append(
            "set-cookie",
            HeaderValue::from_static("zitadel_session_p2=x"),
        );
        headers.insert(
            "location",
            HeaderValue::from_static("https://zitadel.test/ui/login?a=1#b"),
        );
        proxy
            .headers()
            .response(&mut headers, "/__nextgen/api/v1/x")
            .unwrap();
        let cookies: Vec<_> = headers.get_all("set-cookie").iter().collect();
        assert_eq!(
            cookies,
            ["__Host-zitadel_session_p1=t; Path=/; Max-Age=60; HttpOnly; SameSite=Lax; Secure"]
        );
        assert_eq!(headers["location"], "/ui/login?a=1#b");
        assert_eq!(moved("javascript:alert(1)", "/"), None);
        assert_eq!(
            moved("next", "/__nextgen/a/b").as_deref(),
            Some("/__nextgen/a/next")
        );
    }
}
