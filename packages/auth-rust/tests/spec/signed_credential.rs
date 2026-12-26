use zitadel_auth::credential::ZitadelSignedCredential;
use zitadel_auth::token::ZitadelTokenSource as _;

use crate::fixture::{API, app, signer};

#[tokio::test]
async fn a_job_proves_itself_with_a_signed_token() {
    let app = app("zitadel").await;
    let source = app
        .auth
        .service_tokens(Vec::new(), vec![API.parse().unwrap()])
        .credential(ZitadelSignedCredential::new(signer()));
    assert_ne!(source.token().await.unwrap().reveal(), "");
}

#[tokio::test]
async fn a_signed_job_gets_no_token_without_the_server() {
    let app = crate::fixture::cut_off().await;
    let source = app
        .auth
        .service_tokens(Vec::new(), Vec::new())
        .credential(ZitadelSignedCredential::new(signer()));
    let error = source.token().await.unwrap_err();
    assert!(error.is_temporary(), "{error}");
}
