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
