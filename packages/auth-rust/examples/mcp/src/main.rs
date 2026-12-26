//! An MCP server whose tools need a Zitadel access token.

use std::sync::Arc;

use axum::Router;
use rmcp::handler::server::tool::Extension;
use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
use rmcp::transport::streamable_http_server::{StreamableHttpServerConfig, StreamableHttpService};
use rmcp::{ServerHandler, tool, tool_handler, tool_router};
use tower_layer::Layer as _;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::identifier::ZitadelAudience;
use zitadel_auth::mcp::{ZitadelAccess, ZitadelMcpGate, caller, rule};

#[derive(Clone)]
struct Todos;

#[tool_router]
impl Todos {
    #[tool(
        description = "Tells who you are",
        meta = rule(ZitadelAccess::new().roles(["admin"]))
    )]
    #[allow(clippy::unused_self)]
    fn whoami(&self, Extension(parts): Extension<http::request::Parts>) -> String {
        caller(&parts).map_or_else(String::new, |who| who.id.to_string())
    }
}

#[tool_handler(router = Self::tool_router())]
impl ServerHandler for Todos {}

#[tokio::main]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(std::env::vars_os())?).build()?;
    let mut gate = ZitadelMcpGate::builder(&auth)
        .resource_url("http://localhost:3002/mcp".parse()?)
        .tools(Todos::tool_router());
    if let Ok(audience) = std::env::var("API_AUDIENCE") {
        gate = gate.audiences([audience.parse::<ZitadelAudience>()?]);
    }
    let gate = gate.build(|| Ok(Todos))?;
    let service = StreamableHttpService::new(
        || Ok(Todos),
        Arc::new(LocalSessionManager::default()),
        StreamableHttpServerConfig::default(),
    );
    let app = Router::new()
        .route_service("/.well-known/oauth-protected-resource/mcp", gate.metadata())
        .route_service("/mcp", gate.layer(service));
    let listener = tokio::net::TcpListener::bind("127.0.0.1:3002").await?;
    axum::serve(listener, app).await?;
    Ok(())
}
