use actix_web::body::{BoxBody, MessageBody};
use actix_web::dev::{ServiceRequest, ServiceResponse};
use actix_web::http::StatusCode;
use actix_web::http::header::{CONTENT_LENGTH, CONTENT_TYPE};
use actix_web::middleware::{Next, from_fn};
use actix_web::{App, HttpResponse, HttpServer, web};
use zitadel_auth::actix::{
    ZitadelActixPrincipal, ZitadelActixRequire, ZitadelActixRoutes, ZitadelActixUserSession,
};
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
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

fn html(body: String) -> HttpResponse {
    HttpResponse::Ok()
        .content_type("text/html; charset=utf-8")
        .body(body)
}

fn json(body: String) -> HttpResponse {
    HttpResponse::Ok()
        .content_type("application/json")
        .body(body)
}

fn api_metadata(document: &ZitadelResourceDocument) -> String {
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
    let methods: Vec<String> = document
        .bearer_methods_supported
        .iter()
        .map(|method| json_string(method))
        .collect();
    format!(
        "{{\"resource\": {}, \"authorization_servers\": [{}], \"scopes_supported\": [{}], \"bearer_methods_supported\": [{}]}}\n",
        json_string(document.resource.as_str()),
        servers.join(", "),
        scopes.join(", "),
        methods.join(", ")
    )
}

async fn home(session: ZitadelActixUserSession) -> HttpResponse {
    html(page(
        "Signed in",
        &format!(
            "<p>Hello {}.</p>\n<form method=\"post\" action=\"/auth/logout\"><button type=\"submit\">Sign out</button></form>",
            html_escape(&session.user_id.to_string())
        ),
    ))
}

async fn todos(caller: ZitadelActixPrincipal) -> HttpResponse {
    json(format!(
        "{{\"caller\": {}, \"todos\": [\"Write the report\", \"Review the pull request\"]}}\n",
        json_string(&caller.id().to_string())
    ))
}

async fn admin_api(caller: ZitadelActixPrincipal) -> HttpResponse {
    json(format!(
        "{{\"caller\": {}, \"role\": \"admin\"}}\n",
        json_string(&caller.id().to_string())
    ))
}

async fn reports(session: ZitadelActixUserSession) -> HttpResponse {
    html(page(
        "Reports",
        &format!(
            "<p>Reports for {}.</p>",
            html_escape(&session.user_id.to_string())
        ),
    ))
}

async fn api_document(metadata: web::Data<String>) -> HttpResponse {
    json(metadata.get_ref().clone())
}

async fn app_errors(
    request: ServiceRequest,
    next: Next<impl MessageBody + 'static>,
) -> Result<ServiceResponse<BoxBody>, actix_web::Error> {
    let path = request.path().to_owned();
    let response = next.call(request).await?;
    let status = response.status();
    let api = path.starts_with("/api/");
    if !matches!(path.as_str(), "/api/todos" | "/api/admin" | "/reports")
        || !(status == StatusCode::UNAUTHORIZED
            || status == StatusCode::FORBIDDEN
            || status.is_server_error())
    {
        return Ok(response.map_into_boxed_body());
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
    let (request, refusal) = response.into_parts();
    let mut answer = HttpResponse::build(status)
        .content_type(content_type)
        .body(body);
    for (name, value) in refusal.headers() {
        if *name != CONTENT_TYPE && *name != CONTENT_LENGTH {
            answer.headers_mut().append(name.clone(), value.clone());
        }
    }
    Ok(ServiceResponse::new(request, answer).map_into_boxed_body())
}

#[actix_web::main]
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
    let metadata = api_metadata(&todos_api.document());
    let login = auth.guards().login()?;
    let todos_guard = todos_api.guard();
    let admin_api_guard = admin_api_resource.guard();
    HttpServer::new(move || {
        App::new()
            .wrap(from_fn(app_errors))
            .configure(ZitadelActixRoutes::new(auth.clone()).configure())
            .app_data(web::Data::new(metadata.clone()))
            .service(
                web::resource("/")
                    .wrap(ZitadelActixRequire::new(login.clone()))
                    .route(web::get().to(home)),
            )
            .service(
                web::resource("/api/todos")
                    .wrap(ZitadelActixRequire::new(todos_guard.clone()))
                    .route(web::get().to(todos)),
            )
            .service(
                web::resource("/api/admin")
                    .wrap(ZitadelActixRequire::new(admin_api_guard.clone()))
                    .route(web::get().to(admin_api)),
            )
            .service(
                web::resource("/reports")
                    .wrap(ZitadelActixRequire::new(
                        auth.guards().role("admin").expect("the role guard"),
                    ))
                    .route(web::get().to(reports)),
            )
            .route(
                "/.well-known/oauth-protected-resource/api",
                web::get().to(api_document),
            )
    })
    .bind(authority)?
    .run()
    .await?;
    Ok(())
}
