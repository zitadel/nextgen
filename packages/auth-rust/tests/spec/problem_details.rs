use axum::Router;
use axum::routing::get;
use zitadel_auth::guard::ZitadelGuardExt as _;

use crate::fixture::{API, app};

#[tokio::test]
async fn a_refusal_has_problem_details() {
    let mut app = app("zitadel").await;
    let api = app.auth.resource(API.parse().unwrap()).problem_details();
    let route = get(async || "orders").route_layer(api.guard().into_layer());
    app.serve(Router::new().route("/api", route));

    let response = app.get("/api").await;

    assert_eq!(response.status(), 401);
    assert_eq!(
        response.headers()["content-type"],
        "application/problem+json"
    );
}

#[tokio::test]
async fn a_refusal_without_problem_details_has_no_body() {
    let mut app = app("zitadel").await;
    let api = app.auth.resource(API.parse().unwrap());
    let route = get(async || "orders").route_layer(api.guard().into_layer());
    app.serve(Router::new().route("/api", route));

    let response = app.get("/api").await;

    assert_eq!(response.status(), 401);
    assert_eq!(response.text().await.unwrap(), "");
}
