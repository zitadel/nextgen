use crate::credential::ZitadelSecret;
use crate::failure::{Result, ZitadelAuthError};
use crate::jose::{
    ZitadelAlgorithm, ZitadelDecrypter, ZitadelJwt, ZitadelKeySet, ZitadelStandardAlgorithms,
};
use crate::port::{BoxError, ZitadelClock, ZitadelMemoryCache, read_limited};
use crate::proof::ZitadelReplayGuard;
use bytes::Bytes;
use hmac::{Hmac, KeyInit, Mac};
use sha2::Sha256;
use std::sync::Arc;
use std::time::Duration;

/// The clock difference that the times of an encrypted token can have.
const LEEWAY: u64 = 60;

/// The header of the signature.
pub const SIGNATURE_HEADER: &str = "ZITADEL-Signature";

/// Checks the header `ZITADEL-Signature: t=<seconds>,v1=<hex>`.
#[derive(Clone)]
pub struct ZitadelWebhookVerifier {
    key: ZitadelSecret,
    clock: Arc<dyn ZitadelClock>,
    tolerance: Duration,
    body_limit: usize,
    replay: Option<ZitadelReplayGuard>,
    decrypter: Option<(Arc<dyn ZitadelDecrypter>, ZitadelKeySet)>,
    algorithms: Vec<Arc<dyn ZitadelAlgorithm>>,
}

impl ZitadelWebhookVerifier {
    /// `key` is the signing key of the Actions target.
    pub fn new(key: ZitadelSecret, clock: Arc<dyn ZitadelClock>) -> Self {
        Self {
            key,
            replay: Some(ZitadelReplayGuard::new(Arc::new(ZitadelMemoryCache::new(
                clock.clone(),
            )))),
            clock,
            tolerance: Duration::from_mins(5),
            body_limit: 1024 * 1024,
            decrypter: None,
            algorithms: ZitadelStandardAlgorithms::all(),
        }
    }

    /// The oldest accepted call.
    #[must_use]
    pub fn tolerance(mut self, tolerance: Duration) -> Self {
        self.tolerance = tolerance;
        self
    }

    /// The largest body that is read.
    #[must_use]
    pub fn body_limit(mut self, bytes: usize) -> Self {
        self.body_limit = bytes;
        self
    }

    /// Another place for the received calls, to share them between servers. The default is the
    /// memory of this process.
    #[must_use]
    pub fn replay_guard(mut self, replay: ZitadelReplayGuard) -> Self {
        self.replay = Some(replay);
        self
    }

    /// Accepts a second delivery of the same signed call.
    #[must_use]
    pub fn without_replay_guard(mut self) -> Self {
        self.replay = None;
        self
    }

    /// Opens encrypted bodies, and refuses a body that is not encrypted. `keys` are the keys of the issuer, which signed the content.
    #[must_use]
    pub fn decrypter(
        mut self,
        decrypter: impl ZitadelDecrypter + 'static,
        keys: ZitadelKeySet,
    ) -> Self {
        self.decrypter = Some((Arc::new(decrypter), keys));
        self
    }

