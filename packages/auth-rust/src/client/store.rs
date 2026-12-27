//! Where the MCP client keeps login attempts and tokens.

use std::collections::HashMap;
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
}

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
}

const MAX_ENTRIES: usize = 10_000;

/// Keeps everything in memory. It is lost on restart.
pub struct ZitadelMemoryTokenStore {
    clock: Arc<dyn ZitadelClock>,
    entries: Mutex<HashMap<String, (Bytes, Option<std::time::SystemTime>)>>,
}

impl ZitadelMemoryTokenStore {
    /// An empty store with the clock of the application.
    #[must_use]
    pub fn new(clock: Arc<dyn ZitadelClock>) -> Self {
        Self {
            clock,
            entries: Mutex::default(),
        }
    }

    fn alive(&self, entry: Option<&(Bytes, Option<std::time::SystemTime>)>) -> Option<Bytes> {
        entry
            .filter(|(_, until)| until.is_none_or(|u| u > self.clock.now()))
            .map(|(value, _)| value.clone())
    }
}

#[async_trait]
impl ZitadelTokenStore for ZitadelMemoryTokenStore {
    async fn get(&self, key: &str) -> Result<Option<Bytes>> {
        let entries = self.entries.lock().unwrap_or_else(PoisonError::into_inner);
        Ok(self.alive(entries.get(key)))
    }

    async fn put(&self, key: &str, value: Bytes, life: Option<Duration>) -> Result<()> {
        let now = self.clock.now();
        let mut entries = self.entries.lock().unwrap_or_else(PoisonError::into_inner);
        if entries.len() >= MAX_ENTRIES && !entries.contains_key(key) {
            entries.retain(|_, (_, until)| until.is_none_or(|u| u > now));
            if entries.len() >= MAX_ENTRIES
                && let Some(any) = entries.keys().next().cloned()
            {
                entries.remove(&any);
            }
        }
        entries.insert(key.to_owned(), (value, life.map(|l| now + l)));
        Ok(())
    }

    async fn take(&self, key: &str) -> Result<Option<Bytes>> {
        let entry = self
            .entries
            .lock()
            .unwrap_or_else(PoisonError::into_inner)
            .remove(key);
        Ok(self.alive(entry.as_ref()))
    }
}

#[cfg(test)]
#[path = "store_test.rs"]
mod tests;
