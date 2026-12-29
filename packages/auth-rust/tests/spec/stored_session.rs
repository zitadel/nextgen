use std::sync::Arc;
use std::sync::atomic::{AtomicBool, Ordering};

use async_trait::async_trait;
use axum::Router;
use zitadel_auth::ZitadelSessionId;
use zitadel_auth::failure::{Result, ZitadelAuthError};
use zitadel_auth::session::{
    ZitadelMemoryStore, ZitadelUserSessionRecord, ZitadelUserSessionStore,
};

use crate::fixture::{App, app_with};

/// A store that answers with an error while the flag is set.
struct Flaky {
    inner: ZitadelMemoryStore,
    down: Arc<AtomicBool>,
}

impl Flaky {
    fn check(&self) -> Result<()> {
        if self.down.load(Ordering::SeqCst) {
            return Err(ZitadelAuthError::store_unavailable(std::io::Error::other(
                "down",
            )));
        }
        Ok(())
    }
}

#[async_trait]
impl ZitadelUserSessionStore for Flaky {
    async fn create(&self, record: ZitadelUserSessionRecord) -> Result<()> {
        self.check()?;
        self.inner.create(record).await
    }

    async fn read(&self, id: &ZitadelSessionId) -> Result<Option<ZitadelUserSessionRecord>> {
        self.check()?;
        self.inner.read(id).await
    }

    async fn update_if_present(&self, record: ZitadelUserSessionRecord) -> Result<bool> {
        self.check()?;
        self.inner.update_if_present(record).await
    }

    async fn delete(&self, id: &ZitadelSessionId) -> Result<()> {
        self.check()?;
        self.inner.delete(id).await
    }
}

async fn app_with_store(down: Arc<AtomicBool>) -> App {
    let mut app = app_with("zitadel", move |builder| {
        builder.session_store(Flaky {
            inner: ZitadelMemoryStore::default(),
            down,
        })
    })
    .await;
    app.serve(Router::new().route("/orders", app.guarded()));
    app
}

#[tokio::test]
async fn a_store_that_is_down_answers_unavailable_and_keeps_the_session() {
    let down = Arc::new(AtomicBool::new(false));
    let app = app_with_store(Arc::clone(&down)).await;
    assert_eq!(app.get("/orders").await.text().await.unwrap(), "ada");

    down.store(true, Ordering::SeqCst);
    let answer = app.still.get(format!("{}/orders", app.url)).send().await;
    assert_eq!(answer.unwrap().status(), 503);

    down.store(false, Ordering::SeqCst);
    assert_eq!(app.get("/orders").await.text().await.unwrap(), "ada");
}
