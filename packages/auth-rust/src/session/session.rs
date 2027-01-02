use super::sources::{LapsingSource, ZitadelHostedSession};
use crate::config::{ZitadelLifetime, ZitadelSignInOptions};
use crate::credential::ZitadelAccessToken;
use crate::dialect::{ZitadelDialect, ZitadelPrincipal};
use crate::failure::{Result, ZitadelAuthError};
use crate::grant::{ZitadelRefreshGrant, ZitadelTokenRenewer, ZitadelTokenSet};
use crate::identifier::ZitadelScope;
use crate::identifier::{
    ZitadelResourceUrl, ZitadelServerSessionId, ZitadelSessionId, ZitadelTeamId, ZitadelUserId,
};
use crate::jose::ZitadelClaims;
use crate::login::login_page_url;
use crate::port::ZitadelServices;
use crate::proxy::ZitadelHostedProxy;
use async_trait::async_trait;
use http::HeaderValue;
use http::request::Parts;
use std::collections::BTreeMap;
use std::sync::Arc;
use url::Url;

/// The session of one login. It is data: changes return a new value.
#[derive(Debug, Clone, serde::Serialize, serde::Deserialize)]
#[non_exhaustive]
pub struct ZitadelUserSession {
    /// The ID of this session in the application.
    pub id: ZitadelSessionId,
    /// The user.
    pub user_id: ZitadelUserId,
    /// The `sid` of the login server.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub server_session_id: Option<ZitadelServerSessionId>,
    /// The active team.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub team: Option<ZitadelTeamId>,
    /// The time of the login.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub auth_time: Option<u64>,
    /// The login class.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub acr: Option<String>,
    /// The login methods.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub amr: Vec<String>,
    /// Who acts for the user.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub actor: Option<ZitadelUserId>,
    /// What the user signs in with, such as an email address.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub identifier: Option<String>,
    /// Which property of the user that is.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub identifier_property: Option<String>,
    /// The name to show for the user.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub display: Option<String>,
    /// The claims of the ID token.
    #[serde(default, skip_serializing_if = "no_claims")]
    pub claims: ZitadelClaims,
    /// The tokens of the login.
    pub tokens: ZitadelTokenSet,
    /// Tokens for single APIs.
    #[serde(default, skip_serializing_if = "BTreeMap::is_empty")]
    pub resources: BTreeMap<ZitadelResourceUrl, ZitadelTokenSet>,
    /// When the login happened.
    pub created_at: u64,
    /// The last request.
    pub last_used: u64,
    #[serde(skip)]
    pub(crate) checked_at: u64,
    #[serde(skip)]
    pub(crate) chunks: usize,
    #[serde(skip)]
    pub(crate) owner: usize,
    #[serde(skip)]
    pub(crate) stored: bool,
    /// Why the token was not renewed.
    #[serde(skip)]
    pub(super) unavailable: Option<ZitadelAuthError>,
}

impl ZitadelUserSession {
    /// A new session.
    pub fn new(
        id: ZitadelSessionId,
        user_id: ZitadelUserId,
        tokens: ZitadelTokenSet,
        now: u64,
    ) -> Self {
        Self {
            id,
            user_id,
            server_session_id: None,
            team: None,
            auth_time: None,
            acr: None,
            amr: Vec::new(),
            actor: None,
            identifier: None,
            identifier_property: None,
            display: None,
            claims: ZitadelClaims::default(),
            tokens,
            resources: BTreeMap::new(),
            created_at: now,
            last_used: now,
            checked_at: now,
            chunks: 0,
            owner: 0,
            stored: false,
            unavailable: None,
        }
    }

