use super::*;
use crate::actix::{ZitadelActixError, ZitadelActixPrincipal};
use crate::dialect::{ZitadelDialect as _, ZitadelPrincipal, ZitadelV5Dialect};
use crate::failure::ZitadelAuthError;
use crate::guard::{
    ZitadelAllGuards, ZitadelGuardRequest, ZitadelPermissionGuard, ZitadelRefuse,
    ZitadelRejectGuard, from_fn,
};
use crate::testkit::callers::{named_caller, role_guard, scope_guard};
use actix_web::body::MessageBody;
use actix_web::dev::ServiceResponse;
use actix_web::http::header::{HeaderName, HeaderValue};
use actix_web::middleware::{ErrorHandlerResponse, ErrorHandlers};
use actix_web::{App, test, web};
use std::sync::Arc;

async fn handler(_: ZitadelActixPrincipal) -> &'static str {
    "ok"
}

#[actix_web::test]
async fn a_guard_and_a_missing_caller_refuse() {
    let app = test::init_service(
        App::new()
            .service(
                web::resource("/closed")
                    .wrap(ZitadelActixRequire::new(ZitadelRejectGuard::new(Arc::new(
                        ZitadelV5Dialect,
                    ))))
                    .to(handler),
            )
            .service(web::resource("/open").to(handler)),
    )
    .await;
    for (path, status) in [("/closed", 401), ("/open", 401)] {
        let request = test::TestRequest::get().uri(path).to_request();
        let answer = test::call_service(&app, request).await;
        assert_eq!(answer.status().as_u16(), status, "{path}");
        assert_eq!(test::read_body(answer).await, "", "{path}");
    }
}

/// A guard that finds this caller.
struct Finds(&'static str);

/// Written out as `async_trait` writes it, which this crate does not depend on.
impl ZitadelGuard for Finds {
    fn decide<'life, 'call>(
        &'life self,
        _: ZitadelGuardRequest,
    ) -> std::pin::Pin<Box<dyn Future<Output = ZitadelGuardResult> + Send + 'call>>
    where
        'life: 'call,
        Self: 'call,
    {
        Box::pin(ready(self.result()))
    }
}

impl Finds {
    fn result(&self) -> ZitadelGuardResult {
        let claims = serde_json::json!({"sub": self.0, "sid": "s"});
        let claims = claims.as_object().cloned().unwrap_or_default();
        match ZitadelV5Dialect.principal(&claims.into()) {
            Ok(principal) => ZitadelGuardResult::Proceed(ZitadelProceed {
                principal: Some(principal),
                ..Default::default()
            }),
            Err(error) => ZitadelGuardResult::Refuse(error.into()),
        }
    }
}

#[actix_web::test]
async fn refuses_stacked_guards_that_find_different_callers() {
    let app = test::init_service(
        App::new().service(
            web::resource("/both")
                .wrap(ZitadelActixRequire::new(Finds("ada")))
                .wrap(ZitadelActixRequire::new(Finds("bob")))
                .to(handler),
        ),
    )
    .await;

    let request = test::TestRequest::get().uri("/both").to_request();
    let answer = test::call_service(&app, request).await;

    assert_eq!(answer.status().as_u16(), 403);
}

#[actix_web::test]
async fn refuses_an_unreadable_address_with_400() {
    let app = test::init_service(
        App::new().service(
            web::resource("/both")
                .wrap(ZitadelActixRequire::new(Finds("ada")))
                .to(handler),
        ),
    )
    .await;

    let request = test::TestRequest::get()
        .uri("/both")
        .insert_header(("host", "bad host"))
        .to_request();
    let answer = test::call_service(&app, request).await;

    assert_eq!(answer.status().as_u16(), 400);
}

fn ada() -> ZitadelPrincipal {
    let claims = serde_json::json!({"sub": "ada", "sid": "s"});
    let claims = claims.as_object().cloned().unwrap_or_default();
    ZitadelV5Dialect
        .principal(&claims.into())
        .expect("a principal")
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
                refuse.headers.append(
                    http::header::SET_COOKIE,
                    http::HeaderValue::from_static("probe=1; Path=/"),
                );
                ZitadelGuardResult::Refuse(refuse)
            }
            "missing-scope" => {
                ZitadelGuardResult::refuse(ZitadelAuthError::permission_missing(vec![
                    "read".to_owned(),
                ]))
            }
            "right-role" => ZitadelGuardResult::Proceed(ZitadelProceed {
                principal: Some(ada()),
                ..Default::default()
            }),
            _ => ZitadelGuardResult::refuse(ZitadelAuthError::login_required(None)),
        }
    })
}

/// Answers a refusal with a header of the application, and says whether the typed error reached
/// the error handler.
#[allow(clippy::unnecessary_wraps, reason = "ErrorHandlers takes a Result")]
fn handled<B>(mut res: ServiceResponse<B>) -> actix_web::Result<ErrorHandlerResponse<B>> {
    let typed = res
        .response()
        .error()
        .and_then(|error| error.as_error::<ZitadelActixError>())
        .is_some();
    let headers = res.response_mut().headers_mut();
    headers.insert(
        HeaderName::from_static("x-handled"),
        HeaderValue::from_static("yes"),
    );
    if typed {
        headers.insert(
            HeaderName::from_static("x-typed"),
            HeaderValue::from_static("yes"),
        );
    }
    Ok(ErrorHandlerResponse::Response(res.map_into_left_body()))
}

