use std::time::{Duration, SystemTime, UNIX_EPOCH};

use axum::Router;
use axum::routing::get;
use zitadel_auth::authorize::ZitadelAssurance;
use zitadel_auth::guard::ZitadelGuardExt as _;
use zitadel_auth::testkit::ZitadelFixedClock;

use crate::fixture::{app, app_with, location, whoami};

#[tokio::test]
async fn a_risky_action_asks_for_a_stronger_login() {
    let mut app = app("zitadel").await;
    let guard = app
        .auth
        .guards()
        .step_up(ZitadelAssurance::new().mfa())
        .unwrap();
    app.serve(Router::new().route("/pay", get(whoami).route_layer(guard.into_layer())));
    app.get("/auth/login").await;

    let response = app
        .still
        .get(format!("{}/pay", app.url))
        .header("accept", "text/html")
        .send()
        .await
        .unwrap();

    assert!(
        location(&response).contains("acr_values=mfa"),
        "{response:?}"
    );
}

#[tokio::test]
async fn lets_a_fresh_enough_login_in() {
    let mut app = app("zitadel").await;
    let guard = app
        .auth
        .guards()
        .step_up(ZitadelAssurance::new().max_age(Duration::from_secs(600)))
        .unwrap();
    app.serve(Router::new().route("/safe", get(whoami).route_layer(guard.into_layer())));

    let response = app.get("/safe").await;

    assert_eq!(response.status(), 200);
}

#[tokio::test]
async fn sends_a_login_that_is_too_old_to_the_login_page() {
    let now = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .unwrap()
        .as_secs();
    let clock = ZitadelFixedClock::at(now);
    let mut app = app_with("zitadel", |builder| builder.clock(clock.clone())).await;
    let guard = app
        .auth
        .guards()
        .step_up(ZitadelAssurance::new().max_age(Duration::from_secs(60)))
        .unwrap();
    app.serve(Router::new().route("/safe", get(whoami).route_layer(guard.into_layer())));
    app.get("/auth/login").await;
    clock.advance(Duration::from_secs(180));

    let response = app
        .still
        .get(format!("{}/safe", app.url))
        .header(reqwest::header::ACCEPT, "text/html")
        .send()
        .await
        .unwrap();

    assert!(location(&response).contains("max_age=60"), "{response:?}");
}

#[tokio::test]
async fn refuses_a_password_login_where_two_factors_are_asked() {
    let mut app = app("zitadel").await;
    let guard = app
        .auth
        .guards()
        .step_up(ZitadelAssurance::new().mfa())
        .unwrap();
    app.serve(Router::new().route("/safe", get(whoami).route_layer(guard.into_layer())));

    let response = app.get("/safe").await;

    assert!(response.status().as_u16() >= 400);
}
