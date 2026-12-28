use crate::credential::{ZitadelRefreshToken, ZitadelSealer};
use crate::failure::Invalid as _;
use crate::failure::{Result, ZitadelAuthError};
use crate::grant::ZitadelTokenClient;
use crate::identifier::{ZitadelClientId, ZitadelIssuer, ZitadelServerSessionId, ZitadelUserId};
use crate::jose::{ZitadelAlgorithm, ZitadelClaims, ZitadelJwt, ZitadelKeySet};
use crate::login::{ZitadelRedirect, return_to};
use crate::metadata::ZitadelDiscovery;
use crate::port::ZitadelServices;
use crate::proof::ZitadelReplayGuard;
use crate::session::{Cookies, ZitadelHostedSession};
use crate::session::{ZitadelSessionIndex, ZitadelSessions, ZitadelUserSession};
use crate::telemetry::{self, Operation};
use async_trait::async_trait;
use bytes::Bytes;
use http::request::Parts;
use serde_json::Value;
use std::collections::HashMap;
use std::sync::Arc;
use std::time::Duration;
use subtle::ConstantTimeEq as _;
use url::Url;

/// What a logout does.
#[derive(Debug, Clone, Default)]
pub struct ZitadelLogoutStartOptions {
    return_to: Option<String>,
    revoke_tokens: bool,
}

impl ZitadelLogoutStartOptions {
    /// Empty options.
    pub fn new() -> Self {
        Self::default()
    }

    /// The page after the logout, a path on this site.
    #[must_use]
    pub fn return_to(mut self, path: impl Into<String>) -> Self {
        self.return_to = Some(path.into());
        self
    }

    /// Cancels the tokens at the server first.
    #[must_use]
    pub fn revoke_tokens(mut self) -> Self {
        self.revoke_tokens = true;
        self
    }
}

#[derive(Clone)]
pub(crate) struct LogoutParts {
    pub client_id: ZitadelClientId,
    pub redirect_url: Url,
    pub default_return_to: String,
    pub discovery: ZitadelDiscovery,
    pub client: ZitadelTokenClient,
    pub sessions: ZitadelSessions,
    pub sealer: ZitadelSealer,
}

/// Logout of users.
#[derive(Clone)]
pub struct ZitadelLogout {
    kind: Kind,
}

#[derive(Clone)]
enum Kind {
    /// The logout of an OIDC client.
    Client(Arc<LogoutParts>),
    /// The logout of the hosted login, which ends the session at ZITADEL.
    Hosted {
        session: Box<ZitadelHostedSession>,
        default_return_to: String,
        issuer: String,
    },
}

const PURPOSE: &str = "logout";

/// The name of the cookie that binds the return from the server to this browser.
const STATE_COOKIE: &str = "__Host-zitadel-logout";

const STATE_LIFE: u64 = 600;

impl ZitadelLogout {
    pub(crate) fn new(parts: LogoutParts) -> Self {
        Self {
            kind: Kind::Client(Arc::new(parts)),
        }
    }

    pub(crate) fn hosted(
        session: ZitadelHostedSession,
        default_return_to: String,
        issuer: String,
    ) -> Self {
        Self {
            kind: Kind::Hosted {
                session: Box::new(session),
                default_return_to,
                issuer,
            },
        }
    }

    fn client(&self) -> Result<&LogoutParts> {
        match &self.kind {
            Kind::Client(parts) => Ok(parts),
            Kind::Hosted { .. } => Err(ZitadelAuthError::CallbackInvalid),
        }
    }

    /// True when a form of another origin sent the request.
    pub(crate) fn cross_site(&self, parts: &Parts) -> bool {
        use crate::middleware::{fetch_site, same_host, sent_origin};
        let site = fetch_site(parts);
        if site == Some(false) {
            return true;
        }
        let Some(origin) = sent_origin(parts) else {
            return false;
        };
        match &self.kind {
            Kind::Client(p) => {
                !Url::parse(origin).is_ok_and(|o| o.origin() == p.redirect_url.origin())
            }
            Kind::Hosted { session, .. } => {
                site.is_none() && !same_host(origin, session.origin(parts).authority())
            }
        }
    }

