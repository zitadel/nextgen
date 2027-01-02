use super::jose::ZitadelPublicKey;
use crate::failure::Invalid as _;
use crate::failure::{Result, ZitadelAuthError};
use crate::identifier::ZitadelKeyId;
use crate::metadata::ZitadelDiscovery;
use crate::port::ZitadelServices;
use crate::telemetry::{self, Operation};
use bytes::Bytes;
use serde_json::Value;
use std::sync::{Arc, Mutex, MutexGuard, PoisonError};
use std::time::Duration;
use tokio::sync::watch;
use url::Url;

#[derive(Clone, serde::Serialize, serde::Deserialize)]
struct Stored {
    fetched: u64,
    keys: Vec<Value>,
}

/// The signing keys of a login server: given by hand, or read from its `jwks_uri`.
#[derive(Clone)]
pub struct ZitadelKeySet {
    source: KeySource,
    /// What the clones share. The lock is never held while something waits.
    state: Arc<Mutex<State>>,
}

/// The outcome of a fetch, `None` while it runs.
type Outcome = Option<Result<Arc<Vec<Value>>>>;

#[derive(Default)]
struct State {
    /// The keys of the last own fetch. They stay when the cache fails.
    fetched: Option<Stored>,
    /// The time of the last fetch. It limits how often the server is asked.
    tried: Option<u64>,
    /// The error of the last fetch.
    failed: Option<ZitadelAuthError>,
    /// The one fetch that is under way.
    running: Option<watch::Receiver<Outcome>>,
    /// The keys are those of an old address.
    stale: bool,
}

/// The key set of the `jwks_uri` that the metadata names now.
#[derive(Default)]
pub(crate) struct Keys {
    fixed: Option<ZitadelKeySet>,
    current: Mutex<Option<ZitadelKeySet>>,
}

impl Keys {
    pub(crate) fn new(fixed: Option<ZitadelKeySet>) -> Self {
        Self {
            fixed,
            current: Mutex::default(),
        }
    }

    /// The keys that there are stay in use while the metadata cannot be read, and until a new
    /// address has returned a usable set.
    pub(crate) async fn get(
        &self,
        discovery: &ZitadelDiscovery,
        services: &ZitadelServices,
    ) -> Result<ZitadelKeySet> {
        if let Some(fixed) = &self.fixed {
            return Ok(fixed.clone());
        }
        let url = match discovery.metadata().await {
            Ok(metadata) => metadata.jwks_uri.clone(),
            Err(error) => {
                let current = self.current.lock().unwrap_or_else(PoisonError::into_inner);
                return match &*current {
                    Some(set) if error.code().as_str() == "server_unavailable" => Ok(set.clone()),
                    _ => Err(error),
                };
            }
        };
        let url = url.ok_or_else(|| ZitadelAuthError::server_refused(None, None))?;
        let mut current = self.current.lock().unwrap_or_else(PoisonError::into_inner);
        if let Some(set) = &*current
            && set.is_at(&url)
        {
            return Ok(set.clone());
        }
        let next = ZitadelKeySet::remote(url, services.clone());
        if let Some(old) = &*current {
            next.take_over(old);
        }
        *current = Some(next.clone());
        Ok(next)
    }
}

fn locked(state: &Mutex<State>) -> MutexGuard<'_, State> {
    state.lock().unwrap_or_else(PoisonError::into_inner)
}

/// Ends the fetch also after a panic in a cache or an observer, and when the job never runs.
struct Running(Arc<Mutex<State>>);

