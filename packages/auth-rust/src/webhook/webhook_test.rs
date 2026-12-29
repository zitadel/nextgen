#![allow(clippy::unreadable_literal)]
use super::*;
use crate::jose::{ZitadelJwt, ZitadelPublicKey, ZitadelSigner as _};
use crate::port::ZitadelMemoryCache;
use crate::testkit::{ZitadelFixedClock, ZitadelScriptedTransport, ec_signer, services};
use async_trait::async_trait;
use http_body_util::Full;
use serde_json::json;
use std::fmt::Write as _;

/// A call with a wrong and then the right signature.
fn call(key: &str, body: &str, time: u64) -> http::Request<Full<Bytes>> {
    let mut mac = Hmac::<Sha256>::new_from_slice(key.as_bytes()).unwrap();
    mac.update(format!("{time}.{body}").as_bytes());
    let mut hex = String::new();
    for byte in mac.finalize().into_bytes() {
        let _ = write!(hex, "{byte:02x}");
    }
    http::Request::post("/hook")
        .header(SIGNATURE_HEADER, format!("t={time},v1=00,v1={hex}"))
        .body(Full::new(Bytes::from(body.to_owned())))
        .unwrap()
}

fn verifier(clock: &ZitadelFixedClock) -> ZitadelWebhookVerifier {
    ZitadelWebhookVerifier::new(ZitadelSecret::new("signing"), Arc::new(clock.clone()))
}

fn guarded(clock: &ZitadelFixedClock) -> ZitadelWebhookVerifier {
    let cache = ZitadelMemoryCache::new(clock.clone()).max_entries(10);
    verifier(clock).replay_guard(ZitadelReplayGuard::new(Arc::new(cache)))
}

async fn outcome(
    verifier: &ZitadelWebhookVerifier,
    request: http::Request<Full<Bytes>>,
) -> std::result::Result<Bytes, &'static str> {
    verifier
        .verify(request)
        .await
        .map_err(|e| e.code().as_str())
}

/// A verifier with a replay guard and a small body limit refuses the call.
async fn rejects(request: http::Request<Full<Bytes>>) {
    let verifier = guarded(&ZitadelFixedClock::at(10_000)).body_limit(20);
    assert_eq!(outcome(&verifier, request).await, Err("webhook_invalid"));
}
mod verify {
    use super::*;

