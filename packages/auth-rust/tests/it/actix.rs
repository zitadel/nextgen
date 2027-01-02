//! The actix wrapper against a login server in memory.

mod flows;

use actix_web::http::StatusCode;
use actix_web::{App, HttpResponse, test, web};
use http::HeaderValue;
use zitadel_auth::actix::{ZitadelActixRequire, ZitadelActixRoutes};
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::credential::ZitadelSecret;
use zitadel_auth::failure::ZitadelAuthError;
use zitadel_auth::guard::{ZitadelGuardResult, ZitadelProceed, ZitadelRefuse, from_fn};
use zitadel_auth::login::ZitadelRedirect;
use zitadel_auth::testkit::{ZitadelFakeIssuer, ZitadelFixedClock, ZitadelScriptedTransport};

fn auth() -> ZitadelAuth {
    let variables = [
        ("ZITADEL_ISSUER", ZitadelFakeIssuer::ISSUER),
        ("ZITADEL_CLIENT_ID", "client"),
        ("ZITADEL_REDIRECT_URL", "http://localhost/auth/callback"),
        ("ZITADEL_SECRET", "0123456789abcdef0123456789abcdef"),
        ("ZITADEL_SESSION_IDLE", "600"),
        ("ZITADEL_SESSION_MAX", "3600"),
    ]
    .map(|(k, v)| (k.into(), v.into()));
    let clock = ZitadelFixedClock::at(1_800_000_000);
    ZitadelAuth::builder(ZitadelAuthConfig::from_env(variables).expect("settings"))
        .http_client(ZitadelFakeIssuer::new(clock.clone()))
        .clock(clock)
        .build()
        .expect("builds")
}

#[actix_web::test]
async fn the_login_route_sends_the_browser_to_the_login_server() {
    let app =
        test::init_service(App::new().configure(ZitadelActixRoutes::new(auth()).configure())).await;
    let request = test::TestRequest::get().uri("/auth/login").to_request();
    let response = test::call_service(&app, request).await;
    assert!(response.status().is_redirection());
    let location = response
        .headers()
        .get("location")
        .unwrap()
        .to_str()
        .unwrap();
    assert!(
        location.starts_with("https://issuer.test/authorize"),
        "{location}"
    );
}

#[actix_web::test]
async fn a_guarded_page_refuses_a_request_without_a_session() {
    let auth = auth();
    let guard = ZitadelActixRequire::new(auth.guards().login().unwrap());
    let app = test::init_service(
        App::new().service(web::resource("/private").wrap(guard).to(HttpResponse::Ok)),
    )
    .await;
    let request = test::TestRequest::post().uri("/private").to_request();
    let response = test::call_service(&app, request).await;
    assert_eq!(response.status(), StatusCode::UNAUTHORIZED);
}

#[actix_web::test]
async fn a_guarded_page_sends_a_page_load_to_the_login_server() {
    let auth = auth();
    let guard = ZitadelActixRequire::new(auth.guards().login().unwrap());
    let app = test::init_service(
        App::new().service(web::resource("/private").wrap(guard).to(HttpResponse::Ok)),
    )
    .await;
    let request = test::TestRequest::get()
        .uri("/private")
        .insert_header(("accept", "text/html"))
        .to_request();
    let response = test::call_service(&app, request).await;
    assert_eq!(response.status(), StatusCode::FOUND);
}

#[actix_web::test]
async fn a_guard_cookie_is_secure_except_on_the_own_machine() {
    let proceeds = || {
        ZitadelActixRequire::new(from_fn(|_| async {
            let mut proceed = ZitadelProceed::default();
            proceed.cookies.push(HeaderValue::from_static("a=1"));
            ZitadelGuardResult::Proceed(proceed)
        }))
    };
    let redirects = || {
        ZitadelActixRequire::new(from_fn(|_| async {
            let cookies = vec![HeaderValue::from_static("a=1")];
            ZitadelGuardResult::Redirect(ZitadelRedirect::new("/in", cookies).unwrap())
        }))
    };
    let refuses = || {
        ZitadelActixRequire::new(from_fn(|_| async {
            let mut refuse = ZitadelRefuse::from(ZitadelAuthError::login_required(None));
            refuse
                .headers
                .insert("set-cookie", HeaderValue::from_static("a=1"));
            ZitadelGuardResult::Refuse(refuse)
        }))
    };
    let app = test::init_service(
        App::new()
            .service(
                web::resource("/proceed")
                    .wrap(proceeds())
                    .to(HttpResponse::Ok),
            )
            .service(
                web::resource("/redirect")
                    .wrap(redirects())
                    .to(HttpResponse::Ok),
            )
            .service(
                web::resource("/refuse")
                    .wrap(refuses())
                    .to(HttpResponse::Ok),
            ),
    )
    .await;
    for path in ["/proceed", "/redirect", "/refuse"] {
        for (host, expected) in [("app.test", "a=1; Secure"), ("localhost:8080", "a=1")] {
            let request = test::TestRequest::get()
                .uri(path)
                .insert_header(("host", host))
                .to_request();
            let response = test::call_service(&app, request).await;
            let cookie = response.headers().get("set-cookie").unwrap();
            assert_eq!(cookie.to_str().unwrap(), expected, "{path} on {host}");
        }
    }
}

/// HTTP/2 names the host in the address and sends no `Host` header.
#[actix_web::test]
async fn a_request_without_a_host_header_is_read_by_its_address() {
    let config = ZitadelAuthConfig::hosted(
        "https://zitadel.test".parse().unwrap(),
        "abc".parse().unwrap(),
        ZitadelSecret::new("x"),
    );
    let auth = ZitadelAuth::builder(config)
        .http_client(ZitadelScriptedTransport::default())
        .build()
        .unwrap();
    let app =
        test::init_service(App::new().configure(ZitadelActixRoutes::new(auth).configure())).await;
    let request = test::TestRequest::post()
        .uri("http://app.test/auth/logout")
        .insert_header(("origin", "http://app.test"))
        .to_request();
    let response = test::call_service(&app, request).await;
    assert_ne!(response.status(), StatusCode::FORBIDDEN);
}
