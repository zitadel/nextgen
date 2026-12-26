//! The login request and the check of its answer, built from steps.

use std::collections::HashMap;
use std::sync::Arc;

use async_trait::async_trait;
use url::Url;

use crate::failure::{Result, ZitadelAuthError};
use crate::identifier::{ZitadelIssuer, ZitadelResourceUrl};
use crate::jose::ZitadelClaims;

/// How strong and how new a login must be (RFC 9470).
#[derive(Debug, Clone, Default, PartialEq, Eq, serde::Serialize, serde::Deserialize)]
#[non_exhaustive]
pub struct ZitadelAssurance {
    /// A login with a second factor.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub mfa: bool,
    /// The oldest accepted login.
    #[serde(
        default,
        rename = "maxAgeSeconds",
        skip_serializing_if = "Option::is_none"
    )]
    pub max_age_seconds: Option<u64>,
    /// The accepted `acr` values.
    #[serde(default, rename = "acrValues", skip_serializing_if = "Vec::is_empty")]
    pub acr: Vec<String>,
}

impl ZitadelAssurance {
    /// Nothing is required.
    pub fn new() -> Self {
        Self::default()
    }

    /// Requires a second factor.
    #[must_use]
    pub fn mfa(mut self) -> Self {
        self.mfa = true;
        self
    }

    /// Requires a login that is at most this old.
    #[must_use]
    pub fn max_age(mut self, age: std::time::Duration) -> Self {
        self.max_age_seconds = Some(age.as_secs());
        self
    }

    /// Accepts these `acr` values.
    #[must_use]
    pub fn acr(mut self, values: impl IntoIterator<Item = impl Into<String>>) -> Self {
        self.acr = values.into_iter().map(Into::into).collect();
        self
    }

    fn acr_values<'a>(&'a self, mfa_values: &'a [String]) -> Vec<String> {
        if self.acr.is_empty() && self.mfa {
            mfa_values.to_vec()
        } else {
            self.acr.clone()
        }
    }

    /// Checks the login that the claims describe. `mfa_values` count as MFA.
    pub fn check(&self, claims: &ZitadelClaims, mfa_values: &[String], now: u64) -> Result<()> {
        let acr = claims.string("acr");
        let by_acr = |values: &[String]| acr.is_some_and(|a| values.iter().any(|v| v == a));
        let mfa_ok = !self.mfa || by_acr(mfa_values) || claims.strings("amr").contains(&"mfa");
        let acr_ok = self.acr.is_empty() || by_acr(&self.acr);
        let age_ok = self.max_age_seconds.is_none_or(|max| {
            claims
                .number("auth_time")
                .is_some_and(|at| now.saturating_sub(at) <= max)
        });
        if mfa_ok && acr_ok && age_ok {
            Ok(())
        } else {
            Err(ZitadelAuthError::AssuranceRequired {
                acr_values: self.acr_values(mfa_values),
                max_age_seconds: self.max_age_seconds,
            })
        }
    }
}

/// Parameters that own steps cannot replace once they are set.
const PROTECTED: [&str; 8] = [
    "client_id",
    "redirect_uri",
    "response_type",
    "state",
    "nonce",
    "code_challenge",
    "code_challenge_method",
    "request",
];

/// The login request before it is sent.
#[derive(Debug, Clone)]
pub struct ZitadelAuthorizeRequest {
    endpoint: Url,
    parameters: Vec<(String, String)>,
}

impl ZitadelAuthorizeRequest {
    /// A request to the login page.
    pub fn new(endpoint: Url) -> Self {
        Self {
            endpoint,
            parameters: Vec::new(),
        }
    }

    /// Adds a parameter. A security value cannot be set a second time.
    pub fn parameter(mut self, name: &str, value: impl Into<String>) -> Result<Self> {
        if PROTECTED.contains(&name) && self.get(name).is_some() {
            return Err(ZitadelAuthError::config_invalid("authorize_steps"));
        }
        self.parameters.push((name.to_owned(), value.into()));
        Ok(self)
    }

    /// The first value of a parameter.
    pub fn get(&self, name: &str) -> Option<&str> {
        self.parameters
            .iter()
            .find(|(n, _)| n == name)
            .map(|(_, v)| v.as_str())
    }

    /// The address of the login page with all parameters.
    pub fn url(&self) -> Url {
        let mut url = self.endpoint.clone();
        url.query_pairs_mut().extend_pairs(&self.parameters);
        url
    }
}

/// The answer of the login server.
#[derive(Debug, Clone)]
pub struct ZitadelAuthorizeAnswer {
    parameters: HashMap<String, String>,
}

