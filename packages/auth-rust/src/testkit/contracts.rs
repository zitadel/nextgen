//! The contract tests. Every implementation of a trait of the library must pass the contract
//! of that trait, also the ones of an application. A contract panics when it does not hold.
//! Run them in a `tokio` test.

// A failed contract shows which rule broke. The value adds nothing.
#![allow(clippy::assert_is_empty)]

use std::collections::HashMap;
use std::sync::Arc;
use std::sync::atomic::{AtomicUsize, Ordering};
use std::time::Duration;

use bytes::Bytes;

use crate::authorize::{ZitadelAuthorizeAnswer, ZitadelAuthorizeRequest, ZitadelAuthorizeStep};
#[cfg(feature = "mcp")]
use crate::client::{ZitadelRegistration, ZitadelTokenStore};
use crate::credential::{
    ZitadelAccessToken, ZitadelCredential, ZitadelRefreshToken, ZitadelTokenRequest,
};
use crate::dialect::{ZitadelDialect, ZitadelExpectation, ZitadelTokenVerifier};
use crate::grant::{ZitadelGrant, ZitadelTokenSet};
use crate::guard::{ZitadelGuard, ZitadelGuardRequest, ZitadelGuardResult};
use crate::identifier::{ZitadelAudience, ZitadelSessionId};
use crate::jose::{
    ZitadelAlgorithm, ZitadelClaims, ZitadelDecrypter, ZitadelPublicKey, ZitadelSigner,
    ZitadelStandardAlgorithms,
};
use crate::login::ZitadelLoginHook;
use crate::logout::ZitadelLogoutReceiver;
#[cfg(feature = "mcp")]
use crate::metadata::ZitadelServerMetadata;
use crate::permission::{ZitadelDecider, ZitadelQuestion};
use crate::port::{ZitadelAddOutcome, ZitadelCache, ZitadelClock, ZitadelLocker, ZitadelQuota};
use crate::proof::{ZitadelProofChecker, ZitadelProofSender};
use crate::session::{
    ZitadelSessionIndex, ZitadelUserSession, ZitadelUserSessionRecord, ZitadelUserSessionSource,
    ZitadelUserSessionStore,
};
use crate::token::ZitadelTokenSource;

/// A key that no other run used, so that a shared store can be tested more than once.
fn unique(key: &str) -> String {
    static COUNT: AtomicUsize = AtomicUsize::new(0);
    let now = std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .map_or(0, |d| d.as_nanos());
    let count = COUNT.fetch_add(1, Ordering::Relaxed);
    format!("contract:{now}:{count}:{key}")
}

/// The contract of [`ZitadelCache`]. It waits about one second for a value to expire.
pub async fn test_cache(cache: Arc<dyn ZitadelCache>) {
    let missing = unique("missing");
    assert!(cache.get(&missing).await.expect("holds").is_none());
    let key = unique("value");
    cache
        .put(&key, Bytes::from_static(b"v"), Duration::from_secs(1))
        .await
        .expect("holds");
    assert_eq!(
        cache.get(&key).await.expect("holds").as_deref(),
        Some(&b"v"[..])
    );
    tokio::time::sleep(Duration::from_millis(1100)).await;
    assert!(
        cache.get(&key).await.expect("holds").is_none(),
        "a value expires"
    );

    let key = unique("add");
    let adds: Vec<_> = (0..1000)
        .map(|_| {
            let (cache, key) = (Arc::clone(&cache), key.clone());
            tokio::spawn(async move { cache.add_if_absent(&key, Duration::from_mins(1)).await })
        })
        .collect();
    let mut added = 0;
    for add in adds {
        added += usize::from(add.await.expect("holds").expect("holds"));
    }
    assert_eq!(added, 1, "one of 1000 parallel adds wins");

    adds_exactly_the_limit_of_100_parallel_keys_of_one_owner(&cache).await;
    finds_a_present_key_at_the_limit_and_keeps_other_owners_free(cache.as_ref()).await;
    does_not_count_an_expired_key(cache.as_ref()).await;
}

