use std::sync::atomic::{AtomicUsize, Ordering};

use super::*;
use crate::auth::{DEFAULT_TIMEOUT, ZitadelAuth};
use crate::config::ZitadelAuthConfig;
use crate::failure::ZitadelErrorCode;
use crate::testkit::ZitadelFixedClock;

const MINUTE: Duration = Duration::from_secs(60);
const SECOND: Duration = Duration::from_secs(1);

fn cache() -> (ZitadelMemoryCache, ZitadelFixedClock) {
    let clock = ZitadelFixedClock::at(0);
    (ZitadelMemoryCache::new(clock.clone()), clock)
}

mod memory_cache_expires {
    use super::*;

    #[tokio::test]
    async fn keeps_a_value() {
        let (cache, _) = cache();
        cache.put("k", Bytes::from("v"), MINUTE).await.unwrap();
        assert_eq!(cache.get("k").await.unwrap(), Some(Bytes::from("v")));
    }

    #[tokio::test]
    async fn expires_an_entry() {
        let (cache, clock) = cache();
        cache.put("k", Bytes::from("v"), MINUTE).await.unwrap();
        clock.advance(MINUTE);
        assert_eq!(cache.get("k").await.unwrap(), None);
    }
}

mod memory_cache_add_if_absent {
    use super::*;

    #[tokio::test]
    async fn adds_only_if_absent() {
        let (cache, _) = cache();
        assert!(cache.add_if_absent("k", MINUTE).await.unwrap());
        assert!(!cache.add_if_absent("k", MINUTE).await.unwrap());
    }

    #[tokio::test]
    async fn adds_again_after_expiry() {
        let (cache, clock) = cache();
        cache.add_if_absent("k", MINUTE).await.unwrap();
        clock.advance(Duration::from_secs(3600));
        assert!(cache.add_if_absent("k", MINUTE).await.unwrap());
    }
}

mod memory_cache_refuses_when_full {
    use super::*;

    #[tokio::test]
    async fn refuses_a_new_entry() {
        let (cache, _) = cache();
        let cache = cache.max_entries(1);
        cache.add_if_absent("a", MINUTE).await.unwrap();
        let full = cache.add_if_absent("b", MINUTE).await.unwrap_err();
        assert_eq!(full.code(), ZitadelErrorCode::StoreUnavailable);
    }

    #[tokio::test]
    async fn frees_expired_entries_before_it_refuses() {
        let (cache, clock) = cache();
        let cache = cache.max_entries(1);
        cache.add_if_absent("a", MINUTE).await.unwrap();
        clock.advance(Duration::from_secs(3600));
        assert!(cache.add_if_absent("b", MINUTE).await.unwrap());
    }
}

mod memory_cache_keeps_its_markers {
    use super::*;

    #[tokio::test]
    async fn never_evicts_a_marker_to_make_room_for_a_value() {
        let (cache, _) = cache();
        let cache = cache.max_entries(1);
        cache.add_if_absent("a", MINUTE).await.unwrap();
        let full = cache.put("b", Bytes::from("v"), MINUTE).await.unwrap_err();
        assert_eq!(full.code(), ZitadelErrorCode::StoreUnavailable);
        assert!(!cache.add_if_absent("a", MINUTE).await.unwrap());
    }
}

mod memory_cache_limits_an_owner {
    use super::*;

    fn quota(owner: &str, limit: usize) -> ZitadelQuota {
        ZitadelQuota {
            owner: owner.to_owned(),
            limit,
        }
    }

    async fn add(
        cache: &ZitadelMemoryCache,
        key: &str,
        life: Duration,
        quota: &ZitadelQuota,
    ) -> ZitadelAddOutcome {
        cache.add_within_limit(key, life, quota).await.unwrap()
    }

    #[tokio::test]
    async fn refuses_a_new_key_at_the_limit_and_still_finds_a_used_one() {
        let (cache, _) = cache();
        let alice = quota("alice", 2);
        assert_eq!(
            add(&cache, "a", MINUTE, &alice).await,
            ZitadelAddOutcome::Added
        );
        assert_eq!(
            add(&cache, "b", MINUTE, &alice).await,
            ZitadelAddOutcome::Added
        );
        assert_eq!(
            add(&cache, "c", MINUTE, &alice).await,
            ZitadelAddOutcome::OverLimit
        );
        assert_eq!(
            add(&cache, "a", MINUTE, &alice).await,
            ZitadelAddOutcome::Present
        );
    }

    #[tokio::test]
    async fn does_not_limit_another_owner() {
        let (cache, _) = cache();
        add(&cache, "a", MINUTE, &quota("alice", 1)).await;
        assert_eq!(
            add(&cache, "b", MINUTE, &quota("bob", 1)).await,
            ZitadelAddOutcome::Added
        );
    }

