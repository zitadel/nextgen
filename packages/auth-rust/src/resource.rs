//! Protection of APIs: verifiers, the protected resource and its document (RFC 9728).

use std::collections::BTreeSet;
use std::convert::Infallible;
use std::sync::Arc;
use std::task::{Context, Poll};
use std::time::Duration;

use async_trait::async_trait;
use bytes::Bytes;
use http::{HeaderValue, Method, StatusCode, header};
use serde_json::{Value, json};
use url::Url;

use crate::credential::ZitadelAccessToken;
use crate::dialect::{
    ZitadelDialect, ZitadelExpectation, ZitadelPrincipal, ZitadelPrincipalKind,
    ZitadelTokenVerifier,
};
use crate::failure::{Result, ZitadelAuthError, ZitadelChallenge};
use crate::grant::ZitadelTokenClient;
use crate::guard::{
    ZitadelGuard, ZitadelGuardRequest, ZitadelGuardResult, ZitadelProceed, ZitadelRefuse,
};
use crate::identifier::{
    ZitadelAudience, ZitadelIssuer, ZitadelResourceUrl, ZitadelRole, ZitadelScope,
};
use crate::jose::{ZitadelAlgorithm, ZitadelClaims, ZitadelJwt, ZitadelKeySet};
use crate::metadata::ZitadelDiscovery;
use crate::port::ZitadelBody;
use crate::port::ZitadelServices;
use crate::proof::ZitadelProofChecker;
use crate::telemetry::{self, Operation};

/// Checks signed access tokens without a call to the server.
#[derive(Clone)]
pub struct ZitadelLocalVerifier {
    keys: Arc<tokio::sync::OnceCell<ZitadelKeySet>>,
    discovery: ZitadelDiscovery,
    algorithms: Vec<Arc<dyn ZitadelAlgorithm>>,
    dialect: Arc<dyn ZitadelDialect>,
    services: ZitadelServices,
    leeway: u64,
}

impl ZitadelLocalVerifier {
    /// Reads the keys at `jwks_uri` when `keys` is empty.
    pub fn new(
        discovery: ZitadelDiscovery,
        keys: Arc<tokio::sync::OnceCell<ZitadelKeySet>>,
        algorithms: Vec<Arc<dyn ZitadelAlgorithm>>,
        dialect: Arc<dyn ZitadelDialect>,
        services: ZitadelServices,
        leeway: u64,
    ) -> Self {
        Self {
            keys,
            discovery,
            algorithms,
            dialect,
            services,
            leeway,
        }
    }
}

fn audiences(want: &ZitadelExpectation) -> Vec<&str> {
    want.audiences.iter().map(ZitadelAudience::as_str).collect()
}

/// `typ` is compared without case and without the `application/` prefix (RFC 7515).
fn same_type(a: &str, b: &str) -> bool {
    let bare = |t: &str| {
        let t = t.to_ascii_lowercase();
        t.strip_prefix("application/")
            .map(str::to_owned)
            .unwrap_or(t)
    };
    bare(a) == bare(b)
}

#[async_trait]
impl ZitadelTokenVerifier for ZitadelLocalVerifier {
    async fn verify(
        &self,
        token: &ZitadelAccessToken,
        want: &ZitadelExpectation,
    ) -> Result<ZitadelPrincipal> {
        let mut operation = Operation::new(
            telemetry::SPAN_TOKEN_VERIFY,
            telemetry::span!(telemetry::SPAN_TOKEN_VERIFY, zitadel.token.kind),
        );
        operation.server(want.issuer.as_str());
        let result = operation.run(self.checked(token, want)).await;
        if let Ok(principal) = &result {
            let kind = match principal.kind {
                ZitadelPrincipalKind::User => "user",
                ZitadelPrincipalKind::Service => "service",
            };
            operation.set(telemetry::ATTRIBUTE_TOKEN_KIND, kind);
        }
        operation.end(&result);
        result
    }
}

