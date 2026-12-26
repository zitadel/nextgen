use zitadel_auth::token::ZitadelTokenSource as _;

use crate::fixture::{API, app, signer};

#[tokio::test]
async fn a_machine_key_gets_a_token() {
    let app = app("zitadel").await;
    let source = app.auth.assertion_tokens(
        &"robot".parse().unwrap(),
        signer(),
        vec!["openid".parse().unwrap()],
        vec![API.parse().unwrap()],
    );
    assert_ne!(source.token().await.unwrap().reveal(), "");
}

#[tokio::test]
async fn a_machine_key_gets_no_token_without_the_server() {
    let app = crate::fixture::cut_off().await;
    let source =
        app.auth
            .assertion_tokens(&"robot".parse().unwrap(), signer(), Vec::new(), Vec::new());
    let error = source.token().await.unwrap_err();
    assert!(error.is_temporary(), "{error}");
}
