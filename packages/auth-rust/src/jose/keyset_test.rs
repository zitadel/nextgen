use super::*;
use crate::jose::ZitadelSigner as _;
use crate::testkit::{ZitadelFixedClock, ZitadelScriptedTransport, ec_signer, services};
use serde_json::json;

fn code<T>(result: Result<T>) -> Option<&'static str> {
    result.err().map(|e| e.code().as_str())
}

/// A key set answer with one ES256 key of this ID, and one of an unknown type.
fn jwks(kid: &str) -> Value {
    let mut jwk = ec_signer().public_key().to_jwk();
    jwk["kid"] = kid.into();
    json!({"keys": [jwk, {"kty": "new"}]})
}

fn url() -> Url {
    "https://issuer.test/keys".parse().unwrap()
}

fn fixed() -> ZitadelKeySet {
    let key = ec_signer()
        .public_key()
        .clone()
        .with_key_id("a".parse().unwrap());
    ZitadelKeySet::fixed(vec![key])
}
mod fixed_key_set {
    use super::*;

    #[tokio::test]
    async fn takes_the_key_of_a_fixed_list() {
        fixed().key(Some("a"), "ES256").await.unwrap();
    }

    #[tokio::test]
    async fn gives_every_key_of_one_id() {
        let one = ec_signer()
            .public_key()
            .clone()
            .with_key_id("a".parse().unwrap());
        let set = ZitadelKeySet::fixed(vec![one.clone(), one]);
        assert_eq!(set.matching(Some("a"), "ES256").await.unwrap().len(), 2);
    }

    #[tokio::test]
    async fn refuses_another_algorithm() {
        let got = fixed().key(Some("a"), "RS256").await;
        assert_eq!(code(got), Some("token_invalid"));
    }
}

#[tokio::test]
async fn a_key_without_a_key_id_is_tried_for_a_token_with_one() {
    let set = ZitadelKeySet::fixed(vec![unnamed()]);
    set.key(Some("a"), "ES256").await.unwrap();
}

fn unnamed() -> ZitadelPublicKey {
    let mut jwk = ec_signer().public_key().to_jwk();
    jwk.as_object_mut().unwrap().remove("kid");
    ZitadelPublicKey::from_jwk(&jwk).unwrap()
}

#[tokio::test]
async fn an_unknown_key_id_is_asked_for_also_when_a_key_without_one_matches() {
    let transport = ZitadelScriptedTransport::default();
    let clock = ZitadelFixedClock::at(1000);
    let set = ZitadelKeySet::remote(url(), services(transport.clone(), clock.clone()));
    let answer = json!({"keys": [unnamed().to_jwk()]});
    transport.answer(200, &answer);
    transport.answer(200, &answer);
    set.key(Some("a"), "ES256").await.unwrap();
    clock.advance(Duration::from_secs(31));
    set.key(Some("b"), "ES256").await.unwrap();
    assert_eq!(transport.requests().len(), 2);
}

#[tokio::test]
async fn gives_server_unavailable_without_any_key() {
    let transport = ZitadelScriptedTransport::default();
    transport.answer(200, &json!({"keys": []}));
    let set = ZitadelKeySet::remote(url(), services(transport, ZitadelFixedClock::at(1000)));
    let found = set.key(Some("k"), "ES256").await;
    assert_eq!(code(found), Some("server_unavailable"));
}

/// A remote set of the key `k1`, with the answers for two requests.
fn caching() -> (ZitadelScriptedTransport, ZitadelFixedClock, ZitadelKeySet) {
    let transport = ZitadelScriptedTransport::default();
    let clock = ZitadelFixedClock::at(1000);
    let set = ZitadelKeySet::remote(url(), services(transport.clone(), clock.clone()));
    transport.answer(200, &jwks("k1"));
    transport.answer(200, &jwks("k1"));
    (transport, clock, set)
}
mod key_set_caches_and_limits_requests {
    use super::*;

    #[tokio::test]
    async fn a_known_key_is_fetched_once() {
        let (transport, _, set) = caching();
        for _ in 0..3 {
            set.key(Some("k1"), "ES256").await.unwrap();
        }
        assert_eq!(transport.requests().len(), 1);
    }

    #[tokio::test]
    async fn unknown_keys_are_limited() {
        let (transport, _, set) = caching();
        for _ in 0..3 {
            let unknown = set.key(Some("unknown"), "ES256").await;
            assert_eq!(code(unknown), Some("token_invalid"));
        }
        let requests = transport.requests().len();
        assert!(requests <= 2, "{requests}");
    }

