use axum::Router;
use zitadel_auth::session::ZitadelMemoryStore;

use crate::fixture::{app, app_with};

#[tokio::test]
async fn an_expiring_token_is_renewed() {
    let mut app = app("short").await;
    app.serve(Router::new().route("/orders", app.guarded()));
    let first = app.get("/orders").await.headers()["x-token"].clone();
    // The mock writes the time of issue in seconds.
    tokio::time::sleep(std::time::Duration::from_millis(1100)).await;

    let second = app.get("/orders").await;

    assert_ne!(second.headers()["x-token"], first);
    assert_eq!(second.text().await.unwrap(), "ada");
}

#[tokio::test]
async fn a_stored_session_keeps_the_tokens_on_the_server() {
    let mut app = app_with("zitadel", |builder| {
        builder.session_store(ZitadelMemoryStore::default())
    })
    .await;
    app.serve(Router::new().route("/orders", app.guarded()));
    let callback = app.callback("/orders").await;

    let finished = app.still.get(callback).send().await.unwrap();

    let session = finished
        .headers()
        .get_all("set-cookie")
        .iter()
        .map(|v| v.to_str().unwrap())
        .find(|v| v.starts_with("zitadel-session="))
        .expect("a session cookie");
    assert!(session.split(';').next().unwrap().len() < 200, "{session}");
    assert_eq!(app.get("/orders").await.text().await.unwrap(), "ada");
}
