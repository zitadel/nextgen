use std::time::{Duration, SystemTime, UNIX_EPOCH};

use serde_json::json;
use zitadel_auth::failure::ZitadelErrorCode;
use zitadel_auth::port::ZitadelReqwestClient;
use zitadel_auth::testkit::{ZitadelFixedClock, ZitadelScriptedTransport};
use zitadel_auth::token::ZitadelTokenSource as _;

use crate::fixture::{API, app, app_with};

#[tokio::test]
async fn gets_a_token_without_a_user_and_can_revoke_it() {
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

fn token_requests(transport: &ZitadelScriptedTransport) -> usize {
    transport
        .requests()
        .iter()
        .filter(|(_, url, _)| url.ends_with("/token"))
        .count()
}

#[tokio::test]
async fn reuses_the_token_while_it_lasts() {
    let transport = ZitadelScriptedTransport::over(ZitadelReqwestClient::new().unwrap());
    let app = app_with("zitadel", |builder| builder.http_client(transport.clone())).await;

    app.auth
        .service_tokens(Vec::new(), Vec::new())
        .token()
        .await
        .unwrap();
    app.auth
        .service_tokens(Vec::new(), Vec::new())
        .token()
        .await
        .unwrap();

    assert_eq!(token_requests(&transport), 1);
}

#[tokio::test]
async fn gets_a_new_token_before_the_old_one_expires() {
    let transport = ZitadelScriptedTransport::over(ZitadelReqwestClient::new().unwrap());
    let now = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .unwrap()
        .as_secs();
    let clock = ZitadelFixedClock::at(now);
    let app = app_with("zitadel", |builder| {
        builder.http_client(transport.clone()).clock(clock.clone())
    })
    .await;
    app.auth
        .service_tokens(Vec::new(), Vec::new())
        .token()
        .await
        .unwrap();

    clock.advance(Duration::from_secs(3580));
    app.auth
        .service_tokens(Vec::new(), Vec::new())
        .token()
        .await
        .unwrap();

    assert_eq!(token_requests(&transport), 2);
}

#[tokio::test]
async fn fails_when_the_server_cannot_be_reached() {
    let transport = ZitadelScriptedTransport::over(ZitadelReqwestClient::new().unwrap());
    let app = app_with("zitadel", |builder| builder.http_client(transport.clone())).await;
    app.auth.ready().await.unwrap();
    transport.answer(503, &json!({}));

    let error = app
        .auth
        .service_tokens(Vec::new(), Vec::new())
        .token()
        .await
        .unwrap_err();

    assert!(error.is_temporary(), "{error}");
}

#[tokio::test]
async fn passes_on_the_refusal_of_a_client_that_proves_nothing() {
    let transport = ZitadelScriptedTransport::over(ZitadelReqwestClient::new().unwrap());
    let app = app_with("zitadel", |builder| builder.http_client(transport.clone())).await;
    app.auth.ready().await.unwrap();
    transport.answer(401, &json!({"error": "invalid_client"}));

    let error = app
        .auth
        .service_tokens(Vec::new(), Vec::new())
        .token()
        .await
        .unwrap_err();

    assert!(matches!(
        error,
        zitadel_auth::failure::ZitadelAuthError::ServerRefused { server_error: Some(ref name), .. } if name == "invalid_client"
    ));
    assert_eq!(error.code(), ZitadelErrorCode::ServerRefused);
}
