use std::sync::Arc;
use std::sync::atomic::{AtomicUsize, Ordering};

use http::header::SET_COOKIE;
use http::{HeaderValue, StatusCode};
use poem::endpoint::make;
use poem::listener::Listener;
use poem::test::TestClient;
use poem::{Endpoint, EndpointExt, Request, Response, Route, handler};
use serde_json::json;

use super::*;
use crate::dialect::{ZitadelDialect as _, ZitadelPrincipal, ZitadelV5Dialect};
use crate::failure::ZitadelAuthError;
use crate::guard::{
    ZitadelAllGuards, ZitadelGuard, ZitadelGuardRequest, ZitadelGuardResult,
    ZitadelPermissionGuard, ZitadelProceed, ZitadelRefuse, from_fn,
};
use crate::poem::{ZitadelPoemPrincipal, ZitadelPoemRefusal};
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

/// Admits `ada` when the path of the request is `/api/private`, which is the full path of the
/// request even when the route is nested.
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

#[handler]
#[allow(clippy::needless_pass_by_value)]
fn who(principal: ZitadelPoemPrincipal) -> String {
    principal.principal().id().to_string()
}

/// A route that counts the requests it handles and answers with the body it was sent.
fn counting(hits: Arc<AtomicUsize>) -> impl Endpoint<Output = String> {
    make(move |mut request: Request| {
        let hits = Arc::clone(&hits);
        async move {
            hits.fetch_add(1, Ordering::SeqCst);
            request.take_body().into_string().await.unwrap_or_default()
        }
    })
}

fn route(guard: impl ZitadelGuard + 'static, hits: &Arc<AtomicUsize>) -> Route {
    Route::new().at(
        "/private",
        counting(Arc::clone(hits)).with(ZitadelPoemRequire::new(guard)),
    )
}

#[tokio::test]
async fn an_anonymous_request_is_refused_with_401() {
    let hits = Arc::new(AtomicUsize::new(0));
    let client = TestClient::new(route(by_role(), &hits));

    let answer = client.get("/private").send().await;

    answer.assert_status(StatusCode::UNAUTHORIZED);
    assert_eq!(hits.load(Ordering::SeqCst), 0);
}

#[tokio::test]
async fn a_caller_without_the_role_is_refused_with_403() {
    let hits = Arc::new(AtomicUsize::new(0));
    let client = TestClient::new(route(by_role(), &hits));

    let answer = client
        .get("/private")
        .header("x-sub", "ada")
        .header("x-role", "user")
        .send()
        .await;

    answer.assert_status(StatusCode::FORBIDDEN);
    assert_eq!(hits.load(Ordering::SeqCst), 0);
}

#[tokio::test]
async fn a_caller_with_the_role_reaches_the_handler_with_the_principal() {
    let app = Route::new().at("/who", who.with(ZitadelPoemRequire::new(by_role())));
    let client = TestClient::new(app);

    let answer = client
        .get("/who")
        .header("x-sub", "ada")
        .header("x-role", "admin")
        .send()
        .await;

    answer.assert_status(StatusCode::OK);
    answer.assert_text("ada").await;
}

#[tokio::test]
async fn a_body_over_the_limit_is_refused_with_413_before_the_handler() {
    let hits = Arc::new(AtomicUsize::new(0));
    let client = TestClient::new(route(Reads(4), &hits));

    let answer = client
        .post("/private")
        .body("more than four bytes")
        .send()
        .await;

    answer.assert_status(StatusCode::PAYLOAD_TOO_LARGE);
    assert_eq!(hits.load(Ordering::SeqCst), 0);
}

#[tokio::test]
async fn an_anonymous_oversized_body_is_refused_with_401_and_never_read() {
    let hits = Arc::new(AtomicUsize::new(0));
    let client = TestClient::new(route(by_role(), &hits));

    let answer = client
        .post("/private")
        .body(vec![b'x'; 2 * 1024 * 1024])
        .send()
        .await;

    answer.assert_status(StatusCode::UNAUTHORIZED);
    assert_eq!(hits.load(Ordering::SeqCst), 0);
}

#[tokio::test]
async fn the_handler_reads_the_body_that_the_guard_read() {
    let hits = Arc::new(AtomicUsize::new(0));
    let client = TestClient::new(route(Reads(1024), &hits));

    let answer = client.post("/private").body("ping").send().await;

    answer.assert_status(StatusCode::OK);
    answer.assert_text("ping").await;
}

