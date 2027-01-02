//! Forwards a Rocket request to a `tower` service and streams its answer back. The MCP endpoint and
//! the login routes both use it.

use std::convert::Infallible;
use std::io;
use std::pin::Pin;
use std::str::FromStr;
use std::task::{Context, Poll};

use bytes::{Buf, Bytes};
use http_body::Body;
use rocket::Request;
use rocket::data::{Data, ToByteUnit};
use rocket::http::{Header, Status};
use rocket::response::Response;
use rocket::route::{Handler, Outcome};
use rocket::tokio::io::{AsyncRead, ReadBuf};
use tower_service::Service;

use crate::port::{BoxError, ZitadelBody};

#[derive(Clone)]
pub(super) struct Bridge<S> {
    pub(super) limit: usize,
    pub(super) service: S,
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
