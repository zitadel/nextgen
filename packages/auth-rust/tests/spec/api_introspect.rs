use zitadel_auth::credential::ZitadelAccessToken;
use zitadel_auth::failure::ZitadelErrorCode;

use crate::fixture::{API, app};

#[tokio::test]
async fn an_api_asks_the_server_about_a_token() {
    let app = app("zitadel").await;
    let api = app
        .auth
        .resource(API.parse().unwrap())
        .verifier(app.auth.remote_verifier());
    api.verify(&app.service_token().await).await.unwrap();
    let unknown = api.verify(&ZitadelAccessToken::new("not-a-token")).await;
    assert_eq!(unknown.unwrap_err().code(), ZitadelErrorCode::TokenInvalid);
}
