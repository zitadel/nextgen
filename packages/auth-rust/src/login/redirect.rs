use super::login::ZitadelLoginResult;
use crate::authorize::ZitadelAssurance;
use crate::config::{DEFAULT_LOGIN_PATH, ZitadelSignInOptions};
use crate::credential::ZitadelSealer;
use crate::failure::{Result, ZitadelAuthError};
use crate::identifier::{ZitadelProjectId, ZitadelResourceUrl, ZitadelScope, ZitadelTeamId};
use crate::session::Cookies;
use http::HeaderValue;
use http::request::Parts;
use std::collections::BTreeMap;
use std::time::Duration;
use url::Url;

/// The name of the login attempt cookie over `https`.
pub const ATTEMPT_COOKIE: &str = "__Host-zitadel-attempt";

/// An address of this application that the browser can go back to.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ZitadelReturnTo(Url);

impl ZitadelReturnTo {
    /// Accepts a path of this site, or an address with the origin of `base`. It refuses every
    /// form that a browser can read as another site.
    pub fn parse(value: &str, base: &Url) -> Option<Self> {
        let path = return_to(base, value)?;
        base.join(&path).ok().map(Self)
    }

    /// The full address.
    pub fn url(&self) -> &Url {
        &self.0
    }

    /// The path, with the query and the fragment.
    pub fn path(&self) -> &str {
        &self.0[url::Position::BeforePath..]
    }
}

/// The path on this site that a requested address means, when it is safe.
pub(crate) fn return_to(base: &Url, requested: &str) -> Option<String> {
    if requested.is_empty() {
        return None;
    }
    let lower = requested.to_ascii_lowercase();
    if requested.chars().any(|c| c.is_control() || c == '\\') || lower.contains("%5c") {
        return None;
    }
    let absolute = Url::parse(requested).is_ok();
    if (!absolute && !requested.starts_with('/')) || requested != requested.trim() {
        return None;
    }
    let url = base.join(requested).ok()?;
    let path = url.path().to_ascii_lowercase();
    let other_site = url.origin() != base.origin() || !url.username().is_empty();
    if other_site || path.starts_with("//") || path.starts_with("/%2f") {
        return None;
    }
    Some(url[url::Position::BeforePath..].to_owned())
}

/// A redirect with cookies.
#[derive(Debug, Clone)]
#[must_use]
pub struct ZitadelRedirect {
    /// Where to send the browser.
    pub location: http::Uri,
    /// The cookies to set.
    pub cookies: Vec<HeaderValue>,
}

impl ZitadelRedirect {
    /// A redirect to an address.
    pub fn new(location: &str, cookies: Vec<HeaderValue>) -> Result<Self> {
        Ok(Self {
            location: location
                .parse()
                .map_err(|_| ZitadelAuthError::config_invalid("location"))?,
            cookies,
        })
    }
}

impl ZitadelRedirect {
    /// The answer that sends a page load to the login: `302`, as in all libraries. The
    /// conversion into a response answers `303`, which is for a request that changed state.
    pub fn found<B: Default>(self) -> http::Response<B> {
        let mut response: http::Response<B> = self.into();
        *response.status_mut() = http::StatusCode::FOUND;
        response
    }
}

impl<B: Default> From<ZitadelLoginResult> for http::Response<B> {
    /// Sets the cookies and sends the user to the page that they asked for.
    fn from(result: ZitadelLoginResult) -> Self {
        ZitadelRedirect {
            location: result.return_to,
            cookies: result.cookies,
        }
        .into()
    }
}

impl<B: Default> From<ZitadelRedirect> for http::Response<B> {
    fn from(redirect: ZitadelRedirect) -> Self {
        let mut response = http::Response::new(B::default());
        *response.status_mut() = http::StatusCode::SEE_OTHER;
        let headers = response.headers_mut();
        if let Ok(location) = HeaderValue::from_str(&redirect.location.to_string()) {
            headers.insert(http::header::LOCATION, location);
        }
        // An answer that writes a cookie is for one browser only.
        let cache = if redirect.cookies.is_empty() {
            "no-store"
        } else {
            "private, no-store"
        };
        headers.insert(http::header::CACHE_CONTROL, HeaderValue::from_static(cache));
        for cookie in redirect.cookies {
            headers.append(http::header::SET_COOKIE, cookie);
        }
        response
    }
}

