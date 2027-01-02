use std::sync::Arc;

use rmcp::handler::server::tool::Extension;
use rmcp::transport::streamable_http_server::StreamableHttpServerConfig;
use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
use rmcp::{ServerHandler, tool, tool_handler, tool_router};
use rocket::http::Status;
use rocket::response::Responder;
use rocket::response::content::{RawHtml, RawJson};
use rocket::{Request, Route, catch, catchers, get, routes};
use zitadel_auth::ZitadelAudience;
use zitadel_auth::ZitadelResourceUrl;
use zitadel_auth::ZitadelRole;
use zitadel_auth::ZitadelScope;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::policy::{ZitadelMcpEndpoint, ZitadelMcpServer, ZitadelPolicy, caller, create};
use zitadel_auth::rocket::{ZitadelRocketPrincipal, ZitadelRocketRequire};

const ORIGIN: &str = "http://localhost:3000";

fn html_escape(text: &str) -> String {
    text.replace('&', "&amp;")
        .replace('<', "&lt;")
        .replace('>', "&gt;")
        .replace('"', "&quot;")
        .replace('\'', "&#39;")
}

fn json_string(text: &str) -> String {
    let mut out = String::from("\"");
    for c in text.chars() {
        match c {
            '"' => out.push_str("\\\""),
            '\\' => out.push_str("\\\\"),
            c if c < ' ' => out.push_str(&format!("\\u{:04x}", u32::from(c))),
            c => out.push(c),
        }
    }
    out.push('"');
    out
}

fn page(title: &str, body: &str) -> String {
    format!(
        "<!doctype html>\n<meta charset=\"utf-8\">\n<title>{title}</title>\n<h1>{title}</h1>\n{body}\n"
    )
}

#[get("/")]
fn home(caller: ZitadelRocketPrincipal) -> RawHtml<String> {
    RawHtml(page(
        "Signed in",
        &format!(
            "<p>Hello {}.</p>\n<form method=\"post\" action=\"/auth/logout\"><button type=\"submit\">Sign out</button></form>",
            html_escape(caller.principal().id().as_str())
        ),
    ))
}

#[get("/api/todos")]
fn todos(caller: ZitadelRocketPrincipal) -> RawJson<String> {
    RawJson(format!(
        "{{\"caller\": {}, \"todos\": [\"Write the report\", \"Review the pull request\"]}}\n",
        json_string(caller.principal().id().as_str())
    ))
}

#[get("/api/admin")]
fn admin_api(caller: ZitadelRocketPrincipal) -> RawJson<String> {
    RawJson(format!(
        "{{\"caller\": {}, \"role\": \"admin\"}}\n",
        json_string(caller.principal().id().as_str())
    ))
}

#[get("/reports")]
fn reports(caller: ZitadelRocketPrincipal) -> RawHtml<String> {
    RawHtml(page(
        "Reports",
        &format!(
            "<p>Reports for {}.</p>",
            html_escape(caller.principal().id().as_str())
        ),
    ))
}

enum Refusal {
    Json(Status, String),
    Html(Status, String),
    Plain(Status),
}

impl<'r> Responder<'r, 'static> for Refusal {
    fn respond_to(self, request: &'r Request<'_>) -> rocket::response::Result<'static> {
        match self {
            Self::Json(status, body) => (status, RawJson(body)).respond_to(request),
            Self::Html(status, body) => (status, RawHtml(body)).respond_to(request),
            Self::Plain(status) => status.respond_to(request),
        }
    }
}

fn refusal(request: &Request<'_>, status: Status) -> Refusal {
    let path = request.uri().path().as_str();
    if !matches!(path, "/api/todos" | "/api/admin" | "/reports") {
        return Refusal::Plain(status);
    }
    let api = path.starts_with("/api/");
    let message = match status {
        Status::Unauthorized => "Send a valid bearer token to use this route.",
        Status::Forbidden => "Your token does not have the scope or role that this route needs.",
        _ => "The server could not check your access. Try again later.",
    };
    if api {
        Refusal::Json(
            status,
            format!(
                "{{\"status\": {}, \"message\": \"{message}\"}}\n",
                status.code
            ),
        )
    } else {
        Refusal::Html(
            status,
            page(
                status.reason().unwrap_or_default(),
                &format!("<p>{message}</p>\n<p><a href=\"/\">Back to the start</a></p>"),
            ),
        )
    }
}

#[catch(401)]
fn unauthorized(request: &Request<'_>) -> Refusal {
    refusal(request, Status::Unauthorized)
}

#[catch(403)]
fn forbidden(request: &Request<'_>) -> Refusal {
    refusal(request, Status::Forbidden)
}

#[catch(500)]
fn failed(request: &Request<'_>) -> Refusal {
    refusal(request, Status::InternalServerError)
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
    let origin = std::env::var("APP_ORIGIN")
        .ok()
        .filter(|value| !value.is_empty())
        .unwrap_or_else(|| ORIGIN.to_owned());
    let rest = origin
        .split_once("://")
        .map_or(origin.as_str(), |(_, rest)| rest);
    let port: u16 = rest
        .rsplit_once(':')
        .map_or(Ok(80), |(_, port)| port.parse())?;
    let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(std::env::vars_os())?).build()?;
    let audience = auth
        .config()
        .client_id()
        .as_str()
        .parse::<ZitadelAudience>()?;
    let api: ZitadelResourceUrl = format!("{origin}/api").parse()?;
    let todos_api = auth
        .resource(api.clone())
        .audiences([audience.clone()])
        .scopes(["todos:read".parse::<ZitadelScope>()?]);
    let admin_api_resource = auth
        .resource(api)
        .audiences([audience])
        .roles(["admin".parse::<ZitadelRole>()?]);
    let reports_server = Reports;
    let endpoint = ZitadelMcpEndpoint::builder(&auth)
        .resource_url(format!("{origin}/mcp").parse()?)
        .tools(Reports::tool_router())
        .build()?;
    let service = endpoint.serve(
        move |_: &_| Ok(ZitadelMcpServer::new(reports_server.clone())),
        Arc::new(LocalSessionManager::default()),
        StreamableHttpServerConfig::default(),
    );
    let mut mcp_routes: Vec<Route> = zitadel_auth::rocket::mcp("/mcp", &endpoint, &service);
    mcp_routes.push(zitadel_auth::rocket::metadata(
        "/.well-known/oauth-protected-resource/mcp",
        &endpoint,
        &endpoint.metadata(),
    ));
    mcp_routes.push(zitadel_auth::rocket::metadata(
        "/.well-known/oauth-protected-resource/api",
        &endpoint,
        &todos_api.document(),
    ));

    let login = ZitadelRocketRequire::new(auth.guards().login()?);
    let todos_guard = ZitadelRocketRequire::new(todos_api.guard());
    let admin_api_guard = ZitadelRocketRequire::new(admin_api_resource.guard());
    let admin_page = ZitadelRocketRequire::new(auth.guards().role("admin")?);
    let figment = rocket::Config::figment().merge(("port", port));
    let _rocket = rocket::custom(figment)
        .attach(ZitadelRocketRequire::fairing())
        .mount("/", login.protect(routes![home])?)
        .mount("/", todos_guard.protect(routes![todos])?)
        .mount("/", admin_api_guard.protect(routes![admin_api])?)
        .mount("/", admin_page.protect(routes![reports])?)
        .mount("/", zitadel_auth::rocket::routes(&auth.routes()?))
        .mount("/", mcp_routes)
        .register("/", catchers![unauthorized, forbidden, failed])
        .launch()
        .await?;
    Ok(())
}
