use super::*;
use async_trait::async_trait;
use http::HeaderValue;
use serde_json::json;

use crate::auth::ZitadelAuth;
use crate::config::ZitadelAuthConfig;
use crate::credential::ZitadelAccessToken;
use crate::dialect::{ZitadelDialect as _, ZitadelV4Dialect};
use crate::grant::ZitadelTokenSet;
use crate::session::{ZitadelUserSession, ZitadelUserSessionSource};
use crate::testkit::{ZitadelFakeIssuer, ZitadelFixedClock};

/// The web session of one user, named by the header `x-user`.
struct Signed;

#[async_trait]
impl ZitadelUserSessionSource for Signed {
    async fn load(&self, parts: &http::request::Parts) -> Result<Option<ZitadelUserSession>> {
        let Some(user) = parts.headers.get("x-user") else {
            return Ok(None);
        };
        let tokens = ZitadelTokenSet::new(ZitadelAccessToken::new("a"), u64::MAX / 2);
        Ok(Some(ZitadelUserSession::new(
            "s".parse()?,
            user.to_str().unwrap().parse()?,
            tokens,
            0,
        )))
    }
    async fn save(&self, _: &ZitadelUserSession) -> Result<Vec<HeaderValue>> {
        Ok(Vec::new())
    }
    async fn end(&self, _: ZitadelUserSession) -> Result<Vec<HeaderValue>> {
        Ok(Vec::new())
    }
}

fn endpoint(clock: &ZitadelFixedClock) -> ZitadelMcpEndpoint {
    let secret = "s".repeat(32);
    let variables = [
        ("ZITADEL_ISSUER", ZitadelFakeIssuer::ISSUER),
        ("ZITADEL_CLIENT_ID", "client"),
        ("ZITADEL_REDIRECT_URL", "https://app.test/auth/callback"),
        ("ZITADEL_SECRET", &secret),
        ("ZITADEL_SESSION_IDLE", "600"),
        ("ZITADEL_SESSION_MAX", "600"),
    ]
    .map(|(k, v)| (k.into(), v.into()));
    let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(variables).unwrap())
        .http_client(ZitadelFakeIssuer::new(clock.clone()))
        .clock(clock.clone())
        .session_source(Signed)
        .build()
        .unwrap();
    ZitadelMcpEndpoint::builder(&auth)
        .resource_url("https://app.test/mcp".parse().unwrap())
        .build()
        .unwrap()
}

fn call(arguments: &str) -> http::request::Parts {
    let mut parts = http::Request::new(()).into_parts().0;
    let claims = serde_json::from_value(json!({"sub": "ada"})).unwrap();
    parts
        .extensions
        .insert(ZitadelV4Dialect.principal(&claims).unwrap());
    parts.extensions.insert(CalledTool {
        name: "connect".into(),
        arguments: serde_json::from_str(arguments).unwrap(),
    });
    parts
}

fn link(asked: ZitadelUrlQuestionState) -> String {
    let result = serde_json::to_value(asked.result.unwrap()).unwrap();
    result["inputRequests"]["url"]["params"]["url"]
        .as_str()
        .unwrap()
        .to_owned()
}

fn page(address: &str, user: &str) -> http::request::Parts {
    http::Request::get(address)
        .header("x-user", user)
        .body(())
        .unwrap()
        .into_parts()
        .0
}

mod ask_url {
    use super::*;

    struct Asking {
        clock: ZitadelFixedClock,
        endpoint: ZitadelMcpEndpoint,
    }

    fn question() -> ZitadelUrlQuestion {
        ZitadelUrlQuestion::new("/connect/google", "Connect.")
    }

    impl Asking {
        fn new() -> Self {
            let clock = ZitadelFixedClock::at(1000);
            let endpoint = endpoint(&clock);
            Self { clock, endpoint }
        }

        /// The link of the question about one call.
        async fn link(&self, arguments: &str) -> String {
            link(
                self.endpoint
                    .ask_url(&call(arguments), question())
                    .await
                    .unwrap(),
            )
        }

        async fn complete(&self, address: &str) {
            let answer = self
                .endpoint
                .url_answer(&page(address, "ada"))
                .await
                .unwrap();
            answer.complete().await.unwrap();
        }

        async fn answered(&self, arguments: &str) -> bool {
            let parts = call(arguments);
            self.endpoint
                .ask_url(&parts, question())
                .await
                .unwrap()
                .answered
        }
    }

    #[tokio::test]
    async fn a_call_is_asked_with_a_link_to_the_application() {
        let it = Asking::new();
        assert!(!it.answered(r#"{"a":1}"#).await);
        let url = url::Url::parse(&it.link(r#"{"a":1}"#).await).unwrap();
        assert_eq!(url.host_str(), Some("app.test"));
        assert_eq!(url.path(), "/connect/google");
    }

    #[tokio::test]
    async fn only_the_asked_user_answers() {
        let it = Asking::new();
        let address = it.link("{}").await;
        let other = it.endpoint.url_answer(&page(&address, "eve")).await;
        assert!(matches!(
            other,
            Err(ZitadelAuthError::PermissionMissing { .. })
        ));
        it.complete(&address).await;
    }

    #[tokio::test]
    async fn other_arguments_ask_again() {
        let it = Asking::new();
        let address = it.link(r#"{"a":1,"b":2}"#).await;
        it.complete(&address).await;
        assert!(!it.answered(r#"{"a":2}"#).await);
    }

    #[tokio::test]
    async fn the_order_of_arguments_does_not_matter_and_an_answer_counts_once() {
        let it = Asking::new();
        let address = it.link(r#"{"a":1,"b":2}"#).await;
        it.complete(&address).await;
        assert!(it.answered(r#"{"b":2, "a":1}"#).await);
        assert!(!it.answered(r#"{"a":1,"b":2}"#).await);
    }

    #[tokio::test]
    async fn a_path_that_leads_away_is_refused() {
        let it = Asking::new();
        for path in ["https://evil.com/x", "//evil.com", "/\\evil.com", "x"] {
            let question = ZitadelUrlQuestion::new(path, "m");
            let asked = it.endpoint.ask_url(&call("{}"), question).await;
            assert!(asked.is_err(), "{path}");
        }
    }

    #[tokio::test]
    async fn an_old_question_is_refused() {
        let it = Asking::new();
        let address = it.link("{}").await;
        it.clock.advance(Duration::from_secs(3600));
        let late = it.endpoint.url_answer(&page(&address, "ada")).await;
        assert!(matches!(late, Err(ZitadelAuthError::CallbackInvalid)));
    }
}
