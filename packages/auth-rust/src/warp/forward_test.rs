use std::convert::Infallible;
use std::future::{Ready, ready};
use std::task::{Context, Poll};

use bytes::Bytes;
use http::header::SET_COOKIE;
use http::{HeaderValue, Response as HttpResponse};
use http_body_util::Full;
use tower_service::Service;

use super::*;
use crate::port::ZitadelBody;

/// A service that answers with two cookies and one other header.
#[derive(Clone)]
struct TwoCookies;

impl Service<http::Request<ZitadelBody>> for TwoCookies {
    type Response = HttpResponse<Full<Bytes>>;
    type Error = Infallible;
    type Future = Ready<Result<Self::Response, Infallible>>;

    fn poll_ready(&mut self, _: &mut Context<'_>) -> Poll<Result<(), Infallible>> {
        Poll::Ready(Ok(()))
    }

    fn call(&mut self, _: http::Request<ZitadelBody>) -> Self::Future {
        let mut answer = HttpResponse::new(Full::new(Bytes::from_static(b"ok")));
        answer.headers_mut().append(
            SET_COOKIE,
            HeaderValue::from_static("zitadel-session.1=one"),
        );
        answer.headers_mut().append(
            SET_COOKIE,
            HeaderValue::from_static("zitadel-session.2=two"),
        );
        answer.headers_mut().append(
            http::header::CACHE_CONTROL,
            HeaderValue::from_static("no-store"),
        );
        ready(Ok(answer))
    }
}

#[tokio::test]
async fn every_cookie_of_the_service_reaches_the_client() {
    let app = forward(TwoCookies);

    let answer = warp::test::request().path("/").reply(&app).await;

    let cookies: Vec<&HeaderValue> = answer.headers().get_all(SET_COOKIE).iter().collect();
    assert_eq!(cookies.len(), 2);
    assert_eq!(cookies[1], "zitadel-session.2=two");
}

#[tokio::test]
async fn a_header_after_a_repeated_one_keeps_its_own_name() {
    let app = forward(TwoCookies);

    let answer = warp::test::request().path("/").reply(&app).await;

    assert_eq!(answer.headers()[http::header::CACHE_CONTROL], "no-store");
}
