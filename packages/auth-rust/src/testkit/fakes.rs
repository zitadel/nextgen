use crate::credential::ZitadelAccessToken;
use crate::dialect::{ZitadelDialect as _, ZitadelPrincipal, ZitadelV4Dialect};
use crate::failure::{Result, ZitadelAuthError};
use crate::grant::ZitadelTokenSet;
use crate::jose::{ZitadelPemSigner, ZitadelSigner};
use crate::port::{ZitadelClock, ZitadelHttpClient, ZitadelRandom};
#[cfg(feature = "tokio")]
use crate::port::{
    ZitadelMemoryCache, ZitadelMemoryLocker, ZitadelServices, ZitadelSystemRandom,
    ZitadelTokioRuntime,
};
use crate::session::ZitadelUserSession;
use async_trait::async_trait;
use bytes::Bytes;
use p256::pkcs8::EncodePrivateKey;
use serde_json::{Value, json};
use std::collections::VecDeque;
use std::sync::{Arc, Mutex, PoisonError};
use std::time::{Duration, SystemTime, UNIX_EPOCH};

pub(super) fn lock<T>(mutex: &Mutex<T>) -> std::sync::MutexGuard<'_, T> {
    mutex.lock().unwrap_or_else(PoisonError::into_inner)
}

/// A clock that moves only when the test moves it. Clones share the time.
#[derive(Debug, Clone)]
pub struct ZitadelFixedClock {
    now: Arc<Mutex<SystemTime>>,
}

impl ZitadelFixedClock {
    /// A clock at this many seconds since 1970.
    pub fn at(seconds: u64) -> Self {
        Self {
            now: Arc::new(Mutex::new(UNIX_EPOCH + Duration::from_secs(seconds))),
        }
    }

    /// Moves the clock forward.
    pub fn advance(&self, duration: Duration) {
        *lock(&self.now) += duration;
    }
}

impl ZitadelClock for ZitadelFixedClock {
    fn now(&self) -> SystemTime {
        *lock(&self.now)
    }
}

/// Predictable bytes. By default a counter, so values differ but repeat between runs.
#[derive(Debug, Default)]
pub struct ZitadelFixedRandom {
    next: Mutex<(u8, usize)>,
    data: Vec<u8>,
}

impl ZitadelFixedRandom {
    /// Gives these bytes again and again. With no bytes it counts, as by default.
    pub fn repeating(data: &[u8]) -> Self {
        Self {
            next: Mutex::default(),
            data: data.to_vec(),
        }
    }
}

impl ZitadelRandom for ZitadelFixedRandom {
    fn fill(&self, bytes: &mut [u8]) -> Result<()> {
        let mut next = lock(&self.next);
        if self.data.is_empty() {
            next.0 = next.0.wrapping_add(1);
            bytes.fill(next.0);
        } else {
            for byte in bytes {
                *byte = self.data[next.1 % self.data.len()];
                next.1 += 1;
            }
        }
        Ok(())
    }
}

/// Answers requests from a list, and records them.
#[derive(Clone, Default)]
pub struct ZitadelScriptedTransport {
    answers: Arc<Mutex<VecDeque<Result<http::Response<Bytes>>>>>,
    requests: Arc<Mutex<Vec<http::Request<Bytes>>>>,
    next: Option<Arc<dyn ZitadelHttpClient>>,
}

impl ZitadelScriptedTransport {
    /// Sends to `next` when no answer is left in the list, so that a test can fail single
    /// requests to a fake server.
    pub fn over(next: impl ZitadelHttpClient + 'static) -> Self {
        Self {
            next: Some(Arc::new(next)),
            ..Self::default()
        }
    }

    /// Adds a JSON answer.
    pub fn answer(&self, status: u16, body: &Value) {
        let mut response = http::Response::new(Bytes::from(body.to_string()));
        *response.status_mut() =
            http::StatusCode::from_u16(status).unwrap_or(http::StatusCode::IM_A_TEAPOT);
        lock(&self.answers).push_back(Ok(response));
    }

