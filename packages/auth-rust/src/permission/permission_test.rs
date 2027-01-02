use super::*;
use crate::dialect::{ZitadelDialect, ZitadelV4Dialect, ZitadelV5Dialect};
use crate::failure::ZitadelErrorCode;
use serde_json::{Value, json};

fn principal(claims: Value) -> ZitadelPrincipal {
    let claims = serde_json::from_value(claims).unwrap();
    ZitadelV4Dialect.principal(&claims).unwrap()
}

/// A decider of the application that gives this many yes answers.
struct Allow(usize);

#[async_trait]
impl ZitadelDecider for Allow {
    async fn decide(&self, _: &[ZitadelQuestion]) -> Result<Vec<ZitadelAnswer>> {
        Ok(vec![ZitadelAnswer::new(true, "own"); self.0])
    }
}

fn deciders(own: Option<Allow>) -> Deciders {
    Deciders {
        actions: own.map(|own| Arc::new(own) as Arc<dyn ZitadelDecider>),
    }
}

fn ada() -> ZitadelPrincipal {
    principal(json!({
        "sub": "ada", "auth_time": 1, "scope": "orders:read",
        "urn:zitadel:iam:user:resourceowner:id": "acme",
        "urn:zitadel:iam:org:project:roles": {"admin": {"acme": "x"}},
    }))
}

fn admin() -> ZitadelQuestion {
    ZitadelQuestion::new(ada(), ZitadelRole::new("admin"))
}

fn object() -> ZitadelObjectRef {
    ZitadelObjectRef::new("document", "42")
}

fn edit() -> ZitadelQuestion {
    ZitadelQuestion::new(ada(), ZitadelAction::new("edit")).object(object())
}

mod decide {
    use super::*;

    async fn allowed(question: ZitadelQuestion) -> bool {
        deciders(Some(Allow(1)))
            .ask(question)
            .await
            .unwrap()
            .allowed
    }

    #[tokio::test]
    async fn a_role_of_the_token() {
        assert!(allowed(admin()).await);
    }

    #[tokio::test]
    async fn keeps_roles_and_scopes_apart() {
        let asks = |question: ZitadelQuestion| async move {
            deciders(None).ask(question).await.unwrap().allowed
        };
        assert!(asks(admin()).await);
        assert!(!asks(ZitadelQuestion::new(ada(), ZitadelScope::new("admin"))).await);
        assert!(!asks(ZitadelQuestion::new(ada(), ZitadelRole::new("orders:read"))).await);
    }

    #[tokio::test]
    async fn looks_at_the_named_team() {
        assert!(!allowed(admin().team(ZitadelTeamId::new("other"))).await);
    }

    #[tokio::test]
    async fn a_scope_of_the_token() {
        assert!(
            allowed(ZitadelQuestion::new(
                ada(),
                ZitadelScope::new("orders:read")
            ))
            .await
        );
    }

    #[tokio::test]
    async fn a_scope_not_in_the_token() {
        assert!(!allowed(ZitadelQuestion::new(ada(), ZitadelScope::new("owner"))).await);
    }

    #[tokio::test]
    async fn a_scope_never_passes_a_role_check() {
        assert!(!allowed(ZitadelQuestion::new(ada(), ZitadelRole::new("orders:read"))).await);
    }

    #[tokio::test]
    async fn gives_an_action_to_the_own_decider() {
        assert!(allowed(edit()).await);
    }

    #[tokio::test]
    async fn a_role_about_an_object_goes_to_the_application() {
        assert!(allowed(admin().object(object())).await);
    }

    #[tokio::test]
    async fn denies_when_a_decider_answers_nothing() {
        let error = deciders(Some(Allow(0))).ask(edit()).await.unwrap_err();
        assert_eq!(error.code(), ZitadelErrorCode::ServerRefused);
    }

    #[tokio::test]
    async fn ask_refuses_two_answers() {
        let error = deciders(Some(Allow(2))).ask(edit()).await.unwrap_err();
        assert_eq!(error.code(), ZitadelErrorCode::ServerRefused);
    }

    #[tokio::test]
    async fn ask_all_refuses_no_answer() {
        let result = deciders(Some(Allow(0))).ask_all(&[edit()]).await;
        assert_eq!(result.unwrap_err().code(), ZitadelErrorCode::ServerRefused);
    }

    #[tokio::test]
    async fn ask_all_refuses_two_answers() {
        let result = deciders(Some(Allow(2))).ask_all(&[edit()]).await;
        assert_eq!(result.unwrap_err().code(), ZitadelErrorCode::ServerRefused);
    }

