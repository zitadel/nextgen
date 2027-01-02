use std::time::SystemTime;

use http::header::{COOKIE, SET_COOKIE};
use salvo::http::StatusCode;
use salvo::test::{ResponseExt, TestClient};
use salvo::{Request, Router, Service, handler};

use super::*;
use crate::dialect::{ZitadelDialect as _, ZitadelPrincipal, ZitadelV4Dialect};
use crate::guard::{
    ZitadelGuard, ZitadelGuardRequest, ZitadelGuardResult, ZitadelProceed, from_fn,
};
use crate::salvo::ZitadelSalvoRequire;
use crate::session::ZitadelUserSession;
use crate::testkit::web::web_auth;
use crate::testkit::{ZitadelFakeUser, ZitadelFixedClock};

#[handler]
fn who(req: &mut Request) -> String {
    req.extensions().get::<ZitadelUserSession>().map_or_else(
        || "anonymous".to_owned(),
        |session| session.user_id.to_string(),
    )
}

fn now() -> ZitadelFixedClock {
    ZitadelFixedClock::at(crate::port::unix_seconds(SystemTime::now()))
}

/// The cookies that the application writes for a session of `ada`, as a request sends them.
async fn signed_in(auth: &ZitadelAuth) -> String {
    signed_in_as(auth, "ada").await
}

/// The cookies that the application writes for a session of `user`, as a request sends them.
async fn signed_in_as(auth: &ZitadelAuth, user: &str) -> String {
    let session = ZitadelFakeUser::new(user).session();
    let cookies = auth
        .sessions()
        .expect("sessions")
        .save(&session)
        .await
        .expect("cookies");
    cookies
        .iter()
        .filter_map(|cookie| cookie.to_str().ok()?.split(';').next())
        .collect::<Vec<_>>()
        .join("; ")
}

/// Admits `user` whatever the request says, with the principal that its session carries.
fn admits(user: &'static str) -> impl ZitadelGuard {
    from_fn(move |_: ZitadelGuardRequest| async move {
        ZitadelGuardResult::Proceed(ZitadelProceed {
            principal: Some(
                ZitadelFakeUser::new(user)
                    .session()
                    .principal(&ZitadelV4Dialect)
                    .expect("a principal"),
            ),
            ..ZitadelProceed::default()
        })
    })
}

/// Answers with the principal that the request carries, or `anonymous`.
#[handler]
fn caller(req: &mut Request) -> String {
    req.extensions()
        .get::<ZitadelPrincipal>()
        .map_or_else(|| "anonymous".to_owned(), |p| p.id().to_string())
}

#[tokio::test]
async fn a_route_reads_the_session_of_the_request() {
    let auth = web_auth(&now());
    let cookie = signed_in(&auth).await;
    let service = Service::new(
        Router::with_path("orders")
            .hoop(ZitadelSalvoSession::new(&auth).expect("session"))
            .goal(who),
    );

    let mut answer = TestClient::get("http://127.0.0.1/orders")
        .add_header(COOKIE, cookie, true)
        .send(&service)
        .await;

    assert_eq!(answer.status_code, Some(StatusCode::OK));
    assert_eq!(answer.take_string().await.unwrap_or_default(), "ada");
}

#[tokio::test]
async fn a_route_without_a_session_reads_none_and_writes_no_cookie() {
    let auth = web_auth(&now());
    let service = Service::new(
        Router::with_path("orders")
            .hoop(ZitadelSalvoSession::new(&auth).expect("session"))
            .goal(who),
    );

    let mut answer = TestClient::get("http://127.0.0.1/orders")
        .send(&service)
        .await;

    assert_eq!(answer.status_code, Some(StatusCode::OK));
    assert_eq!(answer.take_string().await.unwrap_or_default(), "anonymous");
    assert!(!answer.headers().contains_key(SET_COOKIE));
}

