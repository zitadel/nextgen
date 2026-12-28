use super::*;

mod resource_url_audience_keeps_text {
    use super::*;

    #[test]
    fn the_audience_is_the_written_text() {
        let resource: ZitadelResourceUrl = "https://api.example.com/".parse().unwrap();
        assert_eq!(resource.audience().as_str(), "https://api.example.com/");
    }

    #[test]
    fn the_issuer_is_the_written_text() {
        let issuer: ZitadelIssuer = "https://acme.zitadel.cloud".parse().unwrap();
        assert_eq!(issuer.as_str(), "https://acme.zitadel.cloud");
    }

    #[test]
    fn http_on_localhost() {
        assert!("http://localhost:8080".parse::<ZitadelIssuer>().is_ok());
    }

    #[test]
    fn http_on_a_loopback_address() {
        assert!("http://127.0.0.1/api".parse::<ZitadelResourceUrl>().is_ok());
    }

    #[test]
    fn refuses_http_elsewhere() {
        assert!("http://example.com".parse::<ZitadelIssuer>().is_err());
    }

    #[test]
    fn refuses_a_query_in_an_issuer() {
        assert!("https://example.com?a=1".parse::<ZitadelIssuer>().is_err());
    }

    #[test]
    fn refuses_a_relative_address() {
        assert!("/orders".parse::<ZitadelResourceUrl>().is_err());
    }

    #[test]
    fn refuses_a_fragment() {
        assert!(
            "https://example.com/#x"
                .parse::<ZitadelResourceUrl>()
                .is_err()
        );
    }
}

mod user_info {
    use super::*;

    const REFUSED: [&str; 3] = [
        "https://user:s3cret@a.example",
        "https://user@a.example/x",
        "https://@a.example",
    ];

    #[test]
    fn is_refused_without_the_password_in_the_error() {
        for address in REFUSED {
            let issuer = address.parse::<ZitadelIssuer>().unwrap_err();
            let resource = address.parse::<ZitadelResourceUrl>().unwrap_err();
            assert!(!format!("{issuer} {issuer:?} {resource} {resource:?}").contains("s3cret"));
        }
    }

    #[test]
    fn an_at_sign_in_the_path_stays() {
        assert!("https://a.example/@x".parse::<ZitadelIssuer>().is_ok());
        assert!("https://a.example/@x".parse::<ZitadelResourceUrl>().is_ok());
    }
}

mod strings_and_from_round_trip {
    use super::*;

    #[test]
    fn scopes_to_text() {
        let scopes: Vec<ZitadelScope> = ["a", "b"].map(|s| s.parse().unwrap()).to_vec();
        let strings: Vec<String> = scopes.into_iter().map(String::from).collect();
        assert_eq!(strings, ["a", "b"]);
    }

    #[test]
    fn a_scope_with_a_colon() {
        assert!("orders:read".parse::<ZitadelScope>().is_ok());
    }

    #[test]
    fn refuses_an_empty_user() {
        assert!("".parse::<ZitadelUserId>().is_err());
    }

    #[test]
    fn refuses_a_scope_with_a_space() {
        assert!("a b".parse::<ZitadelScope>().is_err());
    }

    #[test]
    fn refuses_an_empty_role_in_json() {
        assert!(serde_json::from_str::<ZitadelRole>("\"\"").is_err());
    }

    #[test]
    fn only_three_hosts_take_plain_http() {
        for (url, ok) in [
            ("http://localhost:1", true),
            ("http://127.0.0.1", true),
            ("http://[::1]", true),
            ("http://127.0.0.2", false),
            ("http://app.localhost", false),
        ] {
            assert_eq!(url.parse::<ZitadelIssuer>().is_ok(), ok, "{url}");
        }
    }
}
