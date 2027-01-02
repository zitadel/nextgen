//! The middleware that loads and renews the session of a Poem request, for the routes that no guard
//! protects. It is the session middleware of the library, so a route sees the same session as a
//! `tower` service does.

use crate::auth::ZitadelAuth;
use poem::http::StatusCode;
use poem::{Endpoint, IntoResponse, Middleware, Request, Response, Result};

use crate::adapter::{self, Opened};
use crate::failure::ZitadelAuthError;
use crate::middleware::ZitadelSessionMiddleware;

/// Loads and renews the session before the endpoint runs, and writes the session cookies on its
/// answer. Use it with `.with(...)` on the routes that need the session, or on the whole route.
///
/// A handler reads the session from the request with `req.extensions().get::<ZitadelUserSession>()`,
/// which is `None` when the request has no session. A route that needs a session must also have a
/// guard, because this middleware does not refuse a request without one.
#[derive(Clone)]
pub struct ZitadelPoemSession {
    middleware: ZitadelSessionMiddleware,
}

impl ZitadelPoemSession {
    /// Uses the sessions of the application.
    ///
    /// # Errors
    /// `config_invalid` without `web_login` in the settings.
    pub fn new(auth: &ZitadelAuth) -> Result<Self, ZitadelAuthError> {
        Ok(Self {
            middleware: auth.session_middleware()?,
        })
    }
}

impl<E: Endpoint> Middleware<E> for ZitadelPoemSession {
    type Output = ZitadelPoemSessionEndpoint<E>;

    fn transform(&self, inner: E) -> Self::Output {
        ZitadelPoemSessionEndpoint {
            middleware: self.middleware.clone(),
            inner,
        }
    }
}

/// An endpoint that the session middleware runs first, made by [`ZitadelPoemSession`].
pub struct ZitadelPoemSessionEndpoint<E> {
    middleware: ZitadelSessionMiddleware,
    inner: E,
}

impl<E: Endpoint> Endpoint for ZitadelPoemSessionEndpoint<E> {
    type Output = Response;

    async fn call(&self, mut request: Request) -> Result<Response> {
        let Some(mut parts) = adapter::parts(
            request.method().clone(),
            request.original_uri(),
            request.headers().clone(),
            request.remote_addr().as_socket_addr().copied(),
        ) else {
            return Ok(Response::builder().status(StatusCode::BAD_REQUEST).finish());
        };
        adapter::sync(request.extensions(), &mut parts.extensions);
        match adapter::open_session(&self.middleware, parts).await {
            Opened::Answer(answer) => Ok(super::require::into_poem(answer)),
            Opened::Proceed {
                extensions,
                cookies,
            } => {
                adapter::sync(&extensions, request.extensions_mut());
                let mut response = match self.inner.call(request).await {
                    Ok(output) => output.into_response(),
                    Err(error) => error.into_response(),
                };
                adapter::merge(response.headers_mut(), &cookies);
                Ok(response)
            }
        }
    }
}

#[cfg(test)]
#[path = "session_test.rs"]
mod tests;
