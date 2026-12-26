//! The check in front of the MCP endpoint.

use std::collections::HashMap;
use std::convert::Infallible;
use std::future::Future;
use std::pin::Pin;
use std::sync::{Arc, Mutex, PoisonError};
use std::task::{Context, Poll};

use bytes::Bytes;
use http::{HeaderValue, Method, StatusCode, header};
use http_body_util::{BodyExt, Full, Limited};
use rmcp::handler::server::router::prompt::PromptRouter;
use rmcp::handler::server::router::tool::ToolRouter;
use rmcp::model::{MetaObject, Prompt, Tool};
use serde_json::{Value, json};
use url::Url;

use crate::auth::ZitadelAuth;
use crate::authorize::ZitadelAssurance;
use crate::authzen::{ZitadelCelSubset, ZitadelExpressionEvaluator};
use crate::dialect::ZitadelTokenVerifier;
use crate::dialect::{ZitadelPrincipal, ZitadelPrincipalKind};
use crate::failure::{Result, ZitadelAuthError, ZitadelChallenge, ZitadelProblem};
use crate::guard::{ZitadelGuard, ZitadelGuardRequest, ZitadelGuardResult};
use crate::identifier::{
    ZitadelAudience, ZitadelResourceUrl, ZitadelRole, ZitadelScope, ZitadelUserId,
};
use crate::port::{BoxError, ZitadelBody};
use crate::proof::ZitadelProofChecker;
use crate::resource::{ZitadelProtectedResource, ZitadelResourceDocument};
use crate::telemetry::{self, Operation};

use super::coaz::{self, ZitadelCoazEvaluator};
use super::message::{self, Message};
use super::{ZitadelAccess, ZitadelServerCard};

const RESOURCE_PREFIX: &str = "/.well-known/oauth-protected-resource";
const SERVER_PATH: &str = "/.well-known/oauth-authorization-server";
const SESSION: &str = "mcp-session-id";
const MAX_SESSIONS: usize = 10_000;
const DEFAULT_LIMIT: usize = 1024 * 1024;
const PROTOCOL_VERSIONS: [&str; 3] = ["2026-07-28", "2025-11-25", "2025-06-18"];

type ToolMeta = Box<dyn Fn(&str) -> Option<Option<MetaObject>> + Send + Sync>;
type Response = http::Response<ZitadelBody>;

/// The tool of the request, for the URL question.
#[derive(Debug, Clone)]
pub(super) struct CalledTool {
    pub(super) name: String,
    pub(super) arguments: Value,
}

/// The URIs of `subscriptions/listen`. `None` when they are not a list of texts.
pub(super) fn subscribed(message: &Message) -> Option<Vec<String>> {
    let list = match message.params.get("notifications") {
        None | Some(Value::Null) => return Some(Vec::new()),
        Some(Value::Object(n)) => n.get("resourceSubscriptions"),
        Some(_) => return None,
    };
    match list {
        None | Some(Value::Null) => Some(Vec::new()),
        Some(Value::Array(items)) => items
            .iter()
            .map(|v| v.as_str().map(str::to_owned))
            .collect(),
        Some(_) => None,
    }
}

/// A URI matches a template. A variable holds any text, so that more templates match and none
/// is missed.
fn matches(template: &str, uri: &str) -> bool {
    let mut literals = Vec::new();
    let mut rest = template;
    while let Some((before, after)) = rest.split_once('{') {
        let Some((_, next)) = after.split_once('}') else {
            break;
        };
        literals.push(before);
        rest = next;
    }
    literals.push(rest);
    let [first, middle @ .., last] = literals.as_slice() else {
        return template == uri;
    };
    let Some(mut remaining) = uri.strip_prefix(first) else {
        return false;
    };
    for literal in middle {
        let Some(at) = remaining.find(literal) else {
            return false;
        };
        remaining = remaining.get(at + literal.len()..).unwrap_or_default();
    }
    remaining.ends_with(last)
}

/// Methods that a caller without a token can use when listing is anonymous.
fn open(method: &str) -> bool {
    matches!(
        method,
        "initialize"
            | "ping"
            | "server/discover"
            | "tools/list"
            | "prompts/list"
            | "resources/list"
            | "resources/templates/list"
    ) || method.starts_with("notifications/")
}

/// Why the rules of an entry cannot be applied.
enum RuleError {
    Unknown,
    Malformed(ZitadelAuthError),
}

/// The rules of one target of a message.
struct Found {
    rules: Vec<ZitadelAccess>,
    mapping: Option<Vec<serde_json::Map<String, Value>>>,
}

struct Inner {
    auth: ZitadelAuth,
    resource: ZitadelProtectedResource,
    address: Url,
    resource_url: ZitadelResourceUrl,
    metadata_url: Option<Url>,
    audiences: Vec<String>,
    scopes: Vec<String>,
    hosts: Vec<String>,
    mfa_values: Vec<String>,
    body_limit: usize,
    anonymous: bool,
    coaz: Option<Arc<dyn ZitadelCoazEvaluator>>,
    cel: Arc<dyn ZitadelExpressionEvaluator>,
    tool: ToolMeta,
    prompts: Vec<Prompt>,
    listed_tools: Vec<Tool>,
    resources: Vec<(String, ZitadelAccess)>,
    /// Who opened a session. `rmcp` does not bind a session to its caller.
    sessions: Mutex<HashMap<String, Option<ZitadelUserId>>>,
}

/// Collects the settings of a gate.
#[must_use]
pub struct ZitadelMcpGateBuilder {
    auth: ZitadelAuth,
    resource_url: Option<ZitadelResourceUrl>,
    metadata_url: Option<Url>,
    audiences: Vec<ZitadelAudience>,
    scopes: Vec<ZitadelScope>,
    callers: Vec<ZitadelPrincipalKind>,
    proofs: Vec<Arc<dyn ZitadelProofChecker>>,
    verifier: Option<Arc<dyn ZitadelTokenVerifier>>,
    hosts: Vec<String>,
    mfa_values: Option<Vec<String>>,
    body_limit: usize,
    anonymous: bool,
    coaz: Option<Arc<dyn ZitadelCoazEvaluator>>,
    cel: Arc<dyn ZitadelExpressionEvaluator>,
    prompts: Vec<Prompt>,
    listed_tools: Vec<Tool>,
    resources: Vec<(String, ZitadelAccess)>,
}

