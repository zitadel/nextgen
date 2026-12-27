use crate::credential::ZitadelAccessToken;
use crate::dialect::{
    ZitadelExpectation, ZitadelPrincipal, ZitadelPrincipalKind, ZitadelTokenVerifier,
};
use crate::failure::{Result, ZitadelAuthError, ZitadelChallenge};
use crate::guard::{
    ZitadelGuard, ZitadelGuardRequest, ZitadelGuardResult, ZitadelProceed, ZitadelRefuse,
};
use crate::identifier::{
    ZitadelAudience, ZitadelIssuer, ZitadelResourceUrl, ZitadelRole, ZitadelScope,
};
use crate::port::ZitadelBody;
use crate::proof::ZitadelProofChecker;
use async_trait::async_trait;
use bytes::Bytes;
use http::{HeaderValue, Method, StatusCode, header};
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
        let mut url = Url::parse(resource.as_str())?;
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
}

/// The one token of the request. Another scheme than `Bearer` is no token.
pub(crate) fn bearer_token(parts: &http::request::Parts) -> Result<Option<ZitadelAccessToken>> {
    // A token in the address is refused (FR-065).
    let in_query = parts.uri.query().is_some_and(|q| {
        url::form_urlencoded::parse(q.as_bytes()).any(|(k, _)| k == "access_token")
    });
    if in_query {
        return Err(ZitadelAuthError::token_invalid("token in the address"));
    }
    let mut values = parts.headers.get_all(http::header::AUTHORIZATION).iter();
    let Some(value) = values.next() else {
        return Ok(None);
    };
    if values.next().is_some() {
        return Err(ZitadelAuthError::token_invalid("two tokens"));
    }
    let value = value
        .to_str()
        .map_err(|_| ZitadelAuthError::token_invalid("scheme"))?;
    let (scheme, token) = value.split_once(' ').unwrap_or((value, ""));
    if !scheme.eq_ignore_ascii_case("bearer") {
        return Ok(None);
    }
    let token = token.trim();
    if token.is_empty() || token.contains([' ', ',']) {
        return Err(ZitadelAuthError::token_invalid("scheme"));
    }
    Ok(Some(ZitadelAccessToken::new(token)))
}

