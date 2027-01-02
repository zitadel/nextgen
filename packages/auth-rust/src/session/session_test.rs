use super::*;
use crate::config::{ZitadelAuthConfig, ZitadelWebLogin};
use crate::credential::{ZitadelAccessToken, ZitadelRefreshToken, ZitadelSealer, ZitadelSecret};
use crate::dialect::{ZitadelPrincipalKind, ZitadelV4Dialect};
use crate::grant::tests::client;
use crate::session::{ZitadelCookieSession, ZitadelMemoryStore, ZitadelStoredSession};
use crate::testkit::{ZitadelFakeIssuer, ZitadelFixedClock, ZitadelScriptedTransport, services};
use std::time::Duration;

pub(crate) const LIFETIME: ZitadelLifetime = ZitadelLifetime {
    idle: Duration::from_hours(1),
    max: Duration::from_hours(4),
};

pub(crate) const START: u64 = 10_000;

/// A clock, a login server that answers from a list, and the parts that use both.
pub(crate) struct World {
    pub(crate) clock: ZitadelFixedClock,
    pub(crate) transport: ZitadelScriptedTransport,
    pub(crate) services: ZitadelServices,
}

impl World {
    pub(crate) fn new() -> Self {
        let clock = ZitadelFixedClock::at(START);
        let transport = ZitadelScriptedTransport::default();
        let services = services(transport.clone(), clock.clone());
        Self {
            clock,
            transport,
            services,
        }
    }

    pub(crate) fn cookie_source(&self) -> ZitadelCookieSession {
        ZitadelCookieSession::new(sealer(), LIFETIME, &url(), self.services.clone())
    }

    /// Sessions that renew. The first answer of the server is its metadata.
    fn sessions(&self, source: Arc<dyn ZitadelUserSessionSource>) -> ZitadelSessions {
        self.transport.answer(
            200,
            &serde_json::json!({"issuer": "https://issuer.test",
                "token_endpoint": "https://issuer.test/token",
                "jwks_uri": "https://issuer.test/keys"}),
        );
        let (client, _) = client(&self.services);
        ZitadelSessions::new(
            source,
            ZitadelTokenRenewer::new(client, Some(sealer()), self.services.clone()),
            self.services.clone(),
            url(),
        )
    }
}

/// The settings of a web application of the fake login server.
pub(crate) fn web_config() -> ZitadelAuthConfig {
    let web = ZitadelWebLogin::new(
        "https://app.test/auth/callback",
        [ZitadelSecret::new("s".repeat(32))],
        ZitadelLifetime::idle(Duration::from_hours(1)),
    )
    .unwrap();
    ZitadelAuthConfig::new(
        ZitadelFakeIssuer::ISSUER.parse().unwrap(),
        "client".parse().unwrap(),
    )
    .web_login(web)
}

pub(crate) fn sealer() -> ZitadelSealer {
    ZitadelSealer::new(&[ZitadelSecret::new("s".repeat(32))]).unwrap()
}

pub(crate) fn url() -> Url {
    Url::parse("https://app.test/auth/callback").unwrap()
}

/// The session of a login at [`START`], whose token ends ten minutes later.
pub(crate) fn login() -> ZitadelUserSession {
    let mut tokens = ZitadelTokenSet::new(ZitadelAccessToken::new("access-old"), START + 600);
    tokens.refresh_token = Some(ZitadelRefreshToken::new("refresh-old"));
    let mut session =
        ZitadelUserSession::new("s1".parse().unwrap(), "ada".parse().unwrap(), tokens, START);
    session.server_session_id = Some("z1".parse().unwrap());
    session
}

/// A request with these cookies, without those that clear one.
pub(crate) fn request(cookies: &[HeaderValue]) -> Parts {
    let pairs: Vec<_> = cookies
        .iter()
        .map(|c| c.to_str().unwrap().split(';').next().unwrap())
        .filter(|c| !c.ends_with('='))
        .collect();
    http::Request::get("https://app.test/")
        .header(http::header::COOKIE, pairs.join("; "))
        .body(())
        .unwrap()
        .into_parts()
        .0
}

fn scopes() -> Vec<ZitadelScope> {
    vec!["orders:read".parse().unwrap()]
}

mod fresh_renews {
    use super::*;

    /// Opens the session of [`login`] this many seconds after it, and renews when due.
    async fn opened(after: u64) -> ZitadelRenewedSession {
        let world = World::new();
        let source = Arc::new(world.cookie_source());
        let sessions = world.sessions(source.clone());
        world.transport.answer(
            200,
            &serde_json::json!({"access_token": "access-new", "token_type": "Bearer",
                "expires_in": 600, "refresh_token": "refresh-new"}),
        );
        let mut before = login();
        before.tokens.scopes = scopes();
        let cookies = source.save(&before).await.unwrap();
        world.clock.advance(Duration::from_secs(after));
        sessions.open(&request(&cookies)).await.unwrap().unwrap()
    }

