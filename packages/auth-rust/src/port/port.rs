#[cfg(feature = "reqwest")]
use crate::failure::Invalid as _;
use crate::failure::{Result, ZitadelAuthError};
use async_trait::async_trait;
use bytes::Bytes;
use http_body_util::{BodyExt, combinators::UnsyncBoxBody};
use std::collections::{HashMap, HashSet};
use std::future::Future;
use std::net::IpAddr;
use std::pin::Pin;
use std::sync::{Arc, Mutex, PoisonError};
use std::task::{Context, Poll};
use std::time::{Duration, SystemTime, UNIX_EPOCH};

/// A boxed error of a body.
pub type BoxError = Box<dyn std::error::Error + Send + Sync>;

/// The address that the MCP client checked, as an extension of the request. A HTTP client of the
/// application connects to it, so that a second name lookup cannot give another address.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct ZitadelPinnedAddress(pub IpAddr);

/// Sends one request. It must not follow redirects.
#[async_trait]
pub trait ZitadelHttpClient: Send + Sync {
    /// Sends the request and reads the whole answer.
    async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>>;
}

/// Who a key counts against, and how many keys that owner can hold.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ZitadelQuota {
    /// Who the key counts against.
    pub owner: String,
    /// The most unexpired keys of the owner.
    pub limit: usize,
}

/// What [`ZitadelCache::add_within_limit`] did.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum ZitadelAddOutcome {
    /// The key is stored now.
    Added,
    /// The key was already there.
    Present,
    /// The owner holds as many keys as the limit allows.
    OverLimit,
}

/// Keeps values for a limited time.
#[async_trait]
pub trait ZitadelCache: Send + Sync {
    /// The value, if it is still alive.
    async fn get(&self, key: &str) -> Result<Option<Bytes>>;
    /// Stores a value for `life`.
    async fn put(&self, key: &str, value: Bytes, life: Duration) -> Result<()>;
    /// Stores a marker. False when the key already exists.
    async fn add_if_absent(&self, key: &str, life: Duration) -> Result<bool>;
    /// Adds the key if it is absent and its owner holds fewer unexpired keys than the limit.
    /// The checks and the add are one atomic step over all servers that share the cache. A
    /// key that is present answers [`ZitadelAddOutcome::Present`], also at the limit. An
    /// unexpired key is never removed to make room.
    async fn add_within_limit(
        &self,
        key: &str,
        life: Duration,
        quota: &ZitadelQuota,
    ) -> Result<ZitadelAddOutcome>;
}

/// Lets one worker at a time do a job.
#[async_trait]
pub trait ZitadelLocker: Send + Sync {
    /// Waits at most `wait`, and holds the lock at most `lease`.
    async fn lock(
        &self,
        key: &str,
        lease: Duration,
        wait: Duration,
    ) -> Result<Box<dyn ZitadelLease>>;
}

/// A held lock.
#[async_trait]
pub trait ZitadelLease: Send + Sync {
    /// False when the lease has run out.
    fn is_held(&self) -> bool;
    /// Gives the lock back.
    async fn release(self: Box<Self>);
}

/// Runs background work and waits.
pub trait ZitadelRuntime: Send + Sync {
    /// Runs the job to its end, also when the caller goes away.
    fn spawn(&self, job: Pin<Box<dyn Future<Output = ()> + Send + 'static>>);
    /// Completes after the duration.
    fn sleep(&self, duration: Duration) -> Pin<Box<dyn Future<Output = ()> + Send + 'static>>;
}

/// The time for every expiry check.
pub trait ZitadelClock: Send + Sync {
    /// The current time.
    fn now(&self) -> SystemTime;
}

/// A crypto-safe source of random bytes.
pub trait ZitadelRandom: Send + Sync {
    /// Fills the buffer.
    fn fill(&self, bytes: &mut [u8]) -> Result<()>;
}

macro_rules! forward {
    ($trait_name:ident, $($pointer:ident),*) => {$(
        #[async_trait]
        impl<T: $trait_name + ?Sized> $trait_name for $pointer<T> {
            async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
                (**self).send(request).await
            }
        }
    )*};
}

forward!(ZitadelHttpClient, Arc, Box);