impl ZitadelLocalVerifier {
    async fn checked(
        &self,
        token: &ZitadelAccessToken,
        want: &ZitadelExpectation,
    ) -> Result<ZitadelPrincipal> {
        let jwt = ZitadelJwt::parse(token.reveal())?;
        if !access_type(&jwt, want.token_type.as_deref()) {
            return Err(ZitadelAuthError::token_invalid("typ"));
        }
        let keys = self
            .keys
            .get_or_try_init(|| async {
                let metadata = self.discovery.metadata().await?;
                let url = metadata
                    .jwks_uri
                    .clone()
                    .ok_or_else(|| ZitadelAuthError::server_refused(None, None))?;
                Ok::<_, ZitadelAuthError>(ZitadelKeySet::remote(url, self.services.clone()))
            })
            .await?;
        let key = keys
            .key(jwt.header("kid"), jwt.header("alg").unwrap_or_default())
            .await?;
        let claims = jwt.verify(&key, &self.algorithms)?;
        claims.check(
            want.issuer.as_str(),
            &audiences(want),
            self.services.unix_now(),
            self.leeway,
        )?;
        let mut principal = self.dialect.principal(claims)?;
        principal.token = Some(token.clone());
        Ok(principal)
    }
}

/// True when the header and claims are those of an access token. ZITADEL v4 writes the type
/// `JWT`, so an ID or logout token is told apart by its claims.
fn access_type(token: &ZitadelJwt, want: Option<&str>) -> bool {
    let typ = token.header("typ").unwrap_or_default();
    if let Some(want) = want {
        return same_type(typ, want);
    }
    if same_type(typ, "at+jwt") {
        return true;
    }
    if !(typ.is_empty() || same_type(typ, "JWT")) {
        return false;
    }
    let claims = token.unverified_claims();
    ["nonce", "at_hash", "sid", "azp", "events"]
        .iter()
        .all(|c| claims.get(c).is_none())
        && claims.get("jti").is_some()
}

/// Asks the server about each token (RFC 7662). For opaque tokens.
#[derive(Clone)]
pub struct ZitadelRemoteVerifier {
    client: ZitadelTokenClient,
    dialect: Arc<dyn ZitadelDialect>,
    services: ZitadelServices,
    leeway: u64,
    cache_for: Duration,
}

impl ZitadelRemoteVerifier {
    /// Needs a client with a credential.
    pub fn new(
        client: ZitadelTokenClient,
        dialect: Arc<dyn ZitadelDialect>,
        services: ZitadelServices,
        leeway: u64,
    ) -> Self {
        Self {
            client,
            dialect,
            services,
            leeway,
            cache_for: Duration::ZERO,
        }
    }

    /// Reuses an answer for this long. A token that is revoked stays accepted for that long.
    #[must_use]
    pub fn cache_for(mut self, time: Duration) -> Self {
        self.cache_for = time;
        self
    }

    /// The answer of the server about a token, from the cache when allowed.
    async fn answer(&self, token: &ZitadelAccessToken) -> Result<Value> {
        let hash = crate::jose::sha256(token.reveal().as_bytes());
        let key = format!("zitadel:introspection:{}", crate::jose::encode(&hash));
        if !self.cache_for.is_zero()
            && let Some(cached) = self.services.cache.get(&key).await?
            && let Ok(body) = serde_json::from_slice(&cached)
        {
            return Ok(body);
        }
        let body = self.client.introspect(token.reveal()).await?;
        if !self.cache_for.is_zero() && body.get("active") == Some(&json!(true)) {
            let bytes = serde_json::to_vec(&body).unwrap_or_default();
            self.services
                .cache
                .put(&key, bytes.into(), self.cache_for)
                .await?;
        }
        Ok(body)
    }
}

