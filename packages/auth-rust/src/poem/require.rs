//! The middleware that puts a guard in front of a Poem route.

use std::sync::Arc;

use bytes::Bytes;
use poem::error::ResponseError;
use poem::http::{HeaderMap, StatusCode};
use poem::{Body, Endpoint, IntoResponse, Middleware, Request, Response, Result};

use crate::adapter;
use crate::failure::ZitadelAuthError;
use crate::guard::{Decided, ZitadelGuard, ZitadelRefuse, buffered, decide_with};

/// Protects a Poem route with a guard. Use it with `.with(...)` on an endpoint, and a request
/// that the guard refuses never reaches the endpoint. A refusal is a [`ZitadelPoemRefusal`] error,
/// so `catch_error` of the application sees it. A caller that the guard approves is given to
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
                        return Err(ZitadelPoemRefusal::bare(StatusCode::PAYLOAD_TOO_LARGE).into());
                    }
                    Err(_) => return Err(ZitadelPoemRefusal::bare(StatusCode::BAD_REQUEST).into()),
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
            return Err(ZitadelPoemRefusal::bare(StatusCode::BAD_REQUEST).into());
        };
        adapter::sync(request.extensions(), &mut parts.extensions);

        let (decided, extensions) = decide_with(self.guard.as_ref(), parts, seen).await;
        adapter::sync(&extensions, request.extensions_mut());
        match decided {
            Decided::Redirect(answer) => Ok(into_poem(buffered(answer).await)),
            Decided::Refuse(answer) => {
                Err(ZitadelPoemRefusal::from_answer(buffered(answer).await).into())
            }
            Decided::Proceed {
                principal: Some(_),
                headers,
            } => match self.inner.call(request).await {
                Ok(output) => {
                    let mut response = output.into_response();
                    adapter::merge(response.headers_mut(), &headers);
                    Ok(response)
                }
                Err(error) => match error.downcast::<ZitadelPoemRefusal>() {
                    Ok(refusal) => Err(refusal.with_headers(&headers).into()),
                    Err(error) => {
                        let mut response = error.into_response();
                        adapter::merge(response.headers_mut(), &headers);
                        Ok(response)
                    }
                },
            },
            Decided::Proceed {
                principal: None,
                headers,
            } => {
                let refusal = ZitadelRefuse::from(ZitadelAuthError::login_required(None));
                let answer =
                    ZitadelPoemRefusal::from_answer(buffered(refusal.into_response()).await);
                Err(answer.with_headers(&headers).into())
            }
        }
    }
}

/// The refusal of a guard as a Poem error. An application finds it with `catch_error`, and its
/// status and headers stay as the guard set them. The body is the one of the guard.
#[derive(Debug)]
pub struct ZitadelPoemRefusal {
    status: StatusCode,
    headers: HeaderMap,
    body: Bytes,
}

impl ZitadelPoemRefusal {
    /// A refusal with only a status, as for a request that cannot be read.
    fn bare(status: StatusCode) -> Self {
        Self {
            status,
            headers: HeaderMap::new(),
            body: Bytes::new(),
        }
    }

    /// The refusal of an answer of a guard, with its status, headers and body.
    pub(crate) fn from_answer(answer: http::Response<Bytes>) -> Self {
        let (parts, body) = answer.into_parts();
        Self {
            status: parts.status,
            headers: parts.headers,
            body,
        }
    }

    /// Adds headers that a guard of the chain set, such as cookies, to the refusal.
    fn with_headers(mut self, headers: &HeaderMap) -> Self {
        adapter::merge(&mut self.headers, headers);
        self
    }

    /// The headers of the answer, such as `WWW-Authenticate` and `Set-Cookie`.
    #[must_use]
    pub fn headers(&self) -> &HeaderMap {
        &self.headers
    }
}

impl std::fmt::Display for ZitadelPoemRefusal {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        write!(f, "{}", self.status)
    }
}

impl std::error::Error for ZitadelPoemRefusal {}

impl ResponseError for ZitadelPoemRefusal {
    fn status(&self) -> StatusCode {
        self.status
    }

    fn as_response(&self) -> Response {
        let mut response = Response::builder()
            .status(self.status)
            .body(Body::from_bytes(self.body.clone()));
        *response.headers_mut() = self.headers.clone();
        response
    }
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
