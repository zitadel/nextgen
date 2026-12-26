//! How the MCP client gets a client ID at a login server.

use std::convert::Infallible;
use std::future::{Ready, ready};
use std::sync::Arc;
use std::task::{Context, Poll};
use std::time::Duration;

use async_trait::async_trait;
use bytes::Bytes;
use serde_json::{Value, json};
use url::Url;

use crate::credential::{ZitadelCredential, ZitadelPublicCredential, ZitadelSignedCredential};
use crate::failure::{Result, ZitadelAuthError};
use crate::identifier::{ZitadelClientId, ZitadelIssuer};
use crate::jose::ZitadelSigner;
use crate::metadata::ZitadelServerMetadata;
use crate::port::{ZitadelBody, ZitadelServices};

/// The client ID at one login server, with the way to prove it.
#[derive(Clone)]
pub struct ZitadelRegisteredClient {
    /// The client ID.
    pub client_id: ZitadelClientId,
    /// How the client proves itself at the token endpoint.
    pub credential: Arc<dyn ZitadelCredential>,
}

/// Gives a client ID for a login server.
#[async_trait]
pub trait ZitadelRegistration: Send + Sync {
    /// `None` when this way does not apply to the server.
    async fn client(
        &self,
        server: &ZitadelServerMetadata,
    ) -> Result<Option<ZitadelRegisteredClient>>;
}

/// A client ID that an administrator registered at one login server.
#[derive(Clone)]
pub struct ZitadelFixedRegistration {
    issuer: ZitadelIssuer,
    client: ZitadelRegisteredClient,
}

impl ZitadelFixedRegistration {
    /// A public client until [`credential`](Self::credential) says otherwise.
    #[must_use]
    pub fn new(issuer: ZitadelIssuer, client_id: ZitadelClientId) -> Self {
        Self {
            issuer,
            client: ZitadelRegisteredClient {
                client_id,
                credential: Arc::new(ZitadelPublicCredential),
            },
        }
    }

    /// The secret or key of the client ID.
    #[must_use]
    pub fn credential(mut self, credential: Arc<dyn ZitadelCredential>) -> Self {
        self.client.credential = credential;
        self
    }
}

#[async_trait]
impl ZitadelRegistration for ZitadelFixedRegistration {
    async fn client(
        &self,
        server: &ZitadelServerMetadata,
    ) -> Result<Option<ZitadelRegisteredClient>> {
        Ok((server.issuer == self.issuer.as_str()).then(|| self.client.clone()))
    }
}

/// What the client document says about the platform.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ZitadelClientInfo {
    /// The name.
    pub name: String,
    /// The callback addresses.
    pub redirect_urls: Vec<Url>,
}

impl ZitadelClientInfo {
    /// A name and its callback addresses.
    #[must_use]
    pub fn new(name: impl Into<String>, redirect_urls: impl IntoIterator<Item = Url>) -> Self {
        Self {
            name: name.into(),
            redirect_urls: redirect_urls.into_iter().collect(),
        }
    }
}

/// A Client ID Metadata Document. Its address is the client ID, and it serves itself.
#[derive(Clone)]
pub struct ZitadelClientDocument {
    client: ZitadelRegisteredClient,
    document: Value,
    cache: Duration,
}

impl ZitadelClientDocument {
    /// The address must use `https` and have a path.
    ///
    /// # Errors
    /// `config_invalid` for another address, an empty name or no callback address.
    pub fn new(url: Url, info: ZitadelClientInfo) -> Result<Self> {
        let invalid = || ZitadelAuthError::config_invalid("client_document");
        let dotted = url
            .as_str()
            .split(['?', '#'])
            .next()
            .unwrap_or_default()
            .split('/')
            .any(|s| matches!(s, "." | ".."));
        if url.scheme() != "https"
            || url.path() == "/"
            || url.fragment().is_some()
            || !url.username().is_empty()
            || url.password().is_some()
            || dotted
            || info.name.is_empty()
            || info.redirect_urls.is_empty()
        {
            return Err(invalid());
        }
        let address = String::from(url);
        Ok(Self {
            client: ZitadelRegisteredClient {
                client_id: address.parse().map_err(|_| invalid())?,
                credential: Arc::new(ZitadelPublicCredential),
            },
            document: json!({
                "client_id": address,
                "client_name": Value::String(info.name),
                "redirect_uris": Value::Array(
                    info.redirect_urls
                        .into_iter()
                        .map(|u| Value::String(u.into()))
                        .collect()
                ),
                "grant_types": ["authorization_code", "refresh_token"],
                "response_types": ["code"],
                "token_endpoint_auth_method": "none",
            }),
            cache: Duration::from_hours(1),
        })
    }

