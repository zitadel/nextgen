//! Logs users in at MCP servers that are not known in advance.

use crate::failure::Invalid as _;
use std::collections::{BTreeSet, HashMap};
use std::fmt::Write as _;
use std::net::IpAddr;
use std::sync::Arc;
use std::time::Duration;

use async_trait::async_trait;
use bytes::Bytes;
use futures_core::stream::BoxStream;
use http::{HeaderName, HeaderValue, header};
use rmcp::model::ClientJsonRpcMessage;
use rmcp::transport::streamable_http_client::{
    SseError, StreamableHttpClient, StreamableHttpError, StreamableHttpPostResponse,
    StreamableHttpResponseLimits,
};
use serde::{Deserialize, Serialize};
use sse_stream::Sse;
use url::Url;

use crate::auth::ZitadelAuth;
use crate::credential::{ZitadelRefreshToken, ZitadelSealer, ZitadelSecret};
use crate::failure::{Result, ZitadelAuthError, ZitadelChallenge};
use crate::grant::{
    ZitadelCodeGrant, ZitadelGrant, ZitadelRefreshGrant, ZitadelServiceGrant, ZitadelTokenClient,
    ZitadelTokenSet,
};
use crate::identifier::{ZitadelIssuer, ZitadelResourceUrl, ZitadelScope, is_loopback};
use crate::metadata::{ZitadelDiscovery, ZitadelServerMetadata};
use crate::port::{ZitadelHttpClient, ZitadelPinnedAddress, ZitadelServices};

use super::registration::{ZitadelFixedRegistration, ZitadelRegisteredClient, ZitadelRegistration};
use super::store::{Owner, ZitadelMemoryTokenStore, ZitadelTokenStore};
use std::any::TypeId;

const ATTEMPT_LIFE: Duration = Duration::from_mins(10);
const RECORD_LIFE: Duration = Duration::from_hours(720);
const PURPOSE: &str = "mcp-client";
const PROTECTED_PREFIX: &str = "/.well-known/oauth-protected-resource";

/// The streaming client of a new [`ZitadelMcpClient`].
#[cfg(feature = "reqwest")]
pub type ZitadelDefaultStream = reqwest::Client;
/// Without the `reqwest` feature there is no default, so use `with_client`.
#[cfg(not(feature = "reqwest"))]
pub type ZitadelDefaultStream = std::convert::Infallible;

/// True for an address that the public internet cannot reach, or that a cloud uses for itself.
fn private(ip: IpAddr) -> bool {
    // An IPv4 address written as IPv6 is not in 2000::/3, so it is refused too.
    match ip {
        IpAddr::V4(v4) => {
            let [a, b, c, _] = v4.octets();
            // The ranges of the registry of IANA that are not the public internet.
            matches!(
                (a, b, c),
                (0 | 10 | 127 | 224.., _, _)
                    | (100, 64..128, _)
                    | (169, 254, _)
                    | (172, 16..32, _)
                    | (192, 0, 0 | 2)
                    | (192, 88, 99)
                    | (192, 168, _)
                    | (198, 18 | 19, _)
                    | (198, 51, 100)
                    | (203, 0, 113)
            )
        }
        IpAddr::V6(v6) => {
            let [first, second, ..] = v6.segments();
            // Only 2000::/3 is public, without protocol assignments with Teredo,
            // documentation and 6to4.
            !(0x2000..0x4000).contains(&first)
                || (first == 0x2001 && (second < 0x200 || second == 0xdb8))
                || first == 0x2002
                || (first == 0x3fff && second < 0x1000)
        }
    }
}

/// `https`, or `http` on a loopback address, without user info or fragment.
fn secure(url: &Url) -> bool {
    url.host_str().is_some()
        && url.username().is_empty()
        && url.password().is_none()
        && url.fragment().is_none()
        && (url.scheme() == "https" || (url.scheme() == "http" && is_loopback(url)))
}

/// Refuses every address that is not public, unless the settings allow its host.
#[derive(Clone)]
struct Guard {
    inner: Arc<dyn ZitadelHttpClient>,
    allowed: Arc<[String]>,
    /// The inner client does not check the resolved addresses itself.
    resolve: bool,
}

impl Guard {
    fn allows(&self, host: &str) -> bool {
        let host = host.trim_start_matches('[').trim_end_matches(']');
        self.allowed.iter().any(|a| a.eq_ignore_ascii_case(host))
    }

    async fn check(&self, url: &Url) -> Result<Option<IpAddr>> {
        let refused = || ZitadelAuthError::server_refused(None, None);
        let host = url.host_str().ok_or_else(refused)?;
        if self.allows(host) {
            return Ok(None);
        }
        let literal = host
            .trim_start_matches('[')
            .trim_end_matches(']')
            .parse::<IpAddr>();
        if let Ok(ip) = literal {
            return if private(ip) {
                Err(refused())
            } else {
                Ok(self.resolve.then_some(ip))
            };
        }
        if self.resolve {
            let port = url.port_or_known_default().unwrap_or(443);
            let found: Vec<_> = tokio::net::lookup_host((host, port))
                .await
                .map_err(ZitadelAuthError::server_unavailable)?
                .collect();
            if found.iter().any(|a| private(a.ip())) {
                return Err(refused());
            }
            return Ok(found.first().map(std::net::SocketAddr::ip));
        }
        Ok(None)
    }
}

#[async_trait]
impl ZitadelHttpClient for Guard {
    async fn send(&self, mut request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        let url = Url::parse(&request.uri().to_string()).invalid("url")?;
        if let Some(address) = self.check(&url).await? {
            request
                .extensions_mut()
                .insert(ZitadelPinnedAddress(address));
        }
        self.inner.send(request).await
    }
}

/// The DNS check of the default client, so that a name that changes cannot pass it.
#[cfg(feature = "reqwest")]
struct PublicResolver(Arc<[String]>);