impl ZitadelMcpGateBuilder {
    /// The public address of the MCP endpoint. Required.
    pub fn resource_url(mut self, address: ZitadelResourceUrl) -> Self {
        self.resource_url = Some(address);
        self
    }

    /// The address of the discovery document, on the origin of the endpoint.
    pub fn metadata_url(mut self, address: Url) -> Self {
        self.metadata_url = Some(address);
        self
    }

    /// Accepted audiences, instead of the address of the endpoint.
    pub fn audiences(mut self, audiences: impl IntoIterator<Item = ZitadelAudience>) -> Self {
        self.audiences = audiences.into_iter().collect();
        self
    }

    /// Scopes that every call with a token needs.
    pub fn scopes(mut self, scopes: impl IntoIterator<Item = ZitadelScope>) -> Self {
        self.scopes = scopes.into_iter().collect();
        self
    }

    /// The accepted kinds of caller. Default: users only.
    pub fn callers(mut self, callers: impl IntoIterator<Item = ZitadelPrincipalKind>) -> Self {
        self.callers = callers.into_iter().collect();
        self
    }

    /// A proof that every request with a token needs.
    pub fn proof(mut self, checker: impl ZitadelProofChecker + 'static) -> Self {
        self.proofs.push(Arc::new(checker));
        self
    }

    /// Another way to check a token, such as `auth.remote_verifier()`.
    pub fn verifier(mut self, verifier: impl ZitadelTokenVerifier + 'static) -> Self {
        self.verifier = Some(Arc::new(verifier));
        self
    }

    /// The accepted `Host` headers. Default: the host of the endpoint.
    pub fn hosts(mut self, hosts: impl IntoIterator<Item = impl Into<String>>) -> Self {
        self.hosts = hosts.into_iter().map(Into::into).collect();
        self
    }

    /// The `acr` values that count as two factors.
    pub fn mfa_acr_values(mut self, values: impl IntoIterator<Item = impl Into<String>>) -> Self {
        self.mfa_values = Some(values.into_iter().map(Into::into).collect());
        self
    }

    /// The largest request body, from 64 KiB to 16 MiB. Default 1 MiB.
    pub fn body_limit(mut self, bytes: usize) -> Self {
        self.body_limit = bytes;
        self
    }

    /// Lets callers without a token list the entries. Default true.
    pub fn anonymous_listing(mut self, allowed: bool) -> Self {
        self.anonymous = allowed;
        self
    }

    /// Asks a policy engine about every request with a token.
    pub fn coaz(mut self, evaluator: impl ZitadelCoazEvaluator + 'static) -> Self {
        self.coaz = Some(Arc::new(evaluator));
        self
    }

    /// Fills the mapping expressions, instead of the CEL subset.
    pub fn expression_evaluator(
        mut self,
        evaluator: impl ZitadelExpressionEvaluator + 'static,
    ) -> Self {
        self.cel = Arc::new(evaluator);
        self
    }

    /// Names the scopes of tool rules in the metadata. The rules themselves are always read
    /// from the server, also without this.
    #[allow(clippy::needless_pass_by_value)]
    pub fn tools<S: Send + Sync + 'static>(mut self, router: ToolRouter<S>) -> Self {
        self.listed_tools = router.list_all();
        self
    }

    /// Where the rules of prompts are read.
    #[allow(clippy::needless_pass_by_value)]
    pub fn prompts<S: Send + Sync + 'static>(mut self, router: PromptRouter<S>) -> Self {
        self.prompts = router.list_all();
        self
    }

    /// The rules of resources, by URI or URI template.
    pub fn resource_rules(
        mut self,
        rules: impl IntoIterator<Item = (impl Into<String>, ZitadelAccess)>,
    ) -> Self {
        self.resources = rules.into_iter().map(|(t, r)| (t.into(), r)).collect();
        self
    }

    /// Checks the settings and builds the gate. `factory` is the one of `rmcp`; the gate calls
    /// it once and reads the rules of tools from that server.
    ///
    /// # Errors
    /// `config_invalid` for a wrong setting or a factory that fails.
    pub fn build<F, S>(self, factory: F) -> Result<ZitadelMcpGate>
    where
        F: Fn() -> std::result::Result<S, std::io::Error> + Clone + Send + Sync + 'static,
        S: rmcp::ServerHandler,
    {
        let resource_url = self
            .resource_url
            .ok_or_else(|| ZitadelAuthError::config_invalid("resource_url"))?;
        let address = Url::parse(resource_url.as_str())?;
        if !(64 * 1024..=16 * 1024 * 1024).contains(&self.body_limit) {
            return Err(ZitadelAuthError::config_invalid("body_limit"));
        }
        if self
            .metadata_url
            .as_ref()
            .is_some_and(|m| m.origin() != address.origin())
        {
            return Err(ZitadelAuthError::config_invalid("metadata_url"));
        }
        if self.callers.is_empty() {
            return Err(ZitadelAuthError::config_invalid("callers"));
        }
        let public = |r: &ZitadelAccess| r.public;
        if !self.anonymous && self.resources.iter().any(|(_, r)| public(r)) {
            return Err(ZitadelAuthError::config_invalid(ZitadelAccess::KEY));
        }
        let mut resource = self
            .auth
            .resource(resource_url.clone())
            .callers(self.callers.iter().copied())
            .scopes(self.scopes.iter().cloned());
        if !self.audiences.is_empty() {
            resource = resource.audiences(self.audiences.clone());
            tracing::warn!("the MCP server accepts a shared audience");
        }
        if let Some(verifier) = self.verifier {
            resource = resource.verifier(verifier);
        }
        resource.proofs.extend(self.proofs);
        let server = factory().map_err(|_| ZitadelAuthError::config_invalid("server factory"))?;
        let hosts = if self.hosts.is_empty() {
            let host = address.host_str().unwrap_or_default();
            vec![
                address
                    .port()
                    .map_or_else(|| host.to_owned(), |port| format!("{host}:{port}")),
            ]
        } else {
            self.hosts
        };
        let mfa_values = self
            .mfa_values
            .unwrap_or_else(|| self.auth.mfa_values().to_vec());
        Ok(ZitadelMcpGate {
            inner: Arc::new(Inner {
                auth: self.auth,
                resource,
                address,
                resource_url,
                metadata_url: self.metadata_url,
                audiences: self.audiences.iter().map(ToString::to_string).collect(),
                scopes: self.scopes.iter().map(ToString::to_string).collect(),
                hosts,
                mfa_values,
                body_limit: self.body_limit,
                anonymous: self.anonymous,
                coaz: self.coaz,
                cel: self.cel,
                tool: Box::new(move |name| server.get_tool(name).map(|t| t.meta)),
                prompts: self.prompts,
                listed_tools: self.listed_tools,
                resources: self.resources,
                sessions: Mutex::default(),
            }),
        })
    }
}