#[tokio::test]
async fn a_guard_that_is_stacked_with_a_refusing_guard_stays_closed() {
    let hits = Arc::new(AtomicUsize::new(0));
    let app = Route::new().at(
        "/private",
        counting(Arc::clone(&hits))
            .with(ZitadelPoemRequire::new(by_role()))
            .with(ZitadelPoemRequire::new(fixed("ada"))),
    );
    let client = TestClient::new(app);

    let answer = client
        .get("/private")
        .header("x-sub", "ada")
        .header("x-role", "user")
        .send()
        .await;

    answer.assert_status(StatusCode::FORBIDDEN);
    assert_eq!(hits.load(Ordering::SeqCst), 0);
}

#[tokio::test]
async fn stacked_guards_refuse_a_second_caller() {
    let hits = Arc::new(AtomicUsize::new(0));
    let app = Route::new().at(
        "/private",
        counting(Arc::clone(&hits))
            .with(ZitadelPoemRequire::new(by_sub()))
            .with(ZitadelPoemRequire::new(fixed("bob"))),
    );
    let client = TestClient::new(app);

    let answer = client.get("/private").header("x-sub", "ada").send().await;

    assert_ne!(answer.0.status(), StatusCode::OK);
    assert_eq!(hits.load(Ordering::SeqCst), 0);
}

#[tokio::test]
async fn stacked_guards_admit_the_same_caller() {
    let hits = Arc::new(AtomicUsize::new(0));
    let app = Route::new().at(
        "/private",
        counting(Arc::clone(&hits))
            .with(ZitadelPoemRequire::new(fixed("ada")))
            .with(ZitadelPoemRequire::new(by_sub())),
    );
    let client = TestClient::new(app);

    let answer = client.get("/private").header("x-sub", "ada").send().await;

    answer.assert_status(StatusCode::OK);
    assert_eq!(hits.load(Ordering::SeqCst), 1);
}

#[tokio::test]
async fn the_guard_cookies_reach_the_answer_of_a_failing_handler() {
    let app = Route::new().at(
        "/private",
        make(|_: Request| async move {
            Err::<String, _>(poem::Error::from_status(StatusCode::INTERNAL_SERVER_ERROR))
        })
        .with(ZitadelPoemRequire::new(renewing())),
    );
    let client = TestClient::new(app);

    let answer = client.get("/private").send().await;

    answer.assert_status(StatusCode::INTERNAL_SERVER_ERROR);
    assert!(
        answer
            .0
            .headers()
            .get_all(SET_COOKIE)
            .iter()
            .any(|cookie| cookie.to_str().is_ok_and(|c| c.starts_with("renewed=1")))
    );
}

#[tokio::test]
async fn the_guard_sees_the_full_path_of_a_nested_route() {
    let hits = Arc::new(AtomicUsize::new(0));
    let app = Route::new().nest(
        "/api",
        Route::new().at(
            "/private",
            counting(Arc::clone(&hits)).with(ZitadelPoemRequire::new(by_full_path())),
        ),
    );
    let acceptor = poem::listener::TcpListener::bind("127.0.0.1:0")
        .into_acceptor()
        .await
        .expect("a port to listen on");
    let address = poem::listener::Acceptor::local_addr(&acceptor)
        .remove(0)
        .as_socket_addr()
        .copied()
        .expect("a socket address");
    let server = tokio::spawn(poem::Server::new_with_acceptor(acceptor).run(app));

    let answer = reqwest::get(format!("http://{address}/api/private"))
        .await
        .expect("an answer");
    server.abort();

    assert_eq!(answer.status(), StatusCode::OK);
    assert_eq!(hits.load(Ordering::SeqCst), 1);
}

#[handler]
async fn size(body: Body) -> String {
    body.into_bytes()
        .await
        .map_or(0, |bytes| bytes.len())
        .to_string()
}

#[tokio::test]
async fn a_guard_without_a_body_limit_streams_the_body_to_the_handler_untouched() {
    let client =
        TestClient::new(Route::new().at("/size", size.with(ZitadelPoemRequire::new(Reads(0)))));
    let body = vec![b'x'; 2 * 1024 * 1024];

    let answer = client.post("/size").body(body).send().await;

    answer.assert_status(StatusCode::OK);
    answer.assert_text("2097152").await;
}

#[tokio::test]
async fn a_guard_that_proceeds_without_a_principal_refuses_before_the_handler() {
    let hits = Arc::new(AtomicUsize::new(0));
    let guard = from_fn(|_: ZitadelGuardRequest| async {
        ZitadelGuardResult::Proceed(ZitadelProceed::default())
    });
    let client = TestClient::new(route(guard, &hits));

    let answer = client.get("/private").send().await;

    answer.assert_status(StatusCode::UNAUTHORIZED);
    assert_eq!(hits.load(Ordering::SeqCst), 0);
}

