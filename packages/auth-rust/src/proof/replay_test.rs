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
    async fn a_value_is_accepted_once_for_each_kind() {
        let guard = ZitadelReplayGuard::new(Arc::new(ZitadelMemoryCache::default()));
        guard.first_use("jti", "a", LIFE).await.unwrap();
        let again = guard.first_use("jti", "a", LIFE).await;
        assert!(matches!(again, Err(ZitadelAuthError::ProofRepeated)));
        guard.first_use("nonce", "a", LIFE).await.unwrap();
    }

    #[tokio::test]
    async fn refuses_a_new_value_of_an_owner_at_the_limit() {
        let guard = ZitadelReplayGuard::new(Arc::new(ZitadelMemoryCache::default()));
        let quota = ZitadelQuota {
            owner: "alice".to_owned(),
            limit: 1,
        };
        let first = guard.first_use_within("jti", "a", LIFE, Some(&quota)).await;
        assert!(first.is_ok());
        let over = guard.first_use_within("jti", "b", LIFE, Some(&quota)).await;
        let over = over.unwrap_err();
        assert_eq!(over.code().as_str(), "proof_limit_reached");
        assert_eq!(over.status(), 429);
        let again = guard.first_use_within("jti", "a", LIFE, Some(&quota)).await;
        assert!(matches!(again, Err(ZitadelAuthError::ProofRepeated)));
    }

    #[tokio::test]
    async fn fails_closed_when_the_cache_is_full() {
        let full = used().await.first_use("jti", "b", LIFE).await;
        let code = full.err().map(|e| e.code().as_str());
        assert_eq!(code, Some("store_unavailable"));
    }
}
