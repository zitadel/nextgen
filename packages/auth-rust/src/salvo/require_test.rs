use std::sync::Arc;
use std::sync::atomic::{AtomicUsize, Ordering};

use crate::salvo::ZitadelSalvoDepotExt as _;
use http::header::SET_COOKIE;
use http::{HeaderValue, StatusCode};
use salvo::catcher::Catcher;
use salvo::http::ReqBody;
use salvo::http::errors::StatusError;
use salvo::test::{ResponseExt, TestClient};
use salvo::{Depot, FlowCtrl, Handler, Request, Response, Router, Service, async_trait, handler};
use serde_json::json;

use super::*;
use crate::dialect::{ZitadelDialect as _, ZitadelPrincipal, ZitadelV5Dialect};
use crate::failure::ZitadelAuthError;
use crate::guard::{
    ZitadelAllGuards, ZitadelGuard, ZitadelGuardRequest, ZitadelGuardResult,
    ZitadelPermissionGuard, ZitadelProceed, ZitadelRefuse, from_fn,
};
use crate::testkit::callers::{named_caller, role_guard, scope_guard};

fn principal(sub: &str) -> ZitadelPrincipal {
    let claims = json!({"sub": sub, "sid": "s"});
    let claims = claims.as_object().cloned().unwrap_or_default();
    ZitadelV5Dialect
        .principal(&claims.into())
        .expect("a principal")
}

fn approve(sub: &str) -> ZitadelGuardResult {
    ZitadelGuardResult::Proceed(ZitadelProceed {
        principal: Some(principal(sub)),
        ..ZitadelProceed::default()
    })
}

/// Admits the caller of the `x-sub` header, and refuses a caller without one.
fn by_sub() -> impl ZitadelGuard {
    from_fn(|request: ZitadelGuardRequest| async move {
        match request
            .parts
            .headers
            .get("x-sub")
            .and_then(|v| v.to_str().ok())
        {
            Some(sub) => approve(sub),
            None => ZitadelGuardResult::refuse(ZitadelAuthError::login_required(None)),
        }
    })
}

/// Admits the caller of the `x-sub` header with the role `admin` in `x-role`.
fn by_role() -> impl ZitadelGuard {
    from_fn(|request: ZitadelGuardRequest| async move {
        let Some(sub) = request
            .parts
            .headers
            .get("x-sub")
            .and_then(|v| v.to_str().ok())
        else {
            return ZitadelGuardResult::refuse(ZitadelAuthError::login_required(None));
        };
        match request
            .parts
            .headers
            .get("x-role")
            .and_then(|v| v.to_str().ok())
        {
            Some("admin") => approve(sub),
            _ => ZitadelGuardResult::refuse(ZitadelAuthError::permission_missing(vec![
                "admin".to_owned(),
            ])),
        }
    })
}

/// Admits `sub` whatever the request says.
fn fixed(sub: &'static str) -> impl ZitadelGuard {
    from_fn(move |_: ZitadelGuardRequest| async move { approve(sub) })
}

/// Admits `ada` when the path of the request is `/api/private`.
fn by_full_path() -> impl ZitadelGuard {
    from_fn(|request: ZitadelGuardRequest| async move {
        if request.parts.uri.path() == "/api/private" {
            approve("ada")
        } else {
            ZitadelGuardResult::refuse(ZitadelAuthError::login_required(None))
        }
    })
}

/// A guard that reads a body up to `limit` bytes and admits `ada`.
struct Reads(usize);

#[async_trait::async_trait]
impl ZitadelGuard for Reads {
    async fn decide(&self, _: ZitadelGuardRequest) -> ZitadelGuardResult {
        approve("ada")
    }

    fn body_limit(&self) -> usize {
        self.0
    }
}