    /// Ends the session, and sends the browser to the logout page of the server.
    pub async fn start(
        &self,
        request: &Parts,
        options: ZitadelLogoutStartOptions,
    ) -> Result<ZitadelRedirect> {
        let mut operation = Operation::new(
            telemetry::SPAN_LOGOUT_START,
            telemetry::span!(telemetry::SPAN_LOGOUT_START, zitadel.logout.revoke),
        );
        operation.server(match &self.kind {
            Kind::Client(parts) => parts.discovery.issuer().as_str(),
            Kind::Hosted { issuer, .. } => issuer,
        });
        operation.set(
            telemetry::ATTRIBUTE_LOGOUT_REVOKE,
            options.revoke_tokens.to_string(),
        );
        let result = operation.run(Box::pin(self.leave(request, options))).await;
        operation.end(&result);
        result
    }

    async fn leave(
        &self,
        request: &Parts,
        options: ZitadelLogoutStartOptions,
    ) -> Result<ZitadelRedirect> {
        if let Kind::Hosted {
            session,
            default_return_to,
            ..
        } = &self.kind
        {
            let origin = session.origin(request);
            let target = options
                .return_to
                .as_deref()
                .and_then(|r| return_to(&origin, r))
                .filter(|path| is_local(path))
                .unwrap_or_else(|| default_return_to.clone());
            let cookies = session.sign_out(request).await;
            return ZitadelRedirect::new(&target, cookies);
        }
        let p = self.client()?;
        let target = options
            .return_to
            .as_deref()
            .and_then(|r| return_to(&p.redirect_url, r))
            .filter(|path| is_local(path))
            .unwrap_or_else(|| p.default_return_to.clone());
        let Some(session) = p.sessions.load(request).await? else {
            return ZitadelRedirect::new(&target, Vec::new());
        };
        if options.revoke_tokens {
            Self::revoke(p, &session).await;
        }
        let id_token = session
            .tokens
            .id_token
            .as_ref()
            .map(|t| t.reveal().to_owned());
        let mut cookies = p.sessions.end(session).await?;
        // A hosted session has no ID token, and ends at the server with `end`.
        let Some(id_token) = id_token else {
            return ZitadelRedirect::new(&target, cookies);
        };
        let metadata = p.discovery.metadata().await.ok();
        let Some(mut url) = metadata.and_then(|m| m.end_session_endpoint.clone()) else {
            tracing::warn!("the session at the server was not ended");
            return ZitadelRedirect::new(&target, cookies);
        };
        let state = p.client.services.random_token()?;
        let sealed = p
            .sealer
            .seal(PURPOSE, format!("{state}\n{target}").as_bytes())?;
        let jar = Cookies::for_address(&p.redirect_url);
        cookies.push(jar.set(jar.name(STATE_COOKIE), &sealed, STATE_LIFE)?);
        let back = p.redirect_url.join("logout/callback").invalid("url")?;
        url.query_pairs_mut()
            .append_pair("id_token_hint", &id_token)
            .append_pair("client_id", p.client_id.as_str())
            .append_pair("post_logout_redirect_uri", back.as_str())
            .append_pair("state", &state);
        ZitadelRedirect::new(url.as_str(), cookies)
    }

    /// Cancels the tokens of the login and of every API.
    async fn revoke(parts: &LogoutParts, session: &ZitadelUserSession) {
        for set in std::iter::once(&session.tokens).chain(session.resources.values()) {
            let refresh = set.refresh_token.as_ref().map(ZitadelRefreshToken::reveal);
            let access = Some(set.access_token.reveal());
            for token in refresh.into_iter().chain(access).filter(|t| !t.is_empty()) {
                // The local session ends also when the server cannot be told.
                if let Err(error) = parts.client.revoke(token).await {
                    tracing::warn!(code = %error.code(), "a token was not revoked");
                }
            }
        }
    }

