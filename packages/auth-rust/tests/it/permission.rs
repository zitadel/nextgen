use async_trait::async_trait;
use bytes::Bytes;
use zitadel_auth::authzen::ZitadelAuthZenDecider;
use zitadel_auth::credential::ZitadelAccessToken;
use zitadel_auth::failure::ZitadelAuthError;
use zitadel_auth::permission::{ZitadelAction, ZitadelDecider, ZitadelObjectRef, ZitadelQuestion};
use zitadel_auth::port::ZitadelHttpClient;

use crate::common::{API, server};

/// A policy engine that allows the object `1` only.
#[derive(Clone)]
struct PolicyEngine;

#[async_trait]
impl ZitadelHttpClient for PolicyEngine {
    async fn send(
        &self,
        request: http::Request<Bytes>,
    ) -> Result<http::Response<Bytes>, ZitadelAuthError> {
        let body: serde_json::Value = serde_json::from_slice(request.body()).unwrap();
        let decision =
            |e: &serde_json::Value| serde_json::json!({"decision": e["resource"]["id"] == "1"});
        let reply = body["evaluations"].as_array().map_or_else(
            || decision(&body),
            |all| serde_json::json!({"evaluations": all.iter().map(decision).collect::<Vec<_>>()}),
        );
        Ok(http::Response::new(Bytes::from(reply.to_string())))
    }
}

#[tokio::test]
async fn a_policy_engine_answers_each_object_in_order() {
    let server = server().await;
    let auth = server.auth();
    let token: ZitadelAccessToken = {
        use zitadel_auth::token::ZitadelTokenSource;
        auth.service_tokens(Vec::new(), Vec::new())
            .token()
            .await
            .unwrap()
    };
    let principal = auth
        .resource(API.parse().unwrap())
        .callers([
            zitadel_auth::dialect::ZitadelPrincipalKind::User,
            zitadel_auth::dialect::ZitadelPrincipalKind::Service,
        ])
        .check(&token)
        .await
        .unwrap();
    let decider = ZitadelAuthZenDecider::builder(&server.auth_with_transport(PolicyEngine))
        .endpoint("https://pdp.test")
        .token_source(Fixed(token))
        .max_evaluations(1)
        .build()
        .unwrap();
    let questions: Vec<_> = ["1", "2"]
        .map(|id| {
            ZitadelQuestion::new(principal.clone(), ZitadelAction::new("view"))
                .object(ZitadelObjectRef::new("document", id))
        })
        .into();

    let answers = decider.decide(&questions).await.unwrap();

    assert_eq!(
        answers.iter().map(|a| a.allowed).collect::<Vec<_>>(),
        [true, false]
    );
}

struct Fixed(ZitadelAccessToken);

#[async_trait]
impl zitadel_auth::token::ZitadelTokenSource for Fixed {
    async fn token(&self) -> Result<ZitadelAccessToken, ZitadelAuthError> {
        Ok(self.0.clone())
    }
}