fn quota(name: &str, limit: usize) -> ZitadelQuota {
    ZitadelQuota {
        owner: unique(name),
        limit,
    }
}

async fn within(
    cache: &dyn ZitadelCache,
    key: &str,
    life: Duration,
    quota: &ZitadelQuota,
) -> ZitadelAddOutcome {
    cache
        .add_within_limit(key, life, quota)
        .await
        .expect("holds")
}

async fn adds_exactly_the_limit_of_100_parallel_keys_of_one_owner(cache: &Arc<dyn ZitadelCache>) {
    let owner = quota("owner", 10);
    let adds: Vec<_> = (0..100)
        .map(|_| {
            let (cache, key, owner) = (Arc::clone(cache), unique("key"), owner.clone());
            tokio::spawn(async move {
                within(cache.as_ref(), &key, Duration::from_mins(1), &owner).await
            })
        })
        .collect();
    let mut outcomes = Vec::new();
    for add in adds {
        outcomes.push(add.await.expect("holds"));
    }
    let count = |wanted| outcomes.iter().filter(|one| **one == wanted).count();
    assert_eq!(count(ZitadelAddOutcome::Added), 10, "not exactly the limit");
    assert_eq!(
        count(ZitadelAddOutcome::OverLimit),
        90,
        "not over the limit"
    );
}

async fn finds_a_present_key_at_the_limit_and_keeps_other_owners_free(cache: &dyn ZitadelCache) {
    let (key, owner, other) = (unique("key"), quota("owner", 1), quota("other", 1));
    let minute = Duration::from_mins(1);
    let first = within(cache, &key, minute, &owner).await;
    assert_eq!(first, ZitadelAddOutcome::Added, "not added");
    let again = within(cache, &key, minute, &owner).await;
    assert_eq!(again, ZitadelAddOutcome::Present, "a repeat is not found");
    let more = within(cache, &unique("key"), minute, &owner).await;
    assert_eq!(
        more,
        ZitadelAddOutcome::OverLimit,
        "the limit does not hold"
    );
    let kept = within(cache, &key, minute, &owner).await;
    assert_eq!(kept, ZitadelAddOutcome::Present, "a used key was removed");
    let another = within(cache, &unique("key"), minute, &other).await;
    assert_eq!(
        another,
        ZitadelAddOutcome::Added,
        "another owner is refused"
    );
}

async fn does_not_count_an_expired_key(cache: &dyn ZitadelCache) {
    let owner = quota("owner", 1);
    let second = Duration::from_secs(1);
    within(cache, &unique("key"), second, &owner).await;
    tokio::time::sleep(Duration::from_millis(1100)).await;
    let next = within(cache, &unique("key"), second, &owner).await;
    assert_eq!(next, ZitadelAddOutcome::Added, "no room");
}

/// The contract of [`ZitadelClock`]: the time never goes back.
pub async fn test_clock(clock: &dyn ZitadelClock) {
    let first = clock.now();
    tokio::time::sleep(Duration::from_millis(5)).await;
    assert!(clock.now() >= first, "the time goes back");
}

/// The contract of [`ZitadelLocker`]: 200 jobs on one key all run, and never two at once.
pub async fn test_locker(locker: Arc<dyn ZitadelLocker>) {
    let key = unique("lock");
    let running = Arc::new(AtomicUsize::new(0));
    let jobs: Vec<_> = (0..200)
        .map(|_| {
            let (locker, key, running) = (Arc::clone(&locker), key.clone(), Arc::clone(&running));
            tokio::spawn(async move {
                let lease = locker
                    .lock(&key, Duration::from_mins(1), Duration::from_mins(1))
                    .await
                    .expect("every job gets the lock");
                assert_eq!(
                    running.fetch_add(1, Ordering::SeqCst),
                    0,
                    "two jobs at once"
                );
                tokio::task::yield_now().await;
                running.fetch_sub(1, Ordering::SeqCst);
                lease.release().await;
            })
        })
        .collect();
    for job in jobs {
        job.await.expect("holds");
    }
    let held = locker
        .lock(&key, Duration::from_mins(1), Duration::from_secs(1))
        .await
        .expect("holds");
    assert!(held.is_held());
    let second = locker
        .lock(&key, Duration::from_mins(1), Duration::from_millis(50))
        .await;
    assert!(second.is_err(), "a waiter gives up");
    held.release().await;
    let short = locker
        .lock(&key, Duration::from_millis(50), Duration::from_secs(1))
        .await
        .expect("holds");
    tokio::time::sleep(Duration::from_millis(100)).await;
    assert!(!short.is_held(), "a lease ends");
    short.release().await;
}

