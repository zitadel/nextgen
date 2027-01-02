//! The login, callback and logout routes of the library, as Rocket routes under the base path of
//! the routes. Rocket matches them by the path, so the other routes of the application answer the
//! requests outside that path.

use rocket::http::Method;
use rocket::route::Route;

use super::bridge::Bridge;
use crate::middleware::ZitadelRouteHandler;

/// The login routes, served under the base path of `handler`, such as `/auth/`. Mount them on the
/// root path, because the base path is part of the routes.
pub fn routes(handler: &ZitadelRouteHandler) -> Vec<Route> {
    let path = format!("{}/<rest..>", handler.base().trim_end_matches('/'));
    [Method::Get, Method::Post]
        .into_iter()
        .map(|method| {
            Route::new(
                method,
                &path,
                Bridge {
                    limit: ZitadelRouteHandler::MESSAGE_LIMIT,
                    service: handler.clone(),
                },
            )
        })
        .collect()
}

#[cfg(test)]
#[path = "routes_test.rs"]
mod tests;
