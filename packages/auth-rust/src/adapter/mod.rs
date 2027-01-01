//! What the Poem and Salvo adapters share: the request that a guard sees, the decision that
//! carries over to the next guard of a request, the headers of an answer, and the streams of a
//! `tower` service.

use std::convert::Infallible;
use std::future::{Ready, ready};
use std::net::SocketAddr;
use std::str::FromStr;
use std::sync::{Arc, Mutex, PoisonError};
use std::task::{Context, Poll};

use bytes::Bytes;
use futures_util::{Stream, TryStreamExt};
use http::header::{CACHE_CONTROL, HOST, SET_COOKIE};
use http::uri::Authority;
use http::{Extensions, HeaderMap, Method, Uri};
use http_body::{Body, Frame};
use http_body_util::{BodyDataStream, StreamBody};
use tower_layer::Layer;
use tower_service::Service;

use crate::dialect::ZitadelPrincipal;
use crate::guard::{Approved, SessionUser, buffered};
use crate::middleware::ZitadelSessionMiddleware;
use crate::port::{BoxError, ZitadelBody};
use crate::session::{Checked, ZitadelUserSession};

/// The request as a guard sees it: the method, the path and query of the request, and its
/// headers and peer. A `Host` that is not an authority makes the request invalid, so there is no
/// request to see.
pub(crate) fn parts(
    method: Method,
    uri: &Uri,
    headers: HeaderMap,
    remote: Option<SocketAddr>,
) -> Option<http::request::Parts> {
    if let Some(host) = headers.get(HOST) {
        let authority = host
            .to_str()
            .is_ok_and(|text| Authority::from_str(text).is_ok());
        if !authority {
            return None;
        }
    }
    let path = uri
        .path_and_query()
        .map_or("/", http::uri::PathAndQuery::as_str);
    let mut request = http::Request::new(());
    *request.method_mut() = method;
    *request.uri_mut() = Uri::builder().path_and_query(path).build().ok()?;
    *request.headers_mut() = headers;
    if let Some(remote) = remote {
        request.extensions_mut().insert(remote);
    }
    Some(request.into_parts().0)
}

/// Makes the caller and the session of a request the same in `into` as in `from`. A type that
/// `from` does not hold is removed from `into`, so that a stale session does not survive a guard
/// that proceeds without one.
pub(crate) fn sync(from: &Extensions, into: &mut Extensions) {
    match from.get::<Approved>() {
        Some(approved) => {
            into.insert(approved.clone());
        }
        None => {
            into.remove::<Approved>();
        }
    }
    match from.get::<SessionUser>() {
        Some(user) => {
            into.insert(user.clone());
        }
        None => {
            into.remove::<SessionUser>();
        }
    }
    match from.get::<ZitadelPrincipal>() {
        Some(principal) => {
            into.insert(principal.clone());
        }
        None => {
            into.remove::<ZitadelPrincipal>();
        }
    }
    match from.get::<ZitadelUserSession>() {
        Some(session) => {
            into.insert(session.clone());
        }
        None => {
            into.remove::<ZitadelUserSession>();
        }
    }
    match from.get::<Checked>() {
        Some(checked) => {
            into.insert(checked.clone());
        }
        None => {
            into.remove::<Checked>();
        }
    }
}

/// What the session middleware of the library decided before the handler of a request runs.
pub(crate) enum Opened {
    /// The handler runs with the extensions that the middleware wrote, and with these cookies.
    Proceed {
        extensions: Extensions,
        cookies: HeaderMap,
    },
    /// The middleware answered, so the handler does not run.
    Answer(http::Response<Bytes>),
}

/// Runs the session middleware of the library over a request. Its inner service only keeps the
/// extensions that the middleware wrote, so the framework's handler runs with the same session
/// as a `tower` service would give it.
pub(crate) async fn open_session(
    middleware: &ZitadelSessionMiddleware,
    parts: http::request::Parts,
) -> Opened {
    let kept = Arc::new(Mutex::new(None));
    let mut service = middleware.layer(Keep(Arc::clone(&kept)));
    let answer = match service
        .call(http::Request::from_parts(parts, ZitadelBody::empty()))
        .await
    {
        Ok(answer) => answer,
        Err(never) => match never {},
    };
    let extensions = kept.lock().unwrap_or_else(PoisonError::into_inner).take();
    match extensions {
        Some(extensions) => Opened::Proceed {
            extensions,
            cookies: answer.headers().clone(),
        },
        None => Opened::Answer(buffered(answer).await),
    }
}

