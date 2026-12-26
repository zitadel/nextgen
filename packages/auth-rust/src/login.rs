//! Login with the authorization code and PKCE.

use std::collections::{BTreeMap, HashMap};
use std::sync::Arc;
use std::time::Duration;

use async_trait::async_trait;
use bytes::Bytes;
use http::HeaderValue;
use http::request::Parts;
use url::Url;

use crate::authorize::{
    ZitadelAssurance, ZitadelAssuranceStep, ZitadelAuthorizeAnswer, ZitadelAuthorizeRequest,
    ZitadelAuthorizeStep, ZitadelIssuerStep, ZitadelPkceStep, ZitadelResourceStep,
    ZitadelStateStep,
};
use crate::config::ZitadelWebLogin;
use crate::credential::{ZitadelAccessToken, ZitadelSealer};
use crate::dialect::ZitadelDialect;
use crate::failure::{Result, ZitadelAuthError};
use crate::grant::{ZitadelCodeGrant, ZitadelTokenClient, ZitadelTokenSet};
use crate::identifier::{
    ZitadelClientId, ZitadelIdpId, ZitadelIssuer, ZitadelProjectId, ZitadelResourceUrl,
    ZitadelScope, ZitadelTeamId,
};
use crate::jose::{ZitadelAlgorithm, ZitadelClaims, ZitadelJwt, ZitadelKeySet};
use crate::metadata::ZitadelDiscovery;
use crate::port::{BoxError, ZitadelServices, read_limited};
use crate::session::{Cookies, ZitadelSessions, ZitadelUserSession};
use crate::telemetry::{self, Operation};

/// The name of the login attempt cookie over `https`.
pub const ATTEMPT_COOKIE: &str = "__Host-zitadel-attempt";

/// What the login page shows.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
#[non_exhaustive]
pub enum ZitadelPrompt {
    /// No page. The login fails without a session at the server.
    None,
    /// Ask for the credentials again.
    Login,
    /// Ask for consent.
    Consent,
    /// Let the user choose the account.
    SelectAccount,
    /// Open the sign-up page.
    Create,
}

impl ZitadelPrompt {
    /// The value of the `prompt` parameter.
    pub fn as_str(self) -> &'static str {
        match self {
            Self::None => "none",
            Self::Login => "login",
            Self::Consent => "consent",
            Self::SelectAccount => "select_account",
            Self::Create => "create",
        }
    }
}

/// What one login asks for.
#[derive(Debug, Clone, Default)]
pub struct ZitadelLoginStartOptions {
    return_to: Option<String>,
    scopes: Vec<ZitadelScope>,
    team: Option<ZitadelTeamId>,
    login_hint: Option<String>,
    idp_hint: Option<ZitadelIdpId>,
    ui_locales: Option<String>,
    prompt: Option<ZitadelPrompt>,
    assurance: Option<ZitadelAssurance>,
    resources: Vec<ZitadelResourceUrl>,
    projects: BTreeMap<ZitadelResourceUrl, ZitadelProjectId>,
}

