use serde_json::json;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::failure::ZitadelErrorCode;
use zitadel_auth::port::ZitadelReqwestClient;
use zitadel_auth::testkit::ZitadelScriptedTransport;

use crate::fixture::{app, app_with};

#[tokio::test]
async fn finds_the_endpoints_of_the_server() {
    let app = app("zitadel").await;
    let metadata = app.auth.metadata().await.unwrap();
    assert_eq!(
        metadata.token_endpoint.as_ref().map(url::Url::as_str),
        Some(format!("{}/zitadel/token", app.server.address).as_str())
    );
}

#[tokio::test]
async fn fails_early_for_an_address_without_a_server() {
    let config = ZitadelAuthConfig::new(
        "http://127.0.0.1:1".parse().unwrap(),
        "test-client".parse().unwrap(),
    );
    let auth = ZitadelAuth::builder(config).build().unwrap();
    let refused = auth.ready().await.unwrap_err();
    assert_eq!(refused.code(), ZitadelErrorCode::ServerUnavailable);
}

#[tokio::test]
async fn reads_the_document_once() {
    let transport = ZitadelScriptedTransport::over(ZitadelReqwestClient::new().unwrap());
    let app = app_with("zitadel", |builder| builder.http_client(transport.clone())).await;

    app.auth.metadata().await.unwrap();
    app.auth.metadata().await.unwrap();

    let reads = transport
        .requests()
        .iter()
        .filter(|(_, url, _)| url.ends_with("/.well-known/openid-configuration"))
        .count();
    assert_eq!(reads, 1);
}

#[tokio::test]
async fn reads_the_document_again_after_an_outage() {
    let transport = ZitadelScriptedTransport::over(ZitadelReqwestClient::new().unwrap());
    let app = app_with("zitadel", |builder| builder.http_client(transport.clone())).await;
    transport.answer(503, &json!({}));

    let refused = app.auth.metadata().await.unwrap_err();
    assert_eq!(refused.code(), ZitadelErrorCode::ServerUnavailable);

    assert!(app.auth.metadata().await.unwrap().token_endpoint.is_some());
}