    #[tokio::test]
    async fn frees_room_as_keys_expire() {
        let (cache, clock) = cache();
        let alice = quota("alice", 2);
        add(&cache, "a", SECOND, &alice).await;
        add(&cache, "b", SECOND * 5, &alice).await;
        clock.advance(SECOND);
        assert_eq!(
            add(&cache, "c", MINUTE, &alice).await,
            ZitadelAddOutcome::Added
        );
        assert_eq!(
            add(&cache, "d", MINUTE, &alice).await,
            ZitadelAddOutcome::OverLimit
        );
        clock.advance(SECOND * 4);
        assert_eq!(
            add(&cache, "d", MINUTE, &alice).await,
            ZitadelAddOutcome::Added
        );
    }

    #[tokio::test]
    async fn fails_closed_when_the_whole_cache_is_full() {
        let (cache, _) = cache();
        let cache = cache.max_entries(1);
        let alice = quota("alice", 2);
        add(&cache, "a", MINUTE, &alice).await;
        let full = cache.add_within_limit("b", MINUTE, &alice).await;
        assert_eq!(full.unwrap_err().code(), ZitadelErrorCode::StoreUnavailable);
    }
}

mod memory_locker_runs_one_at_a_time {
    use super::*;

    #[tokio::test(flavor = "multi_thread", worker_threads = 4)]
    async fn runs_fifty_jobs_of_one_key() {
        let locker = ZitadelMemoryLocker::new(ZitadelTokioRuntime, ZitadelSystemClock);
        let count = Arc::new(AtomicUsize::new(0));
        let tasks: Vec<_> = (0..50)
            .map(|_| {
                let (locker, count) = (locker.clone(), Arc::clone(&count));
                tokio::spawn(async move {
                    let lease = locker.lock("k", MINUTE, MINUTE).await.unwrap();
                    // Not atomic on purpose: two holders at once lose a count.
                    let seen = count.load(Ordering::SeqCst);
                    tokio::task::yield_now().await;
                    count.store(seen + 1, Ordering::SeqCst);
                    lease.release().await;
                })
            })
            .collect();
        for task in tasks {
            task.await.unwrap();
        }
        assert_eq!(count.load(Ordering::SeqCst), 50);
    }
}

mod memory_locker_releases_on_failure {
    use super::*;

    #[tokio::test(start_paused = true)]
    async fn the_lock_is_released_when_its_holder_is_dropped() {
        let locker = ZitadelMemoryLocker::new(ZitadelTokioRuntime, ZitadelSystemClock);
        let lease = locker.lock("k", MINUTE, SECOND).await.unwrap();
        drop(lease);
        assert!(locker.lock("k", MINUTE, SECOND).await.is_ok());
    }
}

mod memory_locker_waiter_gives_up {
    use super::*;

    #[tokio::test(start_paused = true)]
    async fn gives_try_again_when_the_wait_runs_out() {
        let locker = ZitadelMemoryLocker::new(ZitadelTokioRuntime, ZitadelSystemClock);
        let lease = locker.lock("k", MINUTE, SECOND).await.unwrap();
        assert!(lease.is_held());
        let other = locker.lock("k", MINUTE, SECOND).await;
        assert!(matches!(other, Err(ZitadelAuthError::TryAgain)));
    }

    #[tokio::test(start_paused = true)]
    async fn keeps_the_lock_after_a_waiter_gives_up_on_timeout() {
        let locker = ZitadelMemoryLocker::new(ZitadelTokioRuntime, ZitadelSystemClock);
        let lease = locker.lock("k", MINUTE, SECOND).await.unwrap();
        let first = locker.lock("k", MINUTE, SECOND).await;
        assert!(matches!(first, Err(ZitadelAuthError::TryAgain)));
        assert!(lease.is_held());
        let second = locker.lock("k", MINUTE, SECOND).await;
        assert!(matches!(second, Err(ZitadelAuthError::TryAgain)));
    }

    #[tokio::test(start_paused = true)]
    async fn gets_a_released_lock() {
        let locker = ZitadelMemoryLocker::new(ZitadelTokioRuntime, ZitadelSystemClock);
        locker
            .lock("k", MINUTE, SECOND)
            .await
            .unwrap()
            .release()
            .await;
        assert!(locker.lock("k", MINUTE, SECOND).await.is_ok());
    }
}

