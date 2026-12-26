//! Fakes for tests of applications and own implementations.

#[cfg(feature = "tokio")]
mod contracts;
#[cfg(feature = "tokio")]
pub use contracts::*;

use std::collections::{HashMap, VecDeque};
use std::sync::{Arc, Mutex, PoisonError};
use std::time::{Duration, SystemTime, UNIX_EPOCH};

use async_trait::async_trait;
use bytes::Bytes;
use p256::pkcs8::EncodePrivateKey;
use serde_json::{Value, json};
use url::Url;

use crate::credential::ZitadelAccessToken;
use crate::dialect::{ZitadelDialect as _, ZitadelPrincipal, ZitadelV4Dialect};
use crate::failure::{Result, ZitadelAuthError};
use crate::grant::ZitadelTokenSet;
use crate::jose::{ZitadelJwt, ZitadelPemSigner, ZitadelSigner};
use crate::port::{ZitadelClock, ZitadelHttpClient, ZitadelRandom};
#[cfg(feature = "tokio")]
use crate::port::{
    ZitadelMemoryCache, ZitadelMemoryLocker, ZitadelServices, ZitadelSystemRandom,
    ZitadelTokioRuntime,
};
use crate::session::ZitadelUserSession;

fn lock<T>(mutex: &Mutex<T>) -> std::sync::MutexGuard<'_, T> {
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

/// Predictable bytes: a counter, so values differ but repeat between runs.
#[derive(Debug, Default)]
pub struct ZitadelFixedRandom(Mutex<u8>);

impl ZitadelRandom for ZitadelFixedRandom {
    fn fill(&self, bytes: &mut [u8]) -> Result<()> {
        let mut next = lock(&self.0);
        *next = next.wrapping_add(1);
        bytes.fill(*next);
        Ok(())
    }
}

/// Answers requests from a list, and records them.
#[derive(Clone, Default)]
pub struct ZitadelScriptedTransport {
    answers: Arc<Mutex<VecDeque<Result<http::Response<Bytes>>>>>,
    requests: Arc<Mutex<Vec<http::Request<Bytes>>>>,
}

impl ZitadelScriptedTransport {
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
        lock(&self.requests).push(request);
        lock(&self.answers)
            .pop_front()
            .unwrap_or_else(|| Err(ZitadelAuthError::unavailable()))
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
    claims: serde_json::Map<String, Value>,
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

#[derive(Default)]
struct IssuerState {
    user: Option<ZitadelFakeUser>,
    codes: HashMap<String, (String, String)>,
    refresh_tokens: HashMap<String, ZitadelFakeUser>,
    revoked: Vec<String>,
    counter: u64,
    calls: Vec<String>,
}

/// A login server in memory. It is an HTTP client, so the library talks to it without a network.
#[derive(Clone)]
pub struct ZitadelFakeIssuer {
    issuer: Url,
    clock: ZitadelFixedClock,
    signer: Arc<ZitadelPemSigner>,
    state: Arc<Mutex<IssuerState>>,
}

impl ZitadelFakeIssuer {
    /// The address of the fake.
    pub const ISSUER: &'static str = "https://issuer.test";

    /// A fake whose time is `clock`.
    pub fn new(clock: ZitadelFixedClock) -> Self {
        Self {
            issuer: Url::parse(Self::ISSUER).expect("a constant address"),
            clock,
            signer: Arc::new(ec_signer()),
            state: Arc::default(),
        }
    }

    /// The user that the next login signs in.
    pub fn sign_in(&self, user: ZitadelFakeUser) {
        lock(&self.state).user = Some(user);
    }

    /// Takes the address of a login page, and returns the query of the answer.
    pub fn authorize(&self, login_page: &str) -> String {
        let url = Url::parse(login_page).expect("a login address");
        let query: HashMap<_, _> = url.query_pairs().into_owned().collect();
        let get = |name: &str| query.get(name).cloned().unwrap_or_default();
        let mut state = lock(&self.state);
        state.counter += 1;
        let code = format!("code-{}", state.counter);
        state
            .codes
            .insert(code.clone(), (get("nonce"), get("code_challenge")));
        url::form_urlencoded::Serializer::new(String::new())
            .append_pair("code", &code)
            .append_pair("state", &get("state"))
            .append_pair("iss", Self::ISSUER)
            .finish()
    }

    /// The paths of the calls so far.
    pub fn calls(&self) -> Vec<String> {
        lock(&self.state).calls.clone()
    }

    /// The revoked tokens.
    pub fn revoked(&self) -> Vec<String> {
        lock(&self.state).revoked.clone()
    }

    /// Signs any claims with the key of the fake.
    pub async fn sign(&self, token_type: &str, claims: &Value) -> String {
        ZitadelJwt::sign(self.signer.as_ref(), json!({"typ": token_type}), claims)
            .await
            .expect("the fake signs")
    }

    /// A signed access token of the user for this audience, valid for `life` seconds.
    pub async fn access_token(&self, user: &ZitadelFakeUser, audience: &str, life: u64) -> String {
        self.sign("at+jwt", &self.claims(user, audience, life))
            .await
    }