    /// Lists the public key in the document, and the platform proves itself with
    /// `private_key_jwt`.
    #[must_use]
    pub fn signer(
        mut self,
        signer: impl ZitadelSigner + 'static,
        services: ZitadelServices,
    ) -> Self {
        if let Some(document) = self.document.as_object_mut() {
            document.insert(
                "token_endpoint_auth_method".into(),
                "private_key_jwt".into(),
            );
            document.insert(
                "jwks".into(),
                json!({"keys": [signer.public_key().to_jwk()]}),
            );
        }
        self.client.credential = Arc::new(
            ZitadelSignedCredential::new(signer)
                .clock(services.clock)
                .random(services.random),
        );
        self
    }

    /// How long login servers keep the document. Default one hour.
    #[must_use]
    pub fn cache_for(mut self, life: Duration) -> Self {
        self.cache = life;
        self
    }

    /// The answer to a request for the document.
    #[must_use]
    pub fn response(&self, method: &http::Method) -> http::Response<ZitadelBody> {
        if !matches!(*method, http::Method::GET | http::Method::HEAD) {
            let mut refused = http::Response::new(ZitadelBody::empty());
            *refused.status_mut() = http::StatusCode::METHOD_NOT_ALLOWED;
            refused.headers_mut().insert(
                http::header::ALLOW,
                http::HeaderValue::from_static("GET, HEAD"),
            );
            return refused;
        }
        let mut response =
            http::Response::new(ZitadelBody::from(Bytes::from(self.document.to_string())));
        let headers = response.headers_mut();
        headers.insert(
            http::header::CONTENT_TYPE,
            http::HeaderValue::from_static("application/json"),
        );
        if let Ok(value) = format!("public, max-age={}", self.cache.as_secs()).parse() {
            headers.insert(http::header::CACHE_CONTROL, value);
        }
        response
    }
}

impl<B> tower_service::Service<http::Request<B>> for ZitadelClientDocument {
    type Response = http::Response<ZitadelBody>;
    type Error = Infallible;
    type Future = Ready<std::result::Result<Self::Response, Infallible>>;

    fn poll_ready(&mut self, _: &mut Context<'_>) -> Poll<std::result::Result<(), Infallible>> {
        Poll::Ready(Ok(()))
    }

    fn call(&mut self, request: http::Request<B>) -> Self::Future {
        ready(Ok(self.response(request.method())))
    }
}

#[async_trait]
impl ZitadelRegistration for ZitadelClientDocument {
    async fn client(
        &self,
        server: &ZitadelServerMetadata,
    ) -> Result<Option<ZitadelRegisteredClient>> {
        Ok(server
            .client_id_metadata_document_supported
            .then(|| self.client.clone()))
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn info() -> ZitadelClientInfo {
        ZitadelClientInfo::new("agent", [Url::parse("https://a.test/callback").unwrap()])
    }

    #[test]
    fn only_an_https_address_with_a_path_is_a_client_id() {
        for bad in [
            "http://a.test/c.json",
            "https://a.test/",
            "https://a.test",
            "https://u@a.test/c.json",
            "https://a.test/c.json#f",
        ] {
            assert!(
                ZitadelClientDocument::new(Url::parse(bad).unwrap(), info()).is_err(),
                "{bad}"
            );
        }
        let ok = Url::parse("https://a.test/oauth/client.json").unwrap();
        let document = ZitadelClientDocument::new(ok, info()).unwrap();
        assert_eq!(
            document.document["client_id"],
            "https://a.test/oauth/client.json"
        );
    }
}
