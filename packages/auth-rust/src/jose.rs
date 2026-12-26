//! Signed tokens in the JWS compact form: keys, algorithms, claims, signers and key sets.

use std::sync::Arc;
use std::time::Duration;

use aes_kw::KeyInit as _;
use async_trait::async_trait;
use base64::Engine;
use base64::engine::general_purpose::URL_SAFE_NO_PAD;
use bytes::Bytes;
use p256::pkcs8::DecodePrivateKey;
use rsa::pkcs1::DecodeRsaPrivateKey;
use rsa::traits::PublicKeyParts;
use serde_json::{Map, Value, json};
use sha2::{Digest, Sha256};
use signature::{SignatureEncoding, Signer, Verifier};
use url::Url;

use crate::failure::{Result, ZitadelAuthError};
use crate::identifier::ZitadelKeyId;
use crate::port::ZitadelServices;
use crate::telemetry::{self, Operation};

/// Base64url without padding.
pub(crate) fn encode(bytes: &[u8]) -> String {
    URL_SAFE_NO_PAD.encode(bytes)
}

pub(crate) fn decode(text: &str) -> Result<Vec<u8>> {
    URL_SAFE_NO_PAD
        .decode(text)
        .map_err(|_| ZitadelAuthError::token_invalid("encoding"))
}

pub(crate) fn sha256(data: &[u8]) -> [u8; 32] {
    Sha256::digest(data).into()
}

#[derive(Debug, Clone, PartialEq)]
enum Material {
    Rsa(rsa::PublicKey),
    P256(p256::ecdsa::VerifyingKey),
    P384(p384::ecdsa::VerifyingKey),
    Ed25519(ed25519_dalek::VerifyingKey),
}

/// A public key that checks signatures.
#[derive(Debug, Clone, PartialEq)]
pub struct ZitadelPublicKey {
    material: Material,
    key_id: Option<ZitadelKeyId>,
    algorithm: Option<String>,
}

fn member<'a>(jwk: &'a Value, name: &str) -> Result<&'a str> {
    jwk.get(name)
        .and_then(Value::as_str)
        .ok_or_else(|| ZitadelAuthError::config_invalid("key"))
}

fn bad_key() -> ZitadelAuthError {
    ZitadelAuthError::config_invalid("key")
}

impl ZitadelPublicKey {
    fn new(material: Material) -> Self {
        Self {
            material,
            key_id: None,
            algorithm: None,
        }
    }

    /// Reads a JWK (RFC 7517) of the type RSA, EC P-256, EC P-384 or Ed25519.
    pub fn from_jwk(jwk: &Value) -> Result<Self> {
        let bytes = |name: &str| decode(member(jwk, name)?).map_err(|_| bad_key());
        let material = match member(jwk, "kty")? {
            "RSA" => {
                let n = rsa::BoxedUint::from_be_slice_vartime(&bytes("n")?);
                let e = rsa::BoxedUint::from_be_slice_vartime(&bytes("e")?);
                let key = rsa::PublicKey::new(n, e).map_err(|_| bad_key())?;
                if key.size() < 256 {
                    return Err(bad_key());
                }
                Material::Rsa(key)
            }
            "EC" => {
                let mut point = vec![4];
                point.extend(bytes("x")?);
                point.extend(bytes("y")?);
                match member(jwk, "crv")? {
                    "P-256" => Material::P256(
                        p256::ecdsa::VerifyingKey::from_sec1_bytes(&point)
                            .map_err(|_| bad_key())?,
                    ),
                    "P-384" => Material::P384(
                        p384::ecdsa::VerifyingKey::from_sec1_bytes(&point)
                            .map_err(|_| bad_key())?,
                    ),
                    _ => return Err(bad_key()),
                }
            }
            "OKP" if member(jwk, "crv")? == "Ed25519" => {
                let x: [u8; 32] = bytes("x")?.try_into().map_err(|_| bad_key())?;
                Material::Ed25519(
                    ed25519_dalek::VerifyingKey::from_bytes(&x).map_err(|_| bad_key())?,
                )
            }
            _ => return Err(bad_key()),
        };
        let mut key = Self::new(material);
        key.key_id = jwk
            .get("kid")
            .and_then(Value::as_str)
            .and_then(|kid| kid.parse().ok());
        key.algorithm = jwk.get("alg").and_then(Value::as_str).map(str::to_owned);
        Ok(key)
    }

    /// Sets the key ID.
    #[must_use]
    pub fn with_key_id(mut self, key_id: ZitadelKeyId) -> Self {
        self.key_id = Some(key_id);
        self
    }

    /// The key ID.
    pub fn key_id(&self) -> Option<&ZitadelKeyId> {
        self.key_id.as_ref()
    }

