use std::sync::{Arc, Mutex};

use bytes::Bytes;
use http::{HeaderMap, HeaderValue, StatusCode};
use serde_json::json;
use warp::Filter;
use warp::filters::BoxedFilter;
use warp::reply::Response;

use super::*;
use crate::dialect::{ZitadelDialect as _, ZitadelV5Dialect};
use crate::guard::Approved;
use crate::guard::{
    ZitadelAllGuards, ZitadelGuard, ZitadelGuardRequest, ZitadelGuardResult,
    ZitadelPermissionGuard, ZitadelProceed, ZitadelRejectGuard, from_fn,
};
use crate::testkit::callers::{named_caller, role_guard, scope_guard};

fn principal(sub: &str) -> crate::dialect::ZitadelPrincipal {
    let claims = json!({"sub": sub, "sid": "s"});
    let claims = claims.as_object().cloned().unwrap_or_default();
    ZitadelV5Dialect
        .principal(&claims.into())
        .expect("a principal")
}

fn found(sub: &'static str) -> impl ZitadelGuard {
    from_fn(move |_: ZitadelGuardRequest| async move {
        ZitadelGuardResult::Proceed(ZitadelProceed {
            principal: Some(principal(sub)),
            ..ZitadelProceed::default()
        })
    })
}

fn refused() -> impl ZitadelGuard {
    ZitadelRejectGuard::new(Arc::new(ZitadelV5Dialect))
}

/// A guard that reads a body up to `limit` bytes and admits `ada`.
struct Reads(usize);

#[async_trait::async_trait]
impl ZitadelGuard for Reads {
    async fn decide(&self, _: ZitadelGuardRequest) -> ZitadelGuardResult {
        ZitadelGuardResult::Proceed(ZitadelProceed {
            principal: Some(principal("ada")),
            ..ZitadelProceed::default()
        })
    }

    fn body_limit(&self) -> usize {
        self.0
    }
}

fn private(guard: impl ZitadelGuard + 'static) -> BoxedFilter<(Response,)> {
    ZitadelWarpRequire::new(guard).protect(
        warp::path("private").map(|| ()),
        |(): (), caller: ZitadelWarpPrincipal, _: Bytes| async move {
            caller.principal().id().to_string()
        },
    )
}

fn public() -> BoxedFilter<(Response,)> {
    warp::path("private")
        .map(|| warp::reply::Response::new("PUBLIC FALLBACK".into()))
        .boxed()
}

#[tokio::test]
async fn a_refusal_is_a_reply_and_never_falls_through_an_or() {
    let app = private(refused()).or(public()).unify().boxed();

    let answer = warp::test::request().path("/private").reply(&app).await;

    assert_eq!(answer.status(), StatusCode::UNAUTHORIZED);
    assert!(!String::from_utf8_lossy(answer.body()).contains("PUBLIC"));
}

#[tokio::test]
async fn a_refusal_keeps_its_status_and_headers_and_an_empty_body() {
    let app = private(refused());

    let answer = warp::test::request().path("/private").reply(&app).await;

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
    let app = private(found("ada"));

    let answer = warp::test::request().path("/private").reply(&app).await;

    assert_eq!(answer.status(), StatusCode::OK);
    assert_eq!(answer.body(), principal("ada").id().to_string().as_bytes());
}

#[tokio::test]
async fn a_guard_without_a_caller_is_unauthorized() {
    let anonymous = from_fn(|_: ZitadelGuardRequest| async move {
        ZitadelGuardResult::Proceed(ZitadelProceed::default())
    });
    let app = private(anonymous);

    let answer = warp::test::request().path("/private").reply(&app).await;

    assert_eq!(answer.status(), StatusCode::UNAUTHORIZED);
}

#[tokio::test]
async fn a_guard_with_a_body_limit_admits_a_get_without_a_body() {
    let app = ZitadelWarpRequire::new(Reads(1024)).protect(
        warp::path("private").map(|| ()),
        |(): (), _: ZitadelWarpPrincipal, _: Bytes| async move { "ok" },
    );

    let answer = warp::test::request().path("/private").reply(&app).await;

    assert_eq!(answer.status(), StatusCode::OK);
}