    #[tokio::test]
    async fn renews_an_expiring_token_and_returns_the_new_cookie() {
        let renewed = opened(600).await;

        assert_ne!(renewed.cookies.len(), 0);
        let token = renewed.session.access_token().unwrap();
        assert_eq!(token.reveal(), "access-new");
    }

    /// An answer without scopes keeps the granted ones.
    #[tokio::test]
    async fn the_granted_scopes_stay() {
        assert_eq!(opened(600).await.session.tokens.scopes, scopes());
    }

    #[tokio::test]
    async fn a_token_that_ends_within_30_seconds() {
        let renewed = opened(571).await;
        assert_eq!(renewed.session.tokens.access_token.reveal(), "access-new");
    }

    #[tokio::test]
    async fn a_token_that_is_still_good_for_30_seconds() {
        let renewed = opened(570).await;
        assert_eq!(renewed.session.tokens.access_token.reveal(), "access-old");
    }

    #[tokio::test]
    async fn a_token_without_an_expiry_is_never_renewed() {
        let world = World::new();
        let source = Arc::new(world.cookie_source());
        let sessions = world.sessions(source.clone());
        let mut lasting = login();
        lasting.tokens.expires_at = 0;
        let cookies = source.save(&lasting).await.unwrap();
        world.clock.advance(Duration::from_mins(50));

        let opened = sessions.open(&request(&cookies)).await.unwrap().unwrap();

        let token = opened.session.access_token().unwrap();
        assert_eq!(token.reveal(), "access-old");
        assert_eq!(world.transport.requests().len(), 0);
    }

    /// Loads a session that a logout ends before it is saved again.
    struct Ended(ZitadelCookieSession);

    #[async_trait::async_trait]
    impl ZitadelUserSessionSource for Ended {
        async fn load(&self, request: &Parts) -> Result<Option<ZitadelUserSession>> {
            self.0.load(request).await
        }
        async fn save(&self, _: &ZitadelUserSession) -> Result<Vec<HeaderValue>> {
            Err(ZitadelAuthError::login_required(None))
        }
        async fn end(&self, session: ZitadelUserSession) -> Result<Vec<HeaderValue>> {
            self.0.end(session).await
        }
    }

    #[tokio::test]
    async fn a_logout_during_a_renewal_wins() {
        let world = World::new();
        let cookies = world.cookie_source().save(&login()).await.unwrap();
        let sessions = world.sessions(Arc::new(Ended(world.cookie_source())));
        world.transport.answer(
            200,
            &serde_json::json!({"access_token": "access-new", "token_type": "Bearer"}),
        );
        world.clock.advance(Duration::from_secs(600));

        let opened = sessions.open(&request(&cookies)).await.unwrap();

        assert!(opened.is_none());
    }
}

mod refused_renewal_keeps_the_cookie {
    use super::*;

    /// Opens a cookie session this many seconds after the login, when the renewal fails.
    async fn opened(after: u64, status: u16) -> Option<ZitadelRenewedSession> {
        let world = World::new();
        let source = Arc::new(world.cookie_source());
        let sessions = world.sessions(source.clone());
        world
            .transport
            .answer(status, &serde_json::json!({"error": "invalid_request"}));
        let cookies = source.save(&login()).await.unwrap();
        world.clock.advance(Duration::from_secs(after));
        sessions.open(&request(&cookies)).await.unwrap()
    }

    fn code(opened: &ZitadelRenewedSession) -> Option<&'static str> {
        let token = opened.session.access_token();
        token.err().map(|e| e.code().as_str())
    }

    #[tokio::test]
    async fn before_the_token_expires() {
        let opened = opened(599, 400).await.unwrap();
        assert_eq!(opened.cookies.len(), 0);
        assert_eq!(code(&opened), None);
    }

    #[tokio::test]
    async fn just_after_the_token_expired() {
        let opened = opened(601, 400).await.unwrap();
        assert_eq!(opened.cookies.len(), 0);
        assert_eq!(code(&opened), Some("try_again"));
    }

    #[tokio::test]
    async fn long_after_the_token_expired() {
        assert!(opened(720, 400).await.is_none());
    }

    #[tokio::test]
    async fn ends_a_login_without_a_refresh_token_with_its_token() {
        let world = World::new();
        let source = Arc::new(world.cookie_source());
        let sessions = world.sessions(source.clone());
        let mut last = login();
        last.tokens.refresh_token = None;
        let cookies = source.save(&last).await.unwrap();
        world.clock.advance(Duration::from_secs(600));
        assert!(sessions.open(&request(&cookies)).await.unwrap().is_none());
    }

    #[tokio::test]
    async fn keeps_the_session_when_the_server_is_down() {
        let opened = opened(900, 503).await.unwrap();
        assert_eq!(code(&opened), Some("server_unavailable"));
        assert_eq!(opened.cookies.len(), 0);
    }
}