    #[tokio::test]
    async fn keys_are_fetched_again_after_ten_minutes() {
        let (transport, clock, set) = caching();
        set.key(Some("k1"), "ES256").await.unwrap();
        clock.advance(Duration::from_mins(11));
        set.key(Some("k1"), "ES256").await.unwrap();
        assert_eq!(transport.requests().len(), 2);
    }

    #[tokio::test]
    async fn a_known_key_does_not_wait_for_the_fetch_of_another_request() {
        let (transport, set) = slow().await;
        let unknown = asking(&set, "k2");
        until_asked(&transport, 2).await;

        let known =
            tokio::time::timeout(Duration::from_secs(5), set.key(Some("k1"), "ES256")).await;

        known.unwrap().unwrap();
        transport.gate.add_permits(1);
        unknown.await.unwrap().unwrap();
    }

    #[tokio::test]
    async fn a_fetch_does_not_end_with_the_request_that_started_it() {
        let (transport, set) = slow().await;
        let first = asking(&set, "k2");
        until_asked(&transport, 2).await;
        first.abort();
        let second = asking(&set, "k2");
        transport.gate.add_permits(1);

        second.await.unwrap().unwrap();
        assert_eq!(transport.asked.load(std::sync::atomic::Ordering::SeqCst), 2);
    }

    #[tokio::test]
    async fn a_failed_fetch_keeps_the_limit_and_its_error() {
        let (transport, clock, set) = caching();
        set.load().await.unwrap();
        clock.advance(Duration::from_secs(31));
        // The second answer of `caching` is taken first.
        set.key(Some("unknown"), "ES256").await.unwrap_err();
        clock.advance(Duration::from_secs(31));
        transport.answer(500, &json!({}));
        for _ in 0..3 {
            let got = set.key(Some("new"), "ES256").await;
            assert_eq!(code(got), Some("server_unavailable"));
        }
        assert_eq!(transport.requests().len(), 3);
    }

    #[tokio::test]
    async fn a_cache_that_is_down_only_costs_a_fetch() {
        let transport = ZitadelScriptedTransport::default();
        transport.answer(200, &jwks("k1"));
        let mut services = services(transport.clone(), ZitadelFixedClock::at(1000));
        services.cache = Arc::new(Down);
        let set = ZitadelKeySet::remote(url(), services);

        for _ in 0..3 {
            set.key(Some("k1"), "ES256").await.unwrap();
        }

        assert_eq!(transport.requests().len(), 1);
    }

    #[tokio::test]
    async fn a_cache_that_keeps_old_keys_does_not_hide_a_fetch() {
        let transport = ZitadelScriptedTransport::default();
        let clock = ZitadelFixedClock::at(1000);
        let mut services = services(transport.clone(), clock.clone());
        let old = serde_json::to_vec(&Stored {
            fetched: 1000,
            keys: jwks("old")["keys"].as_array().unwrap().clone(),
        });
        services.cache = Arc::new(Stuck(old.unwrap().into()));
        let set = ZitadelKeySet::remote(url(), services);
        clock.advance(Duration::from_secs(1));
        transport.answer(200, &jwks("new"));

        set.key(Some("new"), "ES256").await.unwrap();
        set.key(Some("new"), "ES256").await.unwrap();

        assert_eq!(transport.requests().len(), 1);
    }

    /// A runtime that drops the first job before it runs, as a runtime that shuts down does.
    #[derive(Default)]
    struct Stopping(std::sync::atomic::AtomicBool);

    impl crate::port::ZitadelRuntime for Stopping {
        fn spawn(
            &self,
            job: std::pin::Pin<Box<dyn std::future::Future<Output = ()> + Send + 'static>>,
        ) {
            if self.0.swap(true, std::sync::atomic::Ordering::SeqCst) {
                tokio::spawn(job);
            }
        }

        fn sleep(
            &self,
            duration: Duration,
        ) -> std::pin::Pin<Box<dyn std::future::Future<Output = ()> + Send + 'static>> {
            Box::pin(tokio::time::sleep(duration))
        }
    }

    #[tokio::test]
    async fn a_fetch_that_never_ran_does_not_block_the_next_one() {
        let transport = ZitadelScriptedTransport::default();
        transport.answer(200, &jwks("k1"));
        let mut services = services(transport.clone(), ZitadelFixedClock::at(1000));
        services.runtime = Arc::new(Stopping::default());
        let set = ZitadelKeySet::remote(url(), services);
        let lost = set.key(Some("k1"), "ES256").await;
        assert_eq!(code(lost), Some("server_unavailable"));

        set.key(Some("k1"), "ES256").await.unwrap();
    }
}

