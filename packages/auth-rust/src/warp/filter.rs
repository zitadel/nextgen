use std::net::SocketAddr;
use std::sync::Arc;

use bytes::Bytes;
use http::header::{HOST, SET_COOKIE};
use http::{HeaderMap, Method};
use warp::filters::BoxedFilter;
use warp::filters::path::FullPath;
use warp::reject::Rejection;
use warp::{Filter, Reply};

use super::rejection::ZitadelWarpRejection;
use crate::dialect::ZitadelPrincipal;
use crate::failure::ZitadelAuthError;
use crate::guard::{Decided, ZitadelGuard, ZitadelRefuse, buffered, decide};

/// Puts a guard in front of a route. The filter gives the handler the caller, or rejects the
/// request with the answer of the guard. Put it after the filters of the path and the method.
#[derive(Clone)]
pub struct ZitadelWarpRequire {
    guard: Arc<dyn ZitadelGuard>,
}

impl ZitadelWarpRequire {
    /// Every request must pass the guard. To check several rules, combine the guards into one
    /// with `ZitadelAllGuards`, because each filter decides on its own.
    pub fn new(guard: impl ZitadelGuard + 'static) -> Self {
        Self {
            guard: Arc::new(guard),
        }
    }

    /// The filter. Answer its rejections with [`recover`](super::recover).
    pub fn filter(&self) -> BoxedFilter<(ZitadelWarpPrincipal,)> {
        let guard = Arc::clone(&self.guard);
        let limit = guard.body_limit();
        request(limit)
            .and_then(move |incoming: Incoming| {
                let guard = Arc::clone(&guard);
                async move { admit(guard.as_ref(), incoming, limit).await }
            })
            .boxed()
    }
}

/// The caller that a guard approved, with the headers of its answer.
#[derive(Debug, Clone)]
pub struct ZitadelWarpPrincipal {
    principal: ZitadelPrincipal,
    headers: HeaderMap,
}

impl ZitadelWarpPrincipal {
    /// The caller.
    pub fn principal(&self) -> &ZitadelPrincipal {
        &self.principal
    }

    /// The answer of the handler with the headers of the guard, such as a renewed session cookie.
    /// A cookie that the handler wrote itself, such as at logout, wins by its name.
    pub fn answer(&self, reply: impl Reply) -> warp::reply::Response {
        let mut response = reply.into_response();
        let written: Vec<Vec<u8>> = response
            .headers()
            .get_all(SET_COOKIE)
            .iter()
            .map(|c| cookie_name(c.as_bytes()).to_vec())
            .collect();
        for (name, value) in &self.headers {
            if name == SET_COOKIE && written.iter().any(|w| w == cookie_name(value.as_bytes())) {
                continue;
            }
            response.headers_mut().append(name.clone(), value.clone());
        }
        response
    }
}

fn cookie_name(value: &[u8]) -> &[u8] {
    value.split(|b| *b == b'=').next().unwrap_or_default()
}

/// The request of a filter, as the guard sees it.
struct Incoming {
    parts: http::request::Parts,
    body: Bytes,
}

fn request(limit: usize) -> BoxedFilter<(Incoming,)> {
    warp::method()
        .and(warp::path::full())
        .and(warp::query::raw().or(warp::any().map(String::new)).unify())
        .and(warp::header::headers_cloned())
        .and(warp::addr::remote())
        .and(body(limit))
        .map(
            |method: Method,
             path: FullPath,
             query: String,
             headers: HeaderMap,
             remote: Option<SocketAddr>,
             body: Bytes| Incoming {
                parts: parts(method, &path, &query, headers, remote),
                body,
            },
        )
        .boxed()
}

fn body(limit: usize) -> BoxedFilter<(Bytes,)> {
    if limit == 0 {
        return warp::any().map(Bytes::new).boxed();
    }
    warp::body::content_length_limit(u64::try_from(limit).unwrap_or(u64::MAX))
        .and(warp::body::bytes())
        .boxed()
}

fn parts(
    method: Method,
    path: &FullPath,
    query: &str,
    headers: HeaderMap,
    remote: Option<SocketAddr>,
) -> http::request::Parts {
    let host = headers
        .get(HOST)
        .and_then(|h| h.to_str().ok())
        .unwrap_or_default();
    let query = if query.is_empty() {
        String::new()
    } else {
        format!("?{query}")
    };
    let mut request = http::Request::new(());
    *request.method_mut() = method;
    if let Ok(uri) = format!("http://{host}{}{query}", path.as_str()).parse() {
        *request.uri_mut() = uri;
    }
    *request.headers_mut() = headers;
    if let Some(remote) = remote {
        request.extensions_mut().insert(remote);
    }
    request.into_parts().0
}

async fn admit(
    guard: &dyn ZitadelGuard,
    incoming: Incoming,
    limit: usize,
) -> Result<ZitadelWarpPrincipal, Rejection> {
    let body = (limit > 0).then_some(incoming.body);
    match decide(guard, incoming.parts, body).await {
        Decided::Answer(answer) => Err(refusal(buffered(answer).await)),
        Decided::Proceed {
            principal: Some(principal),
            headers,
        } => Ok(ZitadelWarpPrincipal { principal, headers }),
        Decided::Proceed {
            principal: None, ..
        } => {
            let answer =
                ZitadelRefuse::from(ZitadelAuthError::login_required(None)).into_response();
            Err(refusal(buffered(answer).await))
        }
    }
}

fn refusal(response: http::Response<Bytes>) -> Rejection {
    warp::reject::custom(ZitadelWarpRejection::new(response))
}

#[cfg(test)]
#[path = "filter_test.rs"]
mod tests;
