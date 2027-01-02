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
    async fn reads_the_document_once() {
        let (discovery, transport, _) = found(None);
        twice(&discovery).await;
        assert_eq!(transport.requests().len(), 1);
        assert_eq!(transport.requests().last().unwrap().1, OPENID);
    }

    #[tokio::test]
    async fn falls_back_to_the_rfc_8414_address() {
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
    async fn reports_a_trailing_slash_in_the_configured_issuer_as_a_configuration_error() {
        let body = json!({"issuer": ISSUER});
        let error = read("https://id.example.com/", &body).await.unwrap_err();
        assert_eq!(error.code().as_str(), "config_invalid");
        assert_eq!(error.status(), http::StatusCode::INTERNAL_SERVER_ERROR);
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

    #[tokio::test]
    async fn a_document_without_a_token_endpoint() {
        let found = read(ISSUER, &json!({"issuer": ISSUER})).await.unwrap();
        assert_eq!(
            found.token_endpoint().unwrap_err().code().as_str(),
            "server_refused"
        );
    }

    #[tokio::test]
    async fn allows_http_only_on_loopback() {
        for (host, accepted) in [
            ("localhost", true),
            ("127.0.0.1", true),
            ("[::1]", true),
            ("127.0.0.2", false),
            ("app.localhost", false),
        ] {
            let body = json!({"issuer": ISSUER, "token_endpoint": format!("http://{host}/token")});
            let result = read(ISSUER, &body).await;
            assert_eq!(result.is_ok(), accepted, "{host}");
        }
    }
}

#[test]
fn document_round_trip() {
    let written = r#"{"issuer":"https://id.example.com","token_endpoint":"https://id.example.com/token","jwks_uri":"https://id.example.com/keys","dpop_signing_alg_values_supported":["ES256"]}"#;
    let document: ZitadelServerMetadata = serde_json::from_str(written).unwrap();
    assert_eq!(serde_json::to_string(&document).unwrap(), written);
}

#[tokio::test]
async fn reads_its_cached_document_as_the_one_of_the_server() {
    let document = json!({
        "issuer": ISSUER,
        "token_endpoint": "https://id.example.com/token",
        "jwks_uri": "https://id.example.com/keys",
    });
    let transport = ZitadelScriptedTransport::default();
    transport.answer(200, &document);
    let services = services(transport.clone(), ZitadelFixedClock::at(1000));
    let cache = services.cache.clone();
    let found = ZitadelDiscovery::new(ISSUER.parse().unwrap(), services)
        .metadata()
        .await
        .unwrap();
    let stored = cache
        .get(&format!("zitadel:metadata:{ISSUER}"))
        .await
        .unwrap()
        .unwrap();
    let entry: Cached = serde_json::from_slice(&stored).unwrap();
    assert_eq!(serde_json::to_value(&entry.document).unwrap(), document);
    assert_eq!(serde_json::to_value(&*found).unwrap(), document);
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

    #[tokio::test]
    async fn maps_the_status_to_its_code() {
        for (status, expected) in [(500, "server_unavailable"), (404, "server_refused")] {
            let transport = ZitadelScriptedTransport::default();
            transport.answer(status, &json!({}));
            transport.answer(status, &json!({}));
            let error = discovery(ISSUER, &transport, &ZitadelFixedClock::at(1000))
                .metadata()
                .await
                .unwrap_err();
            assert_eq!(error.code().as_str(), expected, "{status}");
        }
    }

    #[tokio::test]
    async fn maps_a_network_failure() {
        let transport = ZitadelScriptedTransport::default();
        transport.fail();
        let error = discovery(ISSUER, &transport, &ZitadelFixedClock::at(1000))
            .metadata()
            .await
            .unwrap_err();
        assert_eq!(error.code().as_str(), "server_unavailable");
    }
}

mod old_copy {
    use super::*;
    use crate::port::ZitadelHttpClient;
    use bytes::Bytes;
    use std::sync::Mutex;
    use tokio::sync::Notify;

    fn good() -> serde_json::Value {
        json!({"issuer": ISSUER, "token_endpoint": "https://id.example.com/token"})
    }

    async fn expired() -> (
        ZitadelDiscovery,
        ZitadelScriptedTransport,
        ZitadelFixedClock,
    ) {
        let transport = ZitadelScriptedTransport::default();
        let clock = ZitadelFixedClock::at(1000);
        transport.answer(200, &good());
        let discovery = discovery(ISSUER, &transport, &clock);
        discovery.metadata().await.unwrap();
        clock.advance(Duration::from_secs(3601));
        (discovery, transport, clock)
    }

    #[tokio::test]
    async fn is_used_and_the_server_asked_again_after_thirty_seconds() {
        for status in [503, 429, 0] {
            let (discovery, transport, clock) = expired().await;
            if status == 0 {
                transport.fail();
            } else {
                transport.answer(status, &json!({}));
            }
            discovery.metadata().await.unwrap();
            clock.advance(Duration::from_secs(29));
            discovery.metadata().await.unwrap();
            assert_eq!(transport.requests().len(), 2, "{status}");
            clock.advance(Duration::from_secs(1));
            transport.answer(200, &good());
            discovery.metadata().await.unwrap();
            assert_eq!(transport.requests().len(), 3, "{status}");
        }
    }

    #[derive(Clone, Default)]
    struct Held {
        requests: Arc<Mutex<u32>>,
        entered: Arc<Notify>,
        release: Arc<Notify>,
    }

    #[async_trait::async_trait]
    impl ZitadelHttpClient for Held {
        async fn send(&self, _: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
            let first = {
                let mut requests = self.requests.lock().unwrap();
                *requests += 1;
                *requests == 1
            };
            if !first {
                self.entered.notify_one();
                self.release.notified().await;
            }
            Ok(http::Response::new(Bytes::from(good().to_string())))
        }
    }

    #[tokio::test]
    async fn is_not_waited_for_while_another_caller_refreshes() {
        let held = Held::default();
        let clock = ZitadelFixedClock::at(1000);
        let discovery = ZitadelDiscovery::new(
            ISSUER.parse().unwrap(),
            services(held.clone(), clock.clone()),
        );
        discovery.metadata().await.unwrap();
        clock.advance(Duration::from_secs(3601));
        let refreshing = discovery.clone();
        let first = tokio::spawn(async move { refreshing.metadata().await.map(drop) });
        held.entered.notified().await;
        discovery.metadata().await.unwrap();
        held.release.notify_one();
        first.await.unwrap().unwrap();
        assert_eq!(*held.requests.lock().unwrap(), 2);
    }

    #[tokio::test]
    async fn is_dropped_on_an_invalid_answer() {
        for (status, body, code) in [
            (200, json!({"issuer": "x"}), "issuer_mismatch"),
            (200, json!("nope"), "server_refused"),
            (403, json!({}), "server_refused"),
            (404, json!({}), "server_refused"),
        ] {
            let (discovery, transport, _) = expired().await;
            transport.answer(status, &body);
            if status != 200 {
                transport.answer(status, &body);
            }
            let found = discovery.metadata().await.unwrap_err();
            assert_eq!(found.code().as_str(), code);
            transport.answer(503, &json!({}));
            let found = discovery.metadata().await.unwrap_err();
            assert_eq!(found.code().as_str(), "server_unavailable");
        }
    }

    #[tokio::test]
    async fn is_not_used_after_24_hours() {
        let (discovery, transport, clock) = expired().await;
        clock.advance(Duration::from_secs(86_400 - 3601));
        transport.answer(503, &json!({}));
        let found = discovery.metadata().await.unwrap_err();
        assert_eq!(found.code().as_str(), "server_unavailable");
    }
}

mod failing_cache {
    use super::*;
    use crate::port::{ZitadelAddOutcome, ZitadelCache, ZitadelQuota};
    use bytes::Bytes;

    struct Failing;

    #[async_trait::async_trait]
    impl ZitadelCache for Failing {
        async fn get(&self, _: &str) -> Result<Option<Bytes>> {
            Err(ZitadelAuthError::unavailable())
        }
        async fn put(&self, _: &str, _: Bytes, _: Duration) -> Result<()> {
            Err(ZitadelAuthError::unavailable())
        }
        async fn add_if_absent(&self, _: &str, _: Duration) -> Result<bool> {
            Err(ZitadelAuthError::unavailable())
        }
        async fn add_within_limit(
            &self,
            _: &str,
            _: Duration,
            _: &ZitadelQuota,
        ) -> Result<ZitadelAddOutcome> {
            Err(ZitadelAuthError::unavailable())
        }
    }

    #[tokio::test]
    async fn counts_as_empty_and_takes_nothing() {
        let transport = ZitadelScriptedTransport::default();
        let body = json!({"issuer": ISSUER, "token_endpoint": "https://id.example.com/token"});
        transport.answer(200, &body);
        transport.answer(200, &body);
        let mut services = services(transport.clone(), ZitadelFixedClock::at(1000));
        services.cache = Arc::new(Failing);
        let discovery = ZitadelDiscovery::new(ISSUER.parse().unwrap(), services);
        discovery.metadata().await.unwrap();
        discovery.metadata().await.unwrap();
        assert_eq!(transport.requests().len(), 2);
    }
}

#[tokio::test]
async fn an_unreadable_cache_entry_is_read_again() {
    for entry in [
        "not JSON",
        r#"{"until":9999999999,"document":{"issuer":"x"}}"#,
    ] {
        let transport = ZitadelScriptedTransport::default();
        transport.answer(
            200,
            &json!({"issuer": ISSUER, "token_endpoint": "https://id.example.com/token"}),
        );
        let services = services(transport.clone(), ZitadelFixedClock::at(1000));
        services
            .cache
            .put(
                &format!("zitadel:metadata:{ISSUER}"),
                entry.into(),
                Duration::from_secs(60),
            )
            .await
            .unwrap();
        let discovery = ZitadelDiscovery::new(ISSUER.parse().unwrap(), services);
        discovery.metadata().await.unwrap();
        assert_eq!(transport.requests().len(), 1);
    }
}

fn json_metadata() -> serde_json::Value {
    serde_json::json!({ "cases": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("v4"), "issuer": serde_json::Value::from("https://zitadel.example.com"), "document": serde_json::json!({ "issuer": serde_json::Value::from("https://zitadel.example.com"), "authorization_endpoint": serde_json::Value::from("https://zitadel.example.com/oauth/v2/authorize"), "token_endpoint": serde_json::Value::from("https://zitadel.example.com/oauth/v2/token"), "jwks_uri": serde_json::Value::from("https://zitadel.example.com/oauth/v2/keys"), "introspection_endpoint": serde_json::Value::from("https://zitadel.example.com/oauth/v2/introspect"), "end_session_endpoint": serde_json::Value::from("https://zitadel.example.com/oidc/v1/end_session") }), "error": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("v5"), "issuer": serde_json::Value::from("https://zitadel.example.com/project"), "document": serde_json::json!({ "issuer": serde_json::Value::from("https://zitadel.example.com/project"), "authorization_endpoint": serde_json::Value::from("https://zitadel.example.com/project/oauth/v2/authorize"), "token_endpoint": serde_json::Value::from("https://zitadel.example.com/project/oauth/v2/token"), "jwks_uri": serde_json::Value::from("https://zitadel.example.com/project/oauth/v2/keys"), "authorization_response_iss_parameter_supported": serde_json::Value::Bool(true), "client_id_metadata_document_supported": serde_json::Value::Bool(true), "code_challenge_methods_supported": serde_json::Value::Array(vec![serde_json::Value::from("S256")]) }), "error": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("loopback"), "issuer": serde_json::Value::from("http://localhost:8080"), "document": serde_json::json!({ "issuer": serde_json::Value::from("http://localhost:8080"), "authorization_endpoint": serde_json::Value::from("http://localhost:8080/oauth/v2/authorize"), "token_endpoint": serde_json::Value::from("http://localhost:8080/oauth/v2/token"), "jwks_uri": serde_json::Value::from("http://localhost:8080/oauth/v2/keys") }), "error": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("other issuer"), "issuer": serde_json::Value::from("https://zitadel.example.com"), "document": serde_json::json!({ "issuer": serde_json::Value::from("https://zitadel.example.com/"), "authorization_endpoint": serde_json::Value::from("https://zitadel.example.com//oauth/v2/authorize"), "token_endpoint": serde_json::Value::from("https://zitadel.example.com//oauth/v2/token"), "jwks_uri": serde_json::Value::from("https://zitadel.example.com//oauth/v2/keys") }), "error": serde_json::Value::from("issuer_mismatch") }), serde_json::json!({ "name": serde_json::Value::from("plain endpoint"), "issuer": serde_json::Value::from("https://zitadel.example.com"), "document": serde_json::json!({ "issuer": serde_json::Value::from("https://zitadel.example.com"), "authorization_endpoint": serde_json::Value::from("https://zitadel.example.com/oauth/v2/authorize"), "token_endpoint": serde_json::Value::from("http://zitadel.example.com/token"), "jwks_uri": serde_json::Value::from("https://zitadel.example.com/oauth/v2/keys") }), "error": serde_json::Value::from("server_refused") }), serde_json::json!({ "name": serde_json::Value::from("not an object"), "issuer": serde_json::Value::from("https://zitadel.example.com"), "document": serde_json::Value::Array(vec![serde_json::Value::from(1)]), "error": serde_json::Value::from("server_refused") })]) })
}
