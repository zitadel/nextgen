//! The session of a logged-in user, where it lives, and how it is renewed.

use std::collections::{BTreeMap, HashMap};
use std::sync::{Arc, Mutex, PoisonError};

use async_trait::async_trait;
use bytes::Bytes;
use http::HeaderValue;
use http::request::Parts;
use url::Url;

use crate::config::ZitadelLifetime;
use crate::credential::{ZitadelAccessToken, ZitadelSealer};
use crate::dialect::{ZitadelDialect, ZitadelPrincipal};
use crate::failure::{Result, ZitadelAuthError};
use crate::grant::{ZitadelRefreshGrant, ZitadelTokenRenewer, ZitadelTokenSet};
pub use crate::hosted::ZitadelHostedSession;
use crate::identifier::ZitadelScope;
use crate::identifier::{
    ZitadelResourceUrl, ZitadelServerSessionId, ZitadelSessionId, ZitadelTeamId, ZitadelUserId,
};
use crate::jose::ZitadelClaims;
use crate::port::ZitadelServices;

/// The name of the session cookie over `https`.
pub const SESSION_COOKIE: &str = "__Host-zitadel-session";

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
    pub(crate) stored: bool,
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
            claims: ZitadelClaims::default(),
            tokens,
            resources: BTreeMap::new(),
            created_at: now,
            last_used: now,
            checked_at: now,
            chunks: 0,
            stored: false,
        }
    }

    fn live(&self, set: &ZitadelTokenSet) -> bool {
        set.expires_at > self.checked_at
    }

    /// The access token. It does no I/O, because the middleware renews it before.
    pub fn access_token(&self) -> Result<&ZitadelAccessToken> {
        if self.live(&self.tokens) {
            Ok(&self.tokens.access_token)
        } else {
            Err(ZitadelAuthError::login_required(None))
        }
    }

    /// The caller that this session stands for, read by the dialect.
    ///
    /// # Errors
    /// `token_invalid` for claims that the dialect cannot read.
    pub fn principal(&self, dialect: &dyn ZitadelDialect) -> Result<ZitadelPrincipal> {
        let mut claims = self.claims.clone();
        claims.set("sub", self.user_id.as_str().into());
        // A session always comes from the login of a person.
        claims.set("sid", self.id.as_str().into());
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
        self.resources
            .get(resource)
            .filter(|set| self.live(set))
            .map(|set| &set.access_token)
            .ok_or_else(|| ZitadelAuthError::login_required(None))
    }

    fn ended(&self, lifetime: ZitadelLifetime, now: u64) -> bool {
        now >= self.created_at.saturating_add(lifetime.max.as_secs())
            || now >= self.last_used.saturating_add(lifetime.idle.as_secs())
    }

    fn remaining(&self, lifetime: ZitadelLifetime, now: u64) -> u64 {
        self.created_at
            .saturating_add(lifetime.max.as_secs())
            .saturating_sub(now)
            .max(1)
    }
}

fn no_claims(claims: &ZitadelClaims) -> bool {
    claims.as_map().is_empty()
}

/// Reads and writes the cookies of the library.
#[derive(Debug, Clone, Copy)]
pub(crate) struct Cookies {
    secure: bool,
}

impl Cookies {
    pub(crate) fn for_secure(secure: bool) -> Self {
        Self { secure }
    }

    pub(crate) fn for_address(redirect_url: &Url) -> Self {
        Self {
            secure: redirect_url.scheme() == "https",
        }
    }

    /// Over `http` on a loopback address the names have no `__Host-` prefix.
    pub(crate) fn name(self, host_name: &str) -> &str {
        if self.secure {
            host_name
        } else {
            host_name.strip_prefix("__Host-").unwrap_or(host_name)
        }
    }

    pub(crate) fn set(self, name: &str, value: &str, max_age: u64) -> Result<HeaderValue> {
        let secure = if self.secure { "; Secure" } else { "" };
        let mut header = HeaderValue::from_str(&format!(
            "{name}={value}; Path=/; Max-Age={max_age}; HttpOnly; SameSite=Lax{secure}"
        ))?;
        header.set_sensitive(true);
        Ok(header)
    }