/// Admits `ada`, and renews the session cookie.
fn renewing() -> impl ZitadelGuard {
    from_fn(|_: ZitadelGuardRequest| async move {
        let mut headers = http::HeaderMap::new();
        headers.insert(SET_COOKIE, HeaderValue::from_static("renewed=1; Path=/"));
        ZitadelGuardResult::Proceed(ZitadelProceed {
            principal: Some(principal("ada")),
            headers,
            ..ZitadelProceed::default()
        })
    })
}

/// A handler that counts the requests it handles and answers with the body it was sent.
struct Counting(Arc<AtomicUsize>);

#[async_trait]
impl Handler for Counting {
    async fn handle(
        &self,
        req: &mut Request,
        _depot: &mut Depot,
        res: &mut Response,
        _ctrl: &mut FlowCtrl,
    ) {
        self.0.fetch_add(1, Ordering::SeqCst);
        let body = req.payload().await.cloned().unwrap_or_default();
        res.body(body);
    }
}

#[handler]
fn who(depot: &mut Depot) -> Result<String, StatusError> {
    let caller = depot.zitadel_principal()?;
    Ok(caller.principal().id().to_string())
}

fn service(guard: impl ZitadelGuard + 'static, hits: &Arc<AtomicUsize>) -> Service {
    Service::new(
        Router::with_path("private")
            .hoop(ZitadelSalvoRequire::new(guard))
            .goal(Counting(Arc::clone(hits))),
    )
}

#[tokio::test]
async fn an_anonymous_request_is_refused_with_401() {
    let hits = Arc::new(AtomicUsize::new(0));
    let service = service(by_role(), &hits);

    let answer = TestClient::get("http://127.0.0.1/private")
        .send(&service)
        .await;

    assert_eq!(answer.status_code, Some(StatusCode::UNAUTHORIZED));
    assert_eq!(hits.load(Ordering::SeqCst), 0);
}

#[tokio::test]
async fn a_caller_without_the_role_is_refused_with_403() {
    let hits = Arc::new(AtomicUsize::new(0));
    let service = service(by_role(), &hits);

    let answer = TestClient::get("http://127.0.0.1/private")
        .add_header("x-sub", "ada", true)
        .add_header("x-role", "user", true)
        .send(&service)
        .await;

    assert_eq!(answer.status_code, Some(StatusCode::FORBIDDEN));
    assert_eq!(hits.load(Ordering::SeqCst), 0);
}

#[tokio::test]
async fn a_caller_with_the_role_reaches_the_handler_with_the_principal() {
    let service = Service::new(
        Router::with_path("who")
            .hoop(ZitadelSalvoRequire::new(by_role()))
            .goal(who),
    );

    let mut answer = TestClient::get("http://127.0.0.1/who")
        .add_header("x-sub", "ada", true)
        .add_header("x-role", "admin", true)
        .send(&service)
        .await;

    assert_eq!(answer.status_code, Some(StatusCode::OK));
    assert_eq!(answer.take_string().await.unwrap_or_default(), "ada");
}

#[tokio::test]
async fn a_body_over_the_limit_is_refused_with_413_before_the_handler() {
    let hits = Arc::new(AtomicUsize::new(0));
    let service = service(Reads(4), &hits);

    let answer = TestClient::post("http://127.0.0.1/private")
        .body(ReqBody::from("more than four bytes"))
        .send(&service)
        .await;

    assert_eq!(answer.status_code, Some(StatusCode::PAYLOAD_TOO_LARGE));
    assert_eq!(hits.load(Ordering::SeqCst), 0);
}

#[tokio::test]
async fn an_anonymous_oversized_body_is_refused_with_401_and_never_read() {
    let hits = Arc::new(AtomicUsize::new(0));
    let service = service(by_role(), &hits);

    let answer = TestClient::post("http://127.0.0.1/private")
        .body(ReqBody::from(vec![b'x'; 2 * 1024 * 1024]))
        .send(&service)
        .await;

    assert_eq!(answer.status_code, Some(StatusCode::UNAUTHORIZED));
    assert_eq!(hits.load(Ordering::SeqCst), 0);
}

