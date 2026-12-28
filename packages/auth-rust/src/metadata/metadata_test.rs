use super::*;
use crate::testkit::{ZitadelFixedClock, ZitadelScriptedTransport, services};
use serde_json::json;

const ISSUER: &str = "https://id.example.com";

fn discovery(
    issuer: &str,
    transport: &ZitadelScriptedTransport,
    clock: &ZitadelFixedClock,
) -> ZitadelDiscovery {
    ZitadelDiscovery::new(
        issuer.parse().unwrap(),
        services(transport.clone(), clock.clone()),
    )
}

async fn read(issuer: &str, body: &serde_json::Value) -> Result<Arc<ZitadelServerMetadata>> {
    let transport = ZitadelScriptedTransport::default();
    transport.answer(200, body);
    discovery(issuer, &transport, &ZitadelFixedClock::at(0))
        .metadata()
        .await
}

mod discover_caches_and_falls_back {
    use super::*;

    const TENANT: &str = "https://issuer.test/tenant";
    const OPENID: &str = "https://issuer.test/tenant/.well-known/openid-configuration";
    const OAUTH: &str = "https://issuer.test/.well-known/oauth-authorization-server/tenant";

    fn found(
        missing: Option<u16>,
    ) -> (
        ZitadelDiscovery,
        ZitadelScriptedTransport,
        ZitadelFixedClock,
    ) {
        let transport = ZitadelScriptedTransport::default();
        let clock = ZitadelFixedClock::at(1000);
        if let Some(status) = missing {
            transport.answer(status, &json!({}));
        }
        transport.answer(
            200,
            &json!({"issuer": TENANT, "token_endpoint": "https://issuer.test/token",
                "authorization_response_iss_parameter_supported": true}),
        );
        let discovery = discovery(TENANT, &transport, &clock);
        (discovery, transport, clock)
    }

    async fn twice(discovery: &ZitadelDiscovery) {
        for _ in 0..2 {
            let found = discovery.metadata().await.unwrap();
            assert_eq!(found.token_endpoint.as_ref().unwrap().path(), "/token");
            assert!(found.authorization_response_iss_parameter_supported);
        }
    }

    #[tokio::test]
    async fn keeps_the_openid_document() {
        let (discovery, transport, _) = found(None);
        twice(&discovery).await;
        assert_eq!(transport.requests().len(), 1);
        assert_eq!(transport.requests().last().unwrap().1, OPENID);
    }

    #[tokio::test]
    async fn falls_back_when_missing() {
        let (discovery, transport, _) = found(Some(404));
        twice(&discovery).await;
        assert_eq!(transport.requests().len(), 2);
        assert_eq!(transport.requests().last().unwrap().1, OAUTH);
    }

    #[tokio::test]
    async fn falls_back_when_forbidden() {
        let (discovery, transport, _) = found(Some(403));
        twice(&discovery).await;
        assert_eq!(transport.requests().len(), 2);
        assert_eq!(transport.requests().last().unwrap().1, OAUTH);
    }

    #[tokio::test]
    async fn keeps_the_old_document_while_the_server_is_down() {
        let (discovery, transport, clock) = found(None);
        twice(&discovery).await;
        clock.advance(Duration::from_secs(7200));
        transport.fail();
        assert!(discovery.metadata().await.is_ok());
    }
}

mod parse_refusals {
    use super::*;

    async fn code(body: serde_json::Value) -> &'static str {
        read(ISSUER, &body).await.unwrap_err().code().as_str()
    }

    #[tokio::test]
    async fn an_issuer_with_another_slash() {
        assert_eq!(
            code(json!({"issuer": "https://id.example.com/"})).await,
            "issuer_mismatch"
        );
    }

    #[tokio::test]
    async fn a_plain_http_token_endpoint() {
        assert_eq!(
            code(json!({"issuer": ISSUER, "token_endpoint": "http://evil.example"})).await,
            "server_refused"
        );
    }

    #[tokio::test]
    async fn no_document() {
        assert_eq!(code(json!("nope")).await, "server_refused");
    }
}

#[test]
fn document_round_trip() {
    let written = r#"{"issuer":"https://id.example.com","token_endpoint":"https://id.example.com/token","jwks_uri":"https://id.example.com/keys","dpop_signing_alg_values_supported":["ES256"]}"#;
    let document: ZitadelServerMetadata = serde_json::from_str(written).unwrap();
    assert_eq!(serde_json::to_string(&document).unwrap(), written);
}