macro_rules! option {
    ($(#[$doc:meta])* $name:ident, $type:ty) => {
        $(#[$doc])*
        #[must_use]
        pub fn $name(mut self, value: $type) -> Self {
            self.$name = Some(value);
            self
        }
    };
}

impl ZitadelLoginStartOptions {
    /// Empty options.
    pub fn new() -> Self {
        Self::default()
    }

    /// The page after the login, a path on this site.
    #[must_use]
    pub fn return_to(mut self, path: impl Into<String>) -> Self {
        self.return_to = Some(path.into());
        self
    }

    /// More scopes for this login.
    #[must_use]
    pub fn scopes(mut self, scopes: impl IntoIterator<Item = ZitadelScope>) -> Self {
        self.scopes = scopes.into_iter().collect();
        self
    }

    /// Adds an API that the tokens are for.
    #[must_use]
    pub fn resource(mut self, resource: ZitadelResourceUrl) -> Self {
        self.resources.push(resource);
        self
    }

    /// Names the ZITADEL v4 project of an API, because v4 ignores the address. The API must
    /// also be one of the resources. Other dialects ignore the pair.
    #[must_use]
    pub fn project(mut self, resource: ZitadelResourceUrl, project: ZitadelProjectId) -> Self {
        self.projects.insert(resource, project);
        self
    }

    /// The APIs that the tokens are for.
    #[must_use]
    pub fn resources(mut self, resources: impl IntoIterator<Item = ZitadelResourceUrl>) -> Self {
        self.resources = resources.into_iter().collect();
        self
    }

    option!(
        /// The team to log in to.
        team,
        ZitadelTeamId
    );
    option!(
        /// The known account.
        login_hint,
        String
    );
    option!(
        /// The identity provider to use.
        idp_hint,
        ZitadelIdpId
    );
    option!(
        /// The languages of the login page.
        ui_locales,
        String
    );
    option!(
        /// What the login page shows.
        prompt,
        ZitadelPrompt
    );
    option!(
        /// How strong and new the login must be.
        assurance,
        ZitadelAssurance
    );
}

/// An address of this application that the browser can go back to.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ZitadelReturnTo(Url);

impl ZitadelReturnTo {
    /// Accepts a path of this site, or an address with the origin of `base`. It refuses every
    /// form that a browser can read as another site.
    pub fn parse(value: &str, base: &Url) -> Option<Self> {
        let path = return_to(base, value)?;
        base.join(&path).ok().map(Self)
    }

    /// The full address.
    pub fn url(&self) -> &Url {
        &self.0
    }

    /// The path, with the query and the fragment.
    pub fn path(&self) -> &str {
        &self.0[url::Position::BeforePath..]
    }
}

/// The path on this site that a requested address means, when it is safe.
pub(crate) fn return_to(base: &Url, requested: &str) -> Option<String> {
    if requested.is_empty() {
        return None;
    }
    let lower = requested.to_ascii_lowercase();
    if requested.chars().any(|c| c.is_control() || c == '\\') || lower.contains("%5c") {
        return None;
    }
    let absolute = Url::parse(requested).is_ok();
    if (!absolute && !requested.starts_with('/')) || requested != requested.trim() {
        return None;
    }
    let url = base.join(requested).ok()?;
    let path = url.path().to_ascii_lowercase();
    let other_site = url.origin() != base.origin() || !url.username().is_empty();
    if other_site || path.starts_with("//") || path.starts_with("/%2f") {
        return None;
    }
    Some(url[url::Position::BeforePath..].to_owned())
}

/// A redirect with cookies.
#[derive(Debug, Clone)]
#[must_use]
pub struct ZitadelRedirect {
    /// Where to send the browser.
    pub location: http::Uri,
    /// The cookies to set.
    pub cookies: Vec<HeaderValue>,
}

impl ZitadelRedirect {
    /// A redirect to an address.
    pub fn new(location: &str, cookies: Vec<HeaderValue>) -> Result<Self> {
        Ok(Self {
            location: location
                .parse()
                .map_err(|_| ZitadelAuthError::config_invalid("location"))?,
            cookies,
        })
    }
}

impl ZitadelRedirect {
    /// The answer that sends a page load to the login: `302`, as in all libraries. The
    /// conversion into a response answers `303`, which is for a request that changed state.
    pub fn found<B: Default>(self) -> http::Response<B> {
        let mut response: http::Response<B> = self.into();
        *response.status_mut() = http::StatusCode::FOUND;
        response
    }
}

impl<B: Default> From<ZitadelRedirect> for http::Response<B> {
    fn from(redirect: ZitadelRedirect) -> Self {
        let mut response = http::Response::new(B::default());
        *response.status_mut() = http::StatusCode::SEE_OTHER;
        let headers = response.headers_mut();
        if let Ok(location) = HeaderValue::from_str(&redirect.location.to_string()) {
            headers.insert(http::header::LOCATION, location);
        }
        headers.insert(
            http::header::CACHE_CONTROL,
            HeaderValue::from_static("no-store"),
        );
        for cookie in redirect.cookies {
            headers.append(http::header::SET_COOKIE, cookie);
        }
        response
    }
}

/// The result of a login.
#[derive(Debug, Clone)]
#[must_use]
#[non_exhaustive]
pub struct ZitadelLoginResult {
    /// The new session.
    pub session: ZitadelUserSession,
    /// The cookies to set.
    pub cookies: Vec<HeaderValue>,
    /// The page to send the user to.
    pub return_to: http::Uri,
}

/// One login that has started. It is kept in the attempt cookie.
#[derive(Clone, serde::Serialize, serde::Deserialize)]
pub struct ZitadelLoginAttempt {
    state: String,
    nonce: String,
    verifier: String,
    return_to: String,
    created_at: u64,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    team: Option<ZitadelTeamId>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    assurance: Option<ZitadelAssurance>,
    /// The scopes of the login. A server does not repeat them in its answer when it grants all
    /// of them (RFC 6749 section 5.1).
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    scopes: Vec<ZitadelScope>,
    /// The APIs that the login asked for, and their ZITADEL v4 projects. The session keeps both.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    resources: Vec<ZitadelResourceUrl>,
    #[serde(default, skip_serializing_if = "BTreeMap::is_empty")]
    projects: BTreeMap<ZitadelResourceUrl, ZitadelProjectId>,
}

impl ZitadelLoginAttempt {
    /// How long an attempt is valid.
    pub const LIFE: Duration = Duration::from_secs(600);
}

/// Seals the open attempts of one browser into a cookie.
#[derive(Clone)]
pub struct ZitadelAttemptCookie {
    sealer: ZitadelSealer,
    cookies: Cookies,
}

impl ZitadelAttemptCookie {
    const PURPOSE: &'static str = "attempt";
    const MAX: usize = 5;
    const MAX_LENGTH: usize = 4000;

    /// `redirect_url` decides whether the cookie is `Secure`.
    pub fn new(sealer: ZitadelSealer, redirect_url: &Url) -> Self {
        Self {
            sealer,
            cookies: Cookies::for_address(redirect_url),
        }
    }

    fn read(&self, parts: &Parts, now: u64) -> Vec<ZitadelLoginAttempt> {
        let mut attempts: Vec<ZitadelLoginAttempt> = Cookies::read(parts)
            .get(self.cookies.name(ATTEMPT_COOKIE))
            .and_then(|v| self.sealer.open(Self::PURPOSE, v).ok())
            .and_then(|v| serde_json::from_slice(&v).ok())
            .unwrap_or_default();
        attempts.retain(|a| a.created_at + ZitadelLoginAttempt::LIFE.as_secs() > now);
        attempts
    }

    /// Keeps the newest attempts that fit.
    fn write(&self, attempts: &[ZitadelLoginAttempt]) -> Result<HeaderValue> {
        let name = self.cookies.name(ATTEMPT_COOKIE);
        let mut list = &attempts[attempts.len().saturating_sub(Self::MAX)..];
        while !list.is_empty() {
            let plain = serde_json::to_vec(list).map_err(|_| ZitadelAuthError::SessionTooLarge)?;
            let value = self.sealer.seal(Self::PURPOSE, &plain)?;
            if value.len() <= Self::MAX_LENGTH {
                return self
                    .cookies
                    .set(name, &value, ZitadelLoginAttempt::LIFE.as_secs());
            }
            list = &list[1..];
        }
        self.cookies.clear(name)
    }
}

/// An own step after each login.
#[async_trait]
pub trait ZitadelLoginHook: Send + Sync {
    /// Returns the session to keep, or refuses the login.
    async fn after_login(&self, session: ZitadelUserSession) -> Result<ZitadelUserSession>;
}

#[async_trait]
impl<T: ZitadelLoginHook + ?Sized> ZitadelLoginHook for Arc<T> {
    async fn after_login(&self, session: ZitadelUserSession) -> Result<ZitadelUserSession> {
        (**self).after_login(session).await
    }
}

/// Everything that a login needs. `ZitadelAuth` builds it.
#[derive(Clone)]
pub(crate) struct LoginParts {
    pub issuer: ZitadelIssuer,
    pub client_id: ZitadelClientId,
    pub web: Option<WebLoginParts>,
    pub scopes: Vec<ZitadelScope>,
    pub projects: Vec<ZitadelProjectId>,
    pub leeway: u64,
    pub mfa_values: Vec<String>,
    pub discovery: ZitadelDiscovery,
    pub keys: Arc<tokio::sync::OnceCell<ZitadelKeySet>>,
    pub algorithms: Vec<Arc<dyn ZitadelAlgorithm>>,
    pub dialect: Arc<dyn ZitadelDialect>,
    pub client: ZitadelTokenClient,
    pub steps: Vec<Arc<dyn ZitadelAuthorizeStep>>,
    pub hooks: Vec<Arc<dyn ZitadelLoginHook>>,
    pub services: ZitadelServices,
}

/// What only a web application has.
#[derive(Clone)]
pub(crate) struct WebLoginParts {
    pub settings: ZitadelWebLogin,
    pub attempts: ZitadelAttemptCookie,
    pub sessions: ZitadelSessions,
}

/// The login of users.
#[derive(Clone)]
pub struct ZitadelLogin {
    parts: Arc<LoginParts>,
}

impl ZitadelLogin {
    /// The largest answer body that is read.
    const BODY_LIMIT: usize = 64 * 1024;

    pub(crate) fn new(parts: LoginParts) -> Self {
        Self {
            parts: Arc::new(parts),
        }
    }

    fn web(&self) -> Result<&WebLoginParts> {
        self.parts
            .web
            .as_ref()
            .ok_or_else(|| ZitadelAuthError::config_invalid("web_login"))
    }

    /// Starts a login. It replaces attempts that the browser already has open.
    pub async fn start(&self, options: ZitadelLoginStartOptions) -> Result<ZitadelRedirect> {
        self.begin(Vec::new(), options).await
    }

    /// Starts a login and keeps the other open attempts of this browser, such as of other tabs.
    pub async fn start_for(
        &self,
        request: &Parts,
        options: ZitadelLoginStartOptions,
    ) -> Result<ZitadelRedirect> {
        let now = self.parts.services.unix_now();
        self.begin(self.web()?.attempts.read(request, now), options)
            .await
    }

    async fn begin(
        &self,
        attempts: Vec<ZitadelLoginAttempt>,
        options: ZitadelLoginStartOptions,
    ) -> Result<ZitadelRedirect> {
        let operation = Operation::new(
            telemetry::SPAN_LOGIN_START,
            telemetry::span!(telemetry::SPAN_LOGIN_START, zitadel.authorize.steps),
        );
        operation.server(self.parts.discovery.issuer().as_str());
        let result = operation
            .run(Box::pin(self.prepare(attempts, options)))
            .await;
        operation.end(&result);
        result
    }

    async fn prepare(
        &self,
        mut attempts: Vec<ZitadelLoginAttempt>,
        options: ZitadelLoginStartOptions,
    ) -> Result<ZitadelRedirect> {
        let web = self.web()?;
        let redirect_url = &web.settings.redirect_url;
        let return_to = options
            .return_to
            .as_deref()
            .and_then(|r| return_to(redirect_url, r))
            .unwrap_or_else(|| web.settings.default_return_to.clone());
        let (location, attempt) = self.authorize(redirect_url, return_to, options).await?;
        attempts.push(attempt);
        let cookie = web.attempts.write(&attempts)?;
        ZitadelRedirect::new(location.as_str(), vec![cookie])
    }

    /// The address of the login page and the attempt that belongs to it.
    pub(crate) async fn authorize(
        &self,
        redirect_url: &Url,
        return_to: String,
        options: ZitadelLoginStartOptions,
    ) -> Result<(Url, ZitadelLoginAttempt)> {
        let p = &self.parts;
        let metadata = p.discovery.metadata().await?;
        let mut attempt = ZitadelLoginAttempt {
            state: p.services.random_token()?,
            nonce: p.services.random_token()?,
            verifier: p.services.random_token()?,
            return_to,
            created_at: p.services.unix_now(),
            team: options.team.clone(),
            assurance: options.assurance.clone(),
            scopes: Vec::new(),
            resources: options.resources.clone(),
            projects: BTreeMap::new(),
        };
        if options
            .projects
            .keys()
            .any(|r| !options.resources.contains(r))
        {
            return Err(ZitadelAuthError::config_invalid("projects"));
        }
        // Only a dialect that needs a scope for a project, such as ZITADEL v4, has the project
        // in the audience of a token.
        let base = p.dialect.scopes(None, None, &[]);
        for (resource, project) in &options.projects {
            let own = p.dialect.scopes(None, None, std::slice::from_ref(project));
            if own.iter().any(|s| !base.contains(s)) {
                attempt.projects.insert(resource.clone(), project.clone());
            }
        }
        let projects: Vec<_> = p
            .projects
            .iter()
            .chain(options.projects.values())
            .cloned()
            .collect();

        let mut scopes = vec![ZitadelScope::new("openid")];
        // Configured scopes replace the default.
        let mut configured = p.scopes.clone();
        if configured.is_empty() {
            configured.push(ZitadelScope::new("offline_access"));
        }
        let extra = p
            .dialect
            .scopes(options.team.as_ref(), options.idp_hint.as_ref(), &projects);
        for scope in configured.into_iter().chain(extra).chain(options.scopes) {
            if !scopes.contains(&scope) {
                scopes.push(scope);
            }
        }
        attempt.scopes.clone_from(&scopes);
        let scope = scopes
            .iter()
            .map(ZitadelScope::as_str)
            .collect::<Vec<_>>()
            .join(" ");

        let mut request = ZitadelAuthorizeRequest::new(metadata.authorization_endpoint()?.clone())
            .parameter("client_id", p.client_id.as_str())?
            .parameter("redirect_uri", redirect_url.as_str())?
            .parameter("response_type", "code")?
            .parameter("scope", scope)?;
        if let Some(prompt) = options.prompt {
            request = request.parameter("prompt", prompt.as_str())?;
        }
        for (name, value) in [
            ("login_hint", options.login_hint),
            ("ui_locales", options.ui_locales),
        ] {
            if let Some(value) = value {
                request = request.parameter(name, value)?;
            }
        }
        let mut names = vec!["state", "pkce", "issuer", "resource", "assurance"];
        names.resize(names.len() + p.steps.len(), "custom");
        tracing::Span::current()
            .record(crate::telemetry::ATTRIBUTE_AUTHORIZE_STEPS, names.join(" "));
        for step in self.steps(&attempt, options.resources, false) {
            request = step.prepare(request).await?;
        }

        Ok((request.url(), attempt))
    }

    /// The steps of the library, then the own steps.
    fn steps(
        &self,
        attempt: &ZitadelLoginAttempt,
        resources: Vec<ZitadelResourceUrl>,
        issuer_required: bool,
    ) -> Vec<Arc<dyn ZitadelAuthorizeStep>> {
        let p = &self.parts;
        let mut steps: Vec<Arc<dyn ZitadelAuthorizeStep>> = vec![
            Arc::new(ZitadelIssuerStep::new(p.issuer.clone(), issuer_required)),
            Arc::new(ZitadelStateStep::new(&attempt.state, &attempt.nonce)),
            Arc::new(ZitadelPkceStep::new(&attempt.verifier)),
            Arc::new(ZitadelResourceStep::new(resources)),
        ];
        if let Some(assurance) = &attempt.assurance {
            steps.push(Arc::new(ZitadelAssuranceStep::new(
                assurance.clone(),
                p.mfa_values.clone(),
            )));
        }
        steps.extend(p.steps.iter().cloned());
        steps
    }

    /// Finishes a login. The answer is in the query, or in a form body.
    pub async fn finish<B>(&self, request: http::Request<B>) -> Result<ZitadelLoginResult>
    where
        B: http_body::Body<Data = Bytes> + Send + 'static,
        B::Error: Into<BoxError>,
    {
        let operation = Operation::new(
            telemetry::SPAN_LOGIN_CALLBACK,
            telemetry::span!(telemetry::SPAN_LOGIN_CALLBACK),
        );
        operation.server(self.parts.discovery.issuer().as_str());
        let result = operation.run(Box::pin(self.complete(request))).await;
        operation.end(&result);
        result
    }

    async fn complete<B>(&self, request: http::Request<B>) -> Result<ZitadelLoginResult>
    where
        B: http_body::Body<Data = Bytes> + Send + 'static,
        B::Error: Into<BoxError>,
    {
        let p = &self.parts;
        let web = self.web()?;
        let (parts, body) = request.into_parts();
        let raw = if parts.method == http::Method::POST {
            read_limited(body, Self::BODY_LIMIT).await?
        } else {
            Bytes::copy_from_slice(parts.uri.query().unwrap_or_default().as_bytes())
        };
        let parameters: HashMap<String, String> =
            url::form_urlencoded::parse(&raw).into_owned().collect();
        let now = p.services.unix_now();
        let mut attempts = web.attempts.read(&parts, now);
        let index = attempts
            .iter()
            .position(|a| parameters.get("state") == Some(&a.state))
            .ok_or(ZitadelAuthError::CallbackInvalid)?;
        let attempt = attempts.remove(index);
        // An attempt is good for one answer, also when the cookie is sent again.
        let used = format!(
            "zitadel:attempt:{}",
            crate::jose::encode(&crate::jose::sha256(attempt.state.as_bytes()))
        );
        if !p
            .services
            .cache
            .add_if_absent(&used, ZitadelLoginAttempt::LIFE)
            .await?
        {
            return Err(ZitadelAuthError::CallbackInvalid);
        }

        let (tokens, claims) = self
            .exchange(&p.client, &attempt, &web.settings.redirect_url, parameters)
            .await?;

        let principal = p.dialect.principal(&claims)?;
        let mut session = ZitadelUserSession::new(
            p.services.random_token()?.parse()?,
            principal.id,
            tokens,
            now,
        );
        session.server_session_id = claims.string("sid").and_then(|s| s.parse().ok());
        session.team = principal.team;
        session.auth_time = principal.auth_time;
        session.acr = principal.acr;
        session.amr = principal.amr;
        session.actor = principal.actor;
        session.claims = claims;
        for resource in &attempt.resources {
            let mut held = ZitadelTokenSet::new(ZitadelAccessToken::new(""), 0);
            held.project = attempt.projects.get(resource).cloned();
            session.resources.insert(resource.clone(), held);
        }
        for hook in &p.hooks {
            session = hook.after_login(session).await?;
        }

        let mut cookies = web.sessions.save(&session).await?;
        cookies.push(web.attempts.write(&attempts)?);
        Ok(ZitadelLoginResult {
            session,
            cookies,
            return_to: attempt
                .return_to
                .parse()
                .map_err(|_| ZitadelAuthError::CallbackInvalid)?,
        })
    }

    /// Checks the answer and changes the code into checked tokens.
    pub(crate) async fn exchange(
        &self,
        client: &ZitadelTokenClient,
        attempt: &ZitadelLoginAttempt,
        redirect_url: &Url,
        parameters: HashMap<String, String>,
    ) -> Result<(ZitadelTokenSet, ZitadelClaims)> {
        let p = &self.parts;
        let metadata = p.discovery.metadata().await?;
        let mut answer = ZitadelAuthorizeAnswer::new(parameters);
        let required = metadata.authorization_response_iss_parameter_supported;
        for step in self.steps(attempt, Vec::new(), required) {
            answer = step.accept(answer).await?;
        }
        if let Some(error) = answer.get("error") {
            return Err(ZitadelAuthError::login_refused(error.to_owned()));
        }
        let code = answer
            .get("code")
            .ok_or(ZitadelAuthError::CallbackInvalid)?;

        let grant = attempt.resources.iter().cloned().fold(
            ZitadelCodeGrant::new(code, &attempt.verifier, redirect_url),
            ZitadelCodeGrant::resource,
        );
        let tokens = client.send(&grant).await.map_err(|error| match error {
            ZitadelAuthError::ServerRefused {
                server_error: Some(code),
                ..
            } if code == "invalid_grant" => ZitadelAuthError::CallbackInvalid,
            other => other,
        })?;
        let id_token = tokens
            .id_token
            .as_ref()
            .ok_or_else(|| ZitadelAuthError::server_refused(None, None))?;
        let claims = self
            .check_id_token(id_token.reveal(), &attempt.nonce)
            .await?;
        if let Some(assurance) = &attempt.assurance {
            assurance.check(&claims, &p.mfa_values, p.services.unix_now())?;
        }
        let mut tokens = tokens;
        if tokens.scopes.is_empty() {
            tokens.scopes.clone_from(&attempt.scopes);
        }
        Ok((tokens, claims))
    }

    /// The client of a tool on the computer of the user: it has no secret.
    #[cfg(feature = "tokio")]
    pub(crate) fn public_client(&self) -> ZitadelTokenClient {
        let p = &self.parts;
        ZitadelTokenClient::new(
            p.issuer.clone(),
            p.client_id.clone(),
            Arc::new(crate::credential::ZitadelPublicCredential),
            p.discovery.clone(),
            p.services.clone(),
        )
    }

    /// The checks of OpenID Connect Core section 3.1.3.7.
    async fn check_id_token(&self, token: &str, nonce: &str) -> Result<ZitadelClaims> {
        let p = &self.parts;
        let jwt = ZitadelJwt::parse(token)?;
        let metadata = p.discovery.metadata().await?;
        let keys = p
            .keys
            .get_or_try_init(|| async {
                let url = metadata
                    .jwks_uri
                    .clone()
                    .ok_or_else(|| ZitadelAuthError::server_refused(None, None))?;
                Ok::<_, ZitadelAuthError>(ZitadelKeySet::remote(url, p.services.clone()))
            })
            .await?;
        let key = keys
            .key(jwt.header("kid"), jwt.header("alg").unwrap_or_default())
            .await?;
        let claims = jwt.verify(&key, &p.algorithms)?;
        claims.check(
            p.issuer.as_str(),
            &[p.client_id.as_str()],
            p.services.unix_now(),
            p.leeway,
        )?;
        if claims.string("nonce") != Some(nonce) {
            return Err(ZitadelAuthError::token_invalid("nonce"));
        }
        if claims
            .string("azp")
            .is_some_and(|azp| azp != p.client_id.as_str())
        {
            return Err(ZitadelAuthError::token_invalid("azp"));
        }
        Ok(claims.clone())
    }
}

/// Login from a command-line tool through the browser (RFC 8252).
#[cfg(feature = "tokio")]
pub struct ZitadelLoopbackLogin<'a> {
    login: &'a ZitadelLogin,
}

#[cfg(feature = "tokio")]
impl<'a> ZitadelLoopbackLogin<'a> {
    /// Uses the settings of the application.
    pub fn new(login: &'a ZitadelLogin) -> Self {
        Self { login }
    }

    /// `open` shows the login page, such as in the browser.
    pub fn login<F>(self, open: F) -> ZitadelLoopbackRequest<'a, F>
    where
        F: FnOnce(&str) -> std::result::Result<(), BoxError> + Send,
    {
        ZitadelLoopbackRequest {
            login: self.login,
            open,
            options: ZitadelLoginStartOptions::new(),
            timeout: Duration::from_mins(2),
        }
    }
}

/// One login of a tool. Await it.
#[cfg(feature = "tokio")]
#[must_use]
pub struct ZitadelLoopbackRequest<'a, F> {
    login: &'a ZitadelLogin,
    open: F,
    options: ZitadelLoginStartOptions,
    timeout: Duration,
}