    /// Returns the checked body.
    pub async fn verify<B>(&self, request: http::Request<B>) -> Result<Bytes>
    where
        B: http_body::Body<Data = Bytes> + Send + 'static,
        B::Error: Into<BoxError>,
    {
        // Anybody can sign with an empty key.
        if self.key.reveal().is_empty() {
            return Err(ZitadelAuthError::config_invalid("signing_key"));
        }
        let (parts, body) = request.into_parts();
        let header = parts
            .headers
            .get(SIGNATURE_HEADER)
            .and_then(|v| v.to_str().ok())
            .ok_or_else(ZitadelAuthError::webhook_invalid)?;
        let body = read_limited(body, self.body_limit)
            .await
            .map_err(|_| ZitadelAuthError::webhook_invalid())?;
        let fields = || header.split(',').filter_map(|f| f.trim().split_once('='));
        let (time, signed_at) = fields()
            .find(|(n, _)| *n == "t")
            .and_then(|(_, v)| Some((v, v.parse::<u64>().ok()?)))
            .ok_or_else(ZitadelAuthError::webhook_invalid)?;
        let mut mac = Hmac::<Sha256>::new_from_slice(self.key.reveal().as_bytes())
            .map_err(|_| ZitadelAuthError::config_invalid("signing_key"))?;
        mac.update(time.as_bytes());
        mac.update(b".");
        mac.update(&body);
        let matches = fields()
            .filter(|(n, _)| *n == "v1")
            .filter_map(|(_, v)| from_hex(v))
            .any(|signature| mac.clone().verify_slice(&signature).is_ok());
        let now = crate::port::unix_seconds(self.clock.now());
        let tolerance = self.tolerance.as_secs();
        if !matches || now.abs_diff(signed_at) > tolerance {
            return Err(ZitadelAuthError::webhook_invalid());
        }
        if let Some(replay) = &self.replay {
            replay
                .first_use(
                    "webhook",
                    // Not the header: a changed header must not allow a second delivery.
                    &replay_value(time, &body),
                    // One second more than the window, which includes both ends in whole seconds.
                    self.tolerance * 2 + Duration::from_secs(1),
                )
                .await
                .map_err(|error| match error {
                    ZitadelAuthError::ProofRepeated => ZitadelAuthError::webhook_invalid(),
                    other => other,
                })?;
        }
        // With a decrypter only an encrypted body passes, so that nobody can leave the
        // encryption away.
        if self.decrypter.is_some() {
            return self.open(&body).await;
        }
        if serde_json::from_slice::<serde::de::IgnoredAny>(&body).is_ok() {
            return Ok(body);
        }
        Err(ZitadelAuthError::webhook_invalid())
    }

    /// The content of an encrypted body. The reason of a failure is never shown.
    async fn open(&self, body: &[u8]) -> Result<Bytes> {
        let (decrypter, keys) = self
            .decrypter
            .as_ref()
            .ok_or_else(ZitadelAuthError::webhook_invalid)?;
        let invalid = |_| ZitadelAuthError::webhook_invalid();
        // White space around the body is not part of a compact token.
        if body.trim_ascii().len() != body.len() {
            return Err(ZitadelAuthError::webhook_invalid());
        }
        let plain = decrypter.decrypt(body).await.map_err(invalid)?;
        let jwt = ZitadelJwt::parse(&String::from_utf8_lossy(&plain)).map_err(invalid)?;
        jwt.accepted(&self.algorithms).map_err(invalid)?;
        let key = keys
            .matching(jwt.header("kid"), jwt.header("alg").unwrap_or_default())
            .await
            // Keys that cannot be read are an outage, not a wrong call.
            .map_err(|error| match error {
                ZitadelAuthError::TokenInvalid { .. } => ZitadelAuthError::webhook_invalid(),
                other => other,
            })?;
        let claims = jwt.verify_any(&key, &self.algorithms).map_err(invalid)?;
        let now = crate::port::unix_seconds(self.clock.now());
        claims.check_present_time(now, LEEWAY).map_err(invalid)?;
        serde_json::to_vec(claims.as_map())
            .map(Bytes::from)
            .map_err(|_| ZitadelAuthError::webhook_invalid())
    }
}

/// What a second delivery of a call has in common with the first: the signed data. The header is
/// not signed as a whole, so it is no part of it.
fn replay_value(time: &str, body: &[u8]) -> String {
    let signed = [time.as_bytes(), b".", body].concat();
    crate::jose::encode(&crate::jose::sha256(&signed))
}

fn from_hex(text: &str) -> Option<Vec<u8>> {
    if !text.len().is_multiple_of(2) || !text.bytes().all(|b| b.is_ascii_hexdigit()) {
        return None;
    }
    (0..text.len())
        .step_by(2)
        .map(|i| u8::from_str_radix(&text[i..i + 2], 16).ok())
        .collect()
}

#[cfg(test)]
#[path = "webhook_test.rs"]
mod tests;
