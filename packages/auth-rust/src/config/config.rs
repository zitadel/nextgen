use crate::credential::ZitadelSecret;
use crate::failure::{Result, ZitadelAuthError};
use crate::identifier::{
    ZitadelClientId, ZitadelIssuer, ZitadelProjectId, ZitadelScope, secure_url,
};
use std::collections::HashMap;
use std::ffi::{OsStr, OsString};
use std::time::Duration;
use url::Url;

/// How long a session lives. Both values are named, so they cannot swap.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct ZitadelLifetime {
    /// The longest time between two requests.
    pub idle: Duration,
    /// The longest life of a session.
    pub max: Duration,
}

impl ZitadelLifetime {
    /// The longest time between two requests. Set the longest life with `max`.
    pub fn idle(idle: Duration) -> Self {
        Self { idle, max: idle }
    }

    /// The longest life of a session.
    #[must_use]
    pub fn max(mut self, max: Duration) -> Self {
        self.max = max;
        self
    }

    fn check(self) -> Result<()> {
        if self.idle.is_zero() {
            return Err(ZitadelAuthError::config_invalid("lifetime.idle"));
        }
        if self.max < self.idle {
            return Err(ZitadelAuthError::config_invalid("lifetime.max"));
        }
        Ok(())
    }
}

/// The login page of the application, when no other is set.
pub const DEFAULT_LOGIN_PATH: &str = "/login";

/// The time limit of each call of the hosted login, when no other is set.
pub const DEFAULT_PROXY_TIMEOUT: Duration = Duration::from_secs(5);

/// A path of this application: it starts with one `/`, and has no empty, `.` or `..` segment.
///
/// # Errors
/// `config_invalid` for another value.
pub fn parse_local_path(value: &str) -> Result<String> {
    let invalid = || ZitadelAuthError::config_invalid("path");
    let plain = value.starts_with('/')
        && !value.starts_with("//")
        && !value
            .chars()
            .any(|c| c == '\\' || c <= '\u{1f}' || c == '\u{7f}');
    if !plain {
        return Err(invalid());
    }
    let path = value.split(['?', '#']).next().unwrap_or_default();
    let mut segments: Vec<&str> = path.split('/').skip(1).collect();
    segments.pop_if(|last| last.is_empty());
    let odd = segments.iter().any(|segment| {
        let segment = segment.to_ascii_lowercase().replace("%2e", ".");
        matches!(segment.as_str(), "" | "." | "..")
    });
    if odd {
        return Err(invalid());
    }
    Ok(value.to_owned())
}

/// What the login page of the hosted login is asked to show.
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct ZitadelSignInOptions {
    pub(crate) account_name: Option<String>,
    pub(crate) flow_purpose: Option<String>,
    pub(crate) team_id: Option<String>,
}

impl ZitadelSignInOptions {
    /// No options.
    pub fn new() -> Self {
        Self::default()
    }

    /// The name to fill in.
    #[must_use]
    pub fn account_name(mut self, value: impl Into<String>) -> Self {
        self.account_name = Some(value.into()).filter(|v| !v.is_empty());
        self
    }

    /// Why the user signs in: `login`, `register`, `recovery`, `profiling`, `reauth` or
    /// `link_account`.
    #[must_use]
    pub fn flow_purpose(mut self, value: impl Into<String>) -> Self {
        self.flow_purpose = Some(value.into()).filter(|v| !v.is_empty());
        self
    }

    /// The team to sign in to.
    #[must_use]
    pub fn team_id(mut self, value: impl Into<String>) -> Self {
        self.team_id = Some(value.into()).filter(|v| !v.is_empty());
        self
    }

    /// Checks the values.
    ///
    /// # Errors
    /// `config_invalid` with the name of the value.
    pub fn validate(&self) -> Result<()> {
        const PURPOSES: [&str; 6] = [
            "login",
            "register",
            "recovery",
            "profiling",
            "reauth",
            "link_account",
        ];
        let fits = |value: &str, limit: usize| {
            value.chars().count() <= limit
                && !value.chars().any(|c| {
                    c.is_control()
                        || matches!(c, '\u{200e}' | '\u{200f}' | '\u{061c}')
                        || matches!(c, '\u{202a}'..='\u{202e}' | '\u{2066}'..='\u{2069}')
                })
        };
        let checks = [
            (
                "flow_purpose",
                self.flow_purpose
                    .as_deref()
                    .is_none_or(|v| PURPOSES.contains(&v)),
            ),
            (
                "account_name",
                self.account_name.as_deref().is_none_or(|v| fits(v, 254)),
            ),
            (
                "team_id",
                self.team_id.as_deref().is_none_or(|v| fits(v, 128)),
            ),
        ];
        match checks.iter().find(|(_, good)| !good) {
            Some((field, _)) => Err(ZitadelAuthError::config_invalid(*field)),
            None => Ok(()),
        }
    }
}