#[tokio::test]
async fn metadata_vectors() {
    for case in json_metadata()
        .pointer("/cases")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let issuer = case["issuer"].as_str().unwrap();
        let result = read(issuer, &case["document"]).await;
        let code = result.err().map(|e| e.code().as_str());
        assert_eq!(code, case["error"].as_str(), "{}", case["name"]);
    }
}

mod a_server_that_is_down_is_not_a_refusal {
    use super::*;

    async fn code(first: u16, second: u16) -> &'static str {
        let transport = ZitadelScriptedTransport::default();
        transport.answer(first, &json!({}));
        transport.answer(second, &json!({}));
        discovery(ISSUER, &transport, &ZitadelFixedClock::at(1000))
            .metadata()
            .await
            .unwrap_err()
            .code()
            .as_str()
    }

    #[tokio::test]
    async fn down_at_the_first_address() {
        assert_eq!(code(503, 404).await, "server_unavailable");
    }

    #[tokio::test]
    async fn down_at_the_second_address() {
        assert_eq!(code(404, 503).await, "server_unavailable");
    }
}

fn json_metadata() -> serde_json::Value {
    serde_json::json!({ "cases": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("v4"), "issuer": serde_json::Value::from("https://zitadel.example.com"), "document": serde_json::json!({ "issuer": serde_json::Value::from("https://zitadel.example.com"), "authorization_endpoint": serde_json::Value::from("https://zitadel.example.com/oauth/v2/authorize"), "token_endpoint": serde_json::Value::from("https://zitadel.example.com/oauth/v2/token"), "jwks_uri": serde_json::Value::from("https://zitadel.example.com/oauth/v2/keys"), "introspection_endpoint": serde_json::Value::from("https://zitadel.example.com/oauth/v2/introspect"), "end_session_endpoint": serde_json::Value::from("https://zitadel.example.com/oidc/v1/end_session") }), "error": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("v5"), "issuer": serde_json::Value::from("https://zitadel.example.com/project"), "document": serde_json::json!({ "issuer": serde_json::Value::from("https://zitadel.example.com/project"), "authorization_endpoint": serde_json::Value::from("https://zitadel.example.com/project/oauth/v2/authorize"), "token_endpoint": serde_json::Value::from("https://zitadel.example.com/project/oauth/v2/token"), "jwks_uri": serde_json::Value::from("https://zitadel.example.com/project/oauth/v2/keys"), "authorization_response_iss_parameter_supported": serde_json::Value::Bool(true), "client_id_metadata_document_supported": serde_json::Value::Bool(true), "code_challenge_methods_supported": serde_json::Value::Array(vec![serde_json::Value::from("S256")]) }), "error": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("loopback"), "issuer": serde_json::Value::from("http://localhost:8080"), "document": serde_json::json!({ "issuer": serde_json::Value::from("http://localhost:8080"), "authorization_endpoint": serde_json::Value::from("http://localhost:8080/oauth/v2/authorize"), "token_endpoint": serde_json::Value::from("http://localhost:8080/oauth/v2/token"), "jwks_uri": serde_json::Value::from("http://localhost:8080/oauth/v2/keys") }), "error": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("other issuer"), "issuer": serde_json::Value::from("https://zitadel.example.com"), "document": serde_json::json!({ "issuer": serde_json::Value::from("https://zitadel.example.com/"), "authorization_endpoint": serde_json::Value::from("https://zitadel.example.com//oauth/v2/authorize"), "token_endpoint": serde_json::Value::from("https://zitadel.example.com//oauth/v2/token"), "jwks_uri": serde_json::Value::from("https://zitadel.example.com//oauth/v2/keys") }), "error": serde_json::Value::from("issuer_mismatch") }), serde_json::json!({ "name": serde_json::Value::from("plain endpoint"), "issuer": serde_json::Value::from("https://zitadel.example.com"), "document": serde_json::json!({ "issuer": serde_json::Value::from("https://zitadel.example.com"), "authorization_endpoint": serde_json::Value::from("https://zitadel.example.com/oauth/v2/authorize"), "token_endpoint": serde_json::Value::from("http://zitadel.example.com/token"), "jwks_uri": serde_json::Value::from("https://zitadel.example.com/oauth/v2/keys") }), "error": serde_json::Value::from("server_refused") }), serde_json::json!({ "name": serde_json::Value::from("not an object"), "issuer": serde_json::Value::from("https://zitadel.example.com"), "document": serde_json::Value::Array(vec![serde_json::Value::from(1)]), "error": serde_json::Value::from("server_refused") })]) })
}
