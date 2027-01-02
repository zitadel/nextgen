use rocket::http::{Header, Status};
use rocket::local::asynchronous::Client;
use rocket::{Build, Rocket, catch, catchers, get, routes};
use serde_json::json;

use crate::dialect::{ZitadelDialect as _, ZitadelV5Dialect};
use crate::failure::ZitadelAuthError;
use crate::guard::{
    ZitadelAllGuards, ZitadelGuard, ZitadelGuardRequest, ZitadelGuardResult,
    ZitadelPermissionGuard, ZitadelProceed, ZitadelRejectGuard, from_fn,
};
use crate::rocket::{ZitadelRocketPrincipal, ZitadelRocketRequire, ZitadelRocketSetupError};
use crate::testkit::callers::{named_caller, role_guard, scope_guard};
use std::sync::Arc;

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

fn admin_or(sub: &'static str) -> impl ZitadelGuard {
    from_fn(move |request: ZitadelGuardRequest| async move {
        if request.parts.headers.contains_key("x-admin") {
            ZitadelGuardResult::Proceed(ZitadelProceed {
                principal: Some(principal(sub)),
                ..ZitadelProceed::default()
            })
        } else {
            ZitadelGuardResult::refuse(ZitadelAuthError::permission_missing(Vec::new()))
        }
    })
}

#[get("/private")]
#[allow(clippy::needless_pass_by_value)]
fn private(caller: ZitadelRocketPrincipal) -> String {
    caller.principal().id().to_string()
}

#[get("/item/<id>")]
#[allow(clippy::needless_pass_by_value)]
fn item(id: u32, caller: ZitadelRocketPrincipal) -> String {
    format!("guarded {id} {}", caller.principal().id())
}

#[get("/item/<name>", rank = 5)]
fn fallback(name: &str, caller: Option<ZitadelRocketPrincipal>) -> String {
    format!(
        "fallback {name} {:?}",
        caller.map(|c| c.principal().id().to_string())
    )
}

#[catch(401)]
fn unauthorized() -> &'static str {
    "catcher"
}

fn app(guard: impl ZitadelGuard + 'static) -> Rocket<Build> {
    rocket::build()
        .attach(ZitadelRocketRequire::fairing())
        .mount(
            "/",
            ZitadelRocketRequire::new(guard)
                .protect(routes![private])
                .expect("a guard that does not read the body"),
        )
}

#[test]
fn a_body_guard_is_refused_at_setup() {
    struct Reads;

    #[rocket::async_trait]
    impl ZitadelGuard for Reads {
        async fn decide(&self, _: ZitadelGuardRequest) -> ZitadelGuardResult {
            ZitadelGuardResult::Proceed(ZitadelProceed::default())
        }

        fn body_limit(&self) -> usize {
            1024
        }
    }

    let refused = ZitadelRocketRequire::new(Reads).protect(routes![private]);

    assert_eq!(refused.err(), Some(ZitadelRocketSetupError::BodyGuard));
}

#[test]
fn a_caller_reaches_the_route() {
    rocket::async_test(async {
        let client = Client::untracked(app(found("alice")))
            .await
            .expect("a client");

        let answer = client.get("/private").dispatch().await;

        assert_eq!(answer.status(), Status::Ok);
        assert_eq!(
            answer.into_string().await.as_deref(),
            Some(principal("alice").id().to_string().as_str())
        );
    });
}

#[test]
fn a_second_guard_of_another_caller_is_refused() {
    rocket::async_test(async {
        let inner = ZitadelRocketRequire::new(admin_or("bob"))
            .protect(routes![private])
            .expect("a guard that does not read the body");
        let app = rocket::build()
            .attach(ZitadelRocketRequire::fairing())
            .mount(
                "/",
                ZitadelRocketRequire::new(found("alice"))
                    .protect(inner)
                    .expect("setup"),
            );
        let client = Client::untracked(app).await.expect("a client");

        let answer = client
            .get("/private")
            .header(Header::new("x-admin", "yes"))
            .dispatch()
            .await;

        assert_eq!(answer.status(), Status::Forbidden);
    });
}

#[test]
fn a_second_guard_of_the_same_caller_is_admitted() {
    rocket::async_test(async {
        let inner = ZitadelRocketRequire::new(admin_or("alice"))
            .protect(routes![private])
            .expect("setup");
        let app = rocket::build()
            .attach(ZitadelRocketRequire::fairing())
            .mount(
                "/",
                ZitadelRocketRequire::new(found("alice"))
                    .protect(inner)
                    .expect("setup"),
            );
        let client = Client::untracked(app).await.expect("a client");

        let answer = client
            .get("/private")
            .header(Header::new("x-admin", "yes"))
            .dispatch()
            .await;

        assert_eq!(answer.status(), Status::Ok);
    });
}

#[test]
fn a_forward_does_not_leak_the_caller_to_an_unguarded_route() {
    rocket::async_test(async {
        let app = rocket::build()
            .attach(ZitadelRocketRequire::fairing())
            .mount(
                "/",
                ZitadelRocketRequire::new(found("alice"))
                    .protect(routes![item])
                    .expect("setup"),
            )
            .mount("/", routes![fallback]);
        let client = Client::untracked(app).await.expect("a client");

        let body = client.get("/item/abc").dispatch().await.into_string().await;

        assert_eq!(body.as_deref(), Some("fallback abc None"));
    });
}

