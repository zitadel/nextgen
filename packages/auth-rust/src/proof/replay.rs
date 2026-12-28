use crate::failure::{Result, ZitadelAuthError};
use crate::port::ZitadelCache;
use std::sync::Arc;
use std::time::Duration;

/// Accepts each proof or message once. A shared cache makes this hold across servers.
#[derive(Clone)]
pub struct ZitadelReplayGuard {
    cache: Arc<dyn ZitadelCache>,
}

impl ZitadelReplayGuard {
    /// Remembers in this cache.
    pub fn new(cache: Arc<dyn ZitadelCache>) -> Self {
        Self { cache }
    }

    fn key(kind: &str, value: &str) -> String {
        let digest = crate::jose::encode(&crate::jose::sha256(value.as_bytes()));
        format!("zitadel:replay:{kind}:{digest}")
    }

    /// True when the ID was used before. It does not record a use.
    /// Gives a value back. The cache has no delete, so the entry gets a short life.
    pub(crate) async fn release(&self, kind: &str, value: &str) {
        let key = Self::key(kind, value);
        let life = Duration::from_secs(1);
        if let Err(error) = self.cache.put(&key, bytes::Bytes::new(), life).await {
            tracing::warn!(code = %error.code(), "a message was not released");
        }
    }

    /// Fails with `proof_repeated` when the ID was already used within `life`.
    pub async fn first_use(&self, kind: &str, value: &str, life: Duration) -> Result<()> {
        let key = Self::key(kind, value);
        if self
            .cache
            .add_if_absent(&key, life.max(Duration::from_secs(1)))
            .await?
        {
            Ok(())
        } else {
            Err(ZitadelAuthError::ProofRepeated)
        }
    }
}

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "replay_test.rs"]
mod tests;
