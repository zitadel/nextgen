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
    async fn gives_a_value_once_and_not_after_its_life() {
        let (store, clock) = store();
        store
            .put("a", value(), Some(Duration::from_secs(10)))
            .await
            .unwrap();
        assert_eq!(store.take("a").await.unwrap(), Some(value()));
        assert_eq!(store.take("a").await.unwrap(), None);
        store
            .put("b", value(), Some(Duration::from_secs(10)))
            .await
            .unwrap();
        clock.advance(Duration::from_secs(10));
        assert_eq!(store.get("b").await.unwrap(), None);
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

    async fn filled() -> ZitadelMemoryTokenStore {
        let (store, _) = store();
        store
            .put_owned(Owner::new("bob"), "other", value(), MINUTE)
            .await
            .unwrap();
        for index in 0..100 {
            owned(&store, &format!("k{index}")).await;
        }
        store
    }

    async fn owned(store: &ZitadelMemoryTokenStore, key: &str) {
        store
            .put_owned(Owner::new("ada"), key, value(), MINUTE)
            .await
            .unwrap();
    }

    async fn has(store: &ZitadelMemoryTokenStore, key: &str) -> bool {
        store.get(key).await.unwrap().is_some()
    }

    #[tokio::test]
    async fn drops_the_oldest_record_of_a_user_at_the_limit_of_the_user() {
        let store = filled().await;
        owned(&store, "k100").await;
        assert!(!has(&store, "k0").await);
        assert!(has(&store, "k1").await);
        assert!(has(&store, "other").await);
    }

    #[tokio::test]
    async fn drops_nothing_when_a_record_is_written_again() {
        let store = filled().await;
        owned(&store, "k99").await;
        assert!(has(&store, "k0").await);
    }

    #[tokio::test]
    async fn frees_the_place_of_a_taken_record() {
        let store = filled().await;
        store.take("k50").await.unwrap();
        owned(&store, "k100").await;
        assert!(has(&store, "k0").await);
    }

    #[tokio::test]
    async fn drops_the_oldest_record_at_the_total_limit() {
        let (store, _) = store();
        for index in 0..=100_000 {
            store
                .put(&format!("k{index}"), value(), MINUTE)
                .await
                .unwrap();
        }
        assert!(!has(&store, "k0").await);
        assert!(has(&store, "k1").await);
    }
}