    /// The algorithm with which this key signs.
    pub fn algorithm(&self) -> &str {
        self.algorithm.as_deref().unwrap_or(match self.material {
            Material::Rsa(_) => "RS256",
            Material::P256(_) => "ES256",
            Material::P384(_) => "ES384",
            Material::Ed25519(_) => "EdDSA",
        })
    }

    /// True when a signature of `algorithm` can be checked with this key.
    fn allows(&self, algorithm: &str) -> bool {
        if self.algorithm.as_deref().is_some_and(|a| a != algorithm) {
            return false;
        }
        matches!(
            (&self.material, algorithm),
            (Material::Rsa(_), "RS256" | "PS256")
                | (Material::P256(_), "ES256")
                | (Material::P384(_), "ES384")
                | (Material::Ed25519(_), "EdDSA")
        )
    }

    /// The required members of the JWK, in the order of RFC 7638.
    fn required_members(&self) -> Value {
        fn ec(crv: &str, point: &[u8]) -> Value {
            let half = (point.len() - 1) / 2;
            json!({"crv": crv, "kty": "EC", "x": encode(&point[1..=half]), "y": encode(&point[1 + half..])})
        }
        match &self.material {
            Material::Rsa(key) => json!({
                "e": encode(&key.e_bytes()),
                "kty": "RSA",
                "n": encode(&key.n_bytes()),
            }),
            Material::P256(key) => ec("P-256", key.to_sec1_point(false).as_bytes()),
            Material::P384(key) => ec("P-384", key.to_sec1_point(false).as_bytes()),
            Material::Ed25519(key) => {
                json!({"crv": "Ed25519", "kty": "OKP", "x": encode(key.as_bytes())})
            }
        }
    }

    /// The public JWK with `kid`, `alg` and `use`.
    pub fn to_jwk(&self) -> Value {
        let mut jwk = self.required_members();
        jwk["alg"] = json!(self.algorithm());
        jwk["use"] = json!("sig");
        if let Some(kid) = &self.key_id {
            jwk["kid"] = json!(kid.as_str());
        }
        jwk
    }

    /// The SHA-256 thumbprint of RFC 7638.
    pub fn thumbprint(&self) -> ZitadelThumbprint {
        ZitadelThumbprint({
            // serde_json keeps object members in sorted order, as the standard needs.
            encode(&sha256(self.required_members().to_string().as_bytes()))
        })
    }
}

/// One signature algorithm.
pub trait ZitadelAlgorithm: Send + Sync {
    /// The JWS `alg` name.
    fn name(&self) -> &'static str;
    /// Fails with `token_invalid` when the signature is wrong.
    fn verify(&self, key: &ZitadelPublicKey, data: &[u8], signature: &[u8]) -> Result<()>;
}

/// RS256, PS256, ES256, ES384 and EdDSA.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct ZitadelStandardAlgorithms(&'static str);

impl ZitadelStandardAlgorithms {
    /// The default list.
    pub fn all() -> Vec<Arc<dyn ZitadelAlgorithm>> {
        ["RS256", "PS256", "ES256", "ES384", "EdDSA"]
            .into_iter()
            .map(|name| Arc::new(Self(name)) as Arc<dyn ZitadelAlgorithm>)
            .collect()
    }
}

impl ZitadelAlgorithm for ZitadelStandardAlgorithms {
    fn name(&self) -> &'static str {
        self.0
    }

    fn verify(&self, key: &ZitadelPublicKey, data: &[u8], signature: &[u8]) -> Result<()> {
        let bad = |_| ZitadelAuthError::token_invalid("signature");
        if !key.allows(self.0) {
            return Err(ZitadelAuthError::token_invalid("key type"));
        }
        match &key.material {
            Material::Rsa(rsa_key) if self.0 == "RS256" => {
                let verifier = rsa::pkcs1v15::VerifyingKey::<Sha256>::new(rsa_key.clone());
                let signature = rsa::pkcs1v15::Signature::try_from(signature).map_err(bad)?;
                verifier.verify(data, &signature).map_err(bad)
            }
            Material::Rsa(rsa_key) => {
                let verifier = rsa::pss::VerifyingKey::<Sha256>::new(rsa_key.clone());
                let signature = rsa::pss::Signature::try_from(signature).map_err(bad)?;
                verifier.verify(data, &signature).map_err(bad)
            }
            Material::P256(ec) => {
                let signature = p256::ecdsa::Signature::from_slice(signature).map_err(bad)?;
                ec.verify(data, &signature).map_err(bad)
            }
            Material::P384(ec) => {
                let signature = p384::ecdsa::Signature::from_slice(signature).map_err(bad)?;
                ec.verify(data, &signature).map_err(bad)
            }
            Material::Ed25519(ed) => {
                let signature = ed25519_dalek::Signature::from_slice(signature).map_err(bad)?;
                ed.verify_strict(data, &signature).map_err(bad)
            }
        }
    }
}