/// The policy enforcement point in front of one MCP endpoint. It is a `tower::Layer` around the
/// service of `rmcp`, and it answers its well-known paths itself.
#[derive(Clone)]
pub struct ZitadelMcpGate {
    inner: Arc<Inner>,
}

/// A document that the gate serves, for a router that routes by path.
#[derive(Clone)]
pub struct ZitadelMcpDocument {
    gate: ZitadelMcpGate,
    kind: Kind,
}

#[derive(Clone)]
enum Kind {
    Resource,
    Server,
    Card(Box<ZitadelServerCard>),
    Catalog(Vec<String>),
}

fn status(code: StatusCode) -> Response {
    let mut response = http::Response::new(ZitadelBody::empty());
    *response.status_mut() = code;
    response
}

fn json_answer(content_type: &'static str, value: &Value) -> Response {
    let mut response = http::Response::new(ZitadelBody::from(Bytes::from(value.to_string())));
    let headers = response.headers_mut();
    headers.insert(header::CONTENT_TYPE, HeaderValue::from_static(content_type));
    headers.insert(
        header::ACCESS_CONTROL_ALLOW_ORIGIN,
        HeaderValue::from_static("*"),
    );
    response
}

fn rpc_error(id: Option<&Value>, code: i64, reason: &str) -> Response {
    json_answer(
        "application/json",
        &json!({"jsonrpc": "2.0", "id": id, "error": {"code": code, "message": reason}}),
    )
}

impl ZitadelMcpGate {
    /// Uses the settings of the application.
    pub fn builder(auth: &ZitadelAuth) -> ZitadelMcpGateBuilder {
        ZitadelMcpGateBuilder {
            auth: auth.clone(),
            resource_url: None,
            metadata_url: None,
            audiences: Vec::new(),
            scopes: Vec::new(),
            callers: vec![ZitadelPrincipalKind::User],
            proofs: Vec::new(),
            verifier: None,
            hosts: Vec::new(),
            mfa_values: None,
            body_limit: DEFAULT_LIMIT,
            anonymous: true,
            coaz: None,
            cel: Arc::new(ZitadelCelSubset),
            prompts: Vec::new(),
            listed_tools: Vec::new(),
            resources: Vec::new(),
        }
    }

    pub(super) fn auth(&self) -> &ZitadelAuth {
        &self.inner.auth
    }

    pub(super) fn address(&self) -> &Url {
        &self.inner.address
    }

    fn document_of(&self, kind: Kind) -> ZitadelMcpDocument {
        ZitadelMcpDocument {
            gate: self.clone(),
            kind,
        }
    }

    /// The protected resource metadata (RFC 9728).
    pub fn metadata(&self) -> ZitadelMcpDocument {
        self.document_of(Kind::Resource)
    }

    /// The metadata of the login server, for clients that look for it here.
    pub fn server_metadata(&self) -> ZitadelMcpDocument {
        self.document_of(Kind::Server)
    }

    /// The server card. Mount it at the path of the endpoint plus `/server-card`.
    pub fn server_card(&self, card: ZitadelServerCard) -> ZitadelMcpDocument {
        self.document_of(Kind::Card(Box::new(card)))
    }

    /// `/.well-known/ai-catalog.json`. Without cards it lists the card of this server.
    pub fn ai_catalog(&self, cards: impl IntoIterator<Item = Url>) -> ZitadelMcpDocument {
        let mut cards: Vec<String> = cards.into_iter().map(String::from).collect();
        if cards.is_empty() {
            let address = self.inner.address.as_str().trim_end_matches('/');
            cards.push(format!("{address}/server-card"));
        }
        self.document_of(Kind::Catalog(cards))
    }

    fn resource_document(&self) -> Response {
        let mut document = self.inner.resource.document();
        let rules = self
            .inner
            .prompts
            .iter()
            .filter_map(|p| ZitadelAccess::of(p.meta.as_ref()).ok().flatten())
            .chain(
                self.inner
                    .listed_tools
                    .iter()
                    .filter_map(|t| ZitadelAccess::of(t.meta.as_ref()).ok().flatten()),
            )
            .chain(self.inner.resources.iter().map(|(_, r)| r.clone()));
        let mut scopes: Vec<String> = self.inner.scopes.clone();
        scopes.extend(rules.flat_map(|r| r.scopes));
        scopes.sort();
        scopes.dedup();
        document.scopes_supported = scopes.iter().filter_map(|s| s.parse().ok()).collect();
        serde_json::to_value(&document).map_or_else(
            |_| status(StatusCode::INTERNAL_SERVER_ERROR),
            |value| json_answer("application/json", &value),
        )
    }

