use axum::Router;
use zitadel_auth::session::ZitadelMemoryStore;

use crate::fixture::{App, app_with};

/// Asks the mock server for a logout message about the user.
async fn logout_token(app: &App) -> String {
    let answer: serde_json::Value = reqwest::Client::new()
        .post(format!("{}/zitadel/token", app.server.address))
        .form(&[
            ("grant_type", "client_credentials"),
            ("scope", "logout"),
            ("client_id", "test-client"),
            ("client_secret", "test-client-secret"),
        ])
        .send()
        .await
        .unwrap()
        .json()
        .await
        .unwrap();
    answer["access_token"].as_str().unwrap().to_owned()
}

#[tokio::test]
async fn a_logout_message_ends_the_stored_session() {
    let mut app = app_with("zitadel", |builder| {
        builder.session_store(ZitadelMemoryStore::default())
    })
    .await;
    app.serve(Router::new().route("/orders", app.guarded()));
    assert_eq!(app.get("/orders").await.text().await.unwrap(), "ada");

    let sent = reqwest::Client::new()
        .post(format!("{}/auth/backchannel-logout", app.url))
        .form(&[("logout_token", logout_token(&app).await)])
        .send()
        .await
        .unwrap();
    assert_eq!(sent.status(), 200);

    let after = app.still.get(format!("{}/orders", app.url)).send().await;
    assert_ne!(after.unwrap().status(), 200);
}

#[tokio::test]
async fn a_bad_logout_message_is_refused() {
    let mut app = app_with("zitadel", |builder| {
        builder.session_store(ZitadelMemoryStore::default())
    })
    .await;
    app.serve(Router::new().route("/orders", app.guarded()));
    app.get("/orders").await;

    let sent = reqwest::Client::new()
        .post(format!("{}/auth/backchannel-logout", app.url))
        .form(&[("logout_token", "not-a-token")])
        .send()
        .await
        .unwrap();

    assert_eq!(sent.status(), 400);
    assert_eq!(app.get("/orders").await.status(), 200);
}

#[tokio::test]
async fn a_changed_logout_message_is_refused() {
    let mut app = app_with("zitadel", |builder| {
        builder.session_store(ZitadelMemoryStore::default())
    })
    .await;
    app.serve(Router::new().route("/orders", app.guarded()));
    app.get("/orders").await;

    let changed = format!("{}x", logout_token(&app).await);
    let sent = reqwest::Client::new()
        .post(format!("{}/auth/backchannel-logout", app.url))
        .form(&[("logout_token", changed)])
        .send()
        .await
        .unwrap();

    assert_eq!(sent.status(), 400);
    assert_eq!(app.get("/orders").await.status(), 200);
}