macro_rules! forward_parts {
    ($($pointer:ident),*) => {$(
        #[async_trait]
        impl<T: ZitadelCache + ?Sized> ZitadelCache for $pointer<T> {
            async fn get(&self, key: &str) -> Result<Option<Bytes>> {
                (**self).get(key).await
            }
            async fn put(&self, key: &str, value: Bytes, life: Duration) -> Result<()> {
                (**self).put(key, value, life).await
            }
            async fn add_if_absent(&self, key: &str, life: Duration) -> Result<bool> {
                (**self).add_if_absent(key, life).await
            }
            async fn add_within_limit(
                &self,
                key: &str,
                life: Duration,
                quota: &ZitadelQuota,
            ) -> Result<ZitadelAddOutcome> {
                (**self).add_within_limit(key, life, quota).await
            }
        }

        #[async_trait]
        impl<T: ZitadelLocker + ?Sized> ZitadelLocker for $pointer<T> {
            async fn lock(
                &self,
                key: &str,
                lease: Duration,
                wait: Duration,
            ) -> Result<Box<dyn ZitadelLease>> {
                (**self).lock(key, lease, wait).await
            }
        }

        impl<T: ZitadelRuntime + ?Sized> ZitadelRuntime for $pointer<T> {
            fn spawn(&self, job: Pin<Box<dyn Future<Output = ()> + Send + 'static>>) {
                (**self).spawn(job);
            }
            fn sleep(&self, duration: Duration) -> Pin<Box<dyn Future<Output = ()> + Send + 'static>> {
                (**self).sleep(duration)
            }
        }

        impl<T: ZitadelClock + ?Sized> ZitadelClock for $pointer<T> {
            fn now(&self) -> SystemTime {
                (**self).now()
            }
        }

        impl<T: ZitadelRandom + ?Sized> ZitadelRandom for $pointer<T> {
            fn fill(&self, bytes: &mut [u8]) -> Result<()> {
                (**self).fill(bytes)
            }
        }
    )*};
}

forward_parts!(Arc, Box);

/// The resolved parts that every area shares.
#[derive(Clone)]
#[non_exhaustive]
pub struct ZitadelServices {
    /// The transport.
    pub http_client: Arc<dyn ZitadelHttpClient>,
    /// The time.
    pub clock: Arc<dyn ZitadelClock>,
    /// Random values.
    pub random: Arc<dyn ZitadelRandom>,
    /// The cache.
    pub cache: Arc<dyn ZitadelCache>,
    /// The locker.
    pub locker: Arc<dyn ZitadelLocker>,
    /// Background work.
    pub runtime: Arc<dyn ZitadelRuntime>,
    /// The time limit of each call.
    pub timeout: Duration,
}

impl ZitadelServices {
    /// Sends a request with the time limit.
    pub(crate) async fn send(
        &self,
        request: http::Request<Bytes>,
    ) -> Result<http::Response<Bytes>> {
        let call = self.http_client.send(request);
        self.limit(call).await?
    }

    /// Runs a future with the time limit. A timeout is `server_unavailable`.
    pub(crate) async fn limit<F: Future>(&self, future: F) -> Result<F::Output> {
        within(self.runtime.as_ref(), self.timeout, future).await
    }

    /// The current time in seconds since 1970.
    pub(crate) fn unix_now(&self) -> u64 {
        unix_seconds(self.clock.now())
    }

    /// Random bytes.
    pub(crate) fn random_bytes<const N: usize>(&self) -> Result<[u8; N]> {
        let mut bytes = [0; N];
        self.random.fill(&mut bytes)?;
        Ok(bytes)
    }

    /// A random URL-safe value with 256 bits.
    pub(crate) fn random_token(&self) -> Result<String> {
        Ok(crate::jose::encode(&self.random_bytes::<32>()?))
    }
}

/// Runs a future with a time limit. A timeout is `server_unavailable`.
pub(crate) async fn within<F: Future>(
    runtime: &dyn ZitadelRuntime,
    timeout: Duration,
    future: F,
) -> Result<F::Output> {
    let mut future = std::pin::pin!(future);
    let mut sleep = runtime.sleep(timeout);
    std::future::poll_fn(|cx| {
        if let Poll::Ready(value) = future.as_mut().poll(cx) {
            return Poll::Ready(Ok(value));
        }
        sleep
            .as_mut()
            .poll(cx)
            .map(|()| Err(ZitadelAuthError::unavailable()))
    })
    .await
}

/// Seconds since 1970, zero for earlier times.
pub(crate) fn unix_seconds(time: SystemTime) -> u64 {
    time.duration_since(UNIX_EPOCH).map_or(0, |d| d.as_secs())
}

/// The system time.
#[derive(Debug, Clone, Copy, Default)]
pub struct ZitadelSystemClock;

