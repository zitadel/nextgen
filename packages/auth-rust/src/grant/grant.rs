use crate::credential::{
    ZitadelAccessToken, ZitadelCredential, ZitadelIdToken, ZitadelRefreshToken, ZitadelSealer,
    ZitadelTokenRequest, assertion_claims,
};
use crate::failure::Invalid as _;
use crate::failure::{Result, ZitadelAuthError};
use crate::identifier::{
    ZitadelClientId, ZitadelIssuer, ZitadelProjectId, ZitadelResourceUrl, ZitadelScope,
};
use crate::jose::{ZitadelJwt, ZitadelSigner};
use crate::metadata::ZitadelDiscovery;
use crate::port::ZitadelServices;
use crate::proof::{ZitadelDPoPSender, ZitadelProofSender};
use crate::telemetry::{self, Operation};
use async_trait::async_trait;
use bytes::Bytes;
use serde_json::{Value, json};
use std::collections::{HashMap, VecDeque};
use std::sync::{Arc, Mutex, PoisonError};
use std::time::Duration;
use url::Url;

/// The finite number that JavaScript's `Number()` reads from a value, as in the Node library.
fn number(value: &Value) -> Option<f64> {
    let found = match value {
        Value::Null => Some(0.0),
        Value::Bool(flag) => Some(f64::from(u8::from(*flag))),
        Value::Number(number) => number.as_f64(),
        Value::String(text) => number_text(text.trim()),
        Value::Array(list) => match list.as_slice() {
            [] | [Value::Null] => Some(0.0),
            [Value::Bool(_)] => None,
            [one] => number(one),
            _ => None,
        },
        Value::Object(_) => None,
    };
    found.filter(|n| n.is_finite())
}

fn number_text(text: &str) -> Option<f64> {
    if text.is_empty() {
        return Some(0.0);
    }
    for (prefix, radix) in [("0x", 16), ("0o", 8), ("0b", 2)] {
        let head = text.get(..2).filter(|h| h.eq_ignore_ascii_case(prefix));
        if head.is_some() {
            let digits = text.get(2..).filter(|d| !d.starts_with('+'))?;
            #[allow(clippy::cast_precision_loss)]
            return u64::from_str_radix(digits, radix).ok().map(|n| n as f64);
        }
    }
    text.parse().ok()
}

/// The form fields of one grant.
#[async_trait]
pub trait ZitadelGrant: Send + Sync {
    /// The fields, with `grant_type`.
    async fn parameters(&self) -> Result<Vec<(String, String)>>;
}

fn pairs(list: &[(&str, &str)]) -> Vec<(String, String)> {
    list.iter()
        .map(|(a, b)| ((*a).to_owned(), (*b).to_owned()))
        .collect()
}

fn joined(scopes: &[ZitadelScope]) -> String {
    scopes
        .iter()
        .map(ZitadelScope::as_str)
        .collect::<Vec<_>>()
        .join(" ")
}

fn push_extras(
    form: &mut Vec<(String, String)>,
    scopes: &[ZitadelScope],
    resources: &[ZitadelResourceUrl],
) {
    if !scopes.is_empty() {
        form.push(("scope".into(), joined(scopes)));
    }
    form.extend(resources.iter().map(|r| ("resource".into(), r.to_string())));
}

/// Exchanges a login code (RFC 6749, RFC 7636).
#[derive(Clone)]
pub struct ZitadelCodeGrant {
    /// The code of the login answer.
    pub(crate) code: String,
    /// The PKCE verifier.
    pub(crate) verifier: String,
    /// The callback address of the login.
    pub(crate) redirect_uri: String,
    pub(crate) resources: Vec<ZitadelResourceUrl>,
}

impl ZitadelCodeGrant {
    /// The code, the PKCE verifier and the callback address.
    pub fn new(code: impl Into<String>, verifier: impl Into<String>, redirect_uri: &Url) -> Self {
        Self {
            code: code.into(),
            verifier: verifier.into(),
            redirect_uri: redirect_uri.to_string(),
            resources: Vec::new(),
        }
    }

    /// Adds an API that the token is for (RFC 8707).
    #[must_use]
    pub fn resource(mut self, resource: ZitadelResourceUrl) -> Self {
        self.resources.push(resource);
        self
    }
}