    fn token<'a>(&self, set: &'a ZitadelTokenSet) -> Result<&'a ZitadelAccessToken> {
        if set.access_token.reveal().is_empty() {
            Err(ZitadelAuthError::login_required(None))
        } else if set.expires_at == 0 || set.expires_at > self.checked_at {
            Ok(&set.access_token)
        } else {
            Err(self
                .unavailable
                .clone()
                .unwrap_or(ZitadelAuthError::TryAgain))
        }
    }

    /// The access token. It does no I/O, because the middleware renews it before.
    ///
    /// # Errors
    /// `login_required` without a token. For an expired one, `try_again`, or why the renewal
    /// failed.
    pub fn access_token(&self) -> Result<&ZitadelAccessToken> {
        self.token(&self.tokens)
    }

    /// The caller that this session stands for, read by the dialect.
    ///
    /// # Errors
    /// `token_invalid` for claims that the dialect cannot read.
    pub fn principal(&self, dialect: &dyn ZitadelDialect) -> Result<ZitadelPrincipal> {
        let mut claims = self.claims.clone();
        claims.set("sub", self.user_id.as_str().into());
        // A session always comes from the login of a person.
        let sid = self.server_session_id.as_ref();
        claims.set("sid", sid.map_or(self.id.as_str(), |s| s.as_str()).into());
        // What the session holds counts, also when the claims of the login say less.
        if let Some(acr) = &self.acr {
            claims.set("acr", acr.as_str().into());
        }
        if !self.amr.is_empty() {
            claims.set("amr", self.amr.clone().into());
        }
        if let Some(at) = self.auth_time {
            claims.set("auth_time", serde_json::json!(at));
        }
        if let Some(actor) = &self.actor {
            claims.set("act", serde_json::json!({"sub": actor.as_str()}));
        }
        // The ID token does not name the scopes that were granted. The token set does.
        if claims.get("scope").is_none() && !self.tokens.scopes.is_empty() {
            let scopes: Vec<&str> = self
                .tokens
                .scopes
                .iter()
                .map(ZitadelScope::as_str)
                .collect();
            claims.set("scope", scopes.join(" ").into());
        }
        let mut principal = dialect.principal(&claims)?;
        if self.team.is_some() {
            principal.team.clone_from(&self.team);
        }
        principal.token = Some(self.tokens.access_token.clone());
        Ok(principal)
    }

    /// The access token for one API.
    pub fn access_token_for(&self, resource: &ZitadelResourceUrl) -> Result<&ZitadelAccessToken> {
        let set = self
            .resources
            .get(resource)
            .ok_or_else(|| ZitadelAuthError::login_required(None))?;
        self.token(set)
    }

    pub(crate) fn ended(&self, lifetime: ZitadelLifetime, now: u64) -> bool {
        now >= self.created_at.saturating_add(lifetime.max.as_secs())
            || now >= self.last_used.saturating_add(lifetime.idle.as_secs())
    }

    pub(crate) fn remaining(&self, lifetime: ZitadelLifetime, now: u64) -> u64 {
        self.created_at
            .saturating_add(lifetime.max.as_secs())
            .saturating_sub(now)
            .max(1)
    }
}

fn no_claims(claims: &ZitadelClaims) -> bool {
    claims.as_map().is_empty()
}

/// Where sessions live.
#[async_trait]
pub trait ZitadelUserSessionSource: Send + Sync {
    /// The session of a request. An ended or unreadable session is none.
    async fn load(&self, request: &Parts) -> Result<Option<ZitadelUserSession>>;
    /// Saves, and returns the cookies to set.
    async fn save(&self, session: &ZitadelUserSession) -> Result<Vec<HeaderValue>>;
    /// Ends the session, and returns the cookies that clear it.
    async fn end(&self, session: ZitadelUserSession) -> Result<Vec<HeaderValue>>;
    /// True when the sessions live on the server, so that the library can end them.
    fn keeps_sessions(&self) -> bool {
        false
    }
    /// The hosted session, when this source is one.
    fn hosted(&self) -> Option<&ZitadelHostedSession> {
        None
    }
}

#[async_trait]
impl<T: ZitadelUserSessionSource + ?Sized> ZitadelUserSessionSource for Arc<T> {
    async fn load(&self, request: &Parts) -> Result<Option<ZitadelUserSession>> {
        (**self).load(request).await
    }
    async fn save(&self, session: &ZitadelUserSession) -> Result<Vec<HeaderValue>> {
        (**self).save(session).await
    }
    async fn end(&self, session: ZitadelUserSession) -> Result<Vec<HeaderValue>> {
        (**self).end(session).await
    }
    fn keeps_sessions(&self) -> bool {
        (**self).keeps_sessions()
    }
    fn hosted(&self) -> Option<&ZitadelHostedSession> {
        (**self).hosted()
    }
}

