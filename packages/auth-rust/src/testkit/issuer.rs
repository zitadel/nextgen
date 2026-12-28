use super::fakes::{ZitadelFakeUser, ZitadelFixedClock, ec_signer, lock};
use crate::failure::Invalid as _;
use crate::failure::{Result, ZitadelAuthError};
use crate::jose::{ZitadelJwt, ZitadelPemSigner, ZitadelSigner};
use crate::port::{ZitadelClock, ZitadelHttpClient};
use async_trait::async_trait;
use bytes::Bytes;
use serde_json::{Value, json};
#[cfg(feature = "tokio")]
use std::collections::HashMap;
use std::sync::{Arc, Mutex};
use url::Url;

#[derive(Default)]
struct IssuerState {
    user: Option<ZitadelFakeUser>,
    codes: HashMap<String, (String, String)>,
    refresh_tokens: HashMap<String, ZitadelFakeUser>,
    revoked: Vec<String>,
    counter: u64,
    calls: Vec<String>,
}

/// A login server in memory. It is an HTTP client, so the library talks to it without a network.
#[derive(Clone)]
pub struct ZitadelFakeIssuer {
    issuer: Url,
    clock: ZitadelFixedClock,
    pub(crate) signer: Arc<ZitadelPemSigner>,
    state: Arc<Mutex<IssuerState>>,
}

impl ZitadelFakeIssuer {
    /// The address of the fake.
    pub const ISSUER: &'static str = "https://issuer.test";

    /// A fake whose time is `clock`.
    pub fn new(clock: ZitadelFixedClock) -> Self {
        Self {
            issuer: Url::parse(Self::ISSUER).expect("a constant address"),
            clock,
            signer: Arc::new(ec_signer()),
            state: Arc::default(),
        }
    }

    /// The user that the next login signs in.
    pub fn sign_in(&self, user: ZitadelFakeUser) {
        lock(&self.state).user = Some(user);
    }

    /// Takes the address of a login page, and returns the query of the answer.
    pub fn authorize(&self, login_page: &str) -> String {
        let url = Url::parse(login_page).expect("a login address");
        let query: HashMap<_, _> = url.query_pairs().into_owned().collect();
        let get = |name: &str| query.get(name).cloned().unwrap_or_default();
        let mut state = lock(&self.state);
        state.counter += 1;
        let code = format!("code-{}", state.counter);
        state
            .codes
            .insert(code.clone(), (get("nonce"), get("code_challenge")));
        url::form_urlencoded::Serializer::new(String::new())
            .append_pair("code", &code)
            .append_pair("state", &get("state"))
            .append_pair("iss", Self::ISSUER)
            .finish()
    }

    /// The paths of the calls so far.
    pub fn calls(&self) -> Vec<String> {
        lock(&self.state).calls.clone()
    }

    /// The revoked tokens.
    pub fn revoked(&self) -> Vec<String> {
        lock(&self.state).revoked.clone()
    }

    /// Signs any claims with the key of the fake.
    pub async fn sign(&self, token_type: &str, claims: &Value) -> String {
        ZitadelJwt::sign(self.signer.as_ref(), json!({"typ": token_type}), claims)
            .await
            .expect("the fake signs")
    }

    /// A signed access token of the user for this audience, valid for `life` seconds.
    pub async fn access_token(&self, user: &ZitadelFakeUser, audience: &str, life: u64) -> String {
        self.sign("at+jwt", &self.claims(user, audience, life))
            .await
    }

    /// A signed access token of a service account for this audience, valid for one hour.
    pub async fn service_token(&self, client_id: &str, audience: &str) -> String {
        let now = crate::port::unix_seconds(self.clock.now());
        let claims = json!({"iss": Self::ISSUER, "aud": [audience], "sub": client_id,
            "client_id": client_id, "iat": now, "exp": now + 3600, "jti": self.next_id()});
        self.sign("at+jwt", &claims).await
    }

    /// A back-channel logout token for a user, a session of this server, or both.
    pub async fn logout_token(&self, user_id: Option<&str>, sid: Option<&str>) -> String {
        let now = crate::port::unix_seconds(self.clock.now());
        let mut claims = json!({"iss": Self::ISSUER, "aud": ["client"], "iat": now,
            "exp": now + 60, "jti": self.next_id(),
            "events": {"http://schemas.openid.net/event/backchannel-logout": {}}});
        if let Some(user_id) = user_id {
            claims["sub"] = json!(user_id);
        }
        if let Some(sid) = sid {
            claims["sid"] = json!(sid);
        }
        self.sign("logout+jwt", &claims).await
    }

    fn next_id(&self) -> String {
        let mut state = lock(&self.state);
        state.counter += 1;
        format!("id-{}", state.counter)
    }

