use http::header::LOCATION;
use poem::Route;
use poem::listener::{Acceptor, Listener, TcpListener};

use super::*;
use crate::testkit::web::web_auth;
use crate::testkit::{ZitadelFakeIssuer, ZitadelFixedClock};

#[cfg(feature = "mcp-rmcp-3")]
mod mcp {
    use std::sync::Arc;

    use http::header::WWW_AUTHENTICATE;
    use poem::Route;
    use poem::http::StatusCode;
    use poem::test::TestClient;
    use rmcp::transport::streamable_http_server::StreamableHttpServerConfig;
    use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
    use serde_json::json;

    use super::super::*;
    use crate::policy::endpoint::tests::{Todos, World, world};

    /// An endpoint that lists its tools to no anonymous caller, so every call must carry a caller.
    fn hidden() -> World {
        world(Todos::with_tools(&json!({})), false, |b| {
            b.anonymous_listing(false)
        })
    }

    fn config() -> StreamableHttpServerConfig {
        StreamableHttpServerConfig::default()
            .with_legacy_session_mode(false)
            .with_json_response(true)
            .with_allowed_hosts(["mcp.test"])
    }

    /// The MCP endpoint of the world, which the adapter builds from the endpoint.
    fn mounted(world: &World) -> impl Endpoint<Output = Response> + use<> {
        let todos = world.todos.clone();
        ZitadelPoemMcp::new(
            &world.endpoint,
            move |_: &http::request::Parts| Ok(todos.hosted()),
            Arc::new(LocalSessionManager::default()),
            config(),
        )
    }

    const CALL: &str = r#"{"jsonrpc":"2.0","id":1,"method":"tools/list"}"#;

    #[tokio::test]
    async fn an_anonymous_call_is_refused_with_the_challenge_of_the_endpoint() {
        let world = hidden();
        let client = TestClient::new(Route::new().at("/mcp", mounted(&world)));

        let answer = client
            .post("/mcp")
            .header("host", "mcp.test")
            .header("content-type", "application/json")
            .header("accept", "application/json, text/event-stream")
            .body(CALL)
            .send()
            .await;

        answer.assert_status(StatusCode::UNAUTHORIZED);
        assert!(answer.0.headers().contains_key(WWW_AUTHENTICATE));
    }

    #[tokio::test]
    async fn a_body_over_the_limit_of_the_endpoint_is_refused_with_413() {
        let limited = world(Todos::with_tools(&json!({})), false, |b| {
            b.anonymous_listing(false).body_limit(64 * 1024)
        });
        let client = TestClient::new(Route::new().at("/mcp", mounted(&limited)));

        let answer = client
            .post("/mcp")
            .header("host", "mcp.test")
            .header("content-type", "application/json")
            .body("x".repeat(64 * 1024 + 1))
            .send()
            .await;

        answer.assert_status(StatusCode::PAYLOAD_TOO_LARGE);
    }

    #[tokio::test]
    async fn the_metadata_document_is_served_under_its_own_path() {
        let world = hidden();
        let client = TestClient::new(Route::new().at(
            "/.well-known/oauth-protected-resource/mcp",
            ZitadelPoemMcp::metadata(&world.endpoint),
        ));

        let answer = client
            .get("/.well-known/oauth-protected-resource/mcp")
            .send()
            .await;

        answer.assert_status(StatusCode::OK);
        let text = answer.0.into_body().into_string().await.unwrap_or_default();
        assert!(text.contains("resource"));
    }
}

/// Serves `app` on a free port of the loopback address, and returns its base URL and its task. The
/// requests go over a socket, because Poem's test client does not set the original URI of a request.
async fn serve(app: Route) -> (String, tokio::task::JoinHandle<std::io::Result<()>>) {
    let acceptor = TcpListener::bind("127.0.0.1:0")
        .into_acceptor()
        .await
        .expect("a port to listen on");
    let address = Acceptor::local_addr(&acceptor)
        .remove(0)
        .as_socket_addr()
        .copied()
        .expect("a socket address");
    let task = tokio::spawn(poem::Server::new_with_acceptor(acceptor).run(app));
    (format!("http://{address}"), task)
}

fn browser() -> reqwest::Client {
    reqwest::Client::builder()
        .redirect(reqwest::redirect::Policy::none())
        .build()
        .expect("a client")
}

#[tokio::test]
async fn the_login_routes_answer_under_a_nested_path() {
    let auth = web_auth(&ZitadelFixedClock::at(1_000_000));
    let app = Route::new().nest(
        "/auth",
        ZitadelPoemRoutes::new(auth.routes().expect("routes")),
    );
    let (base, server) = serve(app).await;

    let nested = browser().get(format!("{base}/auth/login")).send().await;
    let unnested = browser().get(format!("{base}/login")).send().await;
    server.abort();

    assert_eq!(
        nested.expect("an answer").status(),
        reqwest::StatusCode::FOUND
    );
    assert_eq!(
        unnested.expect("an answer").status(),
        reqwest::StatusCode::NOT_FOUND
    );
}

#[tokio::test]
async fn a_browser_login_is_redirected_to_the_issuer() {
    let auth = web_auth(&ZitadelFixedClock::at(1_000_000));
    let app = Route::new().nest(
        "/auth",
        ZitadelPoemRoutes::new(auth.routes().expect("routes")),
    );
    let (base, server) = serve(app).await;

    let answer = browser()
        .get(format!("{base}/auth/login"))
        .header("sec-fetch-site", "none")
        .header("sec-fetch-mode", "navigate")
        .send()
        .await;
    server.abort();

    let answer = answer.expect("an answer");
    assert_eq!(answer.status(), reqwest::StatusCode::FOUND);
    let location = answer
        .headers()
        .get(LOCATION)
        .and_then(|value| value.to_str().ok())
        .unwrap_or_default();
    assert!(
        location.starts_with(ZitadelFakeIssuer::ISSUER),
        "{location}"
    );
}