    pub(crate) fn clear(self, name: &str) -> Result<HeaderValue> {
        self.set(name, "", 0)
    }

    /// All cookies of a request.
    pub(crate) fn read(parts: &Parts) -> HashMap<&str, &str> {
        parts
            .headers
            .get_all(http::header::COOKIE)
            .iter()
            .filter_map(|v| v.to_str().ok())
            .flat_map(|v| v.split(';'))
            .filter_map(|pair| pair.trim().split_once('='))
            .collect()
    }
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

const PURPOSE: &str = "session";
const ID_PURPOSE: &str = "session-id";
const CHUNK: usize = 4000;
const CHUNKS: usize = 9;

/// Keeps the whole session in an encrypted cookie, in at most nine chunks.
#[derive(Clone)]
pub struct ZitadelCookieSession {
    sealer: ZitadelSealer,
    lifetime: ZitadelLifetime,
    services: ZitadelServices,
    cookies: Cookies,
}

impl ZitadelCookieSession {
    /// `redirect_url` decides whether the cookies are `Secure`.
    pub fn new(
        sealer: ZitadelSealer,
        lifetime: ZitadelLifetime,
        redirect_url: &Url,
        services: ZitadelServices,
    ) -> Self {
        Self {
            sealer,
            lifetime,
            services,
            cookies: Cookies::for_address(redirect_url),
        }
    }

    fn clear_chunks(&self, from: usize, to: usize) -> Result<Vec<HeaderValue>> {
        let name = self.cookies.name(SESSION_COOKIE);
        (from..=to)
            .map(|i| self.cookies.clear(&format!("{name}.{i}")))
            .collect()
    }
}

#[async_trait]
impl ZitadelUserSessionSource for ZitadelCookieSession {
    async fn load(&self, request: &Parts) -> Result<Option<ZitadelUserSession>> {
        let jar = Cookies::read(request);
        let name = self.cookies.name(SESSION_COOKIE);
        let mut chunks = 0;
        let value = match jar.get(name) {
            Some(value) => (*value).to_owned(),
            None => (1..=CHUNKS)
                .map_while(|i| jar.get(format!("{name}.{i}").as_str()))
                .inspect(|_| chunks += 1)
                .copied()
                .collect(),
        };
        let Ok(plain) = self.sealer.open(PURPOSE, &value) else {
            return Ok(None);
        };
        let Ok(mut session) = serde_json::from_slice::<ZitadelUserSession>(&plain) else {
            return Ok(None);
        };
        let now = self.services.unix_now();
        session.checked_at = now;
        session.chunks = chunks;
        Ok((!session.ended(self.lifetime, now)).then_some(session))
    }

    async fn save(&self, session: &ZitadelUserSession) -> Result<Vec<HeaderValue>> {
        let plain = serde_json::to_vec(session).map_err(|_| ZitadelAuthError::SessionTooLarge)?;
        let value = self.sealer.seal(PURPOSE, &plain)?;
        let age = session.remaining(self.lifetime, self.services.unix_now());
        let name = self.cookies.name(SESSION_COOKIE);
        if value.len() <= CHUNK {
            let mut out = vec![self.cookies.set(name, &value, age)?];
            out.extend(self.clear_chunks(1, session.chunks)?);
            return Ok(out);
        }
        if value.len() > CHUNK * CHUNKS {
            return Err(ZitadelAuthError::SessionTooLarge);
        }
        let mut out = Vec::new();
        // Base64url is ASCII, so every byte position is a character boundary.
        for (i, start) in (0..value.len()).step_by(CHUNK).enumerate() {
            let end = value.len().min(start + CHUNK);
            out.push(
                self.cookies
                    .set(&format!("{name}.{}", i + 1), &value[start..end], age)?,
            );
        }
        let used = out.len();
        out.push(self.cookies.clear(name)?);
        out.extend(self.clear_chunks(used + 1, session.chunks)?);
        Ok(out)
    }

