use super::*;
use crate::port::ZitadelMemoryCache;

/// A guard with room for one value, and the value `a` used.
async fn used() -> ZitadelReplayGuard {
    let cache = ZitadelMemoryCache::default().max_entries(1);
    let guard = ZitadelReplayGuard::new(Arc::new(cache));
    guard.first_use("jti", "a", LIFE).await.unwrap();
    guard
}

const LIFE: Duration = Duration::from_secs(60);
mod replay_guard {
    use super::*;

    #[tokio::test]
    async fn a_second_use_is_refused() {
        let again = used().await.first_use("jti", "a", LIFE).await;
        assert!(matches!(again, Err(ZitadelAuthError::ProofRepeated)));
    }

    #[tokio::test]
    async fn a_full_cache_fails_closed() {
        let full = used().await.first_use("jti", "b", LIFE).await;
        let code = full.err().map(|e| e.code().as_str());
        assert_eq!(code, Some("store_unavailable"));
    }
}
