use crate::failure::{Result, ZitadelAuthError};
use crate::identifier::ZitadelKeyId;
use aes_kw::KeyInit as _;
use async_trait::async_trait;
use p256::pkcs8::DecodePrivateKey;
use rsa::pkcs1::DecodeRsaPrivateKey;
use rsa::traits::PublicKeyParts;
use serde_json::{Map, Value, json};
use sha2::{Digest, Sha256};
use signature::{SignatureEncoding, Signer, Verifier};
use std::sync::Arc;

/// The two alphabets of RFC 4648. The standard one is padded, the URL one is not.
const STANDARD: &[u8; 64] = b"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
const URL_SAFE: &[u8; 64] = b"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_";

fn base64(bytes: &[u8], alphabet: &[u8; 64]) -> String {
    let mut text = String::with_capacity(bytes.len().div_ceil(3) * 4);
    for chunk in bytes.chunks(3) {
        let group = (0..3).fold(0_u32, |group, at| {
            (group << 8) | u32::from(chunk.get(at).copied().unwrap_or(0))
        });
        for at in 0..=chunk.len() {
            let index = (group >> (18 - 6 * at)) & 63;
            text.push(char::from(alphabet[index as usize]));
        }
    }
    text
}

/// Reads unpadded text. `None` for a character outside the alphabet, a length that no
/// bytes give, or unused bits that are set, so that one value has one text.
fn unbase64(text: &str, alphabet: &[u8; 64]) -> Option<Vec<u8>> {
    let mut bytes = Vec::with_capacity(text.len() / 4 * 3 + 2);
    let (mut bits, mut count) = (0_u32, 0_u32);
    for character in text.bytes() {
        let value = alphabet.iter().position(|&known| known == character)?;
        bits = ((bits << 6) | u32::try_from(value).ok()?) & 0xfff;
        count += 6;
        if count >= 8 {
            count -= 8;
            bytes.push(u8::try_from((bits >> count) & 0xff).ok()?);
        }
    }
    (text.len() % 4 != 1 && bits & ((1 << count) - 1) == 0).then_some(bytes)
}

/// Base64url without padding.
pub(crate) fn encode(bytes: &[u8]) -> String {
    base64(bytes, URL_SAFE)
}

pub(crate) fn decode(text: &str) -> Result<Vec<u8>> {
    unbase64(text, URL_SAFE).ok_or_else(|| ZitadelAuthError::token_invalid("encoding"))
}

/// Base64 with padding, as HTTP headers use it.
pub(crate) fn encode_standard(bytes: &[u8]) -> String {
    let mut text = base64(bytes, STANDARD);
    while !text.len().is_multiple_of(4) {
        text.push('=');
    }
    text
}

