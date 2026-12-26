use std::sync::Arc;

use axum::Router;
use axum::routing::get;
use zitadel_auth::credential::ZitadelSecret;
use zitadel_auth::hosted::ZitadelHostedSession;
use zitadel_auth::port::{ZitadelReqwestClient, ZitadelSystemClock};
use zitadel_auth::session::ZitadelUserSessionSource as _;

use crate::fixture::SECRET;

// The session server of the next generation is not in the mock server, so a small server stands
// for it.
#[tokio::test]
async fn a_session_that_the_server_holds_is_read() {
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let address = format!("http://{}", listener.local_addr().unwrap());
    let answer = || async {
        (
            [("content-type", "application/json")],
            r#"{"session_id":"s1","project_id":"p1","user_id":"ada"}"#,
        )
    };
    let sessions = Router::new().fallback(get(answer).post(answer));
    tokio::spawn(async move { axum::serve(listener, sessions).await });
    let hosted = ZitadelHostedSession::new(
        "p1".parse().unwrap(),
        ZitadelSecret::new(SECRET),
        Arc::new(ZitadelReqwestClient::new().unwrap()),
        Arc::new(ZitadelSystemClock),
    )
    .for_server(address.parse().unwrap(), false)
    .unwrap();
    let request = http::Request::get("/")
        .header("cookie", format!("{}=token", hosted.cookie_name()))
        .body(())
        .unwrap();

    let session = hosted.load(&request.into_parts().0).await.unwrap();

    assert_eq!(session.expect("a session").user_id.as_str(), "ada");
}

#[tokio::test]
async fn a_request_without_the_cookie_has_no_session() {
    let hosted = ZitadelHostedSession::new(
        "p1".parse().unwrap(),
        ZitadelSecret::new(SECRET),
        Arc::new(ZitadelReqwestClient::new().unwrap()),
        Arc::new(ZitadelSystemClock),
    )
    .for_server("http://127.0.0.1:1".parse().unwrap(), false)
    .unwrap();

    let session = hosted.load(&http::Request::new(()).into_parts().0).await;

    assert!(session.unwrap().is_none());
}
