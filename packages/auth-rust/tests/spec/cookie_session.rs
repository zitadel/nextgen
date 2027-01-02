use std::time::{Duration, SystemTime, UNIX_EPOCH};

use axum::Router;
use zitadel_auth::session::ZitadelMemoryStore;
use zitadel_auth::testkit::ZitadelFixedClock;

use crate::fixture::{app, app_with};

#[tokio::test]
async fn renews_an_expiring_token() {
    let mut app = app("short").await;
    app.serve(Router::new().route("/orders", app.guarded()));
    let first = app.get("/orders").await.headers()["x-token"].clone();
    // The mock writes the time of issue in seconds.
    tokio::time::sleep(std::time::Duration::from_millis(1100)).await;

    let second = app.get("/orders").await;

    assert_ne!(second.headers()["x-token"], first);
    assert_eq!(second.text().await.unwrap(), "ada");
}

#[tokio::test]
async fn keeps_the_tokens_of_a_stored_session_on_the_server() {
    let mut app = app_with("zitadel", |builder| {
        builder.session_store(ZitadelMemoryStore::default())
    })
    .await;
    app.serve(Router::new().route("/orders", app.guarded()));
    let callback = app.callback("/orders").await;

    let finished = app.still.get(callback).send().await.unwrap();

    let session = finished
        .headers()
        .get_all("set-cookie")
        .iter()
        .map(|v| v.to_str().unwrap())
        .find(|v| v.starts_with("zitadel-session="))
        .expect("a session cookie");
    assert!(session.split(';').next().unwrap().len() < 200, "{session}");
    assert_eq!(app.get("/orders").await.text().await.unwrap(), "ada");
}

#[tokio::test]
async fn ends_after_the_idle_limit() {
    let now = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .unwrap()
        .as_secs();
    let clock = ZitadelFixedClock::at(now);
    let mut app = app_with("zitadel", |builder| builder.clock(clock.clone())).await;
    app.serve(Router::new().route("/orders", app.guarded()));
    app.get("/orders").await;

    clock.advance(Duration::from_secs(3601));

    let status = app
        .still
        .get(format!("{}/orders", app.url))
        .send()
        .await
        .unwrap();
    assert_eq!(status.status(), 302);
}

#[tokio::test]
async fn ends_after_its_maximum_life_although_it_was_used() {
    let now = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .unwrap()
        .as_secs();
    let clock = ZitadelFixedClock::at(now);
    let mut app = app_with("zitadel", |builder| builder.clock(clock.clone())).await;
    app.serve(Router::new().route("/orders", app.guarded()));
    let callback = app.callback("/orders").await;
    let finished = app.still.get(callback).send().await.unwrap();
    let held = finished
        .headers()
        .get_all("set-cookie")
        .iter()
        .map(|v| v.to_str().unwrap())
        .find(|v| v.starts_with("zitadel-session="))
        .expect("a session cookie")
        .split(';')
        .next()
        .unwrap()
        .to_owned();

    for _ in 0..3 {
        clock.advance(Duration::from_mins(50));
        app.still
            .get(format!("{}/orders", app.url))
            .send()
            .await
            .unwrap();
    }

    let plain = reqwest::Client::builder()
        .redirect(reqwest::redirect::Policy::none())
        .build()
        .unwrap();
    let status = plain
        .get(format!("{}/orders", app.url))
        .header(reqwest::header::COOKIE, held)
        .header(reqwest::header::ACCEPT, "text/html")
        .send()
        .await
        .unwrap();
    assert_eq!(status.status(), 302);
    let cleared = status
        .headers()
        .get_all("set-cookie")
        .iter()
        .map(|v| v.to_str().unwrap())
        .any(|v| v.starts_with("zitadel-session=") && v.contains("Max-Age=0"));
    assert!(cleared, "kept the cookie of the expired session");
}
