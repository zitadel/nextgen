use axum::Router;
use axum::routing::get;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::failure::ZitadelAuthError;
use zitadel_auth::guard::ZitadelGuardExt as _;
use zitadel_auth::login::ZitadelLoginStartOptions;
use zitadel_auth::port::ZitadelBody;
use zitadel_auth::session::ZitadelUserSession;

use crate::fixture::{API, app};
use zitadel_auth_axum::ZitadelCurrentSession;

const BILLING: &str = "https://billing.example.com";

/// Asks for a token of `api` and tells how it went.
async fn token(auth: ZitadelAuth, session: ZitadelUserSession, api: &str) -> String {
    let api = api.parse().unwrap();
    let next = auth.tokens().access_token_for(&session, &api).await;
    let next = next.map_err(ZitadelAuthError::from);
    match next.and_then(|n| n.access_token_for(&api).cloned()) {
        Ok(_) => "a token".to_owned(),
        Err(error) => error.code().as_str().to_owned(),
    }
}

async fn start(auth: ZitadelAuth, asked: &str) -> http::Response<ZitadelBody> {
    let options = ZitadelLoginStartOptions::new()
        .resource(asked.parse().unwrap())
        .return_to("/token");
    auth.login().start(options).await.unwrap().into()
}

/// Logs in for `asked`, then asks for a token of `wanted`.
async fn run(asked: &'static str, wanted: &'static str) -> String {
    let mut app = app("zitadel").await;
    let guard = app.auth.guards().login().unwrap().into_layer();
    let auth = app.auth.clone();
    let route = get(move |session: ZitadelCurrentSession| {
        token(auth.clone(), session.into_inner(), wanted)
    });
    let auth = app.auth.clone();
    let login = get(move || start(auth.clone(), asked));
    app.serve(
        Router::new()
            .route("/token", route.route_layer(guard))
            .route("/start", login),
    );
    app.get("/start").await.text().await.unwrap()
}

#[tokio::test]
async fn a_login_gets_a_token_for_another_api() {
    assert_eq!(run(API, API).await, "a token");
}

#[tokio::test]
async fn an_api_that_the_login_did_not_ask_for_is_refused() {
    assert_eq!(run(API, BILLING).await, "config_invalid");
}

#[tokio::test]
async fn a_token_that_does_not_name_the_api_is_refused() {
    assert_eq!(run(BILLING, BILLING).await, "token_invalid");
}

#[tokio::test]
async fn the_login_route_asks_for_the_named_api() {
    let mut app = app("zitadel").await;
    app.serve(Router::new());

    let path = format!("{}/auth/login?resource={BILLING}", app.url);
    let response = app.still.get(path).send().await.unwrap();

    let location = response.headers()["location"].to_str().unwrap();
    assert!(location.contains("resource=https%3A%2F%2Fbilling.example.com"));
}