    #[tokio::test]
    async fn passes_when_one_of_many_signatures_matches() {
        let verifier = guarded(&ZitadelFixedClock::at(10_000)).body_limit(20);
        let good = outcome(&verifier, call("signing", r#"{"a":1}"#, 10_000)).await;
        assert_eq!(good.unwrap(), r#"{"a":1}"#);
    }

    #[tokio::test]
    async fn replayed() {
        let verifier = guarded(&ZitadelFixedClock::at(10_000));
        let first = outcome(&verifier, call("signing", "{}", 10_000)).await;
        first.unwrap();
        let again = outcome(&verifier, call("signing", "{}", 10_000)).await;
        assert_eq!(again, Err("webhook_invalid"));
    }

    #[tokio::test]
    async fn refuses_a_repeated_call_without_a_configured_guard() {
        let verifier = verifier(&ZitadelFixedClock::at(10_000));
        let first = outcome(&verifier, call("signing", "{}", 10_000)).await;
        first.unwrap();
        let again = outcome(&verifier, call("signing", "{}", 10_000)).await;
        assert_eq!(again, Err("webhook_invalid"));
    }

    #[tokio::test]
    async fn accepts_a_repeated_call_when_the_guard_is_off() {
        let verifier = verifier(&ZitadelFixedClock::at(10_000)).without_replay_guard();
        let first = outcome(&verifier, call("signing", "{}", 10_000)).await;
        first.unwrap();
        let again = outcome(&verifier, call("signing", "{}", 10_000)).await;
        assert_eq!(again.unwrap(), "{}");
    }

    #[tokio::test]
    async fn wrong_key() {
        rejects(call("other", "{}", 10_000)).await;
    }

    #[tokio::test]
    async fn old() {
        rejects(call("signing", "{}", 10_000 - 3600)).await;
    }

    #[tokio::test]
    async fn refuses_a_old_call() {
        rejects(call("signing", "{}", 10_000 - 301)).await;
    }

    #[tokio::test]
    async fn refuses_a_changed_call() {
        let mut tampered = call("signing", r#"{"a":2}"#, 10_000);
        *tampered.body_mut() = Full::new(Bytes::from_static(br#"{"a":3}"#));
        rejects(tampered).await;
    }

    #[tokio::test]
    async fn without_the_header() {
        let mut missing = call("signing", "{}", 10_000);
        missing.headers_mut().remove(SIGNATURE_HEADER);
        rejects(missing).await;
    }

    #[tokio::test]
    async fn refuses_a_too_large_call() {
        let large = format!(r#"{{"a":"{}"}}"#, "x".repeat(30));
        rejects(call("signing", &large, 10_000)).await;
    }

    #[tokio::test]
    async fn not_json() {
        rejects(call("signing", "nonsense", 10_000)).await;
    }

    #[tokio::test]
    async fn refuses_a_from_the_future_call() {
        rejects(call("signing", "{}", 10_000 + 301)).await;
    }

    #[tokio::test]
    async fn refuses_a_encrypted_without_a_decrypter_call() {
        rejects(call("signing", "a.b.c.d.e", 10_000)).await;
    }

    #[tokio::test]
    async fn returns_the_signed_body() {
        let verifier = guarded(&ZitadelFixedClock::at(10_000));
        let body = outcome(&verifier, call("signing", r#"{"a":1}"#, 10_000)).await;
        assert_eq!(body.unwrap(), r#"{"a":1}"#);
    }

    #[tokio::test]
    async fn is_refused_when_none_of_many_signatures_matches() {
        let mut request = call("signing", "{}", 10_000);
        request
            .headers_mut()
            .insert(SIGNATURE_HEADER, "t=10000,v1=00,v1=ff".parse().unwrap());
        rejects(request).await;
    }

    #[tokio::test]
    async fn refuses_a_repeated_call_and_one_without_a_signature() {
        let verifier = guarded(&ZitadelFixedClock::at(10_000));
        outcome(&verifier, call("signing", "1", 10_000))
            .await
            .unwrap();
        let again = outcome(&verifier, call("signing", "1", 10_000)).await;
        assert_eq!(again, Err("webhook_invalid"));
        let mut missing = call("signing", "a", 10_000);
        missing.headers_mut().remove(SIGNATURE_HEADER);
        let unsigned = outcome(&verifier, missing).await;
        assert_eq!(unsigned, Err("webhook_invalid"));
    }

    #[tokio::test]
    async fn is_refused() {
        let verifier = verifier(&ZitadelFixedClock::at(1000));
        let got = outcome(&verifier, call("signing", "plain", 1000)).await;
        assert_eq!(got, Err("webhook_invalid"));
    }

    #[tokio::test]
    async fn an_empty_secret() {
        let clock = Arc::new(ZitadelFixedClock::at(10_000));
        let empty = ZitadelWebhookVerifier::new(ZitadelSecret::new(""), clock);
        let got = outcome(&empty, call("", "{}", 10_000)).await;
        assert_eq!(got, Err("config_invalid"));
    }
}

// The header is not signed, so a captured call with one more value in it is the same call.
mod a_changed_header_is_still_a_replay {
    use super::*;

    #[tokio::test]
    async fn is_refused_when_the_header_has_one_more_signature() {
        let verifier = guarded(&ZitadelFixedClock::at(1000));
        outcome(&verifier, call("signing", "{}", 1000))
            .await
            .unwrap();
        let mut again = call("signing", "{}", 1000);
        let header = again.headers()[SIGNATURE_HEADER].to_str().unwrap();
        let changed = format!("{header},v1=ff").parse().unwrap();
        again.headers_mut().insert(SIGNATURE_HEADER, changed);
        assert_eq!(outcome(&verifier, again).await, Err("webhook_invalid"));
    }

    #[test]
    fn the_replay_entry_holds_the_signed_data_only() {
        let signed = crate::jose::encode(&crate::jose::sha256(b"1.a"));
        assert_eq!(replay_value("1", b"a"), signed);
    }
}

/// Opens `a.b.c.d.e` as the given content.
struct Opens(String);

#[async_trait]
impl ZitadelDecrypter for Opens {
    async fn decrypt(&self, token: &[u8]) -> Result<Vec<u8>> {
        if token == b"a.b.c.d.e" {
            Ok(self.0.clone().into_bytes())
        } else {
            Err(ZitadelAuthError::token_invalid("jwe"))
        }
    }
}

async fn signed_user() -> (String, ZitadelKeySet) {
    let signer = ec_signer();
    let token = ZitadelJwt::sign(&signer, json!({}), &json!({"user": "ada"}))
        .await
        .unwrap();
    let keys: Vec<ZitadelPublicKey> = vec![signer.public_key().clone()];
    (token, ZitadelKeySet::fixed(keys))
}

/// The answer to the encrypted `body`, when the decrypter opens `a.b.c.d.e` as `content`.
async fn answer_to(
    content: String,
    keys: ZitadelKeySet,
    body: &str,
) -> std::result::Result<Bytes, &'static str> {
    let clock = ZitadelFixedClock::at(1000);
    let verifier = verifier(&clock).decrypter(Opens(content), keys);
    outcome(&verifier, call("signing", body, 1000)).await
}
mod encrypted_body {
    use super::*;
    use crate::testkit::keys;

    #[tokio::test]
    async fn opens_an_encrypted_body_only_with_a_good_signature_inside() {
        let (token, keys_good) = signed_user().await;
        let opened = answer_to(token, keys_good, "a.b.c.d.e").await;
        assert_eq!(opened, Ok(Bytes::from_static(br#"{"user":"ada"}"#)));

        let (_, keys_other) = signed_user().await;
        let other = ZitadelJwt::sign(&keys::signer("rsa"), json!({}), &json!({"user": "eve"}))
            .await
            .unwrap();
        let refused = answer_to(other, keys_other, "a.b.c.d.e").await;
        assert_eq!(refused, Err("webhook_invalid"));
    }

    #[tokio::test]
    async fn opened() {
        let (token, keys) = signed_user().await;
        let got = answer_to(token, keys, "a.b.c.d.e").await;
        assert_eq!(got, Ok(Bytes::from_static(br#"{"user":"ada"}"#)));
    }

    #[tokio::test]
    async fn cannot_open() {
        let (token, keys) = signed_user().await;
        let got = answer_to(token, keys, "x.y.z.w.v").await;
        assert_eq!(got, Err("webhook_invalid"));
    }

    #[tokio::test]
    async fn not_signed() {
        let (_, keys) = signed_user().await;
        let got = answer_to(r#"{"user":"ada"}"#.to_owned(), keys, "a.b.c.d.e").await;
        assert_eq!(got, Err("webhook_invalid"));
    }

    #[tokio::test]
    async fn bad_signature() {
        let (token, keys) = signed_user().await;
        let bad = format!("{}AAAA", &token[..token.len() - 4]);
        let got = answer_to(bad, keys, "a.b.c.d.e").await;
        assert_eq!(got, Err("webhook_invalid"));
    }

    #[tokio::test]
    async fn passes_on_that_the_keys_cannot_be_read_now() {
        let (token, _) = signed_user().await;
        let transport = ZitadelScriptedTransport::default();
        transport.fail();
        let remote = ZitadelKeySet::remote(
            "https://issuer.test/keys".parse().unwrap(),
            services(transport, ZitadelFixedClock::at(1000)),
        );
        let got = answer_to(token, remote, "a.b.c.d.e").await;
        assert_eq!(got, Err("server_unavailable"));
    }

    #[tokio::test]
    async fn an_expired_token_is_refused() {
        let signer = ec_signer();
        let token = ZitadelJwt::sign(&signer, json!({}), &json!({"exp": 1}))
            .await
            .unwrap();
        let keys = ZitadelKeySet::fixed(vec![signer.public_key().clone()]);
        let got = answer_to(token, keys, "a.b.c.d.e").await;
        assert_eq!(got, Err("webhook_invalid"));
    }

    #[tokio::test]
    async fn a_token_that_is_not_yet_valid_is_refused() {
        let signer = ec_signer();
        let token = ZitadelJwt::sign(&signer, json!({}), &json!({"nbf": 5000}))
            .await
            .unwrap();
        let keys = ZitadelKeySet::fixed(vec![signer.public_key().clone()]);
        let got = answer_to(token, keys, "a.b.c.d.e").await;
        assert_eq!(got, Err("webhook_invalid"));
    }

    #[tokio::test]
    async fn white_space_around_the_body_is_refused() {
        let (token, keys) = signed_user().await;
        let got = answer_to(token, keys, "a.b.c.d.e\n").await;
        assert_eq!(got, Err("webhook_invalid"));
    }

    #[tokio::test]
    async fn refuses_a_body_that_is_not_encrypted() {
        let (token, keys) = signed_user().await;
        let got = answer_to(token, keys, r#"{"user":"eve"}"#).await;
        assert_eq!(got, Err("webhook_invalid"));
    }
}

#[tokio::test]
async fn webhook_vectors() {
    let vectors = json_webhook();
    let clock = Arc::new(ZitadelFixedClock::at(vectors["now"].as_u64().unwrap()));
    let secret = ZitadelSecret::new(vectors["secret"].as_str().unwrap());
    let tolerance = Duration::from_secs(vectors["toleranceSeconds"].as_u64().unwrap());
    let verifier = ZitadelWebhookVerifier::new(secret, clock)
        .tolerance(tolerance)
        .without_replay_guard();
    let name = vectors["headerName"].as_str().unwrap();
    for case in json_webhook()
        .pointer("/cases")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let body = Bytes::from(case["body"].as_str().unwrap().to_owned());
        let request = http::Request::post("/hook")
            .header(name, case["header"].as_str().unwrap())
            .body(Full::new(body))
            .unwrap();
        let valid = outcome(&verifier, request).await.is_ok();
        assert_eq!(Some(valid), case["valid"].as_bool(), "{}", case["name"]);
    }
}

// A call with a time ahead of this clock stays fresh for twice the tolerance.
async fn replayed_after(millis: u64) {
    let clock = ZitadelFixedClock::at(1000);
    let verifier = guarded(&clock).tolerance(Duration::from_secs(60));
    outcome(&verifier, call("signing", "{}", 1060))
        .await
        .unwrap();
    clock.advance(Duration::from_millis(millis));
    let again = outcome(&verifier, call("signing", "{}", 1060)).await;
    assert_eq!(again, Err("webhook_invalid"));
}
mod a_replay_at_the_last_moment_is_refused {
    use super::*;

    #[tokio::test]
    async fn is_refused_at_the_last_moment_of_its_window() {
        replayed_after(120_000).await;
    }

    #[tokio::test]
    async fn just_before_the_next_second() {
        replayed_after(120_999).await;
    }
}

fn json_webhook() -> serde_json::Value {
    serde_json::json!({ "cases": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("valid"), "header": serde_json::Value::from("t=1800000000,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3"), "body": serde_json::Value::from("{\"event\":\"user.created\"}"), "valid": serde_json::Value::Bool(true) }), serde_json::json!({ "name": serde_json::Value::from("second signature matches"), "header": serde_json::Value::from("t=1800000000,v1=00,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3"), "body": serde_json::Value::from("{\"event\":\"user.created\"}"), "valid": serde_json::Value::Bool(true) }), serde_json::json!({ "name": serde_json::Value::from("changed body"), "header": serde_json::Value::from("t=1800000000,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3"), "body": serde_json::Value::from("{\"event\":\"user.created\"} "), "valid": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("old"), "header": serde_json::Value::from("t=1799999699,v1=579a357686e0a21dc7339e2f8b8c90a405127fda915de0b72ef6202b51ca2aea"), "body": serde_json::Value::from("{\"event\":\"user.created\"}"), "valid": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("future"), "header": serde_json::Value::from("t=1800000301,v1=0309d909d848bec6902b7135f2372c751e5dbecc5e3a971fc27a8f6143dbbc67"), "body": serde_json::Value::from("{\"event\":\"user.created\"}"), "valid": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("no time"), "header": serde_json::Value::from("v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3"), "body": serde_json::Value::from("{\"event\":\"user.created\"}"), "valid": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("no signature"), "header": serde_json::Value::from("t=1800000000"), "body": serde_json::Value::from("{\"event\":\"user.created\"}"), "valid": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("not JSON"), "header": serde_json::Value::from("t=1800000000,v1=adc4ba224346f38053231b23e084113196a32df10ad1bca69b8a664b1b2aeae5"), "body": serde_json::Value::from("x"), "valid": serde_json::Value::Bool(false) })]), "headerName": serde_json::Value::from("ZITADEL-Signature"), "now": serde_json::Value::from(1800000000), "secret": serde_json::Value::from("0123456789abcdef0123456789abcdef"), "toleranceSeconds": serde_json::Value::from(300) })
}
