use axum::Router;

use crate::fixture::app;

#[tokio::test]
async fn a_renewed_session_is_written_back_into_the_cookie() {
    let mut app = app("short").await;
    app.serve(Router::new().route("/orders", app.guarded()));
    app.get("/orders").await;

    let renewed = app.get("/orders").await;

    assert_eq!(renewed.status(), 200);
    assert!(renewed.headers().contains_key("set-cookie"));
    assert_eq!(renewed.text().await.unwrap(), "ada");
}

#[tokio::test]
async fn a_damaged_cookie_is_not_renewed() {
    let mut app = app("short").await;
    app.serve(Router::new().route("/orders", app.guarded()));

    let response = app
        .still
        .get(format!("{}/orders", app.url))
        .header("cookie", "zitadel-session=damaged")
        .send()
        .await
        .unwrap();

    assert_eq!(response.status(), 302);
}