#[tokio::test]
async fn the_handler_reads_the_body_that_the_guard_read() {
    let hits = Arc::new(AtomicUsize::new(0));
    let service = service(Reads(1024), &hits);

    let mut answer = TestClient::post("http://127.0.0.1/private")
        .body(ReqBody::from("ping"))
        .send(&service)
        .await;

    assert_eq!(answer.status_code, Some(StatusCode::OK));
    assert_eq!(answer.take_string().await.unwrap_or_default(), "ping");
}

#[tokio::test]
async fn a_guard_that_is_stacked_with_a_refusing_guard_stays_closed() {
    let hits = Arc::new(AtomicUsize::new(0));
    let service = Service::new(
        Router::with_path("private")
            .hoop(ZitadelSalvoRequire::new(by_role()))
            .hoop(ZitadelSalvoRequire::new(fixed("ada")))
            .goal(Counting(Arc::clone(&hits))),
    );

    let answer = TestClient::get("http://127.0.0.1/private")
        .add_header("x-sub", "ada", true)
        .add_header("x-role", "user", true)
        .send(&service)
        .await;

    assert_eq!(answer.status_code, Some(StatusCode::FORBIDDEN));
    assert_eq!(hits.load(Ordering::SeqCst), 0);
}

#[tokio::test]
async fn stacked_guards_refuse_a_second_caller() {
    let hits = Arc::new(AtomicUsize::new(0));
    let service = Service::new(
        Router::with_path("private")
            .hoop(ZitadelSalvoRequire::new(by_sub()))
            .hoop(ZitadelSalvoRequire::new(fixed("bob")))
            .goal(Counting(Arc::clone(&hits))),
    );

    let answer = TestClient::get("http://127.0.0.1/private")
        .add_header("x-sub", "ada", true)
        .send(&service)
        .await;

    assert_ne!(answer.status_code, Some(StatusCode::OK));
    assert_eq!(hits.load(Ordering::SeqCst), 0);
}

#[tokio::test]
async fn stacked_guards_admit_the_same_caller() {
    let hits = Arc::new(AtomicUsize::new(0));
    let service = Service::new(
        Router::with_path("private")
            .hoop(ZitadelSalvoRequire::new(fixed("ada")))
            .hoop(ZitadelSalvoRequire::new(by_sub()))
            .goal(Counting(Arc::clone(&hits))),
    );

    let answer = TestClient::get("http://127.0.0.1/private")
        .add_header("x-sub", "ada", true)
        .send(&service)
        .await;

    assert_eq!(answer.status_code, Some(StatusCode::OK));
    assert_eq!(hits.load(Ordering::SeqCst), 1);
}

#[handler]
fn fails(res: &mut Response) {
    res.status_code(StatusCode::INTERNAL_SERVER_ERROR);
}

#[tokio::test]
async fn the_guard_cookies_reach_the_answer_of_a_failing_handler() {
    let service = Service::new(
        Router::with_path("private")
            .hoop(ZitadelSalvoRequire::new(renewing()))
            .goal(fails),
    );

    let answer = TestClient::get("http://127.0.0.1/private")
        .send(&service)
        .await;

    assert_eq!(answer.status_code, Some(StatusCode::INTERNAL_SERVER_ERROR));
    assert!(
        answer
            .headers()
            .get_all(SET_COOKIE)
            .iter()
            .any(|cookie| cookie.to_str().is_ok_and(|c| c.starts_with("renewed=1")))
    );
}

#[tokio::test]
async fn the_guard_sees_the_full_path_of_a_nested_route() {
    let hits = Arc::new(AtomicUsize::new(0));
    let service = Service::new(
        Router::new().push(
            Router::with_path("api").push(
                Router::with_path("private")
                    .hoop(ZitadelSalvoRequire::new(by_full_path()))
                    .goal(Counting(Arc::clone(&hits))),
            ),
        ),
    );

    let answer = TestClient::get("http://127.0.0.1/api/private")
        .send(&service)
        .await;

    assert_eq!(answer.status_code, Some(StatusCode::OK));
    assert_eq!(hits.load(Ordering::SeqCst), 1);
}

