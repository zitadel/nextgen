//! An axum application that shows each part of `zitadel-auth`: a PKCE login and logout, a page
//! for a signed-in user, a bearer API, a role rule, a scope rule, the application's own error page
//! and an MCP endpoint.

use std::sync::Arc;

use axum::Router;
use axum::middleware;
use axum::response::{Html, IntoResponse, Response};
use axum::routing::get;
use http::StatusCode;
use rmcp::handler::server::tool::Extension;
use rmcp::transport::streamable_http_server::StreamableHttpServerConfig;
use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
use rmcp::{ServerHandler, tool, tool_handler, tool_router};
use zitadel_auth::ZitadelAudience;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::guard::ZitadelGuardExt as _;
use zitadel_auth::policy::{ZitadelMcpEndpoint, ZitadelMcpServer, ZitadelPolicy, caller, create};
use zitadel_auth::{ZitadelAxumPrincipal, ZitadelAxumUserSession};

/// The home page. It greets a signed-in user and links to the pages.
async fn home(session: Option<ZitadelAxumUserSession>) -> Html<String> {
    let greeting = session.map_or_else(
        || "Welcome. <a href=\"/account\">Log in</a>".to_owned(),
        |session| format!("Welcome back {}.", session.user_id),
    );
    Html(format!(
        "<p>{greeting}</p><ul><li><a href=\"/account\">Account</a></li><li><a href=\"/admin\">Admin</a></li><li><a href=\"/reports\">Reports</a></li></ul>"
    ))
}

/// The signed-in page. The user ID comes from the login server, so it is not escaped here.
async fn account(session: ZitadelAxumUserSession) -> Html<String> {
    Html(format!(
        r#"<p>Hello {}</p><form method="post" action="/auth/logout"><button>Log out</button></form>"#,
        session.user_id
    ))
}

/// Needs the role `admin` in the team of the caller.
async fn admin() -> &'static str {
    "Admins only\n"
}

/// Needs the scope `reports:read` in the token.
async fn report_page() -> &'static str {
    "Reports\n"
}

/// The bearer API. It answers the caller of the token that the guard checked.
async fn orders(caller: ZitadelAxumPrincipal) -> String {
    format!("Orders of {}\n", caller.id())
}

/// The application's own error page. It keeps the status and the headers of the refusal, such as
/// the challenge of a bearer token and a renewed cookie, and replaces its empty body.
async fn app_errors(response: Response) -> Response {
    let status = response.status();
    if status != StatusCode::UNAUTHORIZED && status != StatusCode::FORBIDDEN {
        return response;
    }
    let mut page = (
        status,
        Html(format!(
            "<h1>{}</h1><p>Log in with an account that may see this page.</p>",
            status.canonical_reason().unwrap_or("Error")
        )),
    )
        .into_response();
    for (name, value) in response.headers() {
        page.headers_mut().append(name.clone(), value.clone());
    }
    page
}

async fn not_found() -> (StatusCode, Html<&'static str>) {
    (StatusCode::NOT_FOUND, Html("<h1>Not found</h1>"))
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

#[tool_handler(router = Self::tool_router(), name = "axum-demo", version = "1")]
impl ServerHandler for Reports {}

#[tokio::main]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let port = std::env::var("PORT").unwrap_or_else(|_| "3000".to_owned());
    let origin = format!("http://localhost:{port}");
    let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(std::env::vars_os())?).build()?;
    let mut api = auth.resource(format!("{origin}/api").parse()?);
    // The audience of the token when it is not the address of the API, for example the ID of a
    // Zitadel project.
    if let Ok(audience) = std::env::var("API_AUDIENCE") {
        api = api.audiences([audience.parse::<ZitadelAudience>()?]);
    }
    let reports = Reports;
    let endpoint = ZitadelMcpEndpoint::builder(&auth)
        .resource_url(format!("{origin}/mcp").parse()?)
        .tools(Reports::tool_router())
        .visible_to_everyone(true)
        .build()?;
    let service = endpoint.serve(
        move |_: &_| Ok(ZitadelMcpServer::new(reports.clone())),
        Arc::new(LocalSessionManager::default()),
        StreamableHttpServerConfig::default(),
    );
    let signed_in = Router::new()
        .route("/account", get(account))
        .route_layer(auth.guards().login()?.into_layer());
    let admin = Router::new()
        .route("/admin", get(admin))
        .route_layer(auth.guards().role("admin")?.into_layer());
    let scoped = Router::new()
        .route("/reports", get(report_page))
        .route_layer(auth.guards().scope("reports:read")?.into_layer());
    let bearer = Router::new()
        .route("/api/orders", get(orders))
        .route_layer(api.guard().into_layer());
    let app = Router::new()
        .route("/", get(home))
        .route_service("/auth/{*path}", auth.routes()?)
        .route_service("/.well-known/oauth-protected-resource/api", api.document())
        .route_service(
            "/.well-known/oauth-protected-resource/mcp",
            endpoint.metadata(),
        )
        .route_service("/mcp", service)
        .merge(signed_in)
        .merge(admin)
        .merge(scoped)
        .merge(bearer)
        .fallback(not_found)
        .layer(auth.session_middleware()?)
        .layer(middleware::map_response(app_errors));
    let listener = tokio::net::TcpListener::bind(format!("127.0.0.1:{port}")).await?;
    println!("listening on {origin}");
    axum::serve(listener, app).await?;
    Ok(())
}
