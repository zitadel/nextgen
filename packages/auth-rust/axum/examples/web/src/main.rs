//! An axum application with a PKCE login, a protected page and logout.

use axum::Router;
use axum::response::Html;
use axum::routing::get;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::guard::ZitadelGuardExt as _;
use zitadel_auth_axum::ZitadelCurrentSession;

async fn home() -> Html<&'static str> {
    Html(r#"<a href="/account">Your account</a>"#)
}

// The user ID comes from the login server, so it is not escaped here. Escape any other text.
async fn account(session: ZitadelCurrentSession) -> Html<String> {
    Html(format!(
        r#"<p>Hello {}</p><form method="post" action="/auth/logout"><button>Log out</button></form>"#,
        session.user_id
    ))
}

#[tokio::main]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(std::env::vars_os())?).build()?;
    let app = Router::new()
        .route("/account", get(account))
        .route_layer(auth.guards().login()?.into_layer())
        .route("/", get(home))
        .route_service("/auth/{*path}", auth.routes()?);
    let listener = tokio::net::TcpListener::bind("127.0.0.1:3000").await?;
    axum::serve(listener, app).await?;
    Ok(())
}
