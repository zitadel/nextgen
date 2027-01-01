//! A Poem application that logs users in with Zitadel. It has the login routes, a page for a
//! signed-in user, a page that needs the role `admin`, and an MCP endpoint that needs a caller.

use std::sync::Arc;

use poem::endpoint::make_sync;
use poem::listener::TcpListener;
use poem::{Endpoint, EndpointExt, Request, Route, Server, handler};
use rmcp::ServerHandler;
use rmcp::transport::streamable_http_server::StreamableHttpServerConfig;
use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::permission::ZitadelSubject;
use zitadel_auth::poem::{
    ZitadelPoemMcp, ZitadelPoemPrincipal, ZitadelPoemRequire, ZitadelPoemRoutes,
};
use zitadel_auth::policy::{ZitadelMcpEndpoint, ZitadelMcpServer};

const ADDRESS: &str = "127.0.0.1:3010";
const RESOURCE: &str = "http://localhost:3010/mcp";

/// The MCP server of the example. It has no tools, so the endpoint answers the handshake only.
#[derive(Clone)]
struct Hello;

impl ServerHandler for Hello {}

#[handler]
#[allow(clippy::needless_pass_by_value)]
fn home(principal: ZitadelPoemPrincipal) -> String {
    format!("Hello {}\n", principal.principal().id().as_str())
}

fn admin() -> impl Endpoint<Output = &'static str> {
    make_sync(|_: Request| "Welcome, admin\n")
}

#[tokio::main]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(std::env::vars_os())?).build()?;
    let login = auth.guards().login()?;
    let admin_role: zitadel_auth::identifier::ZitadelRole = "admin".parse()?;
    let admin_guard = auth.guards().permission(ZitadelSubject::from(admin_role))?;

    let endpoint = ZitadelMcpEndpoint::builder(&auth)
        .resource_url(RESOURCE.parse()?)
        .anonymous_listing(false)
        .build()?;

    let app = Route::new()
        .nest("/auth", ZitadelPoemRoutes::new(auth.routes()?))
        .at("/home", home.with(ZitadelPoemRequire::new(login)))
        .at("/admin", admin().with(ZitadelPoemRequire::new(admin_guard)))
        .at(
            "/mcp",
            ZitadelPoemMcp::new(
                &endpoint,
                |_: &http::request::Parts| Ok(ZitadelMcpServer::new(Hello)),
                Arc::new(LocalSessionManager::default()),
                StreamableHttpServerConfig::default(),
            ),
        )
        .at(
            "/.well-known/oauth-protected-resource/mcp",
            ZitadelPoemMcp::metadata(&endpoint),
        );

    println!("listening on http://{ADDRESS}");
    Server::new(TcpListener::bind(ADDRESS)).run(app).await?;
    Ok(())
}
