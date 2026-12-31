use crate::credential::ZitadelAccessToken;
use crate::dialect::{
    ZitadelExpectation, ZitadelPrincipal, ZitadelPrincipalKind, ZitadelTokenVerifier,
};
use crate::failure::Invalid as _;
use crate::failure::{Result, ZitadelAuthError, ZitadelChallenge};
use crate::guard::{
    ZitadelGuard, ZitadelGuardRequest, ZitadelGuardResult, ZitadelProceed, ZitadelRefuse,
};
use crate::identifier::{
    ZitadelAudience, ZitadelIssuer, ZitadelResourceUrl, ZitadelRole, ZitadelScope,
};
use crate::permission::{Deciders, ZitadelQuestion, ZitadelSubject};
use crate::port::ZitadelBody;
use crate::proof::dpop::{self, Scheme, Unreadable};
use crate::proof::{ZitadelDPoPChecker, ZitadelProofChecker};
use async_trait::async_trait;
use bytes::Bytes;
use http::{HeaderMap, HeaderValue, Method, StatusCode, header};
use std::collections::BTreeSet;
use std::convert::Infallible;
use std::sync::Arc;
use std::task::{Context, Poll};
use url::Url;

/// The document that names the login server of an API (RFC 9728).
#[derive(Debug, Clone, serde::Serialize)]
#[non_exhaustive]
pub struct ZitadelResourceDocument {
    /// The address of the API.
    pub resource: ZitadelResourceUrl,
    /// The login servers.
    pub authorization_servers: Vec<ZitadelIssuer>,
    /// The scopes.
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub scopes_supported: Vec<ZitadelScope>,
    /// How a token is sent.
    pub bearer_methods_supported: Vec<&'static str>,
    /// The algorithms of DPoP proofs, when the API accepts them (RFC 9449).
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub dpop_signing_alg_values_supported: Vec<&'static str>,
    /// True when a token must come with a DPoP proof.
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub dpop_bound_access_tokens_required: bool,
}

/// Serves the document, for example at [`ZitadelResourceDocument::address`].
impl<B> tower_service::Service<http::Request<B>> for ZitadelResourceDocument {
    type Response = http::Response<ZitadelBody>;
    type Error = Infallible;
    type Future = std::future::Ready<std::result::Result<Self::Response, Infallible>>;

    fn poll_ready(&mut self, _: &mut Context<'_>) -> Poll<std::result::Result<(), Infallible>> {
        Poll::Ready(Ok(()))
    }

    fn call(&mut self, request: http::Request<B>) -> Self::Future {
        let mut response = http::Response::new(ZitadelBody::empty());
        if matches!(*request.method(), Method::GET | Method::HEAD) {
            *response.body_mut() =
                ZitadelBody::from(Bytes::from(serde_json::to_vec(self).unwrap_or_default()));
            let headers = response.headers_mut();
            headers.insert(
                header::CONTENT_TYPE,
                HeaderValue::from_static("application/json"),
            );
            headers.insert(
                header::ACCESS_CONTROL_ALLOW_ORIGIN,
                HeaderValue::from_static("*"),
            );
        } else {
            *response.status_mut() = StatusCode::METHOD_NOT_ALLOWED;
            response
                .headers_mut()
                .insert(header::ALLOW, HeaderValue::from_static("GET, HEAD"));
        }
        std::future::ready(Ok(response))
    }
}

impl ZitadelResourceDocument {
    /// The address at which the document of a resource is served (RFC 9728 section 3.1).
    pub fn address(resource: &ZitadelResourceUrl) -> Result<Url> {
        let mut url = Url::parse(resource.as_str()).invalid("url")?;
        let path = url.path().trim_end_matches('/').to_owned();
        url.set_path(&format!("/.well-known/oauth-protected-resource{path}"));
        Ok(url)
    }
}

