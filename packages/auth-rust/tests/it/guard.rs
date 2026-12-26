use zitadel_auth::dialect::ZitadelPrincipalKind;
use zitadel_auth::failure::ZitadelAuthError;
use zitadel_auth::identifier::{ZitadelRole, ZitadelScope};
use zitadel_auth::token::ZitadelTokenSource;

use crate::common::{API, server};

#[tokio::test]
async fn an_api_accepts_the_token_of_the_server() {
    let server = server().await;
    let auth = server.auth();
    let token = auth
        .service_tokens(vec![ZitadelScope::new("orders:read")], Vec::new())
        .token()
        .await
        .unwrap();
    let api = auth
        .resource(API.parse().unwrap())
        .callers([ZitadelPrincipalKind::User, ZitadelPrincipalKind::Service]);

    let principal = api.check(&token).await.unwrap();

    assert_eq!(principal.id.as_str(), "ada");
    assert!(
        auth.can(&principal, ZitadelRole::new("admin"))
            .await
            .unwrap()
            .allowed
    );
}

#[tokio::test]
async fn an_api_refuses_a_token_for_another_audience() {
    let server = server().await;
    let auth = server.auth();
    let token = auth
        .service_tokens(Vec::new(), Vec::new())
        .token()
        .await
        .unwrap();
    let api = auth.resource("https://other.example.com".parse().unwrap());

    let result = api.check(&token).await;

    assert!(matches!(result, Err(ZitadelAuthError::TokenInvalid { .. })));
}
