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
use crate::guard::{Approved, Decided, SessionUser, ZitadelGuard, ZitadelRefuse, buffered, decide};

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
            .and(earlier())
            .and_then(
                move |value: T,
                      method: Method,
                      path: FullPath,
                      query: String,
                      headers: HeaderMap,
                      remote: Option<SocketAddr>,
                      body: Result<Bytes, BodyError>,
                      earlier: Earlier| {
                    let guard = Arc::clone(&guard);
                    let handler = Arc::clone(&handler);
                    async move {
                        let parts = parts(method, &path, &query, headers, remote, earlier);
                        let reads = guard.body_limit() > 0;
                        let answer = match caller(guard.as_ref(), parts, body, reads).await {
                            Ok((principal, body)) => {
                                let headers = principal.headers.clone();
                                let mut response =
                                    handler(value, principal, body).await.into_response();
                                apply(&mut response, &headers);
                                response
                            }
                            Err(refusal) => into_warp(refusal),
                        };
                        Ok::<Response, Rejection>(answer)
                    }
                },
            )
            .boxed()
    }

    /// The extract style. The filter gives the caller and the body that the guard read, or it
    /// rejects with the refusal of the guard. Put the method and path filters before it, so a
    /// request for another route never runs the guard, and put
    /// [`ZitadelWarpRefusal::recover`] on the branch, so a refusal is a reply before an `or`
    /// sees it. The route must end in a [`Response`], for example with
    /// [`ZitadelWarpPrincipal::reply`]. Without `recover`, a refusal falls through to the next
    /// route of an `or`. Do not stack two `extract` filters on one route: the second reads a body
    /// that the first already took and refuses with `400`, so combine the guards with
    /// `ZitadelAllGuards` instead.
    pub fn extract(&self) -> BoxedFilter<(ZitadelWarpPrincipal, Bytes)> {
        let guard = Arc::clone(&self.guard);
        let limit = match guard.body_limit() {
            0 => DEFAULT_BODY_LIMIT,
            limit => limit,
        };
        warp::method()
            .and(warp::path::full())
            .and(query())
            .and(warp::header::headers_cloned())
            .and(warp::addr::remote())
            .and(body(limit))
            .and(earlier())
            .and_then(
                move |method: Method,
                      path: FullPath,
                      query: String,
                      headers: HeaderMap,
                      remote: Option<SocketAddr>,
                      body: Result<Bytes, BodyError>,
                      earlier: Earlier| {
                    let guard = Arc::clone(&guard);
                    async move {
                        let parts = parts(method, &path, &query, headers, remote, earlier);
                        let reads = guard.body_limit() > 0;
                        caller(guard.as_ref(), parts, body, reads)
                            .await
                            .map_err(|refusal| {
                                warp::reject::custom(ZitadelWarpRefusal { response: refusal })
                            })
                    }
                },
            )
            .untuple_one()
            .boxed()
    }
}

/// The caller that a guard approved, with the headers of its answer. Its [`reply`](Self::reply)
/// writes them into the answer of the route, so the cookies of the session survive.
#[derive(Clone)]
pub struct ZitadelWarpPrincipal {
    principal: ZitadelPrincipal,
    headers: HeaderMap,
}

impl ZitadelWarpPrincipal {
    /// The caller.
    pub fn principal(&self) -> &ZitadelPrincipal {
        &self.principal
    }

    /// The answer of the route, with the headers of the guard. Use it for every answer of a route
    /// that the caller reaches, so a cookie that the guard set reaches the client.
    pub fn reply(&self, answer: impl Reply) -> Response {
        let mut response = answer.into_response();
        apply(&mut response, &self.headers);
        response
    }
}

impl std::fmt::Debug for ZitadelWarpPrincipal {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        f.debug_struct("ZitadelWarpPrincipal")
            .field("principal", &"[redacted]")
            .finish_non_exhaustive()
    }
}

/// The refusal of a guard, as a rejection. Only [`recover`](Self::recover) sends its reply, so a
/// rejection of another kind still falls through to the next route.
pub struct ZitadelWarpRefusal {
    response: http::Response<Bytes>,
}

impl ZitadelWarpRefusal {
    /// Turns a refusal of [`ZitadelWarpRequire::extract`] into its reply. Every other rejection
    /// passes on, so a method or path mismatch still falls through to the next route of an `or`.
    ///
    /// # Errors
    ///
    /// Returns the rejection unchanged when it is not a refusal of a guard.
    pub fn recover(rejection: Rejection) -> std::future::Ready<Result<Response, Rejection>> {
        std::future::ready(match rejection.find::<Self>() {
            Some(refusal) => Ok(into_warp(refusal.response.clone())),
            None => Err(rejection),
        })
    }
}

impl std::fmt::Debug for ZitadelWarpRefusal {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        f.debug_struct("ZitadelWarpRefusal")
            .field("status", &self.response.status())
            .finish_non_exhaustive()
    }
}

impl warp::reject::Reject for ZitadelWarpRefusal {}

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

/// What an earlier layer of the request approved. The guard of the route must agree with it, as
/// a guard agrees with an earlier guard of a chain, so a refusal is a 403 for another caller.
#[derive(Clone, Default)]
struct Earlier {
    approved: Option<Approved>,
    user: Option<SessionUser>,
}

fn earlier() -> impl Filter<Extract = (Earlier,), Error = Infallible> + Clone {
    warp::ext::optional::<Approved>()
        .and(warp::ext::optional::<SessionUser>())
        .map(|approved, user| Earlier { approved, user })
}

fn parts(
    method: Method,
    path: &FullPath,
    query: &str,
    headers: HeaderMap,
    remote: Option<SocketAddr>,
    earlier: Earlier,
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
    if let Some(approved) = earlier.approved {
        request.extensions_mut().insert(approved);
    }
    if let Some(user) = earlier.user {
        request.extensions_mut().insert(user);
    }
    Some(request.into_parts().0)
}

async fn caller(
    guard: &dyn ZitadelGuard,
    parts: Option<http::request::Parts>,
    body: Result<Bytes, BodyError>,
    reads: bool,
) -> Result<(ZitadelWarpPrincipal, Bytes), http::Response<Bytes>> {
    let Some(parts) = parts else {
        return Err(plain(StatusCode::BAD_REQUEST));
    };
    let body = match body {
        Ok(body) => body,
        Err(BodyError::TooLarge) => return Err(plain(StatusCode::PAYLOAD_TOO_LARGE)),
        Err(BodyError::Unreadable) => return Err(plain(StatusCode::BAD_REQUEST)),
    };
    let seen = reads.then(|| body.clone());
    match decide(guard, parts, seen).await {
        Decided::Redirect(answer) | Decided::Refuse(answer) => Err(buffered(answer).await),
        Decided::Proceed {
            principal: Some(principal),
            headers,
        } => Ok((ZitadelWarpPrincipal { principal, headers }, body)),
        Decided::Proceed {
            principal: None, ..
        } => {
            let refusal = ZitadelRefuse::from(ZitadelAuthError::login_required(None));
            Err(buffered(refusal.into_response()).await)
        }
    }
}

fn plain(code: StatusCode) -> http::Response<Bytes> {
    let mut response = http::Response::new(Bytes::new());
    *response.status_mut() = code;
    response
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