#[async_trait]
impl ZitadelGrant for ZitadelCodeGrant {
    async fn parameters(&self) -> Result<Vec<(String, String)>> {
        let mut form = pairs(&[
            ("grant_type", "authorization_code"),
            ("code", &self.code),
            ("code_verifier", &self.verifier),
            ("redirect_uri", &self.redirect_uri),
        ]);
        push_extras(&mut form, &[], &self.resources);
        Ok(form)
    }
}

/// Renews with a refresh token.
#[derive(Clone)]
pub struct ZitadelRefreshGrant {
    pub(crate) refresh_token: ZitadelRefreshToken,
    pub(crate) resource: Option<ZitadelResourceUrl>,
    scopes: Vec<ZitadelScope>,
}

impl ZitadelRefreshGrant {
    /// For the token of the session.
    pub fn new(refresh_token: ZitadelRefreshToken) -> Self {
        Self {
            refresh_token,
            resource: None,
            scopes: Vec::new(),
        }
    }

    /// Asks for these scopes, which must be among the granted ones.
    #[must_use]
    pub fn scopes(mut self, scopes: impl IntoIterator<Item = ZitadelScope>) -> Self {
        self.scopes = scopes.into_iter().collect();
        self
    }

    /// Asks for a token for one API (RFC 8707).
    #[must_use]
    pub fn resource(mut self, resource: ZitadelResourceUrl) -> Self {
        self.resource = Some(resource);
        self
    }
}

#[async_trait]
impl ZitadelGrant for ZitadelRefreshGrant {
    async fn parameters(&self) -> Result<Vec<(String, String)>> {
        if self.refresh_token.reveal().is_empty() {
            return Err(ZitadelAuthError::login_required(None));
        }
        let mut form = pairs(&[
            ("grant_type", "refresh_token"),
            ("refresh_token", self.refresh_token.reveal()),
        ]);
        if !self.scopes.is_empty() {
            form.push(("scope".into(), joined(&self.scopes)));
        }
        form.extend(
            self.resource
                .iter()
                .map(|r| ("resource".into(), r.to_string())),
        );
        Ok(form)
    }
}

/// A token for a job without a user (`client_credentials`).
#[derive(Clone, Default)]
pub struct ZitadelServiceGrant {
    pub(crate) scopes: Vec<ZitadelScope>,
    pub(crate) resources: Vec<ZitadelResourceUrl>,
}

impl ZitadelServiceGrant {
    /// The scopes and APIs of the token.
    pub fn new(scopes: Vec<ZitadelScope>, resources: Vec<ZitadelResourceUrl>) -> Self {
        Self { scopes, resources }
    }
}

#[async_trait]
impl ZitadelGrant for ZitadelServiceGrant {
    async fn parameters(&self) -> Result<Vec<(String, String)>> {
        let mut form = pairs(&[("grant_type", "client_credentials")]);
        push_extras(&mut form, &self.scopes, &self.resources);
        Ok(form)
    }
}

/// A signed assertion as the grant (RFC 7523), such as with a service account key file.
#[derive(Clone)]
pub struct ZitadelAssertionGrant {
    signer: Arc<dyn ZitadelSigner>,
    subject: String,
    issuer: ZitadelIssuer,
    scopes: Vec<ZitadelScope>,
    resources: Vec<ZitadelResourceUrl>,
    services: ZitadelServices,
}

impl ZitadelAssertionGrant {
    /// `subject` is the user of the key.
    pub fn new(
        signer: impl ZitadelSigner + 'static,
        subject: impl Into<String>,
        issuer: ZitadelIssuer,
        scopes: Vec<ZitadelScope>,
        services: ZitadelServices,
    ) -> Self {
        Self {
            signer: Arc::new(signer),
            subject: subject.into(),
            issuer,
            scopes,
            resources: Vec::new(),
            services,
        }
    }

    /// The APIs that the token is for (RFC 8707).
    #[must_use]
    pub fn resources(mut self, resources: Vec<ZitadelResourceUrl>) -> Self {
        self.resources = resources;
        self
    }
}

