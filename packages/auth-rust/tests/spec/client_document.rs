use axum::Router;
use zitadel_auth::client::{ZitadelClientDocument, ZitadelClientInfo};

use crate::fixture::app;

#[tokio::test]
async fn is_served_at_its_own_address() {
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
fn cannot_use_as_client_id() {
    for address in [
        "http://app.example.com/client.json",
        "https://app.example.com",
    ] {
        let info = ZitadelClientInfo::new(
            "Orders",
            ["https://app.example.com/callback".parse().unwrap()],
        );

        assert!(
            ZitadelClientDocument::new(address.parse().unwrap(), info).is_err(),
            "{address}"
        );
    }
}

#[tokio::test]
async fn serves_the_document_only_for_reading() {
    let address = "https://app.example.com/oauth/client.json";
    let info = ZitadelClientInfo::new(
        "Orders",
        ["https://app.example.com/callback".parse().unwrap()],
    );
    let document = ZitadelClientDocument::new(address.parse().unwrap(), info).unwrap();
    let mut app = app("zitadel").await;
    app.serve(Router::new().route_service("/oauth/client.json", document));

    let response = app
        .browser
        .post(format!("{}/oauth/client.json", app.url))
        .send()
        .await
        .unwrap();

    assert!(response.status().as_u16() >= 400);
}
