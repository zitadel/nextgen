use std::net::ToSocketAddrs;
use std::sync::Arc;

use bytes::Bytes;
use rmcp::handler::server::tool::Extension;
use rmcp::transport::streamable_http_server::StreamableHttpServerConfig;
use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
use rmcp::{ServerHandler, tool, tool_handler, tool_router};
use warp::filters::BoxedFilter;
use warp::http::StatusCode;
use warp::http::header::CONTENT_TYPE;
use warp::reply::Response;
use warp::{Filter, Rejection, Reply};
use zitadel_auth::ZitadelAudience;
use zitadel_auth::ZitadelProtectedResource;
use zitadel_auth::ZitadelResourceUrl;
use zitadel_auth::ZitadelRole;
use zitadel_auth::ZitadelScope;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::policy::{ZitadelMcpEndpoint, ZitadelMcpServer, ZitadelPolicy, caller, create};
use zitadel_auth::warp::{ZitadelWarpPrincipal, ZitadelWarpRequire, mcp, routes};

type Route = BoxedFilter<(Response,)>;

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

fn html(body: String) -> Response {
    warp::reply::html(body).into_response()
}

fn json(body: String) -> Response {
    warp::reply::with_header(body, CONTENT_TYPE, "application/json").into_response()
}

fn refused(response: Response, api: bool) -> Response {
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
    let answer = if api {
        json(format!(
            "{{\"status\": {}, \"message\": \"{message}\"}}\n",
            status.as_u16()
        ))
    } else {
        html(page(
            status.canonical_reason().unwrap_or_default(),
            &format!("<p>{message}</p>\n<p><a href=\"/\">Back to the start</a></p>"),
        ))
    };
    let (answer_parts, body) = answer.into_parts();
    let (mut parts, _) = response.into_parts();
    parts.headers.remove(warp::http::header::CONTENT_LENGTH);
    for (name, value) in &answer_parts.headers {
        parts.headers.insert(name.clone(), value.clone());
    }
    Response::from_parts(parts, body)
}

fn home(auth: &ZitadelAuth) -> Result<Route, Box<dyn std::error::Error>> {
    Ok(ZitadelWarpRequire::new(auth.guards().login()?).protect(
        warp::path::end().and(warp::get()).map(|| ()),
        |(): (), caller: ZitadelWarpPrincipal, _: Bytes| async move {
            html(page(
                "Signed in",
                &format!(
                    "<p>Hello {}.</p>\n<form method=\"post\" action=\"/auth/logout\"><button type=\"submit\">Sign out</button></form>",
                    html_escape(caller.principal().id().as_str())
                ),
            ))
        },
    ))
}

fn todos(api: &ZitadelProtectedResource) -> Route {
    ZitadelWarpRequire::new(api.guard())
        .protect(
            warp::path!("api" / "todos").and(warp::get()).map(|| ()),
            |(): (), caller: ZitadelWarpPrincipal, _: Bytes| async move {
                json(format!(
                    "{{\"caller\": {}, \"todos\": [\"Write the report\", \"Review the pull request\"]}}\n",
                    json_string(caller.principal().id().as_str())
                ))
            },
        )
        .map(|response: Response| refused(response, true))
        .boxed()
}

fn admin_api(api: &ZitadelProtectedResource) -> Route {
    ZitadelWarpRequire::new(api.guard())
        .protect(
            warp::path!("api" / "admin").and(warp::get()).map(|| ()),
            |(): (), caller: ZitadelWarpPrincipal, _: Bytes| async move {
                json(format!(
                    "{{\"caller\": {}, \"role\": \"admin\"}}\n",
                    json_string(caller.principal().id().as_str())
                ))
            },
        )
        .map(|response: Response| refused(response, true))
        .boxed()
}

fn reports(auth: &ZitadelAuth) -> Result<Route, Box<dyn std::error::Error>> {
    Ok(ZitadelWarpRequire::new(auth.guards().role("admin")?)
        .protect(
            warp::path!("reports").and(warp::get()).map(|| ()),
            |(): (), caller: ZitadelWarpPrincipal, _: Bytes| async move {
                html(page(
                    "Reports",
                    &format!(
                        "<p>Reports for {}.</p>",
                        html_escape(caller.principal().id().as_str())
                    ),
                ))
            },
        )
        .map(|response: Response| refused(response, false))
        .boxed())
}

async fn not_found(rejection: Rejection) -> Result<Response, Rejection> {
    if rejection.is_not_found() {
        return Ok(warp::reply::with_status(
            html("<h1>Not found</h1>".to_owned()),
            StatusCode::NOT_FOUND,
        )
        .into_response());
    }
    Err(rejection)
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

#[tool_handler(router = Self::tool_router(), name = "warp-demo", version = "1")]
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
    let authority = rest.split('/').next().unwrap_or_default().to_owned();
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
    let api_document = warp::path!(".well-known" / "oauth-protected-resource" / "api")
        .and(mcp(todos_api.document()));
    let mcp_document = warp::path!(".well-known" / "oauth-protected-resource" / "mcp")
        .and(mcp(endpoint.metadata()));
    let app: Route = routes(auth.routes()?)
        .or(home(&auth)?)
        .unify()
        .boxed()
        .or(todos(&todos_api))
        .unify()
        .boxed()
        .or(admin_api(&admin_api_resource))
        .unify()
        .boxed()
        .or(reports(&auth)?)
        .unify()
        .boxed()
        .or(api_document)
        .unify()
        .boxed()
        .or(mcp_document)
        .unify()
        .boxed()
        .or(warp::path("mcp").and(mcp(service)))
        .unify()
        .boxed()
        .recover(not_found)
        .unify()
        .boxed();
    let address = authority
        .to_socket_addrs()?
        .next()
        .ok_or("APP_ORIGIN has no socket address")?;
    println!("listening on {origin}");
    warp::serve(app).run(address).await;
    Ok(())
}
