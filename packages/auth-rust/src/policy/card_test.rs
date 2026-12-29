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

    #[tokio::test]
    async fn describes_the_endpoint_and_nothing_about_its_tools() {
        let (_, headers, body) = get(endpoint().server_card(card())).await;
        assert_eq!(headers["access-control-allow-origin"], "*");
        let value: serde_json::Value = serde_json::from_str(&body).unwrap();
        assert_eq!(
            value,
            serde_json::json!({
                "name": "com.example/todos",
                "version": "1",
                "description": "Todos.",
                "remotes": [{
                    "type": "streamable-http",
                    "url": "https://mcp.test/mcp",
                    "supportedProtocolVersions": ["2026-07-28", "2025-11-25", "2025-06-18"],
                }],
            })
        );
    }

    #[tokio::test]
    async fn names_versions_that_the_sdk_serves() {
        let (_, _, body) = get(endpoint().server_card(card())).await;
        let value: serde_json::Value = serde_json::from_str(&body).unwrap();
        let served = value["remotes"][0]["supportedProtocolVersions"]
            .as_array()
            .unwrap();
        for version in served {
            let version = version.as_str().unwrap();
            assert!(
                rmcp::model::ProtocolVersion::KNOWN_VERSIONS
                    .iter()
                    .any(|known| known.as_str() == version),
                "{version}"
            );
        }
    }

    #[tokio::test]
    async fn takes_only_get_and_head() {
        let mut document = endpoint().server_card(card());
        let request = http::Request::post("/").body(()).unwrap();
        let response = document.call(request).await.unwrap();
        assert_eq!(response.status(), 405);
        assert_eq!(response.headers()["allow"], "GET, HEAD");
    }

    #[tokio::test]
    async fn an_empty_field_is_not_served() {
        for (name, version, description) in [
            ("", "1", "Todos."),
            ("com.example/todos", "", "Todos."),
            ("com.example/todos", "1", ""),
        ] {
            let card = ZitadelServerCard::new(name, version, description);
            let (status, _, _) = get(endpoint().server_card(card)).await;
            assert_eq!(status, 500, "name={name:?} version={version:?}");
        }
    }

    #[tokio::test]
    async fn the_catalog_lists_the_given_cards() {
        let given = url::Url::parse("https://mcp.test/mcp/server-card").unwrap();
        let (_, _, body) = get(endpoint().ai_catalog([given])).await;
        let value: serde_json::Value = serde_json::from_str(&body).unwrap();
        assert_eq!(
            value["entries"][0]["url"],
            "https://mcp.test/mcp/server-card"
        );
    }
}
