//! Secrets, tokens, the cookie sealer, and how the application proves its identity.

use std::sync::Arc;

use aes_gcm::Aes256Gcm;
use aes_gcm::aead::{Aead, KeyInit, Payload};
use async_trait::async_trait;
use base64::Engine;
use serde_json::json;
use sha2::Sha256;
use url::Url;
use zeroize::Zeroizing;

use crate::failure::{Result, ZitadelAuthError};
use crate::identifier::{ZitadelClientId, ZitadelIssuer};
use crate::jose::{ZitadelJwt, ZitadelSigner};
use crate::port::{ZitadelClock, ZitadelRandom, ZitadelSystemClock, ZitadelSystemRandom};

macro_rules! opaque {
    ($(#[$doc:meta])* $name:ident) => {
        $(#[$doc])*
        #[derive(Clone, serde::Serialize, serde::Deserialize)]
        #[serde(transparent)]
        pub struct $name(String);

        impl $name {
            /// Wraps the value.
            pub fn new(value: impl Into<String>) -> Self {
                Self(value.into())
            }

            /// The value itself. Use it only where the value must leave the library.
            pub fn reveal(&self) -> &str {
                &self.0
            }
        }

        impl std::fmt::Debug for $name {
            fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
                f.write_str(concat!(stringify!($name), "(…)"))
            }
        }

        impl Drop for $name {
            fn drop(&mut self) {
                zeroize::Zeroize::zeroize(&mut self.0);
            }
        }
    };
}

opaque!(
    /// A secret of the application, such as a client secret or a cookie key.
    ZitadelSecret
);
opaque!(
    /// An access token.
    ZitadelAccessToken
);
opaque!(
    /// An ID token.
    ZitadelIdToken
);
opaque!(
    /// A refresh token.
    ZitadelRefreshToken
);

/// Encrypts with the configured secrets. The first secret encrypts, and all decrypt.
/// The format is equal in all libraries:
/// `base64url(0x01 || nonce || AES-256-GCM(plain, aad = purpose))` with the key
/// `HKDF-SHA256(secret, info = "zitadel/v1/" + purpose)`.
#[derive(Clone)]
pub struct ZitadelSealer {
    secrets: Vec<ZitadelSecret>,
    services: Arc<dyn ZitadelRandom>,
}

impl std::fmt::Debug for ZitadelSealer {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        f.write_str("ZitadelSealer")
    }
}

impl ZitadelSealer {
    const VERSION: u8 = 1;
    /// The shortest secret that seals.
    pub const MIN_SECRET_LENGTH: usize = 32;

    /// Needs at least one secret of 32 bytes or more.
    pub fn new(secrets: &[ZitadelSecret]) -> Result<Self> {
        Self::with_random(secrets, Arc::new(ZitadelSystemRandom))
    }

    pub(crate) fn with_random(
        secrets: &[ZitadelSecret],
        random: Arc<dyn ZitadelRandom>,
    ) -> Result<Self> {
        if secrets.is_empty() || secrets.iter().any(|s| s.0.len() < Self::MIN_SECRET_LENGTH) {
            return Err(ZitadelAuthError::config_invalid("secrets"));
        }
        Ok(Self {
            secrets: secrets.to_vec(),
            services: random,
        })
    }

    fn cipher(secret: &ZitadelSecret, purpose: &str) -> Result<Aes256Gcm> {
        let mut key = Zeroizing::new([0_u8; 32]);
        hkdf::Hkdf::<Sha256>::new(None, secret.0.as_bytes())
            .expand(format!("zitadel/v1/{purpose}").as_bytes(), key.as_mut())
            .map_err(|_| ZitadelAuthError::config_invalid("secrets"))?;
        Aes256Gcm::new_from_slice(key.as_ref())
            .map_err(|_| ZitadelAuthError::config_invalid("secrets"))
    }

    /// Encrypts for one purpose.
    pub fn seal(&self, purpose: &str, plain: &[u8]) -> Result<String> {
        let mut nonce = [0_u8; 12];
        self.services.fill(&mut nonce)?;
        let secret = self
            .secrets
            .first()
            .ok_or_else(|| ZitadelAuthError::config_invalid("secrets"))?;
        let sealed = Self::cipher(secret, purpose)?
            .encrypt(
                &nonce.into(),
                Payload {
                    msg: plain,
                    aad: purpose.as_bytes(),
                },
            )
            .map_err(|_| ZitadelAuthError::SessionTooLarge)?;
        let mut out = vec![Self::VERSION];
        out.extend(nonce);
        out.extend(sealed);
        Ok(crate::jose::encode(&out))
    }

