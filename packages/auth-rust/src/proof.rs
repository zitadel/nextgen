//! Proofs that bind a token or a request to its sender, such as an HTTP signature.

use std::fmt::Write as _;
use std::sync::Arc;
use std::time::Duration;

use async_trait::async_trait;
use base64::Engine;
use base64::engine::general_purpose::STANDARD;
use bytes::Bytes;
use http::{HeaderMap, HeaderValue};

use crate::credential::ZitadelAccessToken;
use crate::failure::{Result, ZitadelAuthError};
use crate::jose::{
    ZitadelAlgorithm, ZitadelClaims, ZitadelPublicKey, ZitadelSigner, ZitadelStandardAlgorithms,
};
use crate::port::{ZitadelCache, ZitadelClock, ZitadelSystemClock};

/// Adds a proof to an outgoing request.
#[async_trait]
pub trait ZitadelProofSender: Send + Sync {
    /// Returns the request with the proof.
    async fn prove(
        &self,
        request: http::Request<Bytes>,
        token: Option<&ZitadelAccessToken>,
        nonce: Option<&str>,
    ) -> Result<http::Request<Bytes>>;
}

/// Checks the proof of an incoming request.
#[async_trait]
pub trait ZitadelProofChecker: Send + Sync {
    /// Returns headers for the answer.
    async fn check(
        &self,
        request: &http::request::Parts,
        body: &Bytes,
        claims: &ZitadelClaims,
    ) -> Result<HeaderMap>;
}

#[async_trait]
impl<T: ZitadelProofSender + ?Sized> ZitadelProofSender for Arc<T> {
    async fn prove(
        &self,
        request: http::Request<Bytes>,
        token: Option<&ZitadelAccessToken>,
        nonce: Option<&str>,
    ) -> Result<http::Request<Bytes>> {
        (**self).prove(request, token, nonce).await
    }
}

/// Accepts each proof or message once. A shared cache makes this hold across servers.
#[derive(Clone)]
pub struct ZitadelReplayGuard {
    cache: Arc<dyn ZitadelCache>,
}

impl ZitadelReplayGuard {
    /// Remembers in this cache.
    pub fn new(cache: Arc<dyn ZitadelCache>) -> Self {
        Self { cache }
    }

    /// Fails with `proof_repeated` when the ID was already used within `life`.
    pub async fn first_use(&self, kind: &str, value: &str, life: Duration) -> Result<()> {
        let key = format!(
            "zitadel:replay:{kind}:{}",
            crate::jose::encode(&crate::jose::sha256(value.as_bytes()))
        );
        if self
            .cache
            .add_if_absent(&key, life.max(Duration::from_secs(1)))
            .await?
        {
            Ok(())
        } else {
            Err(ZitadelAuthError::ProofRepeated)
        }
    }
}

/// The value of `content-digest` for a body (RFC 9530).
fn content_digest(body: &[u8]) -> String {
    format!("sha-256=:{}:", STANDARD.encode(crate::jose::sha256(body)))
}

/// Signs complete outgoing requests (RFC 9421).
#[derive(Clone)]
pub struct ZitadelHttpSignatureSender {
    signer: Arc<dyn ZitadelSigner>,
    clock: Arc<dyn ZitadelClock>,
    tag: Option<String>,
}

impl ZitadelHttpSignatureSender {
    /// Signs with this key.
    pub fn new(signer: impl ZitadelSigner + 'static) -> Self {
        Self {
            signer: Arc::new(signer),
            clock: Arc::new(ZitadelSystemClock),
            tag: None,
        }
    }

    /// Another time source.
    #[must_use]
    pub fn clock(mut self, clock: Arc<dyn ZitadelClock>) -> Self {
        self.clock = clock;
        self
    }

    /// Names the use of the signature.
    #[must_use]
    pub fn tag(mut self, tag: impl Into<String>) -> Self {
        self.tag = Some(tag.into());
        self
    }
}

