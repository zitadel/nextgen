use crate::credential::{ZitadelAccessToken, ZitadelCredential, ZitadelSealer};
use crate::dialect::ZitadelDialect;
use crate::failure::{Result, ZitadelAuthError, ZitadelErrorCode};
use crate::grant::{
    Revocations, ZitadelGrant, ZitadelRefreshGrant, ZitadelTokenClient, ZitadelTokenRenewer,
    ZitadelTokenSet,
};
use crate::identifier::{ZitadelProjectId, ZitadelResourceUrl};
use crate::jose::ZitadelJwt;
use crate::port::ZitadelServices;
use crate::proof::ZitadelDPoPSender;
use crate::session::ZitadelUserSession;
use async_trait::async_trait;
use std::sync::Arc;
use std::time::Duration;

/// Gives a current access token.
#[async_trait]
pub trait ZitadelTokenSource: Send + Sync {
    /// The token.
    async fn token(&self) -> Result<ZitadelAccessToken>;

    /// The sender of the DPoP proofs that the token needs.
    #[doc(hidden)]
    fn dpop(&self) -> Option<ZitadelDPoPSender> {
        None
    }
}

#[async_trait]
impl<T: ZitadelTokenSource + ?Sized> ZitadelTokenSource for Arc<T> {
    async fn token(&self) -> Result<ZitadelAccessToken> {
        (**self).token().await
    }

    fn dpop(&self) -> Option<ZitadelDPoPSender> {
        (**self).dpop()
    }
}

/// The token of the application itself. It is asked for once and reused until it expires.
#[derive(Clone)]
pub struct ZitadelServiceTokenSource {
    client: ZitadelTokenClient,
    grant: Arc<dyn ZitadelGrant>,
    sealer: Option<ZitadelSealer>,
    services: ZitadelServices,
    key: String,
    current: Arc<tokio::sync::Mutex<Option<ZitadelTokenSet>>>,
}

impl ZitadelServiceTokenSource {
    /// Gets the tokens with this credential and not with the one of the application. They are
    /// not shared through the cache, because another credential can be another client.
    #[must_use]
    pub fn credential(mut self, credential: impl ZitadelCredential + 'static) -> Self {
        self.client = self.client.with_credential(Arc::new(credential));
        self.sealer = None;
        self
    }

    const PURPOSE: &'static str = Revocations::PURPOSE;
    /// A token this close to its end is not reused.
    const MARGIN: u64 = 30;
    /// How long a token is taken to live when the server does not say.
    const UNKNOWN_LIFE: u64 = 60;

    /// `key` separates the tokens of different scopes and APIs in a shared cache.
    /// Without a sealer, the token stays in this value only.
    pub fn new(
        client: ZitadelTokenClient,
        grant: impl ZitadelGrant + 'static,
        sealer: Option<ZitadelSealer>,
        services: ZitadelServices,
        key: &str,
    ) -> Self {
        let at = key.find('\0').unwrap_or(key.len());
        Self::bound(client, grant, sealer, services, &key[..at], &key[at..])
    }

    /// `head` names the caller and `tail` the scopes and APIs. The DPoP thumbprint goes
    /// between them: a bound token works with one key only, so keys never share a token.
    pub(crate) fn bound(
        client: ZitadelTokenClient,
        grant: impl ZitadelGrant + 'static,
        sealer: Option<ZitadelSealer>,
        services: ZitadelServices,
        head: &str,
        tail: &str,
    ) -> Self {
        let mut key = head.to_owned();
        if let Some(sender) = client.dpop() {
            key.push_str("\0dpop:");
            key.push_str(sender.thumbprint().as_str());
        }
        key.push_str(tail);
        Self {
            client,
            grant: Arc::new(grant),
            sealer,
            services,
            key: format!(
                "zitadel:token:{}",
                crate::jose::encode(&crate::jose::sha256(key.as_bytes()))
            ),
            current: Arc::default(),
        }
    }

    fn fresh(&self, set: &ZitadelTokenSet) -> bool {
        !set.access_token.reveal().is_empty()
            && !self.client.revocations.has(set.access_token.reveal())
            && self.services.unix_now() + Self::MARGIN < set.expires_at
    }