impl ZitadelAuthorizeAnswer {
    /// The parameters of the answer.
    pub fn new(parameters: HashMap<String, String>) -> Self {
        Self { parameters }
    }

    /// One parameter.
    pub fn get(&self, name: &str) -> Option<&str> {
        self.parameters.get(name).map(String::as_str)
    }
}

/// Changes the login request or checks the answer.
#[async_trait]
pub trait ZitadelAuthorizeStep: Send + Sync {
    /// Runs before the redirect.
    async fn prepare(&self, request: ZitadelAuthorizeRequest) -> Result<ZitadelAuthorizeRequest>;
    /// Runs on the answer.
    async fn accept(&self, answer: ZitadelAuthorizeAnswer) -> Result<ZitadelAuthorizeAnswer>;
}

#[async_trait]
impl<T: ZitadelAuthorizeStep + ?Sized> ZitadelAuthorizeStep for Arc<T> {
    async fn prepare(&self, request: ZitadelAuthorizeRequest) -> Result<ZitadelAuthorizeRequest> {
        (**self).prepare(request).await
    }
    async fn accept(&self, answer: ZitadelAuthorizeAnswer) -> Result<ZitadelAuthorizeAnswer> {
        (**self).accept(answer).await
    }
}

/// `state` and `nonce`, which tie the answer to the attempt.
pub struct ZitadelStateStep {
    state: String,
    nonce: String,
}

impl ZitadelStateStep {
    /// The values of one attempt.
    pub fn new(state: impl Into<String>, nonce: impl Into<String>) -> Self {
        Self {
            state: state.into(),
            nonce: nonce.into(),
        }
    }
}

#[async_trait]
impl ZitadelAuthorizeStep for ZitadelStateStep {
    async fn prepare(&self, request: ZitadelAuthorizeRequest) -> Result<ZitadelAuthorizeRequest> {
        request
            .parameter("state", &self.state)?
            .parameter("nonce", &self.nonce)
    }

    async fn accept(&self, answer: ZitadelAuthorizeAnswer) -> Result<ZitadelAuthorizeAnswer> {
        use subtle::ConstantTimeEq;
        let given = answer.get("state").unwrap_or_default();
        if bool::from(given.as_bytes().ct_eq(self.state.as_bytes())) {
            Ok(answer)
        } else {
            Err(ZitadelAuthError::CallbackInvalid)
        }
    }
}

/// PKCE with `S256` (RFC 7636).
pub struct ZitadelPkceStep {
    verifier: String,
}

impl ZitadelPkceStep {
    /// The verifier of one attempt.
    pub fn new(verifier: impl Into<String>) -> Self {
        Self {
            verifier: verifier.into(),
        }
    }

    /// The `code_challenge` of the verifier.
    pub fn challenge(&self) -> String {
        crate::jose::encode(&crate::jose::sha256(self.verifier.as_bytes()))
    }
}

#[async_trait]
impl ZitadelAuthorizeStep for ZitadelPkceStep {
    async fn prepare(&self, request: ZitadelAuthorizeRequest) -> Result<ZitadelAuthorizeRequest> {
        request
            .parameter("code_challenge", self.challenge())?
            .parameter("code_challenge_method", "S256")
    }

    async fn accept(&self, answer: ZitadelAuthorizeAnswer) -> Result<ZitadelAuthorizeAnswer> {
        Ok(answer)
    }
}

/// The APIs that the tokens are for (RFC 8707).
pub struct ZitadelResourceStep {
    resources: Vec<ZitadelResourceUrl>,
}

impl ZitadelResourceStep {
    /// The APIs.
    pub fn new(resources: Vec<ZitadelResourceUrl>) -> Self {
        Self { resources }
    }
}

#[async_trait]
impl ZitadelAuthorizeStep for ZitadelResourceStep {
    async fn prepare(
        &self,
        mut request: ZitadelAuthorizeRequest,
    ) -> Result<ZitadelAuthorizeRequest> {
        for resource in &self.resources {
            request = request.parameter("resource", resource.as_str())?;
        }
        Ok(request)
    }

    async fn accept(&self, answer: ZitadelAuthorizeAnswer) -> Result<ZitadelAuthorizeAnswer> {
        Ok(answer)
    }
}

/// Checks which server answered (RFC 9207).
pub struct ZitadelIssuerStep {
    issuer: ZitadelIssuer,
    required: bool,
}

