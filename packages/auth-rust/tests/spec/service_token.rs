use zitadel_auth::token::ZitadelTokenSource as _;

use crate::fixture::{API, app};

#[tokio::test]
async fn a_job_gets_a_token_without_a_user() {
    let app = app("zitadel").await;
    let source = app
        .auth
        .service_tokens(Vec::new(), vec![API.parse().unwrap()]);
    let token = source.token().await.unwrap();
    assert_ne!(token.reveal(), "");
    app.auth
        .token_client()
        .revoke(token.reveal())
        .await
        .unwrap();
}

#[tokio::test]
async fn a_job_gets_no_token_without_the_server() {
    let app = crate::fixture::cut_off().await;
    let source = app.auth.service_tokens(Vec::new(), Vec::new());
    let error = source.token().await.unwrap_err();
    assert!(error.is_temporary(), "{error}");
}