/// The contract of [`ZitadelAlgorithm`], with a valid signature of the data.
pub fn test_algorithm(
    algorithm: &dyn ZitadelAlgorithm,
    key: &ZitadelPublicKey,
    data: &[u8],
    signature: &[u8],
) {
    assert!(!algorithm.name().is_empty() && algorithm.name() != "none");
    algorithm
        .verify(key, data, signature)
        .expect("a valid signature passes");
    let mut changed = signature.to_vec();
    changed[signature.len() / 2] ^= 1;
    assert!(algorithm.verify(key, data, &changed).is_err());
    let mut longer = data.to_vec();
    longer.push(b'x');
    assert!(algorithm.verify(key, &longer, signature).is_err());
    assert!(algorithm.verify(key, data, &[]).is_err());
}

/// The examples of RFC 7515 appendix A.3 and RFC 8037 appendix A.4: a public key, the signed
/// bytes and the signature.
const PUBLISHED: [(&str, &str, &str); 2] = [
    (
        r#"{"kty":"EC","crv":"P-256","alg":"ES256","x":"f83OJ3D2xF1Bg8vub9tLe1gHMzV76e8Tus9uPHvRVEU","y":"x_FEzRu9m36HLN_tue659LNpXW6pCyStikYjKIWI5a0"}"#,
        "eyJhbGciOiJFUzI1NiJ9.eyJpc3MiOiJqb2UiLA0KICJleHAiOjEzMDA4MTkzODAsDQogImh0dHA6Ly9leGFtcGxlLmNvbS9pc19yb290Ijp0cnVlfQ",
        "DtEhU3ljbEg8L38VWAfUAqOyKAM6-Xx-F4GawxaepmXFCgfTjDxw5djxLa8ISlSApmWQxfKTUJqPP3-Kg6NU1Q",
    ),
    (
        r#"{"kty":"OKP","crv":"Ed25519","alg":"EdDSA","x":"11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo"}"#,
        "eyJhbGciOiJFZERTQSJ9.RXhhbXBsZSBvZiBFZDI1NTE5IHNpZ25pbmc",
        "hgyY0il_MGCjP0JzlnLWG1PPOt7-09PGcvMg3AIbQR6dWbhijcNR4ki4iylGjg5BhVsPt9g7sVvpAr_MuM0KAg",
    ),
];

/// The contract of [`ZitadelSigner`]: its signatures verify with its public key, and have the
/// form of RFC 7518.
pub async fn test_signer(signer: &dyn ZitadelSigner, algorithm: &dyn ZitadelAlgorithm) {
    let data = b"header.payload";
    let signature = signer.sign(data).await.expect("the signer signs");
    test_algorithm(algorithm, signer.public_key(), data, &signature);
    // An ECDSA signature is r and s side by side, not DER.
    let size = match algorithm.name() {
        "ES256" => Some(64),
        "ES384" => Some(96),
        "ES512" => Some(132),
        _ => None,
    };
    if let Some(size) = size {
        assert_eq!(signature.len(), size, "signature length");
    }
    for (key, input, signature) in PUBLISHED {
        let jwk = serde_json::from_str(key).expect("a key");
        let key = ZitadelPublicKey::from_jwk(&jwk).expect("a key");
        let algorithm = ZitadelStandardAlgorithms::all()
            .into_iter()
            .find(|a| a.name() == key.algorithm())
            .expect("a known algorithm");
        let signature = crate::jose::decode(signature).expect("base64url");
        test_algorithm(algorithm.as_ref(), &key, input.as_bytes(), &signature);
    }
}

