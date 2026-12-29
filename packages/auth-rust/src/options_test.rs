use async_trait::async_trait;
use bytes::Bytes;

use super::*;
use crate::auth::ZitadelAuth;
use crate::failure::ZitadelErrorCode;
use crate::testkit::ec_signer;
use crate::testkit::{ZitadelFixedClock, ZitadelScriptedTransport};

struct Receiver;

#[async_trait]
impl ZitadelLogoutReceiver for Receiver {
    async fn receive(&self, _: http::Request<Bytes>) -> http::Response<Bytes> {
        http::Response::new(Bytes::new())
    }
}

fn builder() -> ZitadelAuthBuilder {
    let config = ZitadelAuthConfig::new(
        "https://id.example.com".parse().unwrap(),
        "app".parse().unwrap(),
    );
    ZitadelAuth::builder(config)
        .http_client(ZitadelScriptedTransport::default())
        .clock(ZitadelFixedClock::at(0))
}

fn code(builder: ZitadelAuthBuilder) -> Option<ZitadelErrorCode> {
    builder.build().err().map(|e| e.code())
}

mod missing_parts_are_refused {
    use super::*;

    #[tokio::test]
    async fn a_receiver_path_without_a_slash() {
        let relative = builder().logout_receiver("logout", Receiver);
        assert_eq!(code(relative), Some(ZitadelErrorCode::ConfigInvalid));
    }

    #[tokio::test]
    async fn a_receiver_path_twice() {
        let twice = builder()
            .logout_receiver("/messages", Receiver)
            .logout_receiver("/messages/", Receiver);
        assert_eq!(code(twice), Some(ZitadelErrorCode::ConfigInvalid));
    }

    #[tokio::test]
    async fn a_rooted_receiver_path_is_accepted() {
        assert_eq!(code(builder().logout_receiver("/messages", Receiver)), None);
    }
}

#[test]
fn dpop_needs_a_key_that_it_can_use() {
    let refused = |builder: ZitadelAuthBuilder| builder.build().err().map(|e| e.code());
    let invalid = Some(ZitadelErrorCode::ConfigInvalid);
    assert_eq!(refused(builder().dpop(ec_signer())), None);
    let es384 = crate::testkit::keys::signer("p384");
    assert_eq!(refused(builder().dpop(es384)), invalid);
    let sender = ZitadelDPoPSender::new(ec_signer()).unwrap();
    let both = builder().dpop(ec_signer()).proof_sender(sender);
    assert_eq!(refused(both), invalid);
}

#[test]
fn builds_with_an_es256_key() {
    assert_eq!(code(builder().dpop(ec_signer())), None);
}

#[test]
fn refuses_an_rs256_key() {
    let refused = |builder: ZitadelAuthBuilder| builder.build().err().map(|e| e.code());
    let rsa = crate::testkit::keys::signer("rsa");
    assert_eq!(
        refused(builder().dpop(rsa)),
        Some(ZitadelErrorCode::ConfigInvalid)
    );
}

#[test]
fn refuses_two_proofs() {
    let refused = |builder: ZitadelAuthBuilder| builder.build().err().map(|e| e.code());
    let sender = ZitadelDPoPSender::new(ec_signer()).unwrap();
    let both = builder().dpop(ec_signer()).proof_sender(sender);
    assert_eq!(refused(both), Some(ZitadelErrorCode::ConfigInvalid));
}
