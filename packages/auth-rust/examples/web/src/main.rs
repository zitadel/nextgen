//! A web application that logs users in with Zitadel and shows a protected page.

use axum::Router;
use axum::routing::get;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::guard::ZitadelGuardExt as _;
use zitadel_auth::session::ZitadelUserSession;

async fn hello(session: ZitadelUserSession) -> String {
    format!("Hello {}\n", session.user_id)
}

// For the local try only: it shows the access token, so that you can call the API and the MCP
// server with curl. Do not copy it into a real application.
async fn token(session: ZitadelUserSession) -> String {
    session.access_token().map_or_else(
        |error| format!("no access token: {}\n", error.code()),
        |token| format!("{}\n", token.reveal()),
    )
}

#[tokio::main]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(std::env::vars_os())?).build()?;
    let guard = auth.guards().login()?.into_layer();
    let app = Router::new()
        .route("/", get(hello).route_layer(guard.clone()))
        .route("/token", get(token).route_layer(guard))
        .route_service("/auth/{*path}", auth.routes()?)
        .layer(auth.session_middleware()?);
    let listener = tokio::net::TcpListener::bind("127.0.0.1:3000").await?;
    axum::serve(listener, app).await?;
    Ok(())
}