#[async_trait]
impl ZitadelGrant for ZitadelAssertionGrant {
    async fn parameters(&self) -> Result<Vec<(String, String)>> {
        if self.subject.is_empty() {
            return Err(ZitadelAuthError::config_invalid("assertion"));
        }
        let claims = assertion_claims(
            self.services.clock.as_ref(),
            self.services.random.as_ref(),
            &self.subject,
            self.issuer.as_str(),
        )?;
        let assertion =
            ZitadelJwt::sign(self.signer.as_ref(), json!({"typ": "JWT"}), &claims).await?;
        let mut form = pairs(&[
            ("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer"),
            ("assertion", &assertion),
        ]);
        push_extras(&mut form, &self.scopes, &self.resources);
        Ok(form)
    }
}

/// The tokens of one answer. Its JSON form is equal in all libraries.
#[derive(Debug, Clone, serde::Serialize, serde::Deserialize)]
#[non_exhaustive]
pub struct ZitadelTokenSet {
    /// The access token. Empty for an API that the login asked for and that has no token yet.
    #[serde(
        default = "no_token",
        skip_serializing_if = "is_empty",
        serialize_with = "reveal"
    )]
    pub access_token: ZitadelAccessToken,
    /// When it expires, in seconds since 1970. Zero when the server named no lifetime.
    #[serde(default, skip_serializing_if = "is_zero")]
    pub expires_at: u64,
    /// The refresh token.
    #[serde(
        default,
        skip_serializing_if = "Option::is_none",
        serialize_with = "reveal_refresh"
    )]
    pub refresh_token: Option<ZitadelRefreshToken>,
    /// The ID token.
    #[serde(
        default,
        skip_serializing_if = "Option::is_none",
        serialize_with = "reveal_id"
    )]
    pub id_token: Option<ZitadelIdToken>,
    /// The granted scopes.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub scopes: Vec<ZitadelScope>,
    /// The ZITADEL v4 project of an API. Only the entry of a resource has one.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub project: Option<ZitadelProjectId>,
}

// A token set is what a session keeps, sealed, so it writes the values that a token alone hides.
fn reveal<S: serde::Serializer>(
    token: &ZitadelAccessToken,
    to: S,
) -> std::result::Result<S::Ok, S::Error> {
    to.serialize_str(token.reveal())
}

#[allow(clippy::ref_option)]
fn reveal_refresh<S: serde::Serializer>(
    token: &Option<ZitadelRefreshToken>,
    to: S,
) -> std::result::Result<S::Ok, S::Error> {
    serde::Serialize::serialize(&token.as_ref().map(ZitadelRefreshToken::reveal), to)
}

#[allow(clippy::ref_option)]
fn reveal_id<S: serde::Serializer>(
    token: &Option<ZitadelIdToken>,
    to: S,
) -> std::result::Result<S::Ok, S::Error> {
    serde::Serialize::serialize(&token.as_ref().map(ZitadelIdToken::reveal), to)
}

fn no_token() -> ZitadelAccessToken {
    ZitadelAccessToken::new("")
}

fn is_empty(token: &ZitadelAccessToken) -> bool {
    token.reveal().is_empty()
}

#[allow(clippy::trivially_copy_pass_by_ref)]
fn is_zero(seconds: &u64) -> bool {
    *seconds == 0
}

impl ZitadelTokenSet {
    /// An access token that expires at this time.
    pub fn new(access_token: ZitadelAccessToken, expires_at: u64) -> Self {
        Self {
            access_token,
            expires_at,
            refresh_token: None,
            id_token: None,
            scopes: Vec::new(),
            project: None,
        }
    }

