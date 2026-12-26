use axum::routing::get;
use axum::{Extension, Router};
use zitadel_auth::session::ZitadelUserSession;

use crate::fixture::app;

async fn who(session: Option<Extension<ZitadelUserSession>>) -> String {
    let user = session.map(|s| s.0.user_id.to_string());
    format!("user={}", user.unwrap_or_default())
}

#[tokio::test]
async fn the_middleware_keeps_the_session_of_a_request() {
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
