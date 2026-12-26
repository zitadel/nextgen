use std::sync::Arc;
use std::sync::atomic::{AtomicUsize, Ordering};

use async_trait::async_trait;
use bytes::Bytes;
use zitadel_auth::failure::ZitadelAuthError;
use zitadel_auth::port::{ZitadelHttpClient, ZitadelReqwestClient};

use crate::fixture::app_with;

struct Counting {
    inner: ZitadelReqwestClient,
    calls: Arc<AtomicUsize>,
}

#[async_trait]
impl ZitadelHttpClient for Counting {
    async fn send(
        &self,
        request: http::Request<Bytes>,
    ) -> Result<http::Response<Bytes>, ZitadelAuthError> {
        self.calls.fetch_add(1, Ordering::SeqCst);
        self.inner.send(request).await
    }
}

#[tokio::test]
async fn every_call_uses_the_transport_of_the_application() {
    let calls = Arc::new(AtomicUsize::new(0));
    let transport = Counting {
        inner: ZitadelReqwestClient::new().unwrap(),
        calls: Arc::clone(&calls),
    };
    let app = app_with("zitadel", |builder| builder.http_client(transport)).await;

    app.auth.ready().await.unwrap();

    assert!(calls.load(Ordering::SeqCst) > 0);
}

#[tokio::test]
async fn an_outage_of_the_transport_is_reported() {
    let app = crate::fixture::cut_off().await;
    let error = app.auth.ready().await.unwrap_err();
    assert!(error.is_temporary(), "{error}");
}
