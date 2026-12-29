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
    built(clock, Vec::new()).unwrap()
}

fn built(clock: &ZitadelFixedClock, consent: Vec<url::Url>) -> Result<ZitadelMcpEndpoint> {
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
        .consent_origins(consent)
        .build()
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
        url_mode: true,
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
    async fn asks_with_a_link_and_takes_the_answer_of_that_user_once() {
        let it = Asking::new();
        let address = it.link("{}").await;
        let link = url::Url::parse(&address).unwrap();
        assert_eq!(link.host_str(), Some("app.test"));
        assert_eq!(link.path(), "/connect/google");
        assert!(
            link.query()
                .is_some_and(|query| query.starts_with("question="))
        );
        it.complete(&address).await;
        assert!(it.answered("{}").await);
        assert!(!it.answered("{}").await);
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
    async fn a_changed_link_is_refused() {
        let it = Asking::new();
        let address = it.link("{}").await;
        let changed = it
            .endpoint
            .url_answer(&page(&format!("{address}x"), "ada"))
            .await;
        assert!(matches!(changed, Err(ZitadelAuthError::CallbackInvalid)));
    }

    #[tokio::test]
    async fn a_blank_message_or_a_ttl_above_the_limit_is_refused() {
        let it = Asking::new();
        let blank = ZitadelUrlQuestion::new("/connect/google", "");
        assert!(it.endpoint.ask_url(&call("{}"), blank).await.is_err());
        let mut long = question();
        long.ttl = Duration::from_secs(3601);
        assert!(it.endpoint.ask_url(&call("{}"), long).await.is_err());
    }

    #[tokio::test]
    async fn refuses_another_user_a_changed_link_and_an_old_question() {
        let it = Asking::new();
        let address = it.link("{}").await;
        let other = it.endpoint.url_answer(&page(&address, "eve")).await;
        assert!(matches!(
            other,
            Err(ZitadelAuthError::PermissionMissing { .. })
        ));
        let changed = it
            .endpoint
            .url_answer(&page(&format!("{address}x"), "ada"))
            .await;
        assert!(matches!(changed, Err(ZitadelAuthError::CallbackInvalid)));
        it.clock.advance(QUESTION_LIFE + Duration::from_secs(1));
        let late = it.endpoint.url_answer(&page(&address, "ada")).await;
        assert!(matches!(late, Err(ZitadelAuthError::CallbackInvalid)));
    }

    #[tokio::test]
    async fn refuses_each_question() {
        let it = Asking::new();
        let mut long = question();
        long.ttl = Duration::from_secs(3601);
        for asked in [
            ZitadelUrlQuestion::new("https://evil.example/x", "Connect."),
            ZitadelUrlQuestion::new("//evil.example/x", "Connect."),
            ZitadelUrlQuestion::new("/connect/google", ""),
            long,
        ] {
            assert!(it.endpoint.ask_url(&call("{}"), asked).await.is_err());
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

mod ask_consent {
    use super::*;

    const CONSENT: &str = "https://consent.example.com";

    fn refusal(url: &str) -> ZitadelAuthError {
        ZitadelAuthError::ServerRefused {
            server_error: Some("consent_required".into()),
            server_description: None,
            consent: Some(Box::new((url.into(), Some("scope".into())))),
        }
    }

    fn listed(clock: &ZitadelFixedClock) -> ZitadelMcpEndpoint {
        built(clock, vec![url::Url::parse(CONSENT).unwrap()]).unwrap()
    }

    fn plain() -> http::request::Parts {
        let mut parts = call("{}");
        parts.extensions.get_mut::<CalledTool>().unwrap().url_mode = false;
        parts
    }

    fn link_of(prompt: ZitadelConsentPrompt) -> String {
        let ZitadelConsentPrompt::Link(result) = prompt else {
            panic!("a link was expected")
        };
        let value = serde_json::to_value(result).unwrap();
        value["inputRequests"]["url"]["params"]["url"]
            .as_str()
            .unwrap()
            .to_owned()
    }

    #[tokio::test]
    async fn offers_the_consent_page_of_the_login_server_as_a_link() {
        let clock = ZitadelFixedClock::at(1000);
        let page = format!("{}/consent?r=1", ZitadelFakeIssuer::ISSUER);
        let prompt = endpoint(&clock)
            .ask_consent(&call("{}"), &refusal(&page))
            .unwrap();
        assert_eq!(link_of(prompt), page);
    }

    #[tokio::test]
    async fn offers_a_link_on_a_listed_consent_origin() {
        let clock = ZitadelFixedClock::at(1000);
        let page = "https://consent.example.com/page";
        let prompt = listed(&clock)
            .ask_consent(&call("{}"), &refusal(page))
            .unwrap();
        assert_eq!(link_of(prompt), page);
    }

    #[tokio::test]
    async fn refuses_the_link() {
        let clock = ZitadelFixedClock::at(1000);
        let endpoint = listed(&clock);
        for page in [
            "https://other.example.com/consent",
            "http://consent.example.com/page",
            "https://user:pass@consent.example.com/page",
        ] {
            let asked = endpoint.ask_consent(&call("{}"), &refusal(page));
            assert_eq!(
                asked.unwrap_err().code().as_str(),
                "server_refused",
                "{page}"
            );
        }
    }

    #[tokio::test]
    async fn gives_the_text_without_a_link_to_a_client_that_cannot_open_one() {
        let clock = ZitadelFixedClock::at(1000);
        let prompt = listed(&clock)
            .ask_consent(&plain(), &refusal("https://consent.example.com/page"))
            .unwrap();
        let ZitadelConsentPrompt::Text(result) = prompt else {
            panic!("a text was expected")
        };
        let value = serde_json::to_value(&result).unwrap();
        assert_eq!(value["isError"], true);
        assert!(!value.to_string().contains("https://"));
    }

    #[tokio::test]
    async fn an_error_without_a_link_is_returned_unchanged() {
        let clock = ZitadelFixedClock::at(1000);
        let error = ZitadelAuthError::login_refused("no");
        let got = endpoint(&clock)
            .ask_consent(&call("{}"), &error)
            .unwrap_err();
        assert_eq!(got.code().as_str(), "login_refused");
    }

    #[tokio::test]
    async fn without_a_caller_the_user_must_log_in() {
        let clock = ZitadelFixedClock::at(1000);
        let parts = http::Request::new(()).into_parts().0;
        let got = listed(&clock)
            .ask_consent(&parts, &refusal("https://consent.example.com/page"))
            .unwrap_err();
        assert_eq!(got.code().as_str(), "login_required");
    }

    #[test]
    fn refuses_a_consent_origin_that_is_not_an_https_origin() {
        let clock = ZitadelFixedClock::at(1000);
        for origin in [
            "http://consent.example.com",
            "https://consent.example.com/page",
            "https://user@consent.example.com",
        ] {
            let built = built(&clock, vec![url::Url::parse(origin).unwrap()]);
            assert_eq!(
                built.err().unwrap().code().as_str(),
                "config_invalid",
                "{origin}"
            );
        }
    }
}
