use std::io::Cursor;
use std::net::SocketAddr;
use std::sync::Arc;

use bytes::Bytes;
use http::{HeaderMap, HeaderName, HeaderValue};
use rocket::Request;
use rocket::data::Data;
use rocket::http::{Header, Status};
use rocket::response::Response;
use rocket::route::{Handler, Outcome, Route};

use super::principal::Admission;
use crate::guard::{Decided, ZitadelGuard, buffered, decide};

/// Puts a guard in front of routes. A refusal or a redirect of the guard is the answer, with its
/// own status and headers. A caller that the guard approves is given to the route through
/// `ZitadelRocketPrincipal`.
#[derive(Clone)]
pub struct ZitadelRocketRequire {
    guard: Arc<dyn ZitadelGuard>,
}

impl ZitadelRocketRequire {
    /// Every route of the list must pass the guard. To check several rules, combine the guards
    /// into one with `ZitadelAllGuards`, because each guard decides on its own.
    pub fn new(guard: impl ZitadelGuard + 'static) -> Self {
        Self {
            guard: Arc::new(guard),
        }
    }

    /// The routes, each behind the guard. Pass them to `mount` in place of the routes.
    pub fn protect(&self, routes: Vec<Route>) -> Vec<Route> {
        routes
            .into_iter()
            .map(|mut route| {
                let inner = route.handler;
                route.handler = Box::new(Guarded {
                    guard: Arc::clone(&self.guard),
                    inner,
                });
                route
            })
            .collect()
    }
}

struct Guarded {
    guard: Arc<dyn ZitadelGuard>,
    inner: Box<dyn Handler>,
}

impl Clone for Guarded {
    fn clone(&self) -> Self {
        Self {
            guard: Arc::clone(&self.guard),
            inner: self.inner.clone(),
        }
    }
}

#[rocket::async_trait]
impl Handler for Guarded {
    async fn handle<'r>(&self, request: &'r Request<'_>, data: Data<'r>) -> Outcome<'r> {
        if self.guard.body_limit() > 0 {
            return Outcome::Error(Status::InternalServerError);
        }
        match decide(self.guard.as_ref(), parts(request), None).await {
            Decided::Answer(answer) => {
                let (head, body) = buffered(answer).await.into_parts();
                Outcome::Success(respond(head.status.as_u16(), &head.headers, &body))
            }
            Decided::Proceed { principal, headers } => {
                if let Some(principal) = principal {
                    request.local_cache(Admission::default).admit(principal);
                }
                match self.inner.handle(request, data).await {
                    Outcome::Success(mut response) => {
                        attach(&mut response, &headers);
                        Outcome::Success(response)
                    }
                    other => other,
                }
            }
        }
    }
}

fn parts(request: &Request<'_>) -> http::request::Parts {
    let tls = request.rocket().config().tls_enabled();
    let scheme = if tls { "https" } else { "http" };
    let host = request.headers().get_one("host").unwrap_or_default();
    let uri = format!("{scheme}://{host}{}", request.uri());
    let mut headers = HeaderMap::new();
    for header in request.headers().iter() {
        if let (Ok(name), Ok(value)) = (
            HeaderName::from_bytes(header.name().as_str().as_bytes()),
            HeaderValue::from_str(header.value()),
        ) {
            headers.append(name, value);
        }
    }
    let mut built = http::Request::new(());
    if let Ok(method) = http::Method::from_bytes(request.method().as_str().as_bytes()) {
        *built.method_mut() = method;
    }
    if let Ok(uri) = uri.parse() {
        *built.uri_mut() = uri;
    }
    *built.headers_mut() = headers;
    if let Some(remote) = request.remote() {
        built.extensions_mut().insert::<SocketAddr>(remote);
    }
    built.into_parts().0
}

fn respond<'r>(status: u16, headers: &HeaderMap, body: &Bytes) -> Response<'r> {
    let mut response = Response::new();
    response.set_status(Status::from_code(status).unwrap_or(Status::InternalServerError));
    attach(&mut response, headers);
    response.set_sized_body(body.len(), Cursor::new(body.to_vec()));
    response
}

fn attach(response: &mut Response<'_>, headers: &HeaderMap) {
    for (name, value) in headers {
        if let Ok(value) = value.to_str() {
            response.adjoin_header(Header::new(name.as_str().to_owned(), value.to_owned()));
        }
    }
}

#[cfg(test)]
#[path = "handler_test.rs"]
mod tests;
