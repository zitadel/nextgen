use std::fmt;
use std::io::Cursor;
use std::net::SocketAddr;
use std::str::FromStr;
use std::sync::Arc;

use http::{HeaderMap, HeaderName, HeaderValue};
use rocket::Request;
use rocket::data::Data;
use rocket::http::{Header, Status};
use rocket::response::Response;
use rocket::route::{Handler, Outcome, Route};

use super::fairing::Attached;
use super::principal::{Admission, Pending};
use crate::guard::{Decided, ZitadelGuard, buffered, decide};

/// Puts a guard in front of routes. A refusal of the guard is an error of the route, so the
/// catchers of the application answer it, and the headers of the guard are added by
/// [`ZitadelRocketRequire::fairing`]. A caller that the guard approves is given to the route
/// through `ZitadelRocketPrincipal`.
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

    /// The fairing that writes the answer headers of the guards. Attach it to the Rocket instance
    /// before launch, or every protected route answers `500`.
    pub fn fairing() -> super::fairing::ZitadelRocketFairing {
        super::fairing::ZitadelRocketFairing
    }

    /// The routes, each behind the guard. Pass them to `mount` in place of the routes. Rocket
    /// gives a route no body that a guard has read, so a guard with a body limit is refused here,
    /// at setup.
    pub fn protect(&self, routes: Vec<Route>) -> Result<Vec<Route>, ZitadelRocketSetupError> {
        if self.guard.body_limit() > 0 {
            return Err(ZitadelRocketSetupError::BodyGuard);
        }
        Ok(routes
            .into_iter()
            .map(|mut route| {
                let inner = route.handler;
                route.handler = Box::new(Guarded {
                    guard: Arc::clone(&self.guard),
                    inner,
                });
                route
            })
            .collect())
    }
}

/// Why [`ZitadelRocketRequire::protect`] refused the routes.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
#[non_exhaustive]
pub enum ZitadelRocketSetupError {
    /// The guard reads the body. Rocket cannot hand a body that a guard has read to the route.
    BodyGuard,
}

impl fmt::Display for ZitadelRocketSetupError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Self::BodyGuard => f.write_str(
                "a guard that reads the body cannot protect a Rocket route, because Rocket does not give the body to the route again",
            ),
        }
    }
}

impl std::error::Error for ZitadelRocketSetupError {}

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
        if request.rocket().state::<Attached>().is_none() {
            return Outcome::Error(Status::InternalServerError);
        }
        let Some(parts) = parts(request) else {
            return Outcome::Error(Status::BadRequest);
        };
        match decide(self.guard.as_ref(), parts, None).await {
            Decided::Redirect(answer) | Decided::Refuse(answer) => {
                let (head, body) = buffered(answer).await.into_parts();
                if head.status.is_redirection() {
                    return Outcome::Success(respond(head.status.as_u16(), &head.headers, &body));
                }
                let status =
                    Status::from_code(head.status.as_u16()).unwrap_or(Status::InternalServerError);
                request
                    .local_cache(Pending::default)
                    .set(Some(status), head.headers);
                Outcome::Error(status)
            }
            Decided::Proceed { principal, headers } => {
                let admission = request.local_cache(Admission::default);
                if let Some(principal) = principal
                    && !admission.admit(principal)
                {
                    request
                        .local_cache(Pending::default)
                        .set(Some(Status::Forbidden), HeaderMap::new());
                    return Outcome::Error(Status::Forbidden);
                }
                request.local_cache(Pending::default).set(None, headers);
                let outcome = self.inner.handle(request, data).await;
                if let Outcome::Forward(..) = outcome {
                    admission.clear();
                    request.local_cache(Pending::default).clear();
                }
                outcome
            }
        }
    }
}

/// The request as the guard sees it: the path and query of the request, and no authority that
/// the client chooses. A `Host` header that is not an authority makes the request invalid.
fn parts(request: &Request<'_>) -> Option<http::request::Parts> {
    if let Some(host) = request.headers().get_one("host")
        && http::uri::Authority::from_str(host).is_err()
    {
        return None;
    }
    let uri = http::Uri::from_str(&request.uri().to_string()).ok()?;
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
    *built.method_mut() = http::Method::from_bytes(request.method().as_str().as_bytes()).ok()?;
    *built.uri_mut() = uri;
    *built.headers_mut() = headers;
    if let Some(remote) = request.remote() {
        built.extensions_mut().insert::<SocketAddr>(remote);
    }
    Some(built.into_parts().0)
}

fn respond<'r>(status: u16, headers: &HeaderMap, body: &bytes::Bytes) -> Response<'r> {
    let mut response = Response::new();
    response.set_status(Status::from_code(status).unwrap_or(Status::InternalServerError));
    attach(&mut response, headers);
    response.set_sized_body(body.len(), Cursor::new(body.to_vec()));
    response
}

/// Writes the headers of a guard into the answer. A `Cache-Control` of the guard replaces the one
/// of the route, and a `Set-Cookie` that the route wrote itself wins by its name.
pub(super) fn attach(response: &mut Response<'_>, headers: &HeaderMap) {
    if let Some(first) = headers.get_all(http::header::CACHE_CONTROL).iter().next()
        && let Ok(value) = first.to_str()
    {
        response.set_header(Header::new("cache-control", value.to_owned()));
    }
    let written: Vec<String> = response
        .headers()
        .get("set-cookie")
        .map(|c| c.split('=').next().unwrap_or_default().to_owned())
        .collect();
    for (name, value) in headers {
        if name == http::header::CACHE_CONTROL {
            continue;
        }
        let Ok(value) = value.to_str() else {
            continue;
        };
        if name == http::header::SET_COOKIE
            && written
                .iter()
                .any(|w| w == value.split('=').next().unwrap_or_default())
        {
            continue;
        }
        response.adjoin_header(Header::new(name.as_str().to_owned(), value.to_owned()));
    }
}

#[cfg(test)]
#[path = "handler_test.rs"]
mod tests;
