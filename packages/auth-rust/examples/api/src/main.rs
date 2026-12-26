//! An HTTP API that accepts Zitadel access tokens.

use axum::Router;
use axum::routing::get;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::dialect::ZitadelPrincipal;
use zitadel_auth::guard::ZitadelGuardExt as _;
use zitadel_auth::identifier::{ZitadelAudience, ZitadelRole};

async fn orders(caller: ZitadelPrincipal) -> String {
    format!("Orders of {}\n", caller.id)
}

#[tokio::main]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(std::env::vars_os())?).build()?;
    let mut api = auth
        .resource("http://localhost:3001".parse()?)
        .roles(["admin".parse::<ZitadelRole>()?]);
    // The audience of the token when it is not the address of the API, for example the ID of a
    // Zitadel project.
    if let Ok(audience) = std::env::var("API_AUDIENCE") {
        api = api.audiences([audience.parse::<ZitadelAudience>()?]);
    }
    let app = Router::new()
        .route_service("/.well-known/oauth-protected-resource", api.document())
        .route("/orders", get(orders).route_layer(api.guard().into_layer()));
    let listener = tokio::net::TcpListener::bind("127.0.0.1:3001").await?;
    axum::serve(listener, app).await?;
    Ok(())
}