/// An API that accepts access tokens. It is a guard.
#[derive(Clone)]
pub struct ZitadelProtectedResource {
    address: ZitadelResourceUrl,
    issuer: ZitadelIssuer,
    audiences: Vec<ZitadelAudience>,
    token_type: Option<String>,
    scopes: Vec<ZitadelScope>,
    roles: Vec<ZitadelRole>,
    callers: Vec<ZitadelPrincipalKind>,
    verifier: Arc<dyn ZitadelTokenVerifier>,
    pub(crate) proofs: Vec<Arc<dyn ZitadelProofChecker>>,
    problem_details: bool,
    owner: usize,
    deciders: Deciders,
}

impl ZitadelProtectedResource {
    pub(crate) fn new(
        address: ZitadelResourceUrl,
        issuer: ZitadelIssuer,
        verifier: Arc<dyn ZitadelTokenVerifier>,
        owner: usize,
    ) -> Self {
        Self {
            audiences: vec![ZitadelAudience::new(address.as_str())],
            address,
            issuer,
            token_type: None,
            scopes: Vec::new(),
            roles: Vec::new(),
            callers: vec![ZitadelPrincipalKind::User],
            verifier,
            proofs: Vec::new(),
            problem_details: false,
            owner,
            deciders: Deciders::default(),
        }
    }

    /// The deciders of the application, which answer the roles and scopes that they name.
    #[must_use]
    pub(crate) fn deciders(mut self, deciders: Deciders) -> Self {
        self.deciders = deciders;
        self
    }

    /// Accepted values of `aud`, instead of the address. An empty list changes nothing.
    #[must_use]
    pub fn audiences(mut self, audiences: impl IntoIterator<Item = ZitadelAudience>) -> Self {
        let given: Vec<ZitadelAudience> = audiences.into_iter().collect();
        if !given.is_empty() {
            self.audiences = given;
        }
        self
    }

    /// Another issuer.
    #[must_use]
    pub fn issuer(mut self, issuer: ZitadelIssuer) -> Self {
        self.issuer = issuer;
        self
    }

    /// The expected `typ`.
    #[must_use]
    pub fn token_type(mut self, token_type: impl Into<String>) -> Self {
        self.token_type = Some(token_type.into());
        self
    }

    /// Every scope must be in the token.
    #[must_use]
    pub fn scopes(mut self, scopes: impl IntoIterator<Item = ZitadelScope>) -> Self {
        self.scopes = scopes.into_iter().collect();
        self
    }

    /// The caller needs every one of these roles in its team.
    #[must_use]
    pub fn roles(mut self, roles: impl IntoIterator<Item = ZitadelRole>) -> Self {
        self.roles = roles.into_iter().collect();
        self
    }

    /// The accepted kinds of caller. Default: users.
    #[must_use]
    pub fn callers(mut self, callers: impl IntoIterator<Item = ZitadelPrincipalKind>) -> Self {
        self.callers = callers.into_iter().collect();
        self
    }

    /// Another verifier.
    #[must_use]
    pub fn verifier(mut self, verifier: impl ZitadelTokenVerifier + 'static) -> Self {
        self.verifier = Arc::new(verifier);
        self
    }

    /// Adds a proof check. Every check must pass.
    #[must_use]
    pub fn proof(mut self, checker: impl ZitadelProofChecker + 'static) -> Self {
        self.proofs.push(Arc::new(checker));
        self
    }

    /// Writes error bodies in the form of RFC 9457.
    #[must_use]
    pub fn problem_details(mut self) -> Self {
        self.problem_details = true;
        self
    }

    /// The guard of this API, for routes.
    #[must_use]
    pub fn guard(&self) -> Self {
        self.clone()
    }

    /// The document of RFC 9728.
    pub fn document(&self) -> ZitadelResourceDocument {
        ZitadelResourceDocument {
            resource: self.address.clone(),
            authorization_servers: vec![self.issuer.clone()],
            scopes_supported: self.scopes.clone(),
            bearer_methods_supported: vec!["header"],
            dpop_signing_alg_values_supported: dpop::dpop(&self.proofs)
                .map_or_else(Vec::new, ZitadelDPoPChecker::accepted_algorithms),
            dpop_bound_access_tokens_required: !dpop::allows_bearer(&self.proofs),
        }
    }