    /// Decrypts a value that was sealed for the same purpose.
    pub fn open(&self, purpose: &str, value: &str) -> Result<Vec<u8>> {
        let bad = || ZitadelAuthError::token_invalid("cannot be opened");
        let raw = crate::jose::decode(value)?;
        let (&version, rest) = raw.split_first().ok_or_else(bad)?;
        let (nonce, sealed) = rest.split_first_chunk::<12>().ok_or_else(bad)?;
        if version != Self::VERSION {
            return Err(bad());
        }
        for secret in &self.secrets {
            let payload = Payload {
                msg: sealed,
                aad: purpose.as_bytes(),
            };
            if let Ok(plain) = Self::cipher(secret, purpose)?.decrypt(&(*nonce).into(), payload) {
                return Ok(plain);
            }
        }
        Err(bad())
    }
}

/// A request to the token, revocation or introspection endpoint before it is sent.
#[derive(Clone)]
#[non_exhaustive]
pub struct ZitadelTokenRequest {
    /// The application.
    pub client_id: ZitadelClientId,
    /// The login server.
    pub issuer: ZitadelIssuer,
    /// Where the request goes.
    pub endpoint: Url,
    /// The headers.
    pub headers: http::HeaderMap,
    /// The form fields.
    pub form: Vec<(String, String)>,
}

impl std::fmt::Debug for ZitadelTokenRequest {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        f.debug_struct("ZitadelTokenRequest")
            .field("endpoint", &self.endpoint.as_str())
            .finish_non_exhaustive()
    }
}

/// Proves the identity of the application at the token endpoint.
#[async_trait]
pub trait ZitadelCredential: Send + Sync {
    /// Adds the proof to the request.
    async fn authenticate(&self, request: ZitadelTokenRequest) -> Result<ZitadelTokenRequest>;

    /// True for an application that proves nothing, which cannot act without a user.
    fn is_public(&self) -> bool {
        false
    }
}

#[async_trait]
impl<T: ZitadelCredential + ?Sized> ZitadelCredential for Arc<T> {
    async fn authenticate(&self, request: ZitadelTokenRequest) -> Result<ZitadelTokenRequest> {
        (**self).authenticate(request).await
    }
    fn is_public(&self) -> bool {
        (**self).is_public()
    }
}

/// An application without a secret.
#[derive(Debug, Clone, Copy, Default)]
pub struct ZitadelPublicCredential;

#[async_trait]
impl ZitadelCredential for ZitadelPublicCredential {
    fn is_public(&self) -> bool {
        true
    }

    async fn authenticate(&self, mut request: ZitadelTokenRequest) -> Result<ZitadelTokenRequest> {
        let id = request.client_id.to_string();
        request.form.push(("client_id".into(), id));
        Ok(request)
    }
}

/// A client secret, sent as HTTP Basic (RFC 6749 section 2.3.1).
#[derive(Debug, Clone)]
pub struct ZitadelSecretCredential {
    secret: ZitadelSecret,
    in_body: bool,
}

impl ZitadelSecretCredential {
    /// Uses this secret.
    pub fn new(secret: ZitadelSecret) -> Self {
        Self {
            secret,
            in_body: false,
        }
    }

    /// Sends the secret in the body instead of the header (`client_secret_post`).
    #[must_use]
    pub fn in_body(mut self) -> Self {
        self.in_body = true;
        self
    }
}

#[async_trait]
impl ZitadelCredential for ZitadelSecretCredential {
    async fn authenticate(&self, mut request: ZitadelTokenRequest) -> Result<ZitadelTokenRequest> {
        if self.in_body {
            request
                .form
                .push(("client_id".into(), request.client_id.to_string()));
            request
                .form
                .push(("client_secret".into(), self.secret.reveal().to_owned()));
            return Ok(request);
        }
        let part = |v: &str| url::form_urlencoded::byte_serialize(v.as_bytes()).collect::<String>();
        let pair = Zeroizing::new(format!(
            "{}:{}",
            part(request.client_id.as_str()),
            part(&self.secret.0)
        ));
        let mut value = http::HeaderValue::from_str(&format!(
            "Basic {}",
            base64::engine::general_purpose::STANDARD.encode(pair.as_bytes())
        ))?;
        value.set_sensitive(true);
        request.headers.insert(http::header::AUTHORIZATION, value);
        Ok(request)
    }
}

/// A signed assertion instead of a secret (RFC 7523, `private_key_jwt`).
/// The only audience is the issuer (RFC 10070).
#[derive(Clone)]
pub struct ZitadelSignedCredential {
    signer: Arc<dyn ZitadelSigner>,
    clock: Arc<dyn ZitadelClock>,
    random: Arc<dyn ZitadelRandom>,
}