    /// Checks the `state` of the return from the server against the cookie of this browser.
    pub fn finish(&self, request: &Parts) -> Result<ZitadelRedirect> {
        let p = self.client()?;
        let invalid = || ZitadelAuthError::CallbackInvalid;
        let jar = Cookies::for_address(&p.redirect_url);
        let cookies = Cookies::read(request);
        let name = jar.name(STATE_COOKIE);
        let plain = cookies
            .get(name)
            .and_then(|value| p.sealer.open(PURPOSE, value).ok())
            .and_then(|plain| String::from_utf8(plain).ok())
            .ok_or_else(invalid)?;
        let (state, target) = plain.split_once('\n').ok_or_else(invalid)?;
        let answered =
            url::form_urlencoded::parse(request.uri.query().unwrap_or_default().as_bytes())
                .find_map(|(k, v)| (k == "state").then(|| v.into_owned()))
                .ok_or_else(invalid)?;
        if !bool::from(state.as_bytes().ct_eq(answered.as_bytes())) {
            return Err(invalid());
        }
        let target = return_to(&p.redirect_url, target)
            .filter(|path| is_local(path))
            .unwrap_or_else(|| p.default_return_to.clone());
        ZitadelRedirect::new(&target, vec![jar.clear(name)?])
    }
}

/// A path of this site. A browser reads `//` and `/\` as the start of another one. It is the
/// last check before the value is redirected to.
fn is_local(path: &str) -> bool {
    path.starts_with('/') && !path.starts_with("//") && !path.starts_with("/\\")
}

/// Which sessions a logout message ends.
#[derive(Debug, Clone, PartialEq, Eq)]
#[non_exhaustive]
pub enum ZitadelLogoutTarget {
    /// All sessions of a user.
    User(ZitadelUserId),
    /// The sessions of one login at the server.
    ServerSession(ZitadelServerSessionId),
}

/// Handles one kind of logout message.
#[async_trait]
pub trait ZitadelLogoutReceiver: Send + Sync {
    /// Answers the message.
    async fn receive(&self, request: http::Request<Bytes>) -> http::Response<Bytes>;
}

#[async_trait]
impl<T: ZitadelLogoutReceiver + ?Sized> ZitadelLogoutReceiver for Arc<T> {
    async fn receive(&self, request: http::Request<Bytes>) -> http::Response<Bytes> {
        (**self).receive(request).await
    }
}

/// OpenID Connect Back-Channel Logout.
#[derive(Clone)]
pub(crate) struct ZitadelBackChannelReceiver {
    issuer: ZitadelIssuer,
    client_id: ZitadelClientId,
    discovery: ZitadelDiscovery,
    keys: Arc<tokio::sync::OnceCell<ZitadelKeySet>>,
    algorithms: Vec<Arc<dyn ZitadelAlgorithm>>,
    index: Arc<dyn ZitadelSessionIndex>,
    services: ZitadelServices,
    leeway: u64,
}

impl ZitadelBackChannelReceiver {
    /// The oldest accepted message.
    const EVENT: &'static str = "http://schemas.openid.net/event/backchannel-logout";

    #[allow(clippy::too_many_arguments)]
    pub(crate) fn new(
        issuer: ZitadelIssuer,
        client_id: ZitadelClientId,
        discovery: ZitadelDiscovery,
        keys: Arc<tokio::sync::OnceCell<ZitadelKeySet>>,
        algorithms: Vec<Arc<dyn ZitadelAlgorithm>>,
        index: Arc<dyn ZitadelSessionIndex>,
        services: ZitadelServices,
        leeway: u64,
    ) -> Self {
        Self {
            issuer,
            client_id,
            discovery,
            keys,
            algorithms,
            index,
            services,
            leeway,
        }
    }

    /// Checks a logout token.
    async fn check(&self, token: &str) -> Result<ZitadelClaims> {
        let jwt = ZitadelJwt::parse(token)?;
        jwt.accepted(&self.algorithms)?;
        let keys = self
            .keys
            .get_or_try_init(|| async {
                let url = self
                    .discovery
                    .metadata()
                    .await?
                    .jwks_uri
                    .clone()
                    .ok_or_else(|| ZitadelAuthError::server_refused(None, None))?;
                Ok::<_, ZitadelAuthError>(ZitadelKeySet::remote(url, self.services.clone()))
            })
            .await?;
        let key = keys
            .matching(jwt.header("kid"), jwt.header("alg").unwrap_or_default())
            .await?;
        let claims = jwt.verify_any(&key, &self.algorithms)?;
        let now = self.services.unix_now();
        claims.check(
            self.issuer.as_str(),
            &[self.client_id.as_str()],
            now,
            self.leeway,
        )?;
        // ZITADEL v4 sends the type JWT.
        let typed = match jwt.header_value("typ") {
            None => true,
            Some(typ) => typ.as_str().is_some_and(|typ| {
                let typ = typ.to_ascii_lowercase();
                let typ = typ.strip_prefix("application/").unwrap_or(&typ);
                ["logout+jwt", "jwt"].contains(&typ)
            }),
        };
        if !typed {
            return Err(ZitadelAuthError::token_invalid("typ"));
        }
        let issued = claims.get("iat").is_some_and(serde_json::Value::is_number);
        let event = claims
            .get("events")
            .and_then(|e| e.get(Self::EVENT))
            .is_some_and(Value::is_object);
        if !issued || !event || claims.get("nonce").is_some() {
            return Err(ZitadelAuthError::token_invalid("not a logout token"));
        }
        Ok(claims.clone())
    }

