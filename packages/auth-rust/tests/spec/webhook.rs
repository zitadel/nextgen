use std::fmt::Write as _;
use std::sync::Arc;
use std::time::{SystemTime, UNIX_EPOCH};

use hmac::{Hmac, KeyInit as _, Mac as _};
use sha2::Sha256;
use zitadel_auth::credential::ZitadelSecret;
use zitadel_auth::failure::ZitadelErrorCode;
use zitadel_auth::port::ZitadelSystemClock;
use zitadel_auth::webhook::{SIGNATURE_HEADER, ZitadelWebhookVerifier};

use crate::fixture::SECRET;

fn now() -> u64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .unwrap()
        .as_secs()
}

fn signature(at: u64, body: &str) -> String {
    let mut mac = Hmac::<Sha256>::new_from_slice(SECRET.as_bytes()).unwrap();
    mac.update(format!("{at}.{body}").as_bytes());
    mac.finalize()
        .into_bytes()
        .iter()
        .fold(String::new(), |mut hex, byte| {
            let _ = write!(hex, "{byte:02x}");
            hex
        })
}

fn call(header: Option<String>, body: &str) -> http::Request<http_body_util::Full<bytes::Bytes>> {
    let request = http::Request::post("/hook");
    let request = match header {
        Some(value) => request.header(SIGNATURE_HEADER, value),
        None => request,
    };
    request
        .body(http_body_util::Full::new(bytes::Bytes::from(
            body.to_owned(),
        )))
        .unwrap()
}

fn verifier() -> ZitadelWebhookVerifier {
    ZitadelWebhookVerifier::new(ZitadelSecret::new(SECRET), Arc::new(ZitadelSystemClock))
}

#[tokio::test]
async fn accepts_a_signed_call_once() {
    let body = r#"{"event":"user.added"}"#;
    let at = now();
    let verifier = verifier();
    let header = format!("t={at},v1={}", signature(at, body));

    let accepted = verifier
        .verify(call(Some(header.clone()), body))
        .await
        .unwrap();
    assert_eq!(accepted, body);

    let again = verifier.verify(call(Some(header), body)).await.unwrap_err();
    assert_eq!(again.code(), ZitadelErrorCode::WebhookInvalid);
}

#[tokio::test]
async fn refuses_a_body_that_was_changed() {
    let at = now();
    let header = format!("t={at},v1={}", signature(at, "{}"));

    let refused = verifier()
        .verify(call(Some(header), "[]"))
        .await
        .unwrap_err();

    assert_eq!(refused.code(), ZitadelErrorCode::WebhookInvalid);
}

#[tokio::test]
async fn refuses_an_old_call() {
    let at = now() - 3600;
    let header = format!("t={at},v1={}", signature(at, "{}"));

    let refused = verifier()
        .verify(call(Some(header), "{}"))
        .await
        .unwrap_err();

    assert_eq!(refused.code(), ZitadelErrorCode::WebhookInvalid);
}

#[tokio::test]
async fn refuses_a_call_without_a_signature() {
    let refused = verifier().verify(call(None, "{}")).await.unwrap_err();

    assert_eq!(refused.code(), ZitadelErrorCode::WebhookInvalid);
}

#[tokio::test]
async fn a_call_with_a_wrong_signature_is_refused() {
    let verifier = verifier();
    let request = http::Request::post("/hook")
        .header(SIGNATURE_HEADER, "t=1,v1=00")
        .body(http_body_util::Full::new(bytes::Bytes::new()))
        .unwrap();

    assert!(verifier.verify(request).await.is_err());
}
