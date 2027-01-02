use axum::Router;
use axum::routing::get;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::guard::ZitadelGuardExt as _;

use crate::fixture::{SECRET, whoami};

/// An application with the hosted login of the server at this address.
fn hosted_app(address: &str) -> ZitadelAuth {
    let config = ZitadelAuthConfig::hosted(
        address.parse().expect("an address"),
        "p1".parse().unwrap(),
        zitadel_auth::credential::ZitadelSecret::new(SECRET),
    );
    ZitadelAuth::builder(config)
        .build()
        .expect("an application")
}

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
    let auth = hosted_app(&address);
    let request = http::Request::get("/")
        .header("cookie", "zitadel_session_p1=token")
        .body(())
        .unwrap();

    let sessions = auth.sessions().unwrap();
    let session = sessions.load(&request.into_parts().0).await.unwrap();

    assert_eq!(session.expect("a session").user_id.as_str(), "ada");
}

#[tokio::test]
async fn a_request_without_the_cookie_has_no_session() {
    let auth = hosted_app("http://127.0.0.1:1");

    let sessions = auth.sessions().unwrap();
    let session = sessions.load(&http::Request::new(()).into_parts().0).await;

    assert!(session.unwrap().is_none());
}

/// Serves a router on a free port and returns its address.
async fn spawn(routes: Router) -> String {
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let address = format!("http://{}", listener.local_addr().unwrap());
    tokio::spawn(async move { axum::serve(listener, routes).await });
    address
}

/// A session server that knows one signed-in user for any session.
async fn session_server() -> String {
    let answer = || async {
        (
            [("content-type", "application/json")],
            r#"{"session_id":"s1","project_id":"p1","user_id":"ada"}"#,
        )
    };
    spawn(Router::new().fallback(get(answer).post(answer))).await
}

#[tokio::test]
async fn sends_a_visitor_to_the_login_page_of_the_application() {
    let auth = hosted_app(&session_server().await);
    let guard = auth.guards().login().unwrap().into_layer();
    let url = spawn(Router::new().route("/orders", get(whoami).route_layer(guard))).await;
    let client = reqwest::Client::builder()
        .redirect(reqwest::redirect::Policy::none())
        .build()
        .unwrap();

    let response = client
        .get(format!("{url}/orders"))
        .header("accept", "text/html")
        .send()
        .await
        .unwrap();

    assert_eq!(response.headers()["location"], "/login?next=%2Forders");
}

#[tokio::test]
async fn names_the_signed_in_user() {
    let auth = hosted_app(&session_server().await);
    let guard = auth.guards().login().unwrap().into_layer();
    let url = spawn(Router::new().route("/orders", get(whoami).route_layer(guard))).await;

    let response = reqwest::Client::new()
        .get(format!("{url}/orders"))
        .header("cookie", "zitadel_session_p1=good")
        .send()
        .await
        .unwrap();

    assert_eq!(response.text().await.unwrap(), "ada");
}
