use zitadel_auth::failure::ZitadelErrorCode;

use crate::fixture::app;

#[tokio::test]
async fn an_api_refuses_the_token_of_another_api() {
    let app = app("zitadel").await;
    let billing = app
        .auth
        .resource("https://billing.example.com".parse().unwrap());
    let refused = billing.verify(&app.service_token().await).await;
    assert_eq!(refused.unwrap_err().code(), ZitadelErrorCode::TokenInvalid);
}