/// The settings that only web login needs.
#[derive(Debug, Clone)]
pub struct ZitadelWebLogin {
    pub(crate) redirect_url: Url,
    pub(crate) secrets: Vec<ZitadelSecret>,
    pub(crate) lifetime: ZitadelLifetime,
    pub(crate) default_return_to: String,
}

impl ZitadelWebLogin {
    /// The public address of the callback, the cookie keys and the lifetime.
    pub fn new(
        redirect_url: &str,
        secrets: impl IntoIterator<Item = ZitadelSecret>,
        lifetime: ZitadelLifetime,
    ) -> Result<Self> {
        lifetime.check()?;
        let secrets: Vec<_> = secrets.into_iter().collect();
        if secrets.is_empty() || secrets.iter().any(|s| s.reveal().len() < 32) {
            return Err(ZitadelAuthError::config_invalid("secrets"));
        }
        Ok(Self {
            redirect_url: secure_url(redirect_url, "redirect_url")?,
            secrets,
            lifetime,
            default_return_to: "/".to_owned(),
        })
    }

    /// The page after login when none or an unsafe one is asked for. A relative path.
    pub fn default_return_to(mut self, path: &str) -> Result<Self> {
        if !path.starts_with('/') || path.starts_with("//") || path.contains('\\') {
            return Err(ZitadelAuthError::config_invalid("default_return_to"));
        }
        path.clone_into(&mut self.default_return_to);
        Ok(self)
    }

    /// The callback address.
    pub fn redirect_url(&self) -> &Url {
        &self.redirect_url
    }

    /// The cookie keys.
    pub fn secrets(&self) -> &[ZitadelSecret] {
        &self.secrets
    }

    /// The lifetime of a session.
    pub fn lifetime(&self) -> ZitadelLifetime {
        self.lifetime
    }
}

/// The settings of `ZitadelAuth`.
#[derive(Debug, Clone)]
pub struct ZitadelAuthConfig {
    pub(crate) issuer: ZitadelIssuer,
    pub(crate) client_id: ZitadelClientId,
    pub(crate) client_secret: Option<ZitadelSecret>,
    pub(crate) web_login: Option<ZitadelWebLogin>,
    pub(crate) scopes: Vec<ZitadelScope>,
    pub(crate) leeway: Duration,
    pub(crate) project_id: Option<ZitadelProjectId>,
    pub(crate) project_secret: Option<ZitadelSecret>,
    pub(crate) redirect_url: Option<Url>,
    pub(crate) login_path: String,
    pub(crate) sign_in: ZitadelSignInOptions,
    pub(crate) trust_forwarded_headers: bool,
    pub(crate) proxy_timeout: Duration,
    pub(crate) default_return_to: String,
}

impl ZitadelAuthConfig {
    /// The accepted difference of the clocks, when no other is set.
    pub const DEFAULT_LEEWAY: Duration = Duration::from_secs(60);

    /// A longer leeway keeps expired tokens in use.
    pub(crate) const MAX_LEEWAY: Duration = Duration::from_mins(5);

    /// The two values that every application needs.
    pub fn new(issuer: ZitadelIssuer, client_id: ZitadelClientId) -> Self {
        Self {
            issuer,
            client_id,
            client_secret: None,
            web_login: None,
            scopes: Vec::new(),
            leeway: Self::DEFAULT_LEEWAY,
            project_id: None,
            project_secret: None,
            redirect_url: None,
            login_path: DEFAULT_LOGIN_PATH.to_owned(),
            sign_in: ZitadelSignInOptions::default(),
            trust_forwarded_headers: false,
            proxy_timeout: DEFAULT_PROXY_TIMEOUT,
            default_return_to: "/".to_owned(),
        }
    }

    /// The hosted login: the web components sign in on a page of the application, and there is
    /// no OIDC client.
    pub fn hosted(
        url: ZitadelIssuer,
        project_id: ZitadelProjectId,
        project_secret: ZitadelSecret,
    ) -> Self {
        let mut config = Self::new(url, ZitadelClientId::new(""));
        config.project_id = Some(project_id);
        config.project_secret = Some(project_secret);
        config
    }

