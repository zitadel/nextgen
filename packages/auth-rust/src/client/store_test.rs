use super::*;
use crate::testkit::ZitadelFixedClock;

mod memory_token_store {
    use super::*;

    const MINUTE: Option<Duration> = Some(Duration::from_secs(60));

    fn store() -> (ZitadelMemoryTokenStore, ZitadelFixedClock) {
        let clock = ZitadelFixedClock::at(1000);
        let store = ZitadelMemoryTokenStore::new(Arc::new(clock.clone()));
        (store, clock)
    }

    fn value() -> Bytes {
        Bytes::from_static(b"1")
    }

    #[tokio::test]
    async fn a_value_is_read_until_it_is_taken() {
        let (store, _) = store();
        store.put("a", value(), MINUTE).await.unwrap();
        assert_eq!(store.get("a").await.unwrap(), Some(value()));
        assert_eq!(store.take("a").await.unwrap(), Some(value()));
        assert_eq!(store.take("a").await.unwrap(), None);
    }

    #[tokio::test]
    async fn a_value_without_time_is_gone() {
        let (store, _) = store();
        store
            .put("old", value(), Some(Duration::ZERO))
            .await
            .unwrap();
        assert_eq!(store.get("old").await.unwrap(), None);
    }

    #[tokio::test]
    async fn only_a_value_with_a_lifetime_ends() {
        let (store, clock) = store();
        store.put("kept", value(), None).await.unwrap();
        store.put("gone", value(), MINUTE).await.unwrap();
        clock.advance(Duration::from_secs(61));
        assert_eq!(store.get("kept").await.unwrap(), Some(value()));
        assert_eq!(store.get("gone").await.unwrap(), None);
    }
}