    async fn serve_document(&self, kind: &Kind, method: &Method) -> Response {
        if !matches!(*method, Method::GET | Method::HEAD) {
            let mut refused = status(StatusCode::METHOD_NOT_ALLOWED);
            refused
                .headers_mut()
                .insert(header::ALLOW, HeaderValue::from_static("GET, HEAD"));
            return refused;
        }
        match kind {
            Kind::Resource => self.resource_document(),
            Kind::Server => match self.inner.auth.metadata().await {
                Ok(metadata) => serde_json::to_value(metadata.as_ref()).map_or_else(
                    |_| status(StatusCode::SERVICE_UNAVAILABLE),
                    |value| json_answer("application/json", &value),
                ),
                Err(_) => status(StatusCode::SERVICE_UNAVAILABLE),
            },
            Kind::Card(card) => {
                if card.name.is_empty() || card.version.is_empty() || card.description.is_empty() {
                    return status(StatusCode::INTERNAL_SERVER_ERROR);
                }
                let mut value = serde_json::to_value(card).unwrap_or_default();
                if let Some(object) = value.as_object_mut() {
                    object.insert(
                        "remotes".into(),
                        json!([{
                            "type": "streamable-http",
                            "url": self.inner.resource_url.as_str(),
                            "supportedProtocolVersions": PROTOCOL_VERSIONS,
                        }]),
                    );
                }
                json_answer("application/json", &value)
            }
            Kind::Catalog(cards) => {
                let entries: Vec<_> = cards
                    .iter()
                    .map(|c| json!({"identifier": c, "mediaType": "application/mcp-server-card+json", "url": c}))
                    .collect();
                json_answer(
                    "application/ai-catalog+json",
                    &json!({"specVersion": "1.0", "entries": entries}),
                )
            }
        }
    }

    fn host_allowed(&self, parts: &http::request::Parts) -> bool {
        let host = parts
            .headers
            .get(header::HOST)
            .and_then(|v| v.to_str().ok())
            .or_else(|| parts.uri.authority().map(http::uri::Authority::as_str));
        let Some(host) = host else {
            return false;
        };
        let name = host
            .rsplit_once(':')
            .filter(|(_, port)| port.bytes().all(|b| b.is_ascii_digit()))
            .map_or(host, |(name, _)| name);
        self.inner
            .hosts
            .iter()
            .any(|a| a.eq_ignore_ascii_case(host) || a.eq_ignore_ascii_case(name))
    }

    /// The document that a path asks for.
    fn well_known(&self, path: &str) -> Option<Kind> {
        let own = self.inner.metadata_url.as_ref().map_or_else(
            || {
                format!(
                    "{RESOURCE_PREFIX}{}",
                    self.inner.address.path().trim_end_matches('/')
                )
            },
            |m| m.path().to_owned(),
        );
        if path == own {
            return Some(Kind::Resource);
        }
        (path == SERVER_PATH).then_some(Kind::Server)
    }

    /// A refusal that tells the client where to log in.
    fn challenge(&self, code: StatusCode, challenge: ZitadelChallenge) -> Response {
        let address = self
            .inner
            .metadata_url
            .clone()
            .or_else(|| ZitadelResourceDocument::address(&self.inner.resource_url).ok());
        let challenge = match address {
            Some(address) => challenge.with("resource_metadata", address.as_str()),
            None => challenge,
        };
        let mut response = status(code);
        response
            .headers_mut()
            .insert(header::WWW_AUTHENTICATE, challenge.header_value());
        response
    }

    fn entry(&self, message: &Message) -> std::result::Result<Found, RuleError> {
        let bad = RuleError::Malformed;
        let none = Found {
            rules: Vec::new(),
            mapping: None,
        };
        let meta = match (message.method.as_str(), message.ref_type.as_str()) {
            ("tools/call", _) => (self.inner.tool)(&message.name).ok_or(RuleError::Unknown)?,
            ("prompts/get", _) | ("completion/complete", "ref/prompt") => self
                .inner
                .prompts
                .iter()
                .find(|p| p.name == message.name)
                .ok_or(RuleError::Unknown)?
                .meta
                .clone(),
            ("resources/read" | "resources/subscribe" | "resources/unsubscribe", _)
            | ("completion/complete", "ref/resource") => {
                // Every matching rule must pass.
                let rules: Vec<_> = self
                    .inner
                    .resources
                    .iter()
                    .filter(|(t, _)| *t == message.uri || matches(t, &message.uri))
                    .map(|(_, r)| r.clone())
                    .collect();
                if rules.is_empty() {
                    return Err(RuleError::Unknown);
                }
                if rules
                    .iter()
                    .any(|r| r.team.as_ref().is_some_and(|t| t.argument.is_some()))
                {
                    return Err(bad(ZitadelAuthError::config_invalid(ZitadelAccess::KEY)));
                }
                return Ok(Found {
                    rules,
                    mapping: None,
                });
            }
            ("completion/complete", _) => return Err(RuleError::Unknown),
            _ => return Ok(none),
        };
        let rule = ZitadelAccess::of(meta.as_ref()).map_err(bad)?;
        if !self.inner.anonymous && rule.as_ref().is_some_and(|r| r.public) {
            return Err(bad(ZitadelAuthError::config_invalid(ZitadelAccess::KEY)));
        }
        let mapping = match &self.inner.coaz {
            Some(_) => coaz::mapping(meta.as_ref(), self.inner.cel.as_ref()).map_err(bad)?,
            None => None,
        };
        Ok(Found {
            rules: rule.into_iter().collect(),
            mapping,
        })
    }