#[cfg(feature = "tokio")]
impl<F> ZitadelLoopbackRequest<'_, F>
where
    F: FnOnce(&str) -> std::result::Result<(), BoxError> + Send,
{
    /// What the login asks for.
    pub fn request(mut self, options: ZitadelLoginStartOptions) -> Self {
        self.options = options;
        self
    }

    /// How long to wait for the user.
    pub fn timeout(mut self, timeout: Duration) -> Self {
        self.timeout = timeout;
        self
    }

    async fn run(self) -> Result<ZitadelTokenSet> {
        let listener = tokio::net::TcpListener::bind("127.0.0.1:0")
            .await
            .map_err(ZitadelAuthError::server_unavailable)?;
        let port = listener
            .local_addr()
            .map_err(ZitadelAuthError::server_unavailable)?
            .port();
        let redirect_url = Url::parse(&format!("http://127.0.0.1:{port}/callback"))?;
        let (location, attempt) = self
            .login
            .authorize(&redirect_url, "/".into(), self.options)
            .await?;
        (self.open)(location.as_str()).map_err(|e| ZitadelAuthError::LoginRefused {
            reason: e.to_string().into(),
        })?;
        let wait = accept_callback(&listener, &redirect_url);
        let parameters = tokio::time::timeout(self.timeout, wait)
            .await
            .map_err(|_| ZitadelAuthError::login_required(None))??;
        let client = self.login.public_client();
        let (tokens, _) = self
            .login
            .exchange(&client, &attempt, &redirect_url, parameters)
            .await?;
        Ok(tokens)
    }
}

