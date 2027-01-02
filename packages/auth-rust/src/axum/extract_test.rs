use http::StatusCode;
use http_body_util::BodyExt;

use super::*;
use crate::dialect::{ZitadelDialect as _, ZitadelV5Dialect};
use crate::guard::{
    ZitadelAllGuards, ZitadelGuard, ZitadelGuardExt, ZitadelGuardRequest, ZitadelGuardResult,
    ZitadelPermissionGuard, ZitadelProceed, ZitadelRefuse, from_fn,
};
use crate::testkit::ZitadelFakeUser;
use crate::testkit::callers::{named_caller, role_guard, scope_guard};
use axum::Router;
use axum::body::Body;
use axum::routing::get;
use std::sync::Arc;
use tower_layer::Layer as _;
use tower_service::Service as _;

fn parts() -> Parts {
    http::Request::new(()).into_parts().0
}

fn principal() -> ZitadelPrincipal {
    let claims = serde_json::json!({"sub": "ada", "sid": "s"});
    let claims = claims.as_object().cloned().unwrap_or_default();
    ZitadelV5Dialect
        .principal(&claims.into())
        .expect("a principal")
}

fn checked(outcome: Option<ZitadelAuthError>) -> Checked {
    Checked { outcome, owner: 0 }
}

fn status<T>(result: Result<Option<T>, Response>) -> Result<Option<()>, StatusCode> {
    match result {
        Ok(value) => Ok(value.map(|_| ())),
        Err(response) => Err(response.status()),
    }
}

#[tokio::test]
async fn a_request_with_no_guard_or_session_layer_is_a_setup_error() {
    let mut parts = parts();
    let result = <ZitadelAxumUserSession as OptionalFromRequestParts<()>>::from_request_parts(
        &mut parts,
        &(),
    )
    .await;
    assert_eq!(status(result), Err(StatusCode::INTERNAL_SERVER_ERROR));
}

#[tokio::test]
async fn a_guard_that_found_no_caller_gives_none() {
    let mut parts = parts();
    parts.extensions.insert(GuardRan);
    let result = <ZitadelAxumUserSession as OptionalFromRequestParts<()>>::from_request_parts(
        &mut parts,
        &(),
    )
    .await;
    assert_eq!(status(result), Ok(None));
}

#[tokio::test]
async fn a_session_layer_that_found_no_session_gives_none() {
    let mut parts = parts();
    parts.extensions.insert(checked(None));
    let result =
        <ZitadelAxumPrincipal as OptionalFromRequestParts<()>>::from_request_parts(&mut parts, &())
            .await;
    assert_eq!(status(result), Ok(None));
}

#[tokio::test]
async fn a_renewal_that_was_refused_is_no_caller() {
    let mut parts = parts();
    parts
        .extensions
        .insert(checked(Some(ZitadelAuthError::RenewalRefused)));
    let result = <ZitadelAxumUserSession as OptionalFromRequestParts<()>>::from_request_parts(
        &mut parts,
        &(),
    )
    .await;
    assert_eq!(status(result), Ok(None));
}

#[tokio::test]
async fn a_store_that_failed_stays_an_error() {
    let mut parts = parts();
    parts
        .extensions
        .insert(checked(Some(ZitadelAuthError::store_unavailable(
            std::io::Error::other("the store is down"),
        ))));
    let result = <ZitadelAxumUserSession as OptionalFromRequestParts<()>>::from_request_parts(
        &mut parts,
        &(),
    )
    .await;
    assert_eq!(status(result), Err(StatusCode::SERVICE_UNAVAILABLE));
}

#[tokio::test]
async fn a_server_that_is_unavailable_stays_an_error_for_the_principal() {
    let mut parts = parts();
    parts
        .extensions
        .insert(checked(Some(ZitadelAuthError::server_unavailable(
            std::io::Error::other("the server is down"),
        ))));
    let result =
        <ZitadelAxumPrincipal as OptionalFromRequestParts<()>>::from_request_parts(&mut parts, &())
            .await;
    assert_eq!(status(result), Err(StatusCode::SERVICE_UNAVAILABLE));
}

#[tokio::test]
async fn a_token_caller_without_a_session_gives_no_session() {
    let mut parts = parts();
    parts.extensions.insert(principal());
    parts.extensions.insert(GuardRan);
    let result = <ZitadelAxumUserSession as OptionalFromRequestParts<()>>::from_request_parts(
        &mut parts,
        &(),
    )
    .await;
    assert_eq!(status(result), Ok(None));
}

#[tokio::test]
async fn a_session_without_its_principal_is_refused_for_the_principal() {
    let mut held = http::Extensions::new();
    ZitadelFakeUser::new("ada").attach(&mut held);
    let mut parts = parts();
    if let Some(session) = held.remove::<ZitadelUserSession>() {
        parts.extensions.insert(session);
    }
    parts.extensions.insert(GuardRan);
    let result =
        <ZitadelAxumPrincipal as OptionalFromRequestParts<()>>::from_request_parts(&mut parts, &())
            .await;
    assert_eq!(status(result), Err(StatusCode::UNAUTHORIZED));
}

#[tokio::test]
async fn a_caller_that_is_present_is_some_for_both_options() {
    let mut held = http::Extensions::new();
    ZitadelFakeUser::new("ada").attach(&mut held);
    let mut parts = parts();
    if let Some(session) = held.remove::<ZitadelUserSession>() {
        parts.extensions.insert(session);
    }
    parts.extensions.insert(principal());
    let session = <ZitadelAxumUserSession as OptionalFromRequestParts<()>>::from_request_parts(
        &mut parts,
        &(),
    )
    .await;
    let caller =
        <ZitadelAxumPrincipal as OptionalFromRequestParts<()>>::from_request_parts(&mut parts, &())
            .await;
    assert!(matches!(session, Ok(Some(_))));
    assert!(matches!(caller, Ok(Some(_))));
}

