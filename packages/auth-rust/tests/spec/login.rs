use std::time::Duration;

use axum::Router;
use zitadel_auth::login::ZitadelLoopbackLogin;

use crate::fixture::app;

#[tokio::test]
async fn a_user_without_a_session_logs_in() {
    let mut app = app("zitadel").await;
    app.serve(Router::new().route("/orders", app.guarded()));

    let response = app.get("/orders").await;

    assert_eq!(response.url().path(), "/orders");
    assert_eq!(response.text().await.unwrap(), "ada");
}

#[tokio::test]
async fn a_command_line_tool_logs_in() {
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
