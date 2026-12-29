use super::*;
use crate::dialect::{ZitadelPrincipalKind, ZitadelV5Dialect};
use crate::failure::Result;
use crate::guard::{ZitadelRejectGuard, from_fn};
use crate::proof::dpop::{self, Scheme};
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
    async fn writes_a_result_proceed() {
        let proceed = from_fn(|_| async { ZitadelGuardResult::Proceed(ZitadelProceed::default()) });
        assert_eq!(serve(proceed).await.status(), 203);
    }

    #[tokio::test]
    async fn writes_a_result_refuse() {
        answered(StatusCode::FORBIDDEN, false, 403).await;
    }

    #[tokio::test]
    async fn writes_a_result_success() {
        answered(StatusCode::OK, false, 500).await;
    }

    #[tokio::test]
    async fn writes_a_result_problem() {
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
    match dpop::token(&request.into_parts().0) {
        Ok(Some((Scheme::Bearer, token))) => Ok(Some(token.reveal().to_owned())),
        Ok(_) => Ok(None),
        Err(unreadable) => Err(unreadable.error),
    }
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
    fn reads_the_token_of_a_lower_case_scheme() {
        let got = read(&["bearer abc"], "/").unwrap();
        assert_eq!(got.as_deref(), Some("abc"));
    }

    #[test]
    fn ignores_another_scheme() {
        assert_eq!(read(&["Basic abc"], "/").unwrap(), None);
    }

    #[test]
    fn a_scheme_and_a_space() {
        refuses_to_read(&["Bearer "], "/");
    }

    #[test]
    fn refuses_the_header_bearer() {
        refuses_to_read(&["Bearer"], "/");
    }

    #[test]
    fn refuses_the_header_bearer_with_a_space() {
        refuses_to_read(&["Bearer a b"], "/");
    }

    #[test]
    fn refuses_the_header_with_a_comma() {
        refuses_to_read(&["Bearer a,b"], "/");
    }

    #[test]
    fn two_headers() {
        refuses_to_read(&["Bearer a", "Bearer b"], "/");
    }

    #[test]
    fn refuses_a_token_in_the_query() {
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
    fn refuses_to_build_for_services_without_an_expectation() {
        refuses_the_callers(vec![ZitadelPrincipalKind::Service]);
    }

    #[test]
    fn refuses_to_build_with_no_callers() {
        refuses_the_callers(Vec::new());
    }

    #[test]
    fn refuses_to_build_an_expectation_without_audiences() {
        let refused = crate::dialect::ZitadelExpectation::new(
            "https://i.example".parse().unwrap(),
            Vec::new(),
        );
        assert_eq!(
            refused.err().map(|e| e.code()),
            Some(ZitadelErrorCode::ConfigInvalid)
        );
    }

    #[tokio::test]
    async fn challenges_a_caller_without_a_verifier() {
        let response = serve(reject()).await;
        assert_eq!(response.status(), 401);
        assert_eq!(response.headers()["www-authenticate"], "Bearer");
    }
}

#[tokio::test]
async fn writes_an_empty_403() {
    let response = refusal(StatusCode::FORBIDDEN, false).into_response();
    assert_eq!(response.status(), 403);
    let body = response.into_body().collect().await.unwrap().to_bytes();
    assert!(body.is_empty(), "{body:?}");
}

#[test]
fn leaves_a_token_of_the_dpop_scheme_alone() {
    assert_eq!(read(&["DPoP at"], "/").unwrap(), None);
}

#[tokio::test]
async fn adds_them_to_the_answer_of_the_handler() {
    let adds = from_fn(|_| async {
        let mut proceed = ZitadelProceed::default();
        proceed
            .headers
            .insert("dpop-nonce", HeaderValue::from_static("n"));
        ZitadelGuardResult::Proceed(proceed)
    });
    let response = serve(adds).await;
    assert_eq!(response.status(), 203);
    assert_eq!(response.headers()["dpop-nonce"], "n");
}

/// The cookie of each answer of a guard to a request for this host.
async fn cookies_for(host: &str) -> [String; 3] {
    let cookie = || vec![HeaderValue::from_static("a=1; Path=/")];
    let mut out = Vec::new();
    for answer in 0..3 {
        let guard = from_fn(move |_| async move {
            match answer {
                0 => ZitadelGuardResult::Proceed(ZitadelProceed {
                    cookies: cookie(),
                    ..ZitadelProceed::default()
                }),
                1 => ZitadelGuardResult::Redirect(crate::login::ZitadelRedirect {
                    location: "/".parse().unwrap(),
                    cookies: cookie(),
                }),
                _ => refused(refusal(StatusCode::FORBIDDEN, false), cookie()),
            }
        });
        let request = http::Request::get("/")
            .header(http::header::HOST, host)
            .body(ZitadelBody::empty())
            .unwrap();
        let mut service = guard.into_layer().layer(Passed);
        let response = service.call(request).await.unwrap();
        let set = &response.headers()[http::header::SET_COOKIE];
        out.push(set.to_str().unwrap().to_owned());
    }
    out.try_into().unwrap()
}

#[tokio::test]
async fn cookies_are_secure_except_on_the_own_machine() {
    for (host, secure) in [
        ("app.example.com", true),
        ("localhost.evil.example", true),
        ("10.0.0.2:8080", true),
        ("localhost:3000", false),
        ("127.0.0.1", false),
        ("[::1]:8080", false),
        ("app.localhost", false),
    ] {
        for cookie in cookies_for(host).await {
            assert_eq!(cookie.ends_with("; Secure"), secure, "{host}: {cookie}");
        }
    }
}

#[tokio::test]
async fn does_not_add_the_attribute_twice() {
    let marked = from_fn(|_| async {
        ZitadelGuardResult::Proceed(ZitadelProceed {
            cookies: vec![HeaderValue::from_static("a=1; Path=/; Secure")],
            ..ZitadelProceed::default()
        })
    });
    let request = http::Request::get("/")
        .header(http::header::HOST, "app.example.com")
        .body(ZitadelBody::empty())
        .unwrap();
    let mut service = marked.into_layer().layer(Passed);
    let response = service.call(request).await.unwrap();
    let cookies: Vec<&str> = response
        .headers()
        .get_all(http::header::SET_COOKIE)
        .iter()
        .map(|value| value.to_str().unwrap())
        .collect();
    assert_eq!(cookies, ["a=1; Path=/; Secure"]);
}

#[derive(Clone, Default)]
struct Lines(Arc<std::sync::Mutex<Vec<String>>>);

struct Fields<'a>(&'a mut String);