impl Drop for Running {
    fn drop(&mut self) {
        locked(&self.0).running = None;
    }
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
            state: Arc::default(),
        }
    }

    /// Keys at an address.
    pub fn remote(url: Url, services: ZitadelServices) -> Self {
        Self {
            source: KeySource::Remote { url, services },
            state: Arc::default(),
        }
    }

    fn is_at(&self, address: &Url) -> bool {
        matches!(&self.source, KeySource::Remote { url, .. } if url == address)
    }

    /// Keeps the keys of an old address, as stale keys, until this one returns a usable set.
    fn take_over(&self, old: &Self) {
        let fetched = locked(&old.state).fetched.clone();
        let mut state = locked(&self.state);
        state.fetched = fetched;
        state.stale = true;
    }

    /// Fetches the keys now, so that a start-up check finds a wrong address.
    pub async fn load(&self) -> Result<()> {
        match self.key(None, "").await {
            // No key has an empty algorithm, so only a failed fetch is an error here.
            Ok(_) | Err(ZitadelAuthError::TokenInvalid { .. }) => Ok(()),
            Err(error) => Err(error),
        }
    }

    /// The key that signed a token with this header. One fetch runs at a time, and it does not
    /// end with the request that started it. A request whose key is known does not wait for
    /// the fetch of another one.
    pub async fn key(&self, key_id: Option<&str>, algorithm: &str) -> Result<ZitadelPublicKey> {
        let found = self.matching(key_id, algorithm).await?;
        found
            .into_iter()
            .next()
            .ok_or_else(|| ZitadelAuthError::token_invalid("unknown key"))
    }

    /// Every key that the header of a token can mean, at least one.
    pub(crate) async fn matching(
        &self,
        key_id: Option<&str>,
        algorithm: &str,
    ) -> Result<Vec<ZitadelPublicKey>> {
        match &self.source {
            KeySource::Fixed(keys) => find(keys, key_id, algorithm),
            KeySource::Remote { url, services } => {
                self.remote_key(url, services, key_id, algorithm).await
            }
        }
    }

    async fn remote_key(
        &self,
        url: &Url,
        services: &ZitadelServices,
        key_id: Option<&str>,
        algorithm: &str,
    ) -> Result<Vec<ZitadelPublicKey>> {
        let cache_key = format!("zitadel:keys:{url}");
        // A failing cache only costs another fetch.
        let shared: Option<Stored> = services
            .cache
            .get(&cache_key)
            .await
            .ok()
            .flatten()
            .and_then(|bytes| serde_json::from_slice::<Stored>(&bytes).ok())
            .filter(|stored| !parse_keys(&stored.keys).is_empty());
        let now = services.unix_now();
        let usable = |stored: &Stored| now.saturating_sub(stored.fetched) < Self::LIFE.as_secs();
        let shared = shared.filter(usable);
        let (stored, found, mut outcome) = {
            let mut state = locked(&self.state);
            // The newer one, so that a cache that keeps old keys does not hide an own fetch.
            let stored = match (shared, state.fetched.clone().filter(usable)) {
                (Some(shared), Some(own)) if own.fetched < shared.fetched => Some(shared),
                (shared, own) => own.or(shared),
            };
            let found = stored.as_ref().map(|stored| {
                let keys = parse_keys(&stored.keys);
                (known(&keys, key_id), find_remote(&keys, key_id, algorithm))
            });
            let fresh = !state.stale
                && stored
                    .as_ref()
                    .is_some_and(|s| now.saturating_sub(s.fetched) < Self::REFRESH_AFTER);
            if let Some((true, Ok(key))) = &found
                && (fresh || state.running.is_some())
            {
                return Ok(key.clone());
            }
            let outcome = if let Some(running) = &state.running {
                running.clone()
            } else {
                // Another server can have filled a shared cache just before the keys changed,
                // so only an own fetch holds back the fetch for an unknown key. Without any
                // key the next request tries again.
                let asked = state
                    .tried
                    .is_some_and(|at| now.saturating_sub(at) < Self::MIN_INTERVAL);
                if asked && let Some(found) = found {
                    // The key can be a new one that the failed fetch would have brought.
                    return match (found, &state.failed) {
                        ((false, _), Some(failed)) => Err(failed.clone()),
                        ((_, found), _) => found,
                    };
                }
                let reason = match &found {
                    None => "start",
                    Some((false, _)) => "unknown_key",
                    Some(_) => "refresh",
                };
                let (sender, receiver) = watch::channel(None);
                state.tried = Some(now);
                state.running = Some(receiver.clone());
                let job = Self::fetch(
                    Running(Arc::clone(&self.state)),
                    url.clone(),
                    services.clone(),
                    reason,
                    sender,
                );
                drop(state);
                services.runtime.spawn(Box::pin(job));
                receiver
            };
            (stored, found, outcome)
        };
        let fetched = outcome
            .wait_for(Option::is_some)
            .await
            .ok()
            .and_then(|outcome| outcome.clone())
            .unwrap_or_else(|| Err(ZitadelAuthError::unavailable()));
        match fetched {
            Ok(keys) => find_remote(&parse_keys(&keys), key_id, algorithm),
            // Old keys keep working while the server is unreachable.
            Err(error) => match (stored, found) {
                (Some(_), Some((true, found))) => found.or(Err(error)),
                _ => Err(error),
            },
        }
    }

    /// Does the one fetch, and tells every request that waits for it.
    async fn fetch(
        running: Running,
        url: Url,
        services: ZitadelServices,
        reason: &'static str,
        sender: watch::Sender<Outcome>,
    ) {
        let mut operation = Operation::new(
            telemetry::SPAN_KEYS_FETCH,
            telemetry::span!(telemetry::SPAN_KEYS_FETCH, zitadel.keys.reason),
        );
        operation.server(url.as_str());
        operation.set(telemetry::ATTRIBUTE_KEYS_REASON, reason);
        let fetched = operation.run(fetch_keys(&url, &services)).await;
        operation.end(&fetched);
        let fetched = match fetched {
            Ok(keys) => {
                let stored = Stored {
                    fetched: services.unix_now(),
                    keys,
                };
                let value = serde_json::to_vec(&stored).unwrap_or_default();
                let keys = Arc::new(stored.keys.clone());
                {
                    let mut state = locked(&running.0);
                    state.fetched = Some(stored);
                    state.failed = None;
                    state.stale = false;
                }
                let cache_key = format!("zitadel:keys:{url}");
                let put = services.cache.put(&cache_key, value.into(), Self::LIFE);
                if let Err(error) = put.await {
                    tracing::warn!(code = %error.code(), "the keys were not cached");
                }
                Ok(keys)
            }
            Err(error) => {
                locked(&running.0).failed = Some(error.clone());
                Err(error)
            }
        };
        drop(running);
        let _ = sender.send(Some(fetched));
    }
}

