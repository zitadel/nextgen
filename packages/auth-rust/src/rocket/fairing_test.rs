use std::sync::Arc;

use rocket::http::Status;
use rocket::local::asynchronous::Client;
use rocket::{Build, Rocket, catch, catchers, get, routes};
use serde_json::json;

use crate::dialect::{ZitadelDialect as _, ZitadelV5Dialect};
use crate::guard::{
    ZitadelGuard, ZitadelGuardRequest, ZitadelGuardResult, ZitadelProceed, ZitadelRejectGuard,
    from_fn,
};
use crate::rocket::ZitadelRocketRequire;

fn principal(sub: &str) -> crate::dialect::ZitadelPrincipal {
    let claims = json!({"sub": sub, "sid": "s"});
    let claims = claims.as_object().cloned().unwrap_or_default();
    ZitadelV5Dialect
        .principal(&claims.into())
        .expect("a principal")
}

fn renewing(cookie: &'static str, headers: http::HeaderMap) -> impl ZitadelGuard {
    from_fn(move |_: ZitadelGuardRequest| {
        let headers = headers.clone();
        async move {
            ZitadelGuardResult::Proceed(ZitadelProceed {
                principal: Some(principal("alice")),
                cookies: vec![http::HeaderValue::from_static(cookie)],
                headers,
                ..ZitadelProceed::default()
            })
        }
    })
}

#[get("/fail")]
fn fail() -> Result<String, Status> {
    Err(Status::BadRequest)
}

#[get("/cached")]
fn cached() -> rocket::response::status::Custom<&'static str> {
    rocket::response::status::Custom(Status::Ok, "cached")
}

struct PublicCached;

impl<'r> rocket::response::Responder<'r, 'static> for PublicCached {
    fn respond_to(self, _: &'r rocket::Request<'_>) -> rocket::response::Result<'static> {
        rocket::Response::build()
            .raw_header("Cache-Control", "public, max-age=60")
            .sized_body(6, std::io::Cursor::new("cached"))
            .ok()
    }
}

#[get("/public")]
fn public_cached() -> PublicCached {
    PublicCached
}

#[catch(401)]
fn unauthorized() -> &'static str {
    "catcher"
}

fn app(guard: impl ZitadelGuard + 'static, routes: Vec<rocket::Route>) -> Rocket<Build> {
    rocket::build()
        .attach(ZitadelRocketRequire::fairing())
        .mount(
            "/",
            ZitadelRocketRequire::new(guard)
                .protect(routes)
                .expect("a guard that does not read the body"),
        )
}

#[test]
fn a_renewed_cookie_survives_a_failing_route() {
    rocket::async_test(async {
        let client = Client::untracked(app(
            renewing("zs=renewed; Path=/; HttpOnly", http::HeaderMap::new()),
            routes![fail],
        ))
        .await
        .expect("a client");

        let answer = client.get("/fail").dispatch().await;

        assert_eq!(answer.status(), Status::BadRequest);
        assert!(
            answer
                .headers()
                .get("set-cookie")
                .any(|c| c.contains("zs=renewed"))
        );
    });
}

#[test]
fn the_guard_cache_control_replaces_the_one_of_the_route() {
    rocket::async_test(async {
        let mut headers = http::HeaderMap::new();
        headers.insert(
            http::header::CACHE_CONTROL,
            http::HeaderValue::from_static("private, no-store"),
        );
        let client = Client::untracked(app(
            renewing("zs=renewed; Path=/", headers),
            routes![public_cached],
        ))
        .await
        .expect("a client");

        let answer = client.get("/public").dispatch().await;

        let values: Vec<String> = answer
            .headers()
            .get("cache-control")
            .map(str::to_owned)
            .collect();
        assert_eq!(values, vec!["private, no-store".to_owned()]);
    });
}

#[test]
fn a_refusal_carries_its_challenge_through_the_catcher() {
    rocket::async_test(async {
        let guard = ZitadelRejectGuard::new(Arc::new(ZitadelV5Dialect));
        let app = app(guard, routes![cached]).register("/", catchers![unauthorized]);
        let client = Client::untracked(app).await.expect("a client");

        let answer = client.get("/cached").dispatch().await;

        assert_eq!(answer.status(), Status::Unauthorized);
        assert_eq!(answer.into_string().await.as_deref(), Some("catcher"));
    });
}
