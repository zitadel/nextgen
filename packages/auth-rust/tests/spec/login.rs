use std::time::Duration;

use axum::Router;
use zitadel_auth::login::ZitadelLoopbackLogin;

use crate::fixture::{app, location};

#[tokio::test]
async fn logs_a_user_without_a_session_in() {
    let mut app = app("zitadel").await;
    app.serve(Router::new().route("/orders", app.guarded()));

    let response = app.get("/orders").await;

    assert_eq!(response.url().path(), "/orders");
    assert_eq!(response.text().await.unwrap(), "ada");
}

#[tokio::test]
async fn logs_a_command_line_tool_in() {
    let app = app("zitadel").await;
    let tokens = ZitadelLoopbackLogin::new(app.auth.login())
        .login(|address| {
            let address = address.to_owned();
            tokio::spawn(async move { reqwest::get(address).await });
            Ok(())
        })
        .timeout(Duration::from_secs(30))
        .await
        .unwrap();
    assert!(tokens.id_token.is_some());
    assert_ne!(tokens.access_token.reveal(), "");
}

#[tokio::test]
async fn sends_the_browser_to_the_login_server_with_pkce() {
    let mut app = app("zitadel").await;
    app.serve(Router::new().route("/orders", app.guarded()));

    let first = app
        .still
        .get(format!("{}/orders", app.url))
        .send()
        .await
        .unwrap();

    assert!(
        location(&first).contains("code_challenge_method=S256"),
        "{}",
        location(&first)
    );
}

#[tokio::test]
async fn refuses_a_callback_that_no_login_of_the_browser_started() {
    let mut app = app("zitadel").await;
    app.serve(Router::new());

    let response = app
        .still
        .get(format!("{}/auth/callback?code=c&state=unknown", app.url))
        .send()
        .await
        .unwrap();

    assert_eq!(response.status(), 400);
}

#[tokio::test]
async fn refuses_a_callback_that_was_used_before() {
    let mut app = app("zitadel").await;
    app.serve(Router::new().route("/orders", app.guarded()));
    let back = app.callback("/orders").await;
    app.browser.get(back.clone()).send().await.unwrap();

    let again = app.still.get(back).send().await.unwrap();

    assert_eq!(again.status(), 400);
}

#[tokio::test]
async fn refuses_a_login_that_the_login_server_refused() {
    let mut app = app("zitadel").await;
    app.serve(Router::new().route("/orders", app.guarded()));
    let started = app
        .still
        .get(format!("{}/orders", app.url))
        .send()
        .await
        .unwrap();
    let state = url::Url::parse(&location(&started))
        .unwrap()
        .query_pairs()
        .find(|(name, _)| name == "state")
        .unwrap()
        .1
        .into_owned();

    let response = app
        .still
        .get(format!(
            "{}/auth/callback?error=access_denied&state={state}",
            app.url
        ))
        .send()
        .await
        .unwrap();

    assert_eq!(response.status(), 403);
}

#[tokio::test]
async fn never_returns_to_another_site() {
    let mut app = app("zitadel").await;
    app.serve(Router::new());

    let response = app
        .browser
        .get(format!(
            "{}/auth/login?return_to=https://evil.example.com/",
            app.url
        ))
        .send()
        .await
        .unwrap();

    assert_eq!(
        response.url().origin(),
        url::Url::parse(&app.url).unwrap().origin()
    );
}