#[cfg(feature = "reqwest")]
impl reqwest::dns::Resolve for PublicResolver {
    fn resolve(&self, name: reqwest::dns::Name) -> reqwest::dns::Resolving {
        let allowed = self.0.iter().any(|a| a.eq_ignore_ascii_case(name.as_str()));
        Box::pin(async move {
            let found: Vec<_> = tokio::net::lookup_host((name.as_str(), 0)).await?.collect();
            if !allowed && found.iter().any(|a| private(a.ip())) {
                return Err("the address is not public".into());
            }
            Ok(Box::new(found.into_iter()) as reqwest::dns::Addrs)
        })
    }
}

#[cfg(feature = "reqwest")]
fn guarded_reqwest(allowed: Arc<[String]>) -> std::result::Result<reqwest::Client, reqwest::Error> {
    // No proxy: a proxy would resolve the name itself and pass the check.
    reqwest::Client::builder()
        .redirect(reqwest::redirect::Policy::none())
        .no_proxy()
        .dns_resolver(Arc::new(PublicResolver(allowed)))
        .build()
}

/// What the client keeps for one owner and server, and for one login attempt.
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
struct Record {
    owner: String,
    server: String,
    issuer: String,
    client_id: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    scopes: Vec<String>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    verifier: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    access: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    refresh: String,
    #[serde(default, skip_serializing_if = "is_zero")]
    expires: u64,
    #[serde(default, skip_serializing_if = "is_zero")]
    step_ups: u64,
}

#[allow(clippy::trivially_copy_pass_by_ref)]
fn is_zero(value: &u64) -> bool {
    *value == 0
}

impl Record {
    fn keep(&mut self, set: &ZitadelTokenSet) {
        set.access_token.reveal().clone_into(&mut self.access);
        if let Some(refresh) = &set.refresh_token {
            refresh.reveal().clone_into(&mut self.refresh);
        }
        // A server that names no lifetime gets one hour, as in the other libraries.
        self.expires = if set.expires_at == 0 {
            std::time::SystemTime::now()
                .duration_since(std::time::UNIX_EPOCH)
                .map_or(0, |d| d.as_secs() + 3600)
        } else {
            set.expires_at
        };
    }
}

fn key(parts: &[&str]) -> String {
    let digest = crate::jose::sha256(parts.join("\0").as_bytes());
    digest.iter().fold("zitadel:mcp:".to_owned(), |mut out, b| {
        let _ = write!(out, "{b:02x}");
        out
    })
}

/// The address of an MCP server without trailing slash.
fn canonical(server: &str) -> Result<Url> {
    let mut url = Url::parse(server).map_err(|_| ZitadelAuthError::config_invalid("server"))?;
    if !secure(&url) {
        return Err(ZitadelAuthError::config_invalid("server"));
    }
    let path = url.path().trim_end_matches('/').to_owned();
    url.set_path(&path);
    Ok(url)
}

/// The origin of an entry of `app_client_servers`.
fn origin(server: &str) -> Result<url::Origin> {
    let invalid = || ZitadelAuthError::config_invalid("appClientServers");
    let url = Url::parse(server).map_err(|_| invalid())?;
    let host = url.host_str().ok_or_else(invalid)?;
    let local = matches!(host, "localhost" | "127.0.0.1" | "[::1]");
    let allowed = url.scheme() == "https" || (url.scheme() == "http" && local);
    if !allowed
        || host.contains('*')
        || url.path() != "/"
        || url.query().is_some()
        || url.fragment().is_some()
        || !url.username().is_empty()
        || url.password().is_some()
    {
        return Err(invalid());
    }
    Ok(url.origin())
}

fn address(url: &Url) -> String {
    let text = url.as_str();
    if url.path() == "/" && url.query().is_none() {
        text.trim_end_matches('/').to_owned()
    } else {
        text.to_owned()
    }
}

/// A random secret of this process. Without one nothing can be stored.
fn own_secret() -> Option<ZitadelSecret> {
    let mut bytes = [0_u8; 32];
    getrandom::fill(&mut bytes)
        .ok()
        .map(|()| ZitadelSecret::new(crate::jose::encode(&bytes)))
}

/// The parameter of the challenge in a `WWW-Authenticate` header.
fn parameter(header: &str, name: &str) -> Option<String> {
    ZitadelChallenge::parse([header])?
        .parameter(name)
        .map(str::to_owned)
}

fn words(text: Option<&String>) -> Vec<String> {
    text.map_or_else(Vec::new, |t| {
        t.split_whitespace().map(str::to_owned).collect()
    })
}

#[derive(Clone)]
struct Settings {
    auth: ZitadelAuth,
    /// The services with the guarded transport.
    services: ZitadelServices,
    guard: Guard,
    registrations: Option<Vec<Arc<dyn ZitadelRegistration>>>,
    store: Arc<dyn ZitadelTokenStore>,
    redirect: Option<Url>,
    scopes: Vec<ZitadelScope>,
    /// The scopes that a server may ask for. `None` means every scope that ZITADEL does not
    /// reserve.
    server_scopes: Option<Vec<ZitadelScope>>,
    /// `None` accepts every login server.
    issuers: Option<Vec<ZitadelIssuer>>,
    /// Seals the stored values when no secrets are set. It lives as long as the client.
    own_secret: Option<ZitadelSecret>,
    /// The application gave a store of its own, which can outlive that secret.
    foreign_store: bool,
    /// The MCP servers that may see the client of the application.
    app_client_servers: Vec<url::Origin>,
    max_step_ups: u64,
}

#[derive(Deserialize)]
struct ResourceDocument {
    #[serde(default)]
    resource: String,
    #[serde(default)]
    authorization_servers: Vec<String>,
    #[serde(default)]
    scopes_supported: Vec<String>,
}

/// The scopes with a meaning of ZITADEL: the urn scopes of v4, and the team and identity
/// provider scopes of v5.
const RESERVED: [&str; 3] = ["urn:zitadel:", "team:", "idp:"];