    async fn end(&self, session: ZitadelUserSession) -> Result<Vec<HeaderValue>> {
        let mut out = vec![self.cookies.clear(self.cookies.name(SESSION_COOKIE))?];
        out.extend(self.clear_chunks(1, session.chunks)?);
        Ok(out)
    }
}

/// One session in a store. The content is encrypted.
#[derive(Debug, Clone)]
pub struct ZitadelUserSessionRecord {
    /// The key of the record.
    pub id: ZitadelSessionId,
    /// For logout by user.
    pub user_id: ZitadelUserId,
    /// For logout by server session.
    pub server_session_id: Option<ZitadelServerSessionId>,
    /// The encrypted session.
    pub sealed: Bytes,
    /// After this time the record can be deleted.
    pub expires_at: u64,
}

/// A store of the application for sessions, such as Redis or a database.
#[async_trait]
pub trait ZitadelUserSessionStore: Send + Sync {
    /// Adds a record.
    async fn create(&self, record: ZitadelUserSessionRecord) -> Result<()>;
    /// Reads a record.
    async fn read(&self, id: &ZitadelSessionId) -> Result<Option<ZitadelUserSessionRecord>>;
    /// Replaces a record. False when it no longer exists.
    async fn update_if_present(&self, record: ZitadelUserSessionRecord) -> Result<bool>;
    /// Deletes a record.
    async fn delete(&self, id: &ZitadelSessionId) -> Result<()>;
}

/// A store that can end sessions when ZITADEL sends a logout message.
#[async_trait]
pub trait ZitadelSessionIndex: Send + Sync {
    /// Deletes all sessions of a user.
    async fn delete_by_user(&self, id: &ZitadelUserId) -> Result<()>;
    /// Deletes the sessions of one server session.
    async fn delete_by_server_session(&self, id: &ZitadelServerSessionId) -> Result<()>;
}

#[async_trait]
impl<T: ZitadelUserSessionStore + ?Sized> ZitadelUserSessionStore for Arc<T> {
    async fn create(&self, record: ZitadelUserSessionRecord) -> Result<()> {
        (**self).create(record).await
    }
    async fn read(&self, id: &ZitadelSessionId) -> Result<Option<ZitadelUserSessionRecord>> {
        (**self).read(id).await
    }
    async fn update_if_present(&self, record: ZitadelUserSessionRecord) -> Result<bool> {
        (**self).update_if_present(record).await
    }
    async fn delete(&self, id: &ZitadelSessionId) -> Result<()> {
        (**self).delete(id).await
    }
}

/// A store in memory, for tests and one-process applications.
#[derive(Clone, Default)]
pub struct ZitadelMemoryStore {
    records: Arc<Mutex<HashMap<ZitadelSessionId, ZitadelUserSessionRecord>>>,
}

impl ZitadelMemoryStore {
    fn records(
        &self,
    ) -> std::sync::MutexGuard<'_, HashMap<ZitadelSessionId, ZitadelUserSessionRecord>> {
        self.records.lock().unwrap_or_else(PoisonError::into_inner)
    }
}

#[async_trait]
impl ZitadelUserSessionStore for ZitadelMemoryStore {
    async fn create(&self, record: ZitadelUserSessionRecord) -> Result<()> {
        self.records().insert(record.id.clone(), record);
        Ok(())
    }

    async fn read(&self, id: &ZitadelSessionId) -> Result<Option<ZitadelUserSessionRecord>> {
        Ok(self.records().get(id).cloned())
    }

    async fn update_if_present(&self, record: ZitadelUserSessionRecord) -> Result<bool> {
        let mut records = self.records();
        let present = records.contains_key(&record.id);
        if present {
            records.insert(record.id.clone(), record);
        }
        Ok(present)
    }

    async fn delete(&self, id: &ZitadelSessionId) -> Result<()> {
        self.records().remove(id);
        Ok(())
    }
}

