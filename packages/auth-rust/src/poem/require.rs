//! The middleware that puts a guard in front of a Poem route.

use std::sync::Arc;

use bytes::Bytes;
use poem::http::StatusCode;
use poem::{Body, Endpoint, IntoResponse, Middleware, Request, Response, Result};

use crate::adapter;
use crate::failure::ZitadelAuthError;
use crate::guard::{Decided, ZitadelGuard, ZitadelRefuse, buffered, decide_with};

/// Protects a Poem route with a guard. Use it with `.with(...)` on an endpoint, and a request
/// that the guard refuses never reaches the endpoint. A caller that the guard approves is given to
/// the endpoint in the request, where [`ZitadelPoemPrincipal`](super::ZitadelPoemPrincipal) and
/// `ZitadelUserSession` find it. Guards that are stacked approve one caller together.
#[derive(Clone)]
pub struct ZitadelPoemRequire {
    guard: Arc<dyn ZitadelGuard>,
}

impl ZitadelPoemRequire {
    /// Every request of the endpoint must pass the guard. To check several rules, combine the
    /// guards into one with `ZitadelAllGuards`, or stack this middleware.
    pub fn new(guard: impl ZitadelGuard + 'static) -> Self {
        Self {
            guard: Arc::new(guard),
        }
    }
}

impl<E: Endpoint> Middleware<E> for ZitadelPoemRequire {
    type Output = ZitadelPoemEndpoint<E>;

    fn transform(&self, inner: E) -> Self::Output {
        ZitadelPoemEndpoint {
            guard: Arc::clone(&self.guard),
            inner,
        }
    }
}

/// An endpoint that a guard protects, made by [`ZitadelPoemRequire`].
pub struct ZitadelPoemEndpoint<E> {
    guard: Arc<dyn ZitadelGuard>,
    inner: E,
}

impl<E: Endpoint> Endpoint for ZitadelPoemEndpoint<E> {
    type Output = Response;

    async fn call(&self, mut request: Request) -> Result<Response> {
        let seen = match self.guard.body_limit() {
            0 => None,
            limit => {
                let body = match request.take_body().into_bytes_limit(limit).await {
                    Ok(body) => body,
                    Err(poem::error::ReadBodyError::PayloadTooLarge) => {
                        return Ok(status(StatusCode::PAYLOAD_TOO_LARGE));
                    }
                    Err(_) => return Ok(status(StatusCode::BAD_REQUEST)),
                };
                request.set_body(Body::from_bytes(body.clone()));
                Some(body)
            }
        };

        let Some(mut parts) = adapter::parts(
            request.method().clone(),
            request.original_uri(),
            request.headers().clone(),
            request.remote_addr().as_socket_addr().copied(),
        ) else {
            return Ok(status(StatusCode::BAD_REQUEST));
        };
        adapter::sync(request.extensions(), &mut parts.extensions);

        let (decided, extensions) = decide_with(self.guard.as_ref(), parts, seen).await;
        adapter::sync(&extensions, request.extensions_mut());
        match decided {
            Decided::Answer(answer) => Ok(into_poem(buffered(answer).await)),
            Decided::Proceed {
                principal: Some(_),
                headers,
            } => {
                let mut response = match self.inner.call(request).await {
                    Ok(output) => output.into_response(),
                    Err(error) => error.into_response(),
                };
                adapter::merge(response.headers_mut(), &headers);
                Ok(response)
            }
            Decided::Proceed {
                principal: None, ..
            } => {
                let refusal = ZitadelRefuse::from(ZitadelAuthError::login_required(None));
                Ok(into_poem(buffered(refusal.into_response()).await))
            }
        }
    }
}

fn status(code: StatusCode) -> Response {
    Response::builder().status(code).finish()
}

/// Turns an answer of the guard into a Poem response, with its status and headers.
pub(crate) fn into_poem(answer: http::Response<Bytes>) -> Response {
    let (parts, body) = answer.into_parts();
    let mut response = Response::builder()
        .status(parts.status)
        .body(Body::from_bytes(body));
    *response.headers_mut() = parts.headers;
    response
}

#[cfg(test)]
#[path = "require_test.rs"]
mod tests;
