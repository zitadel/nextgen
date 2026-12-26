use axum::Router;

use crate::fixture::{app, location};

#[tokio::test]
async fn logout_ends_the_session_in_the_application_and_at_the_server() {
    let mut app = app("zitadel").await;
    app.serve(Router::new().route("/orders", app.guarded()));
    app.get("/orders").await;

    let response = app
        .still
        .post(format!("{}/auth/logout", app.url))
        .send()
        .await
        .unwrap();

    let at_server = format!("{}/zitadel/endsession?", app.server.address);
    assert!(location(&response).starts_with(&at_server));
    let after = app.still.get(format!("{}/orders", app.url)).send().await;
    assert_ne!(after.unwrap().status(), 200);
}

#[tokio::test]
async fn a_link_cannot_log_a_user_out() {
    let mut app = app("zitadel").await;
    app.serve(Router::new().route("/orders", app.guarded()));
    app.get("/orders").await;

    let response = app
        .still
        .get(format!("{}/auth/logout", app.url))
        .send()
        .await;

    assert_eq!(response.unwrap().status(), 405);
    let after = app.still.get(format!("{}/orders", app.url)).send().await;
    assert_eq!(after.unwrap().status(), 200);
}