/// Signs data with a private key, which can live in a key service.
#[async_trait]
pub trait ZitadelSigner: Send + Sync {
    /// The raw JWS signature of `data`.
    async fn sign(&self, data: &[u8]) -> Result<Vec<u8>>;
    /// The public key, which names the algorithm and the key ID.
    fn public_key(&self) -> &ZitadelPublicKey;
}

enum Private {
    Rsa(Box<rsa::pkcs1v15::SigningKey<Sha256>>),
    P256(p256::ecdsa::SigningKey),
    P384(p384::ecdsa::SigningKey),
    Ed25519(Box<ed25519_dalek::SigningKey>),
}

/// Signs with a private key in PEM form.
pub struct ZitadelPemSigner {
    private: Private,
    public: ZitadelPublicKey,
}

impl std::fmt::Debug for ZitadelPemSigner {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        f.debug_struct("ZitadelPemSigner").finish_non_exhaustive()
    }
}

impl ZitadelPemSigner {
    /// Reads a PKCS#8 key (RSA, P-256, P-384, Ed25519) or a PKCS#1 RSA key.
    pub fn from_pem(pem: &str) -> Result<Self> {
        let private = if let Ok(key) = p256::ecdsa::SigningKey::from_pkcs8_pem(pem) {
            Private::P256(key)
        } else if let Ok(key) = p384::ecdsa::SigningKey::from_pkcs8_pem(pem) {
            Private::P384(key)
        } else if let Ok(key) = ed25519_dalek::SigningKey::from_pkcs8_pem(pem) {
            Private::Ed25519(Box::new(key))
        } else {
            let key = rsa::PrivateKey::from_pkcs8_pem(pem)
                .ok()
                .or_else(|| rsa::PrivateKey::from_pkcs1_pem(pem).ok())
                .ok_or_else(bad_key)?;
            Private::Rsa(Box::new(rsa::pkcs1v15::SigningKey::new(key)))
        };
        let public = ZitadelPublicKey::new(match &private {
            Private::Rsa(key) => Material::Rsa(key.as_ref().as_ref().to_public_key()),
            Private::P256(key) => Material::P256(*key.verifying_key()),
            Private::P384(key) => Material::P384(*key.verifying_key()),
            Private::Ed25519(key) => Material::Ed25519(key.verifying_key()),
        });
        Ok(Self { private, public })
    }

    /// Sets the key ID that the JWS header carries.
    #[must_use]
    pub fn with_key_id(mut self, key_id: ZitadelKeyId) -> Self {
        self.public.key_id = Some(key_id);
        self
    }
}

#[async_trait]
impl ZitadelSigner for ZitadelPemSigner {
    async fn sign(&self, data: &[u8]) -> Result<Vec<u8>> {
        let failed = |e: signature::Error| ZitadelAuthError::credential_failed(e);
        Ok(match &self.private {
            Private::Rsa(key) => key.try_sign(data).map_err(failed)?.to_vec(),
            Private::P256(key) => {
                let signature: p256::ecdsa::Signature = key.try_sign(data).map_err(failed)?;
                signature.to_bytes().to_vec()
            }
            Private::P384(key) => {
                let signature: p384::ecdsa::Signature = key.try_sign(data).map_err(failed)?;
                signature.to_bytes().to_vec()
            }
            Private::Ed25519(key) => key.try_sign(data).map_err(failed)?.to_vec(),
        })
    }

    fn public_key(&self) -> &ZitadelPublicKey {
        &self.public
    }
}

/// Signs with the JSON key file of a ZITADEL service account or application.
#[derive(Debug)]
pub struct ZitadelKeyFileSigner {
    signer: ZitadelPemSigner,
    subject: String,
}

impl ZitadelKeyFileSigner {
    /// Reads the text of the key file.
    pub fn from_json(json: &str) -> Result<Self> {
        #[derive(serde::Deserialize)]
        #[serde(rename_all = "camelCase")]
        struct KeyFile {
            key_id: ZitadelKeyId,
            key: zeroize::Zeroizing<String>,
            user_id: Option<String>,
            client_id: Option<String>,
        }
        let file: KeyFile = serde_json::from_str(json).map_err(|_| bad_key())?;
        Ok(Self {
            signer: ZitadelPemSigner::from_pem(&file.key)?.with_key_id(file.key_id),
            subject: file.client_id.or(file.user_id).ok_or_else(bad_key)?,
        })
    }

    /// The client ID or user ID that the key belongs to.
    pub fn subject(&self) -> &str {
        &self.subject
    }
}

#[async_trait]
impl ZitadelSigner for ZitadelKeyFileSigner {
    async fn sign(&self, data: &[u8]) -> Result<Vec<u8>> {
        self.signer.sign(data).await
    }

    fn public_key(&self) -> &ZitadelPublicKey {
        self.signer.public_key()
    }
}

