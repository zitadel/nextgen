use std::time::{SystemTime, UNIX_EPOCH};

use axum::Router;
use axum::http::StatusCode;
use axum::routing::get;
use zitadel_auth::credential::ZitadelAccessToken;
use zitadel_auth::failure::ZitadelErrorCode;
use zitadel_auth::guard::ZitadelGuardExt as _;
use zitadel_auth::testkit::ZitadelFixedClock;

use crate::fixture::{API, app, app_with};

async fn no_content() -> StatusCode {
    StatusCode::NO_CONTENT
}

#[tokio::test]
async fn accepts_a_token_for_this_api_and_refuses_one_for_another() {
    let app = app("zitadel").await;
    let token = app.service_token().await;
    let api = app.auth.resource(API.parse().unwrap());
    let billing = app
        .auth
        .resource("https://billing.example.com".parse().unwrap());

    api.verify(&token).await.unwrap();
    let refused = billing.verify(&token).await;
    assert_eq!(refused.unwrap_err().code(), ZitadelErrorCode::TokenInvalid);
}

#[tokio::test]
async fn accepts_an_unchanged_token() {
    let app = app("zitadel").await;
    let api = app.auth.resource(API.parse().unwrap());

    api.verify(&app.service_token().await).await.unwrap();
}

#[tokio::test]
async fn refuses_a_changed_token() {
    let app = app("zitadel").await;
    let api = app.auth.resource(API.parse().unwrap());
    let token = app.service_token().await;
    let changed = ZitadelAccessToken::new(format!("{}x", token.reveal()));

    let refused = api.verify(&changed).await.unwrap_err();

    assert_eq!(refused.code(), ZitadelErrorCode::TokenInvalid);
}

#[tokio::test]
async fn refuses_an_expired_token() {
    let now = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .unwrap()
        .as_secs();
    let clock = ZitadelFixedClock::at(now + 365 * 24 * 3600);
    let app = app_with("zitadel", |builder| builder.clock(clock)).await;
    let api = app.auth.resource(API.parse().unwrap());

    let refused = api.verify(&app.service_token().await).await.unwrap_err();

    assert_eq!(refused.code().status(), StatusCode::UNAUTHORIZED);
}

#[tokio::test]
async fn refuses_a_token_in_the_address() {
    let mut app = app("zitadel").await;
    let api = app.auth.resource(API.parse().unwrap());
    app.serve(Router::new().route(
        "/api",
        get(no_content).route_layer(api.guard().into_layer()),
    ));
    let token = app.service_token().await;

    let response = app
        .still
        .get(format!("{}/api?access_token={}", app.url, token.reveal()))
        .send()
        .await
        .unwrap();

    assert!(response.status().as_u16() >= 400);
}