impl ZitadelIssuerStep {
    /// `required` when the server announces that it always names itself.
    pub fn new(issuer: ZitadelIssuer, required: bool) -> Self {
        Self { issuer, required }
    }
}

#[async_trait]
impl ZitadelAuthorizeStep for ZitadelIssuerStep {
    async fn prepare(&self, request: ZitadelAuthorizeRequest) -> Result<ZitadelAuthorizeRequest> {
        Ok(request)
    }

    async fn accept(&self, answer: ZitadelAuthorizeAnswer) -> Result<ZitadelAuthorizeAnswer> {
        match answer.get("iss") {
            Some(iss) if iss == self.issuer.as_str() => Ok(answer),
            None if !self.required => Ok(answer),
            _ => Err(ZitadelAuthError::IssuerMismatch),
        }
    }
}

/// Asks for a stronger or newer login.
pub struct ZitadelAssuranceStep {
    assurance: ZitadelAssurance,
    mfa_values: Vec<String>,
}

impl ZitadelAssuranceStep {
    /// What the login must be.
    pub fn new(assurance: ZitadelAssurance, mfa_values: Vec<String>) -> Self {
        Self {
            assurance,
            mfa_values,
        }
    }
}

#[async_trait]
impl ZitadelAuthorizeStep for ZitadelAssuranceStep {
    async fn prepare(
        &self,
        mut request: ZitadelAuthorizeRequest,
    ) -> Result<ZitadelAuthorizeRequest> {
        let values = self.assurance.acr_values(&self.mfa_values);
        if !values.is_empty() {
            request = request.parameter("acr_values", values.join(" "))?;
        }
        if let Some(age) = self.assurance.max_age_seconds {
            request = request.parameter("max_age", age.to_string())?;
        }
        Ok(request)
    }

    async fn accept(&self, answer: ZitadelAuthorizeAnswer) -> Result<ZitadelAuthorizeAnswer> {
        Ok(answer)
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    fn request() -> ZitadelAuthorizeRequest {
        ZitadelAuthorizeRequest::new(Url::parse("https://issuer.test/authorize").unwrap())
    }

    fn answer(pairs: &[(&str, &str)]) -> ZitadelAuthorizeAnswer {
        ZitadelAuthorizeAnswer::new(
            pairs
                .iter()
                .map(|(a, b)| ((*a).to_owned(), (*b).to_owned()))
                .collect(),
        )
    }

    #[tokio::test]
    async fn security_values_cannot_be_replaced() {
        let prepared = ZitadelStateStep::new("s", "n")
            .prepare(request())
            .await
            .unwrap();
        assert!(prepared.clone().parameter("state", "x").is_err());
        assert!(prepared.parameter("custom", "x").is_ok());
    }

    #[tokio::test]
    async fn pkce_matches_rfc_7636() {
        let step = ZitadelPkceStep::new("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk");
        assert_eq!(
            step.challenge(),
            "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
        );
    }

    #[tokio::test]
    async fn the_answer_must_match() {
        let state = ZitadelStateStep::new("s", "n");
        assert!(state.accept(answer(&[("state", "s")])).await.is_ok());
        assert!(state.accept(answer(&[("state", "t")])).await.is_err());
        let issuer = ZitadelIssuerStep::new("https://issuer.test".parse().unwrap(), true);
        assert!(issuer.accept(answer(&[])).await.is_err());
        assert!(
            issuer
                .accept(answer(&[("iss", "https://evil.test")]))
                .await
                .is_err()
        );
        assert!(
            issuer
                .accept(answer(&[("iss", "https://issuer.test")]))
                .await
                .is_ok()
        );
    }

    #[test]
    fn assurance_needs_mfa_and_a_new_login() {
        let claims: ZitadelClaims =
            serde_json::from_value(json!({"acr": "mfa", "auth_time": 100})).unwrap();
        let values = ["mfa".to_owned()];
        let assurance = ZitadelAssurance::new()
            .mfa()
            .max_age(std::time::Duration::from_secs(60));
        assert!(assurance.check(&claims, &values, 160).is_ok());
        assert!(assurance.check(&claims, &values, 161).is_err());
        assert!(
            assurance
                .check(&ZitadelClaims::default(), &values, 0)
                .is_err()
        );
    }

    #[test]
    fn the_shared_pkce_pairs_hold() {
        for case in crate::vectors::load("pkce.json")["cases"]
            .as_array()
            .unwrap()
        {
            let step = ZitadelPkceStep::new(case["verifier"].as_str().unwrap());
            assert_eq!(step.challenge(), case["challenge"].as_str().unwrap());
        }
    }
}
