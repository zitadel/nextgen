//! Where the MCP client keeps login attempts and tokens.

use std::collections::{BTreeMap, HashMap};
use std::sync::{Arc, Mutex, PoisonError};
use std::time::Duration;

use async_trait::async_trait;
use bytes::Bytes;

use crate::failure::Result;
use crate::port::ZitadelClock;

/// Keeps the values of the MCP client. They are sealed when secrets are configured.
#[async_trait]
pub trait ZitadelTokenStore: Send + Sync {
    /// The value, if it is still alive.
    async fn get(&self, key: &str) -> Result<Option<Bytes>>;
    /// Stores a value. With `life` the store forgets it afterwards.
    async fn put(&self, key: &str, value: Bytes, life: Option<Duration>) -> Result<()>;
    /// Returns and removes a value in one atomic step.
    async fn take(&self, key: &str) -> Result<Option<Bytes>>;
    #[doc(hidden)]
    async fn put_owned(
        &self,
        _owner: sealed::Owner<'_>,
        key: &str,
        value: Bytes,
        life: Option<Duration>,
    ) -> Result<()> {
        self.put(key, value, life).await
    }
}

mod sealed {
    pub struct Owner<'a>(pub(super) &'a str);

    impl<'a> Owner<'a> {
        pub(in crate::client) fn new(owner: &'a str) -> Self {
            Self(owner)
        }
    }
}

pub(super) use sealed::Owner;

#[async_trait]
impl<T: ZitadelTokenStore + ?Sized> ZitadelTokenStore for Arc<T> {
    async fn get(&self, key: &str) -> Result<Option<Bytes>> {
        (**self).get(key).await
    }
    async fn put(&self, key: &str, value: Bytes, life: Option<Duration>) -> Result<()> {
        (**self).put(key, value, life).await
    }
    async fn take(&self, key: &str) -> Result<Option<Bytes>> {
        (**self).take(key).await
    }
    async fn put_owned(
        &self,
        owner: Owner<'_>,
        key: &str,
        value: Bytes,
        life: Option<Duration>,
    ) -> Result<()> {
        (**self).put_owned(owner, key, value, life).await
    }
}

const MAX_ENTRIES: usize = 100_000;
const MAX_ENTRIES_PER_USER: usize = 100;

struct Entry {
    value: Bytes,
    until: Option<std::time::SystemTime>,
    owner: Option<String>,
    sequence: u64,
}

#[derive(Default)]
struct Records {
    entries: HashMap<String, Entry>,
    order: BTreeMap<u64, String>,
    by_user: HashMap<String, Vec<String>>,
    sequence: u64,
}

impl Records {
    fn remove(&mut self, key: &str) -> Option<Entry> {
        let entry = self.entries.remove(key)?;
        self.order.remove(&entry.sequence);
        if let Some(owner) = &entry.owner
            && let Some(owned) = self.by_user.get_mut(owner)
        {
            owned.retain(|other| other != key);
            if owned.is_empty() {
                self.by_user.remove(owner);
            }
        }
        Some(entry)
    }
}

/// Keeps everything in memory. It is lost on restart. It keeps at most 100 records per user and
/// 100000 in total; when a limit is reached, the oldest record is dropped.
pub struct ZitadelMemoryTokenStore {
    clock: Arc<dyn ZitadelClock>,
    records: Mutex<Records>,
}

impl ZitadelMemoryTokenStore {
    /// An empty store with the clock of the application.
    #[must_use]
    pub fn new(clock: Arc<dyn ZitadelClock>) -> Self {
        Self {
            clock,
            records: Mutex::default(),
        }
    }

    fn alive(&self, entry: &Entry) -> Option<Bytes> {
        entry
            .until
            .is_none_or(|until| until > self.clock.now())
            .then(|| entry.value.clone())
    }

    fn records(&self) -> std::sync::MutexGuard<'_, Records> {
        self.records.lock().unwrap_or_else(PoisonError::into_inner)
    }

    fn insert(&self, owner: Option<&str>, key: &str, value: Bytes, life: Option<Duration>) {
        let until = life.map(|life| self.clock.now() + life);
        let mut records = self.records();
        records.remove(key);
        let oldest = owner
            .and_then(|owner| records.by_user.get(owner))
            .filter(|owned| owned.len() >= MAX_ENTRIES_PER_USER)
            .and_then(|owned| owned.first().cloned());
        if let Some(oldest) = oldest {
            records.remove(&oldest);
        }
        if records.entries.len() >= MAX_ENTRIES
            && let Some(oldest) = records.order.values().next().cloned()
        {
            records.remove(&oldest);
        }
        records.sequence += 1;
        let sequence = records.sequence;
        records.order.insert(sequence, key.to_owned());
        if let Some(owner) = owner {
            records
                .by_user
                .entry(owner.to_owned())
                .or_default()
                .push(key.to_owned());
        }
        records.entries.insert(
            key.to_owned(),
            Entry {
                value,
                until,
                owner: owner.map(str::to_owned),
                sequence,
            },
        );
    }
}

#[async_trait]
impl ZitadelTokenStore for ZitadelMemoryTokenStore {
    async fn get(&self, key: &str) -> Result<Option<Bytes>> {
        let mut records = self.records();
        let found = records.entries.get(key).map(|entry| self.alive(entry));
        if matches!(found, Some(None)) {
            records.remove(key);
        }
        Ok(found.flatten())
    }

    async fn put(&self, key: &str, value: Bytes, life: Option<Duration>) -> Result<()> {
        self.insert(None, key, value, life);
        Ok(())
    }

    async fn take(&self, key: &str) -> Result<Option<Bytes>> {
        let entry = self.records().remove(key);
        Ok(entry.and_then(|entry| self.alive(&entry)))
    }

    async fn put_owned(
        &self,
        owner: Owner<'_>,
        key: &str,
        value: Bytes,
        life: Option<Duration>,
    ) -> Result<()> {
        self.insert(Some(owner.0), key, value, life);
        Ok(())
    }
}

#[cfg(test)]
#[path = "store_test.rs"]
mod tests;
