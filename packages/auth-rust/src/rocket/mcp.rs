//! Serves an MCP endpoint, or its metadata document, as Rocket routes. The request body is read
//! up to the limit of the endpoint, and the answer streams to the client as it is produced.

use std::convert::Infallible;
use std::io;
use std::pin::Pin;
use std::str::FromStr;
use std::task::{Context, Poll};

use bytes::{Buf, Bytes};
use http_body::Body;
use rocket::Request;
use rocket::data::{Data, ToByteUnit};
use rocket::http::{Header, Method, Status};
use rocket::response::Response;
use rocket::route::{Handler, Outcome, Route};
use rocket::tokio::io::{AsyncRead, ReadBuf};
use tower_service::Service;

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

#[derive(Clone)]
struct Bridge<S> {
    limit: usize,
    service: S,
}

#[rocket::async_trait]
impl<S, R> Handler for Bridge<S>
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
    async fn handle<'r>(&self, request: &'r Request<'_>, data: Data<'r>) -> Outcome<'r> {
        let Ok(uri) = http::Uri::from_str(&request.uri().to_string()) else {
            return Outcome::Error(Status::BadRequest);
        };
        let body = match data.open(self.limit.bytes()).into_bytes().await {
            Ok(capped) if capped.is_complete() => capped.into_inner(),
            _ => return Outcome::Error(Status::PayloadTooLarge),
        };
        let Ok(method) = http::Method::from_bytes(request.method().as_str().as_bytes()) else {
            return Outcome::Error(Status::BadRequest);
        };
        let mut built = http::Request::new(ZitadelBody::from(Bytes::from(body)));
        *built.method_mut() = method;
        *built.uri_mut() = uri;
        for header in request.headers().iter() {
            if let (Ok(name), Ok(value)) = (
                http::HeaderName::from_bytes(header.name().as_str().as_bytes()),
                http::HeaderValue::from_str(header.value()),
            ) {
                built.headers_mut().append(name, value);
            }
        }
        let answer = match self.service.clone().call(built).await {
            Ok(answer) => answer,
            Err(never) => match never {},
        };
        let (parts, body) = answer.into_parts();
        let mut response = Response::new();
        response.set_status(
            Status::from_code(parts.status.as_u16()).unwrap_or(Status::InternalServerError),
        );
        for (name, value) in &parts.headers {
            let framing =
                name == http::header::CONTENT_LENGTH || name == http::header::TRANSFER_ENCODING;
            if let Ok(value) = value.to_str()
                && !framing
            {
                response.adjoin_header(Header::new(name.as_str().to_owned(), value.to_owned()));
            }
        }
        response.set_streamed_body(Answer {
            body: Box::pin(body),
            pending: Bytes::new(),
        });
        Outcome::Success(response)
    }
}

/// The body of an answer as a reader, which Rocket streams. A read returns as soon as a frame of
/// the body arrives, so an event stream reaches the client before the stream ends.
struct Answer<R> {
    body: Pin<Box<R>>,
    pending: Bytes,
}

impl<R> AsyncRead for Answer<R>
where
    R: Body<Data = Bytes> + Send,
    R::Error: Into<BoxError>,
{
    fn poll_read(
        self: Pin<&mut Self>,
        cx: &mut Context<'_>,
        buf: &mut ReadBuf<'_>,
    ) -> Poll<io::Result<()>> {
        let this = self.get_mut();
        loop {
            if !this.pending.is_empty() {
                let len = this.pending.len().min(buf.remaining());
                buf.put_slice(&this.pending[..len]);
                this.pending.advance(len);
                return Poll::Ready(Ok(()));
            }
            match this.body.as_mut().poll_frame(cx) {
                Poll::Ready(Some(Ok(frame))) => {
                    if let Ok(data) = frame.into_data() {
                        this.pending = data;
                    }
                }
                Poll::Ready(Some(Err(error))) => {
                    let error: BoxError = error.into();
                    return Poll::Ready(Err(io::Error::other(error.to_string())));
                }
                Poll::Ready(None) => return Poll::Ready(Ok(())),
                Poll::Pending => return Poll::Pending,
            }
        }
    }
}

#[cfg(test)]
#[path = "mcp_test.rs"]
mod tests;
