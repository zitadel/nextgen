//! Callback, renewal, logout and logout messages through Actix.

use actix_web::dev::ServiceResponse;
use actix_web::http::header::{COOKIE, SET_COOKIE};
use actix_web::{App, test, web};
use serde_json::json;
use zitadel_auth::actix::{
    ZitadelActixRequire, ZitadelActixRoutes, ZitadelActixSession, ZitadelActixUserSession,
};
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::dialect::ZitadelDialect as _;
use zitadel_auth::port::ZitadelHttpClient as _;
use zitadel_auth::session::ZitadelMemoryStore;
use zitadel_auth::testkit::{ZitadelFakeIssuer, ZitadelFakeUser, ZitadelFixedClock};

const NOW: u64 = 1_800_000_000;

fn auth(stored: bool) -> (ZitadelAuth, ZitadelFakeIssuer, ZitadelFixedClock) {
    let variables = [
        ("ZITADEL_ISSUER", ZitadelFakeIssuer::ISSUER),
        ("ZITADEL_CLIENT_ID", "client"),
        ("ZITADEL_REDIRECT_URL", "http://localhost/auth/callback"),
        ("ZITADEL_SECRET", "0123456789abcdef0123456789abcdef"),
        ("ZITADEL_SESSION_IDLE", "36000"),
        ("ZITADEL_SESSION_MAX", "36000"),
    ]
    .map(|(k, v)| (k.into(), v.into()));
    let clock = ZitadelFixedClock::at(NOW);
    let issuer = ZitadelFakeIssuer::new(clock.clone());
    issuer.sign_in(ZitadelFakeUser::new("ada"));
    let mut builder =
        ZitadelAuth::builder(ZitadelAuthConfig::from_env(variables).expect("settings"))
            .http_client(issuer.clone())
            .clock(clock.clone());
    if stored {
        builder = builder.session_store(ZitadelMemoryStore::default());
    }
    (builder.build().expect("builds"), issuer, clock)
}

fn cookies<B>(response: &ServiceResponse<B>) -> String {
    response
        .headers()
        .get_all(SET_COOKIE)
        .filter_map(|v| v.to_str().ok()?.split(';').next())
        .filter(|pair| !pair.ends_with('='))
        .collect::<Vec<_>>()
        .join("; ")
}

async fn me(session: ZitadelActixUserSession) -> String {
    session.user_id.to_string()
}

macro_rules! app {
    ($auth:expr) => {
        test::init_service(
            App::new()
                .configure(ZitadelActixRoutes::new($auth.clone()).configure())
                .service(
                    web::resource("/me")
                        .wrap(ZitadelActixRequire::new($auth.guards().login().unwrap()))
                        .to(me),
                )
                .wrap(ZitadelActixSession::new($auth.clone())),
        )
        .await
    };
}

/// Logs in and returns the cookies of the session.
macro_rules! log_in {
    ($app:expr, $issuer:expr) => {{
        let start = test::TestRequest::get().uri("/auth/login").to_request();
        let started = test::call_service(&$app, start).await;
        let page = started
            .headers()
            .get("location")
            .unwrap()
            .to_str()
            .unwrap()
            .to_owned();
        let callback = format!("/auth/callback?{}", $issuer.authorize(&page));
        let request = test::TestRequest::get()
            .uri(&callback)
            .insert_header((COOKIE, cookies(&started)))
            .to_request();
        let finished = test::call_service(&$app, request).await;
        assert!(finished.status().is_redirection(), "{}", finished.status());
        cookies(&finished)
    }};
}

macro_rules! get_me {
    ($app:expr, $cookie:expr) => {{
        let request = test::TestRequest::get()
            .uri("/me")
            .insert_header((COOKIE, $cookie.clone()))
            .to_request();
        test::call_service(&$app, request).await
    }};
}

#[actix_web::test]
async fn the_callback_starts_a_session() {
    let (auth, issuer, _) = auth(false);
    let app = app!(auth);
    let cookie = log_in!(app, issuer);

    let response = get_me!(app, cookie);

    assert_eq!(response.status().as_u16(), 200);
    assert_eq!(test::read_body(response).await, "ada");
}

#[actix_web::test]
async fn an_expired_token_is_renewed_and_written_back() {
    let (auth, issuer, clock) = auth(false);
    let app = app!(auth);
    let cookie = log_in!(app, issuer);
    clock.advance(std::time::Duration::from_secs(7200));

    let response = get_me!(app, cookie);

    assert_eq!(response.status().as_u16(), 200);
    assert_ne!(cookies(&response), "");
}