#[tokio::test]
async fn a_body_over_the_limit_is_a_reply_and_never_falls_through_an_or() {
    let guarded = ZitadelWarpRequire::new(Reads(4)).protect(
        warp::post().and(warp::path("private")).map(|| ()),
        |(): (), _: ZitadelWarpPrincipal, _: Bytes| async move { "guarded" },
    );
    let app = guarded.or(public()).unify().boxed();

    let answer = warp::test::request()
        .method("POST")
        .path("/private")
        .body("0123456789")
        .reply(&app)
        .await;

    assert_eq!(answer.status(), StatusCode::PAYLOAD_TOO_LARGE);
    assert!(!String::from_utf8_lossy(answer.body()).contains("PUBLIC"));
}

#[tokio::test]
async fn the_handler_receives_the_body_that_the_guard_read() {
    let app = ZitadelWarpRequire::new(Reads(1024)).protect(
        warp::post().and(warp::path("orders")).map(|| ()),
        |(): (), _: ZitadelWarpPrincipal, body: Bytes| async move {
            serde_json::from_slice::<serde_json::Value>(&body)
                .map_or_else(|_| String::new(), |v| v.to_string())
        },
    );

    let answer = warp::test::request()
        .method("POST")
        .path("/orders")
        .body(r#"{"a":"b"}"#)
        .reply(&app)
        .await;

    assert_eq!(answer.status(), StatusCode::OK);
    assert_eq!(answer.body(), r#"{"a":"b"}"#);
}

#[tokio::test]
async fn the_guard_sees_the_requested_path_and_query_and_never_the_host() {
    let seen = Arc::new(Mutex::new(Vec::new()));
    let recorder = Arc::clone(&seen);
    let guard = from_fn(move |request: ZitadelGuardRequest| {
        let recorder = Arc::clone(&recorder);
        async move {
            recorder
                .lock()
                .unwrap_or_else(std::sync::PoisonError::into_inner)
                .push(request.parts.uri.to_string());
            ZitadelGuardResult::Proceed(ZitadelProceed {
                principal: Some(principal("ada")),
                ..ZitadelProceed::default()
            })
        }
    });
    let app = private(guard);

    let answer = warp::test::request()
        .path("/private?x=1")
        .header("host", "bad host")
        .reply(&app)
        .await;

    assert_eq!(answer.status(), StatusCode::OK);
    assert_eq!(
        seen.lock()
            .unwrap_or_else(std::sync::PoisonError::into_inner)
            .as_slice(),
        ["/private?x=1"]
    );
}

#[tokio::test]
async fn the_headers_and_cookies_of_the_guard_reach_the_client_without_the_handler() {
    let guard = from_fn(|_: ZitadelGuardRequest| async move {
        ZitadelGuardResult::Proceed(ZitadelProceed {
            principal: Some(principal("ada")),
            cookies: vec![HeaderValue::from_static("renewed=1; Path=/")],
            ..ZitadelProceed::default()
        })
    });
    let app = private(guard);

    let answer = warp::test::request().path("/private").reply(&app).await;

    let cookie = answer
        .headers()
        .get("set-cookie")
        .and_then(|v| v.to_str().ok())
        .unwrap_or_default();
    assert!(cookie.starts_with("renewed=1; Path=/"), "{cookie}");
}

#[tokio::test]
async fn the_cookie_that_the_handler_wrote_wins_by_its_name() {
    let guard = from_fn(|_: ZitadelGuardRequest| async move {
        ZitadelGuardResult::Proceed(ZitadelProceed {
            principal: Some(principal("ada")),
            cookies: vec![HeaderValue::from_static("renewed=1; Path=/")],
            ..ZitadelProceed::default()
        })
    });
    let app = ZitadelWarpRequire::new(guard).protect(
        warp::path("private").map(|| ()),
        |(): (), _: ZitadelWarpPrincipal, _: Bytes| async move {
            warp::reply::with_header("ok", "set-cookie", "renewed=logout; Path=/; Max-Age=0")
        },
    );

    let answer = warp::test::request().path("/private").reply(&app).await;

    let cookies: Vec<&str> = answer
        .headers()
        .get_all("set-cookie")
        .iter()
        .filter_map(|v| v.to_str().ok())
        .collect();
    assert_eq!(cookies, vec!["renewed=logout; Path=/; Max-Age=0"]);
}

#[tokio::test]
async fn the_cache_control_of_the_guard_replaces_the_one_of_the_handler() {
    let guard = from_fn(|_: ZitadelGuardRequest| async move {
        ZitadelGuardResult::Proceed(ZitadelProceed {
            principal: Some(principal("ada")),
            headers: {
                let mut headers = http::HeaderMap::new();
                headers.insert(
                    http::header::CACHE_CONTROL,
                    HeaderValue::from_static("private, no-store"),
                );
                headers
            },
            ..ZitadelProceed::default()
        })
    });
    let app = ZitadelWarpRequire::new(guard).protect(
        warp::path("private").map(|| ()),
        |(): (), _: ZitadelWarpPrincipal, _: Bytes| async move {
            warp::reply::with_header("ok", "cache-control", "public, max-age=60")
        },
    );

    let answer = warp::test::request().path("/private").reply(&app).await;

    let values: Vec<&str> = answer
        .headers()
        .get_all(http::header::CACHE_CONTROL)
        .iter()
        .filter_map(|v| v.to_str().ok())
        .collect();
    assert_eq!(values, vec!["private, no-store"]);
}

#[tokio::test]
async fn guards_combined_into_one_chain_refuse_a_second_caller() {
    let chain = ZitadelAllGuards::new(vec![
        Arc::new(found("ada")) as Arc<dyn ZitadelGuard>,
        Arc::new(found("bob")) as Arc<dyn ZitadelGuard>,
    ])
    .expect("a chain of two guards");
    let app = private(chain);

    let answer = warp::test::request().path("/private").reply(&app).await;

    assert_ne!(answer.status(), StatusCode::OK);
    assert!(!String::from_utf8_lossy(answer.body()).contains("ada"));
}

#[tokio::test]
async fn a_path_that_no_route_matches_is_not_a_guard_refusal() {
    let app = private(refused());

    let answer = warp::test::request().path("/elsewhere").reply(&app).await;

    assert_eq!(answer.status(), StatusCode::NOT_FOUND);
}

fn gated(second: ZitadelPermissionGuard) -> ZitadelAllGuards {
    ZitadelAllGuards::new([
        Arc::new(named_caller()) as Arc<dyn ZitadelGuard>,
        Arc::new(second),
    ])
    .expect("guards")
}

async fn warp_status(guard: ZitadelAllGuards, user: Option<&str>) -> StatusCode {
    let app = private(guard);
    let mut request = warp::test::request().path("/private");
    if let Some(user) = user {
        request = request.header("x-user", user);
    }
    request.reply(&app).await.status()
}

#[tokio::test]
async fn an_anonymous_caller_is_refused_before_the_role_check() {
    assert_eq!(
        warp_status(gated(role_guard("admin")), None).await,
        StatusCode::UNAUTHORIZED
    );
}

#[tokio::test]
async fn a_caller_without_the_role_is_forbidden() {
    assert_eq!(
        warp_status(gated(role_guard("admin")), Some("reader")).await,
        StatusCode::FORBIDDEN
    );
}

#[tokio::test]
async fn a_caller_with_the_role_reaches_the_handler() {
    assert_eq!(
        warp_status(gated(role_guard("admin")), Some("admin")).await,
        StatusCode::OK
    );
}

#[tokio::test]
async fn a_caller_without_the_scope_is_forbidden() {
    assert_eq!(
        warp_status(gated(scope_guard("orders:write")), Some("admin")).await,
        StatusCode::FORBIDDEN
    );
}

#[tokio::test]
async fn a_caller_with_the_scope_reaches_the_handler() {
    assert_eq!(
        warp_status(gated(scope_guard("orders:read")), Some("admin")).await,
        StatusCode::OK
    );
}

fn extracted_get(guard: impl ZitadelGuard + 'static) -> BoxedFilter<(Response,)> {
    warp::get()
        .and(warp::path("private"))
        .and(ZitadelWarpRequire::new(guard).extract())
        .map(|caller: ZitadelWarpPrincipal, _: Bytes| {
            let id = caller.principal().id().to_string();
            caller.reply(id)
        })
        .recover(ZitadelWarpRefusal::recover)
        .unify()
        .boxed()
}

fn public_post() -> BoxedFilter<(Response,)> {
    warp::post()
        .and(warp::path("private"))
        .map(|| Response::new("PUBLIC POST".into()))
        .boxed()
}

#[tokio::test]
async fn an_extracted_refusal_is_a_reply_on_its_branch() {
    let app = extracted_get(refused()).or(public()).unify().boxed();

    let answer = warp::test::request().path("/private").reply(&app).await;

    assert_eq!(answer.status(), StatusCode::UNAUTHORIZED);
    assert!(!String::from_utf8_lossy(answer.body()).contains("PUBLIC"));
}

#[tokio::test]
async fn a_method_mismatch_falls_through_the_recovered_branch() {
    let app = extracted_get(refused()).or(public_post()).unify().boxed();

    let answer = warp::test::request()
        .method("POST")
        .path("/private")
        .reply(&app)
        .await;

    assert_eq!(answer.status(), StatusCode::OK);
    assert!(String::from_utf8_lossy(answer.body()).contains("PUBLIC POST"));
}

#[tokio::test]
async fn a_guard_placed_before_the_method_answers_the_other_methods_too() {
    let guarded = warp::path("private")
        .and(ZitadelWarpRequire::new(refused()).extract())
        .and(warp::get())
        .map(|caller: ZitadelWarpPrincipal, _: Bytes| caller.reply("guarded"))
        .recover(ZitadelWarpRefusal::recover)
        .unify()
        .boxed();
    let app = guarded.or(public_post()).unify().boxed();

    let answer = warp::test::request()
        .method("POST")
        .path("/private")
        .reply(&app)
        .await;

    assert_eq!(answer.status(), StatusCode::UNAUTHORIZED);
    assert!(!String::from_utf8_lossy(answer.body()).contains("PUBLIC"));
}

#[tokio::test]
async fn an_extracted_body_over_the_limit_is_a_reply_on_its_branch() {
    let guarded = warp::post()
        .and(warp::path("private"))
        .and(ZitadelWarpRequire::new(Reads(4)).extract())
        .map(|caller: ZitadelWarpPrincipal, _: Bytes| caller.reply("guarded"))
        .recover(ZitadelWarpRefusal::recover)
        .unify()
        .boxed();
    let app = guarded.or(public_post()).unify().boxed();

    let answer = warp::test::request()
        .method("POST")
        .path("/private")
        .body("0123456789")
        .reply(&app)
        .await;

    assert_eq!(answer.status(), StatusCode::PAYLOAD_TOO_LARGE);
    assert!(!String::from_utf8_lossy(answer.body()).contains("PUBLIC"));
}

#[tokio::test]
async fn an_extracted_route_gets_the_body_that_the_guard_read() {
    let app = warp::post()
        .and(warp::path("private"))
        .and(ZitadelWarpRequire::new(Reads(4)).extract())
        .map(|caller: ZitadelWarpPrincipal, body: Bytes| {
            caller.reply(String::from_utf8_lossy(&body).into_owned())
        })
        .recover(ZitadelWarpRefusal::recover)
        .unify()
        .boxed();

    let answer = warp::test::request()
        .method("POST")
        .path("/private")
        .body("abcd")
        .reply(&app)
        .await;

    assert_eq!(answer.body().as_ref(), b"abcd");
}

#[tokio::test]
async fn the_cookie_of_the_guard_survives_the_reply_of_an_extracted_route() {
    let guard = from_fn(|_: ZitadelGuardRequest| async move {
        ZitadelGuardResult::Proceed(ZitadelProceed {
            principal: Some(principal("ada")),
            cookies: vec![HeaderValue::from_static("renewed=1; Path=/")],
            ..ZitadelProceed::default()
        })
    });
    let app = extracted_get(guard);

    let answer = warp::test::request().path("/private").reply(&app).await;

    let cookie = answer
        .headers()
        .get("set-cookie")
        .and_then(|v| v.to_str().ok())
        .unwrap_or_default();
    assert!(cookie.starts_with("renewed=1; Path=/"), "{cookie}");
}

#[tokio::test]
async fn the_principal_is_redacted_in_debug() {
    let caller = ZitadelWarpPrincipal {
        principal: principal("ada"),
        headers: HeaderMap::new(),
    };

    assert!(!format!("{caller:?}").contains("ada"));
}

#[tokio::test]
async fn recover_passes_on_a_rejection_that_is_not_a_refusal() {
    let rejected = ZitadelWarpRefusal::recover(warp::reject::not_found()).await;

    assert!(rejected.is_err());
}

fn public_y() -> BoxedFilter<(Response,)> {
    warp::path("y")
        .map(|| Response::new("PUBLIC Y".into()))
        .boxed()
}

/// A guarded prefix `/p` with two nested routes `/p/a` and `/p/b`, then a public route.
fn nested(guard: impl ZitadelGuard + 'static) -> BoxedFilter<(Response,)> {
    let a = warp::path("a")
        .and(warp::path::end())
        .and(warp::get())
        .map(|| "A".to_owned());
    let b = warp::path("b")
        .and(warp::path::end())
        .and(warp::get())
        .map(|| "B".to_owned());
    warp::path("p")
        .and(ZitadelWarpRequire::new(guard).extract())
        .and(a.or(b).unify())
        .map(|caller: ZitadelWarpPrincipal, _: Bytes, body: String| caller.reply(body))
        .recover(ZitadelWarpRefusal::recover)
        .unify()
        .or(public_y())
        .unify()
        .boxed()
}

#[tokio::test]
async fn a_nested_route_under_a_guarded_prefix_answers_a_caller() {
    let answer = warp::test::request()
        .path("/p/a")
        .reply(&nested(found("ada")))
        .await;

    assert_eq!(answer.status(), StatusCode::OK);
    assert_eq!(answer.body(), "A");
}

#[tokio::test]
async fn a_refusal_covers_every_nested_path_under_the_prefix() {
    let app = nested(refused());

    for path in ["/p/a", "/p/zzz"] {
        let answer = warp::test::request().path(path).reply(&app).await;

        assert_eq!(answer.status(), StatusCode::UNAUTHORIZED, "{path}");
    }
}

#[tokio::test]
async fn an_unmatched_nested_path_falls_through_and_the_public_route_still_answers() {
    let app = nested(found("ada"));

    let unmatched = warp::test::request().path("/p/zzz").reply(&app).await;
    let public = warp::test::request().path("/y").reply(&app).await;

    assert_eq!(unmatched.status(), StatusCode::NOT_FOUND);
    assert_eq!(public.body(), "PUBLIC Y");
}

/// A credential that is good for one decision. The first decision admits the caller when
/// `admitted` is set, and every later decision is a refusal, as a replay of the credential.
struct SingleUse {
    used: Arc<std::sync::atomic::AtomicBool>,
    admitted: bool,
    refused: ZitadelRejectGuard,
}

impl SingleUse {
    fn new(used: &Arc<std::sync::atomic::AtomicBool>, admitted: bool) -> Self {
        Self {
            used: Arc::clone(used),
            admitted,
            refused: ZitadelRejectGuard::new(Arc::new(ZitadelV5Dialect)),
        }
    }
}

#[async_trait::async_trait]
impl ZitadelGuard for SingleUse {
    async fn decide(&self, request: ZitadelGuardRequest) -> ZitadelGuardResult {
        if self.used.swap(true, std::sync::atomic::Ordering::SeqCst) || !self.admitted {
            return self.refused.decide(request).await;
        }
        ZitadelGuardResult::Proceed(ZitadelProceed {
            principal: Some(principal("ada")),
            ..ZitadelProceed::default()
        })
    }
}

fn single_use_branch(
    guard: SingleUse,
    body: &'static str,
    recover: bool,
) -> BoxedFilter<(Response,)> {
    let route = warp::get()
        .and(warp::path("x"))
        .and(ZitadelWarpRequire::new(guard).extract())
        .map(move |caller: ZitadelWarpPrincipal, _: Bytes| caller.reply(body));
    if recover {
        route.recover(ZitadelWarpRefusal::recover).unify().boxed()
    } else {
        route.boxed()
    }
}

#[tokio::test]
async fn a_refused_single_use_credential_ends_its_branch_as_a_reply() {
    let used = Arc::new(std::sync::atomic::AtomicBool::new(false));
    let app = single_use_branch(SingleUse::new(&used, false), "ADMIN", true)
        .or(single_use_branch(
            SingleUse::new(&used, true),
            "VIEWER",
            true,
        ))
        .unify()
        .boxed();

    let answer = warp::test::request().path("/x").reply(&app).await;

    assert_eq!(answer.status(), StatusCode::UNAUTHORIZED);
    assert!(!String::from_utf8_lossy(answer.body()).contains("VIEWER"));
}

#[tokio::test]
async fn a_replayed_single_use_credential_never_admits_the_next_branch() {
    let used = Arc::new(std::sync::atomic::AtomicBool::new(false));
    let app = single_use_branch(SingleUse::new(&used, false), "ADMIN", false)
        .or(single_use_branch(
            SingleUse::new(&used, true),
            "VIEWER",
            true,
        ))
        .unify()
        .boxed();

    let answer = warp::test::request().path("/x").reply(&app).await;

    assert_ne!(answer.status(), StatusCode::OK);
    assert!(!String::from_utf8_lossy(answer.body()).contains("VIEWER"));
}

fn catch_all() -> BoxedFilter<(Response,)> {
    warp::any()
        .map(|| Response::new("CATCH ALL".into()))
        .boxed()
}

#[tokio::test]
async fn a_refusal_never_reaches_a_catch_all_route() {
    let app = extracted_get(refused()).or(catch_all()).unify().boxed();

    let answer = warp::test::request().path("/private").reply(&app).await;

    assert_eq!(answer.status(), StatusCode::UNAUTHORIZED);
    assert!(!String::from_utf8_lossy(answer.body()).contains("CATCH ALL"));
}

#[tokio::test]
async fn a_wrong_method_reaches_the_catch_all_route() {
    let app = extracted_get(refused()).or(catch_all()).unify().boxed();

    let answer = warp::test::request()
        .method("POST")
        .path("/private")
        .reply(&app)
        .await;

    assert_eq!(answer.status(), StatusCode::OK);
    assert_eq!(answer.body(), "CATCH ALL");
}

/// Runs the route with the approval that a session layer of `sub` leaves in the request, as a
/// tower layer around the route does before the guard of the route runs.
async fn behind_session(sub: &'static str, app: BoxedFilter<(Response,)>) -> StatusCode {
    let mut request = http::Request::builder()
        .method(http::Method::GET)
        .uri("/private")
        .body(http_body_util::Empty::<Bytes>::new())
        .expect("a request");
    request
        .extensions_mut()
        .insert(Approved(principal(sub), None));
    let mut service = warp::service(app);
    tower_service::Service::call(&mut service, request)
        .await
        .expect("an answer")
        .status()
}

#[tokio::test]
async fn a_caller_of_another_user_than_the_session_is_forbidden_by_protect() {
    let status = behind_session("ada", private(found("grace"))).await;

    assert_eq!(status, StatusCode::FORBIDDEN);
}

#[tokio::test]
async fn a_caller_of_another_user_than_the_session_is_forbidden_by_extract() {
    let status = behind_session("ada", extracted_get(found("grace"))).await;

    assert_eq!(status, StatusCode::FORBIDDEN);
}

#[tokio::test]
async fn a_caller_of_the_same_user_as_the_session_reaches_the_handler() {
    let status = behind_session("ada", private(found("ada"))).await;

    assert_eq!(status, StatusCode::OK);
}

#[tokio::test]
async fn a_caller_of_the_same_user_as_the_session_reaches_the_extracted_handler() {
    let status = behind_session("ada", extracted_get(found("ada"))).await;

    assert_eq!(status, StatusCode::OK);
}
