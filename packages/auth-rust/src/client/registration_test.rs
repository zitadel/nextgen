use super::*;

mod client_document {
    use super::*;

    fn info() -> ZitadelClientInfo {
        ZitadelClientInfo::new("Agent", [Url::parse("https://a.example.com/cb").unwrap()])
    }

    fn refused(address: &str) -> bool {
        ZitadelClientDocument::new(Url::parse(address).unwrap(), info()).is_err()
    }

    #[test]
    fn plain_http_is_refused() {
        assert!(refused("http://a.example.com/c.json"));
    }

    #[test]
    fn no_path_is_refused() {
        assert!(refused("https://a.example.com"));
    }

    #[test]
    fn only_a_slash_is_refused() {
        assert!(refused("https://a.example.com/"));
    }

    #[test]
    fn a_user_is_refused() {
        assert!(refused("https://u@a.example.com/c"));
    }

    #[test]
    fn a_fragment_is_refused() {
        assert!(refused("https://a.example.com/c.json#f"));
    }

    #[test]
    fn encoded_dots_is_refused() {
        assert!(refused("https://a.example.com/x/..%2fc.json"));
    }

    #[test]
    fn an_encoded_backslash_is_refused() {
        assert!(refused("https://a.example.com/x%5cc.json"));
    }

    #[test]
    fn refuses_a_post_with_405() {
        let document = ZitadelClientDocument::new(
            Url::parse("https://a.example.com/oauth/client.json").unwrap(),
            info(),
        )
        .unwrap();
        assert_eq!(document.response(&http::Method::POST).status(), 405);
    }

    #[test]
    fn lists_the_public_key_of_a_signer() {
        let signer = crate::testkit::ec_signer();
        let alg = json!(signer.public_key().algorithm());
        let services = crate::testkit::services(
            crate::testkit::ZitadelScriptedTransport::default(),
            crate::testkit::ZitadelFixedClock::at(0),
        );
        let document = ZitadelClientDocument::new(
            Url::parse("https://a.example.com/oauth/client.json").unwrap(),
            info(),
        )
        .unwrap()
        .signer(signer, services);
        assert_eq!(
            document.document["token_endpoint_auth_method"],
            "private_key_jwt"
        );
        let key = &document.document["jwks"]["keys"][0];
        assert_eq!(key["use"], "sig");
        assert_eq!(key["alg"], alg);
    }

    #[tokio::test]
    async fn applies_where_the_server_reads_documents() {
        let issuer: ZitadelIssuer = "https://login.example.com".parse().unwrap();
        let mut server = ZitadelServerMetadata::new(
            &issuer,
            Url::parse("https://login.example.com/token").unwrap(),
            Url::parse("https://login.example.com/keys").unwrap(),
        );
        let document = ZitadelClientDocument::new(
            Url::parse("https://a.example.com/oauth/client.json").unwrap(),
            info(),
        )
        .unwrap();
        assert!(document.client(&server).await.unwrap().is_none());
        server.client_id_metadata_document_supported = true;
        let client = document.client(&server).await.unwrap().unwrap();
        assert_eq!(
            client.client_id.as_str(),
            "https://a.example.com/oauth/client.json"
        );
    }

    #[test]
    fn the_document_is_served_with_its_address_as_client_id() {
        let address = "https://a.example.com/oauth/client.json";
        let document = ZitadelClientDocument::new(Url::parse(address).unwrap(), info())
            .unwrap()
            .cache_for(Duration::from_mins(1));
        assert_eq!(document.document["client_id"], address);
        let response = document.response(&http::Method::GET);
        assert_eq!(response.status(), 200);
        assert_eq!(response.headers()["cache-control"], "public, max-age=60");
    }
}