    /// Checks only the token: signature or introspection, issuer, audience and time. The
    /// rules of callers, scopes and roles belong to [`check`](Self::check) and the guard.
    ///
    /// # Errors
    /// `token_invalid` or `token_expired` for a token that does not pass.
    pub async fn verify(&self, token: &ZitadelAccessToken) -> Result<ZitadelPrincipal> {
        // The address of a resource has no query (RFC 9728 section 1.2).
        if self.address.as_str().contains('?') {
            return Err(ZitadelAuthError::config_invalid("address"));
        }
        let mut want = ZitadelExpectation::new(self.issuer.clone(), self.audiences.clone())?;
        want.token_type.clone_from(&self.token_type);
        self.verifier.verify(token, &want).await
    }

    /// Checks a token and the rules of this resource. A token that is bound to a key (`cnf`)
    /// is refused, because only a check of a whole request can prove the key. An API that
    /// needs DPoP refuses every token here.
    pub async fn check(&self, token: &ZitadelAccessToken) -> Result<ZitadelPrincipal> {
        let principal = self.verify(token).await?;
        if principal.claims.get("cnf").is_some() || !dpop::allows_bearer(&self.proofs) {
            return Err(ZitadelAuthError::ProofInvalid);
        }
        self.permitted(&principal)
            .await
            .map_err(|(_, error)| error)?;
        Ok(principal)
    }

    /// The rules of callers, scopes and roles. The text is the `error` of the challenge. The
    /// decider of the application answers a role or a scope when it names that kind, and the
    /// token answers the rest. A role needs an active team, which the decider cannot give.
    async fn permitted(
        &self,
        principal: &ZitadelPrincipal,
    ) -> std::result::Result<(), (&'static str, ZitadelAuthError)> {
        let denied = || ZitadelAuthError::permission_missing(Vec::new());
        if !self.callers.contains(&principal.kind) {
            return Err(("", denied()));
        }
        for scope in &self.scopes {
            let question =
                ZitadelQuestion::new(principal.clone(), ZitadelSubject::Scope(scope.clone()));
            match self.deciders.ask(question).await {
                Ok(answer) if answer.allowed => {}
                Err(error) if error.status() == StatusCode::SERVICE_UNAVAILABLE => {
                    return Err(("", error));
                }
                _ => {
                    let all: BTreeSet<_> = self.scopes.iter().map(ToString::to_string).collect();
                    let error = ZitadelAuthError::permission_missing(all.into_iter().collect());
                    return Err(("insufficient_scope", error));
                }
            }
        }
        for role in &self.roles {
            if principal.team.is_none() {
                return Err(("", denied()));
            }
            let question =
                ZitadelQuestion::new(principal.clone(), ZitadelSubject::Role(role.clone()));
            match self.deciders.ask(question).await {
                Ok(answer) if answer.allowed => {}
                Err(error) if error.status() == StatusCode::SERVICE_UNAVAILABLE => {
                    return Err(("", error));
                }
                _ => return Err(("", denied())),
            }
        }
        Ok(())
    }

    /// A refusal with the challenges of RFC 6750 and RFC 9449.
    fn refuse(
        &self,
        status: StatusCode,
        scheme: Option<Scheme>,
        name: &str,
        error: ZitadelAuthError,
    ) -> ZitadelRefuse {
        let insufficient = name == "insufficient_scope";
        let mut challenge = ZitadelChallenge::bearer();
        if !name.is_empty() {
            challenge = challenge.with("error", name);
        }
        // A client asks for these scopes when it logs in.
        if (status == StatusCode::UNAUTHORIZED || insufficient) && !self.scopes.is_empty() {
            let scopes: Vec<_> = self.scopes.iter().map(ToString::to_string).collect();
            challenge = challenge.with("scope", scopes.join(" "));
        }
        // Clients find the login server through the challenge (RFC 9728 section 5.1).
        if let Ok(document) = ZitadelResourceDocument::address(&self.address) {
            challenge = challenge.with("resource_metadata", document.as_str());
        }
        let mut refuse = ZitadelRefuse::from(error);
        refuse.status = status;
        dpop::write(
            &mut refuse.headers,
            &dpop::challenges(challenge, scheme, &self.proofs),
        );
        if self.problem_details {
            refuse = refuse.with_problem();
        }
        refuse
    }