/// The SHA-256 fingerprint of a key (RFC 7638).
#[derive(Debug, Clone, PartialEq, Eq, Hash)]
pub struct ZitadelThumbprint(String);

impl ZitadelThumbprint {
    /// The fingerprint in base64url.
    pub fn as_str(&self) -> &str {
        &self.0
    }
}

impl std::fmt::Display for ZitadelThumbprint {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        f.write_str(&self.0)
    }
}

/// The claims of a token.
#[derive(Clone, PartialEq, Default, serde::Serialize, serde::Deserialize)]
pub struct ZitadelClaims(Map<String, Value>);

impl std::fmt::Debug for ZitadelClaims {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        // Claims hold personal data, so only their names are shown.
        f.debug_list().entries(self.0.keys()).finish()
    }
}

impl From<Map<String, Value>> for ZitadelClaims {
    fn from(map: Map<String, Value>) -> Self {
        Self(map)
    }
}

impl ZitadelClaims {
    /// One claim.
    pub fn get(&self, name: &str) -> Option<&Value> {
        self.0.get(name)
    }

    pub(crate) fn set(&mut self, name: &str, value: Value) {
        self.0.insert(name.to_owned(), value);
    }

    /// One claim that is a string.
    pub fn string(&self, name: &str) -> Option<&str> {
        self.get(name).and_then(Value::as_str)
    }

    /// One claim that is a time or a count.
    pub fn number(&self, name: &str) -> Option<u64> {
        let value = self.get(name)?;
        value.as_u64().or_else(|| {
            let float = value.as_f64().filter(|f| *f >= 0.0 && *f < 1e15)?;
            #[allow(clippy::cast_possible_truncation, clippy::cast_sign_loss)]
            Some(float as u64)
        })
    }

    /// A claim that is one string or a list of strings.
    pub fn strings(&self, name: &str) -> Vec<&str> {
        match self.get(name) {
            Some(Value::String(one)) => vec![one],
            Some(Value::Array(many)) => many.iter().filter_map(Value::as_str).collect(),
            _ => Vec::new(),
        }
    }

    /// All claims.
    pub fn as_map(&self) -> &Map<String, Value> {
        &self.0
    }

    /// Checks `iss`, `aud`, `exp` and `nbf`. `exp` must be present.
    pub(crate) fn check(
        &self,
        issuer: &str,
        audiences: &[&str],
        now: u64,
        leeway: u64,
    ) -> Result<()> {
        if self.string("iss") != Some(issuer) {
            return Err(ZitadelAuthError::token_invalid("issuer"));
        }
        if !self
            .strings("aud")
            .iter()
            .any(|aud| audiences.contains(aud))
        {
            return Err(ZitadelAuthError::token_invalid("audience"));
        }
        self.check_time(now, leeway)
    }

    pub(crate) fn check_time(&self, now: u64, leeway: u64) -> Result<()> {
        let exp = self
            .number("exp")
            .ok_or_else(|| ZitadelAuthError::token_invalid("exp"))?;
        if now >= exp.saturating_add(leeway) {
            return Err(ZitadelAuthError::TokenExpired);
        }
        if self
            .number("nbf")
            .is_some_and(|nbf| nbf > now.saturating_add(leeway))
        {
            return Err(ZitadelAuthError::token_invalid("nbf"));
        }
        Ok(())
    }
}

/// A token in the JWS compact form whose signature is not yet checked.
pub struct ZitadelJwt {
    header: Map<String, Value>,
    claims: ZitadelClaims,
    signed: String,
    signature: Vec<u8>,
}

impl ZitadelJwt {
    /// The longest token that is read.
    const LIMIT: usize = 64 * 1024;

    /// Splits and decodes the three parts.
    pub fn parse(compact: &str) -> Result<Self> {
        let malformed = || ZitadelAuthError::token_invalid("not a signed token");
        if compact.len() > Self::LIMIT {
            return Err(malformed());
        }
        let (signed, signature) = compact.rsplit_once('.').ok_or_else(malformed)?;
        let (header, payload) = signed.split_once('.').ok_or_else(malformed)?;
        let header: Map<String, Value> =
            serde_json::from_slice(&decode(header)?).map_err(|_| malformed())?;
        // No extension of `crit` is understood, so each one is refused (RFC 7515).
        if header.contains_key("crit") {
            return Err(malformed());
        }
        Ok(Self {
            claims: serde_json::from_slice(&decode(payload)?).map_err(|_| malformed())?,
            signature: decode(signature)?,
            signed: signed.to_owned(),
            header,
        })
    }

    /// A header member that is a string.
    pub fn header(&self, name: &str) -> Option<&str> {
        self.header.get(name).and_then(Value::as_str)
    }

    /// The claims. Trust them only after `verify`.
    pub fn unverified_claims(&self) -> &ZitadelClaims {
        &self.claims
    }

