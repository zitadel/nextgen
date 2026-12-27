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
    async fn for_a_logout() {
        let issuer = issuer(1_800_000_000);
        let token = issuer.logout_token(Some("ada"), Some("sid")).await;
        check(&token, "sid", "sid");
    }
}

mod transport_and_issuer {
    use super::*;

    #[tokio::test]
    async fn a_scripted_failure_comes_before_the_issuer() {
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

    #[tokio::test]
    async fn a_token_names_its_user() {
        let user = ZitadelFakeUser::new("ada").role("admin", "acme");

        let token = issuer(1000).access_token(&user, "https://api", 3600).await;

        let token = ZitadelJwt::parse(&token).unwrap();
        assert_eq!(token.unverified_claims().string("sub"), Some("ada"));
    }
}