/// The contract of [`ZitadelDecrypter`], with a token for its key.
pub async fn test_decrypter(decrypter: &dyn ZitadelDecrypter, token: &[u8], plaintext: &[u8]) {
    assert_eq!(decrypter.decrypt(token).await.expect("opens"), plaintext);
    let mut changed = token.to_vec();
    let at = changed.iter().rposition(|b| *b == b'.').unwrap_or_default() + 3;
    changed[at] = if changed[at] == b'A' { b'B' } else { b'A' };
    for bad in [changed.as_slice(), b"a.b.c.d.e", b""] {
        assert!(
            decrypter.decrypt(bad).await.is_err(),
            "a changed token opens"
        );
    }
}

/// The contract of [`ZitadelCredential`]: it adds the proof and keeps the request.
pub async fn test_credential(credential: &dyn ZitadelCredential) {
    for _ in 0..2 {
        let request = ZitadelTokenRequest {
            client_id: "app".parse().expect("a client ID"),
            issuer: "https://id.example.com".parse().expect("an issuer"),
            endpoint: "https://id.example.com/oauth/v2/token"
                .parse()
                .expect("an address"),
            headers: http::HeaderMap::new(),
            form: vec![("grant_type".into(), "client_credentials".into())],
        };
        let out = credential.authenticate(request).await.expect("a proof");
        assert!(
            out.form
                .iter()
                .any(|(n, v)| n == "grant_type" && v == "client_credentials"),
            "the request is lost"
        );
        assert_eq!(out.endpoint.path(), "/oauth/v2/token");
    }
}