#[async_trait]
impl ZitadelTokenVerifier for ZitadelRemoteVerifier {
    async fn verify(
        &self,
        token: &ZitadelAccessToken,
        want: &ZitadelExpectation,
    ) -> Result<ZitadelPrincipal> {
        let Value::Object(body) = self.answer(token).await? else {
            return Err(ZitadelAuthError::server_refused(None, None));
        };
        if body.get("active") != Some(&json!(true)) {
            return Err(ZitadelAuthError::token_invalid("not active"));
        }
        let claims = ZitadelClaims::from(body);
        // The server answered for its own issuer, so a missing `iss` is accepted.
        if claims
            .string("iss")
            .is_some_and(|iss| iss != want.issuer.as_str())
        {
            return Err(ZitadelAuthError::token_invalid("issuer"));
        }
        let accepted = audiences(want);
        if !claims.strings("aud").iter().any(|a| accepted.contains(a)) {
            return Err(ZitadelAuthError::token_invalid("audience"));
        }
        if claims.get("exp").is_some() {
            claims.check_time(self.services.unix_now(), self.leeway)?;
        }
        let mut principal = self.dialect.principal(&claims)?;
        principal.token = Some(token.clone());
        Ok(principal)
    }
}

/// Signed tokens are checked locally, opaque tokens at the server.
#[derive(Clone)]
pub(crate) struct DefaultVerifier {
    pub local: ZitadelLocalVerifier,
    pub remote: Option<ZitadelRemoteVerifier>,
}

#[async_trait]
impl ZitadelTokenVerifier for DefaultVerifier {
    async fn verify(
        &self,
        token: &ZitadelAccessToken,
        want: &ZitadelExpectation,
    ) -> Result<ZitadelPrincipal> {
        match &self.remote {
            Some(remote) if token.reveal().split('.').count() != 3 => {
                remote.verify(token, want).await
            }
            _ => self.local.verify(token, want).await,
        }
    }
}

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