impl ZitadelProtectedResource {
    pub(crate) fn new(
        address: ZitadelResourceUrl,
        issuer: ZitadelIssuer,
        verifier: Arc<dyn ZitadelTokenVerifier>,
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
        }
    }

    /// Accepted values of `aud`, instead of the address.
    #[must_use]
    pub fn audiences(mut self, audiences: impl IntoIterator<Item = ZitadelAudience>) -> Self {
        self.audiences = audiences.into_iter().collect();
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
    /// is refused, because only a check of a whole request can prove the key.
    pub async fn check(&self, token: &ZitadelAccessToken) -> Result<ZitadelPrincipal> {
        let principal = self.permitted(token).await?;
        if principal.claims.get("cnf").is_some() {
            return Err(ZitadelAuthError::ProofInvalid);
        }
        Ok(principal)
    }

    async fn permitted(&self, token: &ZitadelAccessToken) -> Result<ZitadelPrincipal> {
        let principal = self.verify(token).await?;
        if !self.callers.contains(&principal.kind) {
            return Err(ZitadelAuthError::permission_missing(Vec::new()));
        }
        if !self.scopes.iter().all(|s| principal.has_scope(s)) {
            let all: BTreeSet<_> = self.scopes.iter().map(ToString::to_string).collect();
            return Err(ZitadelAuthError::permission_missing(
                all.into_iter().collect(),
            ));
        }
        let team = principal.team.as_ref();
        let has_roles = self
            .roles
            .iter()
            .all(|r| team.is_some() && principal.has_role(r, team));
        if !has_roles {
            return Err(ZitadelAuthError::permission_missing(Vec::new()));
        }
        Ok(principal)
    }

    async fn authorize(
        &self,
        request: &ZitadelGuardRequest,
    ) -> std::result::Result<(ZitadelPrincipal, http::HeaderMap), (Source, ZitadelAuthError)> {
        let principal = self
            .proven(request)
            .await
            .map_err(|error| (Source::Token, error))?;
        let body = request.body.clone().unwrap_or_default();
        let mut headers = http::HeaderMap::new();
        for proof in &self.proofs {
            headers.extend(
                proof
                    .check(&request.parts, &body, &principal.claims)
                    .await
                    .map_err(|error| (Source::Proof, error))?,
            );
        }
        Ok((principal, headers))
    }

    /// The caller of the token of a request, before the checkers see the request.
    async fn proven(&self, request: &ZitadelGuardRequest) -> Result<ZitadelPrincipal> {
        let token =
            bearer_token(&request.parts)?.ok_or_else(|| ZitadelAuthError::login_required(None))?;
        let principal = self.permitted(&token).await?;
        // A token that is bound to a key is good only with the check of that binding.
        if principal.claims.get("cnf").is_some()
            && !self.proofs.iter().any(|p| p.binds_key(&principal.claims))
        {
            return Err(ZitadelAuthError::ProofInvalid);
        }
        Ok(principal)
    }

    fn invalid_request(&self, error: ZitadelAuthError) -> ZitadelRefuse {
        let mut refuse = self.refuse(error);
        refuse.status = StatusCode::BAD_REQUEST;
        let mut challenge = ZitadelChallenge::bearer().with("error", "invalid_request");
        if let Ok(document) = ZitadelResourceDocument::address(&self.address) {
            challenge = challenge.with("resource_metadata", document.as_str());
        }
        refuse
            .headers
            .insert(header::WWW_AUTHENTICATE, challenge.header_value());
        refuse
    }

    fn refuse(&self, error: ZitadelAuthError) -> ZitadelRefuse {
        let mut refuse = ZitadelRefuse::from(error);
        // Clients find the login server through the challenge (RFC 9728 section 5.1).
        let challenge = refuse
            .headers
            .get(http::header::WWW_AUTHENTICATE)
            .and_then(|v| v.to_str().ok())
            .map(str::to_owned);
        // A client asks for these scopes when it logs in.
        let challenge = challenge.map(|challenge| {
            if refuse.status != StatusCode::UNAUTHORIZED
                || self.scopes.is_empty()
                || challenge.contains("scope=\"")
            {
                return challenge;
            }
            let scopes: Vec<_> = self.scopes.iter().map(ToString::to_string).collect();
            let separator = if challenge.contains('=') { "," } else { "" };
            let scope = ZitadelChallenge::bearer()
                .with("scope", scopes.join(" "))
                .to_string();
            let parameter = scope.trim_start_matches("Bearer ");
            let challenge = format!("{challenge}{separator} {parameter}");
            if let Ok(value) = http::HeaderValue::from_str(&challenge) {
                refuse.headers.insert(http::header::WWW_AUTHENTICATE, value);
            }
            challenge
        });
        if let (Some(challenge), Ok(document)) =
            (challenge, ZitadelResourceDocument::address(&self.address))
        {
            let separator = if challenge.contains('=') { "," } else { "" };
            let metadata = ZitadelChallenge::bearer()
                .with("resource_metadata", document.as_str())
                .to_string();
            let parameter = metadata.trim_start_matches("Bearer ");
            if let Ok(value) =
                http::HeaderValue::from_str(&format!("{challenge}{separator} {parameter}"))
            {
                refuse.headers.insert(http::header::WWW_AUTHENTICATE, value);
            }
        }
        if self.problem_details {
            refuse = refuse.with_problem();
        }
        refuse
    }
}

/// Which part of the check of a request failed.
enum Source {
    Token,
    Proof,
}

/// True when a server did not give an answer.
fn outage(error: &ZitadelAuthError) -> bool {
    matches!(
        error,
        ZitadelAuthError::ServerUnavailable { .. }
            | ZitadelAuthError::StoreUnavailable { .. }
            | ZitadelAuthError::ServerRefused { .. }
    )
}

#[async_trait]
impl ZitadelGuard for ZitadelProtectedResource {
    fn telemetry_name(&self) -> Option<&'static str> {
        Some("resource")
    }

    async fn decide(&self, request: ZitadelGuardRequest) -> ZitadelGuardResult {
        // Two headers, a token in the address or a malformed header (RFC 6750 section 3.1).
        if let Err(error) = bearer_token(&request.parts) {
            return ZitadelGuardResult::Refuse(self.invalid_request(error));
        }
        match self.authorize(&request).await {
            Ok((principal, headers)) => ZitadelGuardResult::Proceed(ZitadelProceed {
                principal: Some(principal),
                headers,
                ..ZitadelProceed::default()
            }),
            // A checker that cannot answer refuses the token, as in Go.
            Err((Source::Proof, error)) if outage(&error) => {
                let code = error.code();
                let mut refuse = self.refuse(ZitadelAuthError::token_invalid("proof"));
                refuse.code = code;
                ZitadelGuardResult::Refuse(refuse)
            }
            // The token may be good: the server did not say so. No challenge, as in Go.
            Err((
                _,
                error @ (ZitadelAuthError::ServerUnavailable { .. }
                | ZitadelAuthError::StoreUnavailable { .. }
                | ZitadelAuthError::ServerRefused { .. }),
            )) => {
                let mut refuse = ZitadelRefuse::from(error);
                refuse.status = StatusCode::SERVICE_UNAVAILABLE;
                refuse.headers.clear();
                ZitadelGuardResult::Refuse(refuse)
            }
            Err((_, error)) => ZitadelGuardResult::Refuse(self.refuse(error)),
        }
    }

    fn body_limit(&self) -> usize {
        if self.proofs.is_empty() {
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
