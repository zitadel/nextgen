use http::header::LOCATION;
use salvo::http::StatusCode;
use salvo::test::TestClient;
use salvo::{Router, Service};

use super::*;
use crate::testkit::web::web_auth;
use crate::testkit::{ZitadelFakeIssuer, ZitadelFixedClock};

#[cfg(feature = "mcp-rmcp-3")]
mod mcp {
    use std::sync::Arc;

    use http::header::WWW_AUTHENTICATE;
    use rmcp::transport::streamable_http_server::StreamableHttpServerConfig;
    use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
    use salvo::http::StatusCode;
    use salvo::test::{ResponseExt, TestClient};
    use salvo::{Router, Service};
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
    fn mounted(world: &World) -> impl salvo::Handler + use<> {
        let todos = world.todos.clone();
        ZitadelSalvoMcp::new(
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
        let service = Service::new(Router::with_path("mcp").goal(mounted(&world)));

        let answer = TestClient::post("http://mcp.test/mcp")
            .add_header("host", "mcp.test", true)
            .add_header("content-type", "application/json", true)
            .add_header("accept", "application/json, text/event-stream", true)
            .raw_json(CALL)
            .send(&service)
            .await;

        assert_eq!(answer.status_code, Some(StatusCode::UNAUTHORIZED));
        assert!(answer.headers().contains_key(WWW_AUTHENTICATE));
    }

    #[tokio::test]
    async fn a_body_over_the_limit_of_the_endpoint_is_refused_with_413() {
        let limited = world(Todos::with_tools(&json!({})), false, |b| {
            b.anonymous_listing(false).body_limit(64 * 1024)
        });
        let service = Service::new(Router::with_path("mcp").goal(mounted(&limited)));

        let answer = TestClient::post("http://mcp.test/mcp")
            .add_header("host", "mcp.test", true)
            .add_header("content-type", "application/json", true)
            .raw_json("x".repeat(64 * 1024 + 1))
            .send(&service)
            .await;

        assert_eq!(answer.status_code, Some(StatusCode::PAYLOAD_TOO_LARGE));
    }

    #[tokio::test]
    async fn the_metadata_document_is_served_under_its_own_path() {
        let world = hidden();
        let service = Service::new(
            Router::with_path(".well-known/oauth-protected-resource/mcp")
                .goal(ZitadelSalvoMcp::metadata(&world.endpoint)),
        );

        let mut answer =
            TestClient::get("http://mcp.test/.well-known/oauth-protected-resource/mcp")
                .send(&service)
                .await;

        assert_eq!(answer.status_code, Some(StatusCode::OK));
        let text = answer.take_string().await.unwrap_or_default();
        assert!(text.contains("resource"));
    }
}

#[tokio::test]
async fn the_login_routes_answer_under_a_nested_path() {
    let clock = ZitadelFixedClock::at(1_000_000);
    let auth = web_auth(&clock);
    let service = Service::new(
        Router::with_path("auth/{**rest}")
            .goal(ZitadelSalvoRoutes::new(auth.routes().expect("routes"))),
    );

    let nested = TestClient::get("http://app.test/auth/login")
        .send(&service)
        .await;
    let unnested = TestClient::get("http://app.test/login")
        .send(&service)
        .await;

    assert_eq!(nested.status_code, Some(StatusCode::FOUND));
    assert_eq!(unnested.status_code, Some(StatusCode::NOT_FOUND));
}

#[tokio::test]
async fn a_browser_login_is_redirected_to_the_issuer() {
    let clock = ZitadelFixedClock::at(1_000_000);
    let auth = web_auth(&clock);
    let service = Service::new(
        Router::with_path("auth/{**rest}")
            .goal(ZitadelSalvoRoutes::new(auth.routes().expect("routes"))),
    );

    let answer = TestClient::get("http://app.test/auth/login")
        .add_header("sec-fetch-site", "none", true)
        .add_header("sec-fetch-mode", "navigate", true)
        .send(&service)
        .await;

    assert_eq!(answer.status_code, Some(StatusCode::FOUND));
    let location = answer.headers()[LOCATION]
        .to_str()
        .unwrap_or_default()
        .to_owned();
    assert!(
        location.starts_with(ZitadelFakeIssuer::ISSUER),
        "{location}"
    );
}
