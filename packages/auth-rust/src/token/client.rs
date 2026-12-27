use super::token::ZitadelTokenSource;
use crate::failure::Result;
use crate::identifier::ZitadelResourceUrl;
use crate::port::ZitadelHttpClient;
use crate::proof::ZitadelProofSender;
use async_trait::async_trait;
use bytes::Bytes;
use std::sync::Arc;

/// Sends requests with a token in the `Authorization` header.
#[derive(Clone)]
pub struct ZitadelAuthorizedClient<C> {
    inner: C,
    source: Arc<dyn ZitadelTokenSource>,
    origin: url::Origin,
    proof: Option<Arc<dyn ZitadelProofSender>>,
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
            origin: url::Url::parse(api.as_str())?.origin(),
            proof: None,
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
        let target = url::Url::parse(&request.uri().to_string())?;
        if target.origin() == self.origin {
            let token = self.source.token().await?;
            let mut value = http::HeaderValue::from_str(&format!("Bearer {}", token.reveal()))?;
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

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "client_test.rs"]
mod tests;
