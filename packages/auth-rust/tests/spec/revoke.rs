use axum::Router;
use serde_json::json;
use zitadel_auth::failure::ZitadelErrorCode;
use zitadel_auth::port::ZitadelReqwestClient;
use zitadel_auth::testkit::ZitadelScriptedTransport;

use crate::fixture::{app, app_with};

#[tokio::test]
async fn tells_the_server_to_drop_the_token() {
    let app = app("zitadel").await;
    let token = app.service_token().await;
    app.auth
        .token_client()
        .revoke(token.reveal())
        .await
        .unwrap();
}

#[tokio::test]
async fn a_revocation_that_cannot_be_sent_is_an_error() {
    let app = crate::fixture::cut_off().await;
    let error = app.auth.token_client().revoke("token").await.unwrap_err();
    assert!(error.is_temporary(), "{error}");
}

#[tokio::test]
async fn revokes_the_tokens_at_the_logout_route() {
    let transport = ZitadelScriptedTransport::over(ZitadelReqwestClient::new().unwrap());
    let mut app = app_with("zitadel", |builder| builder.http_client(transport.clone())).await;
    app.serve(Router::new().route("/orders", app.guarded()));
    app.get("/orders").await;

    app.still
        .post(format!("{}/auth/logout", app.url))
        .send()
        .await
        .unwrap();

    assert!(
        transport
            .requests()
            .iter()
            .any(|(_, url, _)| url.ends_with("/revoke"))
    );
}

#[tokio::test]
async fn ends_the_session_although_the_token_could_not_be_revoked() {
    let transport = ZitadelScriptedTransport::over(ZitadelReqwestClient::new().unwrap());
    let mut app = app_with("zitadel", |builder| builder.http_client(transport.clone())).await;
    app.serve(Router::new().route("/orders", app.guarded()));
    app.get("/orders").await;
    transport.answer(503, &json!({}));

    app.still
        .post(format!("{}/auth/logout", app.url))
        .send()
        .await
        .unwrap();

    let after = app
        .still
        .get(format!("{}/orders", app.url))
        .send()
        .await
        .unwrap();
    assert_eq!(after.status(), 302);
}

#[tokio::test]
async fn fails_when_the_server_refuses_to_revoke() {
    let transport = ZitadelScriptedTransport::over(ZitadelReqwestClient::new().unwrap());
    let app = app_with("zitadel", |builder| builder.http_client(transport.clone())).await;
    let token = app.service_token().await;
    transport.answer(400, &json!({"error": "unsupported_token_type"}));

    let error = app
        .auth
        .token_client()
        .revoke(token.reveal())
        .await
        .unwrap_err();

    assert_eq!(error.code(), ZitadelErrorCode::ServerRefused);
}