#[tokio::test]
async fn a_route_reads_the_session_of_the_user_that_signed_in() {
    let auth = web_auth(&now());
    let cookie = signed_in_as(&auth, "grace").await;
    let service = Service::new(
        Router::with_path("orders")
            .hoop(ZitadelSalvoSession::new(&auth).expect("session"))
            .goal(who),
    );

    let mut answer = TestClient::get("http://127.0.0.1/orders")
        .add_header(COOKIE, cookie, true)
        .send(&service)
        .await;

    assert_eq!(answer.status_code, Some(StatusCode::OK));
    assert_eq!(answer.take_string().await.unwrap_or_default(), "grace");
}

#[tokio::test]
async fn a_route_reads_no_session_from_a_tampered_cookie() {
    let auth = web_auth(&now());
    let cookie = signed_in(&auth)
        .await
        .split("; ")
        .map(|pair| format!("{pair}x"))
        .collect::<Vec<_>>()
        .join("; ");
    let service = Service::new(
        Router::with_path("orders")
            .hoop(ZitadelSalvoSession::new(&auth).expect("session"))
            .goal(who),
    );

    let mut answer = TestClient::get("http://127.0.0.1/orders")
        .add_header(COOKIE, cookie, true)
        .send(&service)
        .await;

    assert_eq!(answer.status_code, Some(StatusCode::OK));
    assert_eq!(answer.take_string().await.unwrap_or_default(), "anonymous");
}

/// The answer of `caller` behind a guard that admits `ada`, with the session and the guard in the
/// given order, for a request with the given cookie.
async fn guarded(session_inside: bool, cookie: Option<String>) -> (Option<StatusCode>, String) {
    let auth = web_auth(&now());
    let session = ZitadelSalvoSession::new(&auth).expect("session");
    let require = ZitadelSalvoRequire::new(admits("ada"));
    let router = if session_inside {
        Router::with_path("orders")
            .hoop(require)
            .hoop(session)
            .goal(caller)
    } else {
        Router::with_path("orders")
            .hoop(session)
            .hoop(require)
            .goal(caller)
    };
    let service = Service::new(router);
    let mut request = TestClient::get("http://127.0.0.1/orders");
    if let Some(cookie) = cookie {
        request = request.add_header(COOKIE, cookie, true);
    }
    let mut answer = request.send(&service).await;
    (
        answer.status_code,
        answer.take_string().await.unwrap_or_default(),
    )
}

#[tokio::test]
async fn a_session_inside_a_guard_refuses_a_second_user_with_403() {
    let cookie = signed_in_as(&web_auth(&now()), "grace").await;

    let (status, _) = guarded(true, Some(cookie)).await;

    assert_eq!(status, Some(StatusCode::FORBIDDEN));
}

#[tokio::test]
async fn a_session_inside_a_guard_keeps_the_guard_caller_without_a_cookie() {
    let (status, body) = guarded(true, None).await;

    assert_eq!(status, Some(StatusCode::OK));
    assert_eq!(body, "ada");
}

#[tokio::test]
async fn a_session_inside_a_guard_keeps_the_guard_caller_with_the_same_user_cookie() {
    let cookie = signed_in_as(&web_auth(&now()), "ada").await;

    let (status, body) = guarded(true, Some(cookie)).await;

    assert_eq!(status, Some(StatusCode::OK));
    assert_eq!(body, "ada");
}

#[tokio::test]
async fn a_session_outside_a_guard_refuses_a_second_user_with_403() {
    let cookie = signed_in_as(&web_auth(&now()), "grace").await;

    let (status, _) = guarded(false, Some(cookie)).await;

    assert_eq!(status, Some(StatusCode::FORBIDDEN));
}

#[tokio::test]
async fn a_session_outside_a_guard_keeps_the_guard_caller_without_a_cookie() {
    let (status, body) = guarded(false, None).await;

    assert_eq!(status, Some(StatusCode::OK));
    assert_eq!(body, "ada");
}