#[handler]
async fn size(req: &mut Request) -> String {
    req.take_body()
        .collect()
        .await
        .map_or(0, |collected| collected.to_bytes().len())
        .to_string()
}

#[tokio::test]
async fn a_guard_without_a_body_limit_streams_the_body_to_the_handler_untouched() {
    let service = Service::new(
        Router::with_path("size")
            .hoop(ZitadelSalvoRequire::new(Reads(0)))
            .goal(size),
    );

    let mut answer = TestClient::post("http://127.0.0.1/size")
        .body(ReqBody::from(vec![b'x'; 2 * 1024 * 1024]))
        .send(&service)
        .await;

    assert_eq!(answer.status_code, Some(StatusCode::OK));
    assert_eq!(answer.take_string().await.unwrap_or_default(), "2097152");
}

#[tokio::test]
async fn a_guard_that_proceeds_without_a_principal_refuses_before_the_handler() {
    let hits = Arc::new(AtomicUsize::new(0));
    let guard = from_fn(|_: ZitadelGuardRequest| async {
        ZitadelGuardResult::Proceed(ZitadelProceed::default())
    });

    let answer = TestClient::get("http://127.0.0.1/private")
        .send(&service(guard, &hits))
        .await;

    assert_eq!(answer.status_code, Some(StatusCode::UNAUTHORIZED));
    assert_eq!(hits.load(Ordering::SeqCst), 0);
}

#[tokio::test]
async fn a_host_that_is_not_an_authority_is_refused_with_400_before_the_handler() {
    let hits = Arc::new(AtomicUsize::new(0));

    let answer = TestClient::get("http://127.0.0.1/private")
        .add_header("host", "not an authority", true)
        .send(&service(fixed("ada"), &hits))
        .await;

    assert_eq!(answer.status_code, Some(StatusCode::BAD_REQUEST));
    assert_eq!(hits.load(Ordering::SeqCst), 0);
}

/// Decides by the `x-case` header, as the checks of a role or a scope do.
fn by_case() -> impl ZitadelGuard {
    from_fn(|request: ZitadelGuardRequest| async move {
        let case = request
            .parts
            .headers
            .get("x-case")
            .and_then(|v| v.to_str().ok())
            .unwrap_or_default()
            .to_owned();
        match case.as_str() {
            "bad-token" => ZitadelGuardResult::refuse(ZitadelAuthError::token_invalid(
                "the token is not valid",
            )),
            "wrong-role" => {
                let mut refuse =
                    ZitadelRefuse::from(ZitadelAuthError::permission_missing(Vec::new()));
                refuse
                    .headers
                    .append(SET_COOKIE, HeaderValue::from_static("probe=1; Path=/"));
                ZitadelGuardResult::Refuse(refuse)
            }
            "missing-scope" => {
                ZitadelGuardResult::refuse(ZitadelAuthError::permission_missing(vec![
                    "read".to_owned(),
                ]))
            }
            "right-role" => approve("ada"),
            _ => ZitadelGuardResult::refuse(ZitadelAuthError::login_required(None)),
        }
    })
}

/// The application's catcher: it marks the answer and writes the body of the error.
#[handler]
fn catch(res: &mut Response) {
    res.headers_mut()
        .insert("x-handled", HeaderValue::from_static("yes"));
    res.render("caught");
}

#[handler]
fn private_goal() -> &'static str {
    "ok"
}

/// The route of `by_case` behind a catcher, as an application has it.
fn cased_service() -> Service {
    Service::new(
        Router::with_path("private")
            .hoop(ZitadelSalvoRequire::new(by_case()))
            .get(private_goal),
    )
    .catcher(Catcher::default().hoop(catch))
}

async fn answer(case: &str) -> salvo::Response {
    TestClient::get("http://127.0.0.1/private")
        .add_header("x-case", case, true)
        .send(&cased_service())
        .await
}