/// Loads, renews, saves and ends sessions.
#[derive(Clone)]
pub struct ZitadelSessions {
    source: Arc<dyn ZitadelUserSessionSource>,
    renewer: ZitadelTokenRenewer,
    services: ZitadelServices,
    entry: Entry,
    lapsing: Option<Arc<dyn LapsingSource>>,
}

/// Where a user logs in.
#[derive(Clone)]
pub(crate) enum Entry {
    /// The login route of the library.
    Route(Url),
    /// The page of the application with the web components.
    Page {
        path: String,
        sign_in: ZitadelSignInOptions,
    },
}

/// The request was asked about already, with this outcome, by the sessions that `owner` names.
#[derive(Clone)]
pub(crate) struct Checked {
    pub(crate) outcome: Option<ZitadelAuthError>,
    pub(crate) owner: usize,
}

/// A loaded session and the cookies that the answer must carry.
#[derive(Debug, Clone)]
#[must_use]
#[non_exhaustive]
pub struct ZitadelRenewedSession {
    /// The session.
    pub session: ZitadelUserSession,
    /// The cookies to set.
    pub cookies: Vec<HeaderValue>,
}

impl ZitadelSessions {
    /// How long before the expiry a token is renewed.
    const WINDOW: u64 = 30;
    /// How often the idle time is written.
    const TOUCH: u64 = 60;
    /// How long a renewal holds its lock, and how long another request waits for it.
    const LOCK: std::time::Duration = std::time::Duration::from_secs(30);

    /// The source, the renewer and the address of the login route.
    pub fn new(
        source: Arc<dyn ZitadelUserSessionSource>,
        renewer: ZitadelTokenRenewer,
        services: ZitadelServices,
        login_url: Url,
    ) -> Self {
        Self {
            source,
            renewer,
            services,
            entry: Entry::Route(login_url),
            lapsing: None,
        }
    }

    /// The source of the library, which also clears the cookie of a session whose lifetime ended.
    pub(crate) fn with_lapsing(mut self, lapsing: Option<Arc<dyn LapsingSource>>) -> Self {
        self.lapsing = lapsing;
        self
    }

    /// The sessions of the hosted login, whose login page belongs to the application.
    pub(crate) fn with_page(
        source: Arc<dyn ZitadelUserSessionSource>,
        renewer: ZitadelTokenRenewer,
        services: ZitadelServices,
        path: String,
        sign_in: ZitadelSignInOptions,
    ) -> Self {
        Self {
            source,
            renewer,
            services,
            entry: Entry::Page { path, sign_in },
            lapsing: None,
        }
    }

    pub(crate) fn entry(&self) -> &Entry {
        &self.entry
    }

    pub(crate) fn hosted(&self) -> Option<&ZitadelHostedSession> {
        self.source.hosted()
    }

    /// True when ZITADEL holds the sessions.
    #[doc(hidden)]
    #[doc(hidden)]
    pub fn is_hosted(&self) -> bool {
        self.source.hosted().is_some()
    }

    /// Notes that a middleware asked about this request, so that no guard asks again.
    #[doc(hidden)]
    #[doc(hidden)]
    pub fn checked(&self, extensions: &mut http::Extensions, outcome: Option<ZitadelAuthError>) {
        extensions.insert(Checked {
            outcome,
            owner: self.identity(),
        });
    }

    /// Tells the sessions of one application from those of another.
    pub(crate) fn identity(&self) -> usize {
        Arc::as_ptr(&self.source).cast::<()>() as usize
    }

    /// True for the login routes, which must work without a usable session.
    #[doc(hidden)]
    #[doc(hidden)]
    pub fn is_route(&self, path: &str) -> bool {
        match &self.entry {
            Entry::Route(url) => {
                let base = url.path().trim_end_matches("login");
                base.len() > 1 && path.starts_with(base)
            }
            Entry::Page { .. } => ZitadelHostedProxy::serves(path) || path == "/auth/logout",
        }
    }

    /// The session of a request, without renewal.
    pub async fn load(&self, parts: &Parts) -> Result<Option<ZitadelUserSession>> {
        self.source.load(parts).await
    }