/// Reads padded base64 and nothing else.
pub(crate) fn decode_standard(text: &str) -> Option<Vec<u8>> {
    let bytes = unbase64(text.trim_end_matches('='), STANDARD)?;
    (encode_standard(&bytes) == text).then_some(bytes)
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

/// True for an RSA key of at least 2048 bits (RFC 8725).
fn strong(key: &rsa::PrivateKey) -> bool {
    key.n().bit_width() >= 2048
}

/// The largest RSA key that OpenSSL verifies with.
const MAX_RSA_BITS: usize = 16_384;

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
        let private = ["d", "p", "q", "dp", "dq", "qi", "oth", "k"];
        if private.iter().any(|name| jwk.get(name).is_some()) {
            return Err(bad_key());
        }
        let material = match member(jwk, "kty")? {
            "RSA" => {
                let n = rsa::BoxedUint::from_be_slice_vartime(&bytes("n")?);
                let exponent = bytes("e")?;
                // Odd, from 3 up to the largest signed 32-bit number.
                let small = exponent.iter().try_fold(0_u64, |sum, byte| {
                    sum.checked_mul(256)?.checked_add((*byte).into())
                });
                if !small.is_some_and(|e| e % 2 == 1 && (3..=0x7fff_ffff).contains(&e)) {
                    return Err(bad_key());
                }
                let e = rsa::BoxedUint::from_be_slice_vartime(&exponent);
                let key = rsa::PublicKey::new_with_size_limits(n, e, 1024..=MAX_RSA_BITS)
                    .map_err(|_| bad_key())?;
                if key.n().bit_width() < 2048 {
                    return Err(bad_key());
                }
                Material::Rsa(key)
            }
            "EC" => {
                let (x, y) = (bytes("x")?, bytes("y")?);
                let curve = member(jwk, "crv")?;
                let size = if curve == "P-384" { 48 } else { 32 };
                if x.len() != size || y.len() != size {
                    return Err(bad_key());
                }
                let mut point = vec![4];
                point.extend(x);
                point.extend(y);
                match curve {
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

    /// True when a signature of `algorithm` can be checked with this key. A key that names
    /// no algorithm has one, so an RSA key is `RS256` only.
    pub(crate) fn allows(&self, algorithm: &str) -> bool {
        self.algorithm() == algorithm && self.fits(algorithm)
    }

    /// Takes the algorithm that a proof names in its header, where the key names none.
    pub(crate) fn for_algorithm(mut self, algorithm: Option<&str>) -> Self {
        if let Some(algorithm) = algorithm.filter(|a| self.fits(a)) {
            self.algorithm = Some(algorithm.to_owned());
        }
        self
    }

    /// True for an algorithm of the type of this key.
    fn fits(&self, algorithm: &str) -> bool {
        matches!(
            (&self.material, algorithm),
            (Material::Rsa(_), "RS256" | "PS256")
                | (Material::P256(_), "ES256")
                | (Material::P384(_), "ES384")
                | (Material::Ed25519(_), "EdDSA")
        )
    }

    /// The required members of the JWK, in the order of RFC 7638.
    pub(crate) fn required_members(&self) -> Value {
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
                let signature =
                    rsa::pkcs1v15::Signature::from_bytes_with_max_len(signature, MAX_RSA_BITS / 8)
                        .map_err(bad)?;
                verifier.verify(data, &signature).map_err(bad)
            }
            Material::Rsa(rsa_key) => {
                let verifier = rsa::pss::VerifyingKey::<Sha256>::new(rsa_key.clone());
                let signature =
                    rsa::pss::Signature::from_bytes_with_max_len(signature, MAX_RSA_BITS / 8)
                        .map_err(bad)?;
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
    /// Reads a PKCS#8 key (RSA, P-256, P-384, Ed25519) or a PKCS#1 RSA key. A SEC 1
    /// key is refused.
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
                .filter(strong)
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

    /// Signs with this algorithm, such as `PS256` instead of `RS256`.
    ///
    /// # Errors
    /// `config_invalid` when the key cannot sign with it.
    pub fn with_algorithm(mut self, algorithm: &str) -> Result<Self> {
        if !self.public.fits(algorithm) {
            return Err(ZitadelAuthError::config_invalid("algorithm"));
        }
        self.public.algorithm = Some(algorithm.to_owned());
        Ok(self)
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
            Private::Rsa(key) if self.public.algorithm() == "PS256" => {
                use signature::RandomizedSigner as _;
                let key: &rsa::PrivateKey = key.as_ref().as_ref();
                let mut rng = getrandom::rand_core::UnwrapErr(getrandom::SysRng);
                rsa::pss::SigningKey::<Sha256>::new(key.clone())
                    .try_sign_with_rng(&mut rng, data)
                    .map_err(failed)?
                    .to_vec()
            }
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
        let subject = file.user_id.filter(|id| !id.is_empty()).or(file.client_id);
        Ok(Self {
            signer: ZitadelPemSigner::from_pem(&file.key)?.with_key_id(file.key_id),
            subject: subject.filter(|id| !id.is_empty()).ok_or_else(bad_key)?,
        })
    }

    /// Reads the key file at this path.
    ///
    /// # Errors
    /// `config_invalid` when the file cannot be read or is no key file.
    pub fn open(path: impl AsRef<std::path::Path>) -> Result<Self> {
        let json = std::fs::read_to_string(path)
            .map(zeroize::Zeroizing::new)
            .map_err(|_| bad_key())?;
        Self::from_json(&json)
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
        let float = value.as_f64().filter(|f| *f >= 0.0 && *f < 1e15)?;
        #[allow(clippy::cast_possible_truncation, clippy::cast_sign_loss)]
        value.as_u64().or(Some(float as u64))
    }

    /// A time in seconds, with its fraction.
    fn time(&self, name: &str) -> Option<f64> {
        self.get(name)
            .and_then(Value::as_f64)
            .filter(|time| time.abs() < 1e15)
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

    /// Checks `exp`, `nbf`, `iat`, `iss` and `aud`. `exp` must be present.
    pub(crate) fn check(
        &self,
        issuer: &str,
        audiences: &[&str],
        now: u64,
        leeway: u64,
    ) -> Result<()> {
        self.check_time(now, leeway)?;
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
        Ok(())
    }

    pub(crate) fn check_time(&self, now: u64, leeway: u64) -> Result<()> {
        if self.get("exp").is_none() {
            return Err(ZitadelAuthError::token_invalid("exp"));
        }
        self.check_present_time(now, leeway)
    }

    /// Checks the times that the token has, so `exp` can be missing.
    pub(crate) fn check_present_time(&self, now: u64, leeway: u64) -> Result<()> {
        #[allow(clippy::cast_precision_loss)]
        let (now, leeway) = (now as f64, leeway as f64);
        if self.get("exp").is_some() {
            let exp = self
                .time("exp")
                .ok_or_else(|| ZitadelAuthError::token_invalid("exp"))?;
            if now >= exp + leeway {
                return Err(ZitadelAuthError::TokenExpired);
            }
        }
        for name in ["nbf", "iat"] {
            if self.get(name).is_some() && self.time(name).is_none_or(|time| now < time - leeway) {
                return Err(ZitadelAuthError::token_invalid(name));
            }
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

    /// A header member of any type.
    pub(crate) fn header_value(&self, name: &str) -> Option<&Value> {
        self.header.get(name)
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
        self.accepted(algorithms)?
            .verify(key, self.signed.as_bytes(), &self.signature)?;
        Ok(&self.claims)
    }

    /// The accepted algorithm that the header names. `none` and HMAC names are never
    /// accepted, also from an own algorithm.
    pub(crate) fn accepted<'a>(
        &self,
        algorithms: &'a [Arc<dyn ZitadelAlgorithm>],
    ) -> Result<&'a Arc<dyn ZitadelAlgorithm>> {
        let name = self.header("alg").filter(|name| {
            !name.eq_ignore_ascii_case("none") && !name.to_ascii_uppercase().starts_with("HS")
        });
        algorithms
            .iter()
            .find(|a| Some(a.name()) == name)
            .ok_or_else(|| ZitadelAuthError::token_invalid("algorithm"))
    }

    /// Checks the signature with the keys that the header can mean.
    pub(crate) fn verify_any(
        &self,
        keys: &[ZitadelPublicKey],
        algorithms: &[Arc<dyn ZitadelAlgorithm>],
    ) -> Result<&ZitadelClaims> {
        let mut outcome = Err(ZitadelAuthError::token_invalid("unknown key"));
        for key in keys {
            outcome = self.verify(key, algorithms);
            if outcome.is_ok() {
                break;
            }
        }
        outcome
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
                .filter(strong)
                .ok_or_else(|| ZitadelAuthError::config_invalid("pem"))?;
            DecryptionKey::Rsa(Box::new(key))
        };
        Ok(Self { key })
    }

    fn content_key(&self, header: &Value, wrapped: &[u8]) -> Result<Vec<u8>> {
        let refused = || ZitadelAuthError::token_invalid("jwe");
        let algorithm = header.get("alg").and_then(Value::as_str);
        match (&self.key, algorithm) {
            (DecryptionKey::Rsa(key), Some("RSA-OAEP-256")) => {
                let mut rng = getrandom::rand_core::UnwrapErr(getrandom::SysRng);
                key.decrypt_blinded(&mut rng, rsa::Oaep::<Sha256>::new(), wrapped)
                    .map_err(|_| refused())
            }
            (DecryptionKey::Ec(key), Some("ECDH-ES+A256KW")) => {
                let epk = header
                    .get("epk")
                    .filter(|epk| {
                        epk["kty"] == "EC" && epk["crv"] == "P-256" && epk.get("d").is_none()
                    })
                    .ok_or_else(refused)?;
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
                    header.get(name).map_or_else(
                        || Ok(Vec::new()),
                        |value| decode(value.as_str().ok_or_else(refused)?),
                    )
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
        // 1. Five parts, each in canonical base64url.
        let text = std::str::from_utf8(token)
            .map_err(|_| refused())?
            .trim_matches([' ', '\t', '\r', '\n']);
        let [header, wrapped, nonce, ciphertext, tag] =
            <[&str; 5]>::try_from(text.split('.').collect::<Vec<_>>()).map_err(|_| refused())?;
        // 2. The header.
        let fields: Value = serde_json::from_slice(&decode(header)?).map_err(|_| refused())?;
        if fields.get("enc").and_then(Value::as_str) != Some("A256GCM")
            || fields.get("crit").is_some()
            || fields.get("zip").is_some()
        {
            return Err(refused());
        }
        let tag = <[u8; 16]>::try_from(decode(tag)?).map_err(|_| refused())?;
        // 3. The content key.
        let key = self.content_key(&fields, &decode(wrapped)?)?;
        // 4. The content, with the header as additional data.
        let cipher = aes_gcm::Aes256Gcm::new_from_slice(&key).map_err(|_| refused())?;
        let nonce = <[u8; 12]>::try_from(decode(nonce)?).map_err(|_| refused())?;
        let mut sealed = decode(ciphertext)?;
        sealed.extend(tag);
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
#[path = "jose_test.rs"]
mod tests;
