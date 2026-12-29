use std::sync::Arc;
use std::sync::atomic::{AtomicUsize, Ordering};
use std::time::Duration;

use async_trait::async_trait;
use axum::Router;
use bytes::Bytes;
use zitadel_auth::failure::ZitadelAuthError;
use zitadel_auth::login::ZitadelLoginHook;
use zitadel_auth::port::{ZitadelAddOutcome, ZitadelCache, ZitadelMemoryCache, ZitadelQuota};
use zitadel_auth::session::ZitadelUserSession;

use crate::fixture::app_with;

struct Counting {
    inner: ZitadelMemoryCache,
    reads: Arc<AtomicUsize>,
}

#[async_trait]
impl ZitadelCache for Counting {
    async fn get(&self, key: &str) -> Result<Option<Bytes>, ZitadelAuthError> {
        self.reads.fetch_add(1, Ordering::SeqCst);
        self.inner.get(key).await
    }
    async fn put(&self, key: &str, value: Bytes, life: Duration) -> Result<(), ZitadelAuthError> {
        self.inner.put(key, value, life).await
    }
    async fn add_if_absent(&self, key: &str, life: Duration) -> Result<bool, ZitadelAuthError> {
        self.inner.add_if_absent(key, life).await
    }
    async fn add_within_limit(
        &self,
        key: &str,
        life: Duration,
        quota: &ZitadelQuota,
    ) -> Result<ZitadelAddOutcome, ZitadelAuthError> {
        self.inner.add_within_limit(key, life, quota).await
    }
}

#[tokio::test]
async fn the_cache_of_the_application_is_used() {
    let reads = Arc::new(AtomicUsize::new(0));
    let cache = Counting {
        inner: ZitadelMemoryCache::default(),
        reads: Arc::clone(&reads),
    };
    let app = app_with("zitadel", |builder| builder.cache(cache)).await;

    app.auth.ready().await.unwrap();

    assert!(reads.load(Ordering::SeqCst) > 0);
}

struct Failing;

#[async_trait]
impl ZitadelCache for Failing {
    async fn get(&self, _: &str) -> Result<Option<Bytes>, ZitadelAuthError> {
        Err(ZitadelAuthError::store_unavailable(std::io::Error::other(
            "down",
        )))
    }
    async fn put(&self, _: &str, _: Bytes, _: Duration) -> Result<(), ZitadelAuthError> {
        Err(ZitadelAuthError::store_unavailable(std::io::Error::other(
            "down",
        )))
    }
    async fn add_if_absent(&self, _: &str, _: Duration) -> Result<bool, ZitadelAuthError> {
        Err(ZitadelAuthError::store_unavailable(std::io::Error::other(
            "down",
        )))
    }
    async fn add_within_limit(
        &self,
        _: &str,
        _: Duration,
        _: &ZitadelQuota,
    ) -> Result<ZitadelAddOutcome, ZitadelAuthError> {
        Err(ZitadelAuthError::store_unavailable(std::io::Error::other(
            "down",
        )))
    }
}

#[tokio::test]
async fn an_outage_of_the_cache_of_the_application_does_not_stop_the_start() {
    let app = app_with("zitadel", |builder| builder.cache(Failing)).await;

    app.auth.ready().await.unwrap();
}

struct RefusingHook;

#[async_trait]
impl ZitadelLoginHook for RefusingHook {
    async fn after_login(
        &self,
        _: ZitadelUserSession,
    ) -> Result<ZitadelUserSession, ZitadelAuthError> {
        Err(ZitadelAuthError::login_refused("not allowed here"))
    }
}

#[tokio::test]
async fn ends_a_login_that_the_hook_refuses() {
    let mut app = app_with("zitadel", |builder| builder.login_hook(RefusingHook)).await;
    app.serve(Router::new().route("/orders", app.guarded()));
    let back = app.callback("/orders").await;

    let response = app.browser.get(back).send().await.unwrap();
    assert_eq!(response.status(), 403);

    let after = app
        .still
        .get(format!("{}/orders", app.url))
        .send()
        .await
        .unwrap();
    assert_eq!(after.status(), 302);
}
