use axum::Router;
use zitadel_auth::login::ZitadelLoginStartOptions;

use crate::fixture::app;

#[tokio::test]
async fn a_login_for_a_team_asks_for_the_team() {
    let app = app("zitadel").await;
    let options = ZitadelLoginStartOptions::new().team("acme".parse().unwrap());

    let redirect = app.auth.login().start(options).await.unwrap();

    let response: http::Response<()> = redirect.into();
    let location = response.headers()["location"].to_str().unwrap();
    assert!(
        location.contains("urn%3Azitadel%3Aiam%3Aorg%3Aid%3Aacme"),
        "{location}"
    );
}

#[tokio::test]
async fn a_project_of_an_api_that_is_not_asked_for_is_refused() {
    let app = app("zitadel").await;
    let api = "https://billing.example.com".parse().unwrap();
    let options = ZitadelLoginStartOptions::new().project(api, "287123".parse().unwrap());

    let error = app.auth.login().start(options).await.unwrap_err();

    assert_eq!(error.code().as_str(), "config_invalid");
}

#[tokio::test]
async fn asks_for_no_team_when_none_is_named() {
    let app = app("zitadel").await;

    let redirect = app
        .auth
        .login()
        .start(ZitadelLoginStartOptions::new())
        .await
        .unwrap();

    let response: http::Response<()> = redirect.into();
    let location = response.headers()["location"].to_str().unwrap();
    assert!(
        !location.contains("urn%3Azitadel%3Aiam%3Aorg%3Aid"),
        "{location}"
    );
}

#[tokio::test]
async fn gives_a_session_of_that_team() {
    let mut app = app("zitadel").await;
    app.serve(Router::new().route("/orders", app.guarded()));

    let response = app
        .get("/auth/login?team=acme&return_to=/orders")
        .await;

    assert_eq!(response.text().await.unwrap(), "ada");
}

#[tokio::test]
async fn is_refused_when_the_server_answers_for_another_team() {
    let mut app = app("zitadel").await;
    app.serve(Router::new());

    let response = app
        .browser
        .get(format!("{}/auth/login?team=other", app.url))
        .send()
        .await
        .unwrap();

    assert!(response.status().as_u16() >= 400);
}
