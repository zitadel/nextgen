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
async fn a_signed_request_is_accepted_once() {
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
