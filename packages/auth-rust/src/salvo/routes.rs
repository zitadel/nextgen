//! The login routes and the MCP endpoint, as Salvo handlers. Both see the whole path of the request,
//! so that the routes that the login answers and the paths that the endpoint checks match.

#[cfg(feature = "mcp-rmcp-3")]
use std::convert::Infallible;

use bytes::Bytes;
use http_body::Body as HttpBody;
use http_body_util::BodyDataStream;
#[cfg(feature = "mcp-rmcp-3")]
use http_body_util::{BodyExt, LengthLimitError, Limited};
use salvo::http::StatusCode;
use salvo::{Depot, FlowCtrl, Handler, Request, Response, async_trait};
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

/// The login routes of the application, such as `/auth/login` and the callback. Mount them on a
/// router with the prefix of the routes, which the handler matches with the whole path.
#[derive(Clone)]
pub struct ZitadelSalvoRoutes {
    routes: ZitadelRouteHandler,
}

impl ZitadelSalvoRoutes {
    /// The login routes that `ZitadelAuth::routes` builds.
    pub fn new(routes: ZitadelRouteHandler) -> Self {
        Self { routes }
    }
}

#[async_trait]
impl Handler for ZitadelSalvoRoutes {
    async fn handle(
        &self,
        req: &mut Request,
        _depot: &mut Depot,
        res: &mut Response,
        ctrl: &mut FlowCtrl,
    ) {
        let Some(parts) = http_parts(req) else {
            res.status_code(StatusCode::BAD_REQUEST);
            ctrl.skip_rest();
            return;
        };
        let body = adapter::streamed_body(BodyDataStream::new(req.take_body()));
        let mut routes = self.routes.clone();
        let answer = match routes.call(http::Request::from_parts(parts, body)).await {
            Ok(answer) => answer,
            Err(never) => match never {},
        };
        stream(res, answer);
        ctrl.skip_rest();
    }
}

/// The MCP endpoint, or its metadata document, as a Salvo handler. The endpoint builds the gated
/// service of its own server, so no service is mounted that the endpoint does not check. The body
/// is read up to the body limit of the endpoint, and the answer streams to the client.
#[cfg(feature = "mcp-rmcp-3")]
#[derive(Clone)]
pub struct ZitadelSalvoMcp<S> {
    service: S,
    limit: usize,
}

#[cfg(feature = "mcp-rmcp-3")]
impl<S, M> ZitadelSalvoMcp<ZitadelMcpEndpointService<StreamableHttpService<Arc<S>, M>>>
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
impl ZitadelSalvoMcp<ZitadelMcpDocument> {
    /// The metadata document of `endpoint`, which the client reads under the well-known path.
    pub fn metadata(endpoint: &ZitadelMcpEndpoint) -> Self {
        Self {
            service: endpoint.metadata(),
            limit: endpoint.body_limit(),
        }
    }
}

#[cfg(feature = "mcp-rmcp-3")]
#[async_trait]
impl<S, R> Handler for ZitadelSalvoMcp<S>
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
    async fn handle(
        &self,
        req: &mut Request,
        _depot: &mut Depot,
        res: &mut Response,
        ctrl: &mut FlowCtrl,
    ) {
        let Some(parts) = http_parts(req) else {
            res.status_code(StatusCode::BAD_REQUEST);
            ctrl.skip_rest();
            return;
        };
        let body = match Limited::new(req.take_body(), self.limit).collect().await {
            Ok(collected) => collected.to_bytes(),
            Err(error) if error.downcast_ref::<LengthLimitError>().is_some() => {
                res.status_code(StatusCode::PAYLOAD_TOO_LARGE);
                ctrl.skip_rest();
                return;
            }
            Err(_) => {
                res.status_code(StatusCode::BAD_REQUEST);
                ctrl.skip_rest();
                return;
            }
        };
        let mut service = self.service.clone();
        let answer = match service
            .call(http::Request::from_parts(parts, ZitadelBody::from(body)))
            .await
        {
            Ok(answer) => answer,
            Err(never) => match never {},
        };
        stream(res, answer);
        ctrl.skip_rest();
    }
}

fn http_parts(req: &Request) -> Option<http::request::Parts> {
    adapter::parts(
        req.method().clone(),
        req.uri(),
        req.headers().clone(),
        req.remote_addr().clone().into_std(),
    )
}

/// Writes an answer of a `tower` service, with its status and headers, and streams its body.
fn stream<R>(res: &mut Response, answer: http::Response<R>)
where
    R: HttpBody<Data = Bytes> + Send + 'static,
    R::Error: Into<BoxError>,
{
    let (parts, body) = answer.into_parts();
    res.status_code(parts.status);
    *res.headers_mut() = parts.headers;
    res.stream(adapter::answer_stream(body));
}

#[cfg(test)]
#[path = "routes_test.rs"]
mod tests;