    fn claims(&self, user: &ZitadelFakeUser, audience: &str, life: u64) -> Value {
        let now = crate::port::unix_seconds(self.clock.now());
        let mut claims = Value::Object(user.claims.clone());
        claims["iss"] = json!(Self::ISSUER);
        claims["aud"] = json!(audience);
        claims["iat"] = json!(now);
        if claims.get("auth_time").is_none() {
            claims["auth_time"] = json!(now);
        }
        claims["exp"] = json!(now + life);
        claims["client_id"] = json!("client");
        claims["jti"] = json!(format!("{}-{now}", claims["sub"]));
        claims
    }

    async fn tokens(&self, form: &HashMap<String, String>) -> (u16, Value) {
        let get = |name: &str| form.get(name).cloned().unwrap_or_default();
        let (user, nonce) = {
            let mut state = lock(&self.state);
            match get("grant_type").as_str() {
                "authorization_code" => {
                    let challenge =
                        crate::jose::encode(&crate::jose::sha256(get("code_verifier").as_bytes()));
                    match state.codes.remove(&get("code")) {
                        Some((nonce, expected)) if expected == challenge => {
                            (state.user.clone(), Some(nonce))
                        }
                        _ => return (400, json!({"error": "invalid_grant"})),
                    }
                }
                "refresh_token" => match state.refresh_tokens.remove(&get("refresh_token")) {
                    Some(user) => (Some(user), None),
                    // ZITADEL v4 answers a second use with invalid_request.
                    None => return (400, json!({"error": "invalid_request"})),
                },
                _ => (Some(ZitadelFakeUser::new("service")), None),
            }
        };
        let Some(user) = user else {
            return (400, json!({"error": "invalid_grant"}));
        };
        let refresh_token = {
            let mut state = lock(&self.state);
            state.counter += 1;
            let token = format!("refresh-{}", state.counter);
            state.refresh_tokens.insert(token.clone(), user.clone());
            token
        };
        let audience = form.get("resource").map_or("client", String::as_str);
        let mut access_claims = self.claims(&user, audience, 3600);
        access_claims["jti"] = json!(refresh_token);
        let access_token = self.sign("at+jwt", &access_claims).await;
        let mut id_claims = self.claims(&user, "client", 3600);
        id_claims["sid"] = json!(format!(
            "sid-{}",
            id_claims["sub"].as_str().unwrap_or_default()
        ));
        if let Some(nonce) = nonce {
            id_claims["nonce"] = json!(nonce);
        }
        let id_token = self.sign("JWT", &id_claims).await;
        (
            200,
            json!({
                "access_token": access_token,
                "token_type": "Bearer",
                "expires_in": 3600,
                "refresh_token": refresh_token,
                "id_token": id_token,
            }),
        )
    }

    #[allow(clippy::unused_self)]
    fn metadata(&self) -> Value {
        let at = |path: &str| format!("{}{path}", Self::ISSUER);
        json!({
            "issuer": Self::ISSUER,
            "authorization_endpoint": at("/authorize"),
            "token_endpoint": at("/token"),
            "jwks_uri": at("/keys"),
            "end_session_endpoint": at("/logout"),
            "revocation_endpoint": at("/revoke"),
            "introspection_endpoint": at("/introspect"),
            "authorization_response_iss_parameter_supported": true,
            "code_challenge_methods_supported": ["S256"],
        })
    }
}

#[async_trait]
impl ZitadelHttpClient for ZitadelFakeIssuer {
    async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        let path = request.uri().path().to_owned();
        let form: HashMap<String, String> = url::form_urlencoded::parse(request.body())
            .into_owned()
            .collect();
        lock(&self.state).calls.push(path.clone());
        if request.uri().host() != self.issuer.host_str() {
            return Err(ZitadelAuthError::unavailable());
        }
        let (status, body) = match path.as_str() {
            "/.well-known/openid-configuration" => (200, self.metadata()),
            "/keys" => (200, json!({"keys": [self.signer.public_key().to_jwk()]})),
            "/token" => self.tokens(&form).await,
            "/revoke" => {
                let token = form.get("token").cloned().unwrap_or_default();
                let mut state = lock(&self.state);
                state.refresh_tokens.remove(&token);
                state.revoked.push(token);
                (200, json!({}))
            }
            "/introspect" => {
                let token = form.get("token").cloned().unwrap_or_default();
                let claims = ZitadelJwt::parse(&token).ok().and_then(|jwt| {
                    jwt.verify(
                        self.signer.public_key(),
                        &crate::jose::ZitadelStandardAlgorithms::all(),
                    )
                    .ok()
                    .cloned()
                });
                match claims {
                    Some(claims) if !lock(&self.state).revoked.contains(&token) => {
                        let mut body = Value::Object(claims.as_map().clone());
                        body["active"] = json!(true);
                        (200, body)
                    }
                    _ => (200, json!({"active": false})),
                }
            }
            _ => (404, json!({})),
        };
        Ok(http::Response::builder()
            .status(status)
            .header(http::header::CONTENT_TYPE, "application/json")
            .body(Bytes::from(body.to_string()))
            .invalid("http")?)
    }
}

#[cfg(test)]
#[path = "issuer_test.rs"]
mod tests;