impl ZitadelClock for ZitadelSystemClock {
    fn now(&self) -> SystemTime {
        SystemTime::now()
    }
}

/// The secure random source of the system.
#[derive(Debug, Clone, Copy, Default)]
pub struct ZitadelSystemRandom;

impl ZitadelRandom for ZitadelSystemRandom {
    fn fill(&self, bytes: &mut [u8]) -> Result<()> {
        getrandom::fill(bytes).map_err(|_| ZitadelAuthError::config_invalid("random"))
    }
}

/// A runtime on Tokio. Its calls must happen inside a Tokio runtime.
#[cfg(feature = "tokio")]
#[derive(Debug, Clone, Copy, Default)]
pub struct ZitadelTokioRuntime;

#[cfg(feature = "tokio")]
impl ZitadelRuntime for ZitadelTokioRuntime {
    fn spawn(&self, job: Pin<Box<dyn Future<Output = ()> + Send + 'static>>) {
        drop(tokio::spawn(job));
    }

    fn sleep(&self, duration: Duration) -> Pin<Box<dyn Future<Output = ()> + Send + 'static>> {
        Box::pin(tokio::time::sleep(duration))
    }
}

/// A cache in the memory of this process. Keep its size well above the limit of one owner.
#[derive(Clone)]
pub struct ZitadelMemoryCache {
    clock: Arc<dyn ZitadelClock>,
    store: Arc<Mutex<Store>>,
    max_entries: usize,
}

struct Entry {
    value: Bytes,
    until: SystemTime,
    owner: Option<String>,
}

/// The keys of one owner, and the earliest time at which one of them can expire.
struct Owned {
    keys: HashSet<String>,
    soonest: SystemTime,
}

#[derive(Default)]
struct Store {
    entries: HashMap<String, Entry>,
    owners: HashMap<String, Owned>,
}

impl Store {
    fn live(&self, key: &str, now: SystemTime) -> Option<&Entry> {
        self.entries.get(key).filter(|entry| entry.until > now)
    }

    /// Drops an entry, also from the keys of its owner.
    fn remove(&mut self, key: &str) {
        let Some(owner) = self.entries.remove(key).and_then(|entry| entry.owner) else {
            return;
        };
        if let Some(owned) = self.owners.get_mut(&owner) {
            owned.keys.remove(key);
            if owned.keys.is_empty() {
                self.owners.remove(&owner);
            }
        }
    }

    /// The unexpired keys of the owner. They are read one by one only when the limit is
    /// reached and one of them can have expired.
    fn held(&mut self, quota: &ZitadelQuota, now: SystemTime) -> usize {
        let Some(owned) = self.owners.get(&quota.owner) else {
            return 0;
        };
        if owned.keys.len() >= quota.limit && owned.soonest <= now {
            let (expired, live): (Vec<String>, Vec<String>) = owned
                .keys
                .iter()
                .cloned()
                .partition(|key| self.live(key, now).is_none());
            let soonest = live
                .iter()
                .filter_map(|key| self.entries.get(key))
                .map(|entry| entry.until)
                .min();
            for key in expired {
                self.remove(&key);
            }
            if let (Some(owned), Some(soonest)) = (self.owners.get_mut(&quota.owner), soonest) {
                owned.soonest = soonest;
            }
        }
        self.owners
            .get(&quota.owner)
            .map_or(0, |owned| owned.keys.len())
    }

    /// A full cache of live entries refuses new ones, so that a replay check fails closed.
    fn insert(&mut self, key: &str, entry: Entry, now: SystemTime, max: usize) -> Result<()> {
        if !self.entries.contains_key(key) && self.entries.len() >= max {
            let expired: Vec<String> = self
                .entries
                .iter()
                .filter(|(_, entry)| entry.until <= now)
                .map(|(key, _)| key.clone())
                .collect();
            for key in expired {
                self.remove(&key);
            }
            if self.entries.len() >= max {
                return Err(ZitadelAuthError::store_unavailable(std::io::Error::other(
                    "the cache is full",
                )));
            }
        }
        self.remove(key);
        if let Some(owner) = &entry.owner {
            let owned = self.owners.entry(owner.clone()).or_insert_with(|| Owned {
                keys: HashSet::new(),
                soonest: entry.until,
            });
            owned.keys.insert(key.to_owned());
            owned.soonest = owned.soonest.min(entry.until);
        }
        self.entries.insert(key.to_owned(), entry);
        Ok(())
    }
}

impl Default for ZitadelMemoryCache {
    fn default() -> Self {
        Self::new(ZitadelSystemClock)
    }
}