#[async_trait]
impl ZitadelSessionIndex for ZitadelMemoryStore {
    async fn delete_by_user(&self, id: &ZitadelUserId) -> Result<()> {
        self.records().retain(|_, r| r.user_id != *id);
        Ok(())
    }

    async fn delete_by_server_session(&self, id: &ZitadelServerSessionId) -> Result<()> {
        self.records()
            .retain(|_, r| r.server_session_id.as_ref() != Some(id));
        Ok(())
    }
}

/// Keeps sessions in a store. The cookie holds only the encrypted session ID.
#[derive(Clone)]
pub struct ZitadelStoredSession {
    store: Arc<dyn ZitadelUserSessionStore>,
    sealer: ZitadelSealer,
    lifetime: ZitadelLifetime,
    services: ZitadelServices,
    cookies: Cookies,
}

impl ZitadelStoredSession {
    /// The store and its helpers.
    pub fn new(
        store: impl ZitadelUserSessionStore + 'static,
        sealer: ZitadelSealer,
        lifetime: ZitadelLifetime,
        redirect_url: &Url,
        services: ZitadelServices,
    ) -> Self {
        Self {
            store: Arc::new(store),
            sealer,
            lifetime,
            services,
            cookies: Cookies::for_address(redirect_url),
        }
    }
}

#[async_trait]
impl ZitadelUserSessionSource for ZitadelStoredSession {
    fn keeps_sessions(&self) -> bool {
        true
    }

    async fn load(&self, request: &Parts) -> Result<Option<ZitadelUserSession>> {
        let jar = Cookies::read(request);
        let Some(id) = jar
            .get(self.cookies.name(SESSION_COOKIE))
            .and_then(|v| self.sealer.open(ID_PURPOSE, v).ok())
            .and_then(|v| String::from_utf8(v).ok())
            .and_then(|v| v.parse::<ZitadelSessionId>().ok())
        else {
            return Ok(None);
        };
        let Some(record) = self.store.read(&id).await? else {
            return Ok(None);
        };
        let Some(mut session) = std::str::from_utf8(&record.sealed)
            .ok()
            .and_then(|sealed| self.sealer.open(PURPOSE, sealed).ok())
            .and_then(|plain| serde_json::from_slice::<ZitadelUserSession>(&plain).ok())
            // A record that a store mixed up never becomes another session.
            .filter(|session| session.id == id)
        else {
            return Ok(None);
        };
        let now = self.services.unix_now();
        session.checked_at = now;
        session.stored = true;
        if session.ended(self.lifetime, now) {
            self.store.delete(&id).await?;
            return Ok(None);
        }
        Ok(Some(session))
    }

    async fn save(&self, session: &ZitadelUserSession) -> Result<Vec<HeaderValue>> {
        let plain = serde_json::to_vec(session).map_err(|_| ZitadelAuthError::SessionTooLarge)?;
        let now = self.services.unix_now();
        let age = session.remaining(self.lifetime, now);
        let record = ZitadelUserSessionRecord {
            id: session.id.clone(),
            user_id: session.user_id.clone(),
            server_session_id: session.server_session_id.clone(),
            sealed: self.sealer.seal(PURPOSE, &plain)?.into(),
            expires_at: now + age,
        };
        // A session that was saved before is only updated, so a logout is never undone.
        if !session.stored {
            self.store.create(record).await?;
        } else if !self.store.update_if_present(record).await? {
            return Err(ZitadelAuthError::login_required(None));
        }
        let id = self
            .sealer
            .seal(ID_PURPOSE, session.id.as_str().as_bytes())?;
        Ok(vec![self.cookies.set(
            self.cookies.name(SESSION_COOKIE),
            &id,
            age,
        )?])
    }

    async fn end(&self, session: ZitadelUserSession) -> Result<Vec<HeaderValue>> {
        self.store.delete(&session.id).await?;
        Ok(vec![self.cookies.clear(self.cookies.name(SESSION_COOKIE))?])
    }
}

