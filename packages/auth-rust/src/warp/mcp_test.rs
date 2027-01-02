use http::{HeaderValue, StatusCode};
use serde_json::json;
use warp::Filter;

use super::*;
use crate::policy::endpoint::tests::{Todos, world};

/// An endpoint that lists its tools to no anonymous caller, so every call must carry a caller.
fn hidden() -> crate::policy::endpoint::tests::World {
    world(Todos::with_tools(&json!({})), false, |b| {
        b.anonymous_listing(false)
    })
}

const CALL: &str = r#"{"jsonrpc":"2.0","id":1,"method":"tools/list"}"#;

#[tokio::test]
async fn an_anonymous_call_is_refused_with_the_challenge_of_the_endpoint() {
    let world = hidden();
    let app = warp::path("mcp").and(mcp(world.service.clone()));

    let answer = warp::test::request()
        .method("POST")
        .path("/mcp")
        .header("host", "mcp.test")
        .header("content-type", "application/json")
        .header("accept", "application/json, text/event-stream")
        .body(CALL)
        .reply(&app)
        .await;

    assert_eq!(answer.status(), StatusCode::UNAUTHORIZED);
    assert!(
        answer
            .headers()
            .contains_key(http::header::WWW_AUTHENTICATE)
    );
}

#[tokio::test]
async fn the_metadata_document_is_served_under_its_own_path() {
    let world = hidden();
    let app = warp::path!(".well-known" / "oauth-protected-resource" / "mcp")
        .and(mcp(world.endpoint.metadata()));

    let answer = warp::test::request()
        .path("/.well-known/oauth-protected-resource/mcp")
        .reply(&app)
        .await;

    assert_eq!(answer.status(), StatusCode::OK);
    assert!(String::from_utf8_lossy(answer.body()).contains("resource"));
}

#[tokio::test]
async fn a_request_with_a_body_over_the_limit_is_refused_by_the_endpoint() {
    let world = hidden();
    let app = warp::path("mcp").and(mcp(world.service.clone()));
    let oversized = "x".repeat(2 * 1024 * 1024);

    let answer = warp::test::request()
        .method("POST")
        .path("/mcp")
        .header("host", "mcp.test")
        .header("content-type", "application/json")
        .header(
            "content-length",
            HeaderValue::from(oversized.len())
                .to_str()
                .unwrap_or_default(),
        )
        .body(oversized)
        .reply(&app)
        .await;

    assert_eq!(answer.status(), StatusCode::PAYLOAD_TOO_LARGE);
}