impl Settings {
    /// Keeps the scopes that a server may ask for. One entry of a server can hold several
    /// scopes, because a space separates them in the request.
    fn keep_allowed(&self, entries: &[String]) -> Vec<String> {
        entries
            .iter()
            .flat_map(|entry| entry.split_whitespace())
            .filter(|scope| {
                if let Some(allowed) = &self.server_scopes {
                    return allowed.iter().any(|a| a.to_string() == *scope);
                }
                let lower = scope.to_ascii_lowercase();
                !RESERVED.iter().any(|start| lower.starts_with(start))
            })
            .map(str::to_owned)
            .collect()
    }

    fn sealer(&self) -> Result<ZitadelSealer> {
        let secrets = match &self.auth.config().web_login {
            Some(web) => web.secrets(),
            None if self.foreign_store => {
                return Err(ZitadelAuthError::config_invalid("secrets"));
            }
            None => self.own_secret.as_slice(),
        };
        ZitadelSealer::with_random(secrets, Arc::clone(&self.services.random))
    }

    fn redirect(&self) -> Result<Url> {
        self.redirect
            .clone()
            .or_else(|| {
                let web = self.auth.config().web_login.as_ref()?;
                Some(web.redirect_url().clone())
            })
            .filter(secure)
            .ok_or_else(|| ZitadelAuthError::config_invalid("redirect_url"))
    }

    async fn save(&self, name: &str, record: &Record, life: Duration) -> Result<()> {
        let raw =
            serde_json::to_vec(record).map_err(|_| ZitadelAuthError::config_invalid("record"))?;
        let sealed = self.sealer()?.seal(PURPOSE, &raw)?;
        self.store
            .put_owned(Owner::new(&record.owner), name, sealed.into(), Some(life))
            .await
    }

    /// A value that cannot be opened counts as none. A store that fails is an error.
    fn open(&self, raw: Option<Bytes>) -> Result<Option<Record>> {
        let Some(raw) = raw else {
            return Ok(None);
        };
        let sealer = self.sealer()?;
        let plain = std::str::from_utf8(&raw)
            .ok()
            .and_then(|text| sealer.open(PURPOSE, text).ok());
        Ok(plain.and_then(|p| serde_json::from_slice(&p).ok()))
    }

    async fn load(&self, name: &str) -> Result<Option<Record>> {
        self.open(self.store.get(name).await?)
    }

    /// Reads a document that a remote server wrote.
    async fn fetch(&self, url: &str) -> Result<http::Response<Bytes>> {
        let refused = || ZitadelAuthError::server_refused(None, None);
        let parsed = Url::parse(url).map_err(|_| refused())?;
        if !secure(&parsed) {
            return Err(refused());
        }
        let request = http::Request::get(parsed.as_str())
            .header(header::ACCEPT, "application/json")
            .body(Bytes::new())
            .invalid("http")?;
        let response = self.services.send(request).await?;
        if response.body().len() > 1024 * 1024 {
            return Err(refused());
        }
        Ok(response)
    }

    /// The login server of an MCP server (RFC 9728, RFC 8414), and the scopes to ask for.
    async fn discover(&self, server: &Url) -> Result<(ZitadelServerMetadata, Vec<String>)> {
        let refused = || ZitadelAuthError::server_refused(None, None);
        let probe = self.fetch(server.as_str()).await?;
        let answered = probe
            .headers()
            .get(header::WWW_AUTHENTICATE)
            .and_then(|v| v.to_str().ok())
            .unwrap_or_default();
        let origin = server.origin().ascii_serialization();
        let own = address(server);
        let lookups = match parameter(answered, "resource_metadata") {
            Some(named) => vec![(named, own)],
            None => vec![
                (
                    format!(
                        "{origin}{PROTECTED_PREFIX}{}",
                        server.path().trim_end_matches('/')
                    ),
                    own,
                ),
                (format!("{origin}{PROTECTED_PREFIX}"), origin.clone()),
            ],
        };
        let mut document = None;
        for (lookup, resource) in lookups {
            let answer = self.fetch(&lookup).await?;
            if answer.status() != http::StatusCode::OK {
                continue;
            }
            let read: ResourceDocument =
                serde_json::from_slice(answer.body()).map_err(|_| refused())?;
            if read.resource.trim_end_matches('/') != resource {
                return Err(refused());
            }
            document = Some(read);
            break;
        }
        let document = document.ok_or_else(refused)?;
        let issuer = document
            .authorization_servers
            .iter()
            .filter(|s| Url::parse(s).is_ok_and(|u| secure(&u)))
            .filter_map(|s| s.parse::<ZitadelIssuer>().ok())
            .find(|i| self.issuers.as_ref().is_none_or(|a| a.contains(i)))
            .ok_or(ZitadelAuthError::IssuerNotAllowed)?;
        let mut scopes = words(parameter(answered, "scope").as_ref());
        if scopes.is_empty() {
            scopes = document.scopes_supported;
        }
        Ok((
            self.login_server(&issuer).await?,
            self.keep_allowed(&scopes),
        ))
    }

    async fn login_server(&self, issuer: &ZitadelIssuer) -> Result<ZitadelServerMetadata> {
        let refused = || ZitadelAuthError::server_refused(None, None);
        let url = Url::parse(issuer.as_str()).map_err(|_| refused())?;
        let origin = url.origin().ascii_serialization();
        let path = url.path().trim_end_matches('/');
        let mut addresses = vec![
            format!("{origin}/.well-known/oauth-authorization-server{path}"),
            format!("{origin}/.well-known/openid-configuration{path}"),
        ];
        if !path.is_empty() {
            addresses.push(format!("{origin}{path}/.well-known/openid-configuration"));
        }
        for address in addresses {
            let answer = self.fetch(&address).await?;
            if answer.status() != http::StatusCode::OK {
                continue;
            }
            let metadata: ZitadelServerMetadata =
                serde_json::from_slice(answer.body()).map_err(|_| refused())?;
            metadata.check(issuer)?;
            if !metadata
                .code_challenge_methods_supported
                .iter()
                .any(|m| m == "S256")
                || metadata.authorization_endpoint.is_none()
                || metadata.token_endpoint.is_none()
            {
                return Err(refused());
            }
            return Ok(metadata);
        }
        Err(refused())
    }