/// Loads, renews, saves and ends sessions.
#[derive(Clone)]
pub struct ZitadelSessions {
    source: Arc<dyn ZitadelUserSessionSource>,
    renewer: ZitadelTokenRenewer,
    services: ZitadelServices,
    login_url: Url,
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
    const WINDOW: u64 = 60;
    /// How often the idle time is written.
    const TOUCH: u64 = 60;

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
            login_url,
        }
    }

    /// True for the login routes, which must work without a usable session.
    pub(crate) fn is_route(&self, path: &str) -> bool {
        let base = self.login_url.path().trim_end_matches("login");
        base.len() > 1 && path.starts_with(base)
    }

    /// True when `Set-Cookie` values of an answer already write the session cookie.
    pub fn writes_cookie<'a>(values: impl IntoIterator<Item = &'a [u8]>) -> bool {
        values.into_iter().any(|v| {
            let name = v.split(|b| *b == b'=').next().unwrap_or_default();
            let name = name.strip_prefix(b"__Host-").unwrap_or(name);
            name.starts_with(b"zitadel-session")
        })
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

    pub(crate) fn login_url(&self) -> &Url {
        &self.login_url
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
        let mut url = self.login_url.clone();
        url.query_pairs_mut().append_pair("team", team.as_str());
        Err(ZitadelAuthError::login_required(Some(url)))
    }

    /// Loads the session, renews its token when it is about to expire, and saves it.
    pub async fn open(&self, parts: &Parts) -> Result<Option<ZitadelRenewedSession>> {
        let Some(mut session) = self.source.load(parts).await? else {
            return Ok(None);
        };
        let now = self.services.unix_now();
        let mut changed = now.saturating_sub(session.last_used) >= Self::TOUCH;
        if session.tokens.expires_at <= now + Self::WINDOW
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
                // The old token still works for a short time.
                Err(error) if error.is_temporary() && session.tokens.expires_at > now => {}
                Err(error) => return Err(error),
            }
        }
        let mut cookies = Vec::new();
        if changed {
            session.last_used = now;
            cookies = self.source.save(&session).await?;
        }
        Ok(Some(ZitadelRenewedSession { session, cookies }))
    }

    /// FR-028: another request can have renewed. A cookie is never deleted here.
    async fn after_refusal(
        &self,
        parts: &Parts,
        session: ZitadelUserSession,
    ) -> Result<Option<ZitadelRenewedSession>> {
        let fresh = self.source.load(parts).await?;
        if let Some(fresh) = fresh
            && fresh.tokens.access_token.reveal() != session.tokens.access_token.reveal()
        {
            return Ok(Some(ZitadelRenewedSession {
                session: fresh,
                cookies: Vec::new(),
            }));
        }
        // A session in an own store ends. A cookie is never deleted here (FR-028).
        if self.source.keeps_sessions() {
            self.source.end(session).await?;
            return Err(ZitadelAuthError::RenewalRefused);
        }
        let now = self.services.unix_now();
        if session.tokens.expires_at > now {
            return Ok(Some(ZitadelRenewedSession {
                session,
                cookies: Vec::new(),
            }));
        }
        // FR-028: another server can have renewed, so wait a minute. Then log in again.
        if now < session.tokens.expires_at + 60 {
            return Err(ZitadelAuthError::TryAgain);
        }
        Ok(None)
    }
}

#[cfg(test)]
#[cfg(feature = "tokio")]
mod tests {
    use super::*;
    use crate::credential::{ZitadelAccessToken, ZitadelSecret};
    use crate::testkit::{ZitadelFixedClock, ZitadelScriptedTransport, services};
    use std::time::Duration;

    const LIFETIME: ZitadelLifetime = ZitadelLifetime {
        idle: Duration::from_secs(100),
        max: Duration::from_secs(1000),
    };

