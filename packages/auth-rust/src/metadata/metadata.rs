use crate::failure::Invalid as _;
use crate::failure::{Result, ZitadelAuthError};
use crate::identifier::{ZitadelIssuer, secure_url};
use crate::port::ZitadelServices;
use crate::telemetry::{self, Operation};
use bytes::Bytes;
use std::sync::Arc;
use std::time::Duration;
use url::Url;

/// The metadata of a login server (RFC 8414, OpenID Connect Discovery).
#[derive(Debug, Clone, serde::Serialize, serde::Deserialize)]
#[non_exhaustive]
pub struct ZitadelServerMetadata {
    /// The issuer, equal to the configured text.
    pub issuer: String,
    /// The token endpoint.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub token_endpoint: Option<Url>,
    /// The signing keys.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub jwks_uri: Option<Url>,
    /// The login page.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub authorization_endpoint: Option<Url>,
    /// Logout.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub end_session_endpoint: Option<Url>,
    /// Token check.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub introspection_endpoint: Option<Url>,
    /// Token cancellation.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub revocation_endpoint: Option<Url>,
    /// True when each login answer names the issuer (RFC 9207).
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub authorization_response_iss_parameter_supported: bool,
    /// True when a client ID can be the address of a metadata document.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub client_id_metadata_document_supported: bool,
    /// The scopes that the server names.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub scopes_supported: Vec<String>,
    /// The PKCE methods that the server names.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub code_challenge_methods_supported: Vec<String>,
    /// The algorithms of DPoP proofs that the server names (RFC 9449).
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub dpop_signing_alg_values_supported: Vec<String>,
    /// How a client can prove itself at the token endpoint.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub token_endpoint_auth_methods_supported: Vec<String>,
}

fn require(value: Option<&Url>) -> Result<&Url> {
    value.ok_or_else(|| ZitadelAuthError::server_refused(None, None))
}

impl ZitadelServerMetadata {
    /// Metadata given by hand.
    pub fn new(issuer: &ZitadelIssuer, token_endpoint: Url, jwks_uri: Url) -> Self {
        Self {
            issuer: issuer.to_string(),
            token_endpoint: Some(token_endpoint),
            jwks_uri: Some(jwks_uri),
            authorization_endpoint: None,
            end_session_endpoint: None,
            introspection_endpoint: None,
            revocation_endpoint: None,
            authorization_response_iss_parameter_supported: false,
            client_id_metadata_document_supported: false,
            scopes_supported: Vec::new(),
            token_endpoint_auth_methods_supported: Vec::new(),
            code_challenge_methods_supported: Vec::new(),
            dpop_signing_alg_values_supported: Vec::new(),
        }
    }

    pub(crate) fn token_endpoint(&self) -> Result<&Url> {
        require(self.token_endpoint.as_ref())
    }

    pub(crate) fn authorization_endpoint(&self) -> Result<&Url> {
        require(self.authorization_endpoint.as_ref())
    }

    pub(crate) fn introspection_endpoint(&self) -> Result<&Url> {
        require(self.introspection_endpoint.as_ref())
    }

    /// The issuer must match, and every address must be secure.
    pub(crate) fn check(&self, issuer: &ZitadelIssuer) -> Result<()> {
        if self.issuer != issuer.as_str() {
            if issuer.as_str().ends_with('/') {
                return Err(ZitadelAuthError::config_invalid("issuer"));
            }
            return Err(ZitadelAuthError::IssuerMismatch);
        }
        let addresses = [
            &self.token_endpoint,
            &self.jwks_uri,
            &self.authorization_endpoint,
            &self.end_session_endpoint,
            &self.introspection_endpoint,
            &self.revocation_endpoint,
        ];
        for url in addresses.into_iter().flatten() {
            secure_url(url.as_str(), "server_metadata")
                .map_err(|_| ZitadelAuthError::server_refused(None, None))?;
        }
        Ok(())
    }
}

#[derive(serde::Serialize, serde::Deserialize)]
struct Cached {
    until: u64,
    document: ZitadelServerMetadata,
}

/// Finds and keeps the metadata of one issuer.
#[derive(Clone)]
pub struct ZitadelDiscovery {
    issuer: ZitadelIssuer,
    services: ZitadelServices,
    given: Option<Arc<ZitadelServerMetadata>>,
    fetching: Arc<tokio::sync::Mutex<()>>,
}

impl ZitadelDiscovery {
    pub(crate) fn issuer(&self) -> &ZitadelIssuer {
        &self.issuer
    }

    /// How long the document is used when the server says nothing.
    const DEFAULT_LIFE: u64 = 60 * 60;
    /// How long after its fetch an old document stays usable while the server is unreachable.
    const KEEP: Duration = Duration::from_hours(24);
    /// The time between two tries to refresh an old document.
    const RETRY: Duration = Duration::from_secs(30);

    /// Discovery from the issuer.
    pub fn new(issuer: ZitadelIssuer, services: ZitadelServices) -> Self {
        Self {
            issuer,
            services,
            given: None,
            fetching: Arc::default(),
        }
    }