    /// Kind, role, team, scopes and login, in this order.
    fn allow(
        &self,
        principal: &ZitadelPrincipal,
        rule: &ZitadelAccess,
        message: &Message,
    ) -> std::result::Result<(), Response> {
        let forbidden = || status(StatusCode::FORBIDDEN);
        if rule
            .callers
            .as_ref()
            .is_some_and(|c| !c.contains(&principal.kind))
        {
            return Err(forbidden());
        }
        let team = principal.team.as_ref();
        if !rule.roles.is_empty()
            && !rule.roles.iter().any(|role| {
                team.is_some()
                    && role
                        .parse::<ZitadelRole>()
                        .is_ok_and(|role| principal.has_role(&role, team))
            })
        {
            return Err(forbidden());
        }
        if let Some(rule) = rule
            .team
            .as_ref()
            .filter(|t| t.required || t.argument.is_some())
        {
            let team = team.ok_or_else(forbidden)?;
            if let Some(argument) = &rule.argument {
                let named = message
                    .arguments()
                    .and_then(|a| a.get(argument))
                    .and_then(Value::as_str);
                if named != Some(team.as_str()) {
                    return Err(forbidden());
                }
            }
        }
        let has = |scope: &String| {
            scope
                .parse::<ZitadelScope>()
                .is_ok_and(|s| principal.has_scope(&s))
        };
        if !rule.scopes.iter().all(has) {
            return Err(self.challenge(
                StatusCode::FORBIDDEN,
                ZitadelChallenge::bearer()
                    .with("error", "insufficient_scope")
                    .with("scope", rule.scopes.join(" ")),
            ));
        }
        let Some(login) = &rule.login else {
            return Ok(());
        };
        let mut need = ZitadelAssurance::new();
        need.mfa = login.mfa;
        need.max_age_seconds = login.max_age_seconds;
        need.acr.clone_from(&login.acr);
        let now = self.inner.auth.services().unix_now();
        need.check(&principal.claims, &self.inner.mfa_values, now)
            .map_err(|error| {
                ZitadelChallenge::for_error(&error).map_or_else(forbidden, |challenge| {
                    self.challenge(StatusCode::UNAUTHORIZED, challenge)
                })
            })
    }

    /// The policy enforcement point of COAZ. Every doubt refuses the request.
    async fn decide(
        &self,
        principal: &ZitadelPrincipal,
        mapping: Option<Vec<serde_json::Map<String, Value>>>,
        message: &Message,
    ) -> std::result::Result<(), Response> {
        let Some(evaluator) = &self.inner.coaz else {
            return Ok(());
        };
        let method = message.method.as_str();
        if matches!(method, "" | "initialize" | "ping" | "server/discover")
            || method.starts_with("notifications/")
        {
            return Ok(());
        }
        let deny = |code, reason| Err(rpc_error(message.id.as_ref(), code, reason));
        let server = coaz::Server {
            address: self.inner.resource_url.as_str(),
            audiences: &self.inner.audiences,
        };
        let questions = match coaz::questions(
            principal,
            mapping,
            message,
            &server,
            self.inner.cel.as_ref(),
        ) {
            Ok(Some(questions)) => questions,
            Ok(None) => return deny(-32001, "permission_missing"),
            Err(_) => return deny(-32602, "config_invalid"),
        };
        match evaluator.evaluate(&questions).await {
            Ok(answers) if answers.len() == questions.len() => {
                if answers.iter().all(|a| a.allowed) {
                    Ok(())
                } else {
                    deny(-32001, "permission_missing")
                }
            }
            Err(ZitadelAuthError::ConfigInvalid { .. }) => deny(-32602, "config_invalid"),
            _ => {
                tracing::error!("the policy decision point gave no answer");
                deny(-32603, "permission_missing")
            }
        }
    }

    /// Checks the rules of every target of the message.
    fn rules(
        &self,
        principal: Option<&ZitadelPrincipal>,
        message: &Message,
    ) -> std::result::Result<Option<Vec<serde_json::Map<String, Value>>>, Response> {
        let mut targets = vec![message.clone()];
        if message.method == "subscriptions/listen" {
            let uris = subscribed(message).ok_or_else(|| status(StatusCode::BAD_REQUEST))?;
            targets.extend(uris.into_iter().map(|uri| Message {
                method: "resources/subscribe".into(),
                uri,
                ..message.clone()
            }));
        }
        let mut mapping = None;
        for (i, target) in targets.iter().enumerate() {
            let found = self.entry(target);
            if principal.is_none() {
                let public = |f: &Found| !f.rules.is_empty() && f.rules.iter().all(|r| r.public);
                let listed = self.inner.anonymous && open(&target.method);
                let allowed = found
                    .as_ref()
                    .is_ok_and(|f| public(f) || (listed && f.rules.is_empty()));
                if !allowed {
                    let mut challenge = ZitadelChallenge::bearer();
                    if let Ok(found) = &found {
                        let scopes: Vec<_> =
                            found.rules.iter().flat_map(|r| r.scopes.clone()).collect();
                        if !scopes.is_empty() {
                            challenge = challenge.with("scope", scopes.join(" "));
                        }
                    }
                    return Err(self.challenge(StatusCode::UNAUTHORIZED, challenge));
                }
            }
            let found = found.map_err(|error| match error {
                RuleError::Unknown => status(StatusCode::FORBIDDEN),
                RuleError::Malformed(error) => {
                    tracing::error!(
                        code = error.code().as_str(),
                        "an access rule cannot be read"
                    );
                    ZitadelProblem::new("access rule cannot be read", 500).map_or_else(
                        |_| status(StatusCode::INTERNAL_SERVER_ERROR),
                        |problem| problem.to_response().map(ZitadelBody::from),
                    )
                }
            })?;
            if let Some(principal) = principal {
                for rule in found.rules.iter().filter(|r| !r.public) {
                    self.allow(principal, rule, target)?;
                }
            }
            if i == 0 {
                mapping = found.mapping;
            }
        }
        Ok(mapping)
    }

    /// True when the caller may use the session of the request.
    fn session_allowed(&self, id: &str, principal: Option<&ZitadelPrincipal>) -> bool {
        let mut sessions = self
            .inner
            .sessions
            .lock()
            .unwrap_or_else(PoisonError::into_inner);
        let Some(owner) = sessions.get_mut(id) else {
            return false;
        };
        match (owner.as_ref(), principal) {
            (Some(owner), Some(p)) => *owner == p.id,
            // A session without a caller belongs to the first one who logs in.
            (None, Some(p)) => {
                *owner = Some(p.id.clone());
                true
            }
            // Without a caller, only a session that has none.
            (Some(_), None) => false,
            (None, None) => true,
        }
    }