    /// Adds a network failure.
    pub fn fail(&self) {
        lock(&self.answers).push_back(Err(ZitadelAuthError::unavailable()));
    }

    /// The requests so far.
    pub fn requests(&self) -> Vec<(http::Method, String, String)> {
        lock(&self.requests)
            .iter()
            .map(|r| {
                (
                    r.method().clone(),
                    r.uri().to_string(),
                    String::from_utf8_lossy(r.body()).into_owned(),
                )
            })
            .collect()
    }
}

#[async_trait]
impl ZitadelHttpClient for ZitadelScriptedTransport {
    async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        let copy = self.next.as_ref().map(|next| (next, request.clone()));
        lock(&self.requests).push(request);
        let answer = lock(&self.answers).pop_front();
        match (answer, copy) {
            (Some(answer), _) => answer,
            (None, Some((next, request))) => next.send(request).await,
            (None, None) => Err(ZitadelAuthError::unavailable()),
        }
    }
}

/// The parts for a test: this transport, this clock, a memory cache and locker, and Tokio.
#[cfg(feature = "tokio")]
pub fn services(
    transport: impl ZitadelHttpClient + 'static,
    clock: ZitadelFixedClock,
) -> ZitadelServices {
    ZitadelServices {
        http_client: Arc::new(transport),
        cache: Arc::new(ZitadelMemoryCache::new(clock.clone())),
        locker: Arc::new(ZitadelMemoryLocker::new(ZitadelTokioRuntime, clock.clone())),
        clock: Arc::new(clock),
        random: Arc::new(ZitadelSystemRandom),
        runtime: Arc::new(ZitadelTokioRuntime),
        timeout: Duration::from_secs(10),
    }
}

/// A new ES256 signer with a random key.
pub fn ec_signer() -> ZitadelPemSigner {
    let mut bytes = [0_u8; 32];
    loop {
        getrandom::fill(&mut bytes).expect("the system random source works");
        if let Ok(key) = p256::ecdsa::SigningKey::from_slice(&bytes) {
            let pem = key
                .to_pkcs8_pem(p256::pkcs8::LineEnding::LF)
                .expect("a key encodes");
            let signer = ZitadelPemSigner::from_pem(&pem).expect("a key decodes");
            let kid = signer.public_key().thumbprint();
            return signer.with_key_id(kid.as_str().parse().expect("a thumbprint is a key ID"));
        }
    }
}

#[cfg(test)]
#[cfg_attr(not(feature = "tokio"), allow(dead_code))]
pub(crate) fn rsa_signer() -> ZitadelPemSigner {
    use rsa::pkcs8::EncodePrivateKey as _;
    let mut rng = getrandom::rand_core::UnwrapErr(getrandom::SysRng);
    let key = rsa::PrivateKey::new(&mut rng, 2048).expect("generates a key");
    let pem = key
        .to_pkcs8_pem(rsa::pkcs8::LineEnding::LF)
        .expect("a key encodes");
    ZitadelPemSigner::from_pem(&pem).expect("a key decodes")
}

/// The user that a fake login signs in.
#[derive(Debug, Clone)]
pub struct ZitadelFakeUser {
    pub(crate) claims: serde_json::Map<String, Value>,
    service: bool,
}

impl ZitadelFakeUser {
    /// A user with this `sub`.
    pub fn new(user_id: &str) -> Self {
        let mut claims = serde_json::Map::new();
        claims.insert("sub".into(), json!(user_id));
        claims.insert("acr".into(), json!("pwd"));
        claims.insert("amr".into(), json!(["pwd"]));
        Self {
            claims,
            service: false,
        }
    }

    /// Makes the caller a service instead of a user. A service has no session.
    #[must_use]
    pub fn as_service(mut self) -> Self {
        self.service = true;
        self
    }