fn with_ops(kid: &str, operation: Option<&str>) -> Value {
    let mut jwk = ec_signer().public_key().to_jwk();
    jwk["kid"] = kid.into();
    jwk.as_object_mut().unwrap().remove("key_ops");
    if let Some(operation) = operation {
        jwk["key_ops"] = json!([operation]);
    }
    jwk
}

#[tokio::test]
async fn skips_a_key_whose_key_ops_lacks_verify() {
    let transport = ZitadelScriptedTransport::default();
    let keys = [
        with_ops("no", Some("sign")),
        with_ops("yes", Some("verify")),
        with_ops("plain", None),
    ];
    transport.answer(200, &json!({ "keys": keys }));
    let set = ZitadelKeySet::remote(url(), services(transport, ZitadelFixedClock::at(1000)));
    let found = set.matching(None, "ES256").await.unwrap();
    let ids: Vec<_> = found
        .iter()
        .filter_map(|key| key.key_id().map(ZitadelKeyId::as_str))
        .collect();
    assert_eq!(ids, ["yes", "plain"]);
}

#[tokio::test]
async fn uses_the_keys_for_24_hours_after_their_fetch_also_from_the_shared_cache() {
    let transport = ZitadelScriptedTransport::default();
    let clock = ZitadelFixedClock::at(1000);
    let services = services(transport.clone(), clock.clone());
    let first = ZitadelKeySet::remote(url(), services.clone());
    transport.answer(200, &jwks("k1"));
    first.key(Some("k1"), "ES256").await.unwrap();
    for _ in 0..4 {
        transport.answer(500, &json!({}));
    }
    clock.advance(Duration::from_hours(23));
    let second = ZitadelKeySet::remote(url(), services);
    second.key(Some("k1"), "ES256").await.unwrap();
    clock.advance(Duration::from_secs(3599));
    first.key(Some("k1"), "ES256").await.unwrap();
    clock.advance(Duration::from_secs(2));
    for set in [first, second] {
        let got = set.key(Some("k1"), "ES256").await;
        assert_eq!(code(got), Some("server_unavailable"));
    }
}

fn unusable() -> [Value; 4] {
    let mut jwk = ec_signer().public_key().to_jwk();
    jwk["use"] = "enc".into();
    [
        json!({"keys": []}),
        json!({}),
        json!({"keys": [jwk, {"kty": "new"}]}),
        json!({"keys": [with_ops("no", Some("sign"))]}),
    ]
}

mod an_answer_without_a_usable_key {
    use super::*;

    async fn stored(services: &ZitadelServices) -> Option<Bytes> {
        services
            .cache
            .get(&format!("zitadel:keys:{}", url()))
            .await
            .unwrap()
    }

    #[tokio::test]
    async fn keeps_the_keys_and_the_shared_cache() {
        for body in unusable() {
            let transport = ZitadelScriptedTransport::default();
            let clock = ZitadelFixedClock::at(1000);
            let services = services(transport.clone(), clock.clone());
            let set = ZitadelKeySet::remote(url(), services.clone());
            transport.answer(200, &jwks("k1"));
            set.key(Some("k1"), "ES256").await.unwrap();
            let before = stored(&services).await;
            clock.advance(Duration::from_secs(31));
            transport.answer(200, &body);
            for _ in 0..2 {
                let got = set.key(Some("new"), "ES256").await;
                assert_eq!(code(got), Some("server_unavailable"), "{body}");
            }
            set.key(Some("k1"), "ES256").await.unwrap();
            assert_eq!(stored(&services).await, before);
            assert_eq!(transport.requests().len(), 2);
        }
    }

    #[tokio::test]
    async fn fails_the_first_load_and_caches_nothing() {
        for body in unusable() {
            let transport = ZitadelScriptedTransport::default();
            let services = services(transport.clone(), ZitadelFixedClock::at(1000));
            transport.answer(200, &body);
            let set = ZitadelKeySet::remote(url(), services.clone());
            assert_eq!(code(set.load().await), Some("server_unavailable"), "{body}");
            assert_eq!(stored(&services).await, None);
        }
    }