fn parse_keys(keys: &[Value]) -> Vec<ZitadelPublicKey> {
    keys.iter()
        .filter(|jwk| jwk.get("use").and_then(Value::as_str) != Some("enc"))
        .filter(|jwk| {
            jwk.get("key_ops").is_none_or(|ops| {
                ops.as_array()
                    .is_some_and(|ops| ops.iter().any(|op| op == "verify"))
            })
        })
        .filter_map(|jwk| ZitadelPublicKey::from_jwk(jwk).ok())
        .collect()
}

fn find(
    keys: &[ZitadelPublicKey],
    key_id: Option<&str>,
    algorithm: &str,
) -> Result<Vec<ZitadelPublicKey>> {
    let matching: Vec<_> = keys
        .iter()
        .filter(|key| {
            key.allows(algorithm)
                && key_id.is_none_or(|kid| key.key_id().is_none_or(|own| own.as_str() == kid))
        })
        .cloned()
        .collect();
    if matching.is_empty() {
        return Err(ZitadelAuthError::token_invalid("unknown key"));
    }
    Ok(matching)
}

/// The keys of a server. A set without a usable key is an outage.
fn find_remote(
    keys: &[ZitadelPublicKey],
    key_id: Option<&str>,
    algorithm: &str,
) -> Result<Vec<ZitadelPublicKey>> {
    if keys.is_empty() {
        return Err(ZitadelAuthError::unavailable());
    }
    find(keys, key_id, algorithm)
}

/// False for a key ID that no key names, which the server is then asked for.
fn known(keys: &[ZitadelPublicKey], key_id: Option<&str>) -> bool {
    key_id.is_none_or(|kid| {
        keys.iter()
            .any(|key| key.key_id().map(ZitadelKeyId::as_str) == Some(kid))
    })
}

async fn fetch_keys(url: &Url, services: &ZitadelServices) -> Result<Vec<Value>> {
    #[derive(serde::Deserialize)]
    struct Jwks {
        keys: Vec<Value>,
    }
    let request = http::Request::get(url.as_str())
        .header(http::header::ACCEPT, "application/json")
        .body(Bytes::new())
        .invalid("http")?;
    let response = services.send(request).await?;
    if !response.status().is_success() {
        return Err(ZitadelAuthError::unavailable());
    }
    let keys = serde_json::from_slice::<Jwks>(response.body())
        .map_err(ZitadelAuthError::server_unavailable)?
        .keys;
    if parse_keys(&keys).is_empty() {
        return Err(ZitadelAuthError::unavailable());
    }
    Ok(keys)
}

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "keyset_test.rs"]
mod tests;
