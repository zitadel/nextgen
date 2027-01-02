use std::convert::Infallible;
use std::future::Future;
use std::net::SocketAddr;
use std::sync::Arc;

use bytes::{Buf, Bytes, BytesMut};
use futures_util::TryStreamExt;
use http::header::{CACHE_CONTROL, SET_COOKIE};
use http::{HeaderMap, Method, StatusCode};
use warp::filters::BoxedFilter;
use warp::filters::path::FullPath;
use warp::reply::Response;
use warp::{Filter, Rejection, Reply};

use crate::dialect::ZitadelPrincipal;
use crate::failure::ZitadelAuthError;
use crate::guard::{Decided, ZitadelGuard, ZitadelRefuse, buffered, decide};

/// The body that a route reads when its guard does not ask for one.
const DEFAULT_BODY_LIMIT: usize = 1024 * 1024;

/// Protects a route with a guard. [`protect`](Self::protect) is the only way to use a guard: its
/// filter answers every outcome of the guard, so a refusal can never fall through to another
/// route of an `or`.
#[derive(Clone)]
pub struct ZitadelWarpRequire {
    guard: Arc<dyn ZitadelGuard>,
}

impl ZitadelWarpRequire {
    /// Every request of the route must pass the guard. To check several rules, combine the
    /// guards into one with `ZitadelAllGuards`, which decides them as one chain.
    pub fn new(guard: impl ZitadelGuard + 'static) -> Self {
        Self {
            guard: Arc::new(guard),
        }
    }

    /// The route. `matched` must only match the method and the path, since a request that does
    /// not match falls through to the next route. Once it matches, the guard decides, and the
    /// answer is a reply: a refusal, a body over the limit, or the handler's answer with the
    /// headers and cookies of the guard. `handler` gets the value of `matched`, the caller and
    /// the body that the guard read.
    pub fn protect<M, T, H, Fut, R>(&self, matched: M, handler: H) -> BoxedFilter<(Response,)>
    where
        M: Filter<Extract = (T,), Error = Rejection> + Send + Sync + 'static,
        T: Send + 'static,
        H: Fn(T, ZitadelWarpPrincipal, Bytes) -> Fut + Send + Sync + 'static,
        Fut: Future<Output = R> + Send,
        R: Reply,
    {
        let guard = Arc::clone(&self.guard);
        let limit = match guard.body_limit() {
            0 => DEFAULT_BODY_LIMIT,
            limit => limit,
        };
        let handler = Arc::new(handler);
        matched
            .and(warp::method())
            .and(warp::path::full())
            .and(query())
            .and(warp::header::headers_cloned())
            .and(warp::addr::remote())
            .and(body(limit))
            .and_then(
                move |value: T,
                      method: Method,
                      path: FullPath,
                      query: String,
                      headers: HeaderMap,
                      remote: Option<SocketAddr>,
                      body: Result<Bytes, BodyError>| {
                    let guard = Arc::clone(&guard);
                    let handler = Arc::clone(&handler);
                    async move {
                        let reads = guard.body_limit() > 0;
                        let Some(parts) = parts(method, &path, &query, headers, remote) else {
                            return Ok::<Response, Rejection>(status(StatusCode::BAD_REQUEST));
                        };
                        Ok::<Response, Rejection>(
                            admit(guard.as_ref(), handler.as_ref(), value, parts, body, reads)
                                .await,
                        )
                    }
                },
            )
            .boxed()
    }
}

/// The caller that a guard approved, with the headers of its answer applied by the route.
#[derive(Debug, Clone)]
pub struct ZitadelWarpPrincipal {
    principal: ZitadelPrincipal,
}

impl ZitadelWarpPrincipal {
    /// The caller.
    pub fn principal(&self) -> &ZitadelPrincipal {
        &self.principal
    }
}

/// Why the body of a route could not be read.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
enum BodyError {
    TooLarge,
    Unreadable,
}

fn query() -> impl Filter<Extract = (String,), Error = Infallible> + Clone {
    warp::query::raw().or(warp::any().map(String::new)).unify()
}