/// The address of the login page of the hosted login, which returns to the asked page.
pub(crate) fn login_page_url(
    login_path: &str,
    request: &http::Uri,
    sign_in: &ZitadelSignInOptions,
) -> String {
    let (path, query) = login_path.split_once('?').unwrap_or((login_path, ""));
    let path = path.split('#').next().unwrap_or_default();
    let path = if path.starts_with('/') {
        path
    } else {
        DEFAULT_LOGIN_PATH
    };
    let decoded = |pair: &str| {
        url::form_urlencoded::parse(pair.as_bytes())
            .next()
            .map(|(name, _)| name.into_owned())
    };
    let kept: Vec<&str> = request
        .query()
        .unwrap_or_default()
        .split('&')
        .filter(|pair| !pair.is_empty() && decoded(pair).as_deref() != Some("next"))
        .collect();
    let mut next = format!("/{}", request.path().trim_start_matches('/'));
    if !kept.is_empty() {
        next.push('?');
        next.push_str(&kept.join("&"));
    }
    let mut pairs: Vec<(String, String)> = url::form_urlencoded::parse(query.as_bytes())
        .into_owned()
        .filter(|(name, _)| name != "next")
        .collect();
    pairs.push(("next".into(), next));
    let options = [
        ("account_name", &sign_in.account_name),
        ("flow_purpose", &sign_in.flow_purpose),
        ("team_id", &sign_in.team_id),
    ];
    for (name, value) in options {
        if let Some(value) = value {
            pairs.retain(|(other, _)| other != name);
            pairs.push((name.into(), value.clone()));
        }
    }
    pairs.sort_by(|a, b| a.0.cmp(&b.0));
    let query = url::form_urlencoded::Serializer::new(String::new())
        .extend_pairs(pairs)
        .finish();
    format!("{path}?{query}")
}

/// True when the query of the login page says that a signed-in user has something to do there.
pub(crate) fn pending_sign_in(query: &str) -> bool {
    url::form_urlencoded::parse(query.as_bytes()).any(|(name, value)| match &*name {
        "flow_purpose" => matches!(&*value, "profiling" | "reauth" | "link_account"),
        "auth_request" | "flow" => true,
        _ => false,
    })
}

/// One login that has started. It is kept in the attempt cookie.
#[derive(Clone, serde::Serialize, serde::Deserialize)]
pub(crate) struct ZitadelLoginAttempt {
    pub(crate) state: String,
    pub(crate) nonce: String,
    pub(crate) verifier: String,
    pub(crate) return_to: String,
    pub(super) created_at: u64,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub(super) team: Option<ZitadelTeamId>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub(crate) assurance: Option<ZitadelAssurance>,
    /// The scopes of the login. A server does not repeat them in its answer when it grants all
    /// of them (RFC 6749 section 5.1).
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub(crate) scopes: Vec<ZitadelScope>,
    /// The APIs that the login asked for, and their ZITADEL v4 projects. The session keeps both.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub(crate) resources: Vec<ZitadelResourceUrl>,
    #[serde(default, skip_serializing_if = "BTreeMap::is_empty")]
    pub(crate) projects: BTreeMap<ZitadelResourceUrl, ZitadelProjectId>,
}

impl ZitadelLoginAttempt {
    /// How long an attempt is valid.
    pub const LIFE: Duration = Duration::from_secs(600);
}

/// Seals the open attempts of one browser into a cookie.
#[derive(Clone)]
pub(crate) struct ZitadelAttemptCookie {
    sealer: ZitadelSealer,
    cookies: Cookies,
}

impl ZitadelAttemptCookie {
    const PURPOSE: &'static str = "attempt";
    const MAX: usize = 5;
    const MAX_LENGTH: usize = 4000;

    /// `redirect_url` decides whether the cookie is `Secure`.
    pub(crate) fn new(sealer: ZitadelSealer, redirect_url: &Url) -> Self {
        Self {
            sealer,
            cookies: Cookies::for_address(redirect_url),
        }
    }

    pub(crate) fn read(&self, parts: &Parts, now: u64) -> Vec<ZitadelLoginAttempt> {
        let mut attempts: Vec<ZitadelLoginAttempt> = Cookies::read(parts)
            .get(self.cookies.name(ATTEMPT_COOKIE))
            .and_then(|v| self.sealer.open(Self::PURPOSE, v).ok())
            .and_then(|v| serde_json::from_slice(&v).ok())
            .unwrap_or_default();
        attempts.retain(|a| a.created_at + ZitadelLoginAttempt::LIFE.as_secs() > now);
        attempts
    }

    /// Keeps the newest attempts that fit.
    pub(crate) fn write(&self, attempts: &[ZitadelLoginAttempt]) -> Result<HeaderValue> {
        let name = self.cookies.name(ATTEMPT_COOKIE);
        let mut list = &attempts[attempts.len().saturating_sub(Self::MAX)..];
        while !list.is_empty() {
            let plain = serde_json::to_vec(list).map_err(|_| ZitadelAuthError::SessionTooLarge)?;
            let value = self.sealer.seal(Self::PURPOSE, &plain)?;
            if value.len() <= Self::MAX_LENGTH {
                return self
                    .cookies
                    .set(name, &value, ZitadelLoginAttempt::LIFE.as_secs());
            }
            list = &list[1..];
        }
        self.cookies.clear(name)
    }
}

#[cfg(test)]
#[path = "redirect_test.rs"]
mod tests;