    fn parts(cookies: &[HeaderValue]) -> Parts {
        let pairs: Vec<_> = cookies
            .iter()
            .map(|c| c.to_str().unwrap().split(';').next().unwrap())
            .filter(|c| !c.ends_with('='))
            .collect();
        http::Request::get("https://app.test/")
            .header(http::header::COOKIE, pairs.join("; "))
            .body(())
            .unwrap()
            .into_parts()
            .0
    }

    fn session(padding: usize) -> ZitadelUserSession {
        let tokens =
            ZitadelTokenSet::new(ZitadelAccessToken::new("a".repeat(padding.max(1))), 2000);
        ZitadelUserSession::new("s".parse().unwrap(), "u".parse().unwrap(), tokens, 1000)
    }

    fn sealer() -> ZitadelSealer {
        ZitadelSealer::new(&[ZitadelSecret::new("k".repeat(32))]).unwrap()
    }

    fn url() -> Url {
        Url::parse("https://app.test/auth/callback").unwrap()
    }

    #[tokio::test]
    async fn a_large_session_is_split_and_ends_after_the_idle_time() {
        let clock = ZitadelFixedClock::at(1000);
        let services = services(ZitadelScriptedTransport::default(), clock.clone());
        let source = ZitadelCookieSession::new(sealer(), LIFETIME, &url(), services);
        let cookies = source.save(&session(6000)).await.unwrap();
        assert!(
            cookies[0]
                .to_str()
                .unwrap()
                .starts_with("__Host-zitadel-session.1=")
        );
        assert!(cookies[0].to_str().unwrap().ends_with("Secure"));
        let loaded = source.load(&parts(&cookies)).await.unwrap().unwrap();
        assert_eq!(loaded.user_id.as_str(), "u");
        clock.advance(Duration::from_secs(100));
        assert!(source.load(&parts(&cookies)).await.unwrap().is_none());
        assert!(matches!(
            source.save(&session(40_000)).await,
            Err(ZitadelAuthError::SessionTooLarge)
        ));
    }

    #[tokio::test]
    async fn a_stored_session_stays_ended() {
        let clock = ZitadelFixedClock::at(1000);
        let services = services(ZitadelScriptedTransport::default(), clock.clone());
        let store = ZitadelMemoryStore::default();
        let source = ZitadelStoredSession::new(store.clone(), sealer(), LIFETIME, &url(), services);
        let cookies = source.save(&session(1)).await.unwrap();
        let mut loaded = source.load(&parts(&cookies)).await.unwrap().unwrap();
        store.delete_by_user(&loaded.user_id).await.unwrap();
        loaded.last_used += 1;
        assert!(source.save(&loaded).await.is_err());
        assert!(source.load(&parts(&cookies)).await.unwrap().is_none());
    }

    #[tokio::test]
    async fn a_refused_renewal_ends_a_stored_session_only() {
        let clock = ZitadelFixedClock::at(1000);
        let transport = ZitadelScriptedTransport::default();
        let services = services(transport.clone(), clock);
        let store = ZitadelMemoryStore::default();
        let source = Arc::new(ZitadelStoredSession::new(
            Arc::new(store),
            sealer(),
            LIFETIME,
            &url(),
            services.clone(),
        ));
        let (client, _) = crate::grant::tests::client(&services);
        let sessions = ZitadelSessions::new(
            source.clone(),
            ZitadelTokenRenewer::new(client, None, services.clone()),
            services,
            url(),
        );
        let mut session = session(1);
        session.tokens.expires_at = 1010;
        session.tokens.refresh_token = Some(crate::credential::ZitadelRefreshToken::new("r"));
        let cookies = source.save(&session).await.unwrap();
        transport.answer(
            200,
            &serde_json::json!({"issuer": "https://issuer.test",
                "token_endpoint": "https://issuer.test/token",
                "jwks_uri": "https://issuer.test/keys"}),
        );
        transport.answer(400, &serde_json::json!({"error": "invalid_grant"}));

        let result = sessions.open(&parts(&cookies)).await;

        assert!(matches!(result, Err(ZitadelAuthError::RenewalRefused)));
        assert!(source.load(&parts(&cookies)).await.unwrap().is_none());
    }

