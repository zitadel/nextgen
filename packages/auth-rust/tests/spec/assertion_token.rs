use serde_json::json;
use zitadel_auth::failure::{ZitadelAuthError, ZitadelErrorCode};
use zitadel_auth::jose::ZitadelKeyFileSigner;
use zitadel_auth::port::ZitadelReqwestClient;
use zitadel_auth::testkit::ZitadelScriptedTransport;
use zitadel_auth::token::ZitadelTokenSource as _;

use crate::fixture::{API, app, app_with, signer};

#[tokio::test]
async fn gets_a_token_with_a_signed_assertion() {
    let app = app("zitadel").await;
    let source = app.auth.assertion_tokens(
        &"robot".parse().unwrap(),
        signer(),
        vec!["openid".parse().unwrap()],
        vec![API.parse().unwrap()],
    );
    assert_ne!(source.token().await.unwrap().reveal(), "");
}

#[tokio::test]
async fn a_machine_key_gets_no_token_without_the_server() {
    let app = crate::fixture::cut_off().await;
    let source =
        app.auth
            .assertion_tokens(&"robot".parse().unwrap(), signer(), Vec::new(), Vec::new());
    let error = source.token().await.unwrap_err();
    assert!(error.is_temporary(), "{error}");
}

#[tokio::test]
async fn passes_on_the_refusal_of_the_server() {
    let transport = ZitadelScriptedTransport::over(ZitadelReqwestClient::new().unwrap());
    let app = app_with("zitadel", |builder| builder.http_client(transport.clone())).await;
    app.auth.ready().await.unwrap();
    transport.answer(400, &json!({"error": "invalid_grant"}));

    let error = app
        .auth
        .assertion_tokens(
            &"robot".parse().unwrap(),
            signer(),
            Vec::new(),
            vec![API.parse().unwrap()],
        )
        .token()
        .await
        .unwrap_err();

    assert!(matches!(
        error,
        ZitadelAuthError::ServerRefused { server_error: Some(ref name), .. } if name == "invalid_grant"
    ));
}

#[test]
fn refuses_a_file_that_is_not_a_key() {
    let error = ZitadelKeyFileSigner::open(concat!(env!("CARGO_MANIFEST_DIR"), "/Cargo.toml"))
        .err()
        .unwrap();

    assert_eq!(error.code(), ZitadelErrorCode::ConfigInvalid);
}
