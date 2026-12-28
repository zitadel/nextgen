use crate::failure::{Result, ZitadelAuthError};
use crate::port::{ZitadelAddOutcome, ZitadelCache, ZitadelQuota};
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
    pub(crate) async fn used(&self, kind: &str, value: &str) -> Result<bool> {
        Ok(self.cache.get(&Self::key(kind, value)).await?.is_some())
    }

    /// Fails with `proof_repeated` when the ID was already used within `life`.
    pub async fn first_use(&self, kind: &str, value: &str, life: Duration) -> Result<()> {
        self.first_use_within(kind, value, life, None).await
    }

    /// As [`first_use`](Self::first_use). With a quota the value counts against its owner,
    /// and a new value of an owner that is at the limit fails with `proof_limit_reached`.
    pub async fn first_use_within(
        &self,
        kind: &str,
        value: &str,
        life: Duration,
        quota: Option<&ZitadelQuota>,
    ) -> Result<()> {
        let key = Self::key(kind, value);
        let life = life.max(Duration::from_secs(1));
        let outcome = match quota {
            None if self.cache.add_if_absent(&key, life).await? => ZitadelAddOutcome::Added,
            None => ZitadelAddOutcome::Present,
            Some(quota) => {
                let hashed = ZitadelQuota {
                    owner: Self::key("owner", &quota.owner),
                    limit: quota.limit,
                };
                self.cache.add_within_limit(&key, life, &hashed).await?
            }
        };
        match outcome {
            ZitadelAddOutcome::Added => Ok(()),
            ZitadelAddOutcome::Present => Err(ZitadelAuthError::ProofRepeated),
            ZitadelAddOutcome::OverLimit => Err(ZitadelAuthError::ProofLimitReached),
        }
    }
}

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "replay_test.rs"]
mod tests;