    async fn cached(&self) -> Option<ZitadelTokenSet> {
        let sealer = self.sealer.as_ref()?;
        self.client
            .revocations
            .watch(&self.key, sealer, &self.services);
        let value = self.services.cache.get(&self.key).await.ok()??;
        let plain = sealer
            .open(Self::PURPOSE, std::str::from_utf8(&value).ok()?)
            .ok()?;
        let cached: CachedToken = serde_json::from_slice(&plain).ok()?;
        Some(ZitadelTokenSet::new(
            ZitadelAccessToken::new(cached.token),
            crate::session::rfc3339(&cached.expires)?,
        ))
    }
}

/// The names are those of all libraries.
#[derive(serde::Serialize, serde::Deserialize)]
#[serde(rename_all = "PascalCase")]
struct CachedToken {
    token: String,
    expires: String,
}

#[async_trait]
impl ZitadelTokenSource for ZitadelServiceTokenSource {
    fn dpop(&self) -> Option<ZitadelDPoPSender> {
        self.client.dpop()
    }

    async fn token(&self) -> Result<ZitadelAccessToken> {
        let mut current = self.current.lock().await;
        if let Some(set) = current.as_ref().filter(|s| self.fresh(s)) {
            return Ok(set.access_token.clone());
        }
        if let Some(set) = self.cached().await.filter(|s| self.fresh(s)) {
            let token = set.access_token.clone();
            *current = Some(set);
            return Ok(token);
        }
        let mut set = self.client.send(self.grant.as_ref()).await?;
        let token = set.access_token.clone();
        let expires_at = set.expires_at;
        if expires_at == 0 {
            set.expires_at = self.services.unix_now() + Self::UNKNOWN_LIFE;
        }
        *current = Some(set);
        // A token is cached only while it can still be reused.
        let life = expires_at.saturating_sub(self.services.unix_now());
        if let Some(sealer) = &self.sealer
            && life > Self::MARGIN
        {
            let plain = serde_json::to_vec(&CachedToken {
                token: token.reveal().to_owned(),
                expires: crate::session::rfc3339_text(expires_at),
            })
            .unwrap_or_default();
            let stored = match sealer.seal(Self::PURPOSE, &plain) {
                Ok(sealed) => {
                    let reuse = Duration::from_secs(life - Self::MARGIN);
                    self.services
                        .cache
                        .put(&self.key, sealed.into(), reuse)
                        .await
                }
                Err(error) => Err(error),
            };
            if stored.is_err() {
                tracing::warn!("token was not cached");
            }
            if self.client.revocations.has(token.reveal()) {
                Revocations::forget(&self.key, sealer, &self.services, token.reveal()).await;
            }
        }
        Ok(token)
    }
}

/// The token of the logged-in user of a session.
struct SessionToken {
    session: ZitadelUserSession,
    dpop: Option<ZitadelDPoPSender>,
}

#[async_trait]
impl ZitadelTokenSource for SessionToken {
    fn dpop(&self) -> Option<ZitadelDPoPSender> {
        self.dpop.clone()
    }

    async fn token(&self) -> Result<ZitadelAccessToken> {
        self.session.access_token().cloned()
    }
}

/// Tokens for single APIs, each with its own audience (RFC 8707).
#[derive(Clone)]
pub struct ZitadelTokens {
    renewer: ZitadelTokenRenewer,
    services: ZitadelServices,
    /// True when a new token cancels the one of the login.
    replaces_login_token: bool,
    login_url: Option<url::Url>,
}

impl ZitadelTokens {
    /// Uses this renewer.
    pub fn new(
        renewer: ZitadelTokenRenewer,
        services: ZitadelServices,
        dialect: &dyn ZitadelDialect,
    ) -> Self {
        // Only ZITADEL v4 needs a scope to name a project.
        let project = "project".parse::<ZitadelProjectId>().expect("an ID");
        let without = dialect.scopes(None, None, &[]);
        let replaces_login_token = dialect
            .scopes(None, None, &[project])
            .iter()
            .any(|s| !without.contains(s));
        Self {
            renewer,
            services,
            replaces_login_token,
            login_url: None,
        }
    }

    /// The route that starts a login, for the address of `login_required`.
    #[must_use]
    pub fn login_url(mut self, url: url::Url) -> Self {
        self.login_url = Some(url);
        self
    }

    /// The token source of a session, for an authorized client.
    pub fn session(&self, session: &ZitadelUserSession) -> Arc<dyn ZitadelTokenSource> {
        Arc::new(SessionToken {
            session: session.clone(),
            dpop: self.renewer.dpop(),
        })
    }

