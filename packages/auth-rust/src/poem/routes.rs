//! The login routes and the MCP endpoint, as Poem endpoints. Both see the whole path of the request,
//! so that the routes that the login answers and the paths that the endpoint checks match.

#[cfg(feature = "mcp-rmcp-3")]
use std::convert::Infallible;

use bytes::Bytes;
use futures_util::TryStreamExt;
use http_body::Body as HttpBody;
use poem::http::StatusCode;
use poem::{Body, Endpoint, Request, Response, Result};
use tower_service::Service;

use crate::adapter;
use crate::middleware::ZitadelRouteHandler;
#[cfg(feature = "mcp-rmcp-3")]
use crate::policy::{
    ZitadelMcpDocument, ZitadelMcpEndpoint, ZitadelMcpEndpointService, ZitadelMcpServer,
};
use crate::port::BoxError;
#[cfg(feature = "mcp-rmcp-3")]
use crate::port::ZitadelBody;
#[cfg(feature = "mcp-rmcp-3")]
use rmcp::transport::streamable_http_server::session::SessionManager;
#[cfg(feature = "mcp-rmcp-3")]
use rmcp::transport::streamable_http_server::{StreamableHttpServerConfig, StreamableHttpService};
#[cfg(feature = "mcp-rmcp-3")]
use std::sync::Arc;

/// The login routes of the application, such as `/auth/login` and the callback. Mount them with
/// `nest` on the prefix of the routes, which the handler matches with the whole path.
#[derive(Clone)]
pub struct ZitadelPoemRoutes {
    routes: ZitadelRouteHandler,
}

impl ZitadelPoemRoutes {
    /// The login routes that `ZitadelAuth::routes` builds.
    pub fn new(routes: ZitadelRouteHandler) -> Self {
        Self { routes }
    }
}

impl Endpoint for ZitadelPoemRoutes {
    type Output = Response;

    async fn call(&self, mut request: Request) -> Result<Response> {
        let Some(parts) = http_parts(&request) else {
            return Ok(status(StatusCode::BAD_REQUEST));
        };
        let body = adapter::streamed_body(request.take_body().into_bytes_stream());
        let mut routes = self.routes.clone();
        let answer = match routes.call(http::Request::from_parts(parts, body)).await {
            Ok(answer) => answer,
            Err(never) => match never {},
        };
        Ok(streamed(answer))
    }
}

/// The MCP endpoint, or its metadata document, as a Poem endpoint. The endpoint builds the gated
/// service of its own server, so no service is mounted that the endpoint does not check. The body
/// is read up to the body limit of the endpoint, and the answer streams to the client.
#[cfg(feature = "mcp-rmcp-3")]
#[derive(Clone)]
pub struct ZitadelPoemMcp<S> {
    service: S,
    limit: usize,
}

#[cfg(feature = "mcp-rmcp-3")]
impl<S, M> ZitadelPoemMcp<ZitadelMcpEndpointService<StreamableHttpService<Arc<S>, M>>>
where
    S: rmcp::ServerHandler,
    M: SessionManager,
{
    /// The MCP endpoint of `endpoint`, with the server that `factory` builds for a request without a
    /// session, and the sessions and the configuration of `rmcp`.
    pub fn new<F>(
        endpoint: &ZitadelMcpEndpoint,
        factory: F,
        sessions: Arc<M>,
        config: StreamableHttpServerConfig,
    ) -> Self
    where
        F: Fn(&http::request::Parts) -> std::result::Result<ZitadelMcpServer<S>, std::io::Error>
            + Send
            + Sync
            + 'static,
    {
        Self {
            service: endpoint.serve(factory, sessions, config),
            limit: endpoint.body_limit(),
        }
    }
}

#[cfg(feature = "mcp-rmcp-3")]
impl ZitadelPoemMcp<ZitadelMcpDocument> {
    /// The metadata document of `endpoint`, which the client reads under the well-known path.
    pub fn metadata(endpoint: &ZitadelMcpEndpoint) -> Self {
        Self {
            service: endpoint.metadata(),
            limit: endpoint.body_limit(),
        }
    }
}

#[cfg(feature = "mcp-rmcp-3")]
impl<S, R> Endpoint for ZitadelPoemMcp<S>
where
    S: Service<http::Request<ZitadelBody>, Response = http::Response<R>, Error = Infallible>
        + Clone
        + Send
        + Sync
        + 'static,
    S::Future: Send,
    R: HttpBody<Data = Bytes> + Send + 'static,
    R::Error: Into<BoxError>,
{
    type Output = Response;

    async fn call(&self, mut request: Request) -> Result<Response> {
        let Some(parts) = http_parts(&request) else {
            return Ok(status(StatusCode::BAD_REQUEST));
        };
        let body = match request.take_body().into_bytes_limit(self.limit).await {
            Ok(body) => body,
            Err(poem::error::ReadBodyError::PayloadTooLarge) => {
                return Ok(status(StatusCode::PAYLOAD_TOO_LARGE));
            }
            Err(_) => return Ok(status(StatusCode::BAD_REQUEST)),
        };
        let mut service = self.service.clone();
        let answer = match service
            .call(http::Request::from_parts(parts, ZitadelBody::from(body)))
            .await
        {
            Ok(answer) => answer,
            Err(never) => match never {},
        };
        Ok(streamed(answer))
    }
}

fn http_parts(request: &Request) -> Option<http::request::Parts> {
    adapter::parts(
        request.method().clone(),
        request.original_uri(),
        request.headers().clone(),
        request.remote_addr().as_socket_addr().copied(),
    )
}

fn status(code: StatusCode) -> Response {
    Response::builder().status(code).finish()
}

/// Turns an answer of a `tower` service into a Poem response that streams its body.
fn streamed<R>(answer: http::Response<R>) -> Response
where
    R: HttpBody<Data = Bytes> + Send + 'static,
    R::Error: Into<BoxError>,
{
    let (parts, body) = answer.into_parts();
    let mut response = Response::builder()
        .status(parts.status)
        .body(Body::from_bytes_stream(
            adapter::answer_stream(body).map_err(std::io::Error::other),
        ));
    *response.headers_mut() = parts.headers;
    response
}

#[cfg(test)]
#[path = "routes_test.rs"]
mod tests;