    /// True for the hosted login: a project and no client.
    pub fn is_hosted(&self) -> bool {
        self.client_id.as_str().is_empty() && self.project_id.is_some()
    }

    /// The page of the application with the login web component. The default is `/login`.
    #[must_use]
    pub fn login_path(mut self, path: impl Into<String>) -> Self {
        self.login_path = path.into();
        self
    }

    /// What the login page is asked to show.
    #[must_use]
    pub fn sign_in(mut self, sign_in: ZitadelSignInOptions) -> Self {
        self.sign_in = sign_in;
        self
    }

    /// The public address of the application, for the hosted login. Without it, each request
    /// names the address.
    #[must_use]
    pub fn redirect_url(mut self, url: Url) -> Self {
        self.redirect_url = Some(url);
        self
    }

    /// Reads the address of a request from `X-Forwarded-Proto` and `-Host`, behind a proxy
    /// that sets them.
    #[must_use]
    pub fn trust_forwarded_headers(mut self) -> Self {
        self.trust_forwarded_headers = true;
        self
    }

    /// The time limit of each call of the hosted login. The default is 5 seconds.
    #[must_use]
    pub fn proxy_timeout(mut self, timeout: Duration) -> Self {
        self.proxy_timeout = timeout;
        self
    }

    /// The page after a logout of the hosted login when none is asked for. A relative path,
    /// `/` by default. With web login, `ZitadelWebLogin::default_return_to` names it.
    #[must_use]
    pub fn default_return_to(mut self, path: impl Into<String>) -> Self {
        self.default_return_to = path.into();
        self
    }

    /// The project of the hosted login.
    pub fn project_id(&self) -> Option<&ZitadelProjectId> {
        self.project_id.as_ref()
    }

    /// Checks the settings of the hosted login.
    pub(crate) fn check_hosted(&self) -> Result<()> {
        if self
            .project_id
            .as_ref()
            .is_none_or(|p| p.as_str().is_empty())
        {
            return Err(ZitadelAuthError::config_invalid("project_id"));
        }
        if self
            .project_secret
            .as_ref()
            .is_none_or(|s| s.reveal().is_empty())
        {
            return Err(ZitadelAuthError::config_invalid("project_secret"));
        }
        self.check_pages()?;
        if !self.default_return_to.starts_with('/')
            || self.default_return_to.starts_with("//")
            || self.default_return_to.contains('\\')
        {
            return Err(ZitadelAuthError::config_invalid("default_return_to"));
        }
        Ok(())
    }

    /// Checks what a hosted session needs, with and without web login.
    pub(crate) fn check_pages(&self) -> Result<()> {
        parse_local_path(&self.login_path)
            .map_err(|_| ZitadelAuthError::config_invalid("login_path"))?;
        self.sign_in.validate()?;
        if self.proxy_timeout.is_zero() {
            return Err(ZitadelAuthError::config_invalid("proxy_timeout"));
        }
        Ok(())
    }

    /// Turns on web login.
    #[must_use]
    pub fn web_login(mut self, web_login: ZitadelWebLogin) -> Self {
        self.web_login = Some(web_login);
        self
    }

    /// Scopes of every login, next to `openid`. They replace the default `offline_access`, so
    /// name it too when the application needs a refresh token.
    #[must_use]
    pub fn scopes(mut self, scopes: impl IntoIterator<Item = ZitadelScope>) -> Self {
        self.scopes = scopes.into_iter().collect();
        self
    }

    /// The accepted clock difference, at most 5 minutes.
    #[must_use]
    pub fn leeway(mut self, leeway: Duration) -> Self {
        self.leeway = leeway;
        self
    }

    /// The login server.
    pub fn issuer(&self) -> &ZitadelIssuer {
        &self.issuer
    }

    /// The application.
    pub fn client_id(&self) -> &ZitadelClientId {
        &self.client_id
    }

