use axum::routing::{get, post};
use axum::{Extension, Router};
use zitadel_auth::guard::ZitadelGuardExt as _;
use zitadel_auth::session::ZitadelUserSession;

use crate::fixture::{API, app};

async fn who(session: Option<Extension<ZitadelUserSession>>) -> String {
    let user = session.map(|s| s.0.user_id.to_string());
    format!("user={}", user.unwrap_or_default())
}

#[tokio::test]
async fn gives_the_session_to_the_application() {
    let mut app = app("zitadel").await;
    let sessions = app.auth.session_middleware().unwrap();
    app.serve(Router::new().route("/who", get(who).route_layer(sessions)));
    let before = app.get("/who").await.text().await.unwrap();
    app.get("/auth/login").await;

    let after = app.get("/who").await.text().await.unwrap();

    assert_eq!((before.as_str(), after.as_str()), ("user=", "user=ada"));
}

#[tokio::test]
async fn the_middleware_gives_no_session_for_a_damaged_cookie() {
    let mut app = app("zitadel").await;
    let sessions = app.auth.session_middleware().unwrap();
    app.serve(Router::new().route("/who", get(who).route_layer(sessions)));

    let response = app
        .still
        .get(format!("{}/who", app.url))
        .header("cookie", "zitadel-session=damaged")
        .send()
        .await
        .unwrap();

    assert_eq!(response.text().await.unwrap(), "user=");
}

#[tokio::test]
async fn reaches_the_handler_as_a_guest() {
    let mut app = app("zitadel").await;
    let sessions = app.auth.session_middleware().unwrap();
    app.serve(Router::new().route("/who", get(who).route_layer(sessions)));

    let response = app.get("/who").await;

    assert_eq!(response.text().await.unwrap(), "user=");
}

#[tokio::test]
async fn logs_in_gives_the_session_and_logs_out() {
    let mut app = app("zitadel").await;
    let sessions = app.auth.session_middleware().unwrap();
    app.serve(Router::new().route("/who", get(who).route_layer(sessions)));
    app.get("/auth/login").await;
    assert_eq!(app.get("/who").await.text().await.unwrap(), "user=ada");

    app.still
        .post(format!("{}/auth/logout", app.url))
        .send()
        .await
        .unwrap();

    assert_eq!(app.get("/who").await.text().await.unwrap(), "user=");
}

#[tokio::test]
async fn guards_an_api_and_leaves_the_body_to_the_handler() {
    let mut app = app("zitadel").await;
    let api = app.auth.resource(API.parse().unwrap());
    let echo = post(|body: String| async move { body }).route_layer(api.guard().into_layer());
    app.serve(Router::new().route("/api", echo));
    let token = app.service_token().await;

    let response = reqwest::Client::new()
        .post(format!("{}/api", app.url))
        .bearer_auth(token.reveal())
        .body("payload")
        .send()
        .await
        .unwrap();

    assert_eq!(response.status(), 200);
    assert_eq!(response.text().await.unwrap(), "payload");
}