    #[tokio::test]
    async fn reads_the_server_when_the_shared_cache_holds_such_a_body() {
        for body in unusable() {
            let transport = ZitadelScriptedTransport::default();
            let mut services = services(transport.clone(), ZitadelFixedClock::at(1000));
            let cached = json!({"fetched": 1000, "keys": body.get("keys").unwrap_or(&json!([]))});
            services.cache = Arc::new(Stuck(cached.to_string().into()));
            transport.answer(200, &jwks("k1"));
            let set = ZitadelKeySet::remote(url(), services);
            set.key(Some("k1"), "ES256").await.unwrap();
            assert_eq!(transport.requests().len(), 1);
        }
    }
}

#[tokio::test]
async fn key_set_unavailable() {
    let transport = ZitadelScriptedTransport::default();
    transport.answer(500, &json!({}));
    let set = ZitadelKeySet::remote(url(), services(transport, ZitadelFixedClock::at(1000)));
    let found = set.key(Some("k"), "ES256").await;
    assert_eq!(code(found), Some("server_unavailable"));
}

mod key_set_load {
    use super::*;

    #[tokio::test]
    async fn gives_server_unavailable_when_the_server_cannot_be_reached() {
        let transport = ZitadelScriptedTransport::default();
        transport.fail();
        let set = ZitadelKeySet::remote(url(), services(transport, ZitadelFixedClock::at(1000)));
        assert_eq!(code(set.load().await), Some("server_unavailable"));
    }

    #[tokio::test]
    async fn reads_the_keys_from_the_server() {
        let transport = ZitadelScriptedTransport::default();
        transport.answer(200, &jwks("k1"));
        let set = ZitadelKeySet::remote(
            url(),
            services(transport.clone(), ZitadelFixedClock::at(1000)),
        );
        set.load().await.unwrap();
        assert_eq!(transport.requests().len(), 1);
    }
}

/// Another set has put the old keys into the shared cache. The server has the new one.
async fn rotated(first: &[&str]) {
    let transport = ZitadelScriptedTransport::default();
    let shared = services(transport.clone(), ZitadelFixedClock::at(1000));
    transport.answer(200, &jwks("old"));
    ZitadelKeySet::remote(url(), shared.clone())
        .load()
        .await
        .unwrap();
    let second = ZitadelKeySet::remote(url(), shared);
    transport.answer(200, &jwks("new"));

    for kid in first {
        second.key(Some(kid), "ES256").await.unwrap();
    }

    // Its own fetch holds back the next one. A further request has no answer scripted.
    let unknown = second.key(Some("unknown"), "ES256").await;
    assert_eq!(code(unknown), Some("token_invalid"));
    assert_eq!(transport.requests().len(), 2);
}
mod key_set_fetches_a_rotated_key_after_the_shared_cache {
    use super::*;

    #[tokio::test]
    async fn the_new_key_first() {
        rotated(&["new"]).await;
    }

    #[tokio::test]
    async fn after_the_old_key() {
        rotated(&["old", "new"]).await;
    }
}

/// Answers the first fetch with the key `k1`, and every later one when the gate opens.
#[derive(Clone)]
struct Slow {
    gate: Arc<tokio::sync::Semaphore>,
    asked: Arc<std::sync::atomic::AtomicUsize>,
}

#[async_trait::async_trait]
impl crate::port::ZitadelHttpClient for Slow {
    async fn send(&self, _: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        let first = self.asked.fetch_add(1, std::sync::atomic::Ordering::SeqCst) == 0;
        if !first {
            self.gate.acquire().await.unwrap().forget();
        }
        let keys = jwks(if first { "k1" } else { "k2" });
        Ok(http::Response::new(Bytes::from(keys.to_string())))
    }
}

/// A loaded set whose next fetch hangs.
async fn slow() -> (Slow, ZitadelKeySet) {
    let transport = Slow {
        gate: Arc::new(tokio::sync::Semaphore::new(0)),
        asked: Arc::default(),
    };
    let clock = ZitadelFixedClock::at(1000);
    let set = ZitadelKeySet::remote(url(), services(transport.clone(), clock.clone()));
    set.load().await.unwrap();
    clock.advance(Duration::from_secs(31));
    (transport, set)
}

fn asking(set: &ZitadelKeySet, kid: &'static str) -> tokio::task::JoinHandle<Result<()>> {
    let set = set.clone();
    tokio::spawn(async move { set.key(Some(kid), "ES256").await.map(drop) })
}

async fn until_asked(transport: &Slow, times: usize) {
    while transport.asked.load(std::sync::atomic::Ordering::SeqCst) < times {
        tokio::task::yield_now().await;
    }
}