    /// `bound` says that the token must be bound to the key of a DPoP proof.
    fn from_answer(body: &Value, now: u64, bound: bool) -> Result<Self> {
        let text = |name: &str| body.get(name).and_then(Value::as_str);
        let kind = if bound { "DPoP" } else { "Bearer" };
        let access = text("access_token")
            .filter(|t| !t.is_empty())
            .filter(|_| text("token_type").is_some_and(|t| t.eq_ignore_ascii_case(kind)))
            .ok_or_else(|| {
                // A bearer token is never used in the place of a bound one.
                if bound {
                    ZitadelAuthError::ProofInvalid
                } else {
                    ZitadelAuthError::token_invalid("token_type")
                }
            })?;
        // An answer without a lifetime gives a token without a known end, which is 0.
        #[allow(clippy::cast_possible_truncation)]
        let expires_at = body
            .get("expires_in")
            .and_then(number)
            .map_or(0, |life| now.saturating_add_signed(life as i64).max(1));
        let mut set = Self::new(ZitadelAccessToken::new(access), expires_at);
        set.refresh_token = text("refresh_token").map(ZitadelRefreshToken::new);
        set.id_token = text("id_token").map(ZitadelIdToken::new);
        set.scopes = text("scope")
            .unwrap_or_default()
            .split_whitespace()
            .filter_map(|s| s.parse().ok())
            .collect();
        Ok(set)
    }
}

/// Sends requests to the token, revocation and introspection endpoints.
#[derive(Clone)]
pub struct ZitadelTokenClient {
    issuer: ZitadelIssuer,
    client_id: ZitadelClientId,
    credential: Arc<dyn ZitadelCredential>,
    discovery: ZitadelDiscovery,
    pub(crate) services: ZitadelServices,
    proof: Option<Arc<dyn ZitadelProofSender>>,
    /// The last `DPoP-Nonce` of each endpoint.
    nonces: Arc<Mutex<HashMap<Url, String>>>,
    /// Shared with the clones, and so with the token sources.
    pub(crate) revocations: Arc<Revocations>,
}

/// The revoked tokens, and the cache entries of the service token sources.
#[derive(Default)]
pub(crate) struct Revocations {
    /// The digests of the last revoked tokens, the oldest first.
    tokens: Mutex<VecDeque<[u8; 32]>>,
    entries: Mutex<HashMap<String, CacheEntry>>,
}

#[derive(Clone)]
struct CacheEntry {
    sealer: ZitadelSealer,
    services: ZitadelServices,
}

impl Revocations {
    pub(crate) const PURPOSE: &'static str = "service-token";

    const REMEMBERED: usize = 10_000;

    pub(crate) fn has(&self, token: &str) -> bool {
        let digest = crate::jose::sha256(token.as_bytes());
        let tokens = self.tokens.lock().unwrap_or_else(PoisonError::into_inner);
        tokens.iter().any(|revoked| revoked[..] == digest[..])
    }

    fn remember(&self, token: &str) {
        let mut digest = [0; 32];
        digest.copy_from_slice(&crate::jose::sha256(token.as_bytes())[..]);
        let mut tokens = self.tokens.lock().unwrap_or_else(PoisonError::into_inner);
        if tokens.len() == Self::REMEMBERED {
            tokens.pop_front();
        }
        tokens.push_back(digest);
    }

    pub(crate) fn watch(&self, key: &str, sealer: &ZitadelSealer, services: &ZitadelServices) {
        let mut entries = self.entries.lock().unwrap_or_else(PoisonError::into_inner);
        entries.entry(key.to_owned()).or_insert_with(|| CacheEntry {
            sealer: sealer.clone(),
            services: services.clone(),
        });
    }

    async fn revoke(&self, token: &str) {
        self.remember(token);
        let entries: Vec<_> = self
            .entries
            .lock()
            .unwrap_or_else(PoisonError::into_inner)
            .clone()
            .into_iter()
            .collect();
        for (key, entry) in entries {
            Self::forget(&key, &entry.sealer, &entry.services, token).await;
        }
    }

    /// Replaces the cache entry with one that reads as absent, if it holds the token.
    pub(crate) async fn forget(
        key: &str,
        sealer: &ZitadelSealer,
        services: &ZitadelServices,
        token: &str,
    ) {
        let stored = match services.cache.get(key).await {
            Ok(Some(value)) => {
                let holds = std::str::from_utf8(&value)
                    .ok()
                    .and_then(|sealed| sealer.open(Self::PURPOSE, sealed).ok())
                    .and_then(|plain| serde_json::from_slice::<Value>(&plain).ok())
                    .is_some_and(|cached| cached["Token"] == token);
                if !holds {
                    return;
                }
                services
                    .cache
                    .put(key, Bytes::new(), Duration::from_secs(1))
                    .await
            }
            Ok(None) => return,
            Err(error) => Err(error),
        };
        if stored.is_err() {
            tracing::warn!("revoked token was not removed from the cache");
        }
    }
}