    /// Uses metadata given by hand, and never fetches.
    pub fn given(
        issuer: ZitadelIssuer,
        services: ZitadelServices,
        metadata: ZitadelServerMetadata,
    ) -> Result<Self> {
        metadata
            .check(&issuer)
            .map_err(|_| ZitadelAuthError::config_invalid("server_metadata"))?;
        let mut discovery = Self::new(issuer, services);
        discovery.given = Some(Arc::new(metadata));
        Ok(discovery)
    }

    /// The metadata. While the server fails for a short time, the old copy is used for 24
    /// hours at most, and the server is asked again after 30 seconds. An invalid answer is
    /// an error.
    pub async fn metadata(&self) -> Result<Arc<ZitadelServerMetadata>> {
        if let Some(given) = &self.given {
            return Ok(Arc::clone(given));
        }
        let key = format!("zitadel:metadata:{}", self.issuer);
        let Some(old) = self.cached(&key).await else {
            let _one = self.fetching.lock().await;
            return match self.cached(&key).await {
                Some(found) if found.until > self.services.unix_now() => {
                    Ok(Arc::new(found.document))
                }
                _ => self.refresh(&key).await,
            };
        };
        if old.until > self.services.unix_now() {
            return Ok(Arc::new(old.document));
        }
        let gate = format!("zitadel:metadata-retry:{}", self.issuer);
        let added = self.services.cache.add_if_absent(&gate, Self::RETRY).await;
        if !added.unwrap_or(true) {
            return Ok(Arc::new(old.document));
        }
        match self.refresh(&key).await {
            Ok(document) => Ok(document),
            Err(error) if error.is_temporary() => Ok(Arc::new(old.document)),
            Err(error) => {
                let empty = Bytes::from_static(b"{}");
                self.put(&key, empty, Duration::from_secs(1)).await;
                Err(error)
            }
        }
    }

    /// A cache that fails, or an entry that is not valid, holds nothing.
    async fn cached(&self, key: &str) -> Option<Cached> {
        let bytes = self.services.cache.get(key).await.ok().flatten()?;
        serde_json::from_slice::<Cached>(&bytes)
            .ok()
            .filter(|cached| cached.document.check(&self.issuer).is_ok())
    }

    /// A cache that fails takes nothing.
    async fn put(&self, key: &str, value: Bytes, life: Duration) {
        if let Err(error) = self.services.cache.put(key, value, life).await {
            tracing::warn!(code = %error.code(), "the metadata was not cached");
        }
    }

    async fn refresh(&self, key: &str) -> Result<Arc<ZitadelServerMetadata>> {
        let (document, life) = self.fetch().await?;
        let value = Cached {
            until: self.services.unix_now() + life,
            document: document.clone(),
        };
        let bytes = serde_json::to_vec(&value).unwrap_or_default();
        self.put(key, bytes.into(), Self::KEEP).await;
        Ok(Arc::new(document))
    }

    async fn get(&self, url: &str) -> Result<http::Response<Bytes>> {
        let request = http::Request::get(url)
            .header(http::header::ACCEPT, "application/json")
            .body(Bytes::new())
            .invalid("http")?;
        self.services.send(request).await
    }

    async fn fetch(&self) -> Result<(ZitadelServerMetadata, u64)> {
        let operation = Operation::new(
            telemetry::SPAN_METADATA_FETCH,
            telemetry::span!(telemetry::SPAN_METADATA_FETCH, http.response.status_code),
        );
        operation.server(self.issuer.as_str());
        let result = operation.run(self.read()).await;
        operation.end(&result);
        result
    }

    pub(crate) async fn read(&self) -> Result<(ZitadelServerMetadata, u64)> {
        let issuer = self.issuer.as_str();
        let base = issuer.strip_suffix('/').unwrap_or(issuer);
        let mut response = self
            .get(&format!("{base}/.well-known/openid-configuration"))
            .await?;
        // Only an outage ends here: another refusal can mean that the server has the other one.
        let status = response.status();
        if !status.is_success()
            && !status.is_server_error()
            && status != http::StatusCode::TOO_MANY_REQUESTS
        {
            // RFC 8414 section 3.1 puts the path of the issuer after the well-known part.
            let url = Url::parse(issuer).invalid("url")?;
            let path = url.path().trim_end_matches('/');
            let origin = url.origin().ascii_serialization();
            response = self
                .get(&format!(
                    "{origin}/.well-known/oauth-authorization-server{path}"
                ))
                .await?;
        }
        let status = response.status();
        tracing::Span::current().record(telemetry::ATTRIBUTE_STATUS_CODE, status.as_u16());
        if status.is_server_error() || status == http::StatusCode::TOO_MANY_REQUESTS {
            return Err(ZitadelAuthError::unavailable());
        }
        if !status.is_success() {
            return Err(ZitadelAuthError::server_refused(None, None));
        }
        let document: ZitadelServerMetadata = serde_json::from_slice(response.body())
            .map_err(|_| ZitadelAuthError::server_refused(None, None))?;
        document.check(&self.issuer)?;
        let life = response
            .headers()
            .get(http::header::CACHE_CONTROL)
            .and_then(|v| v.to_str().ok())
            .and_then(|v| v.split(',').find_map(|d| d.trim().strip_prefix("max-age=")))
            .and_then(|v| v.parse().ok())
            .unwrap_or(Self::DEFAULT_LIFE);
        Ok((document, life))
    }
}

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "metadata_test.rs"]
mod tests;
