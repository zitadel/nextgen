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
async fn a_login_without_a_team_asks_for_no_team() {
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
