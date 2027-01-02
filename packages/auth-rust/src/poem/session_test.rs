use std::time::SystemTime;

use http::header::{COOKIE, SET_COOKIE};
use poem::http::StatusCode;
use poem::test::TestClient;
use poem::{EndpointExt, Request, Route, handler};

use super::*;
use crate::dialect::{ZitadelPrincipal, ZitadelV4Dialect};
use crate::guard::{
    ZitadelGuard, ZitadelGuardRequest, ZitadelGuardResult, ZitadelProceed, from_fn,
};
use crate::poem::ZitadelPoemRequire;
use crate::session::ZitadelUserSession;
use crate::testkit::web::web_auth;
use crate::testkit::{ZitadelFakeUser, ZitadelFixedClock};

#[handler]
fn who(request: &Request) -> String {
    request
        .extensions()
        .get::<ZitadelUserSession>()
        .map_or_else(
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
fn caller(request: &Request) -> String {
    request
        .extensions()
        .get::<ZitadelPrincipal>()
        .map_or_else(|| "anonymous".to_owned(), |p| p.id().to_string())
}

#[tokio::test]
async fn a_route_reads_the_session_of_the_request() {
    let auth = web_auth(&now());
    let cookie = signed_in(&auth).await;
    let client = TestClient::new(Route::new().at(
        "/orders",
        who.with(ZitadelPoemSession::new(&auth).expect("session")),
    ));

    let answer = client.get("/orders").header(COOKIE, cookie).send().await;

    answer.assert_status(StatusCode::OK);
    answer.assert_text("ada").await;
}

#[tokio::test]
async fn a_route_without_a_session_reads_none_and_writes_no_cookie() {
    let auth = web_auth(&now());
    let client = TestClient::new(Route::new().at(
        "/orders",
        who.with(ZitadelPoemSession::new(&auth).expect("session")),
    ));

    let answer = client.get("/orders").send().await;

    answer.assert_status(StatusCode::OK);
    assert!(!answer.0.headers().contains_key(SET_COOKIE));
    answer.assert_text("anonymous").await;
}

#[tokio::test]
async fn a_route_reads_the_session_of_the_user_that_signed_in() {
    let auth = web_auth(&now());
    let cookie = signed_in_as(&auth, "grace").await;
    let client = TestClient::new(Route::new().at(
        "/orders",
        who.with(ZitadelPoemSession::new(&auth).expect("session")),
    ));

    let answer = client.get("/orders").header(COOKIE, cookie).send().await;

    answer.assert_status(StatusCode::OK);
    answer.assert_text("grace").await;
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
    let client = TestClient::new(Route::new().at(
        "/orders",
        who.with(ZitadelPoemSession::new(&auth).expect("session")),
    ));

    let answer = client.get("/orders").header(COOKIE, cookie).send().await;

    answer.assert_status(StatusCode::OK);
    answer.assert_text("anonymous").await;
}

#[tokio::test]
async fn a_session_inside_a_guard_refuses_a_second_user_with_403() {
    let auth = web_auth(&now());
    let cookie = signed_in_as(&auth, "grace").await;
    let client = TestClient::new(
        Route::new().at(
            "/orders",
            caller
                .with(ZitadelPoemSession::new(&auth).expect("session"))
                .with(ZitadelPoemRequire::new(admits("ada"))),
        ),
    );

    let answer = client.get("/orders").header(COOKIE, cookie).send().await;

    answer.assert_status(StatusCode::FORBIDDEN);
}

#[tokio::test]
async fn a_session_inside_a_guard_keeps_the_guard_caller_without_a_cookie() {
    let auth = web_auth(&now());
    let client = TestClient::new(
        Route::new().at(
            "/orders",
            caller
                .with(ZitadelPoemSession::new(&auth).expect("session"))
                .with(ZitadelPoemRequire::new(admits("ada"))),
        ),
    );

    let answer = client.get("/orders").send().await;

    answer.assert_status(StatusCode::OK);
    answer.assert_text("ada").await;
}

#[tokio::test]
async fn a_session_inside_a_guard_keeps_the_guard_caller_with_the_same_user_cookie() {
    let auth = web_auth(&now());
    let cookie = signed_in_as(&auth, "ada").await;
    let client = TestClient::new(
        Route::new().at(
            "/orders",
            caller
                .with(ZitadelPoemSession::new(&auth).expect("session"))
                .with(ZitadelPoemRequire::new(admits("ada"))),
        ),
    );

    let answer = client.get("/orders").header(COOKIE, cookie).send().await;

    answer.assert_status(StatusCode::OK);
    answer.assert_text("ada").await;
}

#[tokio::test]
async fn a_session_outside_a_guard_refuses_a_second_user_with_403() {
    let auth = web_auth(&now());
    let cookie = signed_in_as(&auth, "grace").await;
    let client = TestClient::new(
        Route::new().at(
            "/orders",
            caller
                .with(ZitadelPoemRequire::new(admits("ada")))
                .with(ZitadelPoemSession::new(&auth).expect("session")),
        ),
    );

    let answer = client.get("/orders").header(COOKIE, cookie).send().await;

    answer.assert_status(StatusCode::FORBIDDEN);
}

#[tokio::test]
async fn a_session_outside_a_guard_keeps_the_guard_caller_without_a_cookie() {
    let auth = web_auth(&now());
    let client = TestClient::new(
        Route::new().at(
            "/orders",
            caller
                .with(ZitadelPoemRequire::new(admits("ada")))
                .with(ZitadelPoemSession::new(&auth).expect("session")),
        ),
    );

    let answer = client.get("/orders").send().await;

    answer.assert_status(StatusCode::OK);
    answer.assert_text("ada").await;
}