mod refused_renewal_ends_a_stored_session {
    use super::*;

    /// A stored session whose renewal the server refuses.
    async fn refused() -> (ZitadelSessions, ZitadelMemoryStore, Vec<HeaderValue>) {
        let world = World::new();
        let store = ZitadelMemoryStore::default();
        let source = Arc::new(ZitadelStoredSession::new(
            store.clone(),
            sealer(),
            LIFETIME,
            &url(),
            world.services.clone(),
        ));
        let sessions = world.sessions(source.clone());
        let cookies = source.save(&login()).await.unwrap();
        world.clock.advance(Duration::from_secs(600));
        world
            .transport
            .answer(400, &serde_json::json!({"error": "invalid_grant"}));
        (sessions, store, cookies)
    }

    #[tokio::test]
    async fn ends_a_stored_session_after_a_refusal() {
        let (sessions, store, cookies) = refused().await;

        let (opened, cleared) = sessions.fresh(&request(&cookies)).await.unwrap();

        assert!(opened.is_none());
        assert_eq!(cleared.len(), 1);
        assert!(cleared[0].to_str().unwrap().contains("Max-Age=0"));
        let id = "s1".parse().unwrap();
        let record = crate::session::ZitadelUserSessionStore::read(&store, &id);
        assert!(record.await.unwrap().is_none());
    }

    #[tokio::test]
    async fn open_says_that_the_renewal_was_refused() {
        let (sessions, _, cookies) = refused().await;

        let opened = sessions.open(&request(&cookies)).await;

        assert!(matches!(opened, Err(ZitadelAuthError::RenewalRefused)));
    }
}

mod switch_team {
    use super::*;

    async fn switched(team: &str) -> Result<()> {
        let world = World::new();
        let sessions = world.sessions(Arc::new(world.cookie_source()));
        let mut session = login();
        session.team = Some("a".parse().unwrap());
        let team = team.parse().unwrap();
        sessions.switch_team(&session, team).await.map(|_| ())
    }

    #[tokio::test]
    async fn the_team_of_the_session() {
        assert!(switched("a").await.is_ok());
    }

    #[tokio::test]
    async fn another_team_needs_a_login() {
        let other = switched("b").await;

        let Err(ZitadelAuthError::LoginRequired { login_url, .. }) = other else {
            panic!("another team needs a login");
        };
        assert_eq!(
            login_url.unwrap().to_string(),
            "https://app.test/auth/callback?team=b"
        );
    }

    #[tokio::test]
    async fn switches_only_to_the_active_team_without_a_new_login() {
        assert!(switched("a").await.is_ok());
        let other = switched("b").await;
        assert!(matches!(other, Err(ZitadelAuthError::LoginRequired { .. })));
    }
}

mod principal_and_context {
    use super::*;

    #[test]
    fn the_principal_is_the_user_of_the_session() {
        let mut session = login();
        session.team = Some("team-2".parse().unwrap());
        session.server_session_id = None;

        let principal = session.principal(&ZitadelV4Dialect).unwrap();

        assert_eq!(principal.kind, ZitadelPrincipalKind::User);
        assert_eq!(principal.id.as_str(), "ada");
        assert_eq!(principal.claims.string("sid"), Some("s1"));
        assert_eq!(principal.team, session.team);
    }

    #[test]
    fn what_the_session_holds_is_in_the_principal() {
        let mut session = login();
        session.server_session_id = Some("server-1".parse().unwrap());
        session.acr = Some("gold".into());

        let principal = session.principal(&ZitadelV4Dialect).unwrap();

        assert_eq!(principal.claims.string("sid"), Some("server-1"));
        assert_eq!(principal.claims.string("acr"), Some("gold"));
    }

    #[test]
    fn the_session_is_read_from_a_request() {
        let mut extensions = http::Extensions::new();
        assert!(extensions.get::<ZitadelUserSession>().is_none());

        extensions.insert(login());

        let found = extensions.get::<ZitadelUserSession>().unwrap();
        assert_eq!(found.id.as_str(), "s1");
    }

    #[test]
    fn describes_the_caller() {
        let mut session = login();
        session.amr = vec!["mfa".into()];
        session.auth_time = Some(7);
        session.actor = Some("eve".parse().unwrap());

        let principal = session.principal(&ZitadelV4Dialect).unwrap();

        assert_eq!(principal.claims.number("auth_time"), Some(7));
        assert_eq!(principal.claims.strings("amr"), ["mfa"]);
        assert_eq!(principal.actor.unwrap().as_str(), "eve");
    }

