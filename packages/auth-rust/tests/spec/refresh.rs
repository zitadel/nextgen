//! Renewal of an access token that is about to expire.

use std::sync::Arc;
use std::sync::atomic::{AtomicU8, AtomicUsize, Ordering};
use std::time::{Duration, SystemTime, UNIX_EPOCH};

use async_trait::async_trait;
use axum::Router;
use bytes::Bytes;
use zitadel_auth::auth::ZitadelAuthBuilder;
use zitadel_auth::failure::ZitadelAuthError;
use zitadel_auth::port::{ZitadelHttpClient, ZitadelReqwestClient};
use zitadel_auth::session::ZitadelMemoryStore;
use zitadel_auth::testkit::ZitadelFixedClock;

use crate::fixture::{App, app_with};

const WORKS: u8 = 0;
const REFUSES: u8 = 1;
const DOWN: u8 = 2;

/// Counts the renewals, and can refuse or lose them.
#[derive(Clone)]
struct Faults {
    inner: Arc<ZitadelReqwestClient>,
    renewals: Arc<AtomicUsize>,
    mode: Arc<AtomicU8>,
}

#[async_trait]
impl ZitadelHttpClient for Faults {
    async fn send(
        &self,
        request: http::Request<Bytes>,
    ) -> Result<http::Response<Bytes>, ZitadelAuthError> {
        if String::from_utf8_lossy(request.body()).contains("grant_type=refresh_token") {
            self.renewals.fetch_add(1, Ordering::SeqCst);
            let fault = match self.mode.load(Ordering::SeqCst) {
                REFUSES => Some((400, r#"{"error":"invalid_grant"}"#)),
                DOWN => Some((503, "{}")),
                _ => None,
            };
            if let Some((status, answer)) = fault {
                return Ok(http::Response::builder()
                    .status(status)
                    .header("content-type", "application/json")
                    .body(Bytes::from(answer))
                    .expect("a fixed answer"));
            }
        }
        self.inner.send(request).await
    }
}

/// A logged-in user whose access token is due for a renewal.
async fn expiring(change: impl FnOnce(ZitadelAuthBuilder) -> ZitadelAuthBuilder) -> (App, Faults) {
    expiring_at("short", change).await
}

/// A logged-in user of `issuer`, whose access token is renewed as the clock of the test says.
async fn expiring_at(
    issuer: &str,
    change: impl FnOnce(ZitadelAuthBuilder) -> ZitadelAuthBuilder,
) -> (App, Faults) {
    let faults = Faults {
        inner: Arc::new(ZitadelReqwestClient::new().unwrap()),
        renewals: Arc::default(),
        mode: Arc::new(AtomicU8::new(WORKS)),
    };
    let transport = faults.clone();
    let mut app = app_with(issuer, |builder| change(builder.http_client(transport))).await;
    app.serve(Router::new().route("/orders", app.guarded()));
    assert_eq!(app.get("/orders").await.text().await.unwrap(), "ada");
    faults.renewals.store(0, Ordering::SeqCst);
    (app, faults)
}

async fn status(app: &App) -> u16 {
    let response = app.still.get(format!("{}/orders", app.url)).send().await;
    response.unwrap().status().as_u16()
}

fn clock() -> ZitadelFixedClock {
    let now = SystemTime::now().duration_since(UNIX_EPOCH).unwrap();
    ZitadelFixedClock::at(now.as_secs())
}

#[tokio::test]
async fn renews_once_for_parallel_requests() {
    let (app, faults) = expiring(|builder| builder).await;

    let all = tokio::join!(status(&app), status(&app), status(&app));

    assert_eq!(all, (200, 200, 200));
    assert_eq!(faults.renewals.load(Ordering::SeqCst), 1);
}

#[tokio::test]
async fn a_refused_renewal_ends_a_stored_session() {
    let (app, faults) =
        expiring(|builder| builder.session_store(ZitadelMemoryStore::default())).await;
    faults.mode.store(REFUSES, Ordering::SeqCst);

    assert_eq!(status(&app).await, 302);
}

#[tokio::test]
async fn keeps_a_cookie_session_while_its_refused_token_still_lasts() {
    let (app, faults) = expiring(|builder| builder).await;
    faults.mode.store(REFUSES, Ordering::SeqCst);

    assert_eq!(status(&app).await, 200);
}

#[tokio::test]
async fn a_refused_renewal_ends_a_cookie_session_after_its_token_expired() {
    let clock = clock();
    let shared = clock.clone();
    let (app, faults) = expiring(|builder| builder.clock(shared)).await;
    faults.mode.store(REFUSES, Ordering::SeqCst);
    clock.advance(Duration::from_secs(120));

    assert_eq!(status(&app).await, 302);
}

#[tokio::test]
async fn keeps_the_session_when_the_server_cannot_be_reached() {
    let clock = clock();
    let shared = clock.clone();
    let (app, faults) = expiring(|builder| builder.clock(shared)).await;
    clock.advance(Duration::from_secs(10));
    faults.mode.store(DOWN, Ordering::SeqCst);
    assert_eq!(status(&app).await, 200);

    faults.mode.store(WORKS, Ordering::SeqCst);

    assert_eq!(app.get("/orders").await.text().await.unwrap(), "ada");
}

#[tokio::test]
async fn renews_a_token_that_is_due() {
    let clock = clock();
    let shared = clock.clone();
    let (app, faults) = expiring(|builder| builder.clock(shared)).await;
    clock.advance(Duration::from_secs(280));

    assert_eq!(status(&app).await, 200);
    assert_eq!(faults.renewals.load(Ordering::SeqCst), 1);
}

#[tokio::test]
async fn keeps_a_token_that_is_not_due() {
    let (app, faults) = expiring_at("zitadel", |builder| builder).await;

    assert_eq!(status(&app).await, 200);
    assert_eq!(faults.renewals.load(Ordering::SeqCst), 0);
}

#[tokio::test]
async fn answers_503_during_an_outage_after_the_token_expired() {
    let clock = clock();
    let shared = clock.clone();
    let (app, faults) = expiring(|builder| builder.clock(shared)).await;
    clock.advance(Duration::from_secs(301));
    faults.mode.store(DOWN, Ordering::SeqCst);

    assert_eq!(status(&app).await, 503);

    faults.mode.store(WORKS, Ordering::SeqCst);
    assert_eq!(status(&app).await, 200);
}

#[tokio::test]
async fn asks_to_try_again_in_the_minute_after_a_refused_token_expired() {
    let clock = clock();
    let shared = clock.clone();
    let (app, faults) = expiring(|builder| builder.clock(shared)).await;
    clock.advance(Duration::from_secs(21));
    faults.mode.store(REFUSES, Ordering::SeqCst);

    assert_eq!(status(&app).await, 503);
}

#[tokio::test]
async fn ends_a_cookie_session_that_cannot_be_renewed_a_minute_after_its_token_expired() {
    let clock = clock();
    let shared = clock.clone();
    let (app, faults) = expiring(|builder| builder.clock(shared)).await;
    clock.advance(Duration::from_secs(400));
    faults.mode.store(REFUSES, Ordering::SeqCst);

    assert_eq!(status(&app).await, 302);
}