    async fn register(
        &self,
        server: &ZitadelServerMetadata,
        mcp: &Url,
    ) -> Result<ZitadelRegisteredClient> {
        self.registered(server, mcp, false).await
    }

    /// A service needs a client with a secret or a signed key (client credentials extension).
    async fn registered(
        &self,
        server: &ZitadelServerMetadata,
        mcp: &Url,
        confidential: bool,
    ) -> Result<ZitadelRegisteredClient> {
        let config = self.auth.config();
        let default: Vec<Arc<dyn ZitadelRegistration>>;
        let registrations = if let Some(list) = &self.registrations {
            list
        } else {
            // Another server could name the issuer of the application to get its client.
            default = if self.app_client_servers.contains(&mcp.origin()) {
                let fixed = ZitadelFixedRegistration::new(
                    config.issuer().clone(),
                    config.client_id.clone(),
                )
                .credential(self.auth.token_client().credential());
                vec![Arc::new(fixed)]
            } else {
                Vec::new()
            };
            &default
        };
        for registration in registrations {
            if let Some(client) = registration.client(server).await? {
                if !confidential {
                    return Ok(client);
                }
                if client.credential.is_public() {
                    return Err(ZitadelAuthError::config_invalid("credential"));
                }
                let methods = &server.token_endpoint_auth_methods_supported;
                let taken = methods.is_empty()
                    || methods
                        .iter()
                        .any(|m| m == "client_secret_basic" || m == "private_key_jwt");
                return if taken {
                    Ok(client)
                } else {
                    Err(ZitadelAuthError::server_refused(None, None))
                };
            }
        }
        Err(ZitadelAuthError::server_refused(None, None))
    }

    async fn request(
        &self,
        server: &ZitadelServerMetadata,
        client: &ZitadelRegisteredClient,
        grant: &dyn ZitadelGrant,
    ) -> Result<ZitadelTokenSet> {
        let issuer: ZitadelIssuer = server
            .issuer
            .parse()
            .map_err(|_| ZitadelAuthError::server_refused(None, None))?;
        let discovery =
            ZitadelDiscovery::given(issuer.clone(), self.services.clone(), server.clone())?;
        ZitadelTokenClient::new(
            issuer,
            client.client_id.clone(),
            Arc::clone(&client.credential),
            discovery,
            self.services.clone(),
        )
        .send(grant)
        .await
    }

    /// Records an attempt and returns the error that carries its address.
    async fn start_login(
        &self,
        owner: &str,
        server: &Url,
        extra: &[String],
        parameters: &[(&str, String)],
        step_ups: u64,
    ) -> ZitadelAuthError {
        match self
            .login_url(owner, server, extra, parameters, step_ups)
            .await
        {
            Ok(url) => ZitadelAuthError::login_required(Some(url)),
            Err(error) => error,
        }
    }

    async fn login_url(
        &self,
        owner: &str,
        server: &Url,
        extra: &[String],
        parameters: &[(&str, String)],
        step_ups: u64,
    ) -> Result<Url> {
        let redirect = self.redirect()?;
        let (metadata, mut scopes) = self.discover(server).await?;
        let client = self.register(&metadata, server).await?;
        scopes.extend_from_slice(extra);
        scopes.extend(self.scopes.iter().map(ToString::to_string));
        if metadata
            .scopes_supported
            .iter()
            .any(|s| s == "offline_access")
        {
            scopes.push("offline_access".into());
        }
        let scopes: Vec<String> = BTreeSet::from_iter(scopes).into_iter().collect();
        let state = self.services.random_token()?;
        let verifier = self.services.random_token()?;
        let challenge = crate::jose::encode(&crate::jose::sha256(verifier.as_bytes()));
        let resource = address(server);
        let attempt = Record {
            owner: owner.to_owned(),
            server: resource.clone(),
            issuer: metadata.issuer.clone(),
            client_id: client.client_id.to_string(),
            scopes: scopes.clone(),
            verifier,
            step_ups,
            ..Record::default()
        };
        self.save(&key(&["attempt", &state]), &attempt, ATTEMPT_LIFE)
            .await?;
        let mut login = metadata.authorization_endpoint()?.clone();
        let mut query: std::collections::BTreeMap<String, String> =
            login.query_pairs().into_owned().collect();
        for (name, value) in parameters {
            query.insert((*name).to_owned(), value.clone());
        }
        for (name, value) in [
            ("response_type", "code".to_owned()),
            ("client_id", client.client_id.to_string()),
            ("redirect_uri", redirect.to_string()),
            ("state", state),
            ("code_challenge", challenge),
            ("code_challenge_method", "S256".to_owned()),
            ("resource", resource),
            ("scope", scopes.join(" ")),
        ] {
            if !value.is_empty() {
                query.insert(name.to_owned(), value);
            }
        }
        login.query_pairs_mut().clear().extend_pairs(&query);
        Ok(login)
    }
}

/// Logs users in at MCP servers that are not known in advance. `C` is the streaming client.
pub struct ZitadelMcpClient<C = ZitadelDefaultStream> {
    settings: Arc<Settings>,
    stream: C,
}

#[cfg(feature = "reqwest")]
impl ZitadelMcpClient {
    /// A client on a `reqwest` client that reaches public addresses only.
    ///
    /// # Errors
    /// `config_invalid` when the protected `reqwest` client cannot be made.
    pub fn new(auth: &ZitadelAuth) -> Result<Self> {
        let allowed: Arc<[String]> = auth.private_hosts().into();
        let stream = guarded_reqwest(allowed)
            .map_err(|_| ZitadelAuthError::config_invalid("http_client"))?;
        let mut client = Self::with_client(auth, stream);
        if let Some(settings) = Arc::get_mut(&mut client.settings) {
            settings.guard.resolve = auth.own_transport();
        }
        Ok(client)
    }
}