#[cfg(feature = "tokio")]
impl<'a, F> std::future::IntoFuture for ZitadelLoopbackRequest<'a, F>
where
    F: FnOnce(&str) -> std::result::Result<(), BoxError> + Send + 'a,
{
    type Output = Result<ZitadelTokenSet>;
    type IntoFuture =
        std::pin::Pin<Box<dyn std::future::Future<Output = Self::Output> + Send + 'a>>;

    fn into_future(self) -> Self::IntoFuture {
        Box::pin(self.run())
    }
}

/// Waits for the one request to `/callback`, and answers it with a short page.
#[cfg(feature = "tokio")]
async fn accept_callback(
    listener: &tokio::net::TcpListener,
    redirect_url: &Url,
) -> Result<HashMap<String, String>> {
    use tokio::io::{AsyncReadExt, AsyncWriteExt};
    loop {
        let (mut stream, _) = listener
            .accept()
            .await
            .map_err(ZitadelAuthError::server_unavailable)?;
        let mut head = vec![0; 16 * 1024];
        let mut length = 0;
        let read = async {
            while length < head.len() && !head[..length].contains(&b'\n') {
                match stream.read(&mut head[length..]).await {
                    Ok(0) | Err(_) => break,
                    Ok(read) => length += read,
                }
            }
        };
        // A browser opens spare connections and leaves them silent.
        if tokio::time::timeout(Duration::from_secs(2), read)
            .await
            .is_err()
        {
            continue;
        }
        let line = String::from_utf8_lossy(&head[..length]);
        let target = line
            .strip_prefix("GET ")
            .and_then(|l| l.split(' ').next())
            .and_then(|t| redirect_url.join(t).ok())
            .filter(|u| u.path() == "/callback" && u.query_pairs().any(|(k, _)| k == "state"));
        // A browser also asks for other things, such as an icon.
        let status = if target.is_some() {
            "200 OK"
        } else {
            "404 Not Found"
        };
        let page = "You can close this window.";
        let answer = format!(
            "HTTP/1.1 {status}\r\ncontent-type: text/plain\r\ncontent-length: {}\r\nconnection: close\r\n\r\n{page}",
            page.len()
        );
        // The result counts, also when the browser has left.
        let _ = stream.write_all(answer.as_bytes()).await;
        if let Some(target) = target {
            return Ok(target.query_pairs().into_owned().collect());
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_return_address_of_this_site_has_a_path_and_a_full_address() {
        let base: Url = "https://app.test/auth/callback".parse().unwrap();

        let found = ZitadelReturnTo::parse("/a?b=1#c", &base).unwrap();

        assert_eq!(found.path(), "/a?b=1#c");
        assert_eq!(found.url().as_str(), "https://app.test/a?b=1#c");
        assert_eq!(ZitadelReturnTo::parse("//evil.test", &base), None);
    }

    #[test]
    fn only_paths_of_this_site_are_return_addresses() {
        let base = Url::parse("https://app.test/auth/callback").unwrap();
        assert_eq!(return_to(&base, "/a?b=1#c").as_deref(), Some("/a?b=1#c"));
        assert_eq!(
            return_to(&base, "https://app.test/x").as_deref(),
            Some("/x")
        );
        for bad in [
            "//evil.test",
            "https://evil.test",
            "/\\evil.test",
            "\\\\evil.test",
            "/%5Cevil.test",
            "/\tx",
            "javascript:alert(1)",
        ] {
            assert_eq!(return_to(&base, bad), None, "{bad}");
        }
    }

    #[test]
    fn the_shared_return_addresses_hold() {
        let vectors = crate::vectors::load("return_to.json");
        let origin = Url::parse(vectors["origin"].as_str().unwrap()).unwrap();
        for case in vectors["safe"].as_array().unwrap() {
            let safe = return_to(&origin, case["value"].as_str().unwrap()).unwrap();
            let path = safe.split(['?', '#']).next().unwrap();
            assert_eq!(path, case["path"].as_str().unwrap(), "{}", case["value"]);
        }
        for value in vectors["refused"].as_array().unwrap() {
            assert_eq!(return_to(&origin, value.as_str().unwrap()), None, "{value}");
        }
    }

    #[cfg(feature = "tokio")]
    #[tokio::test]
    async fn a_login_answer_without_scopes_means_all_asked_ones() {
        let mut app = crate::middleware::tests::App::new(false);
        app.log_in().await;
        let cookies: Vec<_> = app.jar.iter().map(|(k, v)| format!("{k}={v}")).collect();
        let (parts, ()) = http::Request::get("https://app.test/")
            .header(http::header::COOKIE, cookies.join("; "))
            .body(())
            .unwrap()
            .into_parts();

        let opened = app.auth.sessions().unwrap().open(&parts).await.unwrap();

        let scopes = opened.unwrap().session.tokens.scopes;
        assert!(scopes.contains(&ZitadelScope::new("openid")));
    }

    /// The login attempt names the APIs and their projects as the other libraries do.
    #[test]
    fn an_attempt_keeps_the_apis_and_projects() {
        let path = concat!(
            env!("CARGO_MANIFEST_DIR"),
            "/../auth-testdata/vectors/resources.json"
        );
        let vectors: serde_json::Value =
            serde_json::from_slice(&std::fs::read(path).unwrap()).unwrap();
        let secret = crate::credential::ZitadelSecret::new(vectors["secret"].as_str().unwrap());
        let sealer = ZitadelSealer::new(&[secret]).unwrap();
        let mut seen = 0;
        for shared in vectors["payloads"].as_array().unwrap() {
            if shared["purpose"] != "attempt" {
                continue;
            }
            let value = shared["sealed"].as_str().unwrap();
            let opened = sealer.open("attempt", value).unwrap();
            let payload: serde_json::Value = serde_json::from_slice(&opened).unwrap();
            let attempts: Vec<ZitadelLoginAttempt> =
                serde_json::from_value(payload.clone()).unwrap();
            assert_eq!(serde_json::to_value(&attempts).unwrap(), payload);
            seen += 1;
        }
        assert_eq!(seen, 1);
    }

    #[cfg(feature = "tokio")]
    #[tokio::test]
    async fn configured_scopes_replace_offline_access() {
        use crate::config::ZitadelAuthConfig;
        use crate::testkit::{ZitadelFakeIssuer, ZitadelFixedClock};

        for (configured, expected) in [
            (&[][..], &["openid", "offline_access"][..]),
            (&["email"][..], &["openid", "email"][..]),
        ] {
            let web = ZitadelWebLogin::new(
                "https://app.test/auth/callback",
                [crate::credential::ZitadelSecret::new("s".repeat(32))],
                crate::config::ZitadelLifetime::idle(Duration::from_secs(60)),
            )
            .unwrap();
            let config = ZitadelAuthConfig::new(
                ZitadelFakeIssuer::ISSUER.parse().unwrap(),
                "client".parse().unwrap(),
            )
            .web_login(web)
            .scopes(configured.iter().map(|s| ZitadelScope::new(*s)));
            let auth = crate::auth::ZitadelAuth::builder(config)
                .http_client(ZitadelFakeIssuer::new(ZitadelFixedClock::at(1000)))
                .build()
                .unwrap();

            let redirect = auth.login().start(ZitadelLoginStartOptions::new()).await;

            let url = Url::parse(&redirect.unwrap().location.to_string()).unwrap();
            let scope = url.query_pairs().find(|(n, _)| n == "scope").unwrap().1;
            let asked: Vec<_> = scope
                .split(' ')
                .filter(|s| !s.starts_with("urn:zitadel:"))
                .collect();
            assert_eq!(asked, expected);
        }
    }
}
