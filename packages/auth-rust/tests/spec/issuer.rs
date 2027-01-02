use axum::Router;

use zitadel_auth::failure::ZitadelErrorCode;

use crate::fixture::app;

/// The answer of the login server names it (RFC 9207). Another name is refused.
#[tokio::test]
async fn an_answer_of_another_issuer_is_refused() {
    let mut app = app("zitadel").await;
    app.serve(Router::new().route("/orders", app.guarded()));
    let mut callback = app.callback("/orders").await;
    let pairs: Vec<(String, String)> = callback
        .query_pairs()
        .into_owned()
        .filter(|(name, _)| name != "iss")
        .collect();
    callback
        .query_pairs_mut()
        .clear()
        .extend_pairs(pairs)
        .append_pair("iss", "https://evil.example.com");

    let response = app.browser.get(callback).send().await.unwrap();

    assert_eq!(response.status(), 400);
}

#[tokio::test]
async fn is_a_configuration_error_when_it_differs_by_a_trailing_slash() {
    let app = app("zitadel/").await;
    let error = app.auth.ready().await.unwrap_err();
    assert_eq!(error.code(), ZitadelErrorCode::ConfigInvalid);
}
