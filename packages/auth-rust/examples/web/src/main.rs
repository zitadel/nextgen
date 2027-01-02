use std::convert::Infallible;

use http::header::{CONTENT_LENGTH, CONTENT_TYPE};
use http::{HeaderValue, Method, Request, Response, StatusCode};
use hyper::body::{Bytes, Incoming};
use hyper::server::conn::http1;
use hyper_util::rt::TokioIo;
use hyper_util::service::TowerToHyperService;
use tokio::net::TcpListener;
use tower::{Service, service_fn};
use tower_layer::Layer as _;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::dialect::ZitadelPrincipal;
use zitadel_auth::guard::ZitadelGuardExt as _;
use zitadel_auth::identifier::{ZitadelAudience, ZitadelResourceUrl, ZitadelRole, ZitadelScope};
use zitadel_auth::port::ZitadelBody;
use zitadel_auth::session::ZitadelUserSession;

const HTML: &str = "text/html; charset=utf-8";
const JSON: &str = "application/json";
const TEXT: &str = "text/plain; charset=utf-8";
const ORIGIN: &str = "http://localhost:3000";

async fn serve<S, B>(address: &str, service: S) -> std::io::Result<()>
where
    S: Service<Request<Incoming>, Response = Response<B>, Error = Infallible>,
    S: Clone + Send + 'static,
    S::Future: Send,
    B: hyper::body::Body + Send + 'static,
    B::Data: Send,
    B::Error: Into<Box<dyn std::error::Error + Send + Sync>>,
{
    let listener = TcpListener::bind(address).await?;
    loop {
        let (stream, _) = listener.accept().await?;
        let service = TowerToHyperService::new(service.clone());
        tokio::spawn(async move {
            let connection = http1::Builder::new().serve_connection(TokioIo::new(stream), service);
            if let Err(error) = connection.await {
                eprintln!("{error}");
            }
        });
    }
}

fn answer(status: StatusCode, content_type: &'static str, body: String) -> Response<ZitadelBody> {
    let mut response = Response::new(ZitadelBody::from(Bytes::from(body)));
    *response.status_mut() = status;
    response
        .headers_mut()
        .insert(CONTENT_TYPE, HeaderValue::from_static(content_type));
    response
}

fn page(title: &str, body: &str) -> String {
    let title = html_escape(title);
    format!(
        "<!doctype html>\n<meta charset=\"utf-8\">\n<title>{title}</title>\n<h1>{title}</h1>\n{body}\n"
    )
}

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

fn caller(request: &Request<ZitadelBody>) -> Option<String> {
    let principal = request
        .extensions()
        .get::<ZitadelPrincipal>()
        .map(|principal| principal.id.as_str().to_owned());
    principal.or_else(|| {
        request
            .extensions()
            .get::<ZitadelUserSession>()
            .map(|session| session.user_id.as_str().to_owned())
    })
}

fn refused(response: Response<ZitadelBody>, path: &str) -> Response<ZitadelBody> {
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
    let (mut parts, _) = response.into_parts();
    let (content_type, body) = if path.starts_with("/api/") {
        (
            JSON,
            format!(
                "{{\"status\": {}, \"message\": \"{message}\"}}\n",
                status.as_u16()
            ),
        )
    } else {
        (
            HTML,
            page(
                status.canonical_reason().unwrap_or_default(),
                &format!("<p>{message}</p>\n<p><a href=\"/\">Back to the start</a></p>"),
            ),
        )
    };
    parts
        .headers
        .insert(CONTENT_TYPE, HeaderValue::from_static(content_type));
    parts
        .headers
        .insert(CONTENT_LENGTH, HeaderValue::from(body.len()));
    Response::from_parts(parts, ZitadelBody::from(Bytes::from(body)))
}

async fn index(request: Request<ZitadelBody>) -> Result<Response<ZitadelBody>, Infallible> {
    Ok(match caller(&request) {
        Some(id) => answer(
            StatusCode::OK,
            HTML,
            page(
                "Signed in",
                &format!(
                    "<p>Hello {}.</p>\n<form method=\"post\" action=\"/auth/logout\"><button type=\"submit\">Sign out</button></form>",
                    html_escape(&id)
                ),
            ),
        ),
        None => answer(StatusCode::UNAUTHORIZED, TEXT, String::new()),
    })
}

async fn list_todos(request: Request<ZitadelBody>) -> Result<Response<ZitadelBody>, Infallible> {
    Ok(match caller(&request) {
        Some(id) => answer(
            StatusCode::OK,
            JSON,
            format!(
                "{{\"caller\": {}, \"todos\": [\"Write the report\", \"Review the pull request\"]}}\n",
                json_string(&id)
            ),
        ),
        None => answer(StatusCode::UNAUTHORIZED, JSON, String::new()),
    })
}

async fn admin_only(request: Request<ZitadelBody>) -> Result<Response<ZitadelBody>, Infallible> {
    Ok(match caller(&request) {
        Some(id) => answer(
            StatusCode::OK,
            JSON,
            format!(
                "{{\"caller\": {}, \"role\": \"admin\"}}\n",
                json_string(&id)
            ),
        ),
        None => answer(StatusCode::UNAUTHORIZED, JSON, String::new()),
    })
}

async fn reports(request: Request<ZitadelBody>) -> Result<Response<ZitadelBody>, Infallible> {
    Ok(match caller(&request) {
        Some(id) => answer(
            StatusCode::OK,
            HTML,
            page(
                "Reports",
                &format!("<p>Reports for {}.</p>", html_escape(&id)),
            ),
        ),
        None => answer(StatusCode::UNAUTHORIZED, TEXT, String::new()),
    })
}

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
    let todos = auth
        .resource(api.clone())
        .audiences([audience.clone()])
        .scopes(["todos:read".parse::<ZitadelScope>()?]);
    let admin = auth
        .resource(api)
        .audiences([audience])
        .roles(["admin".parse::<ZitadelRole>()?]);
    let document = todos.document();
    let home = auth.guards().login()?.into_layer().layer(service_fn(index));
    let todos_route = todos.guard().into_layer().layer(service_fn(list_todos));
    let admin_route = admin.guard().into_layer().layer(service_fn(admin_only));
    let reports_route = auth
        .guards()
        .role("admin")?
        .into_layer()
        .layer(service_fn(reports));
    let routes = auth.routes()?;
    let app = auth
        .session_middleware()?
        .layer(service_fn(move |request: Request<Incoming>| {
            let (
                mut routes,
                mut home,
                mut todos_route,
                mut admin_route,
                mut reports_route,
                mut document,
            ) = (
                routes.clone(),
                home.clone(),
                todos_route.clone(),
                admin_route.clone(),
                reports_route.clone(),
                document.clone(),
            );
            async move {
                let path = request.uri().path().to_owned();
                if path.starts_with("/auth/") {
                    return routes.call(request).await;
                }
                let get = request.method() == Method::GET;
                let response = match path.as_str() {
                    "/" if get => home.call(request).await?,
                    "/api/todos" if get => refused(todos_route.call(request).await?, &path),
                    "/api/admin" if get => refused(admin_route.call(request).await?, &path),
                    "/reports" if get => refused(reports_route.call(request).await?, &path),
                    "/.well-known/oauth-protected-resource/api" => document.call(request).await?,
                    _ => answer(StatusCode::NOT_FOUND, TEXT, String::new()),
                };
                Ok(response)
            }
        }));
    serve(authority, app).await?;
    Ok(())
}
