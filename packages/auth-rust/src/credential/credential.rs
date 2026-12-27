use super::token::ZitadelSecret;
use crate::failure::Invalid as _;
use crate::failure::{Result, ZitadelAuthError};
use crate::identifier::{ZitadelClientId, ZitadelIssuer};
use crate::jose::{ZitadelJwt, ZitadelSigner};
use crate::port::{ZitadelClock, ZitadelRandom, ZitadelSystemClock, ZitadelSystemRandom};
use async_trait::async_trait;
use base64::Engine;
use serde_json::json;
use std::sync::Arc;
use url::Url;
use zeroize::Zeroizing;

/// A request to the token, revocation or introspection endpoint before it is sent.
#[derive(Clone)]
#[non_exhaustive]
pub struct ZitadelTokenRequest {
    /// The application.
    pub client_id: ZitadelClientId,
    /// The login server.
    pub issuer: ZitadelIssuer,
    /// Where the request goes.
    pub endpoint: Url,
    /// The headers.
    pub headers: http::HeaderMap,
    /// The form fields.
    pub form: Vec<(String, String)>,
}

impl std::fmt::Debug for ZitadelTokenRequest {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        f.debug_struct("ZitadelTokenRequest")
            .field("endpoint", &self.endpoint.as_str())
            .finish_non_exhaustive()
    }
}

/// Replaces a field of the form, so that no field is sent twice.
fn set(form: &mut Vec<(String, String)>, name: &str, value: String) {
    form.retain(|(n, _)| n != name);
    form.push((name.to_owned(), value));
}

/// Proves the identity of the application at the token endpoint.
#[async_trait]
pub trait ZitadelCredential: Send + Sync {
    /// Adds the proof to the request.
    async fn authenticate(&self, request: ZitadelTokenRequest) -> Result<ZitadelTokenRequest>;

    /// True for an application that proves nothing, which cannot act without a user.
    fn is_public(&self) -> bool {
        false
    }
}

#[async_trait]
impl<T: ZitadelCredential + ?Sized> ZitadelCredential for Arc<T> {
    async fn authenticate(&self, request: ZitadelTokenRequest) -> Result<ZitadelTokenRequest> {
        (**self).authenticate(request).await
    }
    fn is_public(&self) -> bool {
        (**self).is_public()
    }
}

/// An application without a secret.
#[derive(Debug, Clone, Copy, Default)]
pub struct ZitadelPublicCredential;

#[async_trait]
impl ZitadelCredential for ZitadelPublicCredential {
    fn is_public(&self) -> bool {
        true
    }

    async fn authenticate(&self, mut request: ZitadelTokenRequest) -> Result<ZitadelTokenRequest> {
        let id = request.client_id.to_string();
        set(&mut request.form, "client_id", id);
        Ok(request)
    }
}

/// A client secret, sent as HTTP Basic (RFC 6749 section 2.3.1).
#[derive(Debug, Clone)]
pub struct ZitadelSecretCredential {
    secret: ZitadelSecret,
    client_id: Option<ZitadelClientId>,
    in_body: bool,
}

impl ZitadelSecretCredential {
    /// Uses this secret.
    pub fn new(secret: ZitadelSecret) -> Self {
        Self {
            secret,
            client_id: None,
            in_body: false,
        }
    }

    /// Sends the secret in the body instead of the header (`client_secret_post`).
    #[must_use]
    pub fn in_body(mut self) -> Self {
        self.in_body = true;
        self
    }

    /// Proves this client instead of the one of the request.
    #[must_use]
    pub fn client_id(mut self, client_id: ZitadelClientId) -> Self {
        self.client_id = Some(client_id);
        self
    }
}

#[async_trait]
impl ZitadelCredential for ZitadelSecretCredential {
    async fn authenticate(&self, mut request: ZitadelTokenRequest) -> Result<ZitadelTokenRequest> {
        if self.secret.reveal().is_empty() {
            return Err(ZitadelAuthError::config_invalid("client_secret"));
        }
        let client_id = self.client_id.as_ref().unwrap_or(&request.client_id);
        if self.in_body {
            set(&mut request.form, "client_id", client_id.to_string());
            set(
                &mut request.form,
                "client_secret",
                self.secret.reveal().to_owned(),
            );
            return Ok(request);
        }
        let part = |v: &str| url::form_urlencoded::byte_serialize(v.as_bytes()).collect::<String>();
        let pair = Zeroizing::new(format!(
            "{}:{}",
            part(client_id.as_str()),
            part(&self.secret.0)
        ));
        let mut value = http::HeaderValue::from_str(&format!(
            "Basic {}",
            base64::engine::general_purpose::STANDARD.encode(pair.as_bytes())
        ))
        .invalid("header")?;
        value.set_sensitive(true);
        request.form.retain(|(name, _)| name != "client_id");
        request.headers.insert(http::header::AUTHORIZATION, value);
        Ok(request)
    }
}

/// A signed assertion instead of a secret (RFC 7523, `private_key_jwt`).
/// The only audience is the issuer (RFC 10070).
#[derive(Clone)]
pub struct ZitadelSignedCredential {
    signer: Arc<dyn ZitadelSigner>,
    clock: Arc<dyn ZitadelClock>,
    random: Arc<dyn ZitadelRandom>,
}

impl ZitadelSignedCredential {
    /// Signs with this signer.
    pub fn new(signer: impl ZitadelSigner + 'static) -> Self {
        Self {
            signer: Arc::new(signer),
            clock: Arc::new(ZitadelSystemClock),
            random: Arc::new(ZitadelSystemRandom),
        }
    }

    /// Another time, for tests.
    #[must_use]
    pub fn clock(mut self, clock: Arc<dyn ZitadelClock>) -> Self {
        self.clock = clock;
        self
    }

    /// Another source of random values.
    #[must_use]
    pub fn random(mut self, random: Arc<dyn ZitadelRandom>) -> Self {
        self.random = random;
        self
    }
}

/// The claims of an assertion that lives one minute.
pub(crate) fn assertion_claims(
    clock: &dyn ZitadelClock,
    random: &dyn ZitadelRandom,
    subject: &str,
    audience: &str,
) -> Result<serde_json::Value> {
    let now = crate::port::unix_seconds(clock.now());
    let mut id = [0; 32];
    random.fill(&mut id)?;
    Ok(json!({
        "iss": subject,
        "sub": subject,
        "aud": audience,
        "iat": now,
        "exp": now + 60,
        "jti": crate::jose::encode(&id),
    }))
}

#[async_trait]
impl ZitadelCredential for ZitadelSignedCredential {
    async fn authenticate(&self, mut request: ZitadelTokenRequest) -> Result<ZitadelTokenRequest> {
        let claims = assertion_claims(
            self.clock.as_ref(),
            self.random.as_ref(),
            request.client_id.as_str(),
            request.issuer.as_str(),
        )?;
        let assertion = ZitadelJwt::sign(
            self.signer.as_ref(),
            json!({"typ": "client-authentication+jwt"}),
            &claims,
        )
        .await?;
        let id = request.client_id.to_string();
        set(&mut request.form, "client_id", id);
        set(
            &mut request.form,
            "client_assertion_type",
            "urn:ietf:params:oauth:client-assertion-type:jwt-bearer".to_owned(),
        );
        set(&mut request.form, "client_assertion", assertion);
        Ok(request)
    }
}

#[cfg(test)]
#[path = "credential_test.rs"]
mod tests;
