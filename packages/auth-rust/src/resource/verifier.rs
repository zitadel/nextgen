use crate::credential::ZitadelAccessToken;
use crate::dialect::{
    ZitadelDialect, ZitadelExpectation, ZitadelPrincipal, ZitadelPrincipalKind,
    ZitadelTokenVerifier,
};
use crate::failure::{Result, ZitadelAuthError};
use crate::grant::ZitadelTokenClient;
use crate::identifier::{ZitadelAudience, ZitadelIssuer};
use crate::jose::{ZitadelAlgorithm, ZitadelClaims, ZitadelJwt, ZitadelKeySet};
use crate::metadata::ZitadelDiscovery;
use crate::port::ZitadelServices;
use crate::telemetry::{self, Operation};
use async_trait::async_trait;
use serde_json::{Value, json};
use std::collections::HashMap;
use std::sync::{Arc, Mutex, PoisonError};
use std::time::Duration;

/// Checks signed access tokens without a call to the server.
#[derive(Clone)]
pub struct ZitadelLocalVerifier {
    keys: Arc<tokio::sync::OnceCell<ZitadelKeySet>>,
    discovery: ZitadelDiscovery,
    /// The keys of other issuers. Without it, every issuer is read with the keys above.
    others: Option<OtherIssuers>,
    algorithms: Vec<Arc<dyn ZitadelAlgorithm>>,
    dialect: Arc<dyn ZitadelDialect>,
    services: ZitadelServices,
    leeway: u64,
}

type OtherIssuers = Arc<Mutex<HashMap<ZitadelIssuer, Arc<OtherIssuer>>>>;

/// An issuer that a resource names, with keys from its own metadata.
struct OtherIssuer {
    discovery: ZitadelDiscovery,
    keys: tokio::sync::OnceCell<ZitadelKeySet>,
}

impl ZitadelLocalVerifier {
    /// Reads the keys at `jwks_uri` on the first use.
    pub fn new(
        discovery: ZitadelDiscovery,
        algorithms: Vec<Arc<dyn ZitadelAlgorithm>>,
        dialect: Arc<dyn ZitadelDialect>,
        services: ZitadelServices,
        leeway: u64,
    ) -> Self {
        Self {
            keys: Arc::default(),
            discovery,
            others: None,
            algorithms,
            dialect,
            services,
            leeway,
        }
    }

    /// Shares the keys with the other parts of one application.
    pub(crate) fn with_keys(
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
            others: Some(Arc::default()),
            algorithms,
            dialect,
            services,
            leeway,
        }
    }
}

pub(super) fn audiences(want: &ZitadelExpectation) -> Vec<&str> {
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
    fn other(&self, issuer: &ZitadelIssuer) -> Option<Arc<OtherIssuer>> {
        let others = self.others.as_ref()?;
        if issuer == self.discovery.issuer() {
            return None;
        }
        let mut others = others.lock().unwrap_or_else(PoisonError::into_inner);
        let other = others.entry(issuer.clone()).or_insert_with(|| {
            Arc::new(OtherIssuer {
                discovery: ZitadelDiscovery::new(issuer.clone(), self.services.clone()),
                keys: tokio::sync::OnceCell::new(),
            })
        });
        Some(Arc::clone(other))
    }

    async fn checked(
        &self,
        token: &ZitadelAccessToken,
        want: &ZitadelExpectation,
    ) -> Result<ZitadelPrincipal> {
        let jwt = ZitadelJwt::parse(token.reveal())?;
        if !access_type(&jwt, want.token_type.as_deref()) {
            return Err(ZitadelAuthError::token_invalid("typ"));
        }
        jwt.accepted(&self.algorithms)?;
        let other = self.other(&want.issuer);
        let (discovery, cell) = match &other {
            Some(other) => (&other.discovery, &other.keys),
            None => (&self.discovery, &*self.keys),
        };
        let keys = cell
            .get_or_try_init(|| async {
                let metadata = discovery.metadata().await?;
                let url = metadata
                    .jwks_uri
                    .clone()
                    .ok_or_else(|| ZitadelAuthError::server_refused(None, None))?;
                Ok::<_, ZitadelAuthError>(ZitadelKeySet::remote(url, self.services.clone()))
            })
            .await?;
        let key = keys
            .matching(jwt.header("kid"), jwt.header("alg").unwrap_or_default())
            .await?;
        let claims = jwt.verify_any(&key, &self.algorithms)?;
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
pub(super) fn access_type(token: &ZitadelJwt, want: Option<&str>) -> bool {
    let typ = match token.header_value("typ") {
        None | Some(Value::Null) => "",
        Some(Value::String(typ)) => typ,
        Some(_) => return false,
    };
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
        && claims.get("jti").is_some_and(Value::is_string)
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
        // A failing cache only costs another call.
        if !self.cache_for.is_zero()
            && let Ok(Some(cached)) = self.services.cache.get(&key).await
            && let Ok(body) = serde_json::from_slice(&cached)
        {
            return Ok(body);
        }
        let body = self.client.introspect(token.reveal()).await?;
        if !self.cache_for.is_zero() && body.get("active") == Some(&json!(true)) {
            let bytes = serde_json::to_vec(&body).unwrap_or_default();
            let put = self.services.cache.put(&key, bytes.into(), self.cache_for);
            if let Err(error) = put.await {
                tracing::warn!(code = %error.code(), "the answer about a token was not cached");
            }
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
        // A login server can report a refresh token as active. It gives no access to an API.
        if body
            .get("token_type")
            .and_then(Value::as_str)
            .is_some_and(|t| t.eq_ignore_ascii_case("refresh_token"))
        {
            return Err(ZitadelAuthError::token_invalid("refresh token"));
        }
        let claims = ZitadelClaims::from(body);
        // The answer must name its issuer, as a signed token does.
        if claims.string("iss") != Some(want.issuer.as_str()) {
            return Err(ZitadelAuthError::token_invalid("issuer"));
        }
        let accepted = audiences(want);
        if !claims.strings("aud").iter().any(|a| accepted.contains(a)) {
            return Err(ZitadelAuthError::token_invalid("audience"));
        }
        claims.check_time(self.services.unix_now(), self.leeway)?;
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
            Some(remote)
                if token.reveal().split('.').count() != 3
                    && want.issuer == *self.local.discovery.issuer() =>
            {
                remote.verify(token, want).await
            }
            _ => self.local.verify(token, want).await,
        }
    }
}

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "verifier_test.rs"]
mod tests;
