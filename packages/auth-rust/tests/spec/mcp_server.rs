use std::sync::Arc;

use axum::Router;
use rmcp::transport::streamable_http_server::StreamableHttpServerConfig;
use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
use rmcp::{ServerHandler, tool, tool_handler, tool_router};
use zitadel_auth::dialect::ZitadelPrincipalKind;
use zitadel_auth::policy::{ZitadelMcpEndpoint, ZitadelMcpServer};

use crate::fixture::{API, App, app};

#[derive(Clone)]
struct Orders;

#[tool_router]
impl Orders {
    #[tool(description = "Lists the orders")]
    #[allow(clippy::unused_self)]
    fn list(&self) -> String {
        "none".into()
    }
}

#[allow(clippy::unused_async_trait_impl)]
#[tool_handler(router = Self::tool_router())]
impl ServerHandler for Orders {}

/// Puts an MCP server with one tool behind the endpoint of the application.
pub fn serve_mcp(app: &mut App) -> String {
    let address = format!("{}/mcp", app.url);
    let endpoint = ZitadelMcpEndpoint::builder(&app.auth)
        .resource_url(address.parse().unwrap())
        .audiences([API.parse().unwrap()])
        .callers([ZitadelPrincipalKind::User, ZitadelPrincipalKind::Service])
        .build()
        .unwrap();
    let service = endpoint.serve(
        |_| Ok(ZitadelMcpServer::new(Orders)),
        Arc::new(LocalSessionManager::default()),
        StreamableHttpServerConfig::default(),
    );
    app.serve(
        Router::new()
            .route_service(
                "/.well-known/oauth-protected-resource/mcp",
                endpoint.metadata(),
            )
            .route_service("/mcp", service),
    );
    address
}

async fn post(address: &str, method: &str, token: Option<&str>) -> reqwest::Response {
    let mut request = reqwest::Client::new()
        .post(address)
        .header("accept", "application/json, text/event-stream")
        .json(&serde_json::json!({
            "jsonrpc": "2.0", "id": 1, "method": method,
            "params": {"protocolVersion": "2025-06-18", "capabilities": {},
                       "clientInfo": {"name": "agent", "version": "1"}}
        }));
    if let Some(token) = token {
        request = request.bearer_auth(token);
    }
    request.send().await.unwrap()
}

#[tokio::test]
async fn an_mcp_server_answers_a_call_with_a_token() {
    let mut app = app("zitadel").await;
    let address = serve_mcp(&mut app);
    let token = app.service_token().await;

    let response = post(&address, "initialize", Some(token.reveal())).await;

    assert_eq!(response.status(), 200);
}

#[tokio::test]
async fn refuses_a_call_without_a_token_and_names_its_login_server() {
    let mut app = app("zitadel").await;
    let address = serve_mcp(&mut app);

    let response = post(&address, "tools/call", None).await;

    assert_eq!(response.status(), 401);
    assert!(
        response.headers()["www-authenticate"]
            .to_str()
            .unwrap()
            .contains("resource_metadata=")
    );
}

#[tokio::test]
async fn refuses_a_token_that_is_not_one() {
    let mut app = app("zitadel").await;
    let address = serve_mcp(&mut app);

    let response = post(&address, "tools/call", Some("nonsense")).await;

    assert_eq!(response.status(), 401);
}

#[tokio::test]
async fn refuses_a_request_for_another_host() {
    let mut app = app("zitadel").await;
    let address = serve_mcp(&mut app);

    let response = reqwest::Client::new()
        .post(&address)
        .header("host", "evil.example.com")
        .header("accept", "application/json, text/event-stream")
        .json(&serde_json::json!({
            "jsonrpc": "2.0", "id": 1, "method": "tools/call",
            "params": {"name": "a"}
        }))
        .send()
        .await
        .unwrap();

    assert!(response.status().as_u16() >= 400);
}