#[actix_web::test]
async fn logout_clears_the_session_and_goes_to_the_server() {
    let (auth, issuer, _) = auth(false);
    let app = app!(auth);
    let cookie = log_in!(app, issuer);
    let request = test::TestRequest::post()
        .uri("/auth/logout")
        .insert_header((COOKIE, cookie))
        .to_request();

    let response = test::call_service(&app, request).await;

    let location = response
        .headers()
        .get("location")
        .unwrap()
        .to_str()
        .unwrap();
    assert!(
        location.starts_with("https://issuer.test/logout"),
        "{location}"
    );
    assert!(
        response
            .headers()
            .get_all(SET_COOKIE)
            .any(|v| v.to_str().unwrap().starts_with("zitadel-session=;"))
    );
}

#[actix_web::test]
async fn a_logout_message_ends_the_stored_session() {
    let (auth, issuer, _) = auth(true);
    let app = app!(auth);
    let cookie = log_in!(app, issuer);
    let token = issuer
        .sign(
            "logout+jwt",
            &json!({"iss": ZitadelFakeIssuer::ISSUER, "aud": "client", "sub": "ada",
                    "iat": NOW, "exp": NOW + 120, "jti": "one",
                    "events": {"http://schemas.openid.net/event/backchannel-logout": {}}}),
        )
        .await;
    let request = test::TestRequest::post()
        .uri("/auth/backchannel-logout")
        .insert_header(("content-type", "application/x-www-form-urlencoded"))
        .set_payload(format!("logout_token={token}"))
        .to_request();

    let sent = test::call_service(&app, request).await;

    assert_eq!(sent.status().as_u16(), 200);
    assert_ne!(get_me!(app, cookie).status().as_u16(), 200);
}

async fn refresh_token(session: ZitadelActixUserSession) -> String {
    let token = session.tokens.refresh_token.as_ref();
    token.map_or_else(String::new, |token| token.reveal().to_owned())
}

#[actix_web::test]
async fn a_refused_renewal_clears_the_cookie_of_a_stored_session() {
    let (auth, issuer, clock) = auth(true);
    let app = test::init_service(
        App::new()
            .configure(ZitadelActixRoutes::new(auth.clone()).configure())
            .service(
                web::resource("/me")
                    .wrap(ZitadelActixRequire::new(auth.guards().login().unwrap()))
                    .to(refresh_token),
            )
            .wrap(ZitadelActixSession::new(auth.clone())),
    )
    .await;
    let cookie = log_in!(app, issuer);
    let token = test::read_body(get_me!(app, cookie)).await;
    let revoke = http::Request::post(format!("{}/revoke", ZitadelFakeIssuer::ISSUER))
        .body(bytes::Bytes::from([&b"token="[..], &token].concat()))
        .unwrap();
    issuer.send(revoke).await.unwrap();
    clock.advance(std::time::Duration::from_secs(7200));

    let response = get_me!(app, cookie);

    assert!(
        response
            .headers()
            .get_all(SET_COOKIE)
            .any(|v| v.to_str().unwrap().starts_with("zitadel-session=;"))
    );
}

#[actix_web::test]
async fn the_paths_of_the_hosted_login_reach_the_server() {
    let transport = zitadel_auth::testkit::ZitadelScriptedTransport::default();
    let config = zitadel_auth::config::ZitadelAuthConfig::hosted(
        "https://zitadel.test".parse().unwrap(),
        "abc".parse().unwrap(),
        zitadel_auth::credential::ZitadelSecret::new("x"),
    );
    let auth = ZitadelAuth::builder(config)
        .http_client(transport.clone())
        .build()
        .unwrap();
    let app = actix_web::test::init_service(
        actix_web::App::new().configure(ZitadelActixRoutes::new(auth).configure()),
    )
    .await;
    for (path, upstream) in [
        ("/__nextgen/api/v1/x", "/api/v1/x"),
        (
            "/.well-known/oauth-authorization-server/__nextgen/oauth/abc",
            "/.well-known/oauth-authorization-server/oauth/abc",
        ),
    ] {
        transport.answer(200, &serde_json::json!({}));
        let request = actix_web::test::TestRequest::get().uri(path).to_request();

        let answer = actix_web::test::call_service(&app, request).await;

        assert_eq!(answer.status().as_u16(), 200, "{path}");
        let (_, address, _) = transport.requests().pop().unwrap();
        assert_eq!(address, format!("https://zitadel.test{upstream}"));
    }
}

