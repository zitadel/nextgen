//! A Salvo application that logs users in with Zitadel. It has the login routes, a page for a
//! signed-in user, a page that needs the role `admin`, and an MCP endpoint that needs a caller.

use std::sync::Arc;

use rmcp::ServerHandler;
use rmcp::transport::streamable_http_server::StreamableHttpServerConfig;
use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
use salvo::conn::TcpListener;
use salvo::http::errors::StatusError;
use salvo::{Depot, Listener, Router, Server, Service, handler};
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::permission::ZitadelSubject;
use zitadel_auth::policy::{ZitadelMcpEndpoint, ZitadelMcpServer};
use zitadel_auth::salvo::{
    ZitadelSalvoDepotExt, ZitadelSalvoMcp, ZitadelSalvoRequire, ZitadelSalvoRoutes,
};

const ADDRESS: &str = "127.0.0.1:3011";
const RESOURCE: &str = "http://localhost:3011/mcp";

/// The MCP server of the example. It has no tools, so the endpoint answers the handshake only.
#[derive(Clone)]
struct Hello;

impl ServerHandler for Hello {}

#[handler]
fn home(depot: &mut Depot) -> Result<String, StatusError> {
    let caller = depot.zitadel_principal()?;
    Ok(format!("Hello {}\n", caller.principal().id().as_str()))
}

#[handler]
fn admin() -> &'static str {
    "Welcome, admin\n"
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

    let router = Router::new()
        .push(Router::with_path("auth/{**rest}").goal(ZitadelSalvoRoutes::new(auth.routes()?)))
        .push(
            Router::with_path("home")
                .hoop(ZitadelSalvoRequire::new(login))
                .goal(home),
        )
        .push(
            Router::with_path("admin")
                .hoop(ZitadelSalvoRequire::new(admin_guard))
                .goal(admin),
        )
        .push(Router::with_path("mcp").goal(ZitadelSalvoMcp::new(
            &endpoint,
            |_: &http::request::Parts| Ok(ZitadelMcpServer::new(Hello)),
            Arc::new(LocalSessionManager::default()),
            StreamableHttpServerConfig::default(),
        )))
        .push(
            Router::with_path(".well-known/oauth-protected-resource/mcp")
                .goal(ZitadelSalvoMcp::metadata(&endpoint)),
        );

    println!("listening on http://{ADDRESS}");
    let acceptor = TcpListener::new(ADDRESS).bind().await;
    Server::new(acceptor).serve(Service::new(router)).await;
    Ok(())
}