impl ZitadelTokenClient {
    /// How the client proves itself.
    #[cfg(feature = "mcp-rmcp-3")]
    pub(crate) fn credential(&self) -> Arc<dyn ZitadelCredential> {
        Arc::clone(&self.credential)
    }

    /// All its helpers.
    pub fn new(
        issuer: ZitadelIssuer,
        client_id: ZitadelClientId,
        credential: Arc<dyn ZitadelCredential>,
        discovery: ZitadelDiscovery,
        services: ZitadelServices,
    ) -> Self {
        Self {
            issuer,
            client_id,
            credential,
            discovery,
            services,
            proof: None,
            nonces: Arc::default(),
            revocations: Arc::default(),
        }
    }

    pub(crate) fn with_credential(mut self, credential: Arc<dyn ZitadelCredential>) -> Self {
        self.credential = credential;
        self
    }

    /// Adds a proof to each token, introspection and revocation request. A
    /// [`ZitadelDPoPSender`](crate::ZitadelDPoPSender) also binds the tokens to its key
    /// (RFC 9449).
    #[must_use]
    pub fn proof_sender(mut self, proof: Arc<dyn ZitadelProofSender>) -> Self {
        self.proof = Some(proof);
        self
    }

    /// Asks for tokens.
    pub async fn send(&self, grant: &dyn ZitadelGrant) -> Result<ZitadelTokenSet> {
        let mut operation = Operation::new(
            telemetry::SPAN_TOKEN_REQUEST,
            telemetry::span!(
                telemetry::SPAN_TOKEN_REQUEST,
                zitadel.grant.type,
                zitadel.server.error
            ),
        );
        operation.server(self.issuer.as_str());
        let result = operation.run(Box::pin(self.request(grant))).await;
        let (grant_type, result) = match result {
            Ok((grant_type, set)) => (grant_type, Ok(set)),
            Err((grant_type, error)) => (grant_type, Err(error)),
        };
        operation.set(telemetry::ATTRIBUTE_GRANT_TYPE, grant_type);
        if let Err(ZitadelAuthError::ServerRefused {
            server_error: Some(error),
            ..
        }) = &result
        {
            operation.set(telemetry::ATTRIBUTE_SERVER_ERROR, error.clone());
        }
        operation.end(&result);
        result
    }

    /// The grant type, with the tokens or the error.
    async fn request(
        &self,
        grant: &dyn ZitadelGrant,
    ) -> std::result::Result<(String, ZitadelTokenSet), (String, ZitadelAuthError)> {
        let parameters = grant.parameters().await;
        let grant_type = parameters
            .iter()
            .flatten()
            .find(|(name, _)| name == "grant_type")
            .map_or_else(String::new, |(_, value)| value.clone());
        let answer = async {
            let parameters = parameters?;
            if self.client_id.as_str().is_empty() {
                return Err(ZitadelAuthError::config_invalid("client_id"));
            }
            let metadata = self.discovery.metadata().await?;
            let now = self.services.unix_now();
            let endpoint = metadata.token_endpoint()?.clone();
            let sender = self.proof.as_ref().and_then(|p| p.dpop());
            // A server without DPoP would give a bearer token.
            if sender.is_some_and(|s| {
                let listed = &metadata.dpop_signing_alg_values_supported;
                !listed.iter().any(|a| a == s.algorithm())
            }) {
                return Err(ZitadelAuthError::server_refused(None, None));
            }
            let body = self.post(endpoint, parameters, Some(grant)).await?;
            ZitadelTokenSet::from_answer(&body, now, sender.is_some())
        };
        match answer.await {
            Ok(set) => Ok((grant_type, set)),
            Err(error) => Err((grant_type, error)),
        }
    }

    /// Cancels a token (RFC 7009). The service token sources of this client give it no more,
    /// and it is removed from the cache.
    pub async fn revoke(&self, token: &str) -> Result<()> {
        let answer = self.revoke_at_server(token).await;
        self.revocations.revoke(token).await;
        answer
    }