    /// Checks the signature with one of the accepted algorithms.
    pub fn verify(
        &self,
        key: &ZitadelPublicKey,
        algorithms: &[Arc<dyn ZitadelAlgorithm>],
    ) -> Result<&ZitadelClaims> {
        let name = self.header("alg");
        algorithms
            .iter()
            .find(|a| Some(a.name()) == name)
            .ok_or_else(|| ZitadelAuthError::token_invalid("algorithm"))?
            .verify(key, self.signed.as_bytes(), &self.signature)?;
        Ok(&self.claims)
    }

    /// Signs claims. `header` adds members next to `alg` and `kid`.
    pub async fn sign(signer: &dyn ZitadelSigner, header: Value, claims: &Value) -> Result<String> {
        let mut header = header;
        header["alg"] = json!(signer.public_key().algorithm());
        if let Some(kid) = signer.public_key().key_id() {
            header["kid"] = json!(kid.as_str());
        }
        let input = format!(
            "{}.{}",
            encode(header.to_string().as_bytes()),
            encode(claims.to_string().as_bytes())
        );
        let signature = signer.sign(input.as_bytes()).await?;
        Ok(format!("{input}.{}", encode(&signature)))
    }
}

#[derive(serde::Serialize, serde::Deserialize)]
struct Stored {
    fetched: u64,
    keys: Vec<Value>,
}

/// The signing keys of a login server: given by hand, or read from its `jwks_uri`.
#[derive(Clone)]
pub struct ZitadelKeySet {
    source: KeySource,
    /// The time of the last fetch of this set. It limits how often the server is asked.
    fetching: Arc<tokio::sync::Mutex<Option<u64>>>,
}

#[derive(Clone)]
enum KeySource {
    Fixed(Arc<Vec<ZitadelPublicKey>>),
    Remote { url: Url, services: ZitadelServices },
}

impl ZitadelKeySet {
    const LIFE: Duration = Duration::from_hours(24);
    const REFRESH_AFTER: u64 = 60 * 60;
    const MIN_INTERVAL: u64 = 30;

    /// Keys given by hand.
    pub fn fixed(keys: Vec<ZitadelPublicKey>) -> Self {
        Self {
            source: KeySource::Fixed(Arc::new(keys)),
            fetching: Arc::default(),
        }
    }

    /// Keys at an address.
    pub fn remote(url: Url, services: ZitadelServices) -> Self {
        Self {
            source: KeySource::Remote { url, services },
            fetching: Arc::default(),
        }
    }

    /// The key that signed a token with this header.
    pub async fn key(&self, key_id: Option<&str>, algorithm: &str) -> Result<ZitadelPublicKey> {
        match &self.source {
            KeySource::Fixed(keys) => find(keys, key_id, algorithm),
            KeySource::Remote { url, services } => {
                let mut last = self.fetching.lock().await;
                let cache_key = format!("zitadel:keys:{url}");
                let stored: Option<Stored> = services
                    .cache
                    .get(&cache_key)
                    .await?
                    .and_then(|bytes| serde_json::from_slice(&bytes).ok());
                let now = services.unix_now();
                if let Some(stored) = &stored {
                    let age = now.saturating_sub(stored.fetched);
                    let found = find(&parse_keys(&stored.keys), key_id, algorithm);
                    // Another server can have filled a shared cache just before the keys changed, so
                    // only an own fetch holds back the fetch for an unknown key.
                    let asked = last.is_some_and(|at| now.saturating_sub(at) < Self::MIN_INTERVAL);
                    if (found.is_ok() && age < Self::REFRESH_AFTER) || asked {
                        return found;
                    }
                }
                let reason = match &stored {
                    None => "start",
                    Some(stored) if find(&parse_keys(&stored.keys), key_id, algorithm).is_err() => {
                        "unknown_key"
                    }
                    Some(_) => "refresh",
                };
                let mut operation = Operation::new(
                    telemetry::SPAN_KEYS_FETCH,
                    telemetry::span!(telemetry::SPAN_KEYS_FETCH, zitadel.keys.reason),
                );
                operation.server(url.as_str());
                operation.set(telemetry::ATTRIBUTE_KEYS_REASON, reason);
                *last = Some(now);
                let fetched = operation.run(fetch_keys(url, services)).await;
                operation.end(&fetched);
                match fetched {
                    Ok(keys) => {
                        let found = find(&parse_keys(&keys), key_id, algorithm);
                        let value =
                            serde_json::to_vec(&Stored { fetched: now, keys }).unwrap_or_default();
                        services
                            .cache
                            .put(&cache_key, value.into(), Self::LIFE)
                            .await?;
                        found
                    }
                    // Old keys keep working while the server is unreachable.
                    Err(error) => match stored {
                        Some(stored) => find(&parse_keys(&stored.keys), key_id, algorithm),
                        None => Err(error),
                    },
                }
            }
        }
    }
}

