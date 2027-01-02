use super::token::ZitadelSecret;
use crate::failure::{Result, ZitadelAuthError};
use crate::port::{ZitadelRandom, ZitadelSystemRandom};
use aes_gcm::Aes256Gcm;
use aes_gcm::aead::{Aead, KeyInit, Payload};
use sha2::Sha256;
use std::sync::Arc;
use zeroize::Zeroizing;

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

#[cfg(test)]
#[path = "sealer_test.rs"]
mod tests;
