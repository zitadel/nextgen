use super::*;
use crate::testkit::ZitadelScriptedTransport;

const API: &str = "https://api.example.com";

fn issuer(now: u64) -> ZitadelFakeIssuer {
    ZitadelFakeIssuer::new(ZitadelFixedClock::at(now))
}

mod fake_issuer_signs_tokens {
    use super::*;

    fn check(token: &str, claim: &str, wanted: &str) {
        let token = ZitadelJwt::parse(token).unwrap();
        let claims = token.unverified_claims();
        assert_eq!(claims.string(claim), Some(wanted));
        assert_eq!(claims.string("iss"), Some(ZitadelFakeIssuer::ISSUER));
    }

    #[tokio::test]
    async fn signs_tokens_that_its_own_keys_verify() {
        let issuer = issuer(1_800_000_000);
        let token = issuer
            .access_token(&ZitadelFakeUser::new("ada"), API, 3600)
            .await;
        let jwt = ZitadelJwt::parse(&token).unwrap();

        let verified = jwt.verify(
            issuer.signer.public_key(),
            &crate::jose::ZitadelStandardAlgorithms::all(),
        );

        assert!(verified.is_ok());
    }

    #[tokio::test]
    async fn builds_a_logout_token_for_a_user_that_logged_in() {
        let issuer = issuer(1_800_000_000);
        issuer.sign_in(ZitadelFakeUser::new("grace").mfa());

        let token = issuer.logout_token(Some("grace"), None).await;

        check(&token, "sub", "grace");
    }

    #[tokio::test]
    async fn signs_user_service_and_logout_tokens() {
        let issuer = issuer(1_800_000_000);
        let user = issuer
            .access_token(&ZitadelFakeUser::new("ada"), API, 3600)
            .await;
        check(&user, "sub", "ada");
        let service = issuer.service_token("job", API).await;
        check(&service, "sub", "job");
        let logout = issuer.logout_token(Some("ada"), Some("sid")).await;
        check(&logout, "sid", "sid");
    }

    #[tokio::test]
    async fn for_a_user() {
        let user = ZitadelFakeUser::new("ada");
        let token = issuer(1_800_000_000).access_token(&user, API, 3600).await;
        check(&token, "sub", "ada");
    }

    #[tokio::test]
    async fn for_a_service() {
        let token = issuer(1_800_000_000).service_token("job", API).await;
        check(&token, "sub", "job");
    }

    #[tokio::test]
    async fn for_a_logout_of_a_user() {
        let issuer = issuer(1_800_000_000);
        let token = issuer.logout_token(Some("ada"), None).await;
        check(&token, "sub", "ada");
    }

    #[tokio::test]
    async fn for_a_logout() {
        let issuer = issuer(1_800_000_000);
        let token = issuer.logout_token(Some("ada"), Some("sid")).await;
        check(&token, "sid", "sid");
    }
}

mod fake_issuer_serves {
    use super::*;

    fn form(pairs: &[(&str, &str)]) -> Bytes {
        let mut serializer = url::form_urlencoded::Serializer::new(String::new());
        for (name, value) in pairs {
            serializer.append_pair(name, value);
        }
        Bytes::from(serializer.finish())
    }

    fn post(path: &str, body: Bytes) -> http::Request<Bytes> {
        http::Request::post(format!("{}{path}", ZitadelFakeIssuer::ISSUER))
            .body(body)
            .unwrap()
    }

    #[tokio::test]
    async fn an_unknown_path_is_not_found() {
        let issuer = issuer(1_800_000_000);
        let request = http::Request::get(format!("{}/unknown", ZitadelFakeIssuer::ISSUER))
            .body(Bytes::new())
            .unwrap();

        let response = issuer.send(request).await.unwrap();

        assert_eq!(response.status(), 404);
    }
}

mod transport_and_issuer {
    use super::*;

    fn form(pairs: &[(&str, &str)]) -> Bytes {
        let mut serializer = url::form_urlencoded::Serializer::new(String::new());
        for (name, value) in pairs {
            serializer.append_pair(name, value);
        }
        Bytes::from(serializer.finish())
    }

    fn post(path: &str, body: Bytes) -> http::Request<Bytes> {
        http::Request::post(format!("{}{path}", ZitadelFakeIssuer::ISSUER))
            .body(body)
            .unwrap()
    }

    #[tokio::test]
    async fn records_revoked_tokens() {
        let issuer = issuer(1_800_000_000);

        let response = issuer
            .send(post("/revoke", form(&[("token", "one")])))
            .await
            .unwrap();

        assert_eq!(response.status(), 200);
        assert_eq!(issuer.revoked(), ["one"]);
    }

    #[test]
    fn sends_a_browser_back_with_a_code() {
        let issuer = issuer(1_800_000_000);
        let login = "https://issuer.test/authorize?state=s1&nonce=n&code_challenge=c";

        let query = issuer.authorize(login);

        let pairs: Vec<(String, String)> = url::form_urlencoded::parse(query.as_bytes())
            .into_owned()
            .collect();
        assert!(pairs.contains(&("code".to_owned(), "code-1".to_owned())));
        assert!(pairs.contains(&("state".to_owned(), "s1".to_owned())));
    }

    #[tokio::test]
    async fn does_not_accept_a_token_that_it_did_not_sign() {
        let issuer = issuer(1_800_000_000);
        let stranger = issuer(1_800_000_000);
        let token = stranger
            .access_token(&ZitadelFakeUser::new("ada"), API, 3600)
            .await;

        let response = issuer
            .send(post("/introspect", form(&[("token", token.as_str())])))
            .await
            .unwrap();

        let answer: Value = serde_json::from_slice(response.body()).unwrap();
        assert_eq!(answer, json!({"active": false}));
    }

    #[tokio::test]
    async fn answers_through_a_broken_transport() {
        let transport = ZitadelScriptedTransport::over(issuer(1000));
        transport.fail();
        let request = || {
            let address = format!(
                "{}/.well-known/openid-configuration",
                ZitadelFakeIssuer::ISSUER
            );
            http::Request::get(address).body(Bytes::new()).unwrap()
        };

        assert!(transport.send(request()).await.is_err());

        assert_eq!(transport.send(request()).await.unwrap().status(), 200);
    }
}

mod fake_clock {
    use super::*;

    #[tokio::test]
    async fn the_issuer_clock_moves_forward() {
        let clock = ZitadelFixedClock::at(1000);
        let issuer = ZitadelFakeIssuer::new(clock.clone());
        clock.advance(std::time::Duration::from_secs(60));

        let token = issuer.service_token("job", API).await;

        let jwt = ZitadelJwt::parse(&token).unwrap();
        assert_eq!(jwt.unverified_claims().number("iat"), Some(1060));
    }
}

mod transport_and_issuer_token {
    use super::*;

    #[tokio::test]
    async fn a_token_names_its_user() {
        let user = ZitadelFakeUser::new("ada").role("admin", "acme");

        let token = issuer(1000).access_token(&user, "https://api", 3600).await;

        let token = ZitadelJwt::parse(&token).unwrap();
        assert_eq!(token.unverified_claims().string("sub"), Some("ada"));
    }
}