    #[test]
    fn gives_the_token_until_it_expires_then_try_again() {
        let mut session = login();
        assert_eq!(session.access_token().unwrap().reveal(), "access-old");
        session.checked_at = START + 3600;
        let expired = session.access_token().err().unwrap();
        assert_eq!(expired.code().as_str(), "try_again");
    }

    #[test]
    fn needs_a_login_for_a_resource_that_it_has_no_token_for() {
        let session = login();
        let api: ZitadelResourceUrl = "https://a.example.com/".parse().unwrap();
        let missing = session.access_token_for(&api).err().unwrap();
        assert_eq!(missing.code().as_str(), "login_required");
    }
}

#[test]
fn gives_the_principal_the_granted_scopes() {
    let mut session = login();
    session.tokens.scopes = scopes();

    let principal = session.principal(&ZitadelV4Dialect).unwrap();

    assert_eq!(principal.claims.string("scope"), Some("orders:read"));
    assert!(principal.has_scope(&"orders:read".parse().unwrap()));
    assert!(!principal.has_scope(&"orders:write".parse().unwrap()));
}

mod renewed_tokens_are_kept {
    use super::*;

    #[tokio::test]
    async fn a_stored_session_keeps_the_renewed_refresh_token() {
        let world = World::new();
        let store = ZitadelMemoryStore::default();
        let source = Arc::new(ZitadelStoredSession::new(
            store,
            sealer(),
            LIFETIME,
            &url(),
            world.services.clone(),
        ));
        let sessions = world.sessions(source.clone());
        world.transport.answer(
            200,
            &serde_json::json!({"access_token": "access-new", "token_type": "Bearer",
                "expires_in": 600, "refresh_token": "refresh-new"}),
        );
        let cookies = source.save(&login()).await.unwrap();
        world.clock.advance(Duration::from_secs(600));
        assert!(sessions.open(&request(&cookies)).await.unwrap().is_some());

        let after = sessions.load(&request(&cookies)).await.unwrap().unwrap();

        let refresh = after
            .tokens
            .refresh_token
            .as_ref()
            .map(ZitadelRefreshToken::reveal);
        assert_eq!(refresh, Some("refresh-new"));
    }
    #[tokio::test]
    async fn renews_a_stored_session_once_for_parallel_requests_and_saves_it() {
        let world = World::new();
        let store = ZitadelMemoryStore::default();
        let source = Arc::new(ZitadelStoredSession::new(
            store,
            sealer(),
            LIFETIME,
            &url(),
            world.services.clone(),
        ));
        let sessions = world.sessions(source.clone());
        world.transport.answer(
            200,
            &serde_json::json!({"access_token": "access-new", "token_type": "Bearer",
                "expires_in": 600, "refresh_token": "refresh-new"}),
        );
        let cookies = source.save(&login()).await.unwrap();
        world.clock.advance(Duration::from_secs(600));
        let first_request = request(&cookies);
        let second_request = request(&cookies);
        let (first, second) = tokio::join!(
            sessions.open(&first_request),
            sessions.open(&second_request),
        );
        assert!(first.unwrap().is_some());
        assert!(second.unwrap().is_some());
        let token_requests = world
            .transport
            .requests()
            .iter()
            .filter(|(_, uri, _)| uri.ends_with("/token"))
            .count();
        assert_eq!(token_requests, 1);

        let after = sessions.load(&request(&cookies)).await.unwrap().unwrap();

        let refresh = after
            .tokens
            .refresh_token
            .as_ref()
            .map(ZitadelRefreshToken::reveal);
        assert_eq!(refresh, Some("refresh-new"));
    }
}

mod lapsed_session {
    use super::*;

    #[tokio::test]
    async fn clears_the_cookie_of_an_expired_session() {
        let world = World::new();
        let source = Arc::new(world.cookie_source());
        let sessions = world
            .sessions(source.clone())
            .with_lapsing(Some(source.clone()));
        let cookies = source.save(&login()).await.unwrap();
        world.clock.advance(Duration::from_hours(5));

        let (session, cleared) = sessions.fresh(&request(&cookies)).await.unwrap();

        assert!(session.is_none());
        assert_eq!(cleared.len(), 10);
        assert!(sessions.open(&request(&cookies)).await.unwrap().is_none());
    }
}

mod load_does_not_renew {
    use super::*;

    #[tokio::test]
    async fn does_not_renew_on_load_so_that_no_cookie_is_lost() {
        let world = World::new();
        let source = Arc::new(world.cookie_source());
        let sessions = world.sessions(source.clone());
        let cookies = source.save(&login()).await.unwrap();
        sessions.load(&request(&cookies)).await.unwrap();
        assert_eq!(world.transport.requests(), Vec::new());
    }
}
