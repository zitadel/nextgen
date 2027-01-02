//! Serves an MCP endpoint, or its metadata document, as a Warp route. The body streams in both
//! directions, and the endpoint enforces its own body limit while it reads the request.

use bytes::Bytes;
use warp::filters::BoxedFilter;
use warp::reply::Response;

use super::forward::forward;
use crate::port::{BoxError, ZitadelBody};

/// Forwards every request under the filter to `service`, and writes its answer back as it comes.
/// Mount it on the path of the endpoint, for example `warp::path!("mcp").and(mcp(service))`, and
/// the metadata document on its own path, with `endpoint.metadata()`. Neither the request body nor
/// the answer is held in memory.
pub fn mcp<S, R>(service: S) -> BoxedFilter<(Response,)>
where
    S: tower_service::Service<
            http::Request<ZitadelBody>,
            Response = http::Response<R>,
            Error = std::convert::Infallible,
        > + Clone
        + Send
        + Sync
        + 'static,
    S::Future: Send,
    R: http_body::Body<Data = Bytes> + Send + 'static,
    R::Error: Into<BoxError>,
{
    forward(service)
}

#[cfg(test)]
#[path = "mcp_test.rs"]
mod tests;
