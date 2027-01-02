//! A Warp application that shows each part of `zitadel-auth`: a PKCE login and logout, a page for
//! a signed-in user in the filter style, a bearer API and a role rule and a scope rule in the
//! `protect` style, the application's own not-found page and an MCP endpoint.

use std::sync::Arc;

use bytes::Bytes;
use rmcp::handler::server::tool::Extension;
use rmcp::transport::streamable_http_server::StreamableHttpServerConfig;
use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
use rmcp::{ServerHandler, tool, tool_handler, tool_router};
use warp::filters::BoxedFilter;
use warp::http::StatusCode;
use warp::reply::Response;
use warp::{Filter, Rejection, Reply};
use zitadel_auth::ZitadelAudience;
use zitadel_auth::ZitadelProtectedResource;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::policy::{ZitadelMcpEndpoint, ZitadelMcpServer, ZitadelPolicy, caller, create};
use zitadel_auth::warp::{
    ZitadelWarpPrincipal, ZitadelWarpRefusal, ZitadelWarpRequire, mcp, routes,
};

type Route = BoxedFilter<(Response,)>;

fn html(body: String) -> Response {
    warp::reply::html(body).into_response()
}

/// The signed-in page, in the filter style. The branch ends in `recover`, so a refusal of the
/// guard is a reply on this branch and the other routes still see the other requests.
fn account(auth: &ZitadelAuth) -> Result<Route, Box<dyn std::error::Error>> {
    let guard = ZitadelWarpRequire::new(auth.guards().login()?);
    Ok(warp::path("account")
        .and(warp::get())
        .and(guard.extract())
        .map(|caller: ZitadelWarpPrincipal, _: Bytes| {
            let page = format!(
                r#"<p>Hello {}</p><form method="post" action="/auth/logout"><button>Log out</button></form>"#,
                caller.principal().id()
            );
            caller.reply(html(page))
        })
        .recover(ZitadelWarpRefusal::recover)
        .unify()
        .boxed())
}

/// Needs the role `admin` in the team of the caller, in the `protect` style.
fn admin(auth: &ZitadelAuth) -> Result<Route, Box<dyn std::error::Error>> {
    Ok(
        ZitadelWarpRequire::new(auth.guards().role("admin")?).protect(
            warp::path("admin").and(warp::get()).map(|| ()),
            |(): (), _: ZitadelWarpPrincipal, _: Bytes| async {
                html("<p>Admins only</p>".to_owned())
            },
        ),
    )
}

/// Needs the scope `reports:read` in the token, in the `protect` style.
fn reports(auth: &ZitadelAuth) -> Result<Route, Box<dyn std::error::Error>> {
    Ok(
        ZitadelWarpRequire::new(auth.guards().scope("reports:read")?).protect(
            warp::path("reports").and(warp::get()).map(|| ()),
            |(): (), _: ZitadelWarpPrincipal, _: Bytes| async { html("<p>Reports</p>".to_owned()) },
        ),
    )
}

/// The bearer API. It answers the caller of the token that the guard checked.
fn orders(api: &ZitadelProtectedResource) -> Route {
    ZitadelWarpRequire::new(api.guard()).protect(
        warp::path!("api" / "orders").and(warp::get()).map(|| ()),
        |(): (), caller: ZitadelWarpPrincipal, _: Bytes| async move {
            format!("Orders of {}\n", caller.principal().id()).into_response()
        },
    )
}

/// The application's own not-found page. Every other rejection stays a rejection.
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
    let home = warp::path::end()
        .and(warp::get())
        .map(|| html("<p>Welcome. <a href=\"/account\">Account</a></p>".to_owned()));
    let api_document = warp::path(".well-known")
        .and(warp::path("oauth-protected-resource"))
        .and(warp::path("api"))
        .and(mcp(api.document()));
    let mcp_document = warp::path(".well-known")
        .and(warp::path("oauth-protected-resource"))
        .and(warp::path("mcp"))
        .and(mcp(endpoint.metadata()));
    let app: Route = routes(auth.routes()?)
        .or(home)
        .unify()
        .boxed()
        .or(account(&auth)?)
        .unify()
        .boxed()
        .or(admin(&auth)?)
        .unify()
        .boxed()
        .or(reports(&auth)?)
        .unify()
        .boxed()
        .or(orders(&api))
        .unify()
        .boxed()
        .or(warp::path("mcp").and(mcp(service)))
        .unify()
        .boxed()
        .or(api_document)
        .unify()
        .boxed()
        .or(mcp_document)
        .unify()
        .boxed()
        .recover(not_found)
        .unify()
        .boxed();
    println!("listening on {origin}");
    warp::serve(app).run(([127, 0, 0, 1], port)).await;
    Ok(())
}
