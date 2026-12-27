use axum::Router;
use zitadel_auth::client::{ZitadelClientDocument, ZitadelClientInfo};

use crate::fixture::app;

#[tokio::test]
async fn the_client_document_is_served() {
    let address = "https://app.example.com/oauth/client.json";
    let info = ZitadelClientInfo::new(
        "Orders",
        ["https://app.example.com/callback".parse().unwrap()],
    );
    let document = ZitadelClientDocument::new(address.parse().unwrap(), info).unwrap();
    let mut app = app("zitadel").await;
    app.serve(Router::new().route_service("/oauth/client.json", document));

    let response = app.get("/oauth/client.json").await;

    assert_eq!(response.status(), 200);
    let served: serde_json::Value = response.json().await.unwrap();
    assert_eq!(served["client_id"], address);
}

#[test]
fn a_document_at_an_address_without_tls_is_refused() {
    let info = ZitadelClientInfo::new(
        "Orders",
        ["https://app.example.com/callback".parse().unwrap()],
    );
    let address = "http://app.example.com/oauth/client.json";

    assert!(ZitadelClientDocument::new(address.parse().unwrap(), info).is_err());
}