/// A hosted application with a public and a guarded page.
macro_rules! hosted_app {
    ($transport:expr) => {{
        let config = zitadel_auth::config::ZitadelAuthConfig::hosted(
            "https://zitadel.test".parse().unwrap(),
            "abc".parse().unwrap(),
            zitadel_auth::credential::ZitadelSecret::new("x"),
        );
        let auth = ZitadelAuth::builder(config)
            .http_client($transport.clone())
            .build()
            .unwrap();
        test::init_service(
            App::new()
                .service(
                    web::resource("/me")
                        .wrap(ZitadelActixRequire::new(auth.guards().login().unwrap()))
                        .to(me),
                )
                .service(web::resource("/public").to(|| async { "public" }))
                .wrap(ZitadelActixSession::new(auth)),
        )
        .await
    }};
}

const LIVE: &str = r#"{"session_id":"s","user_id":"ada","project_id":"abc"}"#;

fn carrying(path: &str, cookie: &str) -> test::TestRequest {
    test::TestRequest::get()
        .uri(path)
        .insert_header(("host", "app.test"))
        .insert_header((COOKIE, format!("{cookie}=tok")))
}

#[actix_web::test]
async fn a_hosted_server_that_cannot_be_asked_keeps_public_pages() {
    let transport = zitadel_auth::testkit::ZitadelScriptedTransport::default();
    let app = hosted_app!(transport);
    for (path, status) in [("/public", 200), ("/me", 503)] {
        let before = transport.requests().len();
        transport.answer(500, &json!({}));
        let request = carrying(path, "__Host-zitadel_session_abc").to_request();

        let answer = test::call_service(&app, request).await;

        assert_eq!(answer.status().as_u16(), status, "{path}");
        assert_eq!(cookies(&answer), "", "{path}");
        assert_eq!(transport.requests().len(), before + 1, "{path}");
    }
}

#[actix_web::test]
async fn a_copied_shared_session_is_for_one_browser() {
    let transport = zitadel_auth::testkit::ZitadelScriptedTransport::default();
    let app = hosted_app!(transport);
    transport.answer(200, &serde_json::from_str(LIVE).unwrap());
    let request = carrying("/me", "__Host-zitadel_session").to_request();

    let answer = test::call_service(&app, request).await;

    assert_eq!(answer.status().as_u16(), 200);
    assert_eq!(cookies(&answer), "__Host-zitadel_session_abc=tok");
    assert_eq!(
        answer.headers().get("cache-control").unwrap(),
        "private, no-store"
    );
}

#[actix_web::test]
async fn a_forwarded_host_is_not_believed_without_trust() {
    let transport = zitadel_auth::testkit::ZitadelScriptedTransport::default();
    let app = hosted_app!(transport);
    transport.answer(200, &serde_json::from_str(LIVE).unwrap());
    let request = carrying("/me", "__Host-zitadel_session")
        .insert_header(("x-forwarded-host", "127.0.0.1"))
        .insert_header(("x-forwarded-proto", "http"))
        .to_request();

    let answer = test::call_service(&app, request).await;

    assert_eq!(cookies(&answer), "__Host-zitadel_session_abc=tok");
}

#[actix_web::test]
async fn refuses_a_session_of_another_user_behind_a_resource_guard() {
    let (auth, issuer, _) = auth(false);
    let app = app!(auth);
    let cookie = log_in!(app, issuer);
    let bob = zitadel_auth::guard::from_fn(|_| async {
        let claims = json!({"sub": "bob", "sid": "s"});
        let claims = claims.as_object().cloned().unwrap_or_default();
        let mut proceed = zitadel_auth::guard::ZitadelProceed::default();
        proceed.principal = zitadel_auth::dialect::ZitadelV4Dialect
            .principal(&claims.into())
            .ok();
        zitadel_auth::guard::ZitadelGuardResult::Proceed(proceed)
    });
    let guarded = test::init_service(
        App::new().service(
            web::resource("/me")
                .wrap(ZitadelActixSession::new(auth.clone()))
                .wrap(ZitadelActixRequire::new(bob))
                .to(me),
        ),
    )
    .await;

    let response = get_me!(guarded, cookie);

    assert_eq!(response.status().as_u16(), 403);
}
