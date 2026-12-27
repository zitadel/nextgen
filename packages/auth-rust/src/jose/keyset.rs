use super::jose::ZitadelPublicKey;
use crate::failure::{Result, ZitadelAuthError};
use crate::identifier::ZitadelKeyId;
use crate::port::ZitadelServices;
use crate::telemetry::{self, Operation};
use bytes::Bytes;
use serde_json::Value;
use std::sync::Arc;
use std::time::Duration;
use url::Url;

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
    const REFRESH_AFTER: u64 = 10 * 60;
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

    /// Fetches the keys now, so that a start-up check finds a wrong address.
    pub async fn load(&self) -> Result<()> {
        match self.key(None, "").await {
            // No key has an empty algorithm, so only a failed fetch is an error here.
            Ok(_) | Err(ZitadelAuthError::TokenInvalid { .. }) => Ok(()),
            Err(error) => Err(error),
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

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "keyset_test.rs"]
mod tests;