impl ZitadelMemoryCache {
    /// The size limit of a cache.
    pub const DEFAULT_MAX_ENTRIES: usize = 100_000;

    /// A cache that reads the time from `clock`.
    pub fn new(clock: impl ZitadelClock + 'static) -> Self {
        Self {
            clock: Arc::new(clock),
            store: Arc::default(),
            max_entries: Self::DEFAULT_MAX_ENTRIES,
        }
    }

    /// Another size limit.
    #[must_use]
    pub fn max_entries(mut self, max_entries: usize) -> Self {
        self.max_entries = max_entries;
        self
    }

    fn with<R>(&self, job: impl FnOnce(&mut Store, SystemTime) -> R) -> R {
        let now = self.clock.now();
        let mut store = self.store.lock().unwrap_or_else(PoisonError::into_inner);
        job(&mut store, now)
    }
}

#[async_trait]
impl ZitadelCache for ZitadelMemoryCache {
    async fn get(&self, key: &str) -> Result<Option<Bytes>> {
        Ok(self.with(|store, now| store.live(key, now).map(|entry| entry.value.clone())))
    }

    async fn put(&self, key: &str, value: Bytes, life: Duration) -> Result<()> {
        self.with(|store, now| {
            let entry = Entry {
                value,
                until: now + life,
                owner: None,
            };
            store.insert(key, entry, now, self.max_entries)
        })
    }

    async fn add_if_absent(&self, key: &str, life: Duration) -> Result<bool> {
        self.with(|store, now| {
            if store.live(key, now).is_some() {
                return Ok(false);
            }
            let entry = Entry {
                value: Bytes::new(),
                until: now + life,
                owner: None,
            };
            store.insert(key, entry, now, self.max_entries)?;
            Ok(true)
        })
    }

    async fn add_within_limit(
        &self,
        key: &str,
        life: Duration,
        quota: &ZitadelQuota,
    ) -> Result<ZitadelAddOutcome> {
        self.with(|store, now| {
            if store.live(key, now).is_some() {
                return Ok(ZitadelAddOutcome::Present);
            }
            if store.held(quota, now) >= quota.limit {
                return Ok(ZitadelAddOutcome::OverLimit);
            }
            let entry = Entry {
                value: Bytes::new(),
                until: now + life,
                owner: Some(quota.owner.clone()),
            };
            store.insert(key, entry, now, self.max_entries)?;
            Ok(ZitadelAddOutcome::Added)
        })
    }
}

type Held = Arc<Mutex<HashSet<String>>>;

/// Locks in the memory of this process.
#[derive(Clone)]
pub struct ZitadelMemoryLocker {
    runtime: Arc<dyn ZitadelRuntime>,
    clock: Arc<dyn ZitadelClock>,
    locks: Arc<Mutex<HashMap<String, Arc<tokio::sync::Mutex<()>>>>>,
    held: Held,
}

struct MemoryLease {
    _guard: tokio::sync::OwnedMutexGuard<()>,
    clock: Arc<dyn ZitadelClock>,
    until: SystemTime,
    key: String,
    held: Held,
}

impl ZitadelMemoryLocker {
    /// A locker that waits with `runtime`.
    pub fn new(runtime: impl ZitadelRuntime + 'static, clock: impl ZitadelClock + 'static) -> Self {
        Self {
            runtime: Arc::new(runtime),
            clock: Arc::new(clock),
            locks: Arc::default(),
            held: Arc::default(),
        }
    }
}

impl Drop for MemoryLease {
    fn drop(&mut self) {
        self.held
            .lock()
            .unwrap_or_else(PoisonError::into_inner)
            .remove(&self.key);
    }
}

#[async_trait]
impl ZitadelLocker for ZitadelMemoryLocker {
    async fn lock(
        &self,
        key: &str,
        lease: Duration,
        wait: Duration,
    ) -> Result<Box<dyn ZitadelLease>> {
        let lock = {
            let mut locks = self.locks.lock().unwrap_or_else(PoisonError::into_inner);
            locks.retain(|_, lock| Arc::strong_count(lock) > 1);
            Arc::clone(locks.entry(key.to_owned()).or_default())
        };
        let mut acquire = std::pin::pin!(lock.lock_owned());
        let mut sleep = self.runtime.sleep(wait);
        let guard = std::future::poll_fn(|cx| {
            if let Poll::Ready(guard) = acquire.as_mut().poll(cx) {
                return Poll::Ready(Ok(guard));
            }
            sleep
                .as_mut()
                .poll(cx)
                .map(|()| Err(ZitadelAuthError::TryAgain))
        })
        .await?;
        self.held
            .lock()
            .unwrap_or_else(PoisonError::into_inner)
            .insert(key.to_owned());
        Ok(Box::new(MemoryLease {
            _guard: guard,
            clock: Arc::clone(&self.clock),
            until: self.clock.now() + lease,
            key: key.to_owned(),
            held: Arc::clone(&self.held),
        }))
    }
}

