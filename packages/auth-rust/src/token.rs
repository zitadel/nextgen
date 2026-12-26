//! Access tokens for calls that the application makes.

use std::sync::Arc;
use std::time::Duration;

use async_trait::async_trait;
use bytes::Bytes;

use crate::credential::{ZitadelAccessToken, ZitadelCredential, ZitadelSealer};
use crate::dialect::ZitadelDialect;
use crate::failure::{Result, ZitadelAuthError, ZitadelErrorCode};
use crate::grant::{
    ZitadelGrant, ZitadelRefreshGrant, ZitadelTokenClient, ZitadelTokenRenewer, ZitadelTokenSet,
};
use crate::identifier::{ZitadelProjectId, ZitadelResourceUrl};
use crate::jose::ZitadelJwt;
use crate::port::{ZitadelHttpClient, ZitadelServices};
use crate::proof::ZitadelProofSender;
use crate::session::ZitadelUserSession;

/// Gives a current access token.
#[async_trait]
pub trait ZitadelTokenSource: Send + Sync {
    /// The token.
    async fn token(&self) -> Result<ZitadelAccessToken>;
}

#[async_trait]
impl<T: ZitadelTokenSource + ?Sized> ZitadelTokenSource for Arc<T> {
    async fn token(&self) -> Result<ZitadelAccessToken> {
        (**self).token().await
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

    const PURPOSE: &'static str = "service-token";
    /// A token this close to its end is not reused.
    const MARGIN: u64 = 60;

    /// `key` separates the tokens of different scopes and APIs in a shared cache.
    /// Without a sealer, the token stays in this value only.
    pub fn new(
        client: ZitadelTokenClient,
        grant: impl ZitadelGrant + 'static,
        sealer: Option<ZitadelSealer>,
        services: ZitadelServices,
        key: &str,
    ) -> Self {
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
        set.expires_at > self.services.unix_now() + Self::MARGIN
    }

    async fn cached(&self) -> Option<ZitadelTokenSet> {
        let sealer = self.sealer.as_ref()?;
        let value = self.services.cache.get(&self.key).await.ok()??;
        let plain = sealer
            .open(Self::PURPOSE, std::str::from_utf8(&value).ok()?)
            .ok()?;
        let cached: CachedToken = serde_json::from_slice(&plain).ok()?;
        Some(ZitadelTokenSet::new(
            ZitadelAccessToken::new(cached.token),
            crate::hosted::rfc3339(&cached.expires)?,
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
        let set = self.client.send(self.grant.as_ref()).await?;
        if let Some(sealer) = &self.sealer {
            let plain = serde_json::to_vec(&CachedToken {
                token: set.access_token.reveal().to_owned(),
                expires: crate::hosted::rfc3339_text(set.expires_at),
            })
            .unwrap_or_default();
            let life = set.expires_at.saturating_sub(self.services.unix_now());
            let sealed = sealer.seal(Self::PURPOSE, &plain)?;
            self.services
                .cache
                .put(&self.key, sealed.into(), Duration::from_secs(life.max(1)))
                .await?;
        }
        let token = set.access_token.clone();
        *current = Some(set);
        Ok(token)
    }
}

/// The token of the logged-in user of a session.
struct SessionToken {
    session: ZitadelUserSession,
}

#[async_trait]
impl ZitadelTokenSource for SessionToken {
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
            && held.expires_at > now + ZitadelServiceTokenSource::MARGIN;
        if fresh {
            return Ok(session.clone());
        }
        let refresh_token = session
            .tokens
            .refresh_token
            .clone()
            .ok_or_else(|| ZitadelAuthError::login_required(None))?;
        let grant = ZitadelRefreshGrant::new(refresh_token).resource(resource.clone());
        let mut set = match self.renewer.renew(grant).await {
            Ok(set) => set,
            // ZITADEL nextgen grants only the first API of a login, so another one needs a
            // login of its own.
            Err(ZitadelAuthError::ServerRefused { server_error, .. })
                if !self.replaces_login_token
                    && server_error.as_deref() == Some("invalid_target") =>
            {
                let login_url = self.login_url.clone().map(|mut url| {
                    url.query_pairs_mut()
                        .append_pair("resource", resource.as_str());
                    url
                });
                return Err(ZitadelAuthError::login_required(login_url).into());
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

/// Sends requests with a token in the `Authorization` header.
#[derive(Clone)]
pub struct ZitadelAuthorizedClient<C> {
    inner: C,
    source: Arc<dyn ZitadelTokenSource>,
    origin: url::Origin,
    proof: Option<Arc<dyn ZitadelProofSender>>,
}

impl<C: ZitadelHttpClient> ZitadelAuthorizedClient<C> {
    /// The token goes only to the origin of `api`.
    pub fn new(
        inner: C,
        source: impl ZitadelTokenSource + 'static,
        api: &ZitadelResourceUrl,
    ) -> Result<Self> {
        Ok(Self {
            inner,
            source: Arc::new(source),
            origin: url::Url::parse(api.as_str())?.origin(),
            proof: None,
        })
    }

    /// Adds a proof to each request to the API, such as an HTTP signature.
    #[must_use]
    pub fn proof(mut self, sender: impl ZitadelProofSender + 'static) -> Self {
        self.proof = Some(Arc::new(sender));
        self
    }
}

#[async_trait]
impl<C: ZitadelHttpClient> ZitadelHttpClient for ZitadelAuthorizedClient<C> {
    async fn send(&self, mut request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        let target = url::Url::parse(&request.uri().to_string())?;
        if target.origin() == self.origin {
            let token = self.source.token().await?;
            let mut value = http::HeaderValue::from_str(&format!("Bearer {}", token.reveal()))?;
            value.set_sensitive(true);
            request
                .headers_mut()
                .insert(http::header::AUTHORIZATION, value);
            if let Some(proof) = &self.proof {
                request = proof.prove(request, Some(&token), None).await?;
            }
        }
        self.inner.send(request).await
    }
}

#[cfg(test)]
#[cfg(feature = "tokio")]
mod tests {
    use super::*;
    use crate::dialect::{ZitadelV4Dialect, ZitadelV5Dialect};
    use crate::grant::tests::client;
    use crate::grant::{ZitadelServiceGrant, ZitadelTokenRenewer, ZitadelTokenSet};
    use crate::testkit::{ZitadelFixedClock, ZitadelScriptedTransport, services};
    use serde_json::json;

    #[tokio::test]
    async fn a_service_token_is_reused_until_shortly_before_its_end() {
        let transport = ZitadelScriptedTransport::default();
        let clock = ZitadelFixedClock::at(1000);
        let services = services(transport.clone(), clock.clone());
        transport.answer(
            200,
            &json!({"issuer": "https://issuer.test", "token_endpoint": "https://issuer.test/token",
                    "jwks_uri": "https://issuer.test/keys"}),
        );
        transport.answer(200, &json!({"access_token": "a", "expires_in": 120}));
        transport.answer(200, &json!({"access_token": "b", "expires_in": 120}));
        let (client, _) = client(&services);
        let cache = services.cache.clone();
        let secret = crate::credential::ZitadelSecret::new("s".repeat(32));
        let sealer = crate::credential::ZitadelSealer::new(&[secret]).unwrap();
        let source = ZitadelServiceTokenSource::new(
            client,
            ZitadelServiceGrant::default(),
            Some(sealer.clone()),
            services,
            "",
        );
        assert_eq!(source.token().await.unwrap().reveal(), "a");
        assert_eq!(source.token().await.unwrap().reveal(), "a");
        // Other libraries read this value from a shared cache.
        let key = format!(
            "zitadel:token:{}",
            crate::jose::encode(&crate::jose::sha256(b""))
        );
        let value = cache.get(&key).await.unwrap().unwrap();
        let plain = sealer
            .open(
                ZitadelServiceTokenSource::PURPOSE,
                std::str::from_utf8(&value).unwrap(),
            )
            .unwrap();
        assert_eq!(
            serde_json::from_slice::<serde_json::Value>(&plain).unwrap(),
            json!({"Token": "a", "Expires": "1970-01-01T00:18:40Z"})
        );
        clock.advance(Duration::from_secs(61));
        assert_eq!(source.token().await.unwrap().reveal(), "b");
    }

    #[tokio::test]
    async fn the_token_stays_at_its_origin() {
        struct Fixed;
        #[async_trait]
        impl ZitadelTokenSource for Fixed {
            async fn token(&self) -> Result<ZitadelAccessToken> {
                Ok(ZitadelAccessToken::new("t"))
            }
        }
        #[derive(Clone, Default)]
        struct Seen(Arc<std::sync::Mutex<Vec<bool>>>);
        #[async_trait]
        impl ZitadelHttpClient for Seen {
            async fn send(&self, r: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
                self.0
                    .lock()
                    .unwrap()
                    .push(r.headers().contains_key("authorization"));
                Ok(http::Response::new(Bytes::new()))
            }
        }
        let seen = Seen::default();
        let api = "https://api.test/orders".parse().unwrap();
        let client = ZitadelAuthorizedClient::new(seen.clone(), Fixed, &api).unwrap();
        for url in ["https://api.test/x", "https://other.test/x"] {
            client
                .send(http::Request::get(url).body(Bytes::new()).unwrap())
                .await
                .unwrap();
        }
        assert_eq!(*seen.0.lock().unwrap(), [true, false]);
    }

    const API: &str = "https://api.test";

    /// An unsigned token of this audience. The library does not verify it here.
    fn jwt(audience: &str) -> String {
        let part = |value: serde_json::Value| crate::jose::encode(value.to_string().as_bytes());
        format!(
            "{}.{}.",
            part(json!({"alg": "none"})),
            part(json!({"aud": audience}))
        )
    }

    async fn renewed(
        resource: &str,
        project: Option<&str>,
        audience: &str,
        v4: bool,
    ) -> std::result::Result<ZitadelUserSession, ZitadelResourceTokenError> {
        let dialect: Arc<dyn ZitadelDialect> = if v4 {
            Arc::new(ZitadelV4Dialect)
        } else {
            Arc::new(ZitadelV5Dialect)
        };
        let transport = ZitadelScriptedTransport::default();
        let services = services(transport.clone(), ZitadelFixedClock::at(1000));
        transport.answer(
            200,
            &json!({"issuer": "https://issuer.test", "token_endpoint": "https://issuer.test/token",
                    "jwks_uri": "https://issuer.test/keys"}),
        );
        transport.answer(
            200,
            &json!({"access_token": jwt(audience), "expires_in": 120, "refresh_token": "next"}),
        );
        let (client, _) = client(&services);
        let tokens = ZitadelTokens::new(
            ZitadelTokenRenewer::new(client, None, services.clone()),
            services,
            dialect.as_ref(),
        );
        let mut login = ZitadelTokenSet::new(ZitadelAccessToken::new("main"), 2000);
        login.refresh_token = Some(crate::credential::ZitadelRefreshToken::new("refresh"));
        let mut session = ZitadelUserSession::new("s".parse()?, "ada".parse()?, login, 1000);
        let mut held = ZitadelTokenSet::new(ZitadelAccessToken::new(""), 0);
        held.project = project.map(|p| p.parse().unwrap());
        session.resources.insert(resource.parse()?, held);
        tokens.access_token_for(&session, &resource.parse()?).await
    }

    #[tokio::test]
    async fn an_api_without_its_own_grant_needs_a_login_for_it() {
        for (dialect, held, code) in [
            (false, "", "login_required"),
            // The grant can end after the first token.
            (false, "old", "login_required"),
            (true, "", "server_refused"),
        ] {
            let dialect: &dyn ZitadelDialect = if dialect {
                &ZitadelV4Dialect
            } else {
                &ZitadelV5Dialect
            };
            let transport = ZitadelScriptedTransport::default();
            let services = services(transport.clone(), ZitadelFixedClock::at(1000));
            transport.answer(
                200,
                &json!({"issuer": "https://issuer.test", "token_endpoint": "https://issuer.test/token",
                        "jwks_uri": "https://issuer.test/keys"}),
            );
            transport.answer(400, &json!({"error": "invalid_target"}));
            let (client, _) = client(&services);
            let tokens = ZitadelTokens::new(
                ZitadelTokenRenewer::new(client, None, services.clone()),
                services,
                dialect,
            )
            .login_url("https://app.test/auth/login".parse().unwrap());
            let mut login = ZitadelTokenSet::new(ZitadelAccessToken::new("main"), 2000);
            login.refresh_token = Some(crate::credential::ZitadelRefreshToken::new("refresh"));
            let mut session =
                ZitadelUserSession::new("s".parse().unwrap(), "ada".parse().unwrap(), login, 1000);
            let set = ZitadelTokenSet::new(ZitadelAccessToken::new(held), 0);
            session.resources.insert(API.parse().unwrap(), set);

            let error = tokens
                .access_token_for(&session, &API.parse().unwrap())
                .await
                .unwrap_err();

            assert_eq!(error.code().as_str(), code);
            if let ZitadelAuthError::LoginRequired { login_url, .. } = error.error {
                assert_eq!(
                    login_url.unwrap().as_str(),
                    "https://app.test/auth/login?resource=https%3A%2F%2Fapi.test"
                );
            }
        }
    }

    #[tokio::test]
    async fn a_resource_that_the_login_did_not_ask_for_is_refused() {
        let transport = ZitadelScriptedTransport::default();
        let services = services(transport.clone(), ZitadelFixedClock::at(1000));
        let (client, _) = client(&services);
        let tokens = ZitadelTokens::new(
            ZitadelTokenRenewer::new(client, None, services.clone()),
            services,
            &ZitadelV4Dialect,
        );
        let mut login = ZitadelTokenSet::new(ZitadelAccessToken::new("main"), 2000);
        login.refresh_token = Some(crate::credential::ZitadelRefreshToken::new("refresh"));
        let session =
            ZitadelUserSession::new("s".parse().unwrap(), "ada".parse().unwrap(), login, 1000);
        let error = tokens
            .access_token_for(&session, &API.parse().unwrap())
            .await
            .unwrap_err();
        assert_eq!(error.code().as_str(), "config_invalid");
    }

    /// The shared cases. Only a v4 login keeps the project in the session.
    #[tokio::test]
    async fn a_new_token_must_name_the_api_or_its_project() {
        let path = concat!(
            env!("CARGO_MANIFEST_DIR"),
            "/../auth-testdata/vectors/resources.json"
        );
        let vectors: serde_json::Value =
            serde_json::from_slice(&std::fs::read(path).unwrap()).unwrap();
        for case in vectors["audience"].as_array().unwrap() {
            let name = case["name"].as_str().unwrap();
            let project = case["project"].as_str().filter(|_| case["dialect"] == "v4");
            let audience = case["aud"][0].as_str().unwrap();
            let resource = case["resource"].as_str().unwrap();
            let v4 = case["dialect"] == "v4";
            // With ZITADEL v4 the new token replaces the one of the login, also when refused.
            let replaced = |session: &ZitadelUserSession| {
                let main = session.tokens.access_token.reveal();
                let new = jwt(audience);
                assert_eq!(main, if v4 { new.as_str() } else { "main" }, "{name}");
            };
            match renewed(resource, project, audience, v4).await {
                Ok(next) => {
                    assert!(case["accepted"] == true, "{name}");
                    replaced(&next);
                }
                Err(error) => {
                    assert!(case["accepted"] == false, "{name}: {error}");
                    assert_eq!(error.code().as_str(), "token_invalid");
                    let kept = error
                        .session
                        .expect("the session with the new refresh token");
                    let refresh = kept.tokens.refresh_token.as_ref().unwrap();
                    assert_eq!(refresh.reveal(), "next");
                    replaced(&kept);
                }
            }
        }
    }
}