#[test]
fn a_refusal_goes_through_the_catchers_of_the_application() {
    rocket::async_test(async {
        let app = rocket::build()
            .attach(ZitadelRocketRequire::fairing())
            .mount(
                "/",
                ZitadelRocketRequire::new(ZitadelRejectGuard::new(std::sync::Arc::new(
                    ZitadelV5Dialect,
                )))
                .protect(routes![private])
                .expect("setup"),
            )
            .register("/", catchers![unauthorized]);
        let client = Client::untracked(app).await.expect("a client");

        let answer = client.get("/private").dispatch().await;

        assert_eq!(answer.into_string().await.as_deref(), Some("catcher"));
    });
}

#[test]
fn an_invalid_host_is_a_bad_request_and_the_guard_does_not_run() {
    use std::sync::{Arc, Mutex};

    rocket::async_test(async {
        let seen = Arc::new(Mutex::new(Vec::<String>::new()));
        let recorder = Arc::clone(&seen);
        let guard = from_fn(move |request: ZitadelGuardRequest| {
            let recorder = Arc::clone(&recorder);
            async move {
                recorder
                    .lock()
                    .unwrap_or_else(std::sync::PoisonError::into_inner)
                    .push(request.parts.uri.to_string());
                ZitadelGuardResult::refuse(ZitadelAuthError::permission_missing(Vec::new()))
            }
        });
        let client = Client::untracked(app(guard)).await.expect("a client");

        let answer = client
            .get("/private?x=1")
            .header(Header::new("host", "a b"))
            .dispatch()
            .await;

        assert_eq!(answer.status(), Status::BadRequest);
        assert!(
            seen.lock()
                .unwrap_or_else(std::sync::PoisonError::into_inner)
                .is_empty()
        );
    });
}

#[test]
fn a_gate_on_the_path_answers_the_requested_path_and_not_a_host_rebuilt_one() {
    use std::sync::{Arc, Mutex};

    rocket::async_test(async {
        let seen = Arc::new(Mutex::new(Vec::new()));
        let recorder = Arc::clone(&seen);
        let gate = from_fn(move |request: ZitadelGuardRequest| {
            let recorder = Arc::clone(&recorder);
            async move {
                recorder
                    .lock()
                    .unwrap_or_else(std::sync::PoisonError::into_inner)
                    .push(request.parts.uri.to_string());
                ZitadelGuardResult::Proceed(ZitadelProceed::default())
            }
        });
        let client = Client::untracked(app(gate)).await.expect("a client");

        let answer = client
            .get("/private?x=1")
            .header(Header::new("host", "localhost"))
            .dispatch()
            .await;

        assert_eq!(answer.status(), Status::Unauthorized);
        assert_eq!(
            seen.lock()
                .unwrap_or_else(std::sync::PoisonError::into_inner)
                .as_slice(),
            ["/private?x=1"]
        );
    });
}

#[test]
fn a_chain_of_guards_refuses_a_second_caller_in_one_decision() {
    rocket::async_test(async {
        let chain = ZitadelAllGuards::new(vec![
            std::sync::Arc::new(found("alice")) as std::sync::Arc<dyn ZitadelGuard>,
            std::sync::Arc::new(found("bob")) as std::sync::Arc<dyn ZitadelGuard>,
        ])
        .expect("a chain of two guards");
        let client = Client::untracked(app(chain)).await.expect("a client");

        let answer = client.get("/private").dispatch().await;

        assert_ne!(answer.status(), Status::Ok);
    });
}

#[test]
fn a_protected_route_without_the_fairing_is_a_server_error() {
    rocket::async_test(async {
        let app = rocket::build().mount(
            "/",
            ZitadelRocketRequire::new(found("alice"))
                .protect(routes![private])
                .expect("setup"),
        );
        let client = Client::untracked(app).await.expect("a client");

        let answer = client.get("/private").dispatch().await;

        assert_eq!(answer.status(), Status::InternalServerError);
    });
}

fn gated(second: ZitadelPermissionGuard) -> ZitadelAllGuards {
    ZitadelAllGuards::new([
        Arc::new(named_caller()) as Arc<dyn ZitadelGuard>,
        Arc::new(second),
    ])
    .expect("guards")
}

async fn rocket_status(guard: ZitadelAllGuards, user: Option<&'static str>) -> Status {
    let client = Client::untracked(app(guard)).await.expect("a client");
    let mut request = client.get("/private");
    if let Some(user) = user {
        request = request.header(Header::new("x-user", user));
    }
    request.dispatch().await.status()
}

#[test]
fn an_anonymous_caller_is_refused_before_the_role_check() {
    rocket::async_test(async {
        assert_eq!(
            rocket_status(gated(role_guard("admin")), None).await,
            Status::Unauthorized
        );
    });
}

#[test]
fn a_caller_without_the_role_is_forbidden() {
    rocket::async_test(async {
        assert_eq!(
            rocket_status(gated(role_guard("admin")), Some("reader")).await,
            Status::Forbidden
        );
    });
}

#[test]
fn a_caller_with_the_role_reaches_the_handler() {
    rocket::async_test(async {
        assert_eq!(
            rocket_status(gated(role_guard("admin")), Some("admin")).await,
            Status::Ok
        );
    });
}

#[test]
fn a_caller_without_the_scope_is_forbidden() {
    rocket::async_test(async {
        assert_eq!(
            rocket_status(gated(scope_guard("orders:write")), Some("admin")).await,
            Status::Forbidden
        );
    });
}

#[test]
fn a_caller_with_the_scope_reaches_the_handler() {
    rocket::async_test(async {
        assert_eq!(
            rocket_status(gated(scope_guard("orders:read")), Some("admin")).await,
            Status::Ok
        );
    });
}
