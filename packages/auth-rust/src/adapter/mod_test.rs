use std::net::SocketAddr;

use bytes::Bytes;
use futures_util::stream;
use http::header::{CACHE_CONTROL, HOST, SET_COOKIE};
use http::{Extensions, HeaderMap, HeaderValue, Method, Uri};
use http_body_util::BodyExt;

use super::*;
use crate::testkit::ZitadelFakeUser;

fn peer() -> SocketAddr {
    "192.0.2.1:443".parse().expect("an address")
}

fn headers(pairs: &[(&'static str, &'static str)]) -> HeaderMap {
    let mut map = HeaderMap::new();
    for (name, value) in pairs {
        map.append(
            http::HeaderName::from_static(name),
            HeaderValue::from_static(value),
        );
    }
    map
}

#[test]
fn a_request_keeps_its_method_path_query_and_peer() {
    let uri: Uri = "/orders?page=2".parse().expect("a uri");

    let parts = parts(Method::POST, &uri, HeaderMap::new(), Some(peer())).expect("the parts");

    assert_eq!(parts.method, Method::POST);
    assert_eq!(
        parts
            .uri
            .path_and_query()
            .map(http::uri::PathAndQuery::as_str),
        Some("/orders?page=2")
    );
    assert_eq!(parts.extensions.get::<SocketAddr>(), Some(&peer()));
}

#[test]
fn a_request_without_a_peer_has_no_peer_extension() {
    let uri: Uri = "/orders".parse().expect("a uri");

    let parts = parts(Method::GET, &uri, HeaderMap::new(), None).expect("the parts");

    assert!(parts.extensions.get::<SocketAddr>().is_none());
}

#[test]
fn a_host_that_is_an_authority_is_kept() {
    let uri: Uri = "/orders".parse().expect("a uri");
    let map = headers(&[("host", "app.test:8443")]);

    let parts = parts(Method::GET, &uri, map, None).expect("the parts");

    assert_eq!(
        parts.headers.get(HOST).and_then(|h| h.to_str().ok()),
        Some("app.test:8443")
    );
}

#[test]
fn a_host_that_is_not_an_authority_leaves_no_request() {
    let uri: Uri = "/orders".parse().expect("a uri");
    let map = headers(&[("host", "bad host/")]);

    assert!(parts(Method::GET, &uri, map, None).is_none());
}

#[test]
fn sync_copies_the_session_that_the_source_holds() {
    let session = ZitadelFakeUser::new("ada").session();
    let mut from = Extensions::new();
    from.insert(session);
    let mut into = Extensions::new();

    sync(&from, &mut into);

    assert!(into.get::<ZitadelUserSession>().is_some());
}

#[test]
fn sync_removes_a_stale_session_that_the_source_does_not_hold() {
    let mut into = Extensions::new();
    into.insert(ZitadelFakeUser::new("ada").session());

    sync(&Extensions::new(), &mut into);

    assert!(into.get::<ZitadelUserSession>().is_none());
}

#[test]
fn merge_replaces_the_cache_control_of_the_handler_with_the_guards() {
    let mut answer = headers(&[("cache-control", "max-age=60")]);
    let guard = headers(&[("cache-control", "no-store")]);

    merge(&mut answer, &guard);

    let values: Vec<_> = answer.get_all(CACHE_CONTROL).iter().collect();
    assert_eq!(values, vec![&HeaderValue::from_static("no-store")]);
}

#[test]
fn merge_keeps_the_handler_cache_control_when_the_guard_sets_none() {
    let mut answer = headers(&[("cache-control", "max-age=60")]);

    merge(&mut answer, &HeaderMap::new());

    assert_eq!(
        answer.get(CACHE_CONTROL),
        Some(&HeaderValue::from_static("max-age=60"))
    );
}

#[test]
fn merge_drops_a_guard_cookie_that_the_handler_wrote_by_name() {
    let mut answer = headers(&[("set-cookie", "sid=handler; Path=/")]);
    let guard = headers(&[
        ("set-cookie", "sid=guard; Path=/"),
        ("set-cookie", "seen=1; Path=/"),
    ]);

    merge(&mut answer, &guard);

    let cookies: Vec<_> = answer
        .get_all(SET_COOKIE)
        .iter()
        .filter_map(|c| c.to_str().ok())
        .collect();
    assert_eq!(cookies, vec!["sid=handler; Path=/", "seen=1; Path=/"]);
}

#[test]
fn merge_appends_every_guard_cookie_when_the_handler_wrote_none() {
    let mut answer = HeaderMap::new();
    let guard = headers(&[
        ("set-cookie", "sid=guard; Path=/"),
        ("set-cookie", "seen=1; Path=/"),
    ]);

    merge(&mut answer, &guard);

    assert_eq!(answer.get_all(SET_COOKIE).iter().count(), 2);
}

#[tokio::test]
async fn a_streamed_body_reaches_the_service_as_the_chunks_it_was_given() {
    let chunks = stream::iter(vec![
        Ok::<Bytes, std::io::Error>(Bytes::from_static(b"ab")),
        Ok(Bytes::from_static(b"cd")),
    ]);

    let body = streamed_body(chunks)
        .collect()
        .await
        .expect("the body")
        .to_bytes();

    assert_eq!(body, Bytes::from_static(b"abcd"));
}