    fn remember(&self, id: &str, principal: Option<&ZitadelPrincipal>) {
        let mut sessions = self
            .inner
            .sessions
            .lock()
            .unwrap_or_else(PoisonError::into_inner);
        // A dropped session gets 404, and the client opens a new one.
        if sessions.len() >= MAX_SESSIONS
            && let Some(any) = sessions.keys().next().cloned()
        {
            sessions.remove(&any);
        }
        sessions.insert(id.to_owned(), principal.map(|p| p.id.clone()));
    }

    fn forget(&self, id: &str) {
        self.inner
            .sessions
            .lock()
            .unwrap_or_else(PoisonError::into_inner)
            .remove(id);
    }

    /// The rules and the policy decision, in one span. The tool is named only when it exists.
    async fn authorize(
        &self,
        principal: Option<&ZitadelPrincipal>,
        message: &Message,
    ) -> std::result::Result<(), Response> {
        let mut operation = Operation::new(
            telemetry::SPAN_MCP_CALL,
            telemetry::span!(telemetry::SPAN_MCP_CALL, mcp.method.name, zitadel.mcp.tool),
        );
        operation.server(self.inner.resource_url.as_str());
        if !message.method.is_empty() {
            operation.set(telemetry::ATTRIBUTE_MCP_METHOD, message.method.clone());
        }
        if message.method == "tools/call" && (self.inner.tool)(&message.name).is_some() {
            operation.set(telemetry::ATTRIBUTE_MCP_TOOL, message.name.clone());
        }
        let outcome = operation
            .run(async {
                let mapping = self.rules(principal, message)?;
                if let Some(principal) = principal {
                    self.decide(principal, mapping, message).await?;
                }
                Ok(())
            })
            .await;
        let refused = outcome.as_ref().err().map_or(Ok(()), |_| {
            Err(ZitadelAuthError::permission_missing(Vec::new()))
        });
        operation.end(&refused);
        outcome
    }

    /// Everything before the service of `rmcp`. The error is the answer of the gate.
    async fn check<B>(
        &self,
        request: http::Request<B>,
    ) -> std::result::Result<(http::Request<ZitadelBody>, Option<ZitadelPrincipal>), Response>
    where
        B: http_body::Body<Data = Bytes> + Send + 'static,
        B::Error: Into<BoxError>,
    {
        let (mut parts, body) = request.into_parts();
        if !self.host_allowed(&parts) {
            return Err(status(StatusCode::MISDIRECTED_REQUEST));
        }
        if let Some(kind) = self.well_known(parts.uri.path()) {
            return Err(self.serve_document(&kind, &parts.method).await);
        }
        let mut message = Message::default();
        let mut bytes = Bytes::new();
        if parts.method == Method::POST {
            bytes = Limited::new(body, self.inner.body_limit)
                .collect()
                .await
                .map_err(|error| {
                    status(if error.is::<http_body_util::LengthLimitError>() {
                        StatusCode::PAYLOAD_TOO_LARGE
                    } else {
                        StatusCode::BAD_REQUEST
                    })
                })?
                .to_bytes();
            message = message::parse(&bytes).ok_or_else(|| status(StatusCode::BAD_REQUEST))?;
        }
        // The token is checked before the rules are read, so that a caller without one learns
        // nothing about the entries.
        let present = parts.headers.contains_key(header::AUTHORIZATION)
            || parts.uri.query().is_some_and(|q| {
                url::form_urlencoded::parse(q.as_bytes()).any(|(k, _)| k == "access_token")
            });
        let mut principal = None;
        if present {
            let mut copy = http::Request::new(()).into_parts().0;
            copy.method = parts.method.clone();
            copy.uri = parts.uri.clone();
            copy.headers = parts.headers.clone();
            let mut guarded = ZitadelGuardRequest::new(copy);
            guarded.body = Some(bytes.clone());
            match self.inner.resource.decide(guarded).await {
                ZitadelGuardResult::Proceed(proceed) => principal = proceed.principal,
                ZitadelGuardResult::Refuse(refuse) => {
                    let mut response = refuse.into_response();
                    if let Some(address) = &self.inner.metadata_url
                        && let Ok(default) =
                            ZitadelResourceDocument::address(&self.inner.resource_url)
                        && let Some(value) = response
                            .headers()
                            .get(header::WWW_AUTHENTICATE)
                            .and_then(|v| v.to_str().ok())
                        && let Ok(value) = value.replace(default.as_str(), address.as_str()).parse()
                    {
                        response
                            .headers_mut()
                            .insert(header::WWW_AUTHENTICATE, value);
                    }
                    return Err(response);
                }
                ZitadelGuardResult::Redirect(_) => {
                    return Err(status(StatusCode::UNAUTHORIZED));
                }
            }
            if principal.is_none() {
                return Err(status(StatusCode::UNAUTHORIZED));
            }
        }
        if let Some(id) = parts.headers.get(SESSION).and_then(|v| v.to_str().ok())
            && !self.session_allowed(id, principal.as_ref())
        {
            return Err(status(StatusCode::NOT_FOUND));
        }
        self.authorize(principal.as_ref(), &message).await?;
        // A caller cannot bring its own values.
        parts.extensions.remove::<ZitadelPrincipal>();
        parts.extensions.remove::<CalledTool>();
        if let Some(principal) = &principal {
            parts.extensions.insert(principal.clone());
        }
        if message.method == "tools/call" {
            parts.extensions.insert(CalledTool {
                name: message.name.clone(),
                arguments: message.params.get("arguments").cloned().unwrap_or_default(),
            });
        }
        let body = ZitadelBody::new(Full::new(bytes));
        Ok((http::Request::from_parts(parts, body), principal))
    }
}

