use std::sync::Arc;

use bytes::Bytes;
use zitadel_auth::failure::ZitadelErrorCode;
use zitadel_auth::jose::{ZitadelClaims, ZitadelSigner as _};
use zitadel_auth::port::{ZitadelMemoryCache, ZitadelSystemClock};
use zitadel_auth::proof::{
    ZitadelHttpSignatureChecker, ZitadelHttpSignatureSender, ZitadelProofChecker as _,
    ZitadelProofSender as _, ZitadelReplayGuard,
};

use crate::fixture::signer;

#[tokio::test]
async fn refuses_a_request_that_was_sent_before() {
    let key = signer();
    let public = key.public_key().clone();
    let sender = ZitadelHttpSignatureSender::new(key);
    let checker = ZitadelHttpSignatureChecker::new([public], Arc::new(ZitadelSystemClock))
        .replay_guard(ZitadelReplayGuard::new(Arc::new(
            ZitadelMemoryCache::default(),
        )));
    let request = http::Request::get("https://orders.example.com/x")
        .body(Bytes::new())
        .unwrap();
    let (parts, body) = sender
        .prove(request, None, None)
        .await
        .unwrap()
        .into_parts();
    let claims: ZitadelClaims = serde_json::from_value(serde_json::json!({})).unwrap();

    checker.check(&parts, &body, &claims).await.unwrap();
    let again = checker.check(&parts, &body, &claims).await;

    assert_eq!(again.unwrap_err().code(), ZitadelErrorCode::ProofRepeated);
}

#[tokio::test]
async fn refuses_a_request_whose_body_was_changed() {
    let key = signer();
    let public = key.public_key().clone();
    let sender = ZitadelHttpSignatureSender::new(key);
    let checker = ZitadelHttpSignatureChecker::new([public], Arc::new(ZitadelSystemClock));
    let request = http::Request::post("https://orders.example.com/x")
        .body(Bytes::from_static(b"{}"))
        .unwrap();
    let (parts, _) = sender
        .prove(request, None, None)
        .await
        .unwrap()
        .into_parts();
    let claims: ZitadelClaims = serde_json::from_value(serde_json::json!({})).unwrap();

    let refused = checker
        .check(&parts, &Bytes::from_static(b"[]"), &claims)
        .await
        .unwrap_err();

    assert_eq!(refused.code().status(), http::StatusCode::UNAUTHORIZED);
}
