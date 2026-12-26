use axum::Router;
use axum::routing::get;
use zitadel_auth::authorize::ZitadelAssurance;
use zitadel_auth::guard::ZitadelGuardExt as _;

use crate::fixture::{app, location, whoami};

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
