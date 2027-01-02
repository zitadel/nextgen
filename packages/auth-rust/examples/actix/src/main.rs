//! An Actix Web application that shows each part of `zitadel-auth`: a PKCE login and logout, a
//! page for a signed-in user, a bearer API, a role rule, a scope rule and the application's own
//! error page.

use actix_web::body::{BoxBody, MessageBody};
use actix_web::dev::{ServiceRequest, ServiceResponse};
use actix_web::http::StatusCode;
use actix_web::middleware::{Next, from_fn};
use actix_web::{App, HttpResponse, HttpServer, web};
use zitadel_auth::ZitadelAudience;
use zitadel_auth::actix::{
    ZitadelActixPrincipal, ZitadelActixRequire, ZitadelActixRoutes, ZitadelActixUserSession,
};
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;

fn html(body: String) -> HttpResponse {
    HttpResponse::Ok().content_type("text/html").body(body)
}

/// The home page. It greets a signed-in user and links to the pages.
async fn home(session: Option<ZitadelActixUserSession>) -> HttpResponse {
    let greeting = session.map_or_else(
        || "Welcome. <a href=\"/account\">Log in</a>".to_owned(),
        |session| format!("Welcome back {}.", session.user_id),
    );
    html(format!(
        "<p>{greeting}</p><ul><li><a href=\"/account\">Account</a></li><li><a href=\"/admin\">Admin</a></li><li><a href=\"/reports\">Reports</a></li></ul>"
    ))
}

/// The signed-in page. The user ID comes from the login server, so it is not escaped here.
async fn account(session: ZitadelActixUserSession) -> HttpResponse {
    html(format!(
        r#"<p>Hello {}</p><form method="post" action="/auth/logout"><button>Log out</button></form>"#,
        session.user_id
    ))
}

/// Needs the role `admin` in the team of the caller.
async fn admin() -> HttpResponse {
    html("<p>Admins only</p>".to_owned())
}

/// Needs the scope `reports:read` in the token.
async fn reports() -> HttpResponse {
    html("<p>Reports</p>".to_owned())
}

/// The bearer API. It answers the caller of the token that the guard checked.
async fn orders(caller: ZitadelActixPrincipal) -> HttpResponse {
    HttpResponse::Ok().body(format!("Orders of {}\n", caller.id()))
}

/// The application's own error page. It sees every refusal of a guard and keeps its status and
/// its headers, such as the challenge of a bearer token and a renewed cookie, and replaces its
/// empty body.
async fn app_errors(
    request: ServiceRequest,
    next: Next<impl MessageBody + 'static>,
) -> Result<ServiceResponse<BoxBody>, actix_web::Error> {
    let response = next.call(request).await?;
    let status = response.status();
    if status != StatusCode::UNAUTHORIZED && status != StatusCode::FORBIDDEN {
        return Ok(response.map_into_boxed_body());
    }
    let (request, refusal) = response.into_parts();
    let mut page = HttpResponse::build(status)
        .content_type("text/html")
        .body(format!(
            "<h1>{}</h1><p>Log in with an account that may see this page.</p>",
            status.canonical_reason().unwrap_or("Error")
        ));
    for (name, value) in refusal.headers() {
        page.headers_mut().append(name.clone(), value.clone());
    }
    Ok(ServiceResponse::new(request, page).map_into_boxed_body())
}

#[actix_web::main]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let port = std::env::var("PORT").unwrap_or_else(|_| "3000".to_owned());
    let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(std::env::vars_os())?).build()?;
    let login = auth.guards().login()?;
    auth.guards().role("admin")?;
    auth.guards().scope("reports:read")?;
    let mut api = auth.resource(format!("http://localhost:{port}/api").parse()?);
    // The audience of the token when it is not the address of the API, for example the ID of a
    // Zitadel project.
    if let Ok(audience) = std::env::var("API_AUDIENCE") {
        api = api.audiences([audience.parse::<ZitadelAudience>()?]);
    }
    let bearer = api.guard();
    HttpServer::new(move || {
        App::new()
            .wrap(from_fn(app_errors))
            .configure(ZitadelActixRoutes::new(auth.clone()).configure())
            .route("/", web::get().to(home))
            .service(
                web::resource("/account")
                    .wrap(ZitadelActixRequire::new(login.clone()))
                    .route(web::get().to(account)),
            )
            .service(
                web::resource("/admin")
                    .wrap(ZitadelActixRequire::new(
                        auth.guards().role("admin").expect("the role guard"),
                    ))
                    .route(web::get().to(admin)),
            )
            .service(
                web::resource("/reports")
                    .wrap(ZitadelActixRequire::new(
                        auth.guards()
                            .scope("reports:read")
                            .expect("the scope guard"),
                    ))
                    .route(web::get().to(reports)),
            )
            .service(
                web::resource("/api/orders")
                    .wrap(ZitadelActixRequire::new(bearer.clone()))
                    .route(web::get().to(orders)),
            )
    })
    .bind(format!("127.0.0.1:{port}"))?
    .run()
    .await?;
    Ok(())
}