    pub(crate) async fn revoke_at_server(&self, token: &str) -> Result<()> {
        let metadata = self.discovery.metadata().await?;
        let endpoint = metadata
            .revocation_endpoint
            .clone()
            .ok_or_else(|| ZitadelAuthError::server_refused(None, None))?;
        self.post(endpoint, pairs(&[("token", token)]), None)
            .await?;
        Ok(())
    }

    /// Asks the server about a token (RFC 7662).
    pub async fn introspect(&self, token: &str) -> Result<Value> {
        let operation = Operation::new(
            telemetry::SPAN_TOKEN_INTROSPECT,
            telemetry::span!(telemetry::SPAN_TOKEN_INTROSPECT, http.response.status_code),
        );
        operation.server(self.issuer.as_str());
        let result = operation
            .run(async {
                let metadata = self.discovery.metadata().await?;
                let endpoint = metadata.introspection_endpoint()?.clone();
                self.post(endpoint, pairs(&[("token", token)]), None).await
            })
            .await;
        operation.end(&result);
        result
    }

    /// Sends the form. With DPoP, a server that asks for its nonce gets the request once
    /// more, with fresh parameters of the grant in `again`, or with the same form.
    async fn post(
        &self,
        endpoint: Url,
        form: Vec<(String, String)>,
        again: Option<&dyn ZitadelGrant>,
    ) -> Result<Value> {
        let before = self.nonces().get(&endpoint).cloned();
        let body = self.attempt(endpoint.clone(), form.clone()).await;
        let asked = matches!(&body, Err(ZitadelAuthError::ServerRefused { server_error, .. })
            if server_error.as_deref() == Some("use_dpop_nonce"))
            && self.nonces().get(&endpoint) != before.as_ref();
        if !asked {
            return body;
        }
        let form = match again {
            Some(grant) => grant.parameters().await?,
            None => form,
        };
        self.attempt(endpoint, form).await
    }

    /// Sends the form once, with new client authentication and a new proof.
    async fn attempt(&self, endpoint: Url, form: Vec<(String, String)>) -> Result<Value> {
        let address = endpoint.clone();
        let request = ZitadelTokenRequest {
            client_id: self.client_id.clone(),
            issuer: self.issuer.clone(),
            endpoint,
            headers: http::HeaderMap::new(),
            form,
        };
        let request = self.credential.authenticate(request).await?;
        let body = url::form_urlencoded::Serializer::new(String::new())
            .extend_pairs(&request.form)
            .finish();
        let mut message = http::Request::post(request.endpoint.as_str())
            .header(http::header::ACCEPT, "application/json")
            .header(
                http::header::CONTENT_TYPE,
                "application/x-www-form-urlencoded",
            )
            .body(Bytes::from(body))
            .invalid("http")?;
        message.headers_mut().extend(request.headers);
        let bound = self.proof.as_ref().is_some_and(|p| p.dpop().is_some());
        if let Some(proof) = &self.proof {
            let nonce = self.nonces().get(&address).cloned();
            message = proof.prove(message, None, nonce.as_deref()).await?;
        }
        let response = self.services.send(message).await?;
        let nonce = response
            .headers()
            .get("dpop-nonce")
            .and_then(|v| v.to_str().ok())
            .filter(|n| bound && !n.is_empty());
        if let Some(nonce) = nonce {
            self.nonces().insert(address, nonce.to_owned());
        }
        tracing::Span::current().record(
            crate::telemetry::ATTRIBUTE_STATUS_CODE,
            response.status().as_u16(),
        );
        let status = response.status();
        if status.is_server_error() || status == http::StatusCode::TOO_MANY_REQUESTS {
            return Err(ZitadelAuthError::unavailable());
        }
        if status.is_success() {
            // A revocation answer can be empty.
            if response.body().is_empty() {
                return Ok(Value::Null);
            }
            return serde_json::from_slice(response.body())
                .map_err(|_| ZitadelAuthError::server_refused(None, None));
        }
        let body: Value = serde_json::from_slice(response.body()).unwrap_or(Value::Null);
        let text = |name: &str| body.get(name).and_then(Value::as_str).map(str::to_owned);
        let consent = (text("error").as_deref() == Some("consent_required"))
            .then(|| text("consent_url"))
            .flatten()
            .map(|url| Box::new((url, text("cause"))));
        Err(ZitadelAuthError::ServerRefused {
            server_error: text("error"),
            server_description: text("error_description"),
            consent,
        })
    }
}

