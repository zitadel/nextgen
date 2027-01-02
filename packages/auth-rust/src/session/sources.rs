use crate::config::ZitadelLifetime;
use crate::credential::{ZitadelAccessToken, ZitadelSealer, ZitadelSecret};
use crate::failure::Invalid as _;
use crate::failure::{Result, ZitadelAuthError};
use crate::grant::ZitadelTokenSet;
use crate::identifier::{
    ZitadelProjectId, ZitadelServerSessionId, ZitadelSessionId, ZitadelUserId, is_loopback,
};
use crate::port::{
    ZitadelClock, ZitadelHttpClient, ZitadelRuntime, ZitadelServices, unix_seconds, within,
};
use crate::proxy::SERVER_COOKIE;
use crate::session::{ZitadelUserSession, ZitadelUserSessionSource};
use async_trait::async_trait;
use bytes::Bytes;
use http::request::Parts;
use http::{HeaderValue, Method, StatusCode, header};
use serde::Deserialize;
use std::collections::{BTreeMap, BTreeSet, HashMap};
use std::fmt::Write as _;
use std::sync::{Arc, Mutex, PoisonError};
use std::time::Duration;
use url::Url;

/// The name of the session cookie over `https`.
pub const SESSION_COOKIE: &str = "__Host-zitadel-session";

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
        ))
        .invalid("header")?;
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
            // A browser sends the cookie of the closest path first, so it wins.
            .fold(HashMap::new(), |mut jar, (name, value)| {
                jar.entry(name).or_insert(value);
                jar
            })
    }
}

const PURPOSE: &str = "session";

const ID_PURPOSE: &str = "session-id";

const CHUNK: usize = 4000;

const CHUNKS: usize = 9;

/// A source of the library that clears its own cookies when a session has passed its idle or
/// maximum lifetime.
#[async_trait]
pub(crate) trait LapsingSource: Send + Sync {
    /// The session of a request. When its lifetime has passed, it is none, with the cookies that
    /// clear it, and a stored session is deleted.
    async fn load_lapsing(
        &self,
        request: &Parts,
    ) -> Result<(Option<ZitadelUserSession>, Vec<HeaderValue>)>;
}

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

    /// The session of the cookie, whatever its age. A cookie that cannot be opened is none.
    fn read(&self, request: &Parts) -> Option<ZitadelUserSession> {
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
        let plain = self.sealer.open(PURPOSE, &value).ok()?;
        let mut session = serde_json::from_slice::<ZitadelUserSession>(&plain).ok()?;
        session.checked_at = self.services.unix_now();
        session.chunks = chunks;
        session.stored = true;
        Some(session)
    }
}

#[async_trait]
impl LapsingSource for ZitadelCookieSession {
    async fn load_lapsing(
        &self,
        request: &Parts,
    ) -> Result<(Option<ZitadelUserSession>, Vec<HeaderValue>)> {
        match self.read(request) {
            Some(session) if session.ended(self.lifetime, session.checked_at) => {
                Ok((None, self.end(session).await?))
            }
            session => Ok((session, Vec::new())),
        }
    }
}

#[async_trait]
impl ZitadelUserSessionSource for ZitadelCookieSession {
    async fn load(&self, request: &Parts) -> Result<Option<ZitadelUserSession>> {
        Ok(self.load_lapsing(request).await?.0)
    }