    /// Reads the `ZITADEL_*` variables, such as from `std::env::vars_os()`.
    /// A set `ZITADEL_CLIENT_SECRET` makes the application confidential.
    pub fn from_env(variables: impl IntoIterator<Item = (OsString, OsString)>) -> Result<Self> {
        let variables: HashMap<OsString, OsString> = variables.into_iter().collect();
        let get = |name: &'static str| -> Result<Option<String>> {
            variables
                .get(OsStr::new(name))
                .map(|v| {
                    v.to_str()
                        .map(str::to_owned)
                        .ok_or_else(|| ZitadelAuthError::config_invalid(name))
                })
                .transpose()
        };
        let need = |name: &'static str| {
            get(name)?
                .filter(|v| !v.is_empty())
                .ok_or_else(|| ZitadelAuthError::config_invalid(name))
        };
        let seconds = |name: &'static str| {
            get(name)?
                .map(|v| {
                    Some(&v)
                        .filter(|v| v.starts_with(|c| matches!(c, '1'..='9')))
                        .and_then(|v| v.parse::<i32>().ok())
                        .and_then(|s| u64::try_from(s).ok())
                        .filter(|s| *s > 0)
                        .map(Duration::from_secs)
                        .ok_or_else(|| ZitadelAuthError::config_invalid(name))
                })
                .transpose()
        };
        let given =
            |name: &'static str| -> Result<bool> { Ok(get(name)?.is_some_and(|v| !v.is_empty())) };
        // A project without a client is the hosted login, which reads no OIDC setting.
        if !given("ZITADEL_CLIENT_ID")? && given("ZITADEL_PROJECT_ID")? {
            let url = need("ZITADEL_URL")?
                .parse()
                .map_err(|_| ZitadelAuthError::config_invalid("ZITADEL_URL"))?;
            let project = need("ZITADEL_PROJECT_ID")?.parse()?;
            let secret = ZitadelSecret::new(need("ZITADEL_PROJECT_SECRET")?);
            return Ok(Self::hosted(url, project, secret));
        }
        let issuer: ZitadelIssuer = need("ZITADEL_ISSUER")?.parse()?;
        // Without a client ID the settings protect an API. Login and logout then fail with
        // `config_invalid` for `client_id`, and a secret or a web login needs the client ID.
        let client_id = if get("ZITADEL_CLIENT_ID")?.is_some() {
            need("ZITADEL_CLIENT_ID")?.parse()?
        } else {
            let needs_client = [
                "ZITADEL_CLIENT_SECRET",
                "ZITADEL_REDIRECT_URL",
                "ZITADEL_SECRET",
                "ZITADEL_SESSION_IDLE",
                "ZITADEL_SESSION_MAX",
            ];
            if needs_client
                .iter()
                .any(|name| variables.contains_key(OsStr::new(name)))
            {
                return Err(ZitadelAuthError::config_invalid("ZITADEL_CLIENT_ID"));
            }
            ZitadelClientId::new("")
        };
        let mut config = Self::new(issuer, client_id);
        if let Some(secret) = get("ZITADEL_CLIENT_SECRET")? {
            // Set but empty means that a value was lost.
            if secret.is_empty() {
                return Err(ZitadelAuthError::config_invalid("ZITADEL_CLIENT_SECRET"));
            }
            config.client_secret = Some(ZitadelSecret::new(secret));
        }
        let secrets = get("ZITADEL_SECRET")?
            .map(|list| {
                list.split(',')
                    .map(|part| match part.trim() {
                        "" => Err(ZitadelAuthError::config_invalid("ZITADEL_SECRET")),
                        part => Ok(ZitadelSecret::new(part)),
                    })
                    .collect::<Result<Vec<_>>>()
            })
            .transpose()?
            .unwrap_or_default();
        // One of the four asks for a web login, which needs all of them.
        let web = [
            "ZITADEL_REDIRECT_URL",
            "ZITADEL_SECRET",
            "ZITADEL_SESSION_IDLE",
            "ZITADEL_SESSION_MAX",
        ];
        if web
            .iter()
            .any(|name| variables.contains_key(OsStr::new(name)))
        {
            let redirect_url = need("ZITADEL_REDIRECT_URL")?;
            need("ZITADEL_SECRET")?;
            let lifetime = |name: &'static str| {
                seconds(name)?.ok_or_else(|| ZitadelAuthError::config_invalid(name))
            };
            let idle = lifetime("ZITADEL_SESSION_IDLE")?;
            let max = lifetime("ZITADEL_SESSION_MAX")?;
            config = config.web_login(ZitadelWebLogin::new(
                &redirect_url,
                secrets,
                ZitadelLifetime { idle, max },
            )?);
        }
        Ok(config)
    }
}

#[cfg(test)]
#[path = "config_test.rs"]
mod tests;