/// Reads the body up to `limit` bytes. A body over the limit is an error, and so is one that
/// cannot be read, but a request without a body reads as empty, whatever its method.
fn body(
    limit: usize,
) -> impl Filter<Extract = (Result<Bytes, BodyError>,), Error = Infallible> + Clone {
    warp::body::stream()
        .and_then(move |stream| async move { Ok::<_, Rejection>(read(stream, limit).await) })
        .or(warp::any().map(|| Err(BodyError::Unreadable)))
        .unify()
}

async fn read<S, B>(stream: S, limit: usize) -> Result<Bytes, BodyError>
where
    S: futures_util::Stream<Item = Result<B, warp::Error>>,
    B: Buf,
{
    let mut stream = std::pin::pin!(stream);
    let mut bytes = BytesMut::new();
    while let Some(mut chunk) = stream.try_next().await.map_err(|_| BodyError::Unreadable)? {
        let len = chunk.remaining();
        if bytes.len() + len > limit {
            return Err(BodyError::TooLarge);
        }
        bytes.extend_from_slice(&chunk.copy_to_bytes(len));
    }
    Ok(bytes.freeze())
}

fn parts(
    method: Method,
    path: &FullPath,
    query: &str,
    headers: HeaderMap,
    remote: Option<SocketAddr>,
) -> Option<http::request::Parts> {
    let query = if query.is_empty() {
        String::new()
    } else {
        format!("?{query}")
    };
    let mut request = http::Request::new(());
    *request.method_mut() = method;
    *request.uri_mut() = http::Uri::builder()
        .path_and_query(format!("{}{query}", path.as_str()))
        .build()
        .ok()?;
    *request.headers_mut() = headers;
    if let Some(remote) = remote {
        request.extensions_mut().insert(remote);
    }
    Some(request.into_parts().0)
}

async fn admit<T, H, Fut, R>(
    guard: &dyn ZitadelGuard,
    handler: &H,
    value: T,
    parts: http::request::Parts,
    body: Result<Bytes, BodyError>,
    reads: bool,
) -> Response
where
    H: Fn(T, ZitadelWarpPrincipal, Bytes) -> Fut,
    Fut: Future<Output = R>,
    R: Reply,
{
    let body = match body {
        Ok(body) => body,
        Err(BodyError::TooLarge) => return status(StatusCode::PAYLOAD_TOO_LARGE),
        Err(BodyError::Unreadable) => return status(StatusCode::BAD_REQUEST),
    };
    let seen = reads.then(|| body.clone());
    match decide(guard, parts, seen).await {
        Decided::Redirect(answer) | Decided::Refuse(answer) => into_warp(buffered(answer).await),
        Decided::Proceed {
            principal: Some(principal),
            headers,
        } => {
            let principal = ZitadelWarpPrincipal { principal };
            let mut response = handler(value, principal, body).await.into_response();
            apply(&mut response, &headers);
            response
        }
        Decided::Proceed {
            principal: None, ..
        } => {
            let refusal = ZitadelRefuse::from(ZitadelAuthError::login_required(None));
            into_warp(buffered(refusal.into_response()).await)
        }
    }
}

fn status(code: StatusCode) -> Response {
    code.into_response()
}

fn into_warp(response: http::Response<Bytes>) -> Response {
    response.into_response()
}

/// Writes the headers of the guard into the answer. A `Set-Cookie` that the handler wrote itself
/// wins by its name, and a `Cache-Control` of the guard replaces the one of the handler.
fn apply(response: &mut Response, headers: &HeaderMap) {
    if headers.contains_key(CACHE_CONTROL) {
        response.headers_mut().remove(CACHE_CONTROL);
    }
    let written: Vec<Vec<u8>> = response
        .headers()
        .get_all(SET_COOKIE)
        .iter()
        .map(|c| cookie_name(c.as_bytes()).to_vec())
        .collect();
    for (name, value) in headers {
        if name == SET_COOKIE && written.iter().any(|w| w == cookie_name(value.as_bytes())) {
            continue;
        }
        response.headers_mut().append(name.clone(), value.clone());
    }
}

fn cookie_name(value: &[u8]) -> &[u8] {
    value.split(|b| *b == b'=').next().unwrap_or_default()
}

#[cfg(test)]
#[path = "filter_test.rs"]
mod tests;
