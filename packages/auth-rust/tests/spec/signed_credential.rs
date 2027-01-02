use serde_json::json;
use zitadel_auth::credential::ZitadelSignedCredential;
use zitadel_auth::failure::ZitadelAuthError;
use zitadel_auth::port::ZitadelReqwestClient;
use zitadel_auth::testkit::ZitadelScriptedTransport;
use zitadel_auth::token::ZitadelTokenSource as _;

use crate::fixture::{API, app, app_with, signer};

#[tokio::test]
async fn gets_a_token_without_a_client_secret() {
    let app = app("zitadel").await;
    let source = app
        .auth
        .service_tokens(Vec::new(), vec![API.parse().unwrap()])
        .credential(ZitadelSignedCredential::new(signer()));
    assert_ne!(source.token().await.unwrap().reveal(), "");
}

#[tokio::test]
async fn a_signed_job_gets_no_token_without_the_server() {
    let app = crate::fixture::cut_off().await;
    let source = app
        .auth
        .service_tokens(Vec::new(), Vec::new())
        .credential(ZitadelSignedCredential::new(signer()));
    let error = source.token().await.unwrap_err();
    assert!(error.is_temporary(), "{error}");
}

#[tokio::test]
async fn passes_on_the_refusal_of_the_server() {
    let transport = ZitadelScriptedTransport::over(ZitadelReqwestClient::new().unwrap());
    let app = app_with("zitadel", |builder| builder.http_client(transport.clone())).await;
    app.auth.ready().await.unwrap();
    transport.answer(401, &json!({"error": "invalid_client"}));

    let error = app
        .auth
        .service_tokens(Vec::new(), vec![API.parse().unwrap()])
        .credential(ZitadelSignedCredential::new(signer()))
        .token()
        .await
        .unwrap_err();

    assert!(matches!(
        error,
        ZitadelAuthError::ServerRefused { server_error: Some(ref name), .. } if name == "invalid_client"
    ));
}
