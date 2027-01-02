//! Serves an MCP endpoint, or its metadata document, as Rocket routes. The request body is read
//! up to the limit of the endpoint, and the answer streams to the client as it is produced.

use std::convert::Infallible;

use bytes::Bytes;
use http_body::Body;
use rocket::http::Method;
use rocket::route::Route;
use tower_service::Service;

use super::bridge::Bridge;
use crate::policy::ZitadelMcpEndpoint;
use crate::port::{BoxError, ZitadelBody};

/// The routes of an MCP endpoint at `path`, for the methods that the protocol uses: `GET` for the
/// stream, `POST` for the requests, `DELETE` to end a session, and `OPTIONS` for the preflight.
pub fn mcp<S, R>(path: &str, endpoint: &ZitadelMcpEndpoint, service: &S) -> Vec<Route>
where
    S: Service<http::Request<ZitadelBody>, Response = http::Response<R>, Error = Infallible>
        + Clone
        + Send
        + Sync
        + 'static,
    S::Future: Send,
    R: Body<Data = Bytes> + Send + 'static,
    R::Error: Into<BoxError>,
{
    [Method::Get, Method::Post, Method::Delete, Method::Options]
        .into_iter()
        .map(|method| {
            Route::new(
                method,
                path,
                Bridge {
                    limit: endpoint.body_limit(),
                    service: service.clone(),
                },
            )
        })
        .collect()
}

/// The route of the metadata document of an endpoint, which answers `GET` only.
pub fn metadata<S, R>(path: &str, endpoint: &ZitadelMcpEndpoint, document: &S) -> Route
where
    S: Service<http::Request<ZitadelBody>, Response = http::Response<R>, Error = Infallible>
        + Clone
        + Send
        + Sync
        + 'static,
    S::Future: Send,
    R: Body<Data = Bytes> + Send + 'static,
    R::Error: Into<BoxError>,
{
    Route::new(
        Method::Get,
        path,
        Bridge {
            limit: endpoint.body_limit(),
            service: document.clone(),
        },
    )
}

#[cfg(test)]
#[path = "mcp_test.rs"]
mod tests;