    async fn authorize(
        &self,
        request: &ZitadelGuardRequest,
    ) -> std::result::Result<(ZitadelPrincipal, HeaderMap), Box<ZitadelRefuse>> {
        let (scheme, token) = match dpop::token(&request.parts) {
            Ok(Some(found)) => found,
            Ok(None) => {
                let error = ZitadelAuthError::login_required(None);
                return Err(Box::new(self.refuse(
                    StatusCode::UNAUTHORIZED,
                    None,
                    "",
                    error,
                )));
            }
            // Two headers, a token in the address or a malformed header (RFC 6750 section 3.1).
            Err(Unreadable { scheme, error }) => {
                let status = StatusCode::BAD_REQUEST;
                return Err(Box::new(self.refuse(
                    status,
                    Some(scheme),
                    "invalid_request",
                    error,
                )));
            }
        };
        let used = Some(scheme);
        let principal = match self.verify(&token).await {
            Ok(principal) => principal,
            // The token may be good: the server did not say so. No challenge.
            Err(
                error @ (ZitadelAuthError::ServerUnavailable { .. }
                | ZitadelAuthError::StoreUnavailable { .. }
                | ZitadelAuthError::ServerRefused { .. }),
            ) => return Err(Box::new(unanswered(error))),
            Err(error) if error.status() == StatusCode::UNAUTHORIZED => {
                return Err(Box::new(self.refuse(
                    error.status(),
                    used,
                    "invalid_token",
                    error,
                )));
            }
            Err(error) => return Err(Box::new(ZitadelRefuse::from(error))),
        };
        let body = request.body.clone().unwrap_or_default();
        let (headers, refusal) = dpop::check(
            &request.parts,
            &body,
            Some(self.address.as_str()),
            scheme,
            &principal.claims,
            &self.proofs,
        )
        .await;
        let (mut refuse, headers) = if let Some(refusal) = refusal {
            if refusal.status == StatusCode::SERVICE_UNAVAILABLE {
                return Err(Box::new(unanswered(refusal.error)));
            }
            if refusal.status == StatusCode::TOO_MANY_REQUESTS {
                return Err(Box::new(ZitadelRefuse::from(refusal.error)));
            }
            let refuse = self.refuse(refusal.status, used, &refusal.name, refusal.error);
            (refuse, headers)
        } else {
            match self.permitted(&principal).await {
                Ok(()) => return Ok((principal, headers)),
                Err((_, error)) if error.status() == StatusCode::SERVICE_UNAVAILABLE => {
                    return Err(Box::new(unanswered(error)));
                }
                Err((name, error)) => {
                    let refuse = self.refuse(StatusCode::FORBIDDEN, used, name, error);
                    (refuse, headers)
                }
            }
        };
        dpop::append(&mut refuse.headers, headers);
        Err(Box::new(refuse))
    }
}

/// 503 without a challenge.
fn unanswered(error: ZitadelAuthError) -> ZitadelRefuse {
    let mut refuse = ZitadelRefuse::from(error);
    refuse.status = StatusCode::SERVICE_UNAVAILABLE;
    refuse.headers.clear();
    refuse
}

#[async_trait]
impl ZitadelGuard for ZitadelProtectedResource {
    fn owner(&self) -> Option<usize> {
        Some(self.owner)
    }

    fn telemetry_name(&self) -> Option<&'static str> {
        Some("resource")
    }

    async fn decide(&self, request: ZitadelGuardRequest) -> ZitadelGuardResult {
        match self.authorize(&request).await {
            Ok((principal, headers)) => ZitadelGuardResult::Proceed(ZitadelProceed {
                principal: Some(principal),
                headers,
                ..ZitadelProceed::default()
            }),
            Err(refuse) => ZitadelGuardResult::Refuse(*refuse),
        }
    }

    fn body_limit(&self) -> usize {
        if self.proofs.iter().all(|p| p.dpop().is_some()) {
            0
        } else {
            1024 * 1024
        }
    }
}

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "resource_test.rs"]
mod tests;
