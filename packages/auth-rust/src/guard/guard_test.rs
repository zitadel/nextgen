use super::*;
use crate::dialect::{ZitadelPrincipalKind, ZitadelV5Dialect};
use crate::failure::Result;
use crate::guard::{ZitadelRejectGuard, from_fn};
use http_body_util::BodyExt as _;
use tower_layer::Layer;
use tower_service::Service;

#[derive(Clone)]
struct Passed;

impl Service<http::Request<ZitadelBody>> for Passed {
    type Response = http::Response<ZitadelBody>;
    type Error = Infallible;
    type Future = std::future::Ready<std::result::Result<Self::Response, Infallible>>;
    fn poll_ready(&mut self, _: &mut Context<'_>) -> Poll<std::result::Result<(), Infallible>> {
        Poll::Ready(Ok(()))
    }
    fn call(&mut self, _: http::Request<ZitadelBody>) -> Self::Future {
        let mut response = http::Response::new(ZitadelBody::empty());
        *response.status_mut() = StatusCode::NON_AUTHORITATIVE_INFORMATION;
        std::future::ready(Ok(response))
    }
}

async fn serve(guard: impl ZitadelGuard + 'static) -> http::Response<ZitadelBody> {
    let mut service = guard.into_layer().layer(Passed);
    service
        .call(http::Request::new(ZitadelBody::empty()))
        .await
        .unwrap()
}

fn refusal(status: StatusCode, problem: bool) -> ZitadelRefuse {
    let mut refuse = ZitadelRefuse::from(ZitadelAuthError::permission_missing(Vec::new()));
    refuse.status = status;
    refuse.headers.insert("x-a", HeaderValue::from_static("b"));
    if problem {
        refuse = refuse.with_problem();
    }
    refuse
}

/// A guard that always refuses in this way.
fn refuses(status: StatusCode, problem: bool) -> impl ZitadelGuard + 'static {
    from_fn(move |_| async move { ZitadelGuardResult::Refuse(refusal(status, problem)) })
}

async fn answered(status: StatusCode, problem: bool, want: u16) {
    let response = serve(refuses(status, problem)).await;
    assert_eq!(response.status(), want);
    assert_eq!(response.headers()["x-a"], "b");
}
mod results {
    use super::*;

    #[tokio::test]
    async fn proceed() {
        let proceed = from_fn(|_| async { ZitadelGuardResult::Proceed(ZitadelProceed::default()) });
        assert_eq!(serve(proceed).await.status(), 203);
    }

    #[tokio::test]
    async fn refuse() {
        answered(StatusCode::FORBIDDEN, false, 403).await;
    }

    #[tokio::test]
    async fn a_success_status_is_no_refusal() {
        answered(StatusCode::OK, false, 500).await;
    }

    #[tokio::test]
    async fn problem() {
        answered(StatusCode::CONFLICT, true, 409).await;
    }
}

fn read(values: &[&str], uri: &str) -> Result<Option<String>> {
    let mut request = http::Request::new(());
    *request.uri_mut() = uri.parse().unwrap();
    for value in values {
        request
            .headers_mut()
            .append(http::header::AUTHORIZATION, value.parse().unwrap());
    }
    let found = crate::resource::bearer_token(&request.into_parts().0)?;
    Ok(found.map(|token| token.reveal().to_owned()))
}

fn refuses_to_read(values: &[&str], uri: &str) {
    assert!(read(values, uri).is_err());
}
mod bearer_token {
    use super::*;

    #[test]
    fn without_a_header() {
        assert_eq!(read(&[], "/").unwrap(), None);
    }

    #[test]
    fn any_case_of_the_scheme() {
        let got = read(&["bearer abc"], "/").unwrap();
        assert_eq!(got.as_deref(), Some("abc"));
    }

    #[test]
    fn another_scheme() {
        assert_eq!(read(&["Basic abc"], "/").unwrap(), None);
    }

    #[test]
    fn a_scheme_and_a_space() {
        refuses_to_read(&["Bearer "], "/");
    }

    #[test]
    fn a_scheme_only() {
        refuses_to_read(&["Bearer"], "/");
    }

    #[test]
    fn a_space_in_the_token() {
        refuses_to_read(&["Bearer a b"], "/");
    }

    #[test]
    fn a_comma_in_the_token() {
        refuses_to_read(&["Bearer a,b"], "/");
    }

    #[test]
    fn two_headers() {
        refuses_to_read(&["Bearer a", "Bearer b"], "/");
    }

    #[test]
    fn a_token_in_the_query() {
        refuses_to_read(&["Bearer a"], "/?access_token=x");
    }
}

fn reject() -> ZitadelRejectGuard {
    ZitadelRejectGuard::new(Arc::new(ZitadelV5Dialect))
}

fn refuses_the_callers(callers: Vec<ZitadelPrincipalKind>) {
    let code = reject().callers(callers).err().map(|e| e.code().as_str());
    assert_eq!(code, Some("config_invalid"));
}
mod reject_configuration {
    use super::*;

    #[test]
    fn a_service_without_expectation() {
        refuses_the_callers(vec![ZitadelPrincipalKind::Service]);
    }

    #[test]
    fn no_callers() {
        refuses_the_callers(Vec::new());
    }

    #[tokio::test]
    async fn challenges_for_a_bearer_token() {
        let response = serve(reject()).await;
        assert_eq!(response.status(), 401);
        assert_eq!(response.headers()["www-authenticate"], "Bearer");
    }
}

#[tokio::test]
async fn a_refusal_has_no_body_without_problem_details() {
    let response = refusal(StatusCode::FORBIDDEN, false).into_response();
    assert_eq!(response.status(), 403);
    let body = response.into_body().collect().await.unwrap().to_bytes();
    assert!(body.is_empty(), "{body:?}");
}