impl ZitadelTokenClient {
    /// The sender of DPoP proofs, to whose key the tokens of this client are bound.
    pub(crate) fn dpop(&self) -> Option<ZitadelDPoPSender> {
        self.proof.as_ref().and_then(|p| p.dpop()).cloned()
    }

    fn nonces(&self) -> std::sync::MutexGuard<'_, HashMap<Url, String>> {
        self.nonces.lock().unwrap_or_else(PoisonError::into_inner)
    }
}

/// Cancels tokens (RFC 7009).
#[derive(Clone)]
pub struct ZitadelRevocation {
    client: ZitadelTokenClient,
}

impl ZitadelRevocation {
    /// The client that asks the server.
    pub fn new(client: ZitadelTokenClient) -> Self {
        Self { client }
    }

    /// Cancels an access or refresh token. A second call succeeds.
    ///
    /// # Errors
    /// `server_refused` when the server has no such endpoint or refuses.
    pub async fn revoke(&self, token: &str) -> Result<()> {
        self.client.revoke(token).await
    }
}

/// Renews tokens so that one refresh token is sent once (FR-028).
#[derive(Clone)]
pub struct ZitadelTokenRenewer {
    client: ZitadelTokenClient,
    sealer: Option<ZitadelSealer>,
    services: ZitadelServices,
}

impl ZitadelTokenRenewer {
    pub(crate) fn dpop(&self) -> Option<ZitadelDPoPSender> {
        self.client.dpop()
    }

    const PURPOSE: &'static str = "renewal";
    const REUSE: Duration = Duration::from_secs(60);
    const LEASE: Duration = Duration::from_secs(30);
    const WAIT: Duration = Duration::from_secs(10);

    /// Without a sealer, renewed tokens are not shared through the cache.
    pub fn new(
        client: ZitadelTokenClient,
        sealer: Option<ZitadelSealer>,
        services: ZitadelServices,
    ) -> Self {
        Self {
            client,
            sealer,
            services,
        }
    }

    /// Renews. A started renewal runs to its end, also when the caller goes away.
    pub async fn renew(&self, grant: ZitadelRefreshGrant) -> Result<ZitadelTokenSet> {
        let (sender, receiver) = tokio::sync::oneshot::channel();
        let renewer = self.clone();
        self.services.runtime.spawn(Box::pin(async move {
            // The caller can be gone, then the cache keeps the result.
            let _ = sender.send(Box::pin(renewer.renewal(grant)).await);
        }));
        receiver.await.map_err(|_| ZitadelAuthError::TryAgain)?
    }

    async fn renewal(&self, grant: ZitadelRefreshGrant) -> Result<ZitadelTokenSet> {
        let mut operation = Operation::new(
            telemetry::SPAN_SESSION_RENEW,
            telemetry::span!(telemetry::SPAN_SESSION_RENEW, zitadel.renewal.result),
        );
        operation.server(self.client.issuer.as_str());
        let result = operation.run(Box::pin(self.locked(grant))).await;
        operation.set(
            telemetry::ATTRIBUTE_RENEWAL_RESULT,
            match &result {
                Ok(_) => "renewed",
                Err(error) if error.is_temporary() => "temporary_failure",
                Err(_) => "refused",
            },
        );
        operation.end(&result);
        result
    }

    async fn locked(&self, grant: ZitadelRefreshGrant) -> Result<ZitadelTokenSet> {
        let hash = |text: &str| crate::jose::encode(&crate::jose::sha256(text.as_bytes()));
        let key = format!("zitadel:renewal:{}", hash(grant.refresh_token.reveal()));
        let resource = grant
            .resource
            .as_ref()
            .map_or_else(String::new, |r| r.as_str().to_owned());
        if let Some(set) = self.lookup(&key).await.set(&resource) {
            return Ok(set);
        }
        let lease = self
            .services
            .locker
            .lock(&key, Self::LEASE, Self::WAIT)
            .await?;
        let entry = self.lookup(&key).await;
        let result = match entry.set(&resource) {
            Some(set) => Ok(set),
            None => self.send(grant, entry, &key, resource).await,
        };
        lease.release().await;
        result
    }

