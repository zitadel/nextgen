use std::sync::Arc;

use async_trait::async_trait;
use bytes::Bytes;
use http::{HeaderValue, StatusCode};
use serde_json::json;
use warp::Filter;
use warp::filters::BoxedFilter;
use warp::reply::Response;

use super::*;
use crate::dialect::{ZitadelDialect as _, ZitadelV5Dialect};
use crate::failure::ZitadelAuthError;
use crate::guard::{
    ZitadelGuard, ZitadelGuardRequest, ZitadelGuardResult, ZitadelProceed, ZitadelRefuse,
    ZitadelRejectGuard, from_fn,
};
use crate::warp::recover;

fn principal(sub: &str) -> crate::dialect::ZitadelPrincipal {
    let claims = json!({"sub": sub, "sid": "s"});
    let claims = claims.as_object().cloned().unwrap_or_default();
    ZitadelV5Dialect
        .principal(&claims.into())
        .expect("a principal")
}

fn route(guard: impl ZitadelGuard + 'static) -> BoxedFilter<(Response,)> {
    warp::path("private")
        .and(ZitadelWarpRequire::new(guard).filter())
        .map(|caller: ZitadelWarpPrincipal| caller.answer("ok"))
        .boxed()
}

fn app(guard: impl ZitadelGuard + 'static) -> BoxedFilter<(Response,)> {
    route(guard).recover(recover).unify().boxed()
}

fn found(sub: &'static str) -> impl ZitadelGuard {
    from_fn(move |_: ZitadelGuardRequest| async move {
        ZitadelGuardResult::Proceed(ZitadelProceed {
            principal: Some(principal(sub)),
            ..ZitadelProceed::default()
        })
    })
}

#[tokio::test]
async fn a_refusal_keeps_its_status_and_headers_and_an_empty_body() {
    let filter = app(ZitadelRejectGuard::new(Arc::new(ZitadelV5Dialect)));

    let answer = warp::test::request().path("/private").reply(&filter).await;

    assert_eq!(answer.status(), StatusCode::UNAUTHORIZED);
    assert!(
        answer
            .headers()
            .contains_key(http::header::WWW_AUTHENTICATE)
    );
    assert!(answer.body().is_empty());
}

#[tokio::test]
async fn a_caller_reaches_the_handler() {
    let filter = app(found("ada"));

    let answer = warp::test::request().path("/private").reply(&filter).await;

    assert_eq!(answer.status(), StatusCode::OK);
    assert_eq!(answer.body(), &Bytes::from_static(b"ok"));
}

#[tokio::test]
async fn a_refused_permission_is_forbidden() {
    let guard = from_fn(|_: ZitadelGuardRequest| async {
        ZitadelGuardResult::Refuse(ZitadelRefuse::from(ZitadelAuthError::permission_missing(
            Vec::new(),
        )))
    });
    let filter = app(guard);

    let answer = warp::test::request().path("/private").reply(&filter).await;

    assert_eq!(answer.status(), StatusCode::FORBIDDEN);
}

#[tokio::test]
async fn a_guard_without_a_caller_is_unauthorized() {
    let guard = from_fn(|_: ZitadelGuardRequest| async {
        ZitadelGuardResult::Proceed(ZitadelProceed::default())
    });
    let filter = app(guard);

    let answer = warp::test::request().path("/private").reply(&filter).await;

    assert_eq!(answer.status(), StatusCode::UNAUTHORIZED);
}

#[tokio::test]
async fn the_headers_and_cookies_of_the_guard_reach_the_client() {
    let guard = from_fn(|_: ZitadelGuardRequest| async {
        let mut headers = http::HeaderMap::new();
        headers.insert("x-proof", HeaderValue::from_static("1"));
        ZitadelGuardResult::Proceed(ZitadelProceed {
            principal: Some(principal("ada")),
            headers,
            cookies: vec![HeaderValue::from_static("renewed=1; Path=/")],
            ..ZitadelProceed::default()
        })
    });
    let filter = app(guard);

    let answer = warp::test::request().path("/private").reply(&filter).await;

    assert_eq!(answer.status(), StatusCode::OK);
    assert_eq!(answer.headers()["x-proof"], "1");
    assert!(
        answer.headers()["set-cookie"]
            .to_str()
            .unwrap()
            .starts_with("renewed=1")
    );
}

#[tokio::test]
async fn the_cookie_that_the_handler_wrote_wins_by_its_name() {
    let caller = ZitadelWarpPrincipal {
        principal: principal("ada"),
        headers: {
            let mut headers = http::HeaderMap::new();
            headers.append(
                http::header::SET_COOKIE,
                HeaderValue::from_static("renewed=guard; Path=/"),
            );
            headers
        },
    };

    let answer = caller.answer(warp::reply::with_header(
        "ok",
        "set-cookie",
        "renewed=handler; Path=/",
    ));

    let cookies: Vec<_> = answer.headers().get_all("set-cookie").iter().collect();
    assert_eq!(cookies.len(), 1);
    assert_eq!(cookies[0], "renewed=handler; Path=/");
}

#[tokio::test]
async fn a_path_that_no_route_matches_is_not_a_guard_refusal() {
    let filter = warp::path("private")
        .and(ZitadelWarpRequire::new(found("ada")).filter())
        .map(|_: ZitadelWarpPrincipal| "ok")
        .recover(recover);

    let answer = warp::test::request()
        .path("/elsewhere")
        .reply(&filter)
        .await;

    assert_eq!(answer.status(), StatusCode::NOT_FOUND);
}

struct Limited;

#[async_trait]
impl ZitadelGuard for Limited {
    async fn decide(&self, _: ZitadelGuardRequest) -> ZitadelGuardResult {
        ZitadelGuardResult::Proceed(ZitadelProceed::default())
    }

    fn body_limit(&self) -> usize {
        4
    }
}

#[tokio::test]
async fn a_body_over_the_limit_is_refused_before_the_guard_runs() {
    let filter = app(Limited);

    let answer = warp::test::request()
        .path("/private")
        .method("POST")
        .header("content-length", "10")
        .body("0123456789")
        .reply(&filter)
        .await;

    assert_eq!(answer.status(), StatusCode::PAYLOAD_TOO_LARGE);
}
