use super::*;
use crate::dialect::ZitadelPrincipalKind;
use crate::identifier::ZitadelRole;
use crate::jose::ZitadelJwt;
use crate::testkit::ZitadelFakeIssuer;
use std::time::UNIX_EPOCH;

mod fixed_clock_moves_only_on_advance {
    use super::*;

    #[test]
    fn moves_only_on_advance() {
        let clock = ZitadelFixedClock::at(10);
        let first = clock.now();

        clock.advance(Duration::from_mins(1));

        assert_eq!(first, UNIX_EPOCH + Duration::from_secs(10));
        assert_eq!(clock.now(), UNIX_EPOCH + Duration::from_secs(70));
    }
}

mod fixed_random_repeats {
    use super::*;

    #[test]
    fn repeats_the_bytes() {
        let mut got = [0; 5];

        ZitadelFixedRandom::repeating(b"ab").fill(&mut got).unwrap();

        assert_eq!(&got, b"ababa");
    }

    /// By default it counts, and each counter gives the same values again.
    #[test]
    fn the_count_by_default() {
        let (one, two) = (ZitadelFixedRandom::default(), ZitadelFixedRandom::default());
        let (mut got, mut other) = ([0; 5], [0; 5]);

        one.fill(&mut got).unwrap();
        two.fill(&mut other).unwrap();

        assert_eq!(got, other);
    }
}

mod scripted_transport_fails_as_asked {
    use super::*;

    fn request() -> http::Request<Bytes> {
        http::Request::get("https://id.example.com/")
            .body(Bytes::new())
            .unwrap()
    }

    #[tokio::test]
    async fn fails_as_asked() {
        let transport = ZitadelScriptedTransport::default();
        transport.fail();
        transport.answer(200, &json!({}));

        let failed = transport.send(request()).await;

        assert!(failed.is_err_and(|e| e.is_temporary()));
        assert_eq!(transport.send(request()).await.unwrap().status(), 200);
        assert_eq!(transport.requests().len(), 2);
    }

    #[tokio::test]
    async fn without_an_answer() {
        let transport = ZitadelScriptedTransport::default();

        assert!(transport.send(request()).await.is_err());
    }
}

fn session_of(user: &ZitadelFakeUser) -> ZitadelUserSession {
    let request = user.request(http::Method::GET, "/");
    let session = request.extensions().get::<ZitadelUserSession>();
    session.expect("a session").clone()
}

mod fake_user_is_in_the_context_of_its_request {
    use super::*;

    #[test]
    fn puts_the_user_in_its_request() {
        let user = ZitadelFakeUser::new("ada").team("acme").mfa();

        let session = session_of(&user);

        assert_eq!(session.user_id.as_str(), "ada");
        assert_eq!(session.team.as_ref().unwrap().as_str(), "acme");
        assert_eq!(session.acr.as_deref(), Some("mfa"));
        assert!(session.access_token().is_ok());
    }
}

mod fake_user_request {
    use super::*;

    #[test]
    fn a_service_is_a_principal_without_a_session() {
        let service = ZitadelFakeUser::new("robot")
            .as_service()
            .role("admin", "team-1")
            .scope("orders:read");

        let request = service.request(http::Method::GET, "/");

        assert!(request.extensions().get::<ZitadelUserSession>().is_none());
        let principal = request.extensions().get::<ZitadelPrincipal>().unwrap();
        assert_eq!(principal.kind, ZitadelPrincipalKind::Service);
        assert_eq!(principal.id.as_str(), "robot");
        assert!(principal.has_scope(&"orders:read".parse().unwrap()));
        let admin: ZitadelRole = "admin".parse().unwrap();
        assert!(principal.has_role(&admin, Some(&"team-1".parse().unwrap())));
    }

    #[tokio::test]
    async fn gives_a_fake_user_a_session_and_a_token() {
        let ada = ZitadelFakeUser::new("ada")
            .role("admin", "t")
            .scope("s");
        let session = session_of(&ada);
        assert_eq!(session.user_id.as_str(), "ada");

        let issuer = ZitadelFakeIssuer::new(ZitadelFixedClock::at(1_800_000_000));
        let token = issuer.access_token(&ada, "a", 3600).await;
        let jwt = ZitadelJwt::parse(&token).unwrap();
        let claims = jwt.unverified_claims();
        assert_eq!(claims.string("sub"), Some("ada"));
        assert_eq!(claims.string("scope"), Some("s"));
    }

    #[test]
    fn gives_the_request_of_a_user() {
        let request = ZitadelFakeUser::new("ada")
            .mfa()
            .request(http::Method::GET, "/x");

        assert_eq!(request.uri().path(), "/x");
        let session = request.extensions().get::<ZitadelUserSession>().unwrap();
        assert_eq!(session.user_id.as_str(), "ada");
        assert_eq!(session.acr.as_deref(), Some("mfa"));
    }
}

mod clock_and_random {
    use super::*;

    #[test]
    fn moves_the_clock() {
        let clock = ZitadelFixedClock::at(10);

        clock.advance(Duration::from_secs(1));

        assert_eq!(clock.now(), UNIX_EPOCH + Duration::from_secs(11));
    }

    #[tokio::test]
    async fn breaks_the_next_calls_and_repeats_known_bytes() {
        let transport = ZitadelScriptedTransport::default();
        transport.fail();
        transport.answer(200, &json!({}));
        let request = || {
            http::Request::get("https://id.example.com/")
                .body(Bytes::new())
                .unwrap()
        };
        assert!(transport.send(request()).await.is_err());
        assert_eq!(transport.send(request()).await.unwrap().status(), 200);

        let mut got = [0; 3];
        ZitadelFixedRandom::repeating(b"ab").fill(&mut got).unwrap();
        assert_eq!(&got, b"aba");
    }
}
