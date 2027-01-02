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
        session.claims = serde_json::from_value(Value::Object(self.every_claim())).expect("claims");
        session
    }

    /// The claims of the user, in the form of ZITADEL v4 and of Nextgen. Nextgen names only the
    /// roles of the team of the user.
    pub(crate) fn every_claim(&self) -> serde_json::Map<String, Value> {
        let mut claims = self.claims.clone();
        let team = claims
            .get("urn:zitadel:iam:user:resourceowner:id")
            .and_then(Value::as_str)
            .map(str::to_owned);
        if let Some(team) = &team {
            claims.entry("team_id").or_insert_with(|| json!(team));
        }
        let held = claims
            .get("urn:zitadel:iam:org:project:roles")
            .and_then(Value::as_object);
        if let Some(held) = held {
            let names: Vec<&String> = held
                .iter()
                .filter(|(_, teams)| team.as_ref().is_none_or(|t| teams.get(t).is_some()))
                .map(|(name, _)| name)
                .collect();
            let names = json!(names);
            claims.entry("roles").or_insert(names);
        }
        claims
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

    /// Gives the user a role in a team.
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

#[cfg(test)]
pub(crate) mod keys {
    #![cfg_attr(not(feature = "tokio"), allow(dead_code))]

    use std::collections::{BTreeMap, HashMap};
    use std::future::Future as _;
    use std::pin::pin;
    use std::sync::{LazyLock, Mutex, PoisonError};
    use std::task::{Context, Poll, Waker};

    use p256::pkcs8::{DecodePrivateKey as _, EncodePrivateKey as _, LineEnding};
    use serde_json::{Value, json};

    use crate::jose::{ZitadelPemSigner, ZitadelSigner as _, encode};

    static PEMS: LazyLock<Mutex<HashMap<String, String>>> = LazyLock::new(Mutex::default);

    fn random<const N: usize>() -> [u8; N] {
        let mut bytes = [0_u8; N];
        getrandom::fill(&mut bytes).expect("the system random source works");
        bytes
    }

    fn p256_key() -> p256::SecretKey {
        loop {
            if let Ok(key) = p256::SecretKey::from_slice(&random::<32>()) {
                return key;
            }
        }
    }

    fn fresh(name: &str) -> String {
        let mut rng = getrandom::rand_core::UnwrapErr(getrandom::SysRng);
        if name == "weak" || name.contains("rsa") {
            let bits = if name == "weak" { 1024 } else { 2048 };
            let key = rsa::PrivateKey::new(&mut rng, bits).expect("generates a key");
            return key
                .to_pkcs8_pem(rsa::pkcs8::LineEnding::LF)
                .expect("a key encodes")
                .to_string();
        }
        if name.contains("p384") {
            let key = loop {
                if let Ok(key) = p384::SecretKey::from_slice(&random::<48>()) {
                    break key;
                }
            };
            return key
                .to_pkcs8_pem(LineEnding::LF)
                .expect("a key encodes")
                .to_string();
        }
        if name.contains("ec") {
            return p256_key()
                .to_pkcs8_pem(LineEnding::LF)
                .expect("a key encodes")
                .to_string();
        }
        let mut der = vec![
            0x30, 0x2e, 2, 1, 0, 0x30, 5, 6, 3, 0x2b, 0x65, 0x70, 4, 0x22, 4, 0x20,
        ];
        der.extend(random::<32>());
        format!(
            "-----BEGIN {label}-----\n{}\n-----END {label}-----\n",
            crate::jose::encode_standard(&der),
            label = "PRIVATE KEY"
        )
    }

    /// The PEM of a key. A name such as `rsa-1` always gives the same key within one process.
    pub(crate) fn pem(name: &str) -> String {
        PEMS.lock()
            .unwrap_or_else(PoisonError::into_inner)
            .entry(name.to_owned())
            .or_insert_with(|| fresh(name))
            .clone()
    }

    pub(crate) fn signer(name: &str) -> ZitadelPemSigner {
        let signer = ZitadelPemSigner::from_pem(&pem(name)).expect("a key decodes");
        if name == "rsa-pss" {
            return signer.with_algorithm("PS256").expect("an RSA key fits");
        }
        signer
    }

    /// The public members of the JWK.
    pub(crate) fn jwk(name: &str) -> Value {
        let mut jwk = signer(name).public_key().to_jwk();
        let members = jwk.as_object_mut().expect("an object");
        members.retain(|name, _| ["kty", "crv", "x", "y", "n", "e"].contains(&name.as_str()));
        jwk
    }

    /// The JWK with these members too.
    pub(crate) fn jwk_with(name: &str, members: Value) -> Value {
        let mut jwk = jwk(name);
        let Value::Object(members) = members else {
            unreachable!()
        };
        jwk.as_object_mut().expect("an object").extend(members);
        jwk
    }

    pub(crate) fn p256_secret(name: &str) -> p256::SecretKey {
        p256::SecretKey::from_pkcs8_pem(&pem(name)).expect("a P-256 key")
    }

    pub(crate) fn ed25519_secret(name: &str) -> ed25519_dalek::SigningKey {
        ed25519_dalek::SigningKey::from_pkcs8_pem(&pem(name)).expect("an Ed25519 key")
    }

    /// The private member `d` of the JWK of a P-256 or Ed25519 key.
    pub(crate) fn private_member(name: &str) -> String {
        if name.contains("ec") {
            return encode(&p256_secret(name).to_bytes());
        }
        encode(&ed25519_secret(name).to_bytes())
    }

    /// The RFC 7638 thumbprint.
    pub(crate) fn thumbprint(name: &str) -> String {
        let members: BTreeMap<String, Value> =
            serde_json::from_value(jwk(name)).expect("an object");
        let text = serde_json::to_string(&members).expect("members encode");
        encode(&<sha2::Sha256 as sha2::Digest>::digest(text.as_bytes()))
    }

    /// `{jwk:name}` and `{private:name}` stand for the public JWK and the private member of a key.
    fn expanded(header: &str) -> String {
        let mut header = header.to_owned();
        for name in ["ed", "other-ed", "ec"] {
            let public = format!("{{jwk:{name}}}");
            if header.contains(&public) {
                header = header.replace(&public, &jwk(name).to_string());
            }
            let private = format!("{{private:{name}}}");
            if header.contains(&private) {
                header = header.replace(&private, &private_member(name));
            }
        }
        header
    }

    fn input(header: &str, claims: impl AsRef<[u8]>) -> String {
        format!(
            "{}.{}",
            encode(expanded(header).as_bytes()),
            encode(claims.as_ref())
        )
    }

    /// A compact JWS over exactly these bytes.
    pub(crate) fn jws(key: &str, header: &str, claims: impl AsRef<[u8]>) -> String {
        let input = input(header, claims);
        let signer = signer(key);
        let mut context = Context::from_waker(Waker::noop());
        let Poll::Ready(signature) = pin!(signer.sign(input.as_bytes())).poll(&mut context) else {
            unreachable!("a PEM signer does not wait")
        };
        format!("{input}.{}", encode(&signature.expect("the key signs")))
    }

    /// A JWS with an HMAC of the given secret.
    pub(crate) fn hmac_jws(secret: &[u8], header: &str, claims: impl AsRef<[u8]>) -> String {
        use hmac::{Hmac, KeyInit as _, Mac as _};
        let input = input(header, claims);
        let mut mac = Hmac::<sha2::Sha256>::new_from_slice(secret).expect("any length fits");
        mac.update(input.as_bytes());
        format!("{input}.{}", encode(&mac.finalize().into_bytes()))
    }

    /// A JWS with an HMAC of a fresh secret, which the header names as the symmetric key `{secret}`.
    pub(crate) fn hmac_with_own_key(header: &str, claims: impl AsRef<[u8]>) -> String {
        let secret = random::<32>();
        hmac_jws(
            &secret,
            &header.replace("{secret}", &encode(&secret)),
            claims,
        )
    }

    /// A JWS with an HMAC of the public key of `name`, as a PEM.
    pub(crate) fn hmac_of_public_key(name: &str, header: &str, claims: impl AsRef<[u8]>) -> String {
        use rsa::pkcs8::EncodePublicKey as _;
        let public = rsa::PrivateKey::from_pkcs8_pem(&pem(name))
            .expect("an RSA key")
            .to_public_key()
            .to_public_key_pem(rsa::pkcs8::LineEnding::LF)
            .expect("a key encodes");
        hmac_jws(public.as_bytes(), header, claims)
    }

    /// A JWS with an empty signature.
    pub(crate) fn unsigned(header: &str, claims: impl AsRef<[u8]>) -> String {
        format!("{}.", input(header, claims))
    }

    /// The token with other claims than the signature covers.
    pub(crate) fn reclaimed(token: &str, claims: impl AsRef<[u8]>) -> String {
        let mut parts: Vec<String> = token.split('.').map(str::to_owned).collect();
        parts[1] = encode(claims.as_ref());
        parts.join(".")
    }

    /// A line break before the last four characters.
    pub(crate) fn broken(token: &str) -> String {
        let (start, end) = token.split_at(token.len() - 4);
        format!("{start}\n{end}")
    }

    /// The last character with one of its unused bits set.
    pub(crate) fn unused_bits(token: &str) -> String {
        let (start, end) = token.split_at(token.len() - 1);
        format!("{start}{}", char::from(end.as_bytes()[0] + 1))
    }

    /// Changes the first character of one part of a compact token.
    pub(crate) fn changed(token: &str, part: usize) -> String {
        let mut parts: Vec<String> = token.split('.').map(str::to_owned).collect();
        let first = if parts[part].starts_with('A') {
            "B"
        } else {
            "A"
        };
        parts[part].replace_range(..1, first);
        parts.join(".")
    }

    /// A line break inside the ciphertext of a compact JWE.
    pub(crate) fn split_ciphertext(token: &str) -> String {
        let mut parts: Vec<String> = token.split('.').map(str::to_owned).collect();
        parts[3].insert(2, '\n');
        parts.join(".")
    }

    /// The members of a public key on P-384, for an `epk`.
    pub(crate) fn p384_members() -> Value {
        jwk("p384")
    }

    /// What differs from a plain JWE.
    #[derive(Default)]
    pub(crate) struct Jwe {
        /// `RSA1_5`.
        pub(crate) pkcs1: bool,
        /// ECDH-ES without key wrap.
        pub(crate) direct: bool,
        /// The length of the content key, if not 32 bytes.
        pub(crate) cek: Option<usize>,
        /// The length of the initial value, if not 12 bytes.
        pub(crate) iv: Option<usize>,
        pub(crate) apu: &'static str,
        pub(crate) apv: &'static str,
        /// Members that replace those of the ephemeral key.
        pub(crate) epk: Option<Value>,
    }

    fn kdf(secret: &[u8], algorithm: &str, apu: &str, apv: &str) -> [u8; 32] {
        use sha2::Digest as _;
        let mut hash = sha2::Sha256::new();
        hash.update(1_u32.to_be_bytes());
        hash.update(secret);
        for value in [algorithm, apu, apv] {
            hash.update(u32::try_from(value.len()).expect("short").to_be_bytes());
            hash.update(value.as_bytes());
        }
        hash.update(256_u32.to_be_bytes());
        hash.finalize().into()
    }

    fn sealed(content: &[u8], iv: &[u8], header: &str, plaintext: &[u8]) -> Vec<u8> {
        use aes_gcm::aead::consts::{U12, U16};
        use aes_gcm::aead::{Aead as _, KeyInit as _, Payload};
        use aes_gcm::aes::{Aes128, Aes256};
        use aes_gcm::{AesGcm, Nonce};
        let payload = Payload {
            msg: plaintext,
            aad: header.as_bytes(),
        };
        let out = match (content.len(), iv.len()) {
            (16, 12) => AesGcm::<Aes128, U12>::new_from_slice(content)
                .expect("16 bytes")
                .encrypt(&Nonce::<U12>::try_from(iv).expect("12 bytes"), payload),
            (32, 16) => AesGcm::<Aes256, U16>::new_from_slice(content)
                .expect("32 bytes")
                .encrypt(&Nonce::<U16>::try_from(iv).expect("16 bytes"), payload),
            _ => AesGcm::<Aes256, U12>::new_from_slice(content)
                .expect("32 bytes")
                .encrypt(&Nonce::<U12>::try_from(iv).expect("12 bytes"), payload),
        };
        out.expect("encrypts")
    }

    /// A compact JWE to the key `key`. `{epk}` in the header stands for a new ephemeral key.
    pub(crate) fn jwe(key: &str, header: &str, plaintext: &[u8], options: Jwe) -> String {
        use aes_gcm::aead::KeyInit as _;
        let mut rng = getrandom::rand_core::UnwrapErr(getrandom::SysRng);
        let ephemeral = p256_key();
        let public = ephemeral.public_key();
        let point = p256::elliptic_curve::sec1::ToSec1Point::to_sec1_point(&public, false);
        let point = point.as_bytes();
        let mut epk = json!({"kty": "EC", "crv": "P-256",
            "x": encode(&point[1..33]), "y": encode(&point[33..])});
        if let Some(Value::Object(members)) = options.epk {
            epk.as_object_mut().expect("an object").extend(members);
        }
        let header = encode(header.replace("{epk}", &epk.to_string()).as_bytes());
        let mut content = random::<32>()[..options.cek.unwrap_or(32)].to_vec();
        let mut wrapped = Vec::new();
        if key.contains("ec") {
            let shared = p256::ecdh::diffie_hellman(
                ephemeral.to_nonzero_scalar(),
                p256_secret(key).public_key().as_affine(),
            );
            let algorithm = if options.direct {
                "A256GCM"
            } else {
                "ECDH-ES+A256KW"
            };
            let agreed = kdf(
                shared.raw_secret_bytes(),
                algorithm,
                options.apu,
                options.apv,
            );
            if options.direct {
                content = agreed.to_vec();
            } else {
                wrapped = vec![0; content.len() + 8];
                aes_kw::KwAes256::new_from_slice(&agreed)
                    .expect("32 bytes")
                    .wrap_key(&content, &mut wrapped)
                    .expect("wraps");
            }
        } else {
            let recipient = rsa::PrivateKey::from_pkcs8_pem(&pem(key))
                .expect("an RSA key")
                .to_public_key();
            wrapped = if options.pkcs1 {
                recipient.encrypt(&mut rng, rsa::Pkcs1v15Encrypt, &content)
            } else {
                recipient.encrypt(&mut rng, rsa::Oaep::<sha2::Sha256>::new(), &content)
            }
            .expect("encrypts");
        }
        let iv = random::<32>()[..options.iv.unwrap_or(12)].to_vec();
        let sealed = sealed(&content, &iv, &header, plaintext);
        let (text, tag) = sealed.split_at(sealed.len() - 16);
        format!(
            "{header}.{}.{}.{}.{}",
            encode(&wrapped),
            encode(&iv),
            encode(text),
            encode(tag)
        )
    }
}
