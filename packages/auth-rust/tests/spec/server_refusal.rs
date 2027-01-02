use axum::Router;
use serde_json::json;
use zitadel_auth::port::ZitadelReqwestClient;
use zitadel_auth::testkit::ZitadelScriptedTransport;

use crate::fixture::{app, app_with};

#[tokio::test]
async fn a_refused_login_is_forbidden() {
    let mut app = app("zitadel").await;
    app.serve(Router::new().route("/orders", app.guarded()));
    let mut callback = app.callback("/orders").await;
    let pairs: Vec<(String, String)> = callback
        .query_pairs()
        .into_owned()
        .filter(|(name, _)| name != "code")
        .collect();
    callback
        .query_pairs_mut()
        .clear()
        .extend_pairs(pairs)
        .append_pair("error", "access_denied");

    let response = app.browser.get(callback).send().await.unwrap();

    assert_eq!(response.status(), 403);
}

#[tokio::test]
async fn does_not_log_the_user_in() {
    let transport = ZitadelScriptedTransport::over(ZitadelReqwestClient::new().unwrap());
    let mut app = app_with("zitadel", |builder| builder.http_client(transport.clone())).await;
    app.serve(Router::new().route("/orders", app.guarded()));
    let back = app.callback("/orders").await;
    transport.answer(400, &json!({"error": "invalid_grant"}));

    let refused = app.browser.get(back).send().await.unwrap();
    assert!(refused.status().as_u16() >= 400);

    let after = app
        .still
        .get(format!("{}/orders", app.url))
        .send()
        .await
        .unwrap();
    assert_eq!(after.status(), 302);
}
