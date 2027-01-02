use super::dpop::{ZitadelDPoPChecker, ZitadelDPoPSender};
use super::replay::ZitadelReplayGuard;
use crate::credential::ZitadelAccessToken;
use crate::failure::Invalid as _;
use crate::failure::{Result, ZitadelAuthError};
use crate::jose::{
    ZitadelAlgorithm, ZitadelClaims, ZitadelPublicKey, ZitadelSigner, ZitadelStandardAlgorithms,
};
use crate::port::{
    ZitadelClock, ZitadelMemoryCache, ZitadelRandom, ZitadelSystemClock, ZitadelSystemRandom,
};
use async_trait::async_trait;
use bytes::Bytes;
use http::{HeaderMap, HeaderValue};
use std::fmt::Write as _;
use std::sync::Arc;
use std::time::Duration;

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

    /// The sender itself when it makes DPoP proofs.
    #[doc(hidden)]
    fn dpop(&self) -> Option<&ZitadelDPoPSender> {
        None
    }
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

    /// True when [`check`](Self::check) proves that the sender holds the key that the token is
    /// bound to (`cnf`). A token that is bound to a key passes only such a check.
    fn binds_key(&self, _claims: &ZitadelClaims) -> bool {
        false
    }

    /// The checker itself when it checks the proofs of the `DPoP` scheme.
    #[doc(hidden)]
    fn dpop(&self) -> Option<&ZitadelDPoPChecker> {
        None
    }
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

    fn dpop(&self) -> Option<&ZitadelDPoPSender> {
        (**self).dpop()
    }
}

/// The value of `content-digest` for a body (RFC 9530).
fn content_digest(body: &[u8]) -> String {
    format!(
        "sha-256=:{}:",
        crate::jose::encode_standard(&crate::jose::sha256(body))
    )
}

/// The names and the size of the signed data are limited, because an attacker writes the list
/// and the data is built before the signature is checked.
const MAX_COMPONENTS: usize = 32;
const MAX_BASE: usize = 64 * 1024;

/// The host without the default port of the scheme.
pub(super) fn without_default_port<'a>(scheme: Option<&str>, host: &'a str) -> &'a str {
    let port = match scheme {
        Some("https") => ":443",
        Some("http") => ":80",
        _ => return host,
    };
    host.strip_suffix(port).unwrap_or(host)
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
            let value =
                HeaderValue::from_str(&format!("Bearer {}", token.reveal())).invalid("header")?;
            request
                .headers_mut()
                .insert(http::header::AUTHORIZATION, value);
            covered.push("authorization");
        }
        // An empty body is signed too, so that nobody can take a signed body away.
        if !request.body().is_empty() || has_body(request.method()) {
            let digest =
                HeaderValue::from_str(&content_digest(request.body())).invalid("header")?;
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
        // Without a nonce, two equal requests of one second are one signature, and the second
        // one looks like a replay.
        let nonce = if let Some(nonce) = nonce.filter(|n| !n.is_empty()) {
            nonce.to_owned()
        } else {
            let mut random = [0; 16];
            ZitadelSystemRandom.fill(&mut random)?;
            crate::jose::encode(&random)
        };
        let _ = write!(parameters, ";nonce=\"{nonce}\"");
        if let Some(tag) = &self.tag {
            let _ = write!(parameters, ";tag=\"{tag}\"");
        }
        let (mut parts, body) = request.into_parts();
        // A checker knows the public address without a default port.
        let named = parts
            .headers
            .get(http::header::HOST)
            .and_then(|h| h.to_str().ok())
            .or_else(|| parts.uri.authority().map(http::uri::Authority::as_str));
        if let Some(host) = named {
            let host = without_default_port(parts.uri.scheme_str(), host);
            let value = HeaderValue::from_str(host).invalid("header")?;
            parts.headers.insert(http::header::HOST, value);
        }
        let base = signature_base(&parts, &covered, &parameters)?;
        let signature = crate::jose::encode_standard(&self.signer.sign(base.as_bytes()).await?);
        let mut request = http::Request::from_parts(parts, body);
        let headers = request.headers_mut();
        headers.insert(
            "signature-input",
            HeaderValue::from_str(&format!("sig1={parameters}")).invalid("header")?,
        );
        headers.insert(
            "signature",
            HeaderValue::from_str(&format!("sig1=:{signature}:")).invalid("header")?,
        );
        Ok(request)
    }
}

/// The methods whose body is signed also when it is empty.
fn has_body(method: &http::Method) -> bool {
    matches!(
        *method,
        http::Method::POST | http::Method::PUT | http::Method::PATCH
    )
}

/// The parts of a form are read by others than the check of the signature.
fn multipart(headers: &HeaderMap) -> bool {
    headers
        .get(http::header::CONTENT_TYPE)
        .and_then(|v| v.to_str().ok())
        .is_some_and(|v| v.trim().to_ascii_lowercase().starts_with("multipart/"))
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
                let size: usize = values.iter().map(|v| v.len() + 2).sum();
                if values.is_empty() || size > MAX_BASE {
                    return Err(ZitadelAuthError::ProofInvalid);
                }
                values.join(", ")
            }
            _ => return Err(ZitadelAuthError::ProofInvalid),
        };
        if base.len() + value.len() > MAX_BASE {
            return Err(ZitadelAuthError::ProofInvalid);
        }
        let _ = writeln!(base, "\"{component}\": {value}");
    }
    if base.len() + parameters.len() > MAX_BASE {
        return Err(ZitadelAuthError::ProofInvalid);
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
    replay: ZitadelReplayGuard,
    max_age: Duration,
}