/// The one token of the request.
pub(crate) fn bearer_token(parts: &http::request::Parts) -> Result<Option<ZitadelAccessToken>> {
    let mut values = parts.headers.get_all(http::header::AUTHORIZATION).iter();
    let Some(value) = values.next() else {
        return Ok(None);
    };
    if values.next().is_some() {
        return Err(ZitadelAuthError::token_invalid("two tokens"));
    }
    let token = value
        .to_str()
        .ok()
        .and_then(|v| v.split_once(' '))
        .filter(|(scheme, token)| scheme.eq_ignore_ascii_case("bearer") && !token.is_empty())
        .map(|(_, token)| ZitadelAccessToken::new(token.trim()));
    token
        .map(Some)
        .ok_or_else(|| ZitadelAuthError::token_invalid("scheme"))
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

    /// The caller needs one of these roles in its team.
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
        let mut want = ZitadelExpectation::new(self.issuer.clone(), self.audiences.clone())?;
        want.token_type.clone_from(&self.token_type);
        self.verifier.verify(token, &want).await
    }

    /// Checks a token and the rules of this resource.
    pub async fn check(&self, token: &ZitadelAccessToken) -> Result<ZitadelPrincipal> {
        let principal = self.verify(token).await?;
        // A token that is bound to a key is good only with the check of that binding.
        if principal.claims.get("cnf").is_some() && self.proofs.is_empty() {
            return Err(ZitadelAuthError::ProofInvalid);
        }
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
        let has_role = team.is_some() && self.roles.iter().any(|r| principal.has_role(r, team));
        if !(self.roles.is_empty() || has_role) {
            return Err(ZitadelAuthError::permission_missing(Vec::new()));
        }
        Ok(principal)
    }

    async fn authorize(
        &self,
        request: &ZitadelGuardRequest,
    ) -> Result<(ZitadelPrincipal, http::HeaderMap)> {
        // A token in the address or the body is refused (FR-065).
        let in_query = request.parts.uri.query().is_some_and(|q| {
            url::form_urlencoded::parse(q.as_bytes()).any(|(k, _)| k == "access_token")
        });
        if in_query {
            return Err(ZitadelAuthError::token_invalid("token in the address"));
        }
        let token =
            bearer_token(&request.parts)?.ok_or_else(|| ZitadelAuthError::login_required(None))?;
        let principal = self.check(&token).await?;
        let body = request.body.clone().unwrap_or_default();
        let mut headers = http::HeaderMap::new();
        for proof in &self.proofs {
            headers.extend(
                proof
                    .check(&request.parts, &body, &principal.claims)
                    .await?,
            );
        }
        Ok((principal, headers))
    }

    fn refuse(&self, error: ZitadelAuthError) -> ZitadelRefuse {
        let mut refuse = ZitadelRefuse::from(error);
        // Clients find the login server through the challenge (RFC 9728 section 5.1).
        let challenge = refuse
            .headers
            .get(http::header::WWW_AUTHENTICATE)
            .and_then(|v| v.to_str().ok())
            .map(str::to_owned);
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

#[async_trait]
impl ZitadelGuard for ZitadelProtectedResource {
    fn telemetry_name(&self) -> Option<&'static str> {
        Some("resource")
    }

    async fn decide(&self, request: ZitadelGuardRequest) -> ZitadelGuardResult {
        let tokens = request.parts.headers.get_all(http::header::AUTHORIZATION);
        if tokens.iter().count() > 1 {
            let mut refuse = self.refuse(ZitadelAuthError::token_invalid("two tokens"));
            refuse.status = http::StatusCode::BAD_REQUEST;
            refuse.headers.insert(
                http::header::WWW_AUTHENTICATE,
                http::HeaderValue::from_static("Bearer error=\"invalid_request\""),
            );
            return ZitadelGuardResult::Refuse(refuse);
        }
        match self.authorize(&request).await {
            Ok((principal, headers)) => ZitadelGuardResult::Proceed(ZitadelProceed {
                principal: Some(principal),
                headers,
                ..ZitadelProceed::default()
            }),
            Err(error) => ZitadelGuardResult::Refuse(self.refuse(error)),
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
mod tests {
    use super::*;

    #[test]
    fn the_document_address_keeps_the_path() {
        let resource = "https://api.test/orders/".parse().unwrap();
        assert_eq!(
            ZitadelResourceDocument::address(&resource)
                .unwrap()
                .as_str(),
            "https://api.test/.well-known/oauth-protected-resource/orders"
        );
    }

    #[tokio::test]
    async fn the_document_is_served_to_readers_only() {
        use http_body_util::BodyExt as _;
        use tower_service::Service as _;

        let mut document = ZitadelResourceDocument {
            resource: "https://api.test".parse().unwrap(),
            authorization_servers: vec!["https://issuer.test".parse().unwrap()],
            scopes_supported: Vec::new(),
            bearer_methods_supported: vec!["header"],
        };
        let read = document.call(http::Request::new(())).await.unwrap();
        assert_eq!(read.headers()["content-type"], "application/json");
        let body = read.into_body().collect().await.unwrap().to_bytes();
        assert_eq!(
            serde_json::from_slice::<Value>(&body).unwrap(),
            json!({"resource": "https://api.test",
                   "authorization_servers": ["https://issuer.test"],
                   "bearer_methods_supported": ["header"]})
        );
        let write = http::Request::post("/").body(()).unwrap();
        let refused = document.call(write).await.unwrap();
        assert_eq!(refused.status(), StatusCode::METHOD_NOT_ALLOWED);
    }

    #[test]
    fn a_declared_access_token_can_hold_login_claims() {
        let token = |typ: &str| {
            let part = |v: Value| crate::jose::encode(v.to_string().as_bytes());
            let header = part(json!({"alg": "RS256", "typ": typ}));
            let claims = part(json!({"sub": "ada", "jti": "1", "nonce": "n"}));
            ZitadelJwt::parse(&format!("{header}.{claims}.c2ln")).unwrap()
        };
        assert!(access_type(&token("at+jwt"), None));
        // Without the type, the `nonce` marks an ID token.
        assert!(!access_type(&token("JWT"), None));
    }

    #[test]
    fn one_bearer_token_is_read() {
        let parts = |values: &[&str]| {
            let mut request = http::Request::new(());
            for v in values {
                request
                    .headers_mut()
                    .append(http::header::AUTHORIZATION, v.parse().unwrap());
            }
            request.into_parts().0
        };
        assert!(bearer_token(&parts(&[])).unwrap().is_none());
        assert_eq!(
            bearer_token(&parts(&["bearer t"]))
                .unwrap()
                .unwrap()
                .reveal(),
            "t"
        );
        assert!(bearer_token(&parts(&["Basic x"])).is_err());
        assert!(bearer_token(&parts(&["Bearer a", "Bearer b"])).is_err());
    }

    #[test]
    fn a_jwt_type_is_an_access_token_only_without_id_token_claims() {
        let jwt = |typ: &str, claims: &str| {
            let header =
                crate::jose::encode(format!(r#"{{"alg":"ES256","typ":"{typ}"}}"#).as_bytes());
            let claims = crate::jose::encode(claims.as_bytes());
            ZitadelJwt::parse(&format!("{header}.{claims}.c2ln")).unwrap()
        };
        assert!(access_type(&jwt("at+jwt", "{}"), None));
        assert!(access_type(&jwt("JWT", r#"{"jti":"1"}"#), None));
        assert!(!access_type(&jwt("JWT", "{}"), None));
        assert!(!access_type(&jwt("JWT", r#"{"jti":"1","azp":"a"}"#), None));
        assert!(!access_type(&jwt("logout+jwt", r#"{"jti":"1"}"#), None));
        assert!(!access_type(&jwt("JWT", r#"{"jti":"1"}"#), Some("at+jwt")));
    }

    #[tokio::test]
    async fn the_shared_tokens_hold() {
        use crate::testkit::{ZitadelFixedClock, ZitadelScriptedTransport, services};
        let vectors = crate::vectors::load("jwt.json");
        let clock = ZitadelFixedClock::at(vectors["now"].as_u64().unwrap());
        let services = services(ZitadelScriptedTransport::default(), clock);
        let keys: Vec<_> = vectors["jwks"]["keys"]
            .as_array()
            .unwrap()
            .iter()
            .map(|k| crate::jose::ZitadelPublicKey::from_jwk(k).unwrap())
            .collect();
        let issuer: ZitadelIssuer = vectors["issuer"].as_str().unwrap().parse().unwrap();
        let verifier = ZitadelLocalVerifier::new(
            ZitadelDiscovery::new(issuer.clone(), services.clone()),
            Arc::new(tokio::sync::OnceCell::new_with(Some(ZitadelKeySet::fixed(
                keys,
            )))),
            crate::jose::ZitadelStandardAlgorithms::all(),
            Arc::new(crate::dialect::ZitadelV4Dialect),
            services,
            60,
        );
        let audience = vectors["audience"].as_str().unwrap().parse().unwrap();
        let want = ZitadelExpectation::new(issuer, [audience]).unwrap();
        for case in vectors["cases"].as_array().unwrap() {
            let token = ZitadelAccessToken::new(case["token"].as_str().unwrap());
            let checked = verifier.verify(&token, &want).await;
            let code = checked.err().map(|e| e.code().as_str());
            assert_eq!(code, case["error"].as_str(), "{}", case["name"]);
        }
    }

    struct Bound;

    #[async_trait]
    impl ZitadelTokenVerifier for Bound {
        async fn verify(
            &self,
            _: &ZitadelAccessToken,
            _: &ZitadelExpectation,
        ) -> Result<ZitadelPrincipal> {
            let claims =
                serde_json::from_value(json!({"sub": "u", "sid": "s", "cnf": {}})).unwrap();
            crate::dialect::ZitadelDialect::principal(&crate::dialect::ZitadelV5Dialect, &claims)
        }
    }

    #[tokio::test]
    async fn a_key_bound_token_needs_a_proof_check() {
        let resource = ZitadelProtectedResource::new(
            "https://api.test".parse().unwrap(),
            "https://issuer.test".parse().unwrap(),
            Arc::new(Bound),
        );
        let token = ZitadelAccessToken::new("t");

        assert!(resource.verify(&token).await.is_ok());
        let checked = resource.check(&token).await;

        assert!(matches!(checked, Err(ZitadelAuthError::ProofInvalid)));
    }
}
