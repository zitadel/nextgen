use zitadel_auth::login::ZitadelLoopbackLogin;

use crate::common::server;

#[tokio::test]
async fn a_tool_logs_in_through_the_browser() {
    let server = server().await;
    let auth = server.auth();

    let tokens = ZitadelLoopbackLogin::new(auth.login())
        .login(|url| {
            let url = url.to_owned();
            tokio::spawn(async move {
                let login = url::Url::parse(&url).unwrap();
                let redirect = login
                    .query_pairs()
                    .find(|(k, _)| k == "redirect_uri")
                    .unwrap()
                    .1
                    .into_owned();
                let spare = url::Url::parse(&redirect).unwrap();
                let address = ("127.0.0.1", spare.port().unwrap());
                let _idle = tokio::net::TcpStream::connect(address).await.unwrap();
                reqwest::get(url).await
            });
            Ok(())
        })
        .await
        .unwrap();

    assert!(tokens.id_token.is_some());
}