    /// Saves, and returns the cookies to set.
    pub async fn save(&self, session: &ZitadelUserSession) -> Result<Vec<HeaderValue>> {
        self.source.save(session).await
    }

    /// Ends the session, and returns the cookies to clear.
    pub async fn end(&self, session: ZitadelUserSession) -> Result<Vec<HeaderValue>> {
        self.source.end(session).await
    }

    pub(crate) fn login_url(&self) -> Option<&Url> {
        match &self.entry {
            Entry::Route(url) => Some(url),
            Entry::Page { .. } => None,
        }
    }

    /// Changes the active team. Another team needs a new login.
    #[allow(clippy::unused_async, clippy::unused_async_trait_impl)]
    pub async fn switch_team(
        &self,
        session: &ZitadelUserSession,
        team: ZitadelTeamId,
    ) -> Result<ZitadelUserSession> {
        if session.team.as_ref() == Some(&team) {
            return Ok(session.clone());
        }
        Err(match &self.entry {
            Entry::Route(url) => {
                let mut url = url.clone();
                url.query_pairs_mut().append_pair("team", team.as_str());
                ZitadelAuthError::login_required(Some(url))
            }
            Entry::Page { path, sign_in } => {
                let sign_in = sign_in.clone().team_id(team.as_str());
                let page = login_page_url(path, &http::Uri::from_static("/"), &sign_in);
                ZitadelAuthError::LoginRequired {
                    login_url: page.parse().ok(),
                    server: None,
                }
            }
        })
    }

    /// Loads the session, renews its token when it is about to expire, and saves it.
    pub async fn open(&self, parts: &Parts) -> Result<Option<ZitadelRenewedSession>> {
        match self.opened(parts, false).await? {
            (None, cleared) if !cleared.is_empty() && !self.is_hosted() => {
                Err(ZitadelAuthError::RenewalRefused)
            }
            (session, _) => Ok(self.owned(session)),
        }
    }

    /// The session of [`Self::open`], for a framework wrapper. A session that a refused
    /// renewal ended is none, with the cookies that clear it. A session whose lifetime ended is
    /// none, with the cookies that clear it too.
    pub async fn fresh(
        &self,
        parts: &Parts,
    ) -> Result<(Option<ZitadelRenewedSession>, Vec<HeaderValue>)> {
        let (renewed, cleared) = self.opened(parts, true).await?;
        Ok((self.owned(renewed), cleared))
    }

    /// Records that this service owns the session.
    fn owned(&self, mut renewed: Option<ZitadelRenewedSession>) -> Option<ZitadelRenewedSession> {
        if let Some(found) = &mut renewed {
            found.session.owner = self.identity();
        }
        renewed
    }

    /// Loads the session. With `clear_lapsed`, a session whose lifetime ended comes with the
    /// cookies that clear it, when this service has a source of its own.
    async fn load_for(
        &self,
        parts: &Parts,
        clear_lapsed: bool,
    ) -> Result<(Option<ZitadelUserSession>, Vec<HeaderValue>)> {
        match &self.lapsing {
            Some(lapsing) if clear_lapsed => lapsing.load_lapsing(parts).await,
            _ => Ok((self.source.load(parts).await?, Vec::new())),
        }
    }

    async fn opened(
        &self,
        parts: &Parts,
        clear_lapsed: bool,
    ) -> Result<(Option<ZitadelRenewedSession>, Vec<HeaderValue>)> {
        if crate::proof::dpop::carries_token(parts) {
            return Ok((None, Vec::new()));
        }
        // ZITADEL renews its own sessions, so there is only the question whether it is live.
        if let Some(hosted) = self.source.hosted() {
            return Ok(match hosted.probe(parts).await? {
                (Some(session), cookies) => {
                    (Some(ZitadelRenewedSession { session, cookies }), Vec::new())
                }
                (None, cookies) => (None, cookies),
            });
        }
        let (loaded, lapsed) = self.load_for(parts, clear_lapsed).await?;
        let Some(session) = loaded else {
            return Ok((None, lapsed));
        };
        if self.source.keeps_sessions() && self.renewal_due(&session) {
            // Read, renew and save under one lock, so that another request of the same session
            // renews it once and a rotated refresh token is never lost.
            let key = format!("zitadel:session:{}", session.id.as_str());
            let lease = self
                .services
                .locker
                .lock(&key, Self::LOCK, Self::LOCK)
                .await?;
            let renewed = match self.load_for(parts, clear_lapsed).await {
                Ok((Some(current), _)) => self.renewed(parts, current).await,
                Ok((None, cleared)) => Ok((None, cleared)),
                Err(error) => Err(error),
            };
            lease.release().await;
            return renewed;
        }
        self.renewed(parts, session).await
    }

