//! The settings of an application.

use std::collections::HashMap;
use std::ffi::{OsStr, OsString};
use std::time::Duration;

use url::Url;

use crate::credential::ZitadelSecret;
use crate::failure::{Result, ZitadelAuthError};
use crate::identifier::{ZitadelClientId, ZitadelIssuer, ZitadelScope, secure_url};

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
}

impl ZitadelAuthConfig {
    /// The accepted difference of the clocks, when no other is set.
    pub const DEFAULT_LEEWAY: Duration = Duration::from_secs(60);

    /// The two values that every application needs.
    pub fn new(issuer: ZitadelIssuer, client_id: ZitadelClientId) -> Self {
        Self {
            issuer,
            client_id,
            client_secret: None,
            web_login: None,
            scopes: Vec::new(),
            leeway: Self::DEFAULT_LEEWAY,
        }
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

    /// The accepted clock difference.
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
            need(name)?
                .parse()
                .map(Duration::from_secs)
                .map_err(|_| ZitadelAuthError::config_invalid(name))
        };
        let mut config = Self::new(
            need("ZITADEL_ISSUER")?.parse()?,
            need("ZITADEL_CLIENT_ID")?.parse()?,
        );
        if let Some(secret) = get("ZITADEL_CLIENT_SECRET")? {
            // Set but empty means that a value was lost.
            if secret.is_empty() {
                return Err(ZitadelAuthError::config_invalid("ZITADEL_CLIENT_SECRET"));
            }
            config.client_secret = Some(ZitadelSecret::new(secret));
        }
        if let Some(redirect_url) = get("ZITADEL_REDIRECT_URL")?.filter(|v| !v.is_empty()) {
            let secrets = need("ZITADEL_SECRET")?;
            let lifetime = ZitadelLifetime {
                idle: seconds("ZITADEL_SESSION_IDLE")?,
                max: seconds("ZITADEL_SESSION_MAX")?,
            };
            config = config.web_login(ZitadelWebLogin::new(
                &redirect_url,
                secrets.split(',').map(ZitadelSecret::new),
                lifetime,
            )?);
        }
        Ok(config)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn read(pairs: &[(&str, &str)]) -> Result<ZitadelAuthConfig> {
        ZitadelAuthConfig::from_env(pairs.iter().map(|p| (p.0.into(), p.1.into())))
    }

    #[test]
    fn variables_build_a_web_login() {
        let secret = "s".repeat(32);
        let config = read(&[
            ("ZITADEL_ISSUER", "https://issuer.test"),
            ("ZITADEL_CLIENT_ID", "app"),
            ("ZITADEL_REDIRECT_URL", "https://app.test/auth/callback"),
            ("ZITADEL_SECRET", &secret),
            ("ZITADEL_SESSION_IDLE", "60"),
            ("ZITADEL_SESSION_MAX", "600"),
        ])
        .unwrap();
        assert_eq!(config.web_login.unwrap().lifetime().max.as_secs(), 600);
    }

    #[test]
    fn an_empty_client_secret_is_refused() {
        let error = read(&[
            ("ZITADEL_ISSUER", "https://issuer.test"),
            ("ZITADEL_CLIENT_ID", "app"),
            ("ZITADEL_CLIENT_SECRET", ""),
        ])
        .unwrap_err();
        assert!(error.to_string().contains("ZITADEL_CLIENT_SECRET"));
    }

    #[test]
    fn a_lifetime_and_a_return_path_are_checked() {
        let secrets = [ZitadelSecret::new("s".repeat(32))];
        let short = Duration::from_secs(1);
        let bad = ZitadelLifetime {
            idle: Duration::from_secs(2),
            max: short,
        };
        assert!(ZitadelWebLogin::new("https://a.test/cb", secrets.clone(), bad).is_err());
        let good = ZitadelLifetime {
            idle: short,
            max: short,
        };
        let web = ZitadelWebLogin::new("https://a.test/cb", secrets, good).unwrap();
        assert!(web.default_return_to("//evil.test").is_err());
    }
}