/// The inner service of [`open_session`]: it keeps the extensions of the request, and answers
/// with an empty `200`.
#[derive(Clone)]
struct Keep(Arc<Mutex<Option<Extensions>>>);

impl Service<http::Request<ZitadelBody>> for Keep {
    type Response = http::Response<ZitadelBody>;
    type Error = Infallible;
    type Future = Ready<Result<Self::Response, Infallible>>;

    fn poll_ready(&mut self, _: &mut Context<'_>) -> Poll<Result<(), Infallible>> {
        Poll::Ready(Ok(()))
    }

    fn call(&mut self, request: http::Request<ZitadelBody>) -> Self::Future {
        let (parts, _) = request.into_parts();
        *self.0.lock().unwrap_or_else(PoisonError::into_inner) = Some(parts.extensions);
        ready(Ok(http::Response::new(ZitadelBody::empty())))
    }
}

/// Writes the headers of a guard into an answer. A `Cache-Control` of the guard replaces the one
/// of the handler, and a `Set-Cookie` that the handler wrote itself wins by its name.
pub(crate) fn merge(answer: &mut HeaderMap, headers: &HeaderMap) {
    if headers.contains_key(CACHE_CONTROL) {
        answer.remove(CACHE_CONTROL);
    }
    let written: Vec<Vec<u8>> = answer
        .get_all(SET_COOKIE)
        .iter()
        .map(|cookie| cookie_name(cookie.as_bytes()).to_vec())
        .collect();
    for (name, value) in headers {
        if name == SET_COOKIE && written.iter().any(|w| w == cookie_name(value.as_bytes())) {
            continue;
        }
        answer.append(name.clone(), value.clone());
    }
}

fn cookie_name(value: &[u8]) -> &[u8] {
    value.split(|b| *b == b'=').next().unwrap_or_default()
}

/// The body of a `tower` answer as a stream that the framework can send from any thread. The
/// lock is only held while the stream is polled.
pub(crate) fn answer_stream<R>(
    body: R,
) -> impl Stream<Item = Result<Bytes, BoxError>> + Send + Sync + 'static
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

/// A request body that streams into a `tower` service, frame by frame.
pub(crate) fn streamed_body<S, E>(chunks: S) -> ZitadelBody
where
    S: Stream<Item = Result<Bytes, E>> + Send + 'static,
    E: Into<BoxError> + 'static,
{
    let frames = chunks.map_ok(Frame::data).map_err(Into::<BoxError>::into);
    ZitadelBody::new(StreamBody::new(frames))
}

/// An application with the web login of the library, whose sessions and login routes the adapter
/// tests use. The clock is the one of the test.
#[cfg(test)]
pub(crate) fn web_auth(clock: &crate::testkit::ZitadelFixedClock) -> crate::auth::ZitadelAuth {
    use std::time::Duration;

    use crate::config::{ZitadelAuthConfig, ZitadelLifetime, ZitadelWebLogin};
    use crate::credential::ZitadelSecret;
    use crate::testkit::ZitadelFakeIssuer;

    let web = ZitadelWebLogin::new(
        "https://app.test/auth/callback",
        [ZitadelSecret::new("s".repeat(32))],
        ZitadelLifetime::idle(Duration::from_secs(3600)),
    )
    .expect("a web login");
    let config = ZitadelAuthConfig::new(
        ZitadelFakeIssuer::ISSUER.parse().expect("an issuer"),
        "client".parse().expect("a client"),
    )
    .web_login(web);
    crate::auth::ZitadelAuth::builder(config)
        .http_client(ZitadelFakeIssuer::new(clock.clone()))
        .clock(clock.clone())
        .build()
        .expect("an application")
}

#[cfg(test)]
#[path = "mod_test.rs"]
mod tests;