fn parse_keys(keys: &[Value]) -> Vec<ZitadelPublicKey> {
    keys.iter()
        .filter(|jwk| jwk.get("use").and_then(Value::as_str) != Some("enc"))
        .filter_map(|jwk| ZitadelPublicKey::from_jwk(jwk).ok())
        .collect()
}

fn find(
    keys: &[ZitadelPublicKey],
    key_id: Option<&str>,
    algorithm: &str,
) -> Result<ZitadelPublicKey> {
    let mut matching = keys.iter().filter(|key| {
        key.allows(algorithm)
            && key_id.is_none_or(|kid| key.key_id().map(ZitadelKeyId::as_str) == Some(kid))
    });
    match (matching.next(), matching.next()) {
        (Some(key), None) => Ok(key.clone()),
        _ => Err(ZitadelAuthError::token_invalid("unknown key")),
    }
}

async fn fetch_keys(url: &Url, services: &ZitadelServices) -> Result<Vec<Value>> {
    #[derive(serde::Deserialize)]
    struct Jwks {
        keys: Vec<Value>,
    }
    let request = http::Request::get(url.as_str())
        .header(http::header::ACCEPT, "application/json")
        .body(Bytes::new())?;
    let response = services.send(request).await?;
    if !response.status().is_success() {
        return Err(ZitadelAuthError::unavailable());
    }
    serde_json::from_slice::<Jwks>(response.body())
        .map(|jwks| jwks.keys)
        .map_err(ZitadelAuthError::server_unavailable)
}

/// Opens a compact JWE (RFC 7516), such as an encrypted webhook body.
#[async_trait]
pub trait ZitadelDecrypter: Send + Sync {
    /// The plain content. A key can live in an external key service.
    async fn decrypt(&self, token: &[u8]) -> Result<Vec<u8>>;
}

#[derive(Clone)]
enum DecryptionKey {
    Rsa(Box<rsa::PrivateKey>),
    Ec(Box<p256::SecretKey>),
}

/// Decrypts with a private key in PEM form: `RSA-OAEP-256`, or `ECDH-ES+A256KW` on P-256,
/// each with the content algorithm `A256GCM`.
#[derive(Clone)]
pub struct ZitadelPemDecrypter {
    key: DecryptionKey,
}

impl ZitadelPemDecrypter {
    /// Fails with `config_invalid` when the key cannot be read.
    pub fn from_pem(pem: &str) -> Result<Self> {
        use p256::pkcs8::DecodePrivateKey;
        use rsa::pkcs1::DecodeRsaPrivateKey;
        let key = if let Ok(key) = p256::SecretKey::from_pkcs8_pem(pem) {
            DecryptionKey::Ec(Box::new(key))
        } else {
            let key = rsa::PrivateKey::from_pkcs8_pem(pem)
                .ok()
                .or_else(|| rsa::PrivateKey::from_pkcs1_pem(pem).ok())
                .ok_or_else(|| ZitadelAuthError::config_invalid("pem"))?;
            DecryptionKey::Rsa(Box::new(key))
        };
        Ok(Self { key })
    }

    fn content_key(&self, header: &Value, wrapped: &[u8]) -> Result<Vec<u8>> {
        let refused = || ZitadelAuthError::token_invalid("jwe");
        let algorithm = header.get("alg").and_then(Value::as_str);
        match (&self.key, algorithm) {
            (DecryptionKey::Rsa(key), Some("RSA-OAEP-256")) => key
                .decrypt(rsa::Oaep::<Sha256>::new(), wrapped)
                .map_err(|_| refused()),
            (DecryptionKey::Ec(key), Some("ECDH-ES+A256KW")) => {
                let epk = header.get("epk").ok_or_else(refused)?;
                let coordinate = |name: &str| {
                    epk.get(name)
                        .and_then(Value::as_str)
                        .and_then(|v| decode(v).ok())
                        .filter(|v| v.len() == 32)
                        .ok_or_else(refused)
                };
                let mut point = vec![4];
                point.extend(coordinate("x")?);
                point.extend(coordinate("y")?);
                // Refuses a point that is not on the curve.
                let public = p256::PublicKey::from_sec1_bytes(&point).map_err(|_| refused())?;
                let shared =
                    p256::ecdh::diffie_hellman(key.to_nonzero_scalar(), public.as_affine());
                let party = |name: &str| {
                    header
                        .get(name)
                        .and_then(Value::as_str)
                        .map_or_else(|| Ok(Vec::new()), decode)
                };
                let kek = concat_kdf(
                    shared.raw_secret_bytes(),
                    "ECDH-ES+A256KW",
                    &party("apu")?,
                    &party("apv")?,
                );
                let kek = aes_kw::KwAes256::new_from_slice(&kek).map_err(|_| refused())?;
                let mut buffer = [0_u8; 32];
                kek.unwrap_key(wrapped, &mut buffer)
                    .map(<[u8]>::to_vec)
                    .map_err(|_| refused())
            }
            _ => Err(refused()),
        }
    }
}

