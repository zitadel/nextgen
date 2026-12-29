use axum::Router;

use crate::fixture::{app, location};

#[tokio::test]
async fn ends_the_session_in_the_application_and_at_the_server() {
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
    assert_eq!(after.unwrap().status(), 302);
}

#[tokio::test]
async fn refuses_a_logout_by_a_link() {
    let mut app = app("zitadel").await;
    app.serve(Router::new().route("/orders", app.guarded()));
    app.get("/orders").await;

    let response = app
        .still
        .get(format!("{}/auth/logout", app.url))
        .send()
        .await;

    assert_eq!(response.unwrap().status(), 404);
    let after = app.still.get(format!("{}/orders", app.url)).send().await;
    assert_eq!(after.unwrap().status(), 200);
}

#[tokio::test]
async fn refuses_an_answer_that_no_logout_of_the_browser_started() {
    let mut app = app("zitadel").await;
    app.serve(Router::new());

    let response = app
        .still
        .get(format!("{}/auth/logout/callback?state=unknown", app.url))
        .send()
        .await
        .unwrap();

    assert!(response.status().as_u16() >= 400);
}