    /// A request of this caller, for tests of an application. A user has a session in it, and a
    /// service has its principal, both where the guards read them.
    pub fn request(&self, method: http::Method, path: &str) -> http::Request<()> {
        let mut request = http::Request::new(());
        *request.method_mut() = method;
        *request.uri_mut() = path.parse().expect("a path");
        self.attach(request.extensions_mut());
        request
    }

    /// Puts the caller into the extensions of a request of any framework.
    pub fn attach(&self, extensions: &mut http::Extensions) {
        if self.service {
            extensions.insert(self.principal());
        } else {
            extensions.insert(self.session());
        }
    }

    /// The caller, as the dialect of ZITADEL v4 reads it.
    pub fn principal(&self) -> ZitadelPrincipal {
        let mut claims = self.claims.clone();
        if self.service {
            for name in ["acr", "amr", "auth_time"] {
                claims.remove(name);
            }
            claims.insert("client_id".into(), claims["sub"].clone());
        } else {
            claims.insert("sid".into(), json!("session"));
        }
        let claims = serde_json::from_value(Value::Object(claims)).expect("claims");
        ZitadelV4Dialect.principal(&claims).expect("a principal")
    }

    /// A session of the user that is valid for one hour from now.
    pub fn session(&self) -> ZitadelUserSession {
        let now = crate::port::unix_seconds(std::time::SystemTime::now());
        let text = |name: &str| self.claims.get(name).and_then(Value::as_str);
        let mut tokens = ZitadelTokenSet::new(ZitadelAccessToken::new("fake"), now + 3600);
        tokens.scopes = text("scope")
            .unwrap_or_default()
            .split_whitespace()
            .filter_map(|s| s.parse().ok())
            .collect();
        let mut session = ZitadelUserSession::new(
            "session".parse().expect("an ID"),
            text("sub").unwrap_or_default().parse().expect("a user ID"),
            tokens,
            now,
        );
        session.team = text("urn:zitadel:iam:user:resourceowner:id").and_then(|t| t.parse().ok());
        session.auth_time = Some(now);
        session.acr = text("acr").map(str::to_owned);
        session.amr = self.claims["amr"]
            .as_array()
            .into_iter()
            .flatten()
            .filter_map(|v| v.as_str().map(str::to_owned))
            .collect();
        session.claims =
            serde_json::from_value(Value::Object(self.claims.clone())).expect("claims");
        session
    }

    /// Adds a claim to every token of the user.
    #[must_use]
    pub fn claim(mut self, name: &str, value: Value) -> Self {
        self.claims.insert(name.to_owned(), value);
        self
    }

    /// Makes the user one who logged in with two factors.
    #[must_use]
    pub fn mfa(self) -> Self {
        self.claim("acr", json!("mfa"))
            .claim("amr", json!(["pwd", "mfa"]))
    }

    /// Gives the user a team.
    #[must_use]
    pub fn team(self, team: &str) -> Self {
        self.claim("urn:zitadel:iam:user:resourceowner:id", json!(team))
    }

    /// Adds a scope.
    #[must_use]
    pub fn scope(self, scope: &str) -> Self {
        let all = match self.claims.get("scope").and_then(Value::as_str) {
            Some(old) if !old.is_empty() => format!("{old} {scope}"),
            _ => scope.to_owned(),
        };
        self.claim("scope", json!(all))
    }

    /// Gives the user a role in a team, in the form of ZITADEL v4.
    #[must_use]
    pub fn role(mut self, role: &str, team: &str) -> Self {
        self.claims
            .entry("urn:zitadel:iam:user:resourceowner:id")
            .or_insert_with(|| json!(team));
        let roles = self
            .claims
            .entry("urn:zitadel:iam:org:project:roles")
            .or_insert_with(|| json!({}));
        roles[role][team] = json!(format!("{team}.example.com"));
        self
    }
}

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "fakes_test.rs"]
mod tests;
