use std::sync::{Arc, Mutex};

use async_trait::async_trait;
use axum::Router;
use bytes::Bytes;
use zitadel_auth::failure::ZitadelAuthError;
use zitadel_auth::port::{ZitadelHttpClient, ZitadelReqwestClient};

use crate::fixture::app_with;

struct Counting {
    inner: ZitadelReqwestClient,
    urls: Arc<Mutex<Vec<String>>>,
}

#[async_trait]
impl ZitadelHttpClient for Counting {
    async fn send(
        &self,
        request: http::Request<Bytes>,
    ) -> Result<http::Response<Bytes>, ZitadelAuthError> {
        self.urls.lock().unwrap().push(request.uri().to_string());
        self.inner.send(request).await
    }
}

#[tokio::test]
async fn carries_every_call_to_the_server() {
    let urls = Arc::new(Mutex::new(Vec::new()));
    let transport = Counting {
        inner: ZitadelReqwestClient::new().unwrap(),
        urls: Arc::clone(&urls),
    };
    let mut app = app_with("zitadel", |builder| builder.http_client(transport)).await;
    app.serve(Router::new().route("/orders", app.guarded()));

    let back = app.callback("/orders").await;
    app.browser.get(back).send().await.unwrap();

    let urls = urls.lock().unwrap();
    assert!(
        urls.iter().any(|url| url.ends_with("/zitadel/token")),
        "{urls:?}"
    );
}

#[tokio::test]
async fn an_outage_of_the_transport_is_reported() {
    let app = crate::fixture::cut_off().await;
    let error = app.auth.ready().await.unwrap_err();
    assert!(error.is_temporary(), "{error}");
}