/// The Concat KDF of RFC 7518 section 4.6 for a key of 256 bits.
fn concat_kdf(secret: &[u8], algorithm: &str, apu: &[u8], apv: &[u8]) -> [u8; 32] {
    let mut hash = Sha256::new();
    hash.update(1_u32.to_be_bytes());
    hash.update(secret);
    for value in [algorithm.as_bytes(), apu, apv] {
        hash.update(u32::try_from(value.len()).unwrap_or(u32::MAX).to_be_bytes());
        hash.update(value);
    }
    hash.update(256_u32.to_be_bytes());
    hash.finalize().into()
}

#[async_trait]
impl ZitadelDecrypter for ZitadelPemDecrypter {
    async fn decrypt(&self, token: &[u8]) -> Result<Vec<u8>> {
        use aes_gcm::aead::{Aead, KeyInit as _, Payload};
        let refused = || ZitadelAuthError::token_invalid("jwe");
        let text = std::str::from_utf8(token).map_err(|_| refused())?;
        let [header, wrapped, nonce, ciphertext, tag] =
            <[&str; 5]>::try_from(text.split('.').collect::<Vec<_>>()).map_err(|_| refused())?;
        let fields: Value = serde_json::from_slice(&decode(header)?).map_err(|_| refused())?;
        if fields.get("enc").and_then(Value::as_str) != Some("A256GCM")
            || fields.get("crit").is_some()
            || fields.get("zip").is_some()
        {
            return Err(refused());
        }
        let key = self.content_key(&fields, &decode(wrapped)?)?;
        let cipher = aes_gcm::Aes256Gcm::new_from_slice(&key).map_err(|_| refused())?;
        let nonce = <[u8; 12]>::try_from(decode(nonce)?).map_err(|_| refused())?;
        let mut sealed = decode(ciphertext)?;
        sealed.extend(decode(tag)?);
        cipher
            .decrypt(
                &nonce.into(),
                Payload {
                    msg: &sealed,
                    aad: header.as_bytes(),
                },
            )
            .map_err(|_| refused())
    }
}

#[cfg(test)]
#[cfg(feature = "tokio")]
mod tests {
    use super::*;
    use crate::testkit::{ec_signer, rsa_signer};

    #[tokio::test]
    async fn a_signed_token_verifies_only_with_its_key() {
        for signer in [ec_signer(), rsa_signer()] {
            let token = ZitadelJwt::sign(&signer, json!({"typ": "JWT"}), &json!({"sub": "u"}))
                .await
                .unwrap();
            let jwt = ZitadelJwt::parse(&token).unwrap();
            let key = ZitadelPublicKey::from_jwk(&signer.public_key().to_jwk()).unwrap();
            let claims = jwt.verify(&key, &ZitadelStandardAlgorithms::all()).unwrap();
            assert_eq!(claims.string("sub"), Some("u"));
            let other = ec_signer();
            assert!(
                jwt.verify(other.public_key(), &ZitadelStandardAlgorithms::all())
                    .is_err()
            );
        }
    }

