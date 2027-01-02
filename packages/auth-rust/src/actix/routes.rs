use actix_web::{HttpRequest, web};
use bytes::Bytes;
use http_body_util::Full;

use super::error::ZitadelActixError;
use super::request::parts;
use super::response::response;
use crate::auth::ZitadelAuth;

/// The largest body of a call to the login routes.
const ROUTE_LIMIT: usize = 1024 * 1024;

async fn routes(
    auth: web::Data<ZitadelAuth>,
    request: HttpRequest,
    body: web::Payload,
) -> actix_web::Result<actix_web::HttpResponse> {
    let body: Bytes = body
        .to_bytes_limited(ROUTE_LIMIT)
        .await
        .map_err(actix_web::error::ErrorPayloadTooLarge)??;
    let Some(parts) = parts(&request) else {
        return Ok(actix_web::HttpResponse::BadRequest().finish());
    };
    let request = http::Request::from_parts(parts, Full::new(body));
    let mut handler = auth.routes().map_err(ZitadelActixError::from)?;
    let answer = match tower_service::Service::call(&mut handler, request).await {
        Ok(answer) => answer,
        Err(never) => match never {},
    };
    Ok(response(answer).await)
}

/// Mounts login, callback, logout and the logout messages below `/auth`, and the path of a hosted
/// session.
pub struct ZitadelActixRoutes {
    auth: ZitadelAuth,
}

impl ZitadelActixRoutes {
    /// Uses the routes of this application.
    pub fn new(auth: ZitadelAuth) -> Self {
        Self { auth }
    }

    /// The configuration that mounts the routes on an app.
    pub fn configure(self) -> impl FnOnce(&mut web::ServiceConfig) {
        move |config| {
            config
                .app_data(web::Data::new(self.auth))
                .service(web::resource("/auth/{tail:.*}").to(routes))
                // The paths of a hosted session. They answer 404 without one.
                .service(web::resource("/__nextgen/{tail:.*}").to(routes))
                .service(
                    web::resource(
                        "/.well-known/oauth-authorization-server/__nextgen/oauth/{tail:.*}",
                    )
                    .to(routes),
                );
        }
    }
}
