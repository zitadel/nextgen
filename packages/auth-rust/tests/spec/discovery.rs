use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::failure::ZitadelErrorCode;

use crate::fixture::app;

#[tokio::test]
async fn the_server_is_discovered() {
    let app = app("zitadel").await;
    let metadata = app.auth.metadata().await.unwrap();
    assert_eq!(
        metadata.token_endpoint.as_ref().map(url::Url::as_str),
        Some(format!("{}/zitadel/token", app.server.address).as_str())
    );
}

#[tokio::test]
async fn a_server_that_does_not_answer_is_not_ready() {
    let config = ZitadelAuthConfig::new(
        "http://127.0.0.1:1".parse().unwrap(),
        "test-client".parse().unwrap(),
    );
    let auth = ZitadelAuth::builder(config).build().unwrap();
    let refused = auth.ready().await.unwrap_err();
    assert_eq!(refused.code(), ZitadelErrorCode::ServerUnavailable);
}