    #[test]
    fn a_session_stands_for_the_user_of_its_login() {
        let mut session = session(0);
        session.tokens.scopes = vec!["orders".parse().unwrap()];
        session.team = Some("team-2".parse().unwrap());

        let principal = session
            .principal(&crate::dialect::ZitadelV5Dialect)
            .unwrap();

        assert_eq!(principal.id, session.user_id);
        assert_eq!(principal.claims.string("sid"), Some(session.id.as_str()));
        assert_eq!(principal.claims.string("scope"), Some("orders"));
        assert_eq!(principal.team, session.team);
    }

    #[tokio::test]
    async fn a_renewal_without_scopes_keeps_the_granted_ones() {
        let transport = ZitadelScriptedTransport::default();
        let services = services(transport.clone(), ZitadelFixedClock::at(1000));
        let source = Arc::new(ZitadelStoredSession::new(
            Arc::new(ZitadelMemoryStore::default()),
            sealer(),
            LIFETIME,
            &url(),
            services.clone(),
        ));
        let (client, _) = crate::grant::tests::client(&services);
        let sessions = ZitadelSessions::new(
            source.clone(),
            ZitadelTokenRenewer::new(client, None, services.clone()),
            services,
            url(),
        );
        let mut session = session(1);
        session.tokens.expires_at = 1010;
        session.tokens.scopes = vec!["orders".parse().unwrap()];
        session.tokens.refresh_token = Some(crate::credential::ZitadelRefreshToken::new("r"));
        let cookies = source.save(&session).await.unwrap();
        transport.answer(
            200,
            &serde_json::json!({"issuer": "https://issuer.test",
                "token_endpoint": "https://issuer.test/token",
                "jwks_uri": "https://issuer.test/keys"}),
        );
        transport.answer(
            200,
            &serde_json::json!({"access_token": "n", "expires_in": 3600, "token_type": "Bearer"}),
        );

        let renewed = sessions.open(&parts(&cookies)).await.unwrap().unwrap();

        assert_eq!(
            renewed.session.tokens.scopes,
            ["orders".parse::<ZitadelScope>().unwrap()]
        );
    }

    /// The session payloads of `cookie.json`, and an API that has no token yet.
    #[test]
    fn a_session_of_another_library_keeps_every_value() {
        let path = concat!(
            env!("CARGO_MANIFEST_DIR"),
            "/../auth-testdata/vectors/cookie.json"
        );
        let vectors: serde_json::Value =
            serde_json::from_slice(&std::fs::read(path).unwrap()).unwrap();
        let mut payloads: Vec<_> = vectors["payloads"]
            .as_array()
            .unwrap()
            .iter()
            .filter(|p| p["purpose"] == "session")
            .map(|p| p["json"].clone())
            .collect();
        let mut asked = payloads[0].clone();
        asked["resources"] = serde_json::json!({
            "https://billing.example.com": {},
            "https://payroll.example.com": {"project": "287123"}
        });
        payloads.push(asked);
        let path = concat!(
            env!("CARGO_MANIFEST_DIR"),
            "/../auth-testdata/vectors/resources.json"
        );
        let vectors: serde_json::Value =
            serde_json::from_slice(&std::fs::read(path).unwrap()).unwrap();
        let secret = ZitadelSecret::new(vectors["secret"].as_str().unwrap());
        let sealer = ZitadelSealer::new(&[secret]).unwrap();
        for shared in vectors["payloads"].as_array().unwrap() {
            if shared["purpose"] == "session" {
                let value = shared["sealed"].as_str().unwrap();
                let opened = sealer.open("session", value).unwrap();
                payloads.push(serde_json::from_slice(&opened).unwrap());
            }
        }
        for payload in payloads {
            let session: ZitadelUserSession = serde_json::from_value(payload.clone()).unwrap();
            assert_eq!(serde_json::to_value(&session).unwrap(), payload);
        }
    }
}