#[async_trait]
impl ZitadelProofSender for ZitadelHttpSignatureSender {
    async fn prove(
        &self,
        mut request: http::Request<Bytes>,
        token: Option<&ZitadelAccessToken>,
        nonce: Option<&str>,
    ) -> Result<http::Request<Bytes>> {
        let key = self.signer.public_key();
        let algorithm = http_algorithm(key.algorithm())
            .ok_or_else(|| ZitadelAuthError::config_invalid("signer"))?;
        let mut covered = vec!["@method", "@authority", "@path", "@query"];
        if let Some(token) = token {
            let value = HeaderValue::from_str(&format!("Bearer {}", token.reveal()))?;
            request
                .headers_mut()
                .insert(http::header::AUTHORIZATION, value);
            covered.push("authorization");
        }
        if !request.body().is_empty() {
            let digest = HeaderValue::from_str(&content_digest(request.body()))?;
            request.headers_mut().insert("content-digest", digest);
            covered.push("content-digest");
        }
        let list = covered
            .iter()
            .map(|c| format!("\"{c}\""))
            .collect::<Vec<_>>()
            .join(" ");
        let mut parameters = format!(
            "({list});created={};keyid=\"{}\";alg=\"{algorithm}\"",
            crate::port::unix_seconds(self.clock.now()),
            key.key_id().map_or_else(String::new, ToString::to_string),
        );
        if let Some(nonce) = nonce.filter(|n| !n.is_empty()) {
            let _ = write!(parameters, ";nonce=\"{nonce}\"");
        }
        if let Some(tag) = &self.tag {
            let _ = write!(parameters, ";tag=\"{tag}\"");
        }
        let (parts, body) = request.into_parts();
        let base = signature_base(&parts, &covered, &parameters)?;
        let signature = STANDARD.encode(self.signer.sign(base.as_bytes()).await?);
        let mut request = http::Request::from_parts(parts, body);
        let headers = request.headers_mut();
        headers.insert(
            "signature-input",
            HeaderValue::from_str(&format!("sig1={parameters}"))?,
        );
        headers.insert(
            "signature",
            HeaderValue::from_str(&format!("sig1=:{signature}:"))?,
        );
        Ok(request)
    }
}

/// The name of an algorithm in RFC 9421.
fn http_algorithm(name: &str) -> Option<&'static str> {
    match name {
        "RS256" => Some("rsa-v1_5-sha256"),
        "ES256" => Some("ecdsa-p256-sha256"),
        "ES384" => Some("ecdsa-p384-sha384"),
        "EdDSA" => Some("ed25519"),
        _ => None,
    }
}

/// The signature base of RFC 9421 section 2.5.
fn signature_base(
    parts: &http::request::Parts,
    covered: &[&str],
    parameters: &str,
) -> Result<String> {
    let mut base = String::new();
    for &component in covered {
        let value = match component {
            "@method" => parts.method.as_str().to_owned(),
            "@authority" => parts
                .headers
                .get(http::header::HOST)
                .and_then(|h| h.to_str().ok())
                .or_else(|| parts.uri.authority().map(http::uri::Authority::as_str))
                .unwrap_or_default()
                .to_ascii_lowercase(),
            "@path" => match parts.uri.path() {
                "" => "/".to_owned(),
                path => path.to_owned(),
            },
            "@query" => format!("?{}", parts.uri.query().unwrap_or_default()),
            name if !name.starts_with('@') => {
                let values: Vec<_> = parts
                    .headers
                    .get_all(name)
                    .iter()
                    .map(|v| v.to_str().map(str::trim))
                    .collect::<std::result::Result<_, _>>()
                    .map_err(|_| ZitadelAuthError::ProofInvalid)?;
                if values.is_empty() {
                    return Err(ZitadelAuthError::ProofInvalid);
                }
                values.join(", ")
            }
            _ => return Err(ZitadelAuthError::ProofInvalid),
        };
        let _ = writeln!(base, "\"{component}\": {value}");
    }
    let _ = write!(base, "\"@signature-params\": {parameters}");
    Ok(base)
}

/// Checks signed requests (RFC 9421) with the keys that it was built with.
#[derive(Clone)]
pub struct ZitadelHttpSignatureChecker {
    keys: Vec<ZitadelPublicKey>,
    clock: Arc<dyn ZitadelClock>,
    algorithms: Vec<Arc<dyn ZitadelAlgorithm>>,
    replay: Option<ZitadelReplayGuard>,
    max_age: Duration,
}

impl ZitadelHttpSignatureChecker {
    /// Accepts signatures of these keys that are at most one minute old.
    pub fn new(
        keys: impl IntoIterator<Item = ZitadelPublicKey>,
        clock: Arc<dyn ZitadelClock>,
    ) -> Self {
        Self {
            keys: keys.into_iter().collect(),
            replay: None,
            clock,
            algorithms: ZitadelStandardAlgorithms::all(),
            max_age: Duration::from_mins(1),
        }
    }