impl<C> ZitadelMcpClient<C>
where
    C: StreamableHttpClient + Sync,
{
    /// Another streaming client. It connects on its own, so it must check the address that it
    /// connects to and follow no redirect.
    #[must_use]
    pub fn with_client(auth: &ZitadelAuth, client: C) -> Self {
        let allowed: Arc<[String]> = auth.private_hosts().into();
        let services = auth.services();
        #[allow(unused_mut)]
        let mut guard = Guard {
            inner: Arc::clone(&services.http_client),
            allowed,
            resolve: true,
        };
        #[cfg(feature = "reqwest")]
        if !auth.own_transport()
            && let Ok(own) = guarded_reqwest(Arc::clone(&guard.allowed))
        {
            guard.inner = Arc::new(crate::port::ZitadelReqwestClient::from_client(own));
            guard.resolve = false;
        }
        let mut guarded = services.clone();
        guarded.http_client = Arc::new(guard.clone());
        let store = Arc::new(ZitadelMemoryTokenStore::new(Arc::clone(&services.clock)));
        Self {
            settings: Arc::new(Settings {
                auth: auth.clone(),
                services: guarded,
                guard: Guard {
                    resolve: true,
                    ..guard
                },
                registrations: None,
                store,
                redirect: None,
                scopes: Vec::new(),
                server_scopes: None,
                issuers: None,
                own_secret: own_secret(),
                foreign_store: false,
                app_client_servers: Vec::new(),
                max_step_ups: 2,
            }),
            stream: client,
        }
    }

    fn change(mut self, change: impl FnOnce(&mut Settings)) -> Self {
        // A connection that is open already keeps the settings that it was made with.
        change(Arc::make_mut(&mut self.settings));
        self
    }

    /// A way to get a client ID. The first call replaces the default.
    #[must_use]
    pub fn registration(self, registration: impl ZitadelRegistration + 'static) -> Self {
        self.change(|s| {
            s.registrations
                .get_or_insert_default()
                .push(Arc::new(registration));
        })
    }

    /// Another place for attempts and tokens. A store other than
    /// [`ZitadelMemoryTokenStore`] needs the secrets of the web login, or else the client
    /// refuses with `config_invalid`.
    #[must_use]
    pub fn store<S: ZitadelTokenStore + 'static>(self, store: S) -> Self {
        let kind = TypeId::of::<S>();
        let memory = kind == TypeId::of::<ZitadelMemoryTokenStore>()
            || kind == TypeId::of::<Arc<ZitadelMemoryTokenStore>>();
        self.change(|s| {
            s.foreign_store = !memory;
            s.store = Arc::new(store);
        })
    }

    /// The callback address, instead of the one of the settings.
    #[must_use]
    pub fn redirect_url(self, url: Url) -> Self {
        self.change(|s| s.redirect = Some(url))
    }

    /// Further scopes of every login.
    #[must_use]
    pub fn scopes(self, scopes: impl IntoIterator<Item = ZitadelScope>) -> Self {
        self.change(|s| s.scopes = scopes.into_iter().collect())
    }

    /// The scopes that an MCP server may ask for, in its discovery document or in a
    /// challenge. Without it a server may ask for every scope except the reserved
    /// `urn:zitadel:`, `team:` and `idp:` ones, which give access to ZITADEL and to other
    /// projects, or choose the team and the login. With it, only the listed scopes are taken
    /// from a server, and a listed reserved scope is taken too. It does not limit
    /// [`scopes`](Self::scopes).
    #[must_use]
    pub fn server_scopes(self, scopes: impl IntoIterator<Item = ZitadelScope>) -> Self {
        self.change(|s| s.server_scopes = Some(scopes.into_iter().collect()))
    }

    /// The accepted login servers. Default: every `https` one. An empty list accepts none.
    #[must_use]
    pub fn allowed_issuers(self, issuers: impl IntoIterator<Item = ZitadelIssuer>) -> Self {
        self.change(|s| s.issuers = Some(issuers.into_iter().collect()))
    }

    /// The MCP servers, as origins such as `https://mcp.example.com`, at which the client
    /// uses the client ID and credential of the application. Default: none. It does not
    /// limit a [`registration`](Self::registration).
    ///
    /// # Errors
    /// `config_invalid` for an entry that is not an `https` origin, or an `http` origin of
    /// `localhost`, `127.0.0.1` or `[::1]`.
    pub fn app_client_servers<S: AsRef<str>>(
        self,
        servers: impl IntoIterator<Item = S>,
    ) -> Result<Self> {
        let origins = servers
            .into_iter()
            .map(|server| origin(server.as_ref()))
            .collect::<Result<Vec<_>>>()?;
        Ok(self.change(|s| s.app_client_servers = origins))
    }

    /// How many new logins one operation can start. Default 2.
    #[must_use]
    pub fn max_step_ups(self, max: u64) -> Self {
        self.change(|s| s.max_step_ups = max)
    }

    fn transport(&self, owner: &str, server: Url, service: bool) -> ZitadelMcpTransportClient<C> {
        ZitadelMcpTransportClient {
            client: self.stream.clone(),
            link: Arc::new(Link {
                settings: Arc::clone(&self.settings),
                owner: owner.to_owned(),
                server,
                service,
                cached: tokio::sync::Mutex::default(),
            }),
        }
    }

    /// The client of the MCP server with the token of the owner.
    ///
    /// # Errors
    /// `login_required` with the login address when there is no token.
    pub async fn connect(&self, server: &str, owner: &str) -> Result<ZitadelMcpTransportClient<C>> {
        if owner.is_empty() {
            return Err(ZitadelAuthError::config_invalid("owner"));
        }
        let url = canonical(server)?;
        let settings = &self.settings;
        let stored = settings
            .load(&key(&["token", owner, &address(&url)]))
            .await?;
        let usable = stored
            .is_some_and(|r| !r.refresh.is_empty() || settings.services.unix_now() < r.expires);
        if !usable {
            return Err(settings.start_login(owner, &url, &[], &[], 0).await);
        }
        Ok(self.transport(owner, url, false))
    }

    /// Completes the login at the callback of the platform. The owner must be the one who
    /// started it.
    ///
    /// # Errors
    /// `callback_invalid` for an unknown attempt or another owner, `issuer_mismatch` for an
    /// answer of another server.
    pub async fn finish(
        &self,
        request: &http::request::Parts,
        owner: &str,
    ) -> Result<ZitadelMcpTransportClient<C>> {
        let invalid = || ZitadelAuthError::CallbackInvalid;
        let query: HashMap<String, String> =
            url::form_urlencoded::parse(request.uri.query().unwrap_or_default().as_bytes())
                .into_owned()
                .collect();
        let state = query.get("state").filter(|s| !s.is_empty());
        let (Some(state), false) = (state, owner.is_empty()) else {
            return Err(invalid());
        };
        let settings = &self.settings;
        let taken = settings.store.take(&key(&["attempt", state])).await?;
        let mut attempt = settings
            .open(taken)?
            .filter(|a| a.owner == owner)
            .ok_or_else(invalid)?;
        let url = canonical(&attempt.server)?;
        let issuer: ZitadelIssuer = attempt.issuer.parse().map_err(|_| invalid())?;
        let metadata = settings.login_server(&issuer).await?;
        let answered = query.get("iss");
        if (answered.is_none() && metadata.authorization_response_iss_parameter_supported)
            || answered.is_some_and(|iss| *iss != attempt.issuer)
        {
            return Err(ZitadelAuthError::IssuerMismatch);
        }
        if query.contains_key("error") {
            return Err(ZitadelAuthError::login_refused(
                "the login server refused the login",
            ));
        }
        let code = query
            .get("code")
            .filter(|c| !c.is_empty())
            .ok_or_else(invalid)?;
        let client = settings.register(&metadata, &url).await?;
        if client.client_id.as_str() != attempt.client_id {
            return Err(invalid());
        }
        let resource: ZitadelResourceUrl = attempt.server.parse()?;
        let grant = ZitadelCodeGrant::new(code, &attempt.verifier, &settings.redirect()?)
            .resource(resource);
        let set = settings.request(&metadata, &client, &grant).await?;
        attempt.verifier.clear();
        attempt.keep(&set);
        // A renewal that runs now must not replace the new login.
        let name = key(&["token", owner, &attempt.server]);
        let limit = settings.services.timeout * 3;
        let lease = settings.services.locker.lock(&name, limit, limit).await?;
        let saved = settings.save(&name, &attempt, RECORD_LIFE).await;
        lease.release().await;
        saved?;
        Ok(self.transport(owner, url, false))
    }

    /// A client that uses a token without a user (client credentials).
    pub async fn connect_service(
        &self,
        server: &ZitadelResourceUrl,
    ) -> Result<ZitadelMcpTransportClient<C>> {
        let url = canonical(server.as_str())?;
        let (metadata, _) = self.settings.discover(&url).await?;
        self.settings.registered(&metadata, &url, true).await?;
        Ok(self.transport("", url, true))
    }
}

