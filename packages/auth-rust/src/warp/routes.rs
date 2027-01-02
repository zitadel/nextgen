//! The login, callback and logout routes of the library, as a Warp filter under the base path of
//! the routes. A request outside that path is not matched, so the other routes of the application
//! answer it.

use warp::filters::BoxedFilter;
use warp::filters::path::FullPath;
use warp::reply::Response;
use warp::{Filter, Rejection};

use super::forward::forward;
use crate::middleware::ZitadelRouteHandler;

/// The login routes, served under the base path of `handler`, such as `/auth/`. Mount them on
/// every path: the requests outside the base path are rejected as not found.
pub fn routes(handler: ZitadelRouteHandler) -> BoxedFilter<(Response,)> {
    let base = handler.base().trim_end_matches('/').to_owned();
    warp::path::full()
        .and_then(move |path: FullPath| {
            let base = base.clone();
            async move {
                if under(path.as_str(), &base) {
                    return Ok(());
                }
                Err::<(), Rejection>(warp::reject::not_found())
            }
        })
        .untuple_one()
        .and(forward(handler))
        .boxed()
}

fn under(path: &str, base: &str) -> bool {
    path == base
        || path
            .strip_prefix(base)
            .is_some_and(|rest| rest.starts_with('/'))
}

#[cfg(test)]
#[path = "routes_test.rs"]
mod tests;
