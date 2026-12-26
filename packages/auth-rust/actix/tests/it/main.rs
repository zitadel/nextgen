//! The actix wrapper against a login server in memory.

mod flows;

use actix_web::http::StatusCode;
use actix_web::{App, HttpResponse, test, web};
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::testkit::{ZitadelFakeIssuer, ZitadelFixedClock};
use zitadel_auth_actix::{ZitadelRequire, configure};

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
    let app = test::init_service(App::new().configure(configure(auth()))).await;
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
    let guard = ZitadelRequire::new(auth.guards().login().unwrap());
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
    let guard = ZitadelRequire::new(auth.guards().login().unwrap());
    let app = test::init_service(
        App::new().service(web::resource("/private").wrap(guard).to(HttpResponse::Ok)),
    )
    .await;
    let request = test::TestRequest::get().uri("/private").to_request();
    let response = test::call_service(&app, request).await;
    assert_eq!(response.status(), StatusCode::FOUND);
}