/// A cache that is down.
struct Down;

/// A cache that keeps one value and takes no other.
struct Stuck(Bytes);

#[async_trait::async_trait]
impl crate::port::ZitadelCache for Stuck {
    async fn get(&self, _: &str) -> Result<Option<Bytes>> {
        Ok(Some(self.0.clone()))
    }
    async fn put(&self, _: &str, _: Bytes, _: Duration) -> Result<()> {
        Err(ZitadelAuthError::unavailable())
    }
    async fn add_if_absent(&self, _: &str, _: Duration) -> Result<bool> {
        Ok(true)
    }
    async fn add_within_limit(
        &self,
        _: &str,
        _: Duration,
        _: &crate::port::ZitadelQuota,
    ) -> Result<crate::port::ZitadelAddOutcome> {
        Ok(crate::port::ZitadelAddOutcome::Added)
    }
}

#[async_trait::async_trait]
impl crate::port::ZitadelCache for Down {
    async fn get(&self, _: &str) -> Result<Option<Bytes>> {
        Err(ZitadelAuthError::unavailable())
    }
    async fn put(&self, _: &str, _: Bytes, _: Duration) -> Result<()> {
        Err(ZitadelAuthError::unavailable())
    }
    async fn add_if_absent(&self, _: &str, _: Duration) -> Result<bool> {
        Err(ZitadelAuthError::unavailable())
    }
    async fn add_within_limit(
        &self,
        _: &str,
        _: Duration,
        _: &crate::port::ZitadelQuota,
    ) -> Result<crate::port::ZitadelAddOutcome> {
        Err(ZitadelAuthError::unavailable())
    }
}

mod key_set_limits_and_entries {
    use super::*;

    #[tokio::test]
    async fn an_unknown_key_is_read_again_only_after_the_window() {
        let (transport, clock, set) = caching();
        set.key(Some("k1"), "ES256").await.unwrap();
        assert_eq!(
            code(set.key(Some("other"), "ES256").await),
            Some("token_invalid")
        );
        assert_eq!(transport.requests().len(), 1);
        clock.advance(Duration::from_secs(29));
        assert_eq!(
            code(set.key(Some("other"), "ES256").await),
            Some("token_invalid")
        );
        assert_eq!(transport.requests().len(), 1);
        clock.advance(Duration::from_secs(2));
        assert_eq!(
            code(set.key(Some("other"), "ES256").await),
            Some("token_invalid")
        );
        assert_eq!(transport.requests().len(), 2);
    }

    #[tokio::test]
    async fn a_known_key_is_still_fresh_at_599_seconds() {
        let (transport, clock, set) = caching();
        set.key(Some("k1"), "ES256").await.unwrap();
        clock.advance(Duration::from_secs(599));
        set.key(Some("k1"), "ES256").await.unwrap();
        assert_eq!(transport.requests().len(), 1);
    }

    #[tokio::test]
    async fn a_known_key_is_read_again_at_601_seconds() {
        let (transport, clock, set) = caching();
        set.key(Some("k1"), "ES256").await.unwrap();
        clock.advance(Duration::from_secs(601));
        set.key(Some("k1"), "ES256").await.unwrap();
        assert_eq!(transport.requests().len(), 2);
    }

    #[tokio::test]
    async fn keeps_the_other_keys_when_one_entry_is_null() {
        let transport = ZitadelScriptedTransport::default();
        let clock = ZitadelFixedClock::at(1000);
        let set = ZitadelKeySet::remote(url(), services(transport.clone(), clock.clone()));
        let mut jwk = ec_signer().public_key().to_jwk();
        jwk["kid"] = "k1".into();
        transport.answer(200, &json!({"keys": [null, jwk]}));
        set.key(Some("k1"), "ES256").await.unwrap();
        assert_eq!(transport.requests().len(), 1);
    }

    #[tokio::test]
    async fn asks_again_at_once_while_it_has_no_key() {
        let transport = ZitadelScriptedTransport::default();
        let clock = ZitadelFixedClock::at(1000);
        let set = ZitadelKeySet::remote(url(), services(transport.clone(), clock.clone()));
        transport.answer(500, &json!({}));
        transport.answer(200, &jwks("k1"));
        assert_eq!(
            code(set.key(Some("k1"), "ES256").await),
            Some("server_unavailable")
        );
        set.key(Some("k1"), "ES256").await.unwrap();
        assert_eq!(transport.requests().len(), 2);
    }
}
