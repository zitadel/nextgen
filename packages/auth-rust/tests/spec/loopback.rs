use zitadel_auth::failure::ZitadelErrorCode;
use zitadel_auth::login::ZitadelLoopbackLogin;

use crate::fixture::app;

#[tokio::test]
async fn a_tool_whose_browser_does_not_open_fails_the_login() {
    let app = app("zitadel").await;

    let error = ZitadelLoopbackLogin::new(app.auth.login())
        .login(|_| Err("no browser".into()))
        .await
        .err()
        .unwrap();

    assert_eq!(error.code(), ZitadelErrorCode::LoginRefused);
}

#[tokio::test]
async fn a_login_that_the_server_refused_is_reported() {
    let app = app("zitadel").await;

    let error = ZitadelLoopbackLogin::new(app.auth.login())
        .login(|address| {
            let asked = url::Url::parse(address).unwrap();
            let find = |key: &str| {
                asked
                    .query_pairs()
                    .find(|(name, _)| name == key)
                    .unwrap()
                    .1
                    .into_owned()
            };
            let mut back = url::Url::parse(&find("redirect_uri")).unwrap();
            back.query_pairs_mut()
                .append_pair("error", "access_denied")
                .append_pair("state", &find("state"));
            let back = back.to_string();
            tokio::spawn(async move { reqwest::get(back).await });
            Ok(())
        })
        .await
        .err()
        .unwrap();

    assert_eq!(error.code(), ZitadelErrorCode::LoginRefused);
}
