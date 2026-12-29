use serde_json::json;
use zitadel_auth::credential::ZitadelAccessToken;
use zitadel_auth::failure::ZitadelErrorCode;
use zitadel_auth::port::ZitadelReqwestClient;
use zitadel_auth::testkit::ZitadelScriptedTransport;

use crate::fixture::{API, app, app_with};

#[tokio::test]
async fn refuses_a_token_the_server_does_not_know() {
    let app = app("zitadel").await;
    let api = app
        .auth
        .resource(API.parse().unwrap())
        .verifier(app.auth.remote_verifier());
    api.verify(&app.service_token().await).await.unwrap();
    let unknown = api.verify(&ZitadelAccessToken::new("not-a-token")).await;
    assert_eq!(unknown.unwrap_err().code(), ZitadelErrorCode::TokenInvalid);
}

#[tokio::test]
async fn accepts_a_token_that_the_server_calls_active() {
    let app = app("zitadel").await;
    let api = app
        .auth
        .resource(API.parse().unwrap())
        .verifier(app.auth.remote_verifier());

    api.verify(&app.service_token().await).await.unwrap();
}

#[tokio::test]
async fn refuses_an_active_token_for_another_api() {
    let app = app("zitadel").await;
    let other = app
        .auth
        .resource("https://other.example.com".parse().unwrap())
        .verifier(app.auth.remote_verifier());

    let error = other
        .verify(&app.service_token().await)
        .await
        .unwrap_err();

    assert_eq!(error.code().status(), http::StatusCode::UNAUTHORIZED);
}

#[tokio::test]
async fn answers_503_when_the_server_cannot_be_asked() {
    let transport = ZitadelScriptedTransport::over(ZitadelReqwestClient::new().unwrap());
    let app = app_with("zitadel", |builder| builder.http_client(transport.clone())).await;
    let api = app
        .auth
        .resource(API.parse().unwrap())
        .verifier(app.auth.remote_verifier());
    let token = app.service_token().await;
    transport.answer(503, &json!({}));

    let error = api.verify(&token).await.unwrap_err();

    assert_eq!(error.code(), ZitadelErrorCode::ServerUnavailable);
}
