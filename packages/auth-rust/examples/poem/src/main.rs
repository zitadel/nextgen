use std::sync::Arc;

use http::header::{CONTENT_LENGTH, CONTENT_TYPE};
use poem::error::ResponseError;
use poem::http::StatusCode;
use poem::listener::TcpListener;
use poem::web::{Data, Html};
use poem::{EndpointExt, Response, Route, Server, get, handler};
use rmcp::handler::server::tool::Extension;
use rmcp::transport::streamable_http_server::StreamableHttpServerConfig;
use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
use rmcp::{ServerHandler, tool, tool_handler, tool_router};
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::poem::{
    ZitadelPoemMcp, ZitadelPoemPrincipal, ZitadelPoemRefusal, ZitadelPoemRequire, ZitadelPoemRoutes,
};
use zitadel_auth::policy::{ZitadelMcpEndpoint, ZitadelMcpServer, ZitadelPolicy, caller, create};
use zitadel_auth::{
    ZitadelAudience, ZitadelResourceDocument, ZitadelResourceUrl, ZitadelRole, ZitadelScope,
};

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

#[handler]
fn home(caller: ZitadelPoemPrincipal) -> Html<String> {
    Html(page(
        "Signed in",
        &format!(
            "<p>Hello {}.</p>\n<form method=\"post\" action=\"/auth/logout\"><button type=\"submit\">Sign out</button></form>",
            html_escape(caller.principal().id().as_str())
        ),
    ))
}

#[handler]
fn todos(caller: ZitadelPoemPrincipal) -> Response {
    Response::builder()
        .content_type("application/json")
        .body(format!(
            "{{\"caller\": {}, \"todos\": [\"Write the report\", \"Review the pull request\"]}}\n",
            json_string(caller.principal().id().as_str())
        ))
}

#[handler]
fn admin_api(caller: ZitadelPoemPrincipal) -> Response {
    Response::builder()
        .content_type("application/json")
        .body(format!(
            "{{\"caller\": {}, \"role\": \"admin\"}}\n",
            json_string(caller.principal().id().as_str())
        ))
}

#[handler]
fn reports(caller: ZitadelPoemPrincipal) -> Html<String> {
    Html(page(
        "Reports",
        &format!(
            "<p>Reports for {}.</p>",
            html_escape(caller.principal().id().as_str())
        ),
    ))
}

#[handler]
fn api_metadata(document: Data<&ZitadelResourceDocument>) -> Response {
    let servers: Vec<String> = document
        .authorization_servers
        .iter()
        .map(|issuer| json_string(issuer.as_str()))
        .collect();
    let scopes: Vec<String> = document
        .scopes_supported
        .iter()
        .map(|scope| json_string(scope.as_str()))
        .collect();
    Response::builder()
        .content_type("application/json")
        .body(format!(
            "{{\"resource\": {}, \"authorization_servers\": [{}], \"scopes_supported\": [{}], \"bearer_methods_supported\": [{}]}}\n",
            json_string(document.resource.as_str()),
            servers.join(", "),
            scopes.join(", "),
            document
                .bearer_methods_supported
                .iter()
                .map(|method| json_string(method))
                .collect::<Vec<_>>()
                .join(", ")
        ))
}

async fn api_errors(refusal: ZitadelPoemRefusal) -> Response {
    refused(refusal, true)
}

async fn page_errors(refusal: ZitadelPoemRefusal) -> Response {
    refused(refusal, false)
}

fn refused(refusal: ZitadelPoemRefusal, api: bool) -> Response {
    let response = refusal.as_response();
    let status = response.status();
    if !(status.is_client_error() || status.is_server_error()) {
        return response;
    }
    let message = match status {
        StatusCode::UNAUTHORIZED => "Send a valid bearer token to use this route.",
        StatusCode::FORBIDDEN => {
            "Your token does not have the scope or role that this route needs."
        }
        _ => "The server could not check your access. Try again later.",
    };
    let (content_type, body) = if api {
        (
            "application/json",
            format!(
                "{{\"status\": {}, \"message\": \"{message}\"}}\n",
                status.as_u16()
            ),
        )
    } else {
        (
            "text/html; charset=utf-8",
            page(
                status.canonical_reason().unwrap_or_default(),
                &format!("<p>{message}</p>\n<p><a href=\"/\">Back to the start</a></p>"),
            ),
        )
    };
    let mut answer = Response::builder()
        .status(status)
        .content_type(content_type)
        .body(body);
    for (name, value) in response.headers() {
        if name != CONTENT_TYPE && name != CONTENT_LENGTH {
            answer.headers_mut().append(name.clone(), value.clone());
        }
    }
    answer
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
    let origin = std::env::var("APP_ORIGIN")
        .ok()
        .filter(|value| !value.is_empty())
        .unwrap_or_else(|| ORIGIN.to_owned());
    let rest = origin
        .split_once("://")
        .map_or(origin.as_str(), |(_, rest)| rest);
    let authority = rest.split('/').next().unwrap_or_default();
    let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(std::env::vars_os())?).build()?;
    let audience = auth
        .config()
        .client_id()
        .as_str()
        .parse::<ZitadelAudience>()?;
    let api: ZitadelResourceUrl = format!("{origin}/api").parse()?;
    let login = auth.guards().login()?;
    let admin_guard = auth.guards().role("admin")?;
    let todos_api = auth
        .resource(api.clone())
        .audiences([audience.clone()])
        .scopes(["todos:read".parse::<ZitadelScope>()?]);
    let admin_api_guard = auth
        .resource(api)
        .audiences([audience])
        .roles(["admin".parse::<ZitadelRole>()?]);
    let document = todos_api.document();
    let endpoint = ZitadelMcpEndpoint::builder(&auth)
        .resource_url(format!("{origin}/mcp").parse()?)
        .tools(Reports::tool_router())
        .build()?;

    let app = Route::new()
        .at("/", get(home.with(ZitadelPoemRequire::new(login))))
        .nest("/auth", ZitadelPoemRoutes::new(auth.routes()?))
        .at(
            "/api/todos",
            get(todos
                .with(ZitadelPoemRequire::new(todos_api.guard()))
                .catch_error(api_errors)),
        )
        .at(
            "/api/admin",
            get(admin_api
                .with(ZitadelPoemRequire::new(admin_api_guard.guard()))
                .catch_error(api_errors)),
        )
        .at(
            "/reports",
            get(reports
                .with(ZitadelPoemRequire::new(admin_guard))
                .catch_error(page_errors)),
        )
        .at(
            "/.well-known/oauth-protected-resource/api",
            get(api_metadata.data(document)),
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
        );

    println!("listening on {origin}");
    Server::new(TcpListener::bind(authority)).run(app).await?;
    Ok(())
}