    /// Whether the token of a session is about to expire and a refresh token can renew it.
    fn renewal_due(&self, session: &ZitadelUserSession) -> bool {
        let expires_at = session.tokens.expires_at;
        let now = self.services.unix_now();
        expires_at != 0 && expires_at < now + Self::WINDOW && session.tokens.refresh_token.is_some()
    }

    /// Renews the token of a loaded session when it is due, and saves the session.
    async fn renewed(
        &self,
        parts: &Parts,
        mut session: ZitadelUserSession,
    ) -> Result<(Option<ZitadelRenewedSession>, Vec<HeaderValue>)> {
        let now = self.services.unix_now();
        // Nothing can renew it, so the login ends with its token.
        let expires_at = session.tokens.expires_at;
        if session.tokens.refresh_token.is_none() && expires_at != 0 && expires_at <= now {
            return Ok((None, Vec::new()));
        }
        let mut changed = now.saturating_sub(session.last_used) >= Self::TOUCH;
        if self.renewal_due(&session)
            && let Some(refresh_token) = session.tokens.refresh_token.clone()
        {
            match self
                .renewer
                .renew(ZitadelRefreshGrant::new(refresh_token))
                .await
            {
                Ok(mut set) => {
                    set.id_token = set.id_token.or_else(|| session.tokens.id_token.clone());
                    // An answer without scopes keeps the granted ones.
                    if set.scopes.is_empty() {
                        set.scopes.clone_from(&session.tokens.scopes);
                    }
                    session.tokens = set;
                    changed = true;
                }
                Err(ZitadelAuthError::RenewalRefused) => {
                    return self.after_refusal(parts, session).await;
                }
                // The session stays. An expired token tells why it was not renewed.
                Err(error) if error.is_temporary() => {
                    session.unavailable = Some(error);
                    changed = false;
                }
                Err(error) => return Err(error),
            }
        }
        let mut cookies = Vec::new();
        if changed {
            session.last_used = now;
            cookies = match self.source.save(&session).await {
                Ok(cookies) => cookies,
                // A logout ended the stored session in the meantime.
                Err(ZitadelAuthError::LoginRequired { .. }) => return Ok((None, Vec::new())),
                Err(error) => return Err(error),
            };
        }
        Ok((Some(ZitadelRenewedSession { session, cookies }), Vec::new()))
    }

    /// FR-028: another request can have renewed. A cookie is never deleted here.
    async fn after_refusal(&self, parts: &Parts, mut session: ZitadelUserSession) -> Result<Fresh> {
        let kept = |session| {
            let cookies = Vec::new();
            Ok((Some(ZitadelRenewedSession { session, cookies }), Vec::new()))
        };
        let again = self.source.load(parts).await?;
        if let Some(again) = again
            && again.tokens.access_token.reveal() != session.tokens.access_token.reveal()
        {
            return kept(again);
        }
        // A session in an own store ends. A cookie is never deleted here (FR-028).
        if self.source.keeps_sessions() {
            return Ok((None, self.source.end(session).await?));
        }
        let now = self.services.unix_now();
        if session.tokens.expires_at > now {
            return kept(session);
        }
        // FR-028: another server can have renewed, so wait a minute. Then log in again.
        if now < session.tokens.expires_at + 60 {
            session.unavailable = Some(ZitadelAuthError::TryAgain);
            return kept(session);
        }
        Ok((None, Vec::new()))
    }
}

/// A session, or else the cookies that clear an ended one.
pub(crate) type Fresh = (Option<ZitadelRenewedSession>, Vec<HeaderValue>);

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "session_test.rs"]
pub(crate) mod tests;
