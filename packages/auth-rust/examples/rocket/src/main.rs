//! A Rocket application that shows each part of `zitadel-auth`: a PKCE login and logout, a page for
//! a signed-in user, a bearer API, a role rule, a scope rule, the application's own error page and
//! an MCP endpoint.

use std::sync::Arc;

use rmcp::handler::server::tool::Extension;
use rmcp::transport::streamable_http_server::StreamableHttpServerConfig;
use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
use rmcp::{ServerHandler, tool, tool_handler, tool_router};
use rocket::response::content::RawHtml;
use rocket::{Route, catch, catchers, get, routes};
use zitadel_auth::ZitadelAudience;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::policy::{ZitadelMcpEndpoint, ZitadelMcpServer, ZitadelPolicy, caller, create};
use zitadel_auth::rocket::{ZitadelRocketPrincipal, ZitadelRocketRequire};

/// The home page. It is open to everyone and links to the pages.
#[get("/")]
fn home() -> RawHtml<&'static str> {
    RawHtml(
        "<p>Welcome. <a href=\"/account\">Log in</a></p><ul><li><a href=\"/account\">Account</a></li><li><a href=\"/admin\">Admin</a></li><li><a href=\"/reports\">Reports</a></li></ul>",
    )
}

/// The signed-in page. The user ID comes from the login server, so it is not escaped here.
#[get("/account")]
fn account(caller: ZitadelRocketPrincipal) -> RawHtml<String> {
    RawHtml(format!(
        r#"<p>Hello {}</p><form method="post" action="/auth/logout"><button>Log out</button></form>"#,
        caller.principal().id().as_str()
    ))
}

/// Needs the role `admin` in the team of the caller.
#[get("/admin")]
fn admin() -> &'static str {
    "Admins only\n"
}

/// Needs the scope `reports:read` in the token.
#[get("/reports")]
fn reports() -> &'static str {
    "Reports\n"
}

/// The bearer API. It answers the caller of the token that the guard checked.
#[get("/api/orders")]
fn orders(caller: ZitadelRocketPrincipal) -> String {
    format!("Orders of {}\n", caller.principal().id().as_str())
}

/// The application's own page for a refusal with status `401`. The headers of the refusal, such as
/// the challenge of a bearer token, are added by the fairing of the guards.
#[catch(401)]
fn unauthorized() -> RawHtml<&'static str> {
    RawHtml("<h1>Unauthorized</h1><p>Log in with an account that may see this page.</p>")
}

/// The application's own page for a refusal with status `403`.
#[catch(403)]
fn forbidden() -> RawHtml<&'static str> {
    RawHtml("<h1>Forbidden</h1><p>Log in with an account that may see this page.</p>")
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

#[tool_handler(router = Self::tool_router(), name = "rocket-demo", version = "1")]
impl ServerHandler for Reports {}

#[rocket::main]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let port: u16 = std::env::var("PORT")
        .unwrap_or_else(|_| "3000".to_owned())
        .parse()?;
    let origin = format!("http://localhost:{port}");
    let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(std::env::vars_os())?).build()?;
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
    let service = endpoint.serve(
        move |_: &_| Ok(ZitadelMcpServer::new(reports_server.clone())),
        Arc::new(LocalSessionManager::default()),
        StreamableHttpServerConfig::default(),
    );

    let login = ZitadelRocketRequire::new(auth.guards().login()?);
    let admin_role = ZitadelRocketRequire::new(auth.guards().role("admin")?);
    let scope = ZitadelRocketRequire::new(auth.guards().scope("reports:read")?);
    let bearer = ZitadelRocketRequire::new(api.guard());
    let mut mcp_routes: Vec<Route> = zitadel_auth::rocket::mcp("/mcp", &endpoint, &service);
    mcp_routes.push(zitadel_auth::rocket::metadata(
        "/.well-known/oauth-protected-resource/mcp",
        &endpoint,
        &endpoint.metadata(),
    ));
    mcp_routes.push(zitadel_auth::rocket::metadata(
        "/.well-known/oauth-protected-resource/api",
        &endpoint,
        &api.document(),
    ));

    let figment = rocket::Config::figment().merge(("port", port));
    let _rocket = rocket::custom(figment)
        .attach(ZitadelRocketRequire::fairing())
        .mount("/", routes![home])
        .mount("/", login.protect(routes![account])?)
        .mount("/", admin_role.protect(routes![admin])?)
        .mount("/", scope.protect(routes![reports])?)
        .mount("/", bearer.protect(routes![orders])?)
        .mount("/", zitadel_auth::rocket::routes(&auth.routes()?))
        .mount("/", mcp_routes)
        .register("/", catchers![unauthorized, forbidden])
        .launch()
        .await?;
    Ok(())
}