#[tokio::test]
async fn an_option_of_each_extractor_compiles_and_answers() {
    let mut parts = parts();
    parts.extensions.insert(GuardRan);
    let session = <Option<ZitadelAxumUserSession> as FromRequestParts<()>>::from_request_parts(
        &mut parts,
        &(),
    )
    .await;
    let caller =
        <Option<ZitadelAxumPrincipal> as FromRequestParts<()>>::from_request_parts(&mut parts, &())
            .await;
    assert!(matches!(session, Ok(None)));
    assert!(matches!(caller, Ok(None)));
}

#[tokio::test]
async fn a_required_extractor_without_a_caller_is_refused_with_401() {
    let mut parts = parts();
    parts.extensions.insert(GuardRan);
    let result =
        <ZitadelAxumPrincipal as FromRequestParts<()>>::from_request_parts(&mut parts, &()).await;
    assert_eq!(
        result.err().map(|r| r.status()),
        Some(StatusCode::UNAUTHORIZED)
    );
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
                principal: Some(principal()),
                ..Default::default()
            }),
            _ => ZitadelGuardResult::refuse(ZitadelAuthError::login_required(None)),
        }
    })
}

async fn caller(caller: Option<ZitadelAxumPrincipal>) -> &'static str {
    if caller.is_some() { "ok" } else { "anonymous" }
}

/// Asks a route behind the guard with one case, and returns the answer with its body.
async fn answer(case: &str) -> (StatusCode, http::HeaderMap, String) {
    let app = Router::new().route("/private", get(caller));
    let mut guarded = ZitadelGuardExt::into_layer(by_case()).layer(app);
    let request = http::Request::get("/private")
        .header("x-case", case)
        .body(Body::empty())
        .expect("a request");
    let response = guarded.call(request).await.expect("an answer");
    let (parts, body) = response.into_parts();
    let bytes = body
        .collect()
        .await
        .map_or_else(|_| bytes::Bytes::new(), http_body_util::Collected::to_bytes);
    (
        parts.status,
        parts.headers,
        String::from_utf8_lossy(&bytes).into_owned(),
    )
}

#[tokio::test]
async fn anonymous_is_refused_with_its_challenge() {
    let (status, headers, body) = answer("anonymous").await;
    assert_eq!(status, StatusCode::UNAUTHORIZED);
    assert!(headers.contains_key(http::header::WWW_AUTHENTICATE));
    assert_eq!(body, "");
}

#[tokio::test]
async fn bad_token_is_refused_with_invalid_token() {
    let (status, headers, _) = answer("bad-token").await;
    assert_eq!(status, StatusCode::UNAUTHORIZED);
    let challenge = headers
        .get(http::header::WWW_AUTHENTICATE)
        .and_then(|v| v.to_str().ok());
    assert!(challenge.is_some_and(|c| c.contains("invalid_token")));
}

#[tokio::test]
async fn wrong_role_is_forbidden_and_keeps_its_cookie() {
    let (status, headers, body) = answer("wrong-role").await;
    assert_eq!(status, StatusCode::FORBIDDEN);
    let cookie = headers
        .get(http::header::SET_COOKIE)
        .and_then(|v| v.to_str().ok());
    assert!(cookie.is_some_and(|c| c.starts_with("probe=1")));
    assert_eq!(body, "");
}

#[tokio::test]
async fn missing_scope_is_forbidden() {
    let (status, _, _) = answer("missing-scope").await;
    assert_eq!(status, StatusCode::FORBIDDEN);
}

#[tokio::test]
async fn right_role_reaches_the_handler_with_the_principal() {
    let (status, _, body) = answer("right-role").await;
    assert_eq!(status, StatusCode::OK);
    assert_eq!(body, "ok");
}

fn gated(second: ZitadelPermissionGuard) -> ZitadelAllGuards {
    ZitadelAllGuards::new([
        Arc::new(named_caller()) as Arc<dyn ZitadelGuard>,
        Arc::new(second),
    ])
    .expect("guards")
}

async fn axum_status(guard: ZitadelAllGuards, user: Option<&str>) -> StatusCode {
    let mut guarded =
        ZitadelGuardExt::into_layer(guard).layer(Router::new().route("/gated", get(caller)));
    let mut request = http::Request::get("/gated");
    if let Some(user) = user {
        request = request.header("x-user", user);
    }
    let request = request.body(Body::empty()).expect("a request");
    guarded.call(request).await.expect("an answer").status()
}

#[tokio::test]
async fn an_anonymous_caller_is_refused_before_the_role_check() {
    assert_eq!(
        axum_status(gated(role_guard("admin")), None).await,
        StatusCode::UNAUTHORIZED
    );
}

#[tokio::test]
async fn a_caller_without_the_role_is_forbidden() {
    assert_eq!(
        axum_status(gated(role_guard("admin")), Some("reader")).await,
        StatusCode::FORBIDDEN
    );
}

#[tokio::test]
async fn a_caller_with_the_role_reaches_the_handler() {
    assert_eq!(
        axum_status(gated(role_guard("admin")), Some("admin")).await,
        StatusCode::OK
    );
}

#[tokio::test]
async fn a_caller_without_the_scope_is_forbidden() {
    assert_eq!(
        axum_status(gated(scope_guard("orders:write")), Some("admin")).await,
        StatusCode::FORBIDDEN
    );
}

#[tokio::test]
async fn a_caller_with_the_scope_reaches_the_handler() {
    assert_eq!(
        axum_status(gated(scope_guard("orders:read")), Some("admin")).await,
        StatusCode::OK
    );
}
