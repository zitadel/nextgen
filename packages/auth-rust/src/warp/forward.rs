//! Forwards the requests of a Warp route to a `tower` service and writes its answers back as they
//! come. The routes of the MCP endpoint and of the login use it, so neither holds a body in memory.

use std::convert::Infallible;
use std::sync::{Mutex, PoisonError};

use bytes::{Buf, Bytes};
use futures_util::{Stream, TryStreamExt};
use http_body::{Body, Frame};
use http_body_util::{BodyDataStream, StreamBody};
use tower_service::Service;
use warp::filters::BoxedFilter;
use warp::filters::path::FullPath;
use warp::reply::Response;
use warp::{Filter, Reply};

use crate::port::{BoxError, ZitadelBody};

/// Forwards every request under the filter to `service`, and writes its answer back as it comes.
pub(super) fn forward<S, R>(service: S) -> BoxedFilter<(Response,)>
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
    warp::method()
        .and(warp::path::full())
        .and(warp::query::raw().or(warp::any().map(String::new)).unify())
        .and(warp::header::headers_cloned())
        .and(warp::body::stream().map(to_body))
        .and_then(
            move |method: http::Method,
                  path: FullPath,
                  query: String,
                  headers: http::HeaderMap,
                  body: ZitadelBody| {
                let mut service = service.clone();
                async move {
                    let query = if query.is_empty() {
                        String::new()
                    } else {
                        format!("?{query}")
                    };
                    let Ok(uri) = http::Uri::builder()
                        .path_and_query(format!("{}{query}", path.as_str()))
                        .build()
                    else {
                        return Ok::<Response, warp::Rejection>(status(
                            http::StatusCode::BAD_REQUEST,
                        ));
                    };
                    let mut request = http::Request::new(body);
                    *request.method_mut() = method;
                    *request.uri_mut() = uri;
                    *request.headers_mut() = headers;
                    let answer = match service.call(request).await {
                        Ok(answer) => answer,
                        Err(never) => match never {},
                    };
                    let (parts, body) = answer.into_parts();
                    let mut reply = warp::reply::stream(stream(body)).into_response();
                    *reply.status_mut() = parts.status;
                    // A header with several values is listed once with its name, and then once
                    // more for each later value with no name, so the last name is kept.
                    let mut last = None;
                    for (name, value) in parts.headers {
                        if name.is_some() {
                            last = name;
                        }
                        if let Some(name) = &last {
                            reply.headers_mut().append(name.clone(), value);
                        }
                    }
                    Ok(reply)
                }
            },
        )
        .boxed()
}

fn to_body<S, B>(chunks: S) -> ZitadelBody
where
    S: Stream<Item = Result<B, warp::Error>> + Send + 'static,
    B: Buf,
{
    let frames = chunks
        .map_ok(|mut chunk| {
            let len = chunk.remaining();
            Frame::data(chunk.copy_to_bytes(len))
        })
        .map_err(|error| -> BoxError { Box::new(error) });
    ZitadelBody::new(StreamBody::new(frames))
}

/// The data of a body as a stream that Warp can send from any thread. The lock is only held while
/// the stream is polled.
fn stream<R>(body: R) -> impl Stream<Item = Result<Bytes, BoxError>> + Send + Sync + 'static
where
    R: Body<Data = Bytes> + Send + 'static,
    R::Error: Into<BoxError>,
{
    let data = Mutex::new(Box::pin(BodyDataStream::new(body)));
    futures_util::stream::poll_fn(move |cx| {
        let mut data = data.lock().unwrap_or_else(PoisonError::into_inner);
        data.as_mut()
            .poll_next(cx)
            .map(|item| item.map(|chunk| chunk.map_err(Into::into)))
    })
}

fn status(code: http::StatusCode) -> Response {
    code.into_response()
}

#[cfg(test)]
#[path = "forward_test.rs"]
mod tests;
