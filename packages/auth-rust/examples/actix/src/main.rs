//! An Actix Web application with a PKCE login, a protected page and logout.

use actix_web::{App, HttpResponse, HttpServer, web};
use zitadel_auth::actix::{ZitadelActixRequire, ZitadelActixRoutes, ZitadelActixUserSession};
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;

fn html(body: String) -> HttpResponse {
    HttpResponse::Ok().content_type("text/html").body(body)
}

async fn home() -> HttpResponse {
    html(r#"<a href="/account">Your account</a>"#.to_owned())
}

// The user ID comes from the login server, so it is not escaped here. Escape any other text.
async fn account(session: ZitadelActixUserSession) -> HttpResponse {
    html(format!(
        r#"<p>Hello {}</p><form method="post" action="/auth/logout"><button>Log out</button></form>"#,
        session.user_id
    ))
}

#[actix_web::main]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(std::env::vars_os())?).build()?;
    let guard = auth.guards().login()?;
    HttpServer::new(move || {
        App::new()
            .configure(ZitadelActixRoutes::new(auth.clone()).configure())
            .service(
                web::resource("/account")
                    .wrap(ZitadelActixRequire::new(guard.clone()))
                    .route(web::get().to(account)),
            )
            .route("/", web::get().to(home))
    })
    .bind("127.0.0.1:3000")?
    .run()
    .await?;
    Ok(())
}
