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
    async fn finds_its_key() {
        fixed().key(Some("a"), "ES256").await.unwrap();
    }

    #[tokio::test]
    async fn refuses_another_algorithm() {
        let got = fixed().key(Some("a"), "RS256").await;
        assert_eq!(code(got), Some("token_invalid"));
    }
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
    async fn an_unreachable_server() {
        let transport = ZitadelScriptedTransport::default();
        transport.fail();
        let set = ZitadelKeySet::remote(url(), services(transport, ZitadelFixedClock::at(1000)));
        assert_eq!(code(set.load().await), Some("server_unavailable"));
    }

    #[tokio::test]
    async fn reads_the_keys() {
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