impl<B> tower_service::Service<http::Request<B>> for ZitadelMcpDocument
where
    B: Send + 'static,
{
    type Response = Response;
    type Error = Infallible;
    type Future = Pin<Box<dyn Future<Output = std::result::Result<Response, Infallible>> + Send>>;

    fn poll_ready(&mut self, _: &mut Context<'_>) -> Poll<std::result::Result<(), Infallible>> {
        Poll::Ready(Ok(()))
    }

    fn call(&mut self, request: http::Request<B>) -> Self::Future {
        let document = self.clone();
        let method = request.method().clone();
        Box::pin(async move { Ok(document.gate.serve_document(&document.kind, &method).await) })
    }
}

impl<S> tower_layer::Layer<S> for ZitadelMcpGate {
    type Service = ZitadelMcpGateService<S>;

    fn layer(&self, inner: S) -> Self::Service {
        ZitadelMcpGateService {
            gate: self.clone(),
            inner,
        }
    }
}

/// The service of `rmcp` behind the gate.
#[derive(Clone)]
pub struct ZitadelMcpGateService<S> {
    gate: ZitadelMcpGate,
    inner: S,
}

impl<S, B, R> tower_service::Service<http::Request<B>> for ZitadelMcpGateService<S>
where
    S: tower_service::Service<http::Request<ZitadelBody>, Response = http::Response<R>>,
    S: Clone + Send + 'static,
    S::Error: Into<Infallible>,
    S::Future: Send,
    B: http_body::Body<Data = Bytes> + Send + 'static,
    B::Error: Into<BoxError>,
    R: http_body::Body<Data = Bytes> + Send + 'static,
    R::Error: Into<BoxError>,
{
    type Response = Response;
    type Error = Infallible;
    type Future = Pin<Box<dyn Future<Output = std::result::Result<Response, Infallible>> + Send>>;

    fn poll_ready(&mut self, cx: &mut Context<'_>) -> Poll<std::result::Result<(), Infallible>> {
        self.inner.poll_ready(cx).map_err(Into::into)
    }

    fn call(&mut self, request: http::Request<B>) -> Self::Future {
        let gate = self.gate.clone();
        let clone = self.inner.clone();
        let mut inner = std::mem::replace(&mut self.inner, clone);
        Box::pin(async move {
            let (request, principal) = match gate.check(request).await {
                Ok(checked) => checked,
                Err(answer) => return Ok(answer),
            };
            let ends = (request.method() == Method::DELETE)
                .then(|| request.headers().get(SESSION).cloned())
                .flatten();
            let had_session = request.headers().contains_key(SESSION);
            let response = inner.call(request).await.map_err(Into::into)?;
            if response.status().is_success() {
                if let Some(id) = ends.as_ref().and_then(|v| v.to_str().ok()) {
                    gate.forget(id);
                } else if !had_session
                    && let Some(id) = response
                        .headers()
                        .get(SESSION)
                        .and_then(|v| v.to_str().ok())
                {
                    gate.remember(id, principal.as_ref());
                }
            }
            Ok(response.map(ZitadelBody::new))
        })
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::sync::Arc;

    use rmcp::handler::server::router::prompt::PromptRoute;
    use rmcp::model::{
        CallToolRequestParams, CallToolResponse, CallToolResult, ContentBlock,
        GetPromptRequestParams, GetPromptResponse, GetPromptResult, ListToolsResult,
        PaginatedRequestParams, Tool,
    };
    use rmcp::service::RequestContext;
    use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
    use rmcp::transport::streamable_http_server::{
        StreamableHttpServerConfig, StreamableHttpService,
    };
    use rmcp::{ErrorData, RoleServer, ServerHandler};
    use tower_layer::Layer as _;

    use crate::config::ZitadelAuthConfig;
    use crate::testkit::{ZitadelFakeIssuer, ZitadelFakeUser, ZitadelFixedClock};

    const API: &str = "https://mcp.test/mcp";

    #[derive(Clone)]
    struct Todos {
        rules: Arc<serde_json::Map<String, Value>>,
    }

    impl Todos {
        fn tool(&self, name: &str) -> Option<Tool> {
            let rule = self.rules.get(name)?;
            let mut tool = Tool::new(
                name.to_owned(),
                name.to_owned(),
                serde_json::Map::from_iter([("type".to_owned(), json!("object"))]),
            );
            if !rule.is_null() {
                let mut meta = serde_json::Map::new();
                meta.insert(ZitadelAccess::KEY.to_owned(), rule.clone());
                tool.meta = Some(MetaObject(meta));
            }
            Some(tool)
        }
    }

    #[allow(clippy::unused_async_trait_impl)]
    impl ServerHandler for Todos {
        fn get_tool(&self, name: &str) -> Option<Tool> {
            self.tool(name)
        }

        async fn get_prompt(
            &self,
            _: GetPromptRequestParams,
            _: RequestContext<RoleServer>,
        ) -> std::result::Result<GetPromptResponse, ErrorData> {
            Ok(GetPromptResult::new(Vec::new()).into())
        }

        async fn list_tools(
            &self,
            _: Option<PaginatedRequestParams>,
            _: RequestContext<RoleServer>,
        ) -> std::result::Result<ListToolsResult, ErrorData> {
            Ok(ListToolsResult::with_all_items(
                self.rules.keys().filter_map(|n| self.tool(n)).collect(),
            ))
        }

        async fn call_tool(
            &self,
            _: CallToolRequestParams,
            context: RequestContext<RoleServer>,
        ) -> std::result::Result<CallToolResponse, ErrorData> {
            let who = context
                .extensions
                .get::<http::request::Parts>()
                .and_then(super::super::caller)
                .map_or_else(|| "anonymous".to_owned(), |p| p.id.to_string());
            Ok(CallToolResult::success(vec![ContentBlock::text(format!("caller={who}"))]).into())
        }
    }

    fn vectors() -> Value {
        let file = concat!(
            env!("CARGO_MANIFEST_DIR"),
            "/../auth-testdata/vectors/mcp.json"
        );
        serde_json::from_slice(&std::fs::read(file).unwrap()).unwrap()
    }

    fn application(clock: &ZitadelFixedClock) -> (ZitadelFakeIssuer, ZitadelAuth) {
        let issuer = ZitadelFakeIssuer::new(clock.clone());
        let variables = [
            ("ZITADEL_ISSUER", ZitadelFakeIssuer::ISSUER),
            ("ZITADEL_CLIENT_ID", "client"),
        ]
        .map(|(k, v)| (k.into(), v.into()));
        let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(variables).unwrap())
            .http_client(issuer.clone())
            .clock(clock.clone())
            .build()
            .unwrap();
        (issuer, auth)
    }

    fn user(name: &str, spec: &Value) -> ZitadelFakeUser {
        let team = spec["team"].as_str().unwrap();
        let mut user =
            ZitadelFakeUser::new(name).claim("urn:zitadel:iam:user:resourceowner:id", json!(team));
        for role in spec["roles"].as_array().unwrap() {
            user = user.role(role.as_str().unwrap(), team);
        }
        let scopes: Vec<_> = spec["scopes"]
            .as_array()
            .unwrap()
            .iter()
            .filter_map(Value::as_str)
            .collect();
        user = user.claim("scope", json!(scopes.join(" ")));
        if spec["mfa"] == true {
            user = user.mfa();
        }
        user
    }

    async fn ask(
        service: &mut (
                 impl tower_service::Service<
            http::Request<Full<Bytes>>,
            Response = Response,
            Error = Infallible,
        > + Clone
             ),
        token: Option<&str>,
        body: String,
    ) -> (u16, String) {
        let mut request = http::Request::post("/mcp")
            .header("host", "mcp.test")
            .header("content-type", "application/json")
            .header("accept", "application/json, text/event-stream")
            .header("mcp-protocol-version", "2025-06-18");
        if let Some(token) = token {
            request = request.header("authorization", format!("Bearer {token}"));
        }
        let request = request.body(Full::new(Bytes::from(body))).unwrap();
        let response = service.clone().call(request).await.unwrap();
        let status = response.status().as_u16();
        let header = response
            .headers()
            .get(header::WWW_AUTHENTICATE)
            .and_then(|v| v.to_str().ok())
            .unwrap_or_default()
            .to_owned();
        let body = response.into_body().collect().await.unwrap().to_bytes();
        (
            status,
            format!("{header}{}", String::from_utf8_lossy(&body)),
        )
    }

    #[tokio::test]
    async fn the_shared_cases_hold() {
        let vectors = vectors();
        let clock = ZitadelFixedClock::at(1_800_000_000);
        let (issuer, auth) = application(&clock);
        let todos = Todos {
            rules: Arc::new(vectors["rules"].as_object().unwrap().clone()),
        };
        let factory = {
            let todos = todos.clone();
            move || Ok(todos.clone())
        };
        let rule = |value: &Value| {
            let mut meta = serde_json::Map::new();
            meta.insert(ZitadelAccess::KEY.to_owned(), value.clone());
            MetaObject(meta)
        };
        let mut prompts = PromptRouter::<Todos>::new();
        for (name, value) in vectors["prompts"].as_object().unwrap() {
            let mut prompt = Prompt::new(name.clone(), None::<String>, None);
            prompt.meta = Some(rule(value));
            prompts.add_route(PromptRoute::new_dyn(prompt, |_| {
                Box::pin(async { Ok(GetPromptResult::new(Vec::new()).into()) })
            }));
        }
        let resources = vectors["resources"]
            .as_object()
            .unwrap()
            .iter()
            .map(|(uri, v)| {
                let access = ZitadelAccess::of(Some(&rule(v))).unwrap().unwrap();
                (uri.clone(), access)
            });
        let gate = ZitadelMcpGate::builder(&auth)
            .resource_url(API.parse().unwrap())
            .prompts(prompts)
            .resource_rules(resources)
            .build(factory.clone())
            .unwrap();
        let config = StreamableHttpServerConfig::default()
            .with_legacy_session_mode(false)
            .with_json_response(true)
            .with_allowed_hosts(["mcp.test"]);
        let mut service = gate.layer(StreamableHttpService::new(
            factory,
            Arc::new(LocalSessionManager::default()),
            config,
        ));
        let mut tokens = HashMap::new();
        for (name, spec) in vectors["callers"].as_object().unwrap() {
            let token = issuer.access_token(&user(name, spec), API, 600).await;
            tokens.insert(name.clone(), token);
        }
        for case in vectors["cases"].as_array().unwrap() {
            let body = case["request"]
                .as_str()
                .map_or_else(|| case["body"].to_string(), str::to_owned);
            let token = case["caller"].as_str().map(|c| tokens[c].as_str());
            let (status, text) = ask(&mut service, token, body).await;
            assert_eq!(
                u64::from(status),
                case["status"],
                "{}: {text}",
                case["name"]
            );
            if let Some(part) = case["contains"].as_str() {
                assert!(text.contains(part), "{}: {text}", case["name"]);
            }
        }
        let (status, _) = ask(&mut service, Some("bad"), "{}".to_owned()).await;
        assert_eq!(status, 401);
    }

    #[test]
    fn the_shared_malformed_rules_are_refused() {
        for rule in vectors()["malformedRules"].as_array().unwrap() {
            let mut meta = serde_json::Map::new();
            meta.insert(ZitadelAccess::KEY.to_owned(), rule.clone());
            assert!(
                ZitadelAccess::of(Some(&MetaObject(meta))).is_err(),
                "{rule}"
            );
        }
    }

    #[test]
    fn templates_match_broadly() {
        assert!(matches("todo://{id}", "todo://1/2"));
        assert!(matches("todo://{id}/x{?q}", "todo://1/x"));
        assert!(matches("todo://archive", "todo://archive"));
        assert!(!matches("todo://archive", "todo://archive2"));
        assert!(!matches("todo://{id}/x", "note://1/x"));
    }
}