/// True when a server can read the path of the address in another way than it looks.
pub(super) fn disguised(url: &str) -> bool {
    let path = url
        .split(['?', '#'])
        .next()
        .unwrap_or_default()
        .to_ascii_lowercase();
    path.contains('\\')
        || path.contains("%2f")
        || path.contains("%5c")
        || path
            .split('/')
            .any(|s| matches!(s.replace("%2e", ".").as_str(), "." | ".."))
}

/// True when the address is the server or below its path.
fn within(server: &Url, url: &str) -> bool {
    if disguised(url) {
        return false;
    }
    Url::parse(url).is_ok_and(|u| {
        let path = server.path().trim_end_matches('/');
        u.origin() == server.origin()
            && (u.path().trim_end_matches('/') == path || u.path().starts_with(&format!("{path}/")))
    })
}

struct Link {
    settings: Arc<Settings>,
    owner: String,
    server: Url,
    service: bool,
    cached: tokio::sync::Mutex<Record>,
}

impl Link {
    fn covers(&self, url: &str) -> bool {
        within(&self.server, url)
    }

    fn name(&self) -> String {
        key(&["token", &self.owner, &address(&self.server)])
    }

    /// A usable token. A token equal to `rejected` is renewed.
    async fn token(&self, rejected: &str) -> Result<Record> {
        let settings = &self.settings;
        let fresh = |r: &Record| {
            !r.access.is_empty()
                && r.access != rejected
                && settings.services.unix_now() + 30 < r.expires
        };
        if self.service {
            let mut cached = self.cached.lock().await;
            if fresh(&cached) {
                return Ok(cached.clone());
            }
            let (metadata, scopes) = settings.discover(&self.server).await?;
            let client = settings.registered(&metadata, &self.server, true).await?;
            let scopes = scopes
                .iter()
                .filter_map(|s| s.parse().ok())
                .chain(settings.scopes.iter().cloned())
                .collect();
            let resource = address(&self.server).parse()?;
            let grant = ZitadelServiceGrant::new(scopes, vec![resource]);
            let set = settings.request(&metadata, &client, &grant).await?;
            cached.keep(&set);
            return Ok(cached.clone());
        }
        let name = self.name();
        let limit = settings.services.timeout * 3;
        let lease = settings.services.locker.lock(&name, limit, limit).await?;
        let renewed = self.renew(&name, rejected).await;
        lease.release().await;
        renewed
    }

