use super::*;

mod resource_url_audience_keeps_text {
    use super::*;

    mod zitadel_resource_url {
        use super::*;

        #[test]
        fn keeps_the_text_of_each_value() {
            for value in [
                "https://acme.zitadel.cloud",
                "https://acme.zitadel.cloud/",
                "http://localhost:8080",
                "http://127.0.0.1",
                "http://[::1]:1",
            ] {
                assert_eq!(value.parse::<ZitadelResourceUrl>().unwrap().as_str(), value);
            }
        }

        #[test]
        fn takes_out_only_the_default_port() {
            for (value, want) in [
                (
                    "https://acme.zitadel.cloud:443",
                    "https://acme.zitadel.cloud",
                ),
                (
                    "https://acme.zitadel.cloud:443/api",
                    "https://acme.zitadel.cloud/api",
                ),
                ("http://localhost:80/", "http://localhost/"),
                (
                    "https://acme.zitadel.cloud:8443",
                    "https://acme.zitadel.cloud:8443",
                ),
            ] {
                assert_eq!(value.parse::<ZitadelResourceUrl>().unwrap().as_str(), want);
            }
        }

        #[test]
        fn refuses_each_invalid_value() {
            for value in [
                "",
                "acme.zitadel.cloud",
                "http://example.com",
                "https://a.example#f",
            ] {
                assert!(value.parse::<ZitadelResourceUrl>().is_err(), "{value}");
            }
        }

