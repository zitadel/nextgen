use std::sync::Arc;

use async_trait::async_trait;
use rocket::http::{Header, Status};
use rocket::local::asynchronous::Client;
use rocket::{Build, Rocket, get, routes};
use serde_json::json;

use super::*;
use crate::dialect::{ZitadelDialect as _, ZitadelV5Dialect};
use crate::failure::ZitadelAuthError;
use crate::guard::{
    ZitadelGuard, ZitadelGuardRequest, ZitadelGuardResult, ZitadelProceed, ZitadelRefuse,
    ZitadelRejectGuard, from_fn,
};
use crate::rocket::ZitadelRocketPrincipal;

#[get("/private")]
#[allow(clippy::needless_pass_by_value)]
fn private(caller: ZitadelRocketPrincipal) -> String {
    caller.principal().id().to_string()
}

fn principal(sub: &str) -> crate::dialect::ZitadelPrincipal {
    let claims = json!({"sub": sub, "sid": "s"});
    let claims = claims.as_object().cloned().unwrap_or_default();
    ZitadelV5Dialect
        .principal(&claims.into())
        .expect("a principal")
}

fn rocket(guard: impl ZitadelGuard + 'static) -> Rocket<Build> {
    rocket::build().mount(
        "/",
        ZitadelRocketRequire::new(guard).protect(routes![private]),
    )
}

fn found(sub: &'static str) -> impl ZitadelGuard {
    from_fn(move |_: ZitadelGuardRequest| async move {
        ZitadelGuardResult::Proceed(ZitadelProceed {
            principal: Some(principal(sub)),
            ..ZitadelProceed::default()
        })
    })
}

#[test]
fn a_refusal_keeps_its_status_and_headers_and_an_empty_body() {
    rocket::async_test(async {
        let client = Client::untracked(rocket(ZitadelRejectGuard::new(Arc::new(ZitadelV5Dialect))))
            .await
            .expect("a client");

        let answer = client.get("/private").dispatch().await;

        assert_eq!(answer.status(), Status::Unauthorized);
        assert!(answer.headers().get_one("www-authenticate").is_some());
        assert_eq!(
            answer.into_bytes().await.unwrap_or_default(),
            Vec::<u8>::new()
        );
    });
}

#[test]
fn a_caller_reaches_the_route() {
    rocket::async_test(async {
        let client = Client::untracked(rocket(found("ada")))
            .await
            .expect("a client");

        let answer = client.get("/private").dispatch().await;

        assert_eq!(answer.status(), Status::Ok);
        assert_eq!(answer.into_string().await.as_deref(), Some("ada"));
    });
}

#[test]
fn a_refused_permission_is_forbidden() {
    rocket::async_test(async {
        let guard = from_fn(|_: ZitadelGuardRequest| async {
            ZitadelGuardResult::Refuse(ZitadelRefuse::from(ZitadelAuthError::permission_missing(
                Vec::new(),
            )))
        });
        let client = Client::untracked(rocket(guard)).await.expect("a client");

        let answer = client.get("/private").dispatch().await;

        assert_eq!(answer.status(), Status::Forbidden);
    });
}

#[test]
fn the_headers_and_cookies_of_the_guard_reach_the_client() {
    rocket::async_test(async {
        let guard = from_fn(|_: ZitadelGuardRequest| async {
            let mut headers = http::HeaderMap::new();
            headers.insert("x-proof", http::HeaderValue::from_static("1"));
            ZitadelGuardResult::Proceed(ZitadelProceed {
                principal: Some(principal("ada")),
                headers,
                cookies: vec![http::HeaderValue::from_static("renewed=1; Path=/")],
                ..ZitadelProceed::default()
            })
        });
        let client = Client::untracked(rocket(guard)).await.expect("a client");

        let answer = client.get("/private").dispatch().await;

        assert_eq!(answer.status(), Status::Ok);
        assert_eq!(answer.headers().get_one("x-proof"), Some("1"));
        assert!(
            answer
                .headers()
                .get_one("set-cookie")
                .is_some_and(|c| c.starts_with("renewed=1"))
        );
    });
}

struct Limited;

#[async_trait]
impl ZitadelGuard for Limited {
    async fn decide(&self, _: ZitadelGuardRequest) -> ZitadelGuardResult {
        ZitadelGuardResult::Proceed(ZitadelProceed::default())
    }

    fn body_limit(&self) -> usize {
        4
    }
}

#[test]
fn a_guard_that_reads_the_body_fails_closed() {
    rocket::async_test(async {
        let client = Client::untracked(rocket(Limited)).await.expect("a client");

        let answer = client
            .get("/private")
            .header(Header::new("content-length", "0"))
            .dispatch()
            .await;

        assert_eq!(answer.status(), Status::InternalServerError);
    });
}