    /// Reads the record again inside the lock, because another worker can have renewed it.
    async fn renew(&self, name: &str, rejected: &str) -> Result<Record> {
        let settings = &self.settings;
        let fresh = |r: &Record| {
            !r.access.is_empty()
                && r.access != rejected
                && settings.services.unix_now() + 30 < r.expires
        };
        let record = settings.load(name).await?;
        if let Some(record) = &record
            && fresh(record)
        {
            return Ok(record.clone());
        }
        let login = || settings.start_login(&self.owner, &self.server, &[], &[], 0);
        let Some(mut record) = record.filter(|r| !r.refresh.is_empty()) else {
            return Err(login().await);
        };
        let issuer: ZitadelIssuer = record
            .issuer
            .parse()
            .map_err(|_| ZitadelAuthError::server_refused(None, None))?;
        let metadata = settings.login_server(&issuer).await?;
        let client = settings.register(&metadata, &self.server).await?;
        // A refresh token goes only to the client that got it.
        if client.client_id.as_str() != record.client_id {
            return Err(login().await);
        }
        let resource = address(&self.server).parse()?;
        let grant = ZitadelRefreshGrant::new(ZitadelRefreshToken::new(record.refresh.clone()))
            .resource(resource);
        match settings.request(&metadata, &client, &grant).await {
            Ok(set) => record.keep(&set),
            Err(ZitadelAuthError::ServerRefused {
                server_error: Some(error),
                ..
            }) if error == "invalid_grant" => return Err(login().await),
            Err(ZitadelAuthError::RenewalRefused) => return Err(login().await),
            Err(error) => return Err(error),
        }
        settings.save(name, &record, RECORD_LIFE).await?;
        Ok(record)
    }

    /// Changes the count of new logins, and nothing else of the stored token.
    async fn count(&self, step_ups: u64) -> Result<()> {
        let settings = &self.settings;
        let name = self.name();
        let limit = settings.services.timeout;
        let lease = settings.services.locker.lock(&name, limit, limit).await?;
        let written = async {
            if let Some(mut record) = settings.load(&name).await? {
                record.step_ups = step_ups;
                settings.save(&name, &record, RECORD_LIFE).await?;
            }
            Ok(())
        }
        .await;
        lease.release().await;
        written
    }

    /// The answer to a refusal of the server: a new login, or the end. Only a missing scope
    /// counts against the limit, and it counts also when the user never finishes the login.
    async fn step_up(&self, current: &Record, header: &str, counted: bool) -> ZitadelAuthError {
        if self.service || counted && current.step_ups >= self.settings.max_step_ups {
            return ZitadelAuthError::permission_missing(Vec::new());
        }
        let step_ups = current.step_ups + u64::from(counted);
        if counted && let Err(error) = self.count(step_ups).await {
            return error;
        }
        let parameters: Vec<(&str, String)> = ["acr_values", "max_age"]
            .into_iter()
            .filter_map(|name| Some((name, parameter(header, name)?)))
            .collect();
        let mut scopes = current.scopes.clone();
        scopes.extend(words(parameter(header, "scope").as_ref()));
        let scopes = self.settings.keep_allowed(&scopes);
        self.settings
            .start_login(&self.owner, &self.server, &scopes, &parameters, step_ups)
            .await
    }
}

/// Why a call of the transport failed.
#[derive(Debug)]
#[non_exhaustive]
pub enum ZitadelMcpClientError<E: std::error::Error + Send + Sync + 'static> {
    /// The login or the token. `login_required` carries the login address.
    Auth(ZitadelAuthError),
    /// The streaming client.
    Client(E),
}

impl<E: std::error::Error + Send + Sync + 'static> std::fmt::Display for ZitadelMcpClientError<E> {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        match self {
            Self::Auth(error) => std::fmt::Display::fmt(error, f),
            Self::Client(error) => std::fmt::Display::fmt(error, f),
        }
    }
}

impl<E: std::error::Error + Send + Sync + 'static> std::error::Error for ZitadelMcpClientError<E> {
    fn source(&self) -> Option<&(dyn std::error::Error + 'static)> {
        match self {
            Self::Auth(error) => error.source(),
            Self::Client(error) => error.source(),
        }
    }
}

impl<E: std::error::Error + Send + Sync + 'static> From<ZitadelAuthError>
    for ZitadelMcpClientError<E>
{
    fn from(error: ZitadelAuthError) -> Self {
        Self::Auth(error)
    }
}

type TransportError<E> = StreamableHttpError<ZitadelMcpClientError<E>>;

fn auth<E: std::error::Error + Send + Sync + 'static>(
    error: ZitadelAuthError,
) -> TransportError<E> {
    StreamableHttpError::Client(ZitadelMcpClientError::Auth(error))
}

/// Keeps the variants that `rmcp` reacts to.
fn lift<E: std::error::Error + Send + Sync + 'static>(
    error: StreamableHttpError<E>,
) -> TransportError<E> {
    use StreamableHttpError as S;
    match error {
        S::Sse(e) => S::Sse(e),
        S::Io(e) => S::Io(e),
        S::Client(e) => S::Client(ZitadelMcpClientError::Client(e)),
        S::HttpStatus(e) => S::HttpStatus(e),
        S::UnexpectedEndOfStream => S::UnexpectedEndOfStream,
        S::UnexpectedServerResponse(e) => S::UnexpectedServerResponse(e),
        S::ResponseBodyTooLarge { max_size } => S::ResponseBodyTooLarge { max_size },
        S::UnexpectedContentType(e) => S::UnexpectedContentType(e),
        S::ServerDoesNotSupportSse => S::ServerDoesNotSupportSse,
        S::ServerDoesNotSupportDeleteSession => S::ServerDoesNotSupportDeleteSession,
        S::TokioJoinError(e) => S::TokioJoinError(e),
        S::Deserialize(e) => S::Deserialize(e),
        S::TransportChannelClosed => S::TransportChannelClosed,
        S::MissingSessionIdInResponse => S::MissingSessionIdInResponse,
        S::AuthRequired(e) => S::AuthRequired(e),
        S::InsufficientScope(e) => S::InsufficientScope(e),
        S::ReservedHeaderConflict(e) => S::ReservedHeaderConflict(e),
        S::SessionExpired => S::SessionExpired,
        S::SessionRecoveryTimeout => S::SessionRecoveryTimeout,
        S::ReinitializationFailed(e) => S::ReinitializationFailed(e),
        S::ControlRequestTimeout => S::ControlRequestTimeout,
        _ => S::UnexpectedServerResponse("unknown transport error".into()),
    }
}

/// The streaming client of one MCP server. It adds and renews the token, and answers 401 and
/// 403 with a new login. It sends the token to that server only.
pub struct ZitadelMcpTransportClient<C = ZitadelDefaultStream> {
    client: C,
    link: Arc<Link>,
}

