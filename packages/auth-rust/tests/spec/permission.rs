use axum::Router;
use axum::http::StatusCode;
use axum::routing::get;
use zitadel_auth::ZitadelAxumPrincipal;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::dialect::ZitadelPrincipal;
use zitadel_auth::guard::ZitadelGuardExt as _;
use zitadel_auth::permission::{ZitadelAction, ZitadelSubject};

use crate::fixture::app;

async fn answers(auth: ZitadelAuth, who: ZitadelPrincipal) -> StatusCode {
    let role = |name: &str| ZitadelSubject::Role(name.parse().unwrap());
    let admin = auth.can(&who, role("admin")).await.unwrap();
    let owner = auth.can(&who, role("owner")).await.unwrap();
    if admin && !owner {
        StatusCode::OK
    } else {
        StatusCode::INTERNAL_SERVER_ERROR
    }
}

#[tokio::test]
async fn the_roles_of_a_token_answer_questions() {
    let mut app = app("zitadel").await;
    let auth = app.auth.clone();
    let guard = app.auth.guards().login().unwrap().into_layer();
    let can = get(move |who: ZitadelAxumPrincipal| answers(auth.clone(), who.into_inner()));
    app.serve(Router::new().route("/can", can.route_layer(guard)));

    let response = app.get("/can").await;

    assert_eq!(response.status(), 200);
}

#[tokio::test]
async fn a_route_of_a_missing_role_is_forbidden() {
    let mut app = app("zitadel").await;
    let owner = ZitadelSubject::Role("owner".parse().unwrap());
    let guard = app.auth.guards().permission(owner).unwrap();
    app.serve(Router::new().route("/owner", get(async || "").route_layer(guard.into_layer())));

    let response = app.get("/owner").await;

    assert_eq!(response.status(), 403);
}

/// Serves a route that needs the role of an owner, and returns the address of the route.
fn owner_route(app: &mut crate::fixture::App) -> String {
    let owner = ZitadelSubject::Role("owner".parse().unwrap());
    let guard = app.auth.guards().permission(owner).unwrap();
    app.serve(Router::new().route("/owner", get(async || "").route_layer(guard.into_layer())));
    format!("{}/owner", app.url)
}

#[tokio::test]
async fn a_signed_out_page_load_of_a_missing_role_goes_to_the_login() {
    let mut app = app("zitadel").await;
    let address = owner_route(&mut app);

    let response = app
        .still
        .get(address)
        .header(reqwest::header::ACCEPT, "text/html")
        .send()
        .await
        .unwrap();

    assert_eq!(response.status(), 302);
}

#[tokio::test]
async fn a_signed_out_api_call_to_a_missing_role_is_401_with_a_challenge() {
    let mut app = app("zitadel").await;
    let address = owner_route(&mut app);

    let response = app
        .still
        .get(address)
        .header(reqwest::header::ACCEPT, "application/json")
        .send()
        .await
        .unwrap();

    assert_eq!(response.status(), 401);
    assert!(
        response
            .headers()
            .contains_key(reqwest::header::WWW_AUTHENTICATE)
    );
}

#[tokio::test]
async fn a_page_load_with_a_token_to_a_missing_role_is_401_and_never_a_redirect() {
    let mut app = app("zitadel").await;
    let address = owner_route(&mut app);

    let response = app
        .still
        .get(address)
        .header(reqwest::header::ACCEPT, "text/html")
        .header(reqwest::header::AUTHORIZATION, "Bearer at")
        .send()
        .await
        .unwrap();

    assert_eq!(response.status(), 401);
}

#[tokio::test]
async fn answers_a_user_with_the_role_with() {
    for (role, status) in [("admin", 200), ("owner", 403)] {
        let mut app = app("zitadel").await;
        let subject = ZitadelSubject::Role(role.parse().unwrap());
        let guard = app.auth.guards().permission(subject).unwrap();
        app.serve(Router::new().route("/orders", get(async || "").route_layer(guard.into_layer())));

        let response = app.get("/orders").await;

        assert_eq!(response.status(), status, "{role}");
    }
}

#[tokio::test]
async fn refuses_an_action_without_a_decision_point() {
    let app = app("zitadel").await;
    let action = ZitadelSubject::Action(ZitadelAction::new("read"));
    assert!(app.auth.guards().permission(action).is_err());
}