/// Asks the route of `by_case` with one case, behind the error handler of an application.
async fn answer(case: &'static str) -> ServiceResponse<impl MessageBody> {
    let app = test::init_service(
        App::new()
            .wrap(ErrorHandlers::new().default_handler(handled))
            .service(
                web::resource("/closed")
                    .wrap(ZitadelActixRequire::new(by_case()))
                    .to(handler),
            ),
    )
    .await;
    let request = test::TestRequest::get()
        .uri("/closed")
        .insert_header(("x-case", case))
        .to_request();
    test::call_service(&app, request).await
}

#[actix_web::test]
async fn anonymous_is_refused_with_its_challenge() {
    let answer = answer("anonymous").await;
    assert_eq!(answer.status().as_u16(), 401);
    assert!(answer.headers().contains_key("www-authenticate"));
    assert_eq!(test::read_body(answer).await, "");
}

#[actix_web::test]
async fn bad_token_is_refused_with_invalid_token() {
    let answer = answer("bad-token").await;
    assert_eq!(answer.status().as_u16(), 401);
    let challenge = answer
        .headers()
        .get("www-authenticate")
        .map(|v| v.to_str().unwrap_or(""));
    assert!(challenge.is_some_and(|c| c.contains("invalid_token")));
}

#[actix_web::test]
async fn wrong_role_is_forbidden() {
    let answer = answer("wrong-role").await;
    assert_eq!(answer.status().as_u16(), 403);
}

#[actix_web::test]
async fn missing_scope_is_forbidden() {
    let answer = answer("missing-scope").await;
    assert_eq!(answer.status().as_u16(), 403);
}

#[actix_web::test]
async fn right_role_reaches_the_handler() {
    let answer = answer("right-role").await;
    assert_eq!(answer.status().as_u16(), 200);
    assert!(!answer.headers().contains_key("x-handled"));
    assert_eq!(test::read_body(answer).await, "ok");
}

#[actix_web::test]
async fn a_refusal_keeps_its_headers_through_the_error_handler() {
    let answer = answer("wrong-role").await;
    assert_eq!(answer.status().as_u16(), 403);
    assert_eq!(
        answer
            .headers()
            .get("x-handled")
            .and_then(|v| v.to_str().ok()),
        Some("yes")
    );
    assert_eq!(
        answer
            .headers()
            .get("x-typed")
            .and_then(|v| v.to_str().ok()),
        Some("yes")
    );
    let cookie = answer
        .headers()
        .get("set-cookie")
        .map(|v| v.to_str().unwrap_or(""));
    assert!(cookie.is_some_and(|c| c.starts_with("probe=1")));
}

#[actix_web::test]
async fn a_caller_that_another_guard_refuses_keeps_its_answer_through_the_error_handler() {
    let app = test::init_service(
        App::new()
            .wrap(ErrorHandlers::new().default_handler(handled))
            .service(
                web::resource("/both")
                    .wrap(ZitadelActixRequire::new(Finds("ada")))
                    .wrap(ZitadelActixRequire::new(Finds("bob")))
                    .to(handler),
            ),
    )
    .await;
    let request = test::TestRequest::get().uri("/both").to_request();
    let answer = test::call_service(&app, request).await;
    assert_eq!(answer.status().as_u16(), 403);
    assert_eq!(
        answer
            .headers()
            .get("x-handled")
            .and_then(|v| v.to_str().ok()),
        Some("yes")
    );
    assert_eq!(
        answer
            .headers()
            .get("x-typed")
            .and_then(|v| v.to_str().ok()),
        Some("yes")
    );
}

fn gated(second: ZitadelPermissionGuard) -> ZitadelAllGuards {
    ZitadelAllGuards::new([
        Arc::new(named_caller()) as Arc<dyn ZitadelGuard>,
        Arc::new(second),
    ])
    .expect("guards")
}

async fn status_of(guard: ZitadelAllGuards, user: Option<&'static str>) -> u16 {
    let app = test::init_service(
        App::new().service(
            web::resource("/gated")
                .wrap(ZitadelActixRequire::new(guard))
                .to(handler),
        ),
    )
    .await;
    let mut request = test::TestRequest::get().uri("/gated");
    if let Some(user) = user {
        request = request.insert_header(("x-user", user));
    }
    test::call_service(&app, request.to_request())
        .await
        .status()
        .as_u16()
}

#[actix_web::test]
async fn an_anonymous_caller_is_refused_before_the_role_check() {
    assert_eq!(status_of(gated(role_guard("admin")), None).await, 401);
}

#[actix_web::test]
async fn a_caller_without_the_role_is_forbidden() {
    assert_eq!(
        status_of(gated(role_guard("admin")), Some("reader")).await,
        403
    );
}

#[actix_web::test]
async fn a_caller_with_the_role_reaches_the_handler() {
    assert_eq!(
        status_of(gated(role_guard("admin")), Some("admin")).await,
        200
    );
}

#[actix_web::test]
async fn a_caller_without_the_scope_is_forbidden() {
    assert_eq!(
        status_of(gated(scope_guard("orders:write")), Some("admin")).await,
        403
    );
}

#[actix_web::test]
async fn a_caller_with_the_scope_reaches_the_handler() {
    assert_eq!(
        status_of(gated(scope_guard("orders:read")), Some("admin")).await,
        200
    );
}
