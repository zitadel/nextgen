use http::StatusCode;
use warp::Filter;
use warp::reply::Response;

use super::*;
use crate::testkit::ZitadelFixedClock;
use crate::testkit::web::web_auth;

fn app() -> warp::filters::BoxedFilter<(Response,)> {
    let auth = web_auth(&ZitadelFixedClock::at(1_000_000));
    routes(auth.routes().expect("routes"))
        .or(warp::any().map(|| Response::new("APPLICATION".into())))
        .unify()
        .boxed()
}

#[tokio::test]
async fn the_login_route_answers_under_the_base_path() {
    let answer = warp::test::request()
        .path("/auth/login")
        .reply(&app())
        .await;

    assert_eq!(answer.status(), StatusCode::FOUND);
}

#[tokio::test]
async fn a_path_outside_the_base_is_left_to_the_application() {
    let answer = warp::test::request().path("/login").reply(&app()).await;

    assert!(String::from_utf8_lossy(answer.body()).contains("APPLICATION"));
}

#[tokio::test]
async fn a_path_that_only_starts_like_the_base_is_left_to_the_application() {
    let answer = warp::test::request()
        .path("/authz/login")
        .reply(&app())
        .await;

    assert!(String::from_utf8_lossy(answer.body()).contains("APPLICATION"));
}