impl ZitadelHttpSignatureChecker {
    /// Accepts signatures of these keys that are at most one minute old, each one once. The used
    /// signatures are in the memory of this process.
    pub fn new(
        keys: impl IntoIterator<Item = ZitadelPublicKey>,
        clock: Arc<dyn ZitadelClock>,
    ) -> Self {
        Self {
            keys: keys.into_iter().collect(),
            replay: ZitadelReplayGuard::new(Arc::new(ZitadelMemoryCache::new(clock.clone()))),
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

    /// Another place for the used signatures, to share them between servers.
    #[must_use]
    pub fn replay_guard(mut self, replay: ZitadelReplayGuard) -> Self {
        self.replay = replay;
        self
    }
}

/// The thumbprint that `cnf` names. Other members are not read.
fn bound_key(claims: &ZitadelClaims) -> Option<&str> {
    let cnf = claims.get("cnf")?.as_object()?;
    cnf.get("jkt")?.as_str()
}

#[async_trait]
impl ZitadelProofChecker for ZitadelHttpSignatureChecker {
    fn binds_key(&self, claims: &ZitadelClaims) -> bool {
        bound_key(claims).is_some()
    }

    async fn check(
        &self,
        request: &http::request::Parts,
        body: &Bytes,
        claims: &ZitadelClaims,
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
            .and_then(crate::jose::decode_standard)
            .ok_or_else(invalid)?;
        let (list, rest) = parameters
            .strip_prefix('(')
            .and_then(|v| v.split_once(')'))
            .ok_or_else(invalid)?;
        let covered: Vec<&str> = list
            .split_whitespace()
            .take(MAX_COMPONENTS + 1)
            .map(|c| c.trim_matches('"'))
            .collect();
        // A header is named without regard to case, so each name is taken once.
        let mut seen = std::collections::HashSet::new();
        if covered.len() > MAX_COMPONENTS
            || !covered.iter().all(|c| seen.insert(c.to_ascii_lowercase()))
        {
            return Err(invalid());
        }
        let parameter = |name: &str| {
            rest.split(';')
                .filter_map(|p| p.split_once('='))
                .find(|(n, _)| *n == name)
                .map(|(_, v)| v.trim_matches('"'))
        };
        if multipart(&request.headers) {
            return Err(invalid());
        }
        let has_token = request.headers.contains_key(http::header::AUTHORIZATION);
        let digested = !body.is_empty()
            || has_body(&request.method)
            || covered.contains(&"content-digest")
            || request.headers.contains_key("content-digest");
        let required = ["@method", "@authority", "@path", "@query"]
            .into_iter()
            .chain(has_token.then_some("authorization"))
            .chain(digested.then_some("content-digest"));
        if !required.into_iter().all(|r| covered.contains(&r)) {
            return Err(invalid());
        }
        if digested && header("content-digest")? != content_digest(body) {
            return Err(invalid());
        }
        let now = crate::port::unix_seconds(self.clock.now());
        let created: u64 = parameter("created")
            .and_then(|v| v.parse().ok())
            .ok_or_else(invalid)?;
        if now.abs_diff(created) > self.max_age.as_secs() {
            return Err(invalid());
        }
        // The signer can end its signature earlier (RFC 9421 section 2.3).
        if let Some(expires) = parameter("expires")
            && !expires.parse::<u64>().is_ok_and(|expires| now <= expires)
        {
            return Err(invalid());
        }
        let base = signature_base(request, &covered, parameters)?;
        let key_id = parameter("keyid").unwrap_or_default();
        // A bound token is signed with its own key, not with any accepted key.
        let bound = claims.get("cnf").is_some().then(|| bound_key(claims));
        if bound == Some(None) {
            return Err(invalid());
        }
        let signed = self
            .keys
            .iter()
            .filter(|k| key_id.is_empty() || k.key_id().is_some_and(|id| id.as_str() == key_id))
            .filter(|k| {
                bound
                    .flatten()
                    .is_none_or(|jkt| k.thumbprint().as_str() == jkt)
            })
            .any(|key| {
                self.algorithms
                    .iter()
                    .find(|a| a.name() == key.algorithm())
                    .is_some_and(|a| a.verify(key, base.as_bytes(), &signature).is_ok())
            });
        if !signed {
            return Err(invalid());
        }
        // The signed data, not the signature: an ECDSA signature has a second valid form.
        self.replay
            // The window includes both ends in whole seconds, so the entry lives a second longer.
            .first_use(
                "signature",
                &base,
                self.max_age * 2 + Duration::from_secs(1),
            )
            .await?;
        Ok(HeaderMap::new())
    }
}

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "signature_test.rs"]
mod tests;
