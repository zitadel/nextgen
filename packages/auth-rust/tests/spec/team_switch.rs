use axum::Router;
use axum::http::StatusCode;
use axum::routing::get;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::failure::ZitadelErrorCode;
use zitadel_auth::guard::ZitadelGuardExt as _;
use zitadel_auth::session::ZitadelUserSession;

use crate::fixture::app;
use zitadel_auth_axum::ZitadelCurrentSession;

async fn switch(auth: ZitadelAuth, session: ZitadelUserSession) -> StatusCode {
    let other = "other".parse().unwrap();
    let refused = auth.sessions().unwrap().switch_team(&session, other).await;
    match refused.map_err(|e| e.code()) {
        Err(ZitadelErrorCode::LoginRequired) => StatusCode::OK,
        _ => StatusCode::INTERNAL_SERVER_ERROR,
    }
}

#[tokio::test]
async fn needs_a_new_login_for_another_team() {
    let mut app = app("zitadel").await;
    let auth = app.auth.clone();
    let guard = app.auth.guards().login().unwrap().into_layer();
    let route =
        get(move |session: ZitadelCurrentSession| switch(auth.clone(), session.into_inner()));
    app.serve(
        Router::new()
            .route("/orders", app.guarded())
            .route("/switch", route.route_layer(guard)),
    );
    app.get("/orders").await;

    let response = app.get("/switch").await;

    assert_eq!(response.status(), 200);
}
