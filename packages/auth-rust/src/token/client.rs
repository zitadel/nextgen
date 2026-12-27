use super::token::ZitadelTokenSource;
use crate::credential::ZitadelAccessToken;
use crate::failure::Invalid as _;
use crate::failure::{Result, ZitadelChallenge};
use crate::identifier::ZitadelResourceUrl;
use crate::port::ZitadelHttpClient;
use crate::proof::{ZitadelDPoPSender, ZitadelProofSender};
use async_trait::async_trait;
use bytes::Bytes;
use std::sync::{Arc, Mutex, PoisonError};

/// Sends requests with a token in the `Authorization` header. A token that is bound to a key
/// goes with the scheme `DPoP` and a proof (RFC 9449).
#[derive(Clone)]
pub struct ZitadelAuthorizedClient<C> {
    inner: C,
    source: Arc<dyn ZitadelTokenSource>,
    origin: url::Origin,
    proof: Option<Arc<dyn ZitadelProofSender>>,
    /// The last `DPoP-Nonce` of the API.
    nonce: Arc<Mutex<Option<String>>>,
}

impl<C: ZitadelHttpClient> ZitadelAuthorizedClient<C> {
    /// The token goes only to the origin of `api`.
    pub fn new(
        inner: C,
        source: impl ZitadelTokenSource + 'static,
        api: &ZitadelResourceUrl,
    ) -> Result<Self> {
        Ok(Self {
            inner,
            source: Arc::new(source),
            origin: url::Url::parse(api.as_str()).invalid("url")?.origin(),
            proof: None,
            nonce: Arc::default(),
        })
    }

    /// Adds a proof to each request to the API, such as an HTTP signature.
    #[must_use]
    pub fn proof(mut self, sender: impl ZitadelProofSender + 'static) -> Self {
        self.proof = Some(Arc::new(sender));
        self
    }
}

#[async_trait]
impl<C: ZitadelHttpClient> ZitadelHttpClient for ZitadelAuthorizedClient<C> {
    async fn send(&self, mut request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        let target = url::Url::parse(&request.uri().to_string()).invalid("url")?;
        if target.origin() == self.origin {
            let token = self.source.token().await?;
            let dpop = match &self.proof {
                Some(proof) => proof.dpop().cloned(),
                None => self.source.dpop(),
            };
            if let Some(sender) = dpop {
                return proven(&self.inner, &sender, &self.nonce, request, &token).await;
            }
            let mut value = http::HeaderValue::from_str(&format!("Bearer {}", token.reveal()))
                .invalid("header")?;
            value.set_sensitive(true);
            request
                .headers_mut()
                .insert(http::header::AUTHORIZATION, value);
            if let Some(proof) = &self.proof {
                request = proof.prove(request, Some(&token), None).await?;
            }
        }
        self.inner.send(request).await
    }
}

/// The nonce to use now, after the new one of an answer is kept.
fn keep(nonce: &Mutex<Option<String>>, next: Option<&str>) -> Option<String> {
    let mut kept = nonce.lock().unwrap_or_else(PoisonError::into_inner);
    if let Some(next) = next.filter(|n| !n.is_empty()) {
        *kept = Some(next.to_owned());
    }
    kept.clone()
}

/// Sends a request with a DPoP proof, and once more when the API asks for its nonce.
pub(crate) async fn proven<C: ZitadelHttpClient + ?Sized>(
    inner: &C,
    sender: &ZitadelDPoPSender,
    nonce: &Mutex<Option<String>>,
    request: http::Request<Bytes>,
    token: &ZitadelAccessToken,
) -> Result<http::Response<Bytes>> {
    let first = sender
        .prove(request.clone(), Some(token), keep(nonce, None).as_deref())
        .await?;
    let response = inner.send(first).await?;
    let named = response.headers().get("dpop-nonce");
    let next = keep(nonce, named.and_then(|v| v.to_str().ok()));
    let asked = response.status() == http::StatusCode::UNAUTHORIZED
        && named.is_some()
        && response
            .headers()
            .get_all(http::header::WWW_AUTHENTICATE)
            .iter()
            .filter_map(|v| ZitadelChallenge::parse(v.to_str().ok()))
            .any(|c| c.parameter("error") == Some("use_dpop_nonce"));
    if !asked {
        return Ok(response);
    }
    let again = sender.prove(request, Some(token), next.as_deref()).await?;
    let response = inner.send(again).await?;
    let named = response.headers().get("dpop-nonce");
    keep(nonce, named.and_then(|v| v.to_str().ok()));
    Ok(response)
}

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "client_test.rs"]
mod tests;