impl tracing::field::Visit for Fields<'_> {
    fn record_debug(&mut self, field: &tracing::field::Field, value: &dyn std::fmt::Debug) {
        let _ = std::fmt::Write::write_fmt(self.0, format_args!(" {}={value:?}", field.name()));
    }
}

impl tracing::Subscriber for Lines {
    fn enabled(&self, _: &tracing::Metadata<'_>) -> bool {
        true
    }
    fn new_span(&self, _: &tracing::span::Attributes<'_>) -> tracing::span::Id {
        tracing::span::Id::from_u64(1)
    }
    fn record(&self, _: &tracing::span::Id, _: &tracing::span::Record<'_>) {}
    fn record_follows_from(&self, _: &tracing::span::Id, _: &tracing::span::Id) {}
    fn event(&self, event: &tracing::Event<'_>) {
        let mut line = String::new();
        event.record(&mut Fields(&mut line));
        self.0.lock().unwrap().push(line);
    }
    fn enter(&self, _: &tracing::span::Id) {}
    fn exit(&self, _: &tracing::span::Id) {}
}

mod refusal_log {
    use super::*;

    #[tokio::test]
    async fn a_refusal_writes_one_line_with_its_reason() {
        let lines = Lines::default();
        // With two dispatchers, a thread without one cannot turn an event off for this thread.
        let _second = tracing::Dispatch::new(Lines::default());
        let subscriber = tracing::subscriber::set_default(lines.clone());
        serve(refuses(StatusCode::FORBIDDEN, false)).await;
        drop(subscriber);
        let written = lines.0.lock().unwrap().clone();
        assert_eq!(written.len(), 1, "{written:?}");
        assert!(written[0].contains("permission_missing"), "{written:?}");
        assert!(written[0].contains("403"), "{written:?}");
    }

    #[tokio::test]
    async fn a_refusal_writes_no_token() {
        let lines = Lines::default();
        let _second = tracing::Dispatch::new(Lines::default());
        let subscriber = tracing::subscriber::set_default(lines.clone());
        let request = http::Request::get("/")
            .header(http::header::AUTHORIZATION, "Bearer secret-token")
            .body(ZitadelBody::empty())
            .unwrap();
        let mut service = reject().into_layer().layer(Passed);
        service.call(request).await.unwrap();
        drop(subscriber);
        let written = lines.0.lock().unwrap().clone();
        assert_eq!(written.len(), 1, "{written:?}");
        assert!(!written[0].contains("secret-token"), "{written:?}");
    }
}