/// Keeps the names of the spans.
#[derive(Clone, Default)]
struct Names(Arc<Mutex<Vec<&'static str>>>);

impl tracing::Subscriber for Names {
    fn enabled(&self, _: &tracing::Metadata<'_>) -> bool {
        true
    }
    fn new_span(&self, span: &tracing::span::Attributes<'_>) -> tracing::span::Id {
        self.0.lock().unwrap().push(span.metadata().name());
        tracing::span::Id::from_u64(1)
    }
    fn record(&self, _: &tracing::span::Id, _: &tracing::span::Record<'_>) {}
    fn record_follows_from(&self, _: &tracing::span::Id, _: &tracing::span::Id) {}
    fn event(&self, _: &tracing::Event<'_>) {}
    fn enter(&self, _: &tracing::span::Id) {}
    fn exit(&self, _: &tracing::span::Id) {}
}

mod observe {
    use super::*;

    use crate::telemetry::{Operation, SPAN_LOGIN_START, span};

    async fn run() -> u8 {
        let operation = Operation::new(SPAN_LOGIN_START, span!(SPAN_LOGIN_START));
        let got = operation.run(async { 7 }).await;
        operation.end(&Ok(()));
        got
    }

    #[tokio::test]
    async fn runs_the_work_unchanged_when_nothing_listens() {
        assert_eq!(run().await, 7);
    }

    #[tokio::test]
    async fn publishes_the_operation_to_a_listener() {
        let names = Names::default();
        let guard = tracing::subscriber::set_default(names.clone());
        run().await;
        drop(guard);
        assert_eq!(*names.0.lock().unwrap(), [SPAN_LOGIN_START]);
    }
}

mod time_limit {
    use super::*;
    use crate::testkit::{ZitadelScriptedTransport, services};

    #[tokio::test]
    async fn ends_the_call_as_unavailable() {
        let mut services = services(
            ZitadelScriptedTransport::default(),
            ZitadelFixedClock::at(0),
        );
        services.timeout = Duration::from_millis(50);
        let error = services
            .limit(std::future::pending::<()>())
            .await
            .unwrap_err();
        assert_eq!(error.code(), ZitadelErrorCode::ServerUnavailable);
    }
}

mod with_defaults {
    use super::*;

    fn built() -> ZitadelAuth {
        let config = ZitadelAuthConfig::new(
            "https://id.example.com".parse().unwrap(),
            "app".parse().unwrap(),
        );
        let builder = ZitadelAuth::builder(config);
        #[cfg(not(feature = "reqwest"))]
        let builder = builder.http_client(crate::testkit::ZitadelScriptedTransport::default());
        builder.build().unwrap()
    }

    #[tokio::test]
    async fn timeout() {
        assert_eq!(built().services().timeout, DEFAULT_TIMEOUT);
    }

    #[tokio::test]
    async fn keeps_what_was_passed() {
        let config = ZitadelAuthConfig::new(
            "https://id.example.com".parse().unwrap(),
            "app".parse().unwrap(),
        );
        let builder = ZitadelAuth::builder(config).timeout(Duration::from_secs(7));
        #[cfg(not(feature = "reqwest"))]
        let builder = builder.http_client(crate::testkit::ZitadelScriptedTransport::default());
        let auth = builder.build().unwrap();
        assert_eq!(auth.services().timeout, Duration::from_secs(7));
    }

    #[tokio::test]
    async fn a_cache() {
        let auth = built();
        let services = auth.services();
        assert!(services.cache.add_if_absent("k", MINUTE).await.unwrap());
    }

    #[tokio::test]
    async fn a_locker() {
        let auth = built();
        let services = auth.services();
        assert!(services.locker.lock("k", SECOND, SECOND).await.is_ok());
    }

    #[cfg(feature = "reqwest")]
    #[tokio::test]
    async fn a_limit_of_one_mebibyte_on_answers() {
        use tokio::io::{AsyncReadExt as _, AsyncWriteExt as _};

        let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
        let address = format!("http://{}/", listener.local_addr().unwrap());
        tokio::spawn(async move {
            while let Ok((mut socket, _)) = listener.accept().await {
                let mut request = [0_u8; 1024];
                let _ = socket.read(&mut request).await;
                let body = vec![b'a'; 1024 * 1024 + 1];
                let head = format!("HTTP/1.1 200 OK\r\ncontent-length: {}\r\n\r\n", body.len());
                let _ = socket.write_all(head.as_bytes()).await;
                let _ = socket.write_all(&body).await;
            }
        });
        let request = http::Request::get(address).body(Bytes::new()).unwrap();
        let answer = ZitadelReqwestClient::new().unwrap().send(request).await;
        assert!(answer.is_err());
    }

    #[tokio::test]
    async fn a_clock() {
        let auth = built();
        let services = auth.services();
        assert!(services.unix_now() > 0);
    }

    #[tokio::test]
    async fn random_values() {
        let auth = built();
        let services = auth.services();
        assert_ne!(
            services.random_token().unwrap(),
            services.random_token().unwrap()
        );
    }
}
