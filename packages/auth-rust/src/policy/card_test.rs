use http_body_util::BodyExt as _;
use tower_service::Service as _;

use super::*;
use crate::policy::ZitadelMcpDocument;
use crate::policy::endpoint::tests::serve;

async fn get(mut document: ZitadelMcpDocument) -> (u16, http::HeaderMap, String) {
    let request = http::Request::get("/").body(()).unwrap();
    let response = document.call(request).await.unwrap();
    let status = response.status().as_u16();
    let headers = response.headers().clone();
    let body = response.into_body().collect().await.unwrap().to_bytes();
    (status, headers, String::from_utf8_lossy(&body).into_owned())
}

mod server_card_and_catalog {
    use super::*;

    fn card() -> ZitadelServerCard {
        ZitadelServerCard::new("com.example/todos", "1", "Todos.")
    }

    fn endpoint() -> crate::policy::ZitadelMcpEndpoint {
        serve(&serde_json::json!({})).endpoint
    }

    #[test]
    fn a_card_omits_what_is_empty() {
        assert_eq!(
            serde_json::to_value(card()).unwrap(),
            serde_json::json!({"name": "com.example/todos", "version": "1", "description": "Todos."})
        );
    }

    #[tokio::test]
    async fn the_card_names_the_address_of_the_server() {
        let (status, headers, body) = get(endpoint().server_card(card())).await;
        assert_eq!(status, 200, "{body}");
        assert!(body.contains(r#""url":"https://mcp.test/mcp""#), "{body}");
        assert_eq!(headers["access-control-allow-origin"], "*");
    }

    #[tokio::test]
    async fn an_empty_card_is_not_served() {
        let (status, _, _) = get(endpoint().server_card(ZitadelServerCard::default())).await;
        assert_eq!(status, 500);
    }

    #[tokio::test]
    async fn the_catalog_names_the_card() {
        let (_, _, body) = get(endpoint().ai_catalog([])).await;
        assert!(body.contains("https://mcp.test/mcp/server-card"), "{body}");
    }
}
