use crate::fixture::app;

#[tokio::test]
async fn a_job_revokes_its_token() {
    let app = app("zitadel").await;
    let token = app.service_token().await;
    app.auth
        .token_client()
        .revoke(token.reveal())
        .await
        .unwrap();
}

#[tokio::test]
async fn a_revocation_that_cannot_be_sent_is_an_error() {
    let app = crate::fixture::cut_off().await;
    let error = app.auth.token_client().revoke("token").await.unwrap_err();
    assert!(error.is_temporary(), "{error}");
}
