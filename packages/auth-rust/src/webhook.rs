//! Makes sure that a webhook call comes from ZITADEL Actions.

use std::sync::Arc;
use std::time::Duration;

use bytes::Bytes;
use hmac::{Hmac, KeyInit, Mac};
use sha2::Sha256;

use crate::credential::ZitadelSecret;
use crate::failure::{Result, ZitadelAuthError};
use crate::jose::{
    ZitadelAlgorithm, ZitadelDecrypter, ZitadelJwt, ZitadelKeySet, ZitadelStandardAlgorithms,
};
use crate::port::{BoxError, ZitadelClock, read_limited};
use crate::proof::ZitadelReplayGuard;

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
            replay: None,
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

    /// Shares the received calls between servers.
    #[must_use]
    pub fn replay_guard(mut self, replay: ZitadelReplayGuard) -> Self {
        self.replay = Some(replay);
        self
    }

    /// Opens encrypted bodies. `keys` are the keys of the issuer, which signed the content.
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
                    self.tolerance * 2,
                )
                .await
                .map_err(|error| match error {
                    ZitadelAuthError::ProofRepeated => ZitadelAuthError::webhook_invalid(),
                    other => other,
                })?;
        }
        // A body that is not JSON is an encrypted one, when the settings have a decrypter.
        if serde_json::from_slice::<serde::de::IgnoredAny>(&body).is_ok() {
            return Ok(body);
        }
        self.open(&body).await
    }

    /// The content of an encrypted body. The reason of a failure is never shown.
    async fn open(&self, body: &[u8]) -> Result<Bytes> {
        let (decrypter, keys) = self
            .decrypter
            .as_ref()
            .ok_or_else(ZitadelAuthError::webhook_invalid)?;
        let content = async {
            let plain = decrypter.decrypt(body.trim_ascii()).await?;
            let jwt = ZitadelJwt::parse(&String::from_utf8_lossy(&plain))?;
            let key = keys
                .key(jwt.header("kid"), jwt.header("alg").unwrap_or_default())
                .await?;
            let claims = jwt.verify(&key, &self.algorithms)?;
            serde_json::to_vec(claims.as_map()).map_err(|_| ZitadelAuthError::webhook_invalid())
        };
        content
            .await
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
mod tests {
    use super::*;
    use crate::testkit::ZitadelFixedClock;
    use http_body_util::Full;
    use std::fmt::Write as _;

    fn request(time: u64, body: &str, key: &str) -> http::Request<Full<Bytes>> {
        let mut mac = Hmac::<Sha256>::new_from_slice(key.as_bytes()).unwrap();
        mac.update(format!("{time}.{body}").as_bytes());
        let mut hex = String::new();
        for byte in mac.finalize().into_bytes() {
            let _ = write!(hex, "{byte:02x}");
        }
        http::Request::post("/hook")
            .header("zitadel-signature", format!("t={time},v1={hex}"))
            .body(Full::new(Bytes::from(body.to_owned())))
            .unwrap()
    }

    #[tokio::test]
    async fn a_signed_and_recent_call_is_accepted_once() {
        let clock = Arc::new(ZitadelFixedClock::at(1000));
        let verifier = ZitadelWebhookVerifier::new(ZitadelSecret::new("k"), clock).replay_guard(
            ZitadelReplayGuard::new(Arc::new(crate::port::ZitadelMemoryCache::default())),
        );
        let body = verifier.verify(request(1000, "{}", "k")).await.unwrap();
        assert_eq!(body, "{}");
        for bad in [
            request(1000, "{}", "k"),
            request(1000, "{}", "other"),
            request(699, "{}", "k"),
        ] {
            assert!(matches!(
                verifier.verify(bad).await,
                Err(ZitadelAuthError::WebhookInvalid)
            ));
        }
    }

    #[tokio::test]
    async fn a_changed_header_does_not_allow_a_second_delivery() {
        let clock = Arc::new(ZitadelFixedClock::at(1000));
        let verifier = ZitadelWebhookVerifier::new(ZitadelSecret::new("k"), clock).replay_guard(
            ZitadelReplayGuard::new(Arc::new(crate::port::ZitadelMemoryCache::default())),
        );
        verifier.verify(request(1000, "{}", "k")).await.unwrap();
        let mut again = request(1000, "{}", "k");
        let changed = format!(
            "{},v1=00",
            again.headers()["zitadel-signature"].to_str().unwrap()
        );
        again
            .headers_mut()
            .insert("zitadel-signature", changed.parse().unwrap());
        assert!(verifier.verify(again).await.is_err());
    }

    #[tokio::test]
    async fn the_shared_calls_hold() {
        let vectors = crate::vectors::load("webhook.json");
        let clock = Arc::new(ZitadelFixedClock::at(vectors["now"].as_u64().unwrap()));
        let secret = vectors["secret"].as_str().unwrap();
        let name = vectors["headerName"].as_str().unwrap();
        for case in vectors["cases"].as_array().unwrap() {
            let verifier = ZitadelWebhookVerifier::new(ZitadelSecret::new(secret), clock.clone())
                .tolerance(std::time::Duration::from_secs(
                    vectors["toleranceSeconds"].as_u64().unwrap(),
                ));
            let request = http::Request::post("/hook")
                .header(name, case["header"].as_str().unwrap())
                .body(Full::new(Bytes::from(
                    case["body"].as_str().unwrap().to_owned(),
                )))
                .unwrap();
            let valid = verifier.verify(request).await.is_ok();
            assert_eq!(Some(valid), case["valid"].as_bool(), "{}", case["name"]);
        }
    }

    #[test]
    fn the_replay_value_is_the_hash_of_the_signed_data() {
        assert_eq!(
            replay_value("1", b"a"),
            crate::jose::encode(&crate::jose::sha256(b"1.a"))
        );
    }
}