    /// The oldest accepted signature.
    #[must_use]
    pub fn max_age(mut self, max_age: Duration) -> Self {
        self.max_age = max_age;
        self
    }

    /// Shares the used signatures between servers.
    #[must_use]
    pub fn replay_guard(mut self, replay: ZitadelReplayGuard) -> Self {
        self.replay = Some(replay);
        self
    }
}

#[async_trait]
impl ZitadelProofChecker for ZitadelHttpSignatureChecker {
    async fn check(
        &self,
        request: &http::request::Parts,
        body: &Bytes,
        _claims: &ZitadelClaims,
    ) -> Result<HeaderMap> {
        let invalid = || ZitadelAuthError::ProofInvalid;
        let header = |name: &str| {
            request
                .headers
                .get(name)
                .and_then(|v| v.to_str().ok())
                .ok_or_else(invalid)
        };
        let (label, parameters) = header("signature-input")?
            .split_once('=')
            .ok_or_else(invalid)?;
        let signature = header("signature")?
            .strip_prefix(label)
            .and_then(|v| v.strip_prefix("=:"))
            .and_then(|v| v.strip_suffix(':'))
            .and_then(|v| STANDARD.decode(v).ok())
            .ok_or_else(invalid)?;
        let (list, rest) = parameters
            .strip_prefix('(')
            .and_then(|v| v.split_once(')'))
            .ok_or_else(invalid)?;
        let covered: Vec<&str> = list
            .split_whitespace()
            .map(|c| c.trim_matches('"'))
            .collect();
        let parameter = |name: &str| {
            rest.split(';')
                .filter_map(|p| p.split_once('='))
                .find(|(n, _)| *n == name)
                .map(|(_, v)| v.trim_matches('"'))
        };
        let has_token = request.headers.contains_key(http::header::AUTHORIZATION);
        let required = ["@method", "@authority", "@path", "@query"]
            .into_iter()
            .chain(has_token.then_some("authorization"))
            .chain((!body.is_empty()).then_some("content-digest"));
        if !required.into_iter().all(|r| covered.contains(&r)) {
            return Err(invalid());
        }
        if !body.is_empty() && header("content-digest")? != content_digest(body) {
            return Err(invalid());
        }
        let now = crate::port::unix_seconds(self.clock.now());
        let created: u64 = parameter("created")
            .and_then(|v| v.parse().ok())
            .ok_or_else(invalid)?;
        if now.abs_diff(created) > self.max_age.as_secs() {
            return Err(invalid());
        }
        let base = signature_base(request, &covered, parameters)?;
        let key_id = parameter("keyid").unwrap_or_default();
        let signed = self
            .keys
            .iter()
            .filter(|k| key_id.is_empty() || k.key_id().is_some_and(|id| id.as_str() == key_id))
            .any(|key| {
                self.algorithms
                    .iter()
                    .find(|a| a.name() == key.algorithm())
                    .is_some_and(|a| a.verify(key, base.as_bytes(), &signature).is_ok())
            });
        if !signed {
            return Err(invalid());
        }
        if let Some(replay) = &self.replay {
            replay
                // The signed data, not the signature: an ECDSA signature has a second valid form.
                .first_use("signature", &base, self.max_age * 2)
                .await?;
        }
        Ok(HeaderMap::new())
    }
}

#[cfg(test)]
#[cfg(feature = "tokio")]
mod tests {
    use super::*;
    use crate::testkit::{ZitadelFixedClock, ZitadelScriptedTransport, ec_signer, services};

    #[tokio::test]
    async fn an_id_is_accepted_once() {
        let guard = ZitadelReplayGuard::new(Arc::new(crate::port::ZitadelMemoryCache::default()));
        let life = Duration::from_secs(60);
        assert!(guard.first_use("test", "a", life).await.is_ok());
        assert!(matches!(
            guard.first_use("test", "a", life).await,
            Err(ZitadelAuthError::ProofRepeated)
        ));
    }

