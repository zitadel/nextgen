//! A Poem application that shows each part of `zitadel-auth`: a PKCE login and logout, a page for a
//! signed-in user, a bearer API, a role rule, a scope rule, the application's own error page and an
//! MCP endpoint.

use std::sync::Arc;

use http::header::{CONTENT_LENGTH, CONTENT_TYPE};
use poem::error::ResponseError;
use poem::http::StatusCode;
use poem::listener::TcpListener;
use poem::web::Html;
use poem::{EndpointExt, Response, Route, Server, get, handler};
use rmcp::handler::server::tool::Extension;
use rmcp::transport::streamable_http_server::StreamableHttpServerConfig;
use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
use rmcp::{ServerHandler, tool, tool_handler, tool_router};
use zitadel_auth::ZitadelAudience;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::poem::{
    ZitadelPoemMcp, ZitadelPoemPrincipal, ZitadelPoemRefusal, ZitadelPoemRequire, ZitadelPoemRoutes,
};
use zitadel_auth::policy::{ZitadelMcpEndpoint, ZitadelMcpServer, ZitadelPolicy, caller, create};

/// The home page. It is open to everyone and links to the pages.
#[handler]
fn home() -> Html<&'static str> {
    Html(
        "<p>Welcome. <a href=\"/account\">Log in</a></p><ul><li><a href=\"/account\">Account</a></li><li><a href=\"/admin\">Admin</a></li><li><a href=\"/reports\">Reports</a></li></ul>",
    )
}

/// The signed-in page. The user ID comes from the login server, so it is not escaped here.
#[handler]
fn account(caller: ZitadelPoemPrincipal) -> Html<String> {
    Html(format!(
        r#"<p>Hello {}</p><form method="post" action="/auth/logout"><button>Log out</button></form>"#,
        caller.principal().id().as_str()
    ))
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
fn orders(caller: ZitadelPoemPrincipal) -> String {
    format!("Orders of {}\n", caller.principal().id().as_str())
}

/// The application's own error page. It answers a refusal with status `401` or `403` with a page of
/// its own, and keeps the headers of the refusal, such as the challenge of a bearer token and a
/// renewed cookie. Every other refusal, such as the redirect to the login page, is answered as the
/// guard set it.
async fn app_errors(refusal: ZitadelPoemRefusal) -> Response {
    let response = refusal.as_response();
    let status = response.status();
    if status != StatusCode::UNAUTHORIZED && status != StatusCode::FORBIDDEN {
        return response;
    }
    let body = format!(
        "<h1>{}</h1><p>Log in with an account that may see this page.</p>",
        status.canonical_reason().unwrap_or("Error")
    );
    let mut page = Response::builder()
        .status(status)
        .content_type("text/html; charset=utf-8")
        .body(body);
    for (name, value) in response.headers() {
        if name != CONTENT_TYPE && name != CONTENT_LENGTH {
            page.headers_mut().append(name.clone(), value.clone());
        }
    }
    page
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

#[tool_handler(router = Self::tool_router(), name = "poem-demo", version = "1")]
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

    let app = Route::new()
        .at("/", get(home))
        .nest("/auth", ZitadelPoemRoutes::new(auth.routes()?))
        .at(
            "/account",
            get(account.with(ZitadelPoemRequire::new(login))),
        )
        .at(
            "/admin",
            get(admin.with(ZitadelPoemRequire::new(admin_guard))),
        )
        .at(
            "/reports",
            get(reports.with(ZitadelPoemRequire::new(scope_guard))),
        )
        .at(
            "/api/orders",
            get(orders.with(ZitadelPoemRequire::new(api.guard()))),
        )
        .at(
            "/mcp",
            ZitadelPoemMcp::new(
                &endpoint,
                |_: &http::request::Parts| Ok(ZitadelMcpServer::new(Reports)),
                Arc::new(LocalSessionManager::default()),
                StreamableHttpServerConfig::default(),
            ),
        )
        .at(
            "/.well-known/oauth-protected-resource/mcp",
            ZitadelPoemMcp::metadata(&endpoint),
        )
        .catch_error(app_errors);

    println!("listening on {origin}");
    Server::new(TcpListener::bind(format!("127.0.0.1:{port}")))
        .run(app)
        .await?;
    Ok(())
}