impl<C: Clone> Clone for ZitadelMcpTransportClient<C> {
    fn clone(&self) -> Self {
        Self {
            client: self.client.clone(),
            link: Arc::clone(&self.link),
        }
    }
}

impl<C: StreamableHttpClient + Sync> ZitadelMcpTransportClient<C> {
    async fn call<T, F, Fut>(
        &self,
        uri: &str,
        given: Option<String>,
        ends_operation: bool,
        send: F,
    ) -> std::result::Result<T, TransportError<C::Error>>
    where
        F: Fn(Option<String>) -> Fut + Send + Sync,
        Fut: Future<Output = std::result::Result<T, StreamableHttpError<C::Error>>> + Send,
    {
        let link = &self.link;
        // The token is for one server, and so is every request of this client.
        drop(given);
        if !link.covers(uri) {
            return Err(auth(ZitadelAuthError::config_invalid("url")));
        }
        let url = Url::parse(uri).map_err(|_| auth(ZitadelAuthError::config_invalid("server")))?;
        link.settings.guard.check(&url).await.map_err(auth)?;
        let current = link.token("").await.map_err(auth)?;
        match send(Some(current.access.clone())).await {
            Ok(answer) => {
                if ends_operation
                    && current.step_ups > 0
                    && !link.service
                    && link.count(0).await.is_err()
                {
                    tracing::warn!("the step-up count was not saved");
                }
                Ok(answer)
            }
            Err(StreamableHttpError::AuthRequired(refused)) => {
                let header = &refused.www_authenticate_header;
                match parameter(header, "error").as_deref() {
                    Some("insufficient_user_authentication") => {
                        Err(auth(link.step_up(&current, header, false).await))
                    }
                    Some("invalid_token") => {
                        let renewed = link.token(&current.access).await.map_err(auth)?;
                        send(Some(renewed.access)).await.map_err(lift)
                    }
                    _ => Err(StreamableHttpError::AuthRequired(refused)),
                }
            }
            Err(StreamableHttpError::InsufficientScope(refused)) => {
                let header = &refused.www_authenticate_header;
                if parameter(header, "error").as_deref() == Some("insufficient_scope") {
                    Err(auth(link.step_up(&current, header, true).await))
                } else {
                    Err(StreamableHttpError::InsufficientScope(refused))
                }
            }
            Err(error) => Err(lift(error)),
        }
    }
}

/// True for a request that a server can answer with a step-up, unlike `initialize` or a list.
/// Only its success ends the operation that needed new logins.
fn challengeable(message: &ClientJsonRpcMessage) -> bool {
    serde_json::to_value(message).is_ok_and(|v| {
        matches!(
            v.get("method").and_then(serde_json::Value::as_str),
            Some("tools/call" | "prompts/get" | "resources/read")
        )
    })
}

type Headers = HashMap<HeaderName, HeaderValue>;
type Events = BoxStream<'static, std::result::Result<Sse, SseError>>;

impl<C> StreamableHttpClient for ZitadelMcpTransportClient<C>
where
    C: StreamableHttpClient + Sync,
{
    type Error = ZitadelMcpClientError<C::Error>;

    async fn post_message(
        &self,
        uri: Arc<str>,
        message: ClientJsonRpcMessage,
        session_id: Option<Arc<str>>,
        auth_header: Option<String>,
        custom_headers: Headers,
    ) -> std::result::Result<StreamableHttpPostResponse, TransportError<C::Error>> {
        self.call(&uri, auth_header, challengeable(&message), |token| {
            self.client.post_message(
                Arc::clone(&uri),
                message.clone(),
                session_id.clone(),
                token,
                custom_headers.clone(),
            )
        })
        .await
    }

    async fn post_message_with_response_limits(
        &self,
        uri: Arc<str>,
        message: ClientJsonRpcMessage,
        session_id: Option<Arc<str>>,
        auth_header: Option<String>,
        custom_headers: Headers,
        limits: StreamableHttpResponseLimits,
    ) -> std::result::Result<StreamableHttpPostResponse, TransportError<C::Error>> {
        self.call(&uri, auth_header, challengeable(&message), |token| {
            self.client.post_message_with_response_limits(
                Arc::clone(&uri),
                message.clone(),
                session_id.clone(),
                token,
                custom_headers.clone(),
                limits,
            )
        })
        .await
    }

    async fn delete_session(
        &self,
        uri: Arc<str>,
        session_id: Arc<str>,
        auth_header: Option<String>,
        custom_headers: Headers,
    ) -> std::result::Result<(), TransportError<C::Error>> {
        self.call(&uri, auth_header, false, |token| {
            self.client.delete_session(
                Arc::clone(&uri),
                Arc::clone(&session_id),
                token,
                custom_headers.clone(),
            )
        })
        .await
    }

    async fn get_stream(
        &self,
        uri: Arc<str>,
        session_id: Option<Arc<str>>,
        last_event_id: Option<String>,
        auth_header: Option<String>,
        custom_headers: Headers,
    ) -> std::result::Result<Events, TransportError<C::Error>> {
        self.call(&uri, auth_header, false, |token| {
            self.client.get_stream(
                Arc::clone(&uri),
                session_id.clone(),
                last_event_id.clone(),
                token,
                custom_headers.clone(),
            )
        })
        .await
    }

    async fn get_stream_with_max_sse_event_size(
        &self,
        uri: Arc<str>,
        session_id: Option<Arc<str>>,
        last_event_id: Option<String>,
        auth_header: Option<String>,
        custom_headers: Headers,
        max_sse_event_size: usize,
    ) -> std::result::Result<Events, TransportError<C::Error>> {
        self.call(&uri, auth_header, false, |token| {
            self.client.get_stream_with_max_sse_event_size(
                Arc::clone(&uri),
                session_id.clone(),
                last_event_id.clone(),
                token,
                custom_headers.clone(),
                max_sse_event_size,
            )
        })
        .await
    }
}

#[cfg(test)]
#[path = "client_test.rs"]
mod tests;