    /// The session with a token for the API. The caller saves the returned session.
    pub async fn access_token_for(
        &self,
        session: &ZitadelUserSession,
        resource: &ZitadelResourceUrl,
    ) -> std::result::Result<ZitadelUserSession, ZitadelResourceTokenError> {
        let now = self.services.unix_now();
        // The login put an entry here for each API that it asked for.
        let held = session
            .resources
            .get(resource)
            .ok_or_else(|| ZitadelAuthError::config_invalid("resource"))?;
        let fresh = !held.access_token.reveal().is_empty()
            && (held.expires_at == 0 || held.expires_at > now + ZitadelServiceTokenSource::MARGIN);
        if fresh {
            return Ok(session.clone());
        }
        let refresh_token = session
            .tokens
            .refresh_token
            .clone()
            .ok_or_else(|| ZitadelAuthError::login_required(None))?;
        let grant = ZitadelRefreshGrant::new(refresh_token)
            .resource(resource.clone())
            .scopes(held.scopes.clone());
        let mut set = match self.renewer.renew(grant).await {
            Ok(set) => set,
            // ZITADEL nextgen grants only the first API of a login, so another one needs a
            // login of its own.
            Err(ZitadelAuthError::ServerRefused {
                server_error,
                server_description,
                ..
            }) if !self.replaces_login_token
                && server_error.as_deref() == Some("invalid_target") =>
            {
                let login_url = self.login_url.clone().map(|mut url| {
                    url.query_pairs_mut()
                        .append_pair("resource", resource.as_str());
                    url
                });
                let login_url = login_url.and_then(|url| url.as_str().parse().ok());
                let server = server_error.map(|error| Box::new((error, server_description)));
                return Err(ZitadelAuthError::LoginRequired { login_url, server }.into());
            }
            Err(error) => return Err(error.into()),
        };
        let mut next = session.clone();
        next.checked_at = now;
        // The server rotates the refresh token of the whole session.
        if let Some(rotated) = set.refresh_token.take() {
            next.tokens.refresh_token = Some(rotated);
        }
        set.id_token = None;
        if set.scopes.is_empty() {
            set.scopes.clone_from(&held.scopes);
        }
        set.project.clone_from(&held.project);
        // ZITADEL v4 cancels the old access token of the login at once, also when the new one
        // is refused for the API.
        if self.replaces_login_token {
            next.tokens.access_token = set.access_token.clone();
            next.tokens.expires_at = set.expires_at;
        }
        // A new JWT must name the API, or on ZITADEL v4 its project.
        let audience = held
            .project
            .as_ref()
            .filter(|_| self.replaces_login_token)
            .map_or_else(|| resource.to_string(), ToString::to_string);
        if let Ok(jwt) = ZitadelJwt::parse(set.access_token.reveal())
            && !jwt
                .unverified_claims()
                .strings("aud")
                .contains(&audience.as_str())
        {
            return Err(ZitadelResourceTokenError {
                error: ZitadelAuthError::token_invalid("aud"),
                // The server has already rotated the refresh token.
                session: Some(Box::new(next)),
            });
        }
        next.resources.insert(resource.clone(), set);
        Ok(next)
    }
}

/// Why there is no token for an API. It turns into [`ZitadelAuthError`] with `?`.
#[derive(Debug)]
pub struct ZitadelResourceTokenError {
    /// What went wrong.
    pub error: ZitadelAuthError,
    /// Set when a new token was refused. Save this session, because it holds the new refresh
    /// token.
    pub session: Option<Box<ZitadelUserSession>>,
}

impl ZitadelResourceTokenError {
    /// The code of the error.
    pub fn code(&self) -> ZitadelErrorCode {
        self.error.code()
    }
}

impl std::fmt::Display for ZitadelResourceTokenError {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        self.error.fmt(f)
    }
}

impl std::error::Error for ZitadelResourceTokenError {}

impl From<ZitadelAuthError> for ZitadelResourceTokenError {
    fn from(error: ZitadelAuthError) -> Self {
        Self {
            error,
            session: None,
        }
    }
}

impl From<ZitadelResourceTokenError> for ZitadelAuthError {
    fn from(refused: ZitadelResourceTokenError) -> Self {
        refused.error
    }
}

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "token_test.rs"]
mod tests;
