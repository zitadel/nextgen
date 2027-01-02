use std::sync::Arc;

use axum::Router;
use axum::body::Body;
use axum::extract::Request;
use axum::middleware::{self, Next};
use axum::response::{Html, IntoResponse, Response};
use axum::routing::get;
use http::header::{CONTENT_LENGTH, CONTENT_TYPE};
use http::{HeaderValue, StatusCode};
use rmcp::handler::server::tool::Extension;
use rmcp::transport::streamable_http_server::StreamableHttpServerConfig;
use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
use rmcp::{ServerHandler, tool, tool_handler, tool_router};
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::guard::ZitadelGuardExt as _;
use zitadel_auth::policy::{ZitadelMcpEndpoint, ZitadelMcpServer, ZitadelPolicy, caller, create};
use zitadel_auth::{
    ZitadelAudience, ZitadelAxumPrincipal, ZitadelAxumUserSession, ZitadelResourceUrl, ZitadelRole,
    ZitadelScope,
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

async fn home(session: ZitadelAxumUserSession) -> Html<String> {
    Html(page(
        "Signed in",
        &format!(
            "<p>Hello {}.</p>\n<form method=\"post\" action=\"/auth/logout\"><button type=\"submit\">Sign out</button></form>",
            html_escape(session.user_id.as_str())
        ),
    ))
}

async fn todos(caller: ZitadelAxumPrincipal) -> impl IntoResponse {
    (
        [(CONTENT_TYPE, "application/json")],
        format!(
            "{{\"caller\": {}, \"todos\": [\"Write the report\", \"Review the pull request\"]}}\n",
            json_string(caller.id().as_str())
        ),
    )
}

async fn admin_api(caller: ZitadelAxumPrincipal) -> impl IntoResponse {
    (
        [(CONTENT_TYPE, "application/json")],
        format!(
            "{{\"caller\": {}, \"role\": \"admin\"}}\n",
            json_string(caller.id().as_str())
        ),
    )
}

async fn reports(session: ZitadelAxumUserSession) -> Html<String> {
    Html(page(
        "Reports",
        &format!(
            "<p>Reports for {}.</p>",
            html_escape(session.user_id.as_str())
        ),
    ))
}

async fn app_errors(request: Request, next: Next) -> Response {
    let path = request.uri().path().to_owned();
    let response = next.run(request).await;
    let status = response.status();
    if !matches!(path.as_str(), "/api/todos" | "/api/admin" | "/reports")
        || !(status == StatusCode::UNAUTHORIZED
            || status == StatusCode::FORBIDDEN
            || status.is_server_error())
    {
        return response;
    }
    let message = match status {
        StatusCode::UNAUTHORIZED => "Send a valid bearer token to use this route.",
        StatusCode::FORBIDDEN => {
            "Your token does not have the scope or role that this route needs."
        }
        _ => "The server could not check your access. Try again later.",
    };
    let (content_type, body) = if path.starts_with("/api/") {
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
    let (mut parts, _) = response.into_parts();
    parts
        .headers
        .insert(CONTENT_TYPE, HeaderValue::from_static(content_type));
    parts
        .headers
        .insert(CONTENT_LENGTH, HeaderValue::from(body.len()));
    Response::from_parts(parts, Body::from(body))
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
    let todos_api = auth
        .resource(api.clone())
        .audiences([audience.clone()])
        .scopes(["todos:read".parse::<ZitadelScope>()?]);
    let admin_api_guard = auth
        .resource(api)
        .audiences([audience])
        .roles(["admin".parse::<ZitadelRole>()?]);
    let reports_page = Reports;
    let endpoint = ZitadelMcpEndpoint::builder(&auth)
        .resource_url(format!("{origin}/mcp").parse()?)
        .tools(Reports::tool_router())
        .build()?;
    let service = endpoint.serve(
        move |_: &_| Ok(ZitadelMcpServer::new(reports_page.clone())),
        Arc::new(LocalSessionManager::default()),
        StreamableHttpServerConfig::default(),
    );
    let signed_in = Router::new()
        .route("/", get(home))
        .route_layer(auth.guards().login()?.into_layer());
    let todos_route = Router::new()
        .route("/api/todos", get(todos))
        .route_layer(todos_api.guard().into_layer());
    let admin_route = Router::new()
        .route("/api/admin", get(admin_api))
        .route_layer(admin_api_guard.guard().into_layer());
    let reports_route = Router::new()
        .route("/reports", get(reports))
        .route_layer(auth.guards().role("admin")?.into_layer());
    let app = Router::new()
        .route_service("/auth/{*path}", auth.routes()?)
        .route_service(
            "/.well-known/oauth-protected-resource/api",
            todos_api.document(),
        )
        .route_service(
            "/.well-known/oauth-protected-resource/mcp",
            endpoint.metadata(),
        )
        .route_service("/mcp", service)
        .merge(signed_in)
        .merge(todos_route)
        .merge(admin_route)
        .merge(reports_route)
        .fallback(not_found)
        .layer(auth.session_middleware()?)
        .layer(middleware::from_fn(app_errors));
    let listener = tokio::net::TcpListener::bind(authority).await?;
    println!("listening on {origin}");
    axum::serve(listener, app).await?;
    Ok(())
}
