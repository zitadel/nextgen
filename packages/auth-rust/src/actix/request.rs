use std::future::Future;
use std::pin::Pin;

use actix_web::error::PayloadError;
use actix_web::{HttpMessage, HttpRequest};
use bytes::Bytes;

use crate::dialect::ZitadelPrincipal;
use crate::failure::ZitadelAuthError;
use crate::identifier::ZitadelUserId;
use crate::session::{ZitadelSessions, ZitadelUserSession};

pub(super) type BoxedPayloadStream =
    Pin<Box<dyn futures_util::Stream<Item = Result<Bytes, PayloadError>>>>;

/// Futures of Actix stay on one thread.
pub(super) type LocalFuture<T> = Pin<Box<dyn Future<Output = T>>>;

/// The request in the form of the `http` crate, without the body. Actix uses an older version.
pub(super) fn parts(request: &HttpRequest) -> http::request::Parts {
    // `connection_info` trusts the forwarded headers of any caller, so it is not used.
    let config = request.app_config();
    let scheme = if config.secure() { "https" } else { "http" };
    let host = request
        .headers()
        .get(actix_web::http::header::HOST)
        .and_then(|h| h.to_str().ok())
        // HTTP/2 names the host in the address.
        .or_else(|| {
            request
                .uri()
                .authority()
                .map(actix_web::http::uri::Authority::as_str)
        })
        .unwrap_or_else(|| config.host());
    let path = request.uri().path_and_query().map_or("/", |p| p.as_str());
    let mut builder = http::Request::builder()
        .method(request.method().as_str())
        .uri(format!("{scheme}://{host}{path}"));
    for (name, value) in request.headers() {
        builder = builder.header(name.as_str(), value.as_bytes());
    }
    // An address that cannot be read gives an empty request, which every guard refuses.
    let mut parts = builder
        .body(())
        .unwrap_or_else(|_| http::Request::new(()))
        .into_parts()
        .0;
    let extensions = request.extensions();
    if let Some(principal) = extensions.get::<ZitadelPrincipal>() {
        parts.extensions.insert(principal.clone());
    }
    if let Some(session) = extensions.get::<ZitadelUserSession>() {
        parts.extensions.insert(session.clone());
    }
    if let Some(checked) = extensions.get::<Checked>() {
        checked.1.checked(&mut parts.extensions, checked.0.clone());
    }
    if let Some(peer) = request.peer_addr() {
        parts.extensions.insert(peer);
    }
    parts
}

/// The caller that an earlier guard of the request approved.
pub(super) struct Approved(pub(super) ZitadelPrincipal, pub(super) Option<usize>);

/// The user of a session that named no caller.
pub(super) struct SessionUser(pub(super) ZitadelUserId);

/// The instance of the last guard that let the request on.
#[derive(Clone, Copy)]
pub(super) struct GuardOwner(pub(super) Option<usize>);

/// The session middleware asked about this request, with this outcome.
pub(super) struct Checked(
    pub(super) Option<ZitadelAuthError>,
    pub(super) ZitadelSessions,
);