#[async_trait]
impl ZitadelLease for MemoryLease {
    fn is_held(&self) -> bool {
        self.clock.now() < self.until
    }

    async fn release(self: Box<Self>) {
        drop(self);
    }
}

/// The body of every server-side answer: buffered, or a wrapped stream.
pub struct ZitadelBody {
    inner: UnsyncBoxBody<Bytes, BoxError>,
}

impl ZitadelBody {
    /// Wraps any body.
    pub fn new<B>(body: B) -> Self
    where
        B: http_body::Body<Data = Bytes> + Send + 'static,
        B::Error: Into<BoxError>,
    {
        Self {
            inner: body.map_err(Into::into).boxed_unsync(),
        }
    }

    /// An empty body.
    pub fn empty() -> Self {
        Self::from(Bytes::new())
    }
}

impl From<Bytes> for ZitadelBody {
    fn from(bytes: Bytes) -> Self {
        Self::new(http_body_util::Full::new(bytes))
    }
}

impl http_body::Body for ZitadelBody {
    type Data = Bytes;
    type Error = BoxError;

    fn poll_frame(
        mut self: Pin<&mut Self>,
        cx: &mut Context<'_>,
    ) -> Poll<Option<std::result::Result<http_body::Frame<Bytes>, Self::Error>>> {
        Pin::new(&mut self.inner).poll_frame(cx)
    }

    fn is_end_stream(&self) -> bool {
        self.inner.is_end_stream()
    }

    fn size_hint(&self) -> http_body::SizeHint {
        self.inner.size_hint()
    }
}

/// Reads an untrusted body with a limit.
pub(crate) async fn read_limited<B>(body: B, limit: usize) -> Result<Bytes>
where
    B: http_body::Body<Data = Bytes> + Send + 'static,
    B::Error: Into<BoxError>,
{
    http_body_util::Limited::new(ZitadelBody::new(body), limit)
        .collect()
        .await
        .map(http_body_util::Collected::to_bytes)
        .map_err(|_| ZitadelAuthError::CallbackInvalid)
}

/// The default HTTP client, on `reqwest`. It follows no redirects.
#[cfg(feature = "reqwest")]
#[derive(Debug, Clone)]
pub struct ZitadelReqwestClient {
    client: reqwest::Client,
}

#[cfg(feature = "reqwest")]
impl ZitadelReqwestClient {
    #[cfg(feature = "mcp-rmcp-3")]
    pub(crate) fn from_client(client: reqwest::Client) -> Self {
        Self { client }
    }

    /// The largest answer that is read.
    const LIMIT: usize = 1024 * 1024;

    /// A new client.
    pub fn new() -> Result<Self> {
        let client = reqwest::Client::builder()
            .redirect(reqwest::redirect::Policy::none())
            .build()
            .map_err(|_| ZitadelAuthError::config_invalid("http_client"))?;
        Ok(Self { client })
    }
}

#[cfg(feature = "reqwest")]
#[async_trait]
impl ZitadelHttpClient for ZitadelReqwestClient {
    async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        let request = reqwest::Request::try_from(request)
            .map_err(|_| ZitadelAuthError::config_invalid("request"))?;
        let mut answer = self
            .client
            .execute(request)
            .await
            .map_err(ZitadelAuthError::server_unavailable)?;
        let mut builder = http::Response::builder().status(answer.status());
        for (name, value) in answer.headers() {
            builder = builder.header(name, value);
        }
        let mut body = Vec::new();
        while let Some(chunk) = answer
            .chunk()
            .await
            .map_err(ZitadelAuthError::server_unavailable)?
        {
            if body.len() + chunk.len() > Self::LIMIT {
                return Err(ZitadelAuthError::unavailable());
            }
            body.extend_from_slice(&chunk);
        }
        Ok(builder.body(Bytes::from(body)).invalid("http")?)
    }
}

#[cfg(test)]
#[cfg(all(test, feature = "tokio"))]
#[path = "port_test.rs"]
mod tests;
