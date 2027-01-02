//! A Salvo application that shows each part of `zitadel-auth`: a PKCE login and logout, a page for
//! a signed-in user, a bearer API, a role rule, a scope rule, the application's own error page and
//! an MCP endpoint.

use std::sync::Arc;

use rmcp::handler::server::tool::Extension;
use rmcp::transport::streamable_http_server::StreamableHttpServerConfig;
use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
use rmcp::{ServerHandler, tool, tool_handler, tool_router};
use salvo::catcher::Catcher;
use salvo::conn::TcpListener;
use salvo::http::StatusCode;
use salvo::http::errors::StatusError;
use salvo::writing::Text;
use salvo::{Depot, Listener, Response, Router, Server, Service, handler};
use zitadel_auth::ZitadelAudience;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::policy::{ZitadelMcpEndpoint, ZitadelMcpServer, ZitadelPolicy, caller, create};
use zitadel_auth::salvo::{
    ZitadelSalvoDepotExt, ZitadelSalvoMcp, ZitadelSalvoRequire, ZitadelSalvoRoutes,
};

/// The home page. It is open to everyone and links to the pages.
#[handler]
fn home() -> Text<&'static str> {
    Text::Html(
        "<p>Welcome. <a href=\"/account\">Log in</a></p><ul><li><a href=\"/account\">Account</a></li><li><a href=\"/admin\">Admin</a></li><li><a href=\"/reports\">Reports</a></li></ul>",
    )
}

/// The signed-in page. The user ID comes from the login server, so it is not escaped here.
#[handler]
fn account(depot: &mut Depot) -> Result<Text<String>, StatusError> {
    let caller = depot.zitadel_principal()?;
    Ok(Text::Html(format!(
        r#"<p>Hello {}</p><form method="post" action="/auth/logout"><button>Log out</button></form>"#,
        caller.principal().id().as_str()
    )))
}

/// Needs the role `admin` in the team of the caller.
#[handler]
fn admin() -> &'static str {
    "Admins only\n"
}

/// Needs the scope `reports:read` in the token.
#[handler]
fn reports() -> &'static str {
    "Reports\n"
}

/// The bearer API. It answers the caller of the token that the guard checked.
#[handler]
fn orders(depot: &mut Depot) -> Result<String, StatusError> {
    let caller = depot.zitadel_principal()?;
    Ok(format!("Orders of {}\n", caller.principal().id().as_str()))
}

/// The application's own error page. Salvo gives a refusal without a body, so this catcher writes
/// the page for status `401` and `403`, and keeps the status and the headers of the refusal, such
/// as the challenge of a bearer token and a renewed cookie. Every other status is left as it is.
#[handler]
fn app_errors(res: &mut Response) {
    let status = res.status_code.unwrap_or(StatusCode::INTERNAL_SERVER_ERROR);
    if status != StatusCode::UNAUTHORIZED && status != StatusCode::FORBIDDEN {
        return;
    }
    res.render(Text::Html(format!(
        "<h1>{}</h1><p>Log in with an account that may see this page.</p>",
        status.canonical_reason().unwrap_or("Error")
    )));
}

#[derive(Clone)]
struct Reports;

#[tool_router]
impl Reports {
    #[tool(description = "Says who you are.")]
    #[allow(clippy::unused_self)]
    fn whoami(&self, Extension(parts): Extension<http::request::Parts>) -> String {
        caller(&parts).map_or_else(String::new, |who| who.id.to_string())
    }

    #[tool(
        description = "Lists the reports.",
        meta = create(ZitadelPolicy::new().scopes(["reports:read"]))
    )]
    #[allow(clippy::unused_self)]
    fn list_reports(&self) -> String {
        "monthly\nquarterly".to_owned()
    }
}

#[tool_handler(router = Self::tool_router(), name = "salvo-demo", version = "1")]
impl ServerHandler for Reports {}

#[tokio::main]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let port = std::env::var("PORT").unwrap_or_else(|_| "3000".to_owned());
    let origin = format!("http://localhost:{port}");
    let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(std::env::vars_os())?).build()?;
    let login = auth.guards().login()?;
    let admin_guard = auth.guards().role("admin")?;
    let scope_guard = auth.guards().scope("reports:read")?;
    let mut api = auth.resource(format!("{origin}/api").parse()?);
    // The audience of the token when it is not the address of the API, for example the ID of a
    // Zitadel project.
    if let Ok(audience) = std::env::var("API_AUDIENCE") {
        api = api.audiences([audience.parse::<ZitadelAudience>()?]);
    }
    let endpoint = ZitadelMcpEndpoint::builder(&auth)
        .resource_url(format!("{origin}/mcp").parse()?)
        .tools(Reports::tool_router())
        .visible_to_everyone(true)
        .build()?;
    let reports_server = Reports;
    let mcp = ZitadelSalvoMcp::new(
        &endpoint,
        move |_: &_| Ok(ZitadelMcpServer::new(reports_server.clone())),
        Arc::new(LocalSessionManager::default()),
        StreamableHttpServerConfig::default(),
    );

    let router = Router::new()
        .push(Router::with_path("/").get(home))
        .push(Router::with_path("auth/{**rest}").goal(ZitadelSalvoRoutes::new(auth.routes()?)))
        .push(
            Router::with_path("account")
                .hoop(ZitadelSalvoRequire::new(login))
                .goal(account),
        )
        .push(
            Router::with_path("admin")
                .hoop(ZitadelSalvoRequire::new(admin_guard))
                .goal(admin),
        )
        .push(
            Router::with_path("reports")
                .hoop(ZitadelSalvoRequire::new(scope_guard))
                .goal(reports),
        )
        .push(
            Router::with_path("api/orders")
                .hoop(ZitadelSalvoRequire::new(api.guard()))
                .goal(orders),
        )
        .push(Router::with_path("mcp").goal(mcp))
        .push(
            Router::with_path(".well-known/oauth-protected-resource/mcp")
                .goal(ZitadelSalvoMcp::metadata(&endpoint)),
        );
    let service = Service::new(router).catcher(Catcher::default().hoop(app_errors));

    println!("listening on {origin}");
    let acceptor = TcpListener::new(format!("127.0.0.1:{port}")).bind().await;
    Server::new(acceptor).serve(service).await;
    Ok(())
}
