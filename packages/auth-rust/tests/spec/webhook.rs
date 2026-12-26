use std::fmt::Write as _;
use std::sync::Arc;
use std::time::{SystemTime, UNIX_EPOCH};

use hmac::{Hmac, KeyInit as _, Mac as _};
use sha2::Sha256;
use zitadel_auth::credential::ZitadelSecret;
use zitadel_auth::port::ZitadelSystemClock;
use zitadel_auth::webhook::{SIGNATURE_HEADER, ZitadelWebhookVerifier};

use crate::fixture::SECRET;

#[tokio::test]
async fn a_signed_call_of_the_server_is_accepted() {
    let body = r#"{"event":"user.added"}"#;
    let verifier =
        ZitadelWebhookVerifier::new(ZitadelSecret::new(SECRET), Arc::new(ZitadelSystemClock));
    let at = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .unwrap()
        .as_secs();
    let mut mac = Hmac::<Sha256>::new_from_slice(SECRET.as_bytes()).unwrap();
    mac.update(format!("{at}.{body}").as_bytes());
    let digest = mac
        .finalize()
        .into_bytes()
        .iter()
        .fold(String::new(), |mut hex, byte| {
            let _ = write!(hex, "{byte:02x}");
            hex
        });
    let request = http::Request::post("/hook")
        .header(SIGNATURE_HEADER, format!("t={at},v1={digest}"))
        .body(http_body_util::Full::new(bytes::Bytes::from(body)))
        .unwrap();

    let accepted = verifier.verify(request).await.unwrap();

    assert_eq!(accepted, body);
}

#[tokio::test]
async fn a_call_with_a_wrong_signature_is_refused() {
    let verifier =
        ZitadelWebhookVerifier::new(ZitadelSecret::new(SECRET), Arc::new(ZitadelSystemClock));
    let request = http::Request::post("/hook")
        .header(SIGNATURE_HEADER, "t=1,v1=00")
        .body(http_body_util::Full::new(bytes::Bytes::new()))
        .unwrap();

    assert!(verifier.verify(request).await.is_err());
}