    async fn save(&self, session: &ZitadelUserSession) -> Result<Vec<HeaderValue>> {
        let plain = serde_json::to_vec(session).map_err(|_| ZitadelAuthError::SessionTooLarge)?;
        let value = self.sealer.seal(PURPOSE, &plain)?;
        let age = session.remaining(self.lifetime, self.services.unix_now());
        let name = self.cookies.name(SESSION_COOKIE);
        // A new login cannot know what an earlier one left in the browser, so it clears all.
        let last = if session.stored {
            session.chunks
        } else {
            CHUNKS
        };
        if value.len() <= CHUNK {
            let mut out = vec![self.cookies.set(name, &value, age)?];
            out.extend(self.clear_chunks(1, last)?);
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
        out.extend(self.clear_chunks(used + 1, last)?);
        Ok(out)
    }

    async fn end(&self, _: ZitadelUserSession) -> Result<Vec<HeaderValue>> {
        let mut out = vec![self.cookies.clear(self.cookies.name(SESSION_COOKIE))?];
        // Every part, so that a part of an earlier login cannot come back.
        out.extend(self.clear_chunks(1, CHUNKS)?);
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

/// The most records of one user that a memory store keeps. The oldest one goes first.
const MEMORY_RECORDS_PER_USER: usize = 100;

/// The most records that a memory store keeps. A create beyond it fails.
const MEMORY_RECORDS: usize = 100_000;

/// A record of a memory store, with the order in which it was created.
struct MemoryEntry {
    sequence: u64,
    record: ZitadelUserSessionRecord,
}

/// The records of a memory store, indexed by creation order and user.
#[derive(Default)]
struct MemoryRecords {
    next: u64,
    entries: HashMap<ZitadelSessionId, MemoryEntry>,
    by_sequence: BTreeMap<u64, ZitadelSessionId>,
    by_user: HashMap<ZitadelUserId, BTreeSet<u64>>,
}

impl MemoryRecords {
    fn put(&mut self, record: ZitadelUserSessionRecord, sequence: u64) {
        self.by_sequence.insert(sequence, record.id.clone());
        self.by_user
            .entry(record.user_id.clone())
            .or_default()
            .insert(sequence);
        self.entries
            .insert(record.id.clone(), MemoryEntry { sequence, record });
    }

    fn remove(&mut self, id: &ZitadelSessionId) {
        let Some(entry) = self.entries.remove(id) else {
            return;
        };
        self.by_sequence.remove(&entry.sequence);
        if let Some(sequences) = self.by_user.get_mut(&entry.record.user_id) {
            sequences.remove(&entry.sequence);
            if sequences.is_empty() {
                self.by_user.remove(&entry.record.user_id);
            }
        }
    }

    fn oldest(&self, user: &ZitadelUserId) -> Option<ZitadelSessionId> {
        let sequence = self.by_user.get(user)?.first()?;
        self.by_sequence.get(sequence).cloned()
    }

    fn create(&mut self, record: ZitadelUserSessionRecord) {
        self.remove(&record.id);
        if self
            .by_user
            .get(&record.user_id)
            .is_some_and(|sequences| sequences.len() >= MEMORY_RECORDS_PER_USER)
            && let Some(oldest) = self.oldest(&record.user_id)
        {
            self.remove(&oldest);
        }
        if self.entries.len() >= MEMORY_RECORDS
            && let Some(oldest) = self.by_sequence.values().next().cloned()
        {
            self.remove(&oldest);
        }
        let sequence = self.next;
        self.next += 1;
        self.put(record, sequence);
    }

    fn update(&mut self, record: ZitadelUserSessionRecord) -> bool {
        let Some(sequence) = self.entries.get(&record.id).map(|entry| entry.sequence) else {
            return false;
        };
        self.remove(&record.id);
        self.put(record, sequence);
        true
    }
}

/// A store in memory, for tests and one-process applications.
///
/// The memory store keeps at most 100 records per user and 100000 in total; when a limit is
/// reached, the oldest record is dropped.
#[derive(Clone, Default)]
pub struct ZitadelMemoryStore {
    records: Arc<Mutex<MemoryRecords>>,
}

impl ZitadelMemoryStore {
    fn records(&self) -> std::sync::MutexGuard<'_, MemoryRecords> {
        self.records.lock().unwrap_or_else(PoisonError::into_inner)
    }
}

#[async_trait]
impl ZitadelUserSessionStore for ZitadelMemoryStore {
    async fn create(&self, record: ZitadelUserSessionRecord) -> Result<()> {
        self.records().create(record);
        Ok(())
    }

    async fn read(&self, id: &ZitadelSessionId) -> Result<Option<ZitadelUserSessionRecord>> {
        Ok(self
            .records()
            .entries
            .get(id)
            .map(|entry| entry.record.clone()))
    }

    async fn update_if_present(&self, record: ZitadelUserSessionRecord) -> Result<bool> {
        Ok(self.records().update(record))
    }

    async fn delete(&self, id: &ZitadelSessionId) -> Result<()> {
        self.records().remove(id);
        Ok(())
    }
}

#[async_trait]
impl ZitadelSessionIndex for ZitadelMemoryStore {
    async fn delete_by_user(&self, id: &ZitadelUserId) -> Result<()> {
        let mut records = self.records();
        let ids: Vec<ZitadelSessionId> = records
            .by_user
            .get(id)
            .into_iter()
            .flatten()
            .filter_map(|sequence| records.by_sequence.get(sequence).cloned())
            .collect();
        for id in ids {
            records.remove(&id);
        }
        Ok(())
    }

    async fn delete_by_server_session(&self, id: &ZitadelServerSessionId) -> Result<()> {
        let mut records = self.records();
        let ids: Vec<ZitadelSessionId> = records
            .entries
            .iter()
            .filter(|(_, entry)| entry.record.server_session_id.as_ref() == Some(id))
            .map(|(key, _)| key.clone())
            .collect();
        for id in ids {
            records.remove(&id);
        }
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

impl ZitadelStoredSession {
    /// The session that the cookie names, whatever its age.
    async fn read(&self, request: &Parts) -> Result<Option<ZitadelUserSession>> {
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
        session.checked_at = self.services.unix_now();
        session.stored = true;
        Ok(Some(session))
    }
}

#[async_trait]
impl LapsingSource for ZitadelStoredSession {
    async fn load_lapsing(
        &self,
        request: &Parts,
    ) -> Result<(Option<ZitadelUserSession>, Vec<HeaderValue>)> {
        match self.read(request).await? {
            Some(session) if session.ended(self.lifetime, session.checked_at) => {
                Ok((None, self.end(session).await?))
            }
            session => Ok((session, Vec::new())),
        }
    }
}

#[async_trait]
impl ZitadelUserSessionSource for ZitadelStoredSession {
    fn keeps_sessions(&self) -> bool {
        true
    }

    async fn load(&self, request: &Parts) -> Result<Option<ZitadelUserSession>> {
        Ok(self.load_lapsing(request).await?.0)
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

pub(crate) const CSRF_HEADER: &str = "x-zitadel-csrf";

/// How long a token of another project is not asked about again.
const FOREIGN_LIFE: u64 = 300;

/// The most tokens of other projects that are remembered.
const FOREIGN_LIMIT: usize = 1024;

type Foreign = Arc<Mutex<HashMap<[u8; 32], u64>>>;

/// The session lives at ZITADEL, and the cookie holds its token.
#[derive(Clone)]
pub struct ZitadelHostedSession {
    pub(crate) project_id: ZitadelProjectId,
    pub(crate) secret: ZitadelSecret,
    client: Arc<dyn ZitadelHttpClient>,
    clock: Arc<dyn ZitadelClock>,
    runtime: Option<Arc<dyn ZitadelRuntime>>,
    pub(crate) server: Option<Url>,
    secure: bool,
    per_request: bool,
    trust: bool,
    pub(crate) timeout: Duration,
    foreign: Foreign,
}

/// The answer about a session.
#[derive(Deserialize)]
struct Answer {
    #[serde(default)]
    session_id: Option<String>,
    #[serde(default)]
    project_id: Option<String>,
    #[serde(default)]
    user_id: Option<String>,
    #[serde(default)]
    expires_at: Option<String>,
    #[serde(default)]
    user: Option<User>,
}

#[derive(Deserialize, Default)]
struct User {
    #[serde(default)]
    identifier: Option<String>,
    #[serde(default)]
    identifier_property: Option<String>,
    #[serde(default)]
    display: Option<String>,
}

#[derive(Deserialize)]
struct Csrf {
    csrf_token: String,
}

/// What an answer about a session says.
enum Verdict {
    /// The session is live, until the time when the answer names one.
    Live(Box<Answer>, Option<u64>),
    /// The token is dead, so its cookie goes.
    Refused,
    /// The token is of another project or user, so it does not count.
    Anonymous,
    /// The server did not say.
    Undecided,
}

/// The `code` of a refusal.
fn refusal_code(body: &[u8]) -> String {
    serde_json::from_slice::<serde_json::Value>(body)
        .ok()
        .and_then(|v| v.get("code")?.as_str().map(str::to_owned))
        .unwrap_or_default()
}

/// Keeps the characters that stand for themselves, and writes every other byte as `%XX`.
fn escape(value: &str, plain: &str) -> String {
    let mut out = String::new();
    for byte in value.bytes() {
        if byte.is_ascii_alphanumeric() || plain.as_bytes().contains(&byte) {
            out.push(char::from(byte));
        } else {
            let _ = write!(out, "%{byte:02X}");
        }
    }
    out
}

/// A project as one segment of a path.
pub(crate) fn path_segment(project: &str) -> String {
    escape(project, "-_.~$&+=:@")
}

/// True for a signed token, which is not a session token.
fn is_jwt(token: &str) -> bool {
    let mut parts = token.split('.');
    let header = parts.next().unwrap_or_default();
    parts.count() >= 2
        && crate::jose::decode(header)
            .ok()
            .and_then(|h| serde_json::from_slice::<serde_json::Value>(&h).ok())
            .is_some_and(|h| h.get("alg").is_some())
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
    /// Needs the project and its secret. The address of the server comes from the application
    /// that uses this session source.
    pub fn new(
        project_id: ZitadelProjectId,
        secret: ZitadelSecret,
        http_client: Arc<dyn ZitadelHttpClient>,
        clock: Arc<dyn ZitadelClock>,
    ) -> Self {
        #[cfg(feature = "tokio")]
        let runtime: Option<Arc<dyn ZitadelRuntime>> =
            Some(Arc::new(crate::port::ZitadelTokioRuntime));
        #[cfg(not(feature = "tokio"))]
        let runtime: Option<Arc<dyn ZitadelRuntime>> = None;
        Self {
            project_id,
            secret,
            client: http_client,
            clock,
            runtime,
            server: None,
            secure: true,
            per_request: false,
            trust: false,
            timeout: crate::config::DEFAULT_PROXY_TIMEOUT,
            foreign: Foreign::default(),
        }
    }

    /// A copy that asks this server. Over `http` on a loopback address the cookie has no
    /// `__Host-` prefix, so pass `secure` as `false` for such an application.
    ///
    /// # Errors
    /// `config_invalid` without a project or a secret, or for a server without `https`.
    pub(crate) fn for_server(&self, server: Url, secure: bool) -> Result<Self> {
        if self.project_id.as_str().is_empty() {
            return Err(ZitadelAuthError::config_invalid("project_id"));
        }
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

    /// Takes the public address of the application, and with it the name of the cookie, from
    /// each request.
    #[must_use]
    pub(crate) fn per_request_origin(mut self) -> Self {
        self.per_request = true;
        self
    }

    /// Reads that address from `X-Forwarded-Proto` and `-Host`, behind a proxy that sets
    /// them.
    #[must_use]
    pub(crate) fn trust_forwarded_headers(mut self) -> Self {
        self.trust = true;
        self
    }

    /// The time limit of each call to ZITADEL.
    #[must_use]
    pub(crate) fn call_timeout(mut self, timeout: Duration) -> Self {
        self.timeout = timeout;
        self
    }

    /// The same, with the runtime that the application chose.
    pub(crate) fn with_runtime(mut self, runtime: Arc<dyn ZitadelRuntime>) -> Self {
        self.runtime = Some(runtime);
        self
    }

    pub(crate) fn trusts_forwarded_headers(&self) -> bool {
        self.trust
    }

    /// The address of the application that a request came to.
    pub(crate) fn origin(&self, request: &Parts) -> Url {
        let header = |name: &str| {
            request
                .headers
                .get(name)
                .and_then(|v| v.to_str().ok())
                .filter(|v| !v.is_empty())
        };
        let mut scheme = request.uri.scheme_str().unwrap_or("http").to_owned();
        let mut host = header("host")
            .or_else(|| request.uri.authority().map(http::uri::Authority::as_str))
            .unwrap_or("localhost")
            .to_owned();
        if self.trust {
            let first = |name: &str| {
                header(name)
                    .and_then(|v| v.split(',').next())
                    .map(str::trim)
                    .filter(|v| !v.is_empty())
            };
            if let Some(proto) = first("x-forwarded-proto") {
                scheme = proto.to_ascii_lowercase();
            }
            if let Some(forwarded) = first("x-forwarded-host") {
                forwarded.clone_into(&mut host);
            }
        }
        Url::parse(&format!("{scheme}://{host}"))
            .ok()
            .filter(|u| matches!(u.scheme(), "http" | "https"))
            .or_else(|| Url::parse("http://localhost").ok())
            .unwrap_or_else(|| unreachable!("a fixed address parses"))
    }

    fn secure_for(&self, request: &Parts) -> bool {
        if !self.per_request {
            return self.secure;
        }
        let origin = self.origin(request);
        origin.scheme() != "http" || !is_loopback(&origin)
    }

    fn own_name(&self, secure: bool) -> String {
        let project = escape(self.project_id.as_str(), "-_");
        format!("{}_{project}", shared_name(secure))
    }

    /// The name of the cookie of the application, for its configured address.
    pub(crate) fn cookie_name(&self) -> String {
        self.own_name(self.secure)
    }

    /// The names of the cookie of the application and of the one of ZITADEL, for a request.
    pub(crate) fn cookies(&self, request: &Parts) -> (String, String) {
        let secure = self.secure_for(request);
        (self.own_name(secure), shared_name(secure))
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
        let project = path_segment(self.project_id.as_str());
        let address = format!(
            "{}/api/v1/projects/{project}/{path}",
            server.as_str().trim_end_matches('/')
        );
        self.send(Self::request(method, &address, token, csrf)?)
            .await
    }

    /// A call with the token in the cookie that ZITADEL reads.
    pub(crate) fn request(
        method: Method,
        address: &str,
        token: &str,
        csrf: Option<&str>,
    ) -> Result<http::Request<Bytes>> {
        let mut cookie =
            HeaderValue::from_str(&format!("__Host-{SERVER_COOKIE}={token}")).invalid("header")?;
        cookie.set_sensitive(true);
        let mut request = http::Request::builder()
            .method(method)
            .uri(address)
            .header(header::COOKIE, cookie);
        if let Some(csrf) = csrf {
            request = request.header(CSRF_HEADER, csrf);
        }
        request.body(Bytes::new()).invalid("http")
    }

    /// Sends with the time limit, so that a server that stalls does not hang a page.
    pub(crate) async fn send(
        &self,
        request: http::Request<Bytes>,
    ) -> Result<http::Response<Bytes>> {
        self.limit(self.client.send(request)).await?
    }

    /// Runs a future with the time limit of a call. A timeout is `server_unavailable`.
    pub(crate) async fn limit<F: Future>(&self, future: F) -> Result<F::Output> {
        match &self.runtime {
            Some(runtime) => within(runtime.as_ref(), self.timeout, future).await,
            None => Ok(future.await),
        }
    }

    fn remember_foreign(&self, token: &str) {
        let now = unix_seconds(self.clock.now());
        let mut foreign = self.foreign.lock().unwrap_or_else(PoisonError::into_inner);
        foreign.retain(|_, until| *until > now);
        if foreign.len() < FOREIGN_LIMIT {
            foreign.insert(crate::jose::sha256(token.as_bytes()), now + FOREIGN_LIFE);
        }
    }

    fn is_foreign(&self, token: &str) -> bool {
        let now = unix_seconds(self.clock.now());
        let foreign = self.foreign.lock().unwrap_or_else(PoisonError::into_inner);
        foreign
            .get(&crate::jose::sha256(token.as_bytes()))
            .is_some_and(|until| *until > now)
    }

    /// What an answer of `GET sessions/me` says about a token.
    fn judge(&self, token: &str, status: StatusCode, body: &[u8]) -> Verdict {
        match status {
            StatusCode::UNAUTHORIZED => return Verdict::Refused,
            StatusCode::NOT_FOUND if refusal_code(body) == "sess.not_found" => {
                return Verdict::Refused;
            }
            StatusCode::FORBIDDEN if refusal_code(body) == "sess.project_mismatch" => {
                self.remember_foreign(token);
                return Verdict::Anonymous;
            }
            StatusCode::OK => {}
            _ => return Verdict::Undecided,
        }
        let answer = serde_json::from_slice::<serde_json::Value>(body)
            .ok()
            .filter(serde_json::Value::is_object)
            .and_then(|v| serde_json::from_value::<Answer>(v).ok());
        let Some(answer) = answer else {
            return Verdict::Undecided;
        };
        if answer.project_id.as_deref() != Some(self.project_id.as_str()) {
            self.remember_foreign(token);
            return Verdict::Anonymous;
        }
        // A time that cannot be read is no reason to end a session that the server calls live.
        let expires = answer.expires_at.as_deref().and_then(rfc3339);
        let now = unix_seconds(self.clock.now());
        if answer.user_id.as_deref().is_none_or(str::is_empty)
            || expires.is_some_and(|expires| now >= expires)
        {
            return Verdict::Anonymous;
        }
        Verdict::Live(Box::new(answer), expires)
    }

    /// The cookie of the application for a session that the shared cookie holds.
    fn copied(&self, name: &str, token: &str, expires: Option<u64>) -> Result<HeaderValue> {
        let now = unix_seconds(self.clock.now());
        let age = expires.map(|expires| expires.saturating_sub(now).max(1));
        hosted_cookie(name, token, age)
    }

    /// The session of a request, and the cookies that its answer must carry.
    ///
    /// # Errors
    /// `server_unavailable` when ZITADEL did not say.
    pub(crate) async fn probe(
        &self,
        request: &Parts,
    ) -> Result<(Option<ZitadelUserSession>, Vec<HeaderValue>)> {
        let none = Ok((None, Vec::new()));
        let (own, shared) = self.cookies(request);
        let jar = Cookies::read(request);
        let found = [&own, &shared].into_iter().find_map(|name| {
            let token = *jar.get(name.as_str())?;
            (!token.is_empty()).then_some((name, token))
        });
        let Some((name, token)) = found else {
            return none;
        };
        if self.is_foreign(token) || HeaderValue::from_str(token).is_err() {
            return none;
        }
        let response = match self.call(Method::GET, "sessions/me", token, None).await {
            Ok(response) => response,
            Err(error @ ZitadelAuthError::ConfigInvalid { .. }) => return Err(error),
            Err(error) => return Err(ZitadelAuthError::server_unavailable(error)),
        };
        match self.judge(token, response.status(), response.body()) {
            Verdict::Undecided => Err(ZitadelAuthError::unavailable()),
            Verdict::Refused => Ok((None, vec![hosted_cookie(name, "", Some(0))?])),
            Verdict::Anonymous => none,
            Verdict::Live(answer, expires) => {
                let cookies = if *name == shared {
                    vec![self.copied(&own, token, expires)?]
                } else {
                    Vec::new()
                };
                Ok((self.session(token, *answer, expires), cookies))
            }
        }
    }

    fn session(
        &self,
        token: &str,
        answer: Answer,
        expires: Option<u64>,
    ) -> Option<ZitadelUserSession> {
        let session_id = answer.session_id.unwrap_or_default();
        let user = answer.user.unwrap_or_default();
        let now = unix_seconds(self.clock.now());
        let tokens = ZitadelTokenSet::new(ZitadelAccessToken::new(token), expires.unwrap_or(0));
        let mut session = ZitadelUserSession::new(
            session_id.parse().or_else(|_| "session".parse()).ok()?,
            answer.user_id?.parse().ok()?,
            tokens,
            now,
        );
        session.server_session_id = session_id.parse().ok();
        session.identifier = user.identifier;
        session.identifier_property = user.identifier_property;
        session.display = user.display;
        session.stored = true;
        Some(session)
    }

    /// The cookie of the application for a probe answer that the proxy passed on.
    pub(crate) fn copy(
        &self,
        request: &Parts,
        token: &str,
        status: StatusCode,
        body: &[u8],
    ) -> Option<HeaderValue> {
        match self.judge(token, status, body) {
            Verdict::Live(_, expires) => {
                let (own, _) = self.cookies(request);
                self.copied(&own, token, expires).ok()
            }
            _ => None,
        }
    }

    /// True when the shared cookie that holds this token must go: it is dead, or of this
    /// project. At sign-out the session also ends.
    pub(crate) async fn retire(&self, token: &str, sign_out: bool) -> bool {
        if is_jwt(token) {
            return false;
        }
        let Ok(response) = self.call(Method::GET, "sessions/me", token, None).await else {
            return false;
        };
        match response.status() {
            StatusCode::UNAUTHORIZED => return true,
            StatusCode::NOT_FOUND | StatusCode::FORBIDDEN => {
                return refusal_code(response.body()) == "sess.not_found";
            }
            StatusCode::OK => {}
            _ => return false,
        }
        let answer = serde_json::from_slice::<Answer>(response.body()).ok();
        let own = answer
            .and_then(|a| a.project_id)
            .is_some_and(|p| p == self.project_id.as_str());
        if own && sign_out && self.revoke(token).await.is_err() {
            tracing::warn!("the shared session at the server was not ended");
        }
        own
    }

    /// Ends the session of a token at ZITADEL.
    async fn revoke(&self, token: &str) -> Result<()> {
        let response = self
            .call(Method::GET, "sessions/me/csrf", token, None)
            .await?;
        if response.status() == StatusCode::UNAUTHORIZED {
            return Ok(());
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
        Ok(())
    }

    /// Ends the sessions of a request at ZITADEL, and returns the cookies to clear. They are
    /// cleared also when ZITADEL does not answer.
    pub(crate) async fn sign_out(&self, request: &Parts) -> Vec<HeaderValue> {
        let (own, shared) = self.cookies(request);
        let jar = Cookies::read(request);
        let mut names = Vec::new();
        if let Some(token) = jar.get(own.as_str()).filter(|t| !t.is_empty()) {
            if self.revoke(token).await.is_err() {
                tracing::warn!("the session at the server was not ended");
            }
            names.push(own);
        }
        if let Some(token) = jar.get(shared.as_str()).filter(|t| !t.is_empty())
            && self.retire(token, true).await
        {
            names.push(shared);
        }
        names
            .iter()
            .filter_map(|name| hosted_cookie(name, "", Some(0)).ok())
            .collect()
    }
}

/// The name of the cookie of ZITADEL.
fn shared_name(secure: bool) -> String {
    let name = format!("__Host-{SERVER_COOKIE}");
    Cookies::for_secure(secure).name(&name).to_owned()
}

/// A cookie of the hosted login. Without an age it lasts as long as the browser.
pub(crate) fn hosted_cookie(name: &str, value: &str, age: Option<u64>) -> Result<HeaderValue> {
    let age = age.map_or_else(String::new, |age| format!("; Max-Age={age}"));
    let secure = if name.starts_with("__Host-") {
        "; Secure"
    } else {
        ""
    };
    let mut header = HeaderValue::from_str(&format!(
        "{name}={value}; Path=/{age}; HttpOnly; SameSite=Lax{secure}"
    ))
    .invalid("header")?;
    header.set_sensitive(true);
    Ok(header)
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
        Ok(self.probe(request).await?.0)
    }

    /// Changes nothing, because ZITADEL holds the session.
    async fn save(&self, _: &ZitadelUserSession) -> Result<Vec<HeaderValue>> {
        Ok(Vec::new())
    }

    async fn end(&self, session: ZitadelUserSession) -> Result<Vec<HeaderValue>> {
        let token = session.tokens.access_token.reveal();
        if !token.is_empty() {
            self.revoke(token).await?;
        }
        Ok(vec![hosted_cookie(&self.cookie_name(), "", Some(0))?])
    }

    fn keeps_sessions(&self) -> bool {
        true
    }

    fn hosted(&self) -> Option<&ZitadelHostedSession> {
        Some(self)
    }
}

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "sources_test.rs"]
pub(crate) mod source_tests;
