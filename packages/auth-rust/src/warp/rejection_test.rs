use http::{HeaderValue, StatusCode};

use super::*;

#[tokio::test]
async fn recover_writes_the_status_and_headers_of_the_guard() {
    let mut answer = http::Response::new(Bytes::new());
    *answer.status_mut() = StatusCode::FORBIDDEN;
    answer
        .headers_mut()
        .insert("x-reason", HeaderValue::from_static("role"));
    let rejection = warp::reject::custom(ZitadelWarpRejection::new(answer));

    let written = recover(rejection).await.expect("the answer of the guard");

    assert_eq!(written.status(), StatusCode::FORBIDDEN);
    assert_eq!(written.headers()["x-reason"], "role");
}

#[tokio::test]
async fn recover_passes_on_a_rejection_of_another_kind() {
    let passed = recover(warp::reject::not_found()).await;

    assert!(passed.is_err());
}