/// The contract of [`ZitadelProofSender`].
pub async fn test_proof_sender(sender: &dyn ZitadelProofSender) {
    let token = ZitadelAccessToken::new("access");
    let request = http::Request::post("https://api.example.com/orders?page=1")
        .body(Bytes::from_static(br#"{"a":1}"#))
        .expect("a request");
    let out = sender
        .prove(request, Some(&token), Some("nonce"))
        .await
        .expect("a proof");
    assert!(!out.headers().is_empty(), "no proof is added");
    assert_eq!(out.method(), http::Method::POST);
    assert_eq!(out.uri(), "https://api.example.com/orders?page=1");
    assert_eq!(out.body().as_ref(), br#"{"a":1}"#);
}

/// The contract of [`ZitadelProofChecker`]. `proven` builds a fresh request with a valid
/// proof for the claims.
pub async fn test_proof_checker(
    checker: &dyn ZitadelProofChecker,
    claims: &ZitadelClaims,
    proven: impl Fn() -> (http::request::Parts, Bytes),
) {
    let (parts, body) = proven();
    checker
        .check(&parts, &body, claims)
        .await
        .expect("a valid proof passes");
    let (mut other, body) = proven();
    other.method = http::Method::DELETE;
    assert!(checker.check(&other, &body, claims).await.is_err());
    let (bare, ()) = http::Request::get("https://api.example.com/")
        .body(())
        .expect("a request")
        .into_parts();
    assert!(checker.check(&bare, &Bytes::new(), claims).await.is_err());
}

/// The contract of [`ZitadelAuthorizeStep`]: what it prepares, it accepts, and it keeps the
/// parameters of earlier steps.
pub async fn test_authorize_step(step: &dyn ZitadelAuthorizeStep) {
    let request = ZitadelAuthorizeRequest::new(
        "https://id.example.com/authorize"
            .parse()
            .expect("an address"),
    )
    .parameter("client_id", "app")
    .expect("a parameter");
    let out = step.prepare(request).await.expect("a request");
    assert_eq!(out.get("client_id"), Some("app"), "a parameter is lost");
    let mut answer = HashMap::from([("code".to_owned(), "c".to_owned())]);
    if let Some(state) = out.get("state") {
        answer.insert("state".into(), state.to_owned());
    }
    step.accept(ZitadelAuthorizeAnswer::new(answer))
        .await
        .expect("its own answer passes");
}

/// The contract of [`ZitadelGrant`].
pub async fn test_grant(grant: &dyn ZitadelGrant) {
    for _ in 0..2 {
        let form = grant.parameters().await.expect("parameters");
        assert!(form.iter().any(|(n, v)| n == "grant_type" && !v.is_empty()));
        for secret in ["client_id", "client_secret", "client_assertion"] {
            assert!(
                !form.iter().any(|(n, _)| n == secret),
                "the credential adds {secret}, not the grant"
            );
        }
    }
}

/// The contract of [`ZitadelTokenSource`].
pub async fn test_token_source(source: &dyn ZitadelTokenSource) {
    for _ in 0..2 {
        assert!(!source.token().await.expect("a token").reveal().is_empty());
    }
}

pub(super) fn session() -> ZitadelUserSession {
    let mut tokens = ZitadelTokenSet::new(ZitadelAccessToken::new("access"), u64::MAX / 2);
    tokens.refresh_token = Some(ZitadelRefreshToken::new("refresh"));
    let now = std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .map_or(0, |d| d.as_secs());
    ZitadelUserSession::new(
        unique("session").parse().expect("an ID"),
        "ada".parse().expect("an ID"),
        tokens,
        now,
    )
}

/// The contract of [`ZitadelLoginHook`]: it keeps the user, or refuses with an error.
pub async fn test_login_hook(hook: &dyn ZitadelLoginHook) {
    let before = session();
    let (id, user) = (before.id.clone(), before.user_id.clone());
    if let Ok(after) = hook.after_login(before).await {
        assert!(after.id == id && after.user_id == user, "another session");
    }
}

fn parts(cookies: &[http::HeaderValue]) -> http::request::Parts {
    let pairs: Vec<&str> = cookies
        .iter()
        .filter_map(|v| v.to_str().ok()?.split(';').next())
        .filter(|pair| !pair.ends_with('='))
        .collect();
    http::Request::get("/")
        .header(http::header::COOKIE, pairs.join("; "))
        .body(())
        .expect("a request")
        .into_parts()
        .0
}

/// The contract of [`ZitadelUserSessionSource`].
pub async fn test_session_source(source: &dyn ZitadelUserSessionSource) {
    assert!(source.load(&parts(&[])).await.expect("loads").is_none());
    let cookies = source.save(&session()).await.expect("saves");
    assert!(!cookies.is_empty());
    for cookie in &cookies {
        let text = cookie.to_str().unwrap_or_default();
        assert!(text.contains("HttpOnly") && text.contains("Path=/") && !text.contains("Domain"));
    }
    let loaded = source
        .load(&parts(&cookies))
        .await
        .expect("loads")
        .expect("a session");
    assert_eq!(loaded.user_id.as_str(), "ada");
    let ended = source.end(loaded).await.expect("ends");
    assert!(
        ended
            .iter()
            .any(|c| c.to_str().unwrap_or_default().contains("Max-Age=0")),
        "the cookie is not cleared"
    );
}

fn record(name: &str, user: &str) -> ZitadelUserSessionRecord {
    ZitadelUserSessionRecord {
        id: unique(name).parse::<ZitadelSessionId>().expect("an ID"),
        user_id: user.parse().expect("an ID"),
        server_session_id: unique(name).parse().ok(),
        sealed: Bytes::from_static(b"sealed"),
        expires_at: u64::MAX / 2,
    }
}

/// The contract of [`ZitadelUserSessionStore`].
pub async fn test_session_store(store: &dyn ZitadelUserSessionStore) {
    let mut one = record("one", &unique("user"));
    let found = |id: ZitadelSessionId| async move { store.read(&id).await.expect("reads") };
    assert!(found(one.id.clone()).await.is_none());
    assert!(!store.update_if_present(one.clone()).await.expect("updates"));
    store.create(one.clone()).await.expect("creates");
    let read = found(one.id.clone()).await.expect("a record");
    assert!(read.user_id == one.user_id && read.sealed == one.sealed);
    one.sealed = Bytes::from_static(b"renewed");
    assert!(store.update_if_present(one.clone()).await.expect("updates"));
    assert_eq!(
        found(one.id.clone()).await.expect("a record").sealed,
        one.sealed
    );
    for _ in 0..2 {
        store.delete(&one.id).await.expect("deletes");
    }
    // A renewal that ends after a logout must not bring the session back.
    assert!(!store.update_if_present(one.clone()).await.expect("updates"));
    assert!(found(one.id.clone()).await.is_none());
}

/// A session store that can find the sessions of a user.
pub trait ZitadelIndexedStore: ZitadelUserSessionStore + ZitadelSessionIndex {}

impl<T: ZitadelUserSessionStore + ZitadelSessionIndex> ZitadelIndexedStore for T {}

/// The contract of [`ZitadelSessionIndex`].
pub async fn test_session_index<S: ZitadelIndexedStore>(store: &S) {
    let user = unique("user");
    let records = [
        record("one", &user),
        record("two", &user),
        record("other", &unique("someone-else")),
    ];
    for one in &records {
        store.create(one.clone()).await.expect("creates");
    }
    let alive = || async {
        let mut alive = [false; 3];
        for (i, one) in records.iter().enumerate() {
            alive[i] = store.read(&one.id).await.expect("reads").is_some();
        }
        alive
    };
    let sid = records[0]
        .server_session_id
        .clone()
        .expect("a server session");
    store.delete_by_server_session(&sid).await.expect("deletes");
    assert_eq!(alive().await, [false, true, true]);
    store
        .delete_by_user(&records[0].user_id)
        .await
        .expect("deletes");
    assert_eq!(alive().await, [false, false, true]);
    store
        .delete_by_user(&"nobody".parse().expect("an ID"))
        .await
        .expect("no record is no error");
}

/// The contract of [`ZitadelLogoutReceiver`]: it refuses what is not a logout message.
pub async fn test_logout_receiver(receiver: &dyn ZitadelLogoutReceiver) {
    let requests = [
        (http::Method::GET, ""),
        (http::Method::POST, ""),
        (http::Method::POST, "logout_token=nonsense"),
        (http::Method::POST, "logout_token=eyJhbGciOiJub25lIn0.e30."),
    ];
    for (method, body) in requests {
        let request = http::Request::builder()
            .method(method)
            .uri("/")
            .header(
                http::header::CONTENT_TYPE,
                "application/x-www-form-urlencoded",
            )
            .body(Bytes::from_static(body.as_bytes()))
            .expect("a request");
        let status = receiver.receive(request).await.status();
        assert!(
            status.is_client_error() || status.is_server_error(),
            "{body}"
        );
    }
}

/// The contract of [`ZitadelTokenVerifier`], with a token that meets the expectation.
pub async fn test_token_verifier(
    verifier: &dyn ZitadelTokenVerifier,
    valid: &ZitadelAccessToken,
    want: &ZitadelExpectation,
) {
    verifier.verify(valid, want).await.expect("a valid token");
    let another: ZitadelAudience = "https://another.example.com".parse().expect("an audience");
    let other = ZitadelExpectation::new(want.issuer.clone(), [another]).expect("an expectation");
    assert!(verifier.verify(valid, &other).await.is_err(), "audience");
    let nonsense = ZitadelAccessToken::new("nonsense");
    assert!(verifier.verify(&nonsense, want).await.is_err());
}

/// The contract of [`ZitadelDecider`]: one answer for each question, in order, and the same
/// answers again.
pub async fn test_decider(decider: &dyn ZitadelDecider, questions: &[ZitadelQuestion]) {
    assert!(decider.decide(&[]).await.expect("no question").is_empty());
    let first = decider.decide(questions).await.expect("answers");
    assert_eq!(first.len(), questions.len());
    let again = decider.decide(questions).await.expect("answers");
    let allowed = |a: &[crate::permission::ZitadelAnswer]| -> Vec<bool> {
        a.iter().map(|a| a.allowed).collect()
    };
    assert_eq!(allowed(&first), allowed(&again));
}

/// The contract of [`ZitadelGuard`]: a request without a session or a token does not pass.
pub async fn test_guard(guard: &dyn ZitadelGuard) {
    for method in [http::Method::GET, http::Method::POST] {
        let (parts, ()) = http::Request::builder()
            .method(method)
            .uri("/private")
            .body(())
            .expect("a request")
            .into_parts();
        let result = guard
            .decide(ZitadelGuardRequest { parts, body: None })
            .await;
        match result {
            ZitadelGuardResult::Proceed(_) => panic!("passes without a caller"),
            ZitadelGuardResult::Refuse(refusal) => {
                assert!(refusal.status.as_u16() >= 300, "no answer");
            }
            ZitadelGuardResult::Redirect(_) => {}
        }
    }
}

/// The contract of [`ZitadelDialect`].
pub fn test_dialect(dialect: &dyn ZitadelDialect) {
    let claims =
        |v: serde_json::Value| -> ZitadelClaims { serde_json::from_value(v).expect("claims") };
    let principal = dialect
        .principal(&claims(serde_json::json!({"sub": "ada"})))
        .expect("a caller");
    assert_eq!(principal.id.as_str(), "ada");
    assert!(
        dialect.principal(&claims(serde_json::json!({}))).is_err(),
        "claims without sub give a caller"
    );
    assert!(
        dialect
            .scopes(None, None, &[])
            .iter()
            .all(|s| !s.as_str().is_empty())
    );
}

/// The contract of [`ZitadelTokenStore`]. It waits about one second for a value to expire.
#[cfg(feature = "mcp")]
pub async fn test_token_store(store: Arc<dyn ZitadelTokenStore>) {
    let key = unique("token");
    assert!(store.get(&key).await.expect("reads").is_none());
    for value in [&b"one"[..], b"two"] {
        store
            .put(
                &key,
                Bytes::copy_from_slice(value),
                Some(Duration::from_mins(1)),
            )
            .await
            .expect("writes");
        assert_eq!(
            store.get(&key).await.expect("reads").as_deref(),
            Some(value)
        );
    }
    assert_eq!(
        store.take(&key).await.expect("takes").as_deref(),
        Some(&b"two"[..])
    );
    assert!(
        store.get(&key).await.expect("reads").is_none(),
        "still there"
    );

    let key = unique("expiry");
    store
        .put(&key, Bytes::from_static(b"v"), Some(Duration::from_secs(1)))
        .await
        .expect("writes");
    tokio::time::sleep(Duration::from_millis(1100)).await;
    assert!(
        store.get(&key).await.expect("reads").is_none(),
        "a value expires"
    );

    let key = unique("take");
    store
        .put(&key, Bytes::from_static(b"v"), None)
        .await
        .expect("writes");
    let claims: Vec<_> = (0..1000)
        .map(|_| {
            let (store, key) = (Arc::clone(&store), key.clone());
            tokio::spawn(async move { store.take(&key).await })
        })
        .collect();
    let mut taken = 0;
    for claim in claims {
        taken += usize::from(claim.await.expect("holds").expect("takes").is_some());
    }
    assert_eq!(taken, 1, "one of 1000 parallel takes wins");
}

/// The contract of [`ZitadelRegistration`], with a login server that it applies to.
#[cfg(feature = "mcp")]
pub async fn test_registration(
    registration: &dyn ZitadelRegistration,
    server: &ZitadelServerMetadata,
) {
    let first = registration.client(server).await.expect("a client");
    let first = first.expect("applies to this server");
    let again = registration.client(server).await.expect("a client");
    assert_eq!(again.expect("applies").client_id, first.client_id);
}

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "contracts_test.rs"]
mod tests;