#[tokio::test]
async fn anonymous_is_refused_with_its_challenge() {
    let answer = answer("anonymous").await;
    assert_eq!(answer.status_code, Some(StatusCode::UNAUTHORIZED));
    assert!(answer.headers().contains_key("www-authenticate"));
}

#[tokio::test]
async fn bad_token_is_refused_with_invalid_token() {
    let answer = answer("bad-token").await;
    assert_eq!(answer.status_code, Some(StatusCode::UNAUTHORIZED));
    let challenge = answer
        .headers()
        .get("www-authenticate")
        .and_then(|v| v.to_str().ok());
    assert!(challenge.is_some_and(|c| c.contains("invalid_token")));
}

#[tokio::test]
async fn wrong_role_is_forbidden() {
    let answer = answer("wrong-role").await;
    assert_eq!(answer.status_code, Some(StatusCode::FORBIDDEN));
}

#[tokio::test]
async fn missing_scope_is_forbidden() {
    let answer = answer("missing-scope").await;
    assert_eq!(answer.status_code, Some(StatusCode::FORBIDDEN));
}

#[tokio::test]
async fn right_role_reaches_the_handler() {
    let mut answer = answer("right-role").await;
    assert_eq!(answer.status_code, Some(StatusCode::OK));
    assert!(!answer.headers().contains_key("x-handled"));
    assert_eq!(answer.take_string().await.unwrap_or_default(), "ok");
}

#[tokio::test]
async fn a_refusal_keeps_its_headers_through_the_catcher() {
    let mut answer = answer("wrong-role").await;
    assert_eq!(answer.status_code, Some(StatusCode::FORBIDDEN));
    assert_eq!(
        answer
            .headers()
            .get("x-handled")
            .and_then(|v| v.to_str().ok()),
        Some("yes")
    );
    let cookie = answer
        .headers()
        .get(SET_COOKIE)
        .and_then(|v| v.to_str().ok());
    assert!(cookie.is_some_and(|c| c.starts_with("probe=1")));
    assert_eq!(answer.take_string().await.unwrap_or_default(), "caught");
}

fn gated(second: ZitadelPermissionGuard) -> ZitadelAllGuards {
    ZitadelAllGuards::new([
        Arc::new(named_caller()) as Arc<dyn ZitadelGuard>,
        Arc::new(second),
    ])
    .expect("guards")
}

async fn salvo_status(guard: ZitadelAllGuards, user: Option<&str>) -> Option<StatusCode> {
    let service = Service::new(
        Router::with_path("gated")
            .hoop(ZitadelSalvoRequire::new(guard))
            .get(private_goal),
    );
    let mut request = TestClient::get("http://127.0.0.1/gated");
    if let Some(user) = user {
        request = request.add_header("x-user", user, true);
    }
    request.send(&service).await.status_code
}

#[tokio::test]
async fn an_anonymous_caller_is_refused_before_the_role_check() {
    assert_eq!(
        salvo_status(gated(role_guard("admin")), None).await,
        Some(StatusCode::UNAUTHORIZED)
    );
}

#[tokio::test]
async fn a_caller_without_the_role_is_forbidden() {
    assert_eq!(
        salvo_status(gated(role_guard("admin")), Some("reader")).await,
        Some(StatusCode::FORBIDDEN)
    );
}

#[tokio::test]
async fn a_caller_with_the_role_reaches_the_handler() {
    assert_eq!(
        salvo_status(gated(role_guard("admin")), Some("admin")).await,
        Some(StatusCode::OK)
    );
}

#[tokio::test]
async fn a_caller_without_the_scope_is_forbidden() {
    assert_eq!(
        salvo_status(gated(scope_guard("orders:write")), Some("admin")).await,
        Some(StatusCode::FORBIDDEN)
    );
}

#[tokio::test]
async fn a_caller_with_the_scope_reaches_the_handler() {
    assert_eq!(
        salvo_status(gated(scope_guard("orders:read")), Some("admin")).await,
        Some(StatusCode::OK)
    );
}
