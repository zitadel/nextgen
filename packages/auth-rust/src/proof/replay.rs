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

    /// Fails with `proof_repeated` when the ID was already used within `life`.
    pub async fn first_use(&self, kind: &str, value: &str, life: Duration) -> Result<()> {
        let key = format!(
            "zitadel:replay:{kind}:{}",
            crate::jose::encode(&crate::jose::sha256(value.as_bytes()))
        );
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