    async fn end(&self, body: &[u8]) -> Result<()> {
        let form: HashMap<_, _> = url::form_urlencoded::parse(body).into_owned().collect();
        let token = form
            .get("logout_token")
            .ok_or_else(|| ZitadelAuthError::token_invalid("no logout token"))?;
        let claims = self.check(token).await?;
        let target = if let Some(sid) = claims.string("sid") {
            ZitadelLogoutTarget::ServerSession(sid.parse()?)
        } else {
            let sub = claims
                .string("sub")
                .ok_or_else(|| ZitadelAuthError::token_invalid("sid or sub"))?;
            ZitadelLogoutTarget::User(sub.parse()?)
        };
        let jti = claims
            .string("jti")
            .ok_or_else(|| ZitadelAuthError::token_invalid("jti"))?;
        let life = claims.number("exp").unwrap_or_default() + self.leeway;
        let life = life.saturating_sub(self.services.unix_now()).max(1);
        // The message counts as used only after the sessions ended, so that the server can
        // send it again after a failure.
        let replay = ZitadelReplayGuard::new(Arc::clone(&self.services.cache));
        if replay.used("logout", jti).await? {
            return Err(ZitadelAuthError::ProofRepeated);
        }
        match target {
            ZitadelLogoutTarget::User(id) => self.index.delete_by_user(&id).await,
            ZitadelLogoutTarget::ServerSession(id) => {
                self.index.delete_by_server_session(&id).await
            }
        }
        .map_err(|error| match error {
            ZitadelAuthError::StoreUnavailable { .. } => error,
            other => ZitadelAuthError::store_unavailable(other),
        })?;
        replay
            .first_use("logout", jti, Duration::from_secs(life))
            .await
    }
}

#[async_trait]
impl ZitadelLogoutReceiver for ZitadelBackChannelReceiver {
    async fn receive(&self, request: http::Request<Bytes>) -> http::Response<Bytes> {
        let status = if request.method() == http::Method::POST {
            let mut operation = Operation::new(
                telemetry::SPAN_LOGOUT_RECEIVE,
                telemetry::span!(telemetry::SPAN_LOGOUT_RECEIVE, zitadel.logout.kind),
            );
            operation.server(self.issuer.as_str());
            operation.set(telemetry::ATTRIBUTE_LOGOUT_KIND, "back_channel");
            let ended = operation.run(self.end(request.body())).await;
            operation.end(&ended);
            match ended {
                Ok(()) => http::StatusCode::OK,
                Err(error) => {
                    tracing::warn!(code = %error.code(), "a logout message was refused");
                    // The message can be good, so the server sends it again.
                    if error.is_temporary() {
                        http::StatusCode::SERVICE_UNAVAILABLE
                    } else {
                        http::StatusCode::BAD_REQUEST
                    }
                }
            }
        } else {
            http::StatusCode::METHOD_NOT_ALLOWED
        };
        let mut response = http::Response::new(Bytes::new());
        *response.status_mut() = status;
        if status == http::StatusCode::METHOD_NOT_ALLOWED {
            response
                .headers_mut()
                .insert(http::header::ALLOW, http::HeaderValue::from_static("POST"));
        }
        response.headers_mut().insert(
            http::header::CACHE_CONTROL,
            http::HeaderValue::from_static("no-store"),
        );
        response
    }
}

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "logout_test.rs"]
mod tests;
