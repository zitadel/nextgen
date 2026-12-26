use axum::Router;

use crate::fixture::app;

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