    #[tokio::test]
    async fn a_signed_request_passes_once_and_a_changed_body_does_not() {
        let clock = ZitadelFixedClock::at(1000);
        let services = services(ZitadelScriptedTransport::default(), clock.clone());
        let signer = ec_signer();
        let key = signer.public_key().clone();
        let sender = ZitadelHttpSignatureSender::new(signer)
            .clock(services.clock.clone())
            .tag("t");
        let request = http::Request::post("https://api.test/orders?x=1")
            .body(Bytes::from_static(b"{}"))
            .unwrap();
        let request = sender.prove(request, None, None).await.unwrap();
        let (parts, body) = request.into_parts();
        let checker = ZitadelHttpSignatureChecker::new([key], services.clock.clone()).replay_guard(
            ZitadelReplayGuard::new(Arc::new(crate::port::ZitadelMemoryCache::default())),
        );
        let claims = ZitadelClaims::default();

        let other = Bytes::from_static(b"[]");
        assert!(checker.check(&parts, &other, &claims).await.is_err());
        assert!(checker.check(&parts, &body, &claims).await.is_ok());
        assert!(matches!(
            checker.check(&parts, &body, &claims).await,
            Err(ZitadelAuthError::ProofRepeated)
        ));
        clock.advance(Duration::from_secs(301));
        assert!(checker.check(&parts, &body, &claims).await.is_err());
    }

    #[tokio::test]
    async fn a_second_form_of_the_signature_is_the_same_request() {
        use base64::Engine as _;
        use base64::engine::general_purpose::STANDARD;

        let clock = Arc::new(ZitadelFixedClock::at(1000));
        let signer = ec_signer();
        let key = signer.public_key().clone();
        let sender = ZitadelHttpSignatureSender::new(signer).clock(clock.clone());
        let checker = ZitadelHttpSignatureChecker::new([key], clock).replay_guard(
            ZitadelReplayGuard::new(Arc::new(crate::port::ZitadelMemoryCache::default())),
        );
        let request = http::Request::get("https://api.test/orders")
            .body(Bytes::new())
            .unwrap();
        let (mut parts, body) = sender
            .prove(request, None, None)
            .await
            .unwrap()
            .into_parts();
        let claims = ZitadelClaims::default();
        checker.check(&parts, &body, &claims).await.unwrap();

        // For ECDSA, `(r, n - s)` signs the same data as `(r, s)`.
        let header = parts.headers["signature"].to_str().unwrap().to_owned();
        let (name, value) = header.split_once('=').unwrap();
        let raw = STANDARD.decode(value.trim_matches(':')).unwrap();
        let (r, s) = p256::ecdsa::Signature::from_slice(&raw)
            .unwrap()
            .split_scalars();
        let other = p256::ecdsa::Signature::from_scalars(r, -s).unwrap();
        let header = format!("{name}=:{}:", STANDARD.encode(other.to_bytes()));
        parts.headers.insert("signature", header.parse().unwrap());

        let again = checker.check(&parts, &body, &claims).await;

        assert!(matches!(again, Err(ZitadelAuthError::ProofRepeated)));
    }

    #[tokio::test]
    async fn the_shared_signatures_hold() {
        let vectors = crate::vectors::load("http_signature.json");
        let clock = Arc::new(ZitadelFixedClock::at(vectors["now"].as_u64().unwrap()));
        let keys: Vec<_> = vectors["jwks"]["keys"]
            .as_array()
            .unwrap()
            .iter()
            .map(|k| ZitadelPublicKey::from_jwk(k).unwrap())
            .collect();
        for case in vectors["cases"].as_array().unwrap() {
            let checker = ZitadelHttpSignatureChecker::new(keys.clone(), clock.clone()).max_age(
                Duration::from_secs(vectors["maxAgeSeconds"].as_u64().unwrap()),
            );
            let mut request = http::Request::builder()
                .method(case["method"].as_str().unwrap())
                .uri(case["url"].as_str().unwrap());
            for (name, value) in case["headers"].as_object().unwrap() {
                request = request.header(name, value.as_str().unwrap());
            }
            let (parts, ()) = request.body(()).unwrap().into_parts();
            let body = Bytes::from(case["body"].as_str().unwrap_or_default().to_owned());
            let outcome = checker
                .check(&parts, &body, &ZitadelClaims::default())
                .await;
            assert_eq!(
                Some(outcome.is_ok()),
                case["valid"].as_bool(),
                "{}",
                case["name"]
            );
        }
    }
}
