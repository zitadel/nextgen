//! Callback, renewal, logout and logout messages through Actix.

use actix_web::dev::ServiceResponse;
use actix_web::http::header::{COOKIE, SET_COOKIE};
use actix_web::{App, test, web};
use serde_json::json;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::session::ZitadelMemoryStore;
use zitadel_auth::testkit::{ZitadelFakeIssuer, ZitadelFakeUser, ZitadelFixedClock};
use zitadel_auth_actix::{
    ZitadelCurrentSession, ZitadelRequire, ZitadelSessionMiddleware, configure,
};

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

async fn me(session: ZitadelCurrentSession) -> String {
    session.user_id.to_string()
}

macro_rules! app {
    ($auth:expr) => {
        test::init_service(
            App::new()
                .configure(configure($auth.clone()))
                .service(
                    web::resource("/me")
                        .wrap(ZitadelRequire::new($auth.guards().login().unwrap()))
                        .to(me),
                )
                .wrap(ZitadelSessionMiddleware::new($auth.clone())),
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