    fn claims(&self, user: &ZitadelFakeUser, audience: &str, life: u64) -> Value {
        let now = crate::port::unix_seconds(self.clock.now());
        let mut claims = Value::Object(user.claims.clone());
        claims["iss"] = json!(Self::ISSUER);
        claims["aud"] = json!(audience);
        claims["iat"] = json!(now);
        if claims.get("auth_time").is_none() {
            claims["auth_time"] = json!(now);
        }
        claims["exp"] = json!(now + life);
        claims["client_id"] = json!("client");
        claims["jti"] = json!(format!("{}-{now}", claims["sub"]));
        claims
    }

    async fn tokens(&self, form: &HashMap<String, String>) -> (u16, Value) {
        let get = |name: &str| form.get(name).cloned().unwrap_or_default();
        let (user, nonce) = {
            let mut state = lock(&self.state);
            match get("grant_type").as_str() {
                "authorization_code" => {
                    let challenge =
                        crate::jose::encode(&crate::jose::sha256(get("code_verifier").as_bytes()));
                    match state.codes.remove(&get("code")) {
                        Some((nonce, expected)) if expected == challenge => {
                            (state.user.clone(), Some(nonce))
                        }
                        _ => return (400, json!({"error": "invalid_grant"})),
                    }
                }
                "refresh_token" => match state.refresh_tokens.remove(&get("refresh_token")) {
                    Some(user) => (Some(user), None),
                    // ZITADEL v4 answers a second use with invalid_request.
                    None => return (400, json!({"error": "invalid_request"})),
                },
                _ => (Some(ZitadelFakeUser::new("service")), None),
            }
        };
        let Some(user) = user else {
            return (400, json!({"error": "invalid_grant"}));
        };
        let refresh_token = {
            let mut state = lock(&self.state);
            state.counter += 1;
            let token = format!("refresh-{}", state.counter);
            state.refresh_tokens.insert(token.clone(), user.clone());
            token
        };
        let audience = form.get("resource").map_or("client", String::as_str);
        let access_token = self.access_token(&user, audience, 3600).await;
        let mut id_claims = self.claims(&user, "client", 3600);
        if let Some(nonce) = nonce {
            id_claims["nonce"] = json!(nonce);
        }
        let id_token = self.sign("JWT", &id_claims).await;
        (
            200,
            json!({
                "access_token": access_token,
                "token_type": "Bearer",
                "expires_in": 3600,
                "refresh_token": refresh_token,
                "id_token": id_token,
            }),
        )
    }

    #[allow(clippy::unused_self)]
    fn metadata(&self) -> Value {
        let at = |path: &str| format!("{}{path}", Self::ISSUER);
        json!({
            "issuer": Self::ISSUER,
            "authorization_endpoint": at("/authorize"),
            "token_endpoint": at("/token"),
            "jwks_uri": at("/keys"),
            "end_session_endpoint": at("/logout"),
            "revocation_endpoint": at("/revoke"),
            "introspection_endpoint": at("/introspect"),
            "authorization_response_iss_parameter_supported": true,
            "code_challenge_methods_supported": ["S256"],
        })
    }
}

#[async_trait]
impl ZitadelHttpClient for ZitadelFakeIssuer {
    async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        let path = request.uri().path().to_owned();
        let form: HashMap<String, String> = url::form_urlencoded::parse(request.body())
            .into_owned()
            .collect();
        lock(&self.state).calls.push(path.clone());
        if request.uri().host() != self.issuer.host_str() {
            return Err(ZitadelAuthError::unavailable());
        }
        let (status, body) = match path.as_str() {
            "/.well-known/openid-configuration" => (200, self.metadata()),
            "/keys" => (200, json!({"keys": [self.signer.public_key().to_jwk()]})),
            "/token" => self.tokens(&form).await,
            "/revoke" => {
                let token = form.get("token").cloned().unwrap_or_default();
                let mut state = lock(&self.state);
                state.refresh_tokens.remove(&token);
                state.revoked.push(token);
                (200, json!({}))
            }
            "/introspect" => {
                let token = form.get("token").cloned().unwrap_or_default();
                let claims = ZitadelJwt::parse(&token).ok().and_then(|jwt| {
                    jwt.verify(
                        self.signer.public_key(),
                        &crate::jose::ZitadelStandardAlgorithms::all(),
                    )
                    .ok()
                    .cloned()
                });
                match claims {
                    Some(claims) if !lock(&self.state).revoked.contains(&token) => {
                        let mut body = Value::Object(claims.as_map().clone());
                        body["active"] = json!(true);
                        (200, body)
                    }
                    _ => (200, json!({"active": false})),
                }
            }
            _ => (404, json!({})),
        };
        Ok(http::Response::builder()
            .status(status)
            .header(http::header::CONTENT_TYPE, "application/json")
            .body(Bytes::from(body.to_string()))?)
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::dialect::ZitadelPrincipalKind;

    #[test]
    fn a_request_carries_a_session_or_a_service() {
        let user = ZitadelFakeUser::new("ada").role("admin", "acme");
        let request = user.request(http::Method::GET, "/admin");
        let session = request.extensions().get::<ZitadelUserSession>().unwrap();
        assert_eq!(session.user_id.as_str(), "ada");
        assert!(session.access_token().is_ok());

        let request = user.as_service().request(http::Method::GET, "/admin");
        assert!(request.extensions().get::<ZitadelUserSession>().is_none());
        let principal = request.extensions().get::<ZitadelPrincipal>().unwrap();
        assert_eq!(principal.kind, ZitadelPrincipalKind::Service);
    }
}
