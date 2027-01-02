use super::*;

#[tokio::test]
async fn a_request_without_a_guard_is_refused() {
    let mut parts = http::Request::new(()).into_parts().0;
    let result = ZitadelAxumUserSession::from_request_parts(&mut parts, &()).await;
    let status = result.err().map(|r| r.status());
    assert_eq!(status, Some(http::StatusCode::UNAUTHORIZED));
}