    #[test]
    fn unsigned_and_critical_tokens_are_refused() {
        let token = |header: &str| format!("{}.{}.", encode(header.as_bytes()), encode(b"{}"));
        let none = ZitadelJwt::parse(&token(r#"{"alg":"none"}"#)).unwrap();
        let signer = ec_signer();
        assert!(
            none.verify(signer.public_key(), &ZitadelStandardAlgorithms::all())
                .is_err()
        );
        assert!(ZitadelJwt::parse(&token(r#"{"alg":"ES256","crit":["b64"]}"#)).is_err());
    }

    #[test]
    fn thumbprint_matches_rfc_7638() {
        let jwk = json!({"kty": "RSA", "e": "AQAB", "n": "0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw"});
        let key = ZitadelPublicKey::from_jwk(&jwk).unwrap();
        assert_eq!(
            key.thumbprint().as_str(),
            "NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs"
        );
    }

    #[test]
    fn time_claims_respect_the_leeway() {
        let claims: ZitadelClaims = serde_json::from_value(json!({"exp": 100, "nbf": 50})).unwrap();
        assert!(claims.check_time(150, 60).is_ok());
        assert!(matches!(
            claims.check_time(160, 60),
            Err(ZitadelAuthError::TokenExpired)
        ));
        assert!(claims.check_time(40, 0).is_err());
    }

    #[tokio::test]
    async fn a_new_key_is_fetched_after_a_load_from_a_shared_cache() {
        use crate::testkit::{ZitadelFixedClock, ZitadelScriptedTransport, ec_signer, services};

        let jwk = |kid: &str| {
            let mut jwk = ec_signer().public_key().to_jwk();
            jwk["kid"] = kid.into();
            json!({"keys": [jwk]})
        };
        let transport = ZitadelScriptedTransport::default();
        let shared = services(transport.clone(), ZitadelFixedClock::at(1000));
        let url: Url = "https://issuer.test/keys".parse().unwrap();
        transport.answer(200, &jwk("old"));
        ZitadelKeySet::remote(url.clone(), shared.clone())
            .key(Some("old"), "ES256")
            .await
            .unwrap();
        let second = ZitadelKeySet::remote(url, shared);
        transport.answer(200, &jwk("new"));

        second.key(Some("new"), "ES256").await.unwrap();

        // Its own fetch holds back the next one. A further request has no answer scripted.
        assert!(second.key(Some("unknown"), "ES256").await.is_err());
        assert_eq!(transport.requests().len(), 2);
    }

    #[tokio::test]
    async fn a_body_encrypted_for_the_key_is_opened() {
        use aes_gcm::aead::{Aead, KeyInit as _, Payload};
        use p256::pkcs8::EncodePrivateKey;
        let secret = p256::SecretKey::from_slice(&[7; 32]).unwrap();
        let ephemeral = p256::SecretKey::from_slice(&[9; 32]).unwrap();
        let pem = secret.to_pkcs8_pem(p256::pkcs8::LineEnding::LF).unwrap();
        let point = ephemeral.public_key().to_sec1_bytes();
        let point = match point.len() {
            65 => point.to_vec(),
            _ => p256::elliptic_curve::sec1::ToSec1Point::to_sec1_point(
                &ephemeral.public_key(),
                false,
            )
            .as_bytes()
            .to_vec(),
        };
        let header = encode(
            serde_json::json!({"alg": "ECDH-ES+A256KW", "enc": "A256GCM",
                "epk": {"kty": "EC", "crv": "P-256",
                        "x": encode(&point[1..33]), "y": encode(&point[33..])}})
            .to_string()
            .as_bytes(),
        );
        let shared = p256::ecdh::diffie_hellman(
            ephemeral.to_nonzero_scalar(),
            secret.public_key().as_affine(),
        );
        let kek = concat_kdf(shared.raw_secret_bytes(), "ECDH-ES+A256KW", &[], &[]);
        let content = [3_u8; 32];
        let mut wrapped = [0_u8; 40];
        aes_kw::KwAes256::new_from_slice(&kek)
            .unwrap()
            .wrap_key(&content, &mut wrapped)
            .unwrap();
        let sealed = aes_gcm::Aes256Gcm::new_from_slice(&content)
            .unwrap()
            .encrypt(
                &[1_u8; 12].into(),
                Payload {
                    msg: b"hello",
                    aad: header.as_bytes(),
                },
            )
            .unwrap();
        let (text, tag) = sealed.split_at(sealed.len() - 16);
        let token = format!(
            "{header}.{}.{}.{}.{}",
            encode(&wrapped),
            encode(&[1; 12]),
            encode(text),
            encode(tag)
        );

        let decrypter = ZitadelPemDecrypter::from_pem(&pem).unwrap();

        assert_eq!(decrypter.decrypt(token.as_bytes()).await.unwrap(), b"hello");
        assert!(decrypter.decrypt(b"a.b.c.d.e").await.is_err());
        assert!(ZitadelPemDecrypter::from_pem("x").is_err());
    }

    #[test]
    fn the_shared_thumbprints_hold() {
        for case in crate::vectors::load("thumbprint.json")["cases"]
            .as_array()
            .unwrap()
        {
            let key = ZitadelPublicKey::from_jwk(&case["jwk"]).unwrap();
            assert_eq!(
                key.thumbprint().as_str(),
                case["thumbprint"].as_str().unwrap()
            );
        }
    }

    #[tokio::test]
    async fn the_shared_encrypted_messages_hold() {
        let vectors = crate::vectors::load("jwe.json");
        let pem = vectors["privateKeyPem"].as_str().unwrap();
        let decrypter = ZitadelPemDecrypter::from_pem(pem).unwrap();
        let ec =
            ZitadelPemDecrypter::from_pem(vectors["ecPrivateKeyPem"].as_str().unwrap()).unwrap();
        for case in vectors["cases"].as_array().unwrap() {
            let token = case["token"].as_str().unwrap();
            let decrypter = if case["name"].as_str().unwrap().starts_with("ECDH") {
                &ec
            } else {
                &decrypter
            };
            let plain = decrypter.decrypt(token.as_bytes()).await.ok();
            let want = case["plaintext"].as_str().map(|t| t.as_bytes().to_vec());
            assert_eq!(plain, want, "{}", case["name"]);
        }
    }
}