    #[tokio::test]
    async fn gives_config_invalid_for_a_question_that_nothing_can_answer() {
        let error = deciders(None).ask(edit()).await.unwrap_err();
        assert_eq!(error.code(), ZitadelErrorCode::ConfigInvalid);
        let role = ZitadelQuestion::new(ada(), ZitadelRole::new("a")).object(object());
        let error = deciders(None).ask(role).await.unwrap_err();
        assert_eq!(error.code(), ZitadelErrorCode::ConfigInvalid);
    }

    #[tokio::test]
    async fn refuses_a_role_question_to_the_scope_decider() {
        assert!(ZitadelScopeDecider.decide(&[admin()]).await.is_err());
    }

    #[tokio::test]
    async fn a_decider_of_the_application_can_replace_the_one_for_roles() {
        let own = Deciders {
            actions: Some(Arc::new(OwnRoles)),
        };
        assert!(!own.ask(admin()).await.unwrap().allowed);
    }

    #[tokio::test]
    async fn refuses_empty_names() {
        let action = ZitadelQuestion::new(ada(), ZitadelAction::new(""));
        let named = ZitadelObjectRef::new("document", "");
        let object = ZitadelQuestion::new(ada(), ZitadelAction::new("edit")).object(named);
        let kind = ZitadelQuestion::new(ada(), ZitadelAction::new("edit"))
            .object(ZitadelObjectRef::new("", "1"));
        for question in [action, object, kind] {
            let got = deciders(Some(Allow(1))).ask(question).await;
            assert_eq!(got.unwrap_err().code(), ZitadelErrorCode::ConfigInvalid);
        }
    }
}

mod a_role_needs_a_team {
    use super::*;

    async fn allowed(p: ZitadelPrincipal) -> bool {
        assert!(p.team.is_none());
        let question = ZitadelQuestion::new(p, ZitadelRole::new("admin"));
        ZitadelRoleDecider.decide(&[question]).await.unwrap()[0].allowed
    }

    #[tokio::test]
    async fn v4() {
        let v4 = principal(json!({
            "sub": "ada", "auth_time": 1,
            "urn:zitadel:iam:org:project:roles": {"admin": {"acme": "x"}},
        }));
        assert!(!allowed(v4).await);
    }

    #[tokio::test]
    async fn v5() {
        let claims = serde_json::from_value(json!({"sub": "u", "roles": ["admin"]})).unwrap();
        assert!(!allowed(ZitadelV5Dialect.principal(&claims).unwrap()).await);
    }
}

/// A decider of the application that says no to every role.
struct OwnRoles;

#[async_trait]
impl ZitadelDecider for OwnRoles {
    async fn decide(&self, _: &[ZitadelQuestion]) -> Result<Vec<ZitadelAnswer>> {
        Ok(vec![ZitadelAnswer::new(false, "own")])
    }

    fn answers_roles(&self) -> bool {
        true
    }
}

mod role_needs_a_team {
    use super::*;

    #[tokio::test]
    async fn never_counts_a_role_of_some_team_when_the_caller_has_no_team() {
        let homeless = principal(json!({
            "sub": "u", "auth_time": 1,
            "urn:zitadel:iam:org:project:roles": {"admin": {"t": "x"}},
        }));
        let question = ZitadelQuestion::new(homeless, ZitadelRole::new("admin"));
        let answers = ZitadelRoleDecider.decide(&[question]).await.unwrap();
        assert!(!answers[0].allowed);
    }

    #[tokio::test]
    async fn refuses_a_role_that_belongs_to_no_team() {
        let nextgen = principal(json!({
            "sub": "u", "auth_time": 1,
            "urn:zitadel:iam:org:project:roles": {"admin": {}},
        }));
        let question = ZitadelQuestion::new(nextgen, ZitadelRole::new("admin"));
        let answers = ZitadelRoleDecider.decide(&[question]).await.unwrap();
        assert!(!answers[0].allowed);
    }
}

mod empty_names {
    use super::*;

    struct AllowClaims;

    #[async_trait]
    impl ZitadelDecider for AllowClaims {
        async fn decide(&self, questions: &[ZitadelQuestion]) -> Result<Vec<ZitadelAnswer>> {
            Ok(vec![ZitadelAnswer::new(true, "own"); questions.len()])
        }

        fn answers_roles(&self) -> bool {
            true
        }

        fn answers_scopes(&self) -> bool {
            true
        }
    }

    fn claiming() -> Deciders {
        Deciders {
            actions: Some(Arc::new(AllowClaims) as Arc<dyn ZitadelDecider>),
        }
    }

    #[tokio::test]
    async fn an_empty_role_is_refused_even_when_the_application_says_yes() {
        let question = ZitadelQuestion::new(ada(), ZitadelRole::new(""));
        assert!(claiming().ask(question).await.is_err());
    }

    #[tokio::test]
    async fn an_empty_scope_is_refused_even_when_the_application_says_yes() {
        let question = ZitadelQuestion::new(ada(), ZitadelScope::new(""));
        assert!(claiming().ask(question).await.is_err());
    }
}