    async fn send(
        &self,
        mut grant: ZitadelRefreshGrant,
        mut entry: Renewal,
        key: &str,
        resource: String,
    ) -> Result<ZitadelTokenSet> {
        // The token that another API got last is the one that still works.
        if !entry.refresh_token.is_empty() {
            grant.refresh_token = ZitadelRefreshToken::new(entry.refresh_token.clone());
        }
        let mut set = match self.client.send(&grant).await {
            Ok(set) => set,
            Err(ZitadelAuthError::ServerRefused { server_error, .. })
                if matches!(
                    server_error.as_deref(),
                    Some("invalid_grant" | "invalid_request")
                ) =>
            {
                return Err(ZitadelAuthError::RenewalRefused);
            }
            Err(error) => return Err(error),
        };
        if set.refresh_token.is_none() {
            set.refresh_token = Some(grant.refresh_token.clone());
        }
        if let Some(sealer) = &self.sealer {
            if let Some(refresh) = &set.refresh_token {
                refresh.reveal().clone_into(&mut entry.refresh_token);
            }
            entry.sets.insert(resource, CachedSet::new(&set));
            let plain = serde_json::to_vec(&entry).unwrap_or_default();
            let stored = match sealer.seal(Self::PURPOSE, &plain) {
                Ok(sealed) => {
                    let cache = &self.services.cache;
                    cache.put(key, sealed.into(), Self::REUSE).await
                }
                Err(error) => Err(error),
            };
            if stored.is_err() {
                tracing::warn!("renewed tokens were not cached");
            }
        }
        Ok(set)
    }

    async fn lookup(&self, key: &str) -> Renewal {
        let found = async {
            let sealer = self.sealer.as_ref()?;
            let value = self.services.cache.get(key).await.ok()??;
            let plain = sealer
                .open(Self::PURPOSE, std::str::from_utf8(&value).ok()?)
                .ok()?;
            serde_json::from_slice(&plain).ok()
        };
        found.await.unwrap_or_default()
    }
}

/// What one refresh token was spent for: the next refresh token and the tokens of each API.
/// The names are those of all libraries.
#[derive(Default, serde::Serialize, serde::Deserialize)]
struct Renewal {
    #[serde(rename = "RefreshToken")]
    refresh_token: String,
    #[serde(rename = "Sets")]
    sets: std::collections::BTreeMap<String, CachedSet>,
}

#[derive(serde::Serialize, serde::Deserialize)]
#[serde(rename_all = "PascalCase")]
struct CachedSet {
    access_token: String,
    expires_at: String,
    #[serde(default, rename = "IDToken")]
    id_token: String,
    #[serde(default)]
    scopes: Option<Vec<ZitadelScope>>,
}

impl CachedSet {
    fn new(set: &ZitadelTokenSet) -> Self {
        Self {
            access_token: set.access_token.reveal().to_owned(),
            // The other libraries write no expiry as the first day of the year 1.
            expires_at: if set.expires_at == 0 {
                "0001-01-01T00:00:00Z".to_owned()
            } else {
                crate::session::rfc3339_text(set.expires_at)
            },
            id_token: set
                .id_token
                .as_ref()
                .map_or_else(String::new, |t| t.reveal().to_owned()),
            scopes: Some(set.scopes.clone()),
        }
    }
}

impl Renewal {
    fn set(&self, resource: &str) -> Option<ZitadelTokenSet> {
        let cached = self.sets.get(resource)?;
        let mut set = ZitadelTokenSet::new(
            ZitadelAccessToken::new(cached.access_token.clone()),
            crate::session::rfc3339(&cached.expires_at).unwrap_or_default(),
        );
        set.refresh_token = Some(ZitadelRefreshToken::new(self.refresh_token.clone()));
        set.id_token =
            (!cached.id_token.is_empty()).then(|| ZitadelIdToken::new(cached.id_token.clone()));
        set.scopes = cached.scopes.clone().unwrap_or_default();
        Some(set)
    }
}

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "grant_test.rs"]
pub(crate) mod tests;