impl ZitadelSignedCredential {
    /// Signs with this signer.
    pub fn new(signer: impl ZitadelSigner + 'static) -> Self {
        Self {
            signer: Arc::new(signer),
            clock: Arc::new(ZitadelSystemClock),
            random: Arc::new(ZitadelSystemRandom),
        }
    }

    /// Another time, for tests.
    #[must_use]
    pub fn clock(mut self, clock: Arc<dyn ZitadelClock>) -> Self {
        self.clock = clock;
        self
    }

    /// Another source of random values.
    #[must_use]
    pub fn random(mut self, random: Arc<dyn ZitadelRandom>) -> Self {
        self.random = random;
        self
    }
}

/// The claims of an assertion that lives one minute.
pub(crate) fn assertion_claims(
    clock: &dyn ZitadelClock,
    random: &dyn ZitadelRandom,
    subject: &str,
    audience: &str,
) -> Result<serde_json::Value> {
    let now = crate::port::unix_seconds(clock.now());
    let mut id = [0; 32];
    random.fill(&mut id)?;
    Ok(json!({
        "iss": subject,
        "sub": subject,
        "aud": audience,
        "iat": now,
        "exp": now + 60,
        "jti": crate::jose::encode(&id),
    }))
}

#[async_trait]
impl ZitadelCredential for ZitadelSignedCredential {
    async fn authenticate(&self, mut request: ZitadelTokenRequest) -> Result<ZitadelTokenRequest> {
        let claims = assertion_claims(
            self.clock.as_ref(),
            self.random.as_ref(),
            request.client_id.as_str(),
            request.issuer.as_str(),
        )?;
        let assertion =
            ZitadelJwt::sign(self.signer.as_ref(), json!({"typ": "JWT"}), &claims).await?;
        request.form.extend([
            ("client_id".into(), request.client_id.to_string()),
            (
                "client_assertion_type".into(),
                "urn:ietf:params:oauth:client-assertion-type:jwt-bearer".into(),
            ),
            ("client_assertion".into(), assertion),
        ]);
        Ok(request)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn secret(c: char) -> ZitadelSecret {
        ZitadelSecret::new(c.to_string().repeat(32))
    }

    #[test]
    fn values_sealed_by_the_other_libraries_open() {
        let path = concat!(
            env!("CARGO_MANIFEST_DIR"),
            "/../auth-testdata/vectors/cookie.json"
        );
        let vectors: serde_json::Value =
            serde_json::from_slice(&std::fs::read(path).unwrap()).unwrap();
        let text = |v: &serde_json::Value| v.as_str().unwrap().to_owned();
        let sealer = ZitadelSealer::new(&[ZitadelSecret::new(text(&vectors["secret"]))]).unwrap();
        for case in vectors["cases"].as_array().unwrap() {
            let opened = sealer
                .open(&text(&case["purpose"]), &text(&case["sealed"]))
                .unwrap();
            assert_eq!(opened, text(&case["plaintext"]).into_bytes());
        }
    }

    #[test]
    fn a_sealed_value_opens_only_for_its_purpose() {
        let old = ZitadelSealer::new(&[secret('a')]).unwrap();
        let sealed = old.seal("session", b"data").unwrap();
        let rotated = ZitadelSealer::new(&[secret('b'), secret('a')]).unwrap();
        assert_eq!(rotated.open("session", &sealed).unwrap(), b"data");
        assert!(rotated.open("renewal", &sealed).is_err());
        assert!(
            ZitadelSealer::new(&[secret('b')])
                .unwrap()
                .open("session", &sealed)
                .is_err()
        );
    }

    #[test]
    fn short_secrets_are_refused_and_secrets_are_not_printed() {
        assert!(ZitadelSealer::new(&[ZitadelSecret::new("short")]).is_err());
        assert!(!format!("{:?}", secret('z')).contains("zzz"));
    }

    #[tokio::test]
    async fn the_secret_goes_into_the_basic_header() {
        let request = ZitadelTokenRequest {
            client_id: "my app".parse().unwrap(),
            issuer: "https://issuer.test".parse().unwrap(),
            endpoint: Url::parse("https://issuer.test/token").unwrap(),
            headers: http::HeaderMap::new(),
            form: Vec::new(),
        };
        let done = ZitadelSecretCredential::new(ZitadelSecret::new("s:ecret"))
            .authenticate(request)
            .await
            .unwrap();
        // base64 of "my+app:s%3Aecret"
        assert_eq!(
            done.headers["authorization"],
            "Basic bXkrYXBwOnMlM0FlY3JldA=="
        );
        assert_eq!(done.form.len(), 0);
    }
}