        #[test]
        fn the_audience_is_the_written_text() {
            let resource: ZitadelResourceUrl = "https://api.example.com/".parse().unwrap();
            assert_eq!(resource.audience().as_str(), "https://api.example.com/");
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

    mod user_info_in_resource_url {
        use super::*;

        const REFUSED: [&str; 3] = [
            "https://user:s3cret@a.example",
            "https://user@a.example/x",
            "https://@a.example",
        ];

        #[test]
        fn refuses_each_user_info_value() {
            for address in REFUSED {
                assert!(address.parse::<ZitadelResourceUrl>().is_err(), "{address}");
            }
        }

        #[test]
        fn keeps_an_at_sign_in_the_path() {
            assert_eq!(
                "https://a.example/@x"
                    .parse::<ZitadelResourceUrl>()
                    .unwrap()
                    .as_str(),
                "https://a.example/@x"
            );
        }
    }

    #[test]
    fn keeps_the_slash_as_an_audience() {
        let address: ZitadelResourceUrl = "https://api.example.com/".parse().unwrap();
        assert_eq!(address.audience().as_str(), "https://api.example.com/");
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

    mod zitadel_issuer {
        use super::*;

        #[test]
        fn keeps_the_text_of_each_value() {
            for value in [
                "https://acme.zitadel.cloud",
                "https://acme.zitadel.cloud/",
                "http://localhost:8080",
                "http://127.0.0.1",
                "http://[::1]:1",
            ] {
                assert_eq!(value.parse::<ZitadelIssuer>().unwrap().as_str(), value);
            }
        }

        #[test]
        fn refuses_each_invalid_value() {
            for value in [
                "",
                "acme.zitadel.cloud",
                "http://example.com",
                "https://a.example#f",
            ] {
                assert!(value.parse::<ZitadelIssuer>().is_err(), "{value}");
            }
        }

        #[test]
        fn the_issuer_is_the_written_text() {
            let issuer: ZitadelIssuer = "https://acme.zitadel.cloud".parse().unwrap();
            assert_eq!(issuer.as_str(), "https://acme.zitadel.cloud");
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
        fn an_issuer_without_a_scheme_or_with_a_fragment_is_refused() {
            for value in ["", "acme.zitadel.cloud", "https://a.example#f"] {
                assert!(value.parse::<ZitadelIssuer>().is_err(), "{value}");
            }
        }

        #[test]
        fn a_resource_url_without_a_scheme_or_empty_is_refused() {
            for value in ["", "acme.zitadel.cloud"] {
                assert!(value.parse::<ZitadelResourceUrl>().is_err(), "{value}");
            }
        }
    }

    mod zitadel_audience {
        use super::*;

        #[test]
        fn keeps_the_text() {
            assert_eq!("abc/".parse::<ZitadelAudience>().unwrap().as_str(), "abc/");
        }

        #[test]
        fn refuses_an_invalid_value() {
            let error = "".parse::<ZitadelAudience>().unwrap_err();
            assert_eq!(error.code().as_str(), "config_invalid");
        }
    }

    mod zitadel_client_id {
        use super::*;

        #[test]
        fn keeps_the_text() {
            assert_eq!("abc/".parse::<ZitadelClientId>().unwrap().as_str(), "abc/");
        }

        #[test]
        fn refuses_an_invalid_value() {
            let error = "".parse::<ZitadelClientId>().unwrap_err();
            assert_eq!(error.code().as_str(), "config_invalid");
        }
    }

    mod zitadel_key_id {
        use super::*;

        #[test]
        fn keeps_the_text() {
            assert_eq!("abc/".parse::<ZitadelKeyId>().unwrap().as_str(), "abc/");
        }

        #[test]
        fn refuses_an_invalid_value() {
            let error = "".parse::<ZitadelKeyId>().unwrap_err();
            assert_eq!(error.code().as_str(), "config_invalid");
        }
    }

    mod zitadel_project_id {
        use super::*;

        #[test]
        fn keeps_the_text() {
            assert_eq!("abc/".parse::<ZitadelProjectId>().unwrap().as_str(), "abc/");
        }

        #[test]
        fn refuses_an_invalid_value() {
            let error = "".parse::<ZitadelProjectId>().unwrap_err();
            assert_eq!(error.code().as_str(), "config_invalid");
        }
    }

    mod zitadel_role {
        use super::*;

        #[test]
        fn keeps_the_text() {
            let value: ZitadelRole = "abc/".parse().unwrap();
            assert_eq!(value.to_string(), "abc/");
            assert_eq!(value, "abc/".parse::<ZitadelRole>().unwrap());
            assert_ne!(value, "abc".parse::<ZitadelRole>().unwrap());
            assert_eq!(serde_json::to_string(&value).unwrap(), "\"abc/\"");
        }

        #[test]
        fn refuses_an_invalid_value() {
            let error = "".parse::<ZitadelRole>().unwrap_err();
            assert_eq!(error.code().as_str(), "config_invalid");
        }

        #[test]
        fn refuses_an_empty_role_in_json() {
            assert!(serde_json::from_str::<ZitadelRole>("\"\"").is_err());
        }
    }

    mod zitadel_scope {
        use super::*;

        #[test]
        fn keeps_the_text() {
            let value: ZitadelScope = "abc/".parse().unwrap();
            assert_eq!(value.to_string(), "abc/");
            assert_eq!(value, "abc/".parse::<ZitadelScope>().unwrap());
            assert_ne!(value, "abc".parse::<ZitadelScope>().unwrap());
            assert_eq!(serde_json::to_string(&value).unwrap(), "\"abc/\"");
        }

        #[test]
        fn refuses_an_invalid_value() {
            let error = "".parse::<ZitadelScope>().unwrap_err();
            assert_eq!(error.code().as_str(), "config_invalid");
            assert!("a b".parse::<ZitadelScope>().is_err());
        }

        #[test]
        fn a_scope_with_a_colon() {
            assert!("orders:read".parse::<ZitadelScope>().is_ok());
        }

        #[test]
        fn refuses_a_scope_with_a_space() {
            assert!("a b".parse::<ZitadelScope>().is_err());
        }
    }

    mod zitadel_server_session_id {
        use super::*;

        #[test]
        fn keeps_the_text() {
            assert_eq!(
                "abc/".parse::<ZitadelServerSessionId>().unwrap().as_str(),
                "abc/"
            );
        }

        #[test]
        fn refuses_an_invalid_value() {
            let error = "".parse::<ZitadelServerSessionId>().unwrap_err();
            assert_eq!(error.code().as_str(), "config_invalid");
        }
    }

    mod zitadel_session_id {
        use super::*;

        #[test]
        fn keeps_the_text() {
            assert_eq!("abc/".parse::<ZitadelSessionId>().unwrap().as_str(), "abc/");
        }

        #[test]
        fn refuses_an_invalid_value() {
            let error = "".parse::<ZitadelSessionId>().unwrap_err();
            assert_eq!(error.code().as_str(), "config_invalid");
        }
    }

    mod zitadel_team_id {
        use super::*;

        #[test]
        fn keeps_the_text() {
            assert_eq!("abc/".parse::<ZitadelTeamId>().unwrap().as_str(), "abc/");
        }

        #[test]
        fn refuses_an_invalid_value() {
            let error = "".parse::<ZitadelTeamId>().unwrap_err();
            assert_eq!(error.code().as_str(), "config_invalid");
        }
    }

    mod zitadel_user_id {
        use super::*;

        #[test]
        fn keeps_the_text() {
            assert_eq!("abc/".parse::<ZitadelUserId>().unwrap().as_str(), "abc/");
        }

        #[test]
        fn refuses_an_invalid_value() {
            assert!("".parse::<ZitadelUserId>().is_err());
        }
    }

    mod zitadel_idp_id {
        use super::*;

        #[test]
        fn keeps_the_text() {
            assert_eq!("123".parse::<ZitadelIdpId>().unwrap().as_str(), "123");
        }

        #[test]
        fn refuses_an_invalid_value() {
            let error = "".parse::<ZitadelIdpId>().unwrap_err();
            assert_eq!(error.code().as_str(), "config_invalid");
        }
    }

    #[test]
    fn writes_back_the_scopes_that_it_read() {
        let scopes: Vec<ZitadelScope> = ["a", "b"].map(|s| s.parse().unwrap()).to_vec();
        let strings: Vec<String> = scopes.into_iter().map(String::from).collect();
        assert_eq!(strings, ["a", "b"]);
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