#[tokio::test]
async fn a_host_that_is_not_an_authority_is_refused_with_400_before_the_handler() {
    let hits = Arc::new(AtomicUsize::new(0));
    let client = TestClient::new(route(fixed("ada"), &hits));

    let answer = client
        .get("/private")
        .header("host", "not an authority")
        .send()
        .await;

    answer.assert_status(StatusCode::BAD_REQUEST);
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

/// The application's own handling of a refusal: it adds a header and keeps the refusal's own.
async fn handled(refusal: ZitadelPoemRefusal) -> Response {
    let mut response = refusal.as_response();
    response
        .headers_mut()
        .insert("x-handled", HeaderValue::from_static("yes"));
    response
}

/// Asks the guarded route with one case, behind the `catch_error` of the application.
async fn answer(case: &str) -> poem::test::TestResponse {
    let hits = Arc::new(AtomicUsize::new(0));
    let app = Route::new().at(
        "/private",
        counting(Arc::clone(&hits))
            .with(ZitadelPoemRequire::new(by_case()))
            .catch_error(handled),
    );
    TestClient::new(app)
        .get("/private")
        .header("x-case", case)
        .send()
        .await
}

#[tokio::test]
async fn anonymous_is_refused_with_its_challenge() {
    let answer = answer("anonymous").await;
    answer.assert_status(StatusCode::UNAUTHORIZED);
    assert!(answer.0.headers().contains_key("www-authenticate"));
}

#[tokio::test]
async fn bad_token_is_refused_with_invalid_token() {
    let answer = answer("bad-token").await;
    answer.assert_status(StatusCode::UNAUTHORIZED);
    let challenge = answer
        .0
        .headers()
        .get("www-authenticate")
        .and_then(|v| v.to_str().ok());
    assert!(challenge.is_some_and(|c| c.contains("invalid_token")));
}

#[tokio::test]
async fn wrong_role_is_forbidden() {
    let answer = answer("wrong-role").await;
    answer.assert_status(StatusCode::FORBIDDEN);
}

#[tokio::test]
async fn missing_scope_is_forbidden() {
    let answer = answer("missing-scope").await;
    answer.assert_status(StatusCode::FORBIDDEN);
}

#[tokio::test]
async fn right_role_reaches_the_handler() {
    let answer = answer("right-role").await;
    answer.assert_status(StatusCode::OK);
    assert!(!answer.0.headers().contains_key("x-handled"));
}

#[tokio::test]
async fn a_refusal_keeps_its_headers_through_the_application_handler() {
    let answer = answer("wrong-role").await;
    answer.assert_status(StatusCode::FORBIDDEN);
    assert_eq!(
        answer
            .0
            .headers()
            .get("x-handled")
            .and_then(|v| v.to_str().ok()),
        Some("yes")
    );
    let cookie = answer
        .0
        .headers()
        .get(SET_COOKIE)
        .and_then(|v| v.to_str().ok());
    assert!(cookie.is_some_and(|c| c.starts_with("probe=1")));
}

fn gated(second: ZitadelPermissionGuard) -> ZitadelAllGuards {
    ZitadelAllGuards::new([
        Arc::new(named_caller()) as Arc<dyn ZitadelGuard>,
        Arc::new(second),
    ])
    .expect("guards")
}

async fn poem_status(guard: ZitadelAllGuards, user: Option<&str>) -> StatusCode {
    let app = Route::new().at(
        "/gated",
        counting(Arc::new(AtomicUsize::new(0))).with(ZitadelPoemRequire::new(guard)),
    );
    let client = TestClient::new(app);
    let mut request = client.get("/gated");
    if let Some(user) = user {
        request = request.header("x-user", user);
    }
    request.send().await.0.status()
}

#[tokio::test]
async fn an_anonymous_caller_is_refused_before_the_role_check() {
    assert_eq!(
        poem_status(gated(role_guard("admin")), None).await,
        StatusCode::UNAUTHORIZED
    );
}

#[tokio::test]
async fn a_caller_without_the_role_is_forbidden() {
    assert_eq!(
        poem_status(gated(role_guard("admin")), Some("reader")).await,
        StatusCode::FORBIDDEN
    );
}

#[tokio::test]
async fn a_caller_with_the_role_reaches_the_handler() {
    assert_eq!(
        poem_status(gated(role_guard("admin")), Some("admin")).await,
        StatusCode::OK
    );
}

#[tokio::test]
async fn a_caller_without_the_scope_is_forbidden() {
    assert_eq!(
        poem_status(gated(scope_guard("orders:write")), Some("admin")).await,
        StatusCode::FORBIDDEN
    );
}

#[tokio::test]
async fn a_caller_with_the_scope_reaches_the_handler() {
    assert_eq!(
        poem_status(gated(scope_guard("orders:read")), Some("admin")).await,
        StatusCode::OK
    );
}
