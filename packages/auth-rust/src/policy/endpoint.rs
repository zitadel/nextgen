//! The check in front of the MCP endpoint.

use crate::failure::Invalid as _;
use std::any::Any;
use std::collections::{HashMap, VecDeque};
use std::convert::Infallible;
use std::future::Future;
use std::pin::Pin;
use std::sync::{Arc, Mutex, OnceLock, PoisonError, Weak};
use std::task::{Context, Poll, Waker};

use bytes::Bytes;
use http::{HeaderValue, Method, StatusCode, header};
use http_body_util::{BodyExt, Full, Limited};
use rmcp::handler::server::router::prompt::PromptRouter;
use rmcp::handler::server::router::tool::ToolRouter;
use rmcp::model::{Prompt, Tool};
use rmcp::transport::streamable_http_server::session::SessionManager;
use rmcp::transport::streamable_http_server::{StreamableHttpServerConfig, StreamableHttpService};
use serde_json::{Map, Value, json};
use url::Url;

use crate::auth::ZitadelAuth;
use crate::authorize::ZitadelAssurance;
use crate::authzen::ZitadelAuthZenDecider;
use crate::authzen::ZitadelEvaluation;
use crate::authzen::{ZitadelCelSubset, ZitadelExpressionEvaluator};
use crate::dialect::ZitadelTokenVerifier;
use crate::dialect::{ZitadelPrincipal, ZitadelPrincipalKind};
use crate::failure::{
    Result, ZitadelAuthError, ZitadelChallenge, ZitadelErrorCode, ZitadelProblem,
};
use crate::guard::{ZitadelGuard, ZitadelGuardRequest, ZitadelGuardResult};
use crate::identifier::{ZitadelAudience, ZitadelResourceUrl, ZitadelRole, ZitadelScope};
use crate::port::{BoxError, ZitadelBody};
use crate::proof::ZitadelProofChecker;
use crate::proof::dpop::{self, Scheme};
use crate::resource::{ZitadelProtectedResource, ZitadelResourceDocument};
use crate::telemetry::{self, Operation};

use super::coaz::{self, ZitadelCoazEvaluation, ZitadelCoazEvaluator};
use super::filter;
use super::message::{self, Message};
use super::{ZitadelPolicy, ZitadelProof, ZitadelServerCard};

const RESOURCE_PREFIX: &str = "/.well-known/oauth-protected-resource";
const SERVER_PATH: &str = "/.well-known/oauth-authorization-server";
const SESSION: &str = "mcp-session-id";
const MAX_SESSIONS: usize = 10_000;
/// The most sessions whose lists are kept, for a server that answers no list without its session.
const MAX_SESSION_LISTS: usize = 100;
/// The most sessions that were opened without a token.
const MAX_ANONYMOUS: usize = 1000;
/// An anonymous session that is not used for this long no longer counts, in seconds.
const SESSION_TIMEOUT: u64 = 30 * 60;
/// The most resources of one `subscriptions/listen`. With the question about the server it stays
/// within one batch of 20.
const MAX_SUBSCRIPTIONS: usize = 19;
const DEFAULT_LIMIT: usize = 1024 * 1024;
const PROTOCOL_VERSIONS: [&str; 3] = ["2026-07-28", "2025-11-25", "2025-06-18"];

/// The request headers that a web page can send to the endpoint.
const PAGE_HEADERS: &str = "Authorization, Content-Type, Accept, DPoP, Last-Event-ID, \
                            Mcp-Session-Id, Mcp-Protocol-Version, Mcp-Method, Mcp-Name";

type Response = http::Response<ZitadelBody>;

/// The tool of the request, for the URL question.
#[derive(Debug, Clone)]
pub(super) struct CalledTool {
    pub(super) name: String,
    pub(super) arguments: Value,
    /// Whether the client opens links, which it says in the capabilities of the request.
    pub(super) url_mode: bool,
}

/// The origins whose consent pages a tool may link to: the one of the login server, and the
/// `https` origins that the settings list.
fn consent_origins(auth: &ZitadelAuth, listed: &[Url]) -> Result<Vec<url::Origin>> {
    let plain = |origin: &Url| {
        origin.scheme() == "https"
            && origin.username().is_empty()
            && origin.password().is_none()
            && origin.path() == "/"
            && origin.query().is_none()
            && origin.fragment().is_none()
    };
    if !listed.iter().all(plain) {
        return Err(ZitadelAuthError::config_invalid("consent_origins"));
    }
    let login = Url::parse(auth.config().issuer.as_str()).invalid("issuer")?;
    Ok(std::iter::once(login.origin())
        .chain(listed.iter().map(Url::origin))
        .collect())
}

/// The capability of a client to open a link in URL mode, from the `_meta` of a request.
fn url_mode(params: &Map<String, Value>) -> bool {
    params
        .get("_meta")
        .and_then(|meta| meta.get("io.modelcontextprotocol/clientCapabilities"))
        .and_then(|capabilities| capabilities.get("elicitation"))
        .and_then(|elicitation| elicitation.get("url"))
        .is_some()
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
/// What the expansion of one expression of RFC 6570 starts with, and what it cannot hold.
fn expansion(expression: &str) -> (Option<u8>, &'static [u8]) {
    match expression.bytes().next() {
        Some(b'+') => (None, b""),
        Some(b'#') => (Some(b'#'), b""),
        Some(b'/') => (Some(b'/'), b"?#"),
        Some(lead @ (b'.' | b';')) => (Some(lead), b"/?#"),
        Some(lead @ (b'?' | b'&')) => (Some(lead), b"#"),
        _ => (None, b"/?#"),
    }
}

/// True when the URI can be an expansion of the template. It follows every position at once, so
/// that a long URI costs no more than its length for each part.
fn matches(template: &str, uri: &str) -> bool {
    let uri = uri.as_bytes();
    // The ends that the parts so far can have.
    let mut ends = vec![false; uri.len() + 1];
    ends.iter_mut().take(1).for_each(|end| *end = true);
    let mut rest = template;
    loop {
        let split = rest
            .split_once('{')
            .and_then(|(literal, after)| Some((literal, after.split_once('}')?)));
        let literal = split.map_or(rest, |(literal, _)| literal).as_bytes();
        if !literal.is_empty() {
            let mut next = vec![false; uri.len() + 1];
            for (at, _) in ends.iter().enumerate().filter(|(_, end)| **end) {
                if uri.get(at..).is_some_and(|u| u.starts_with(literal))
                    && let Some(end) = next.get_mut(at + literal.len())
                {
                    *end = true;
                }
            }
            ends = next;
        }
        let Some((_, (expression, after))) = split else {
            return ends.last() == Some(&true);
        };
        let (lead, refused) = expansion(expression);
        let mut next = ends.clone();
        let mut inside = false;
        for (at, byte) in uri.iter().enumerate() {
            inside |= ends.get(at) == Some(&true) && lead.is_none_or(|l| l == *byte);
            inside &= !refused.contains(byte);
            if inside && let Some(end) = next.get_mut(at + 1) {
                *end = true;
            }
        }
        ends = next;
        rest = after;
    }
}

/// A host without a user, a default or empty port and a final dot.
fn host_name(scheme: &str, host: &str) -> String {
    let mut host = host.rsplit('@').next().unwrap_or_default();
    let web = matches!(scheme, "http" | "https" | "ws" | "wss" | "file");
    // The port follows the last colon outside of an IPv6 address.
    if web
        && let Some((name, port)) = host.rsplit_once(':')
        && !port.contains(']')
    {
        let default = match scheme {
            "http" | "ws" => Some(80),
            "https" | "wss" => Some(443),
            _ => None,
        };
        if port.is_empty() || default.is_some_and(|d| port.parse() == Ok(d)) {
            host = name;
        }
    }
    let host = host.trim_end_matches('.');
    if web {
        host.to_lowercase()
    } else {
        host.to_owned()
    }
}

/// The URI without query and fragment, and without percent encoding. A server can read the same
/// resource under it.
fn plain(uri: &str) -> String {
    let mut rest = uri.split(['?', '#']).next().unwrap_or_default().as_bytes();
    let mut out = Vec::with_capacity(rest.len());
    while let Some((&byte, after)) = rest.split_first() {
        let decoded = (byte == b'%')
            .then(|| after.split_at_checked(2))
            .flatten()
            .and_then(|(hex, after)| {
                let hex = std::str::from_utf8(hex).ok()?;
                Some((u8::from_str_radix(hex, 16).ok()?, after))
            });
        let (byte, after) = decoded.unwrap_or((byte, after));
        out.push(byte);
        rest = after;
    }
    String::from_utf8_lossy(&out).into_owned()
}

/// True for an address that a handler reads as it is written, so that the rules see what is
/// served: no dot or empty segments, no backslash or fragment, no needless or separator
/// encoding, a lower case scheme and, for a web address, a lower case host. The string itself
/// is read, because a URL parser resolves dot segments first.
fn normal(address: &str) -> bool {
    let Some((scheme, rest)) = address.split_once(':') else {
        return false;
    };
    if !scheme.starts_with(|c: char| c.is_ascii_lowercase())
        || !scheme
            .bytes()
            .all(|b| b.is_ascii_lowercase() || b.is_ascii_digit() || b"+-.".contains(&b))
        || address
            .chars()
            .any(|c| c.is_control() || c == '\\' || c == '#')
    {
        return false;
    }
    let encoded_safely = address.split('%').skip(1).all(|part| {
        part.get(..2)
            .filter(|hex| hex.bytes().all(|b| b.is_ascii_hexdigit()))
            .and_then(|hex| u8::from_str_radix(hex, 16).ok())
            .is_some_and(|byte| {
                !(byte < 0x20
                    || byte == 0x7f
                    || byte.is_ascii_alphanumeric()
                    || b"/\\%-._~".contains(&byte))
            })
    });
    let rest = rest.split('?').next().unwrap_or_default();
    let (authority, path) = match rest.strip_prefix("//") {
        Some(after) => after.split_at(after.find('/').unwrap_or(after.len())),
        None => ("", rest),
    };
    // In other schemes the host is an identifier, whose letter case counts.
    let web = matches!(scheme, "http" | "https" | "ws" | "wss" | "file");
    let host = authority.rsplit('@').next().unwrap_or_default();
    let last = path.split('/').count() - 1;
    encoded_safely
        && !(matches!(host, "." | "..")
            || authority.contains(' ')
            || web && host.chars().any(char::is_uppercase))
        && path.split('/').enumerate().all(|(at, segment)| {
            !(matches!(segment, "." | "..") || segment.is_empty() && at > 0 && at < last)
        })
}

/// The spellings under which a server can read the resource of a URI: as written and without
/// encoding, with no or one slash before the host or path, and with or without a slash at the
/// end. A rule of any of them applies, so a further form can only refuse.
fn forms(uri: &str) -> Vec<String> {
    let other = plain(uri);
    let mut starts = vec![other.clone()];
    if let Some((scheme, rest)) = other.split_once("://") {
        let rest = rest.trim_start_matches('/');
        starts.extend([format!("{scheme}://{rest}"), format!("{scheme}:///{rest}")]);
    }
    let mut forms = vec![uri.to_owned()];
    for start in starts {
        let bare = start.trim_end_matches('/');
        forms.extend([format!("{bare}/"), bare.to_owned(), start]);
    }
    forms
}

/// What a handler can make of an address: the scheme and the names of its host and path,
/// decoded, without the query and without empty and dot parts. A host is read without userinfo,
/// default port and trailing dot.
fn bare(address: &str) -> String {
    let address = plain(address);
    let (scheme, rest) = address.split_once(':').unwrap_or(("", &address));
    let mut names: Vec<String> = rest
        .split('/')
        .filter(|name| !matches!(*name, "" | "." | ".."))
        .map(str::to_owned)
        .collect();
    // The first name after a slash is the host, which has other spellings. One that is empty
    // without them, as in `file://user@/a`, is no host at all.
    while rest.starts_with('/')
        && let Some(first) = names.first_mut()
    {
        *first = host_name(scheme, first);
        if !first.is_empty() {
            break;
        }
        names.remove(0);
    }
    format!("{scheme}:{}", names.join("/"))
}

/// The origin of an `Origin` header that has only scheme, host and port. A user, a path, a
/// query or a fragment makes it no origin.
fn bare_origin(value: &str) -> Option<url::Origin> {
    let (scheme, rest) = value.split_once("://")?;
    let scheme_ok = scheme.starts_with(|c: char| c.is_ascii_alphabetic())
        && scheme
            .chars()
            .all(|c| c.is_ascii_alphanumeric() || matches!(c, '+' | '.' | '-'));
    if !scheme_ok || rest.is_empty() || rest.contains(['/', '?', '#', '@', '\\']) {
        return None;
    }
    Url::parse(value).ok().map(|url| url.origin())
}

/// A method whose entry is resolved from the lists of the server, so that the lists are read first.
fn named(method: &str) -> bool {
    matches!(
        method,
        "tools/call"
            | "prompts/get"
            | "resources/read"
            | "resources/subscribe"
            | "resources/unsubscribe"
            | "completion/complete"
    )
}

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

fn needs_login(rule: &super::ZitadelLoginRule) -> bool {
    rule.mfa || rule.max_age_seconds.is_some() || !rule.acr.is_empty()
}

/// Why the rules of an entry cannot be applied.
enum RuleError {
    Unknown,
    Malformed(ZitadelAuthError),
}

/// The rules of one target of a message.
type Templates = Vec<serde_json::Map<String, Value>>;

struct Found {
    rules: Vec<ZitadelPolicy>,
    mapping: Option<Templates>,
    /// The arguments that the entry, its rule and its mapping read.
    names: Vec<String>,
}

/// A server of the factory with the rules of its prompts and resources. The rules of its tools
/// are in the tools themselves. Each server has its own rules, and the endpoint checks a session
/// against those of the server that the session was opened with.
///
/// A prompt or resource without an entry here is unknown to the endpoint, which answers 403.
#[must_use]
pub struct ZitadelMcpServer<S> {
    server: Arc<S>,
    prompts: Vec<Prompt>,
    resources: Vec<(String, ZitadelPolicy)>,
    resource_mappings: Vec<(String, ZitadelCoazEvaluation)>,
}

impl<S> ZitadelMcpServer<S> {
    /// A server without prompts and resources.
    pub fn new(server: S) -> Self {
        Self {
            server: Arc::new(server),
            prompts: Vec::new(),
            resources: Vec::new(),
            resource_mappings: Vec::new(),
        }
    }

    /// Where the rules of prompts are read.
    #[allow(clippy::needless_pass_by_value)]
    pub fn prompts<T: Send + Sync + 'static>(mut self, router: PromptRouter<T>) -> Self {
        self.prompts = router.list_all();
        self
    }

    /// The policies of resources, by URI or URI template. The questions of a policy are added to
    /// the mappings, as [`resource_mappings`](Self::resource_mappings) adds them.
    pub fn resource_rules(
        mut self,
        rules: impl IntoIterator<Item = (impl Into<String>, ZitadelPolicy)>,
    ) -> Self {
        let rules: Vec<(String, ZitadelPolicy)> =
            rules.into_iter().map(|(t, r)| (t.into(), r)).collect();
        for (template, policy) in &rules {
            self.resource_mappings.extend(
                policy
                    .coaz
                    .iter()
                    .map(|evaluation| (template.clone(), evaluation.clone())),
            );
        }
        self.resources = rules;
        self
    }

    /// Asks the policy server with these mappings for the resources of a URI or URI template, in
    /// place of the default question. The mappings are added to the ones of
    /// [`resource_rules`](Self::resource_rules). Needs [`ZitadelMcpEndpointBuilder::decider`].
    pub fn resource_mappings(
        mut self,
        mappings: impl IntoIterator<Item = (impl Into<String>, ZitadelCoazEvaluation)>,
    ) -> Self {
        self.resource_mappings
            .extend(mappings.into_iter().map(|(t, m)| (t.into(), m)));
        self
    }
}

/// One server of the factory, as far as the rules need it.
pub(super) trait Hosted: Any + Send + Sync {
    fn tool(&self, name: &str) -> Option<Tool>;
    fn prompts(&self) -> &[Prompt];
    fn resources(&self) -> &[(String, ZitadelPolicy)];
    fn resource_mappings(&self) -> &[(String, ZitadelCoazEvaluation)];
}

impl<S: rmcp::ServerHandler> Hosted for ZitadelMcpServer<S> {
    fn tool(&self, name: &str) -> Option<Tool> {
        self.server.get_tool(name)
    }

    fn prompts(&self) -> &[Prompt] {
        &self.prompts
    }

    fn resources(&self) -> &[(String, ZitadelPolicy)] {
        &self.resources
    }

    fn resource_mappings(&self) -> &[(String, ZitadelCoazEvaluation)] {
        &self.resource_mappings
    }
}

pub(super) type Backend = Arc<dyn Hosted>;

tokio::task_local! {
    /// The server whose rules the endpoint checked, which is the one that has to answer.
    static CHECKED: Backend;
}

/// The factory that `rmcp` gets. It only hands out the checked server.
fn checked<S: rmcp::ServerHandler>() -> std::result::Result<Arc<S>, std::io::Error> {
    CHECKED
        .try_with(Clone::clone)
        .ok()
        .and_then(|server| {
            let server: Arc<dyn Any + Send + Sync> = server;
            server.downcast::<ZitadelMcpServer<S>>().ok()
        })
        .map(|hosted| Arc::clone(&hosted.server))
        .ok_or_else(|| std::io::Error::other("the endpoint checked no server for this request"))
}

/// Builds the server of one request without a session.
type Open = Arc<
    dyn Fn(&http::request::Parts) -> std::result::Result<Backend, std::io::Error> + Send + Sync,
>;

/// The body of a stream that was opened without a token, which the claim of its session ends.
#[derive(Default)]
struct Stream {
    state: Mutex<(Option<ZitadelBody>, Option<Waker>)>,
}

impl Stream {
    fn state(&self) -> std::sync::MutexGuard<'_, (Option<ZitadelBody>, Option<Waker>)> {
        self.state.lock().unwrap_or_else(PoisonError::into_inner)
    }

    /// Drops the body now, so that the server frees the stream, and wakes the reader.
    fn end(&self) {
        let (body, waker) = std::mem::take(&mut *self.state());
        drop(body);
        if let Some(waker) = waker {
            waker.wake();
        }
    }
}

struct Closable(Arc<Stream>);

impl http_body::Body for Closable {
    type Data = Bytes;
    type Error = BoxError;

    fn poll_frame(
        self: Pin<&mut Self>,
        cx: &mut Context<'_>,
    ) -> Poll<Option<std::result::Result<http_body::Frame<Bytes>, BoxError>>> {
        let mut state = self.0.state();
        let Some(body) = state.0.as_mut() else {
            return Poll::Ready(None);
        };
        let frame = Pin::new(body).poll_frame(cx);
        if frame.is_pending() {
            state.1 = Some(cx.waker().clone());
        }
        frame
    }
}

/// One read of the lists: whether they fit, or `None` when they cannot be read.
type ListRead = tokio::sync::OnceCell<Option<bool>>;

/// The lists of the server as a named call reads them. Like the rules that Node keeps, one read
/// serves every caller and concurrent calls wait for the same read. A read that cannot be made is
/// forgotten, so the next call makes it again, and the reads are made again after the server says
/// that a list changed. A server that answers no list without its session is read in the session of
/// each caller instead, and the reads of at most `MAX_SESSION_LISTS` sessions stay.
#[derive(Default)]
struct ListCache {
    shared: Mutex<Option<Arc<ListRead>>>,
    sessions: Mutex<VecDeque<(String, Arc<ListRead>)>>,
}

impl ListCache {
    fn shared(&self) -> Arc<ListRead> {
        let mut shared = self.shared.lock().unwrap_or_else(PoisonError::into_inner);
        Arc::clone(shared.get_or_insert_with(Arc::default))
    }

    fn session(&self, id: &str) -> Arc<ListRead> {
        let mut sessions = self.sessions.lock().unwrap_or_else(PoisonError::into_inner);
        if let Some((_, read)) = sessions.iter().find(|(key, _)| key == id) {
            return Arc::clone(read);
        }
        if sessions.len() == MAX_SESSION_LISTS {
            sessions.pop_front();
        }
        let read = Arc::new(ListRead::new());
        sessions.push_back((id.to_owned(), Arc::clone(&read)));
        read
    }

    fn forget(&self, read: &Arc<ListRead>) {
        let mut shared = self.shared.lock().unwrap_or_else(PoisonError::into_inner);
        if shared
            .as_ref()
            .is_some_and(|current| Arc::ptr_eq(current, read))
        {
            *shared = None;
        }
    }

    fn forget_session(&self, id: &str, read: &Arc<ListRead>) {
        self.sessions
            .lock()
            .unwrap_or_else(PoisonError::into_inner)
            .retain(|(key, current)| key != id || !Arc::ptr_eq(current, read));
    }

    fn clear(&self) {
        *self.shared.lock().unwrap_or_else(PoisonError::into_inner) = None;
        self.sessions
            .lock()
            .unwrap_or_else(PoisonError::into_inner)
            .clear();
    }
}

/// What the endpoint keeps about one session.
struct Session {
    server: Backend,
    /// The caller who opened it, or the first one with a token.
    owner: Option<String>,
    /// When a session without an owner was last used.
    seen: u64,
    /// The order of the last use. The lowest one is dropped first.
    used: u64,
    /// The open streams that came without a token.
    streams: Vec<Weak<Stream>>,
}

#[derive(Default)]
struct Sessions {
    open: HashMap<String, Session>,
    /// Counts the uses, so that two uses in one second have an order.
    uses: u64,
}

/// A session that the endpoint no longer keeps.
type Dropped = (String, Session);

impl Sessions {
    fn next_use(&mut self) -> u64 {
        self.uses += 1;
        self.uses
    }

    /// Forgets the sessions without an owner that are idle and, while there is no room for one
    /// more, the one that was used longest ago: among those without an owner when `anonymous`
    /// is true, else among all. A dropped session gets 404, and the client opens a new one.
    fn make_room(&mut self, anonymous: bool, now: u64) -> Vec<Dropped> {
        let limit = if anonymous {
            MAX_ANONYMOUS
        } else {
            MAX_SESSIONS
        };
        let mut dropped = Vec::new();
        if self.open.len() < limit {
            return dropped;
        }
        let idle: Vec<String> = self
            .open
            .iter()
            .filter(|(_, s)| s.owner.is_none() && now.saturating_sub(s.seen) >= SESSION_TIMEOUT)
            .map(|(id, _)| id.clone())
            .collect();
        for id in idle {
            dropped.extend(self.open.remove_entry(&id));
        }
        loop {
            let counted = || {
                self.open
                    .iter()
                    .filter(|(_, s)| !anonymous || s.owner.is_none())
            };
            if counted().count() < limit {
                return dropped;
            }
            let Some(oldest) = counted()
                .min_by_key(|(_, s)| s.used)
                .map(|(id, _)| id.clone())
            else {
                return dropped;
            };
            dropped.extend(self.open.remove_entry(&oldest));
        }
    }

    /// Keeps a new session. The result names those that had to go.
    fn insert(&mut self, id: &str, mut session: Session, now: u64) -> Vec<Dropped> {
        let mut dropped = Vec::new();
        if session.owner.is_none() {
            dropped = self.make_room(true, now);
        }
        dropped.extend(self.make_room(false, now));
        session.used = self.next_use();
        self.open.insert(id.to_owned(), session);
        dropped
    }
}

/// Whose session it is: the issuer, the application and the user.
fn owner_of(principal: &ZitadelPrincipal) -> String {
    let claims = &principal.claims;
    let client = claims.string("client_id").or_else(|| claims.string("azp"));
    serde_json::json!([
        principal.kind,
        claims.string("iss"),
        client,
        principal.id.as_str()
    ])
    .to_string()
}

/// A request that passed the endpoint.
struct Checked {
    request: http::Request<ZitadelBody>,
    principal: Option<ZitadelPrincipal>,
    /// The `id` of a tool call.
    call: Option<Value>,
    server: Backend,
    /// The session of a `GET` without a token, whose stream the claim of the session ends.
    anonymous_stream: Option<String>,
    /// The headers of the proof, such as a new `DPoP-Nonce`.
    headers: http::HeaderMap,
}

/// The most questions of a list in one call of the engine.
const LIST_BATCH: usize = 20;

/// Whether a list shows an entry.
enum Listed {
    Shown,
    Hidden,
    /// Shown when the policy allows all of these.
    Asked(Vec<ZitadelEvaluation>),
}

impl Listed {
    fn when(shown: bool) -> Self {
        if shown { Self::Shown } else { Self::Hidden }
    }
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
    visible: bool,
    decider: Option<Arc<dyn ZitadelCoazEvaluator>>,
    cel: Arc<dyn ZitadelExpressionEvaluator>,
    listed_tools: Vec<Tool>,
    /// The factory of `serve`, whose servers name scopes in the metadata.
    open: OnceLock<Open>,
    origins: Vec<url::Origin>,
    /// The origins of the login server and of `consent_origins`, whose consent pages a tool may link to.
    consent: Vec<url::Origin>,
    sessions: Mutex<Sessions>,
    lists: ListCache,
}

/// Collects the settings of an endpoint.
#[must_use]
pub struct ZitadelMcpEndpointBuilder {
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
    visible: bool,
    decider: Option<Arc<dyn ZitadelCoazEvaluator>>,
    authzen: Option<String>,
    cel: Arc<dyn ZitadelExpressionEvaluator>,
    listed_tools: Vec<Tool>,
    origins: Vec<Url>,
    consent_origins: Vec<Url>,
}

impl ZitadelMcpEndpointBuilder {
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

    /// The accepted `Host` headers, with their port unless it is the default one of the
    /// endpoint. Default: the host of the endpoint.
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

    /// Lists every entry to every caller who can list, also an entry that the caller cannot
    /// call. It allows no call. A rule can override it per entry. Default false.
    pub fn visible_to_everyone(mut self, everyone: bool) -> Self {
        self.visible = everyone;
        self
    }

    /// Answers the policy questions of the entries that have them, with a decider of your own.
    /// Give it, or [`authzen`](Self::authzen), but not both.
    pub fn decider(mut self, decider: impl ZitadelCoazEvaluator + 'static) -> Self {
        self.decider = Some(Arc::new(decider));
        self
    }

    /// Answers the policy questions with the AuthZEN decider at this address, built with the
    /// default settings. Give it, or [`decider`](Self::decider), but not both.
    pub fn authzen(mut self, url: impl Into<String>) -> Self {
        self.authzen = Some(url.into());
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

    /// The other origins whose pages can call the server. A browser names the origin of a page,
    /// and only the origin of the server itself is accepted without this.
    pub fn allowed_origins(mut self, origins: impl IntoIterator<Item = Url>) -> Self {
        self.origins = origins.into_iter().collect();
        self
    }

    /// The `https` origins, besides the one of the login server, whose consent pages
    /// [`ZitadelMcpEndpoint::ask_consent`] may link to. Each is an origin without a path, a query,
    /// a fragment or user information. Default: none.
    pub fn consent_origins(mut self, origins: impl IntoIterator<Item = Url>) -> Self {
        self.consent_origins = origins.into_iter().collect();
        self
    }

    /// Checks the settings and builds the endpoint. [`ZitadelMcpEndpoint::serve`] puts it in front of
    /// a server.
    ///
    /// # Errors
    /// `config_invalid` for a wrong setting.
    pub fn build(self) -> Result<ZitadelMcpEndpoint> {
        let resource_url = self
            .resource_url
            .ok_or_else(|| ZitadelAuthError::config_invalid("resource_url"))?;
        let address = Url::parse(resource_url.as_str()).invalid("url")?;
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
        // Without bearer tokens nothing is served to a caller without one.
        if self.anonymous
            && dpop::dpop(&self.proofs).is_some()
            && !dpop::allows_bearer(&self.proofs)
        {
            return Err(ZitadelAuthError::config_invalid("anonymous_listing"));
        }
        let decider = match (self.decider, self.authzen) {
            (Some(_), Some(_)) => return Err(ZitadelAuthError::config_invalid("authzen")),
            (None, Some(url)) if url.trim().is_empty() => {
                return Err(ZitadelAuthError::config_invalid("authzen"));
            }
            (None, Some(url)) => {
                let decider = ZitadelAuthZenDecider::builder(&self.auth)
                    .endpoint(url)
                    .build()?;
                Some(Arc::new(decider) as Arc<dyn ZitadelCoazEvaluator>)
            }
            (decider, None) => decider,
        };
        // A mapping that nothing reads would leave its entry without the decision it asks for.
        let mapped = self
            .listed_tools
            .iter()
            .any(|t| t.meta.as_ref().is_some_and(|m| m.0.contains_key(coaz::KEY)));
        if decider.is_none() && mapped {
            tracing::error!(
                "a tool has a policy question, and the endpoint has no decider: give .decider(..) or .authzen(..)"
            );
            return Err(ZitadelAuthError::config_invalid(coaz::KEY));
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
        let consent = consent_origins(&self.auth, &self.consent_origins)?;
        Ok(ZitadelMcpEndpoint {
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
                visible: self.visible,
                decider,
                cel: self.cel,
                listed_tools: self.listed_tools,
                open: OnceLock::new(),
                origins: self.origins.iter().map(Url::origin).collect(),
                consent,
                sessions: Mutex::default(),
                lists: ListCache::default(),
            }),
        })
    }
}

/// The raw constructor of [`ZitadelMcpEndpoint`], as a function: the endpoint of `auth`, which the
/// settings of the builder complete.
pub fn mcp(auth: &ZitadelAuth) -> ZitadelMcpEndpointBuilder {
    ZitadelMcpEndpoint::builder(auth)
}

/// The policy enforcement point in front of one MCP endpoint. [`serve`](Self::serve) puts it in
/// front of the server of `rmcp`, and it answers its well-known paths itself.
#[derive(Clone)]
pub struct ZitadelMcpEndpoint {
    inner: Arc<Inner>,
}

/// A document that the endpoint serves, for a router that routes by path.
#[derive(Clone)]
pub struct ZitadelMcpDocument {
    endpoint: ZitadelMcpEndpoint,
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

/// Names why the endpoint refuses, for the span of the call.
fn because(mut response: Response, reason: ZitadelErrorCode) -> Response {
    response.extensions_mut().insert(reason);
    response
}

fn rpc_error(id: Option<&Value>, code: i64, reason: ZitadelErrorCode) -> Response {
    let answer = json_answer(
        "application/json",
        &json!({"jsonrpc": "2.0", "id": id, "error": {"code": code, "message": reason.as_str()}}),
    );
    because(answer, reason)
}

/// The reason of a refusal, also of one that only its status names.
fn refusal(response: &Response) -> Option<ZitadelErrorCode> {
    let status = response.status();
    let reason = response.extensions().get::<ZitadelErrorCode>().copied();
    reason.or_else(|| {
        if status.is_server_error() {
            Some(ZitadelErrorCode::ServerUnavailable)
        } else {
            status
                .is_client_error()
                .then_some(ZitadelErrorCode::TokenInvalid)
        }
    })
}

/// The names of all properties of a JSON schema.
fn properties(schema: &Value, out: &mut Vec<String>) {
    match schema {
        Value::Object(map) => {
            if let Some(Value::Object(declared)) = map.get("properties") {
                out.extend(declared.keys().cloned());
            }
            map.values().for_each(|v| properties(v, out));
        }
        Value::Array(list) => list.iter().for_each(|v| properties(v, out)),
        _ => {}
    }
}

/// True for a key that differs from a known name only in its letter case. A handler that
/// decodes without case would read it, and the endpoint not.
fn misspelled(value: &Value, names: &[String]) -> bool {
    match value {
        Value::Object(map) => map.iter().any(|(key, item)| {
            let close = || names.iter().any(|n| message::fold(n) == message::fold(key));
            (!names.contains(key) && close()) || misspelled(item, names)
        }),
        Value::Array(list) => list.iter().any(|item| misspelled(item, names)),
        _ => false,
    }
}

impl ZitadelMcpEndpoint {
    /// Uses the settings of the application.
    pub fn builder(auth: &ZitadelAuth) -> ZitadelMcpEndpointBuilder {
        ZitadelMcpEndpointBuilder {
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
            visible: false,
            decider: None,
            authzen: None,
            cel: Arc::new(ZitadelCelSubset),
            listed_tools: Vec::new(),
            origins: Vec::new(),
            consent_origins: Vec::new(),
        }
    }

    /// Puts the endpoint in front of the server of `rmcp`. `factory` builds the server of a
    /// request that has no session. A session keeps that server, and every request of the
    /// session is checked against its rules.
    pub fn serve<F, S, M>(
        &self,
        factory: F,
        sessions: Arc<M>,
        config: StreamableHttpServerConfig,
    ) -> ZitadelMcpEndpointService<StreamableHttpService<Arc<S>, M>>
    where
        F: Fn(&http::request::Parts) -> std::result::Result<ZitadelMcpServer<S>, std::io::Error>
            + Send
            + Sync
            + 'static,
        S: rmcp::ServerHandler,
        M: SessionManager,
    {
        let open: Open =
            Arc::new(move |parts| factory(parts).map(|server| Arc::new(server) as Backend));
        // The metadata names the scopes of the first factory.
        let _ = self.inner.open.set(Arc::clone(&open));
        let runtime = Arc::clone(&self.inner.auth.services().runtime);
        let manager = Arc::clone(&sessions);
        let close: Close = Arc::new(move |id| {
            let manager = Arc::clone(&manager);
            runtime.spawn(Box::pin(async move {
                if let Err(error) = manager.close_session(&id.into()).await {
                    tracing::warn!(%error, "a session was not closed");
                }
            }));
        });
        ZitadelMcpEndpointService {
            close,
            endpoint: self.clone(),
            stateful: config.legacy_session_mode,
            inner: StreamableHttpService::new(checked::<S>, sessions, config),
            open,
        }
    }

    /// An endpoint in front of a service that stands for the one of `rmcp`.
    #[cfg(test)]
    pub(super) fn over<S, H>(&self, server: H, inner: S) -> ZitadelMcpEndpointService<S>
    where
        H: rmcp::ServerHandler + Clone,
    {
        ZitadelMcpEndpointService {
            endpoint: self.clone(),
            stateful: true,
            close: Arc::new(|_| {}),
            inner,
            open: Arc::new(move |_| Ok(Arc::new(ZitadelMcpServer::new(server.clone())) as Backend)),
        }
    }

    pub(super) fn auth(&self) -> &ZitadelAuth {
        &self.inner.auth
    }

    pub(super) fn consent(&self) -> &[url::Origin] {
        &self.inner.consent
    }

    pub(super) fn address(&self) -> &Url {
        &self.inner.address
    }

    fn document_of(&self, kind: Kind) -> ZitadelMcpDocument {
        ZitadelMcpDocument {
            endpoint: self.clone(),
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

    fn resource_document(&self, parts: &http::request::Parts) -> Response {
        let mut document = self.inner.resource.document();
        let server = self.inner.open.get().and_then(|open| {
            open(parts)
                .inspect_err(|error| tracing::error!(%error, "the server factory failed"))
                .ok()
        });
        let prompts = server.iter().flat_map(|s| s.prompts());
        let resources = server.iter().flat_map(|s| s.resources());
        let rules = prompts
            .filter_map(|p| ZitadelPolicy::of(p.meta.as_ref()).ok().flatten())
            .chain(
                self.inner
                    .listed_tools
                    .iter()
                    .filter_map(|t| ZitadelPolicy::of(t.meta.as_ref()).ok().flatten()),
            )
            .chain(resources.map(|(_, r)| r.clone()));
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

    async fn serve_document(&self, kind: &Kind, parts: &http::request::Parts) -> Response {
        let method = &parts.method;
        // The documents are public, so a page of any origin can read them.
        if *method == Method::OPTIONS {
            let mut preflight = status(StatusCode::NO_CONTENT);
            let headers = preflight.headers_mut();
            for (name, value) in [
                (header::ACCESS_CONTROL_ALLOW_ORIGIN, "*"),
                (header::ACCESS_CONTROL_ALLOW_METHODS, "GET, HEAD, OPTIONS"),
                (header::ACCESS_CONTROL_ALLOW_HEADERS, "*"),
                (header::ACCESS_CONTROL_MAX_AGE, "600"),
            ] {
                headers.insert(name, HeaderValue::from_static(value));
            }
            return preflight;
        }
        if !matches!(*method, Method::GET | Method::HEAD) {
            let mut refused = status(StatusCode::METHOD_NOT_ALLOWED);
            refused
                .headers_mut()
                .insert(header::ALLOW, HeaderValue::from_static("GET, HEAD"));
            return refused;
        }
        match kind {
            Kind::Resource => self.resource_document(parts),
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
        // Only the default port of the endpoint can be left out.
        let default = if self.inner.address.scheme() == "https" {
            ":443"
        } else {
            ":80"
        };
        let plain = |host: &str| {
            let lower = host.to_ascii_lowercase();
            lower
                .strip_suffix(default)
                .map_or_else(|| lower.clone(), str::to_owned)
        };
        let host = plain(host);
        self.inner.hosts.iter().any(|a| plain(a) == host)
    }

    /// Lets the page of an accepted origin read the answer. A document keeps its `*`.
    fn expose(origin: Option<HeaderValue>, response: &mut Response) {
        let headers = response.headers_mut();
        let Some(origin) = origin else {
            return;
        };
        if headers.contains_key(header::ACCESS_CONTROL_ALLOW_ORIGIN) {
            return;
        }
        headers.insert(header::ACCESS_CONTROL_ALLOW_ORIGIN, origin);
        headers.append(header::VARY, HeaderValue::from_static("Origin"));
        headers.insert(
            header::ACCESS_CONTROL_EXPOSE_HEADERS,
            HeaderValue::from_static("Mcp-Session-Id, WWW-Authenticate, DPoP-Nonce"),
        );
    }

    /// The answer to the question of a browser before a request of a page.
    fn preflight(request: &http::HeaderMap) -> Response {
        let mut response = status(StatusCode::NO_CONTENT);
        let headers = response.headers_mut();
        // A tool can name headers of its own, which all start with `Mcp-Param-`.
        let mut allowed = PAGE_HEADERS.to_owned();
        let asked = request.get_all(header::ACCESS_CONTROL_REQUEST_HEADERS);
        for name in asked
            .iter()
            .filter_map(|v| v.to_str().ok())
            .flat_map(|v| v.split(','))
            .map(str::trim)
        {
            if name.to_ascii_lowercase().starts_with("mcp-param-")
                && http::HeaderName::try_from(name).is_ok()
            {
                allowed.push_str(", ");
                allowed.push_str(name);
            }
        }
        if let Ok(allowed) = HeaderValue::try_from(allowed) {
            headers.insert(header::ACCESS_CONTROL_ALLOW_HEADERS, allowed);
        }
        for (name, value) in [
            (header::ACCESS_CONTROL_ALLOW_METHODS, "GET, POST, DELETE"),
            (header::ACCESS_CONTROL_MAX_AGE, "600"),
        ] {
            headers.insert(name, HeaderValue::from_static(value));
        }
        response
    }

    /// True without an `Origin`, which only a browser sends, or with an accepted one.
    fn origin_allowed(&self, headers: &http::HeaderMap) -> bool {
        let mut values = headers.get_all(header::ORIGIN).iter();
        let Some(value) = values.next() else {
            return true;
        };
        let origin = value.to_str().ok().and_then(bare_origin);
        values.next().is_none()
            && origin.is_some_and(|origin| {
                origin == self.inner.address.origin() || self.inner.origins.contains(&origin)
            })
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

    /// The scopes of the endpoint and of these rules.
    fn needed(&self, rules: &[ZitadelPolicy]) -> Vec<String> {
        let mut scopes = self.inner.scopes.clone();
        for scope in rules.iter().flat_map(|r| &r.scopes) {
            if !scopes.contains(scope) {
                scopes.push(scope.clone());
            }
        }
        scopes
    }

    /// The scopes of the endpoint and of the listed tools, which a 401 names when it knows none.
    fn advertised(&self) -> Vec<String> {
        let mut scopes = self.inner.scopes.clone();
        let rules = self
            .inner
            .listed_tools
            .iter()
            .filter_map(|t| ZitadelPolicy::of(t.meta.as_ref()).ok().flatten());
        for scope in rules.flat_map(|r| r.scopes) {
            if !scopes.contains(&scope) {
                scopes.push(scope);
            }
        }
        scopes
    }

    /// A rule that the proofs of the endpoint cannot serve.
    fn provable(&self, rule: &ZitadelPolicy) -> Result<()> {
        let proofs = &self.inner.resource.proofs;
        if rule.proof == Some(ZitadelProof::DPoP) && dpop::dpop(proofs).is_none()
            || rule.public && !dpop::allows_bearer(proofs)
        {
            return Err(ZitadelAuthError::config_invalid(ZitadelPolicy::KEY));
        }
        Ok(())
    }

    /// A refusal that tells the client where to log in. With `bound`, only the `DPoP` scheme
    /// is offered.
    fn challenge(
        &self,
        code: StatusCode,
        challenge: ZitadelChallenge,
        scheme: Option<Scheme>,
        bound: bool,
    ) -> Response {
        let named = challenge.to_string().contains("scope=\"");
        let advertised = self.advertised();
        let challenge = if code == StatusCode::UNAUTHORIZED && !named && !advertised.is_empty() {
            challenge.with("scope", advertised.join(" "))
        } else {
            challenge
        };
        let address = self
            .inner
            .metadata_url
            .clone()
            .or_else(|| ZitadelResourceDocument::address(&self.inner.resource_url).ok());
        let challenge = match address {
            Some(address) => challenge.with("resource_metadata", address.as_str()),
            None => challenge,
        };
        // The one `DPoP` challenge of a bound entry carries the error.
        let scheme = if bound { Some(Scheme::DPoP) } else { scheme };
        let mut all = dpop::challenges(challenge, scheme, &self.inner.resource.proofs);
        if bound {
            all.truncate(1);
        }
        let mut response = status(code);
        dpop::write(response.headers_mut(), &all);
        response
    }

    fn entry(&self, message: &Message, server: &Backend) -> std::result::Result<Found, RuleError> {
        let bad = RuleError::Malformed;
        let none = Found {
            rules: Vec::new(),
            mapping: None,
            names: Vec::new(),
        };
        let mut names = Vec::new();
        let meta = match (message.method.as_str(), message.ref_type.as_str()) {
            ("tools/call", _) => {
                let tool = server.tool(&message.name).ok_or(RuleError::Unknown)?;
                properties(&Value::Object((*tool.input_schema).clone()), &mut names);
                tool.meta
            }
            ("prompts/get", _) | ("completion/complete", "ref/prompt") => {
                let prompt = server
                    .prompts()
                    .iter()
                    .find(|p| p.name == message.name)
                    .ok_or(RuleError::Unknown)?;
                names.extend(prompt.arguments.iter().flatten().map(|a| a.name.clone()));
                prompt.meta.clone()
            }
            ("resources/read" | "resources/subscribe" | "resources/unsubscribe", _)
            | ("completion/complete", "ref/resource") => {
                return self.resource_entry(&message.uri, server);
            }
            ("completion/complete", _) => return Err(RuleError::Unknown),
            // A method that the endpoint does not know, and that names an entry, cannot be
            // resolved.
            (method, _)
                if !open(method)
                    && ["name", "uri", "ref"]
                        .iter()
                        .any(|key| message.params.contains_key(*key)) =>
            {
                return Err(RuleError::Unknown);
            }
            _ => return Ok(none),
        };
        let rule = ZitadelPolicy::of(meta.as_ref()).map_err(bad)?;
        // `build` sees no server, so a tool can still declare a mapping here.
        let declared = meta.as_ref().is_some_and(|m| m.0.contains_key(coaz::KEY));
        if self.inner.decider.is_none() && declared {
            return Err(bad(ZitadelAuthError::config_invalid(coaz::KEY)));
        }
        let mapping = coaz::mapping(meta.as_ref(), self.inner.cel.as_ref()).map_err(bad)?;
        names.extend(
            rule.iter()
                .filter_map(|r| r.team.as_ref()?.argument.clone()),
        );
        if self.inner.decider.is_some() {
            names.extend(coaz::arguments(mapping.as_deref()));
        }
        Ok(Found {
            rules: rule.into_iter().collect(),
            mapping,
            names,
        })
    }

    /// Every matching rule must pass, also one that matches the plain form of the URI, with or
    /// without a slash at the end. A URI that is no key of a table must be in normal form, and
    /// must not be another spelling of a single resource.
    fn resource_entry(&self, uri: &str, server: &Backend) -> std::result::Result<Found, RuleError> {
        let hit = |template: &str, uri: &str| template == uri || matches(template, uri);
        let rules = server.resources();
        let mappings = server.resource_mappings();
        let known =
            rules.iter().any(|(t, _)| hit(t, uri)) || mappings.iter().any(|(t, _)| hit(t, uri));
        let listed = rules.iter().any(|(t, _)| t == uri) || mappings.iter().any(|(t, _)| t == uri);
        // A template can match another spelling of a single resource, whose rule a handler would
        // then not get.
        let other = bare(uri);
        let mut single = rules
            .iter()
            .map(|(t, _)| t)
            .chain(mappings.iter().map(|(t, _)| t))
            .filter(|t| !t.contains('{'));
        if !known || !(listed || normal(uri) && !single.any(|t| bare(t) == other)) {
            return Err(RuleError::Unknown);
        }
        let forms = forms(uri);
        let applies = |template: &str| forms.iter().any(|form| hit(template, form));
        let rules: Vec<_> = rules
            .iter()
            .filter(|(t, _)| applies(t))
            .map(|(_, r)| r.clone())
            .collect();
        if self.inner.decider.is_none() && mappings.iter().any(|(t, _)| applies(t)) {
            return Err(RuleError::Malformed(ZitadelAuthError::config_invalid(
                coaz::KEY,
            )));
        }
        if rules
            .iter()
            .any(|r| r.team.as_ref().is_some_and(|t| t.argument.is_some()))
        {
            return Err(RuleError::Malformed(ZitadelAuthError::config_invalid(
                ZitadelPolicy::KEY,
            )));
        }
        let mut mapping = Vec::new();
        for (_, evaluation) in mappings.iter().filter(|(t, _)| applies(t)) {
            let meta = super::create(ZitadelPolicy::new().coaz([evaluation.clone()]));
            let declared = coaz::mapping(Some(&meta), self.inner.cel.as_ref())
                .map_err(RuleError::Malformed)?;
            mapping.extend(declared.unwrap_or_default());
        }
        Ok(Found {
            rules,
            mapping: (!mapping.is_empty()).then_some(mapping),
            names: Vec::new(),
        })
    }

    /// Takes the entries that the caller may not call out of the result of a list. True when
    /// the message changed. An error means that the policy gave no answer.
    pub(super) async fn filter_list(
        &self,
        principal: Option<&ZitadelPrincipal>,
        message: &mut Value,
        server: &Backend,
    ) -> Result<bool> {
        let Some(result) = message.get_mut("result").and_then(Value::as_object_mut) else {
            return Ok(false);
        };
        let (mut changed, mut listed) = (false, false);
        for (list, key, method) in [
            ("tools", "name", "tools/call"),
            ("prompts", "name", "prompts/get"),
            ("resources", "uri", "resources/read"),
            ("resourceTemplates", "uriTemplate", "resources/read"),
        ] {
            let Some(entries) = result.get_mut(list).and_then(Value::as_array_mut) else {
                continue;
            };
            listed = true;
            let before = entries.len();
            // A template names no resource yet, so the policy has no answer for it.
            let asked = list != "resourceTemplates";
            let mut candidates = Vec::with_capacity(before);
            let mut questions = Vec::new();
            for entry in std::mem::take(entries) {
                let Some(name) = entry.get(key).and_then(Value::as_str) else {
                    continue;
                };
                match self.visible(principal, method, name, asked, server) {
                    Listed::Shown => candidates.push((entry, 0)),
                    Listed::Asked(about) => {
                        candidates.push((entry, about.len()));
                        questions.extend(about);
                    }
                    Listed::Hidden => {}
                }
            }
            let mut answers = match &self.inner.decider {
                Some(evaluator) => Self::ask(evaluator.as_ref(), &questions).await?,
                None => Vec::new(),
            }
            .into_iter();
            let mut kept = Vec::with_capacity(candidates.len());
            for (entry, count) in candidates {
                // Every answer of the entry is taken, also after a no.
                let denied = answers.by_ref().take(count).filter(|a| !a).count();
                if denied == 0 {
                    kept.push(entry);
                }
            }
            changed |= kept.len() != before;
            if let Some(entries) = result.get_mut(list) {
                *entries = Value::Array(kept);
            }
        }
        // A cursor names an entry of the server, which can be a hidden one.
        if listed && result.remove("nextCursor").is_some() {
            changed = true;
        }
        // The list differs from caller to caller, so no shared cache must keep it.
        if listed && let Some(scope) = result.get_mut("cacheScope") {
            *scope = json!("private");
            changed = true;
        }
        Ok(changed)
    }

    /// True when a list can show the entry to this caller: an entry that is visible to everyone,
    /// else one that the caller may use. Without a token these are the public entries.
    fn visible(
        &self,
        principal: Option<&ZitadelPrincipal>,
        method: &str,
        key: &str,
        asked: bool,
        server: &Backend,
    ) -> Listed {
        let entry = Message {
            method: method.to_owned(),
            name: key.to_owned(),
            uri: key.to_owned(),
            params: serde_json::Map::from_iter([
                ("name".to_owned(), key.into()),
                ("uri".to_owned(), key.into()),
            ]),
            ..Message::default()
        };
        let everyone =
            |rule: &ZitadelPolicy| rule.visible_to_everyone.unwrap_or(self.inner.visible);
        // The table of resources cannot say "no rule", so an empty rule there means that.
        let found = self.entry(&entry, server).map(|mut found| {
            if method == "resources/read" {
                found.rules.retain(|r| *r != ZitadelPolicy::new());
            }
            found
        });
        let found = match found {
            Ok(found) if found.rules.is_empty() && self.inner.visible => return Listed::Shown,
            Ok(found) if !found.rules.is_empty() && found.rules.iter().all(everyone) => {
                return Listed::Shown;
            }
            Ok(found) => found,
            // A resource that the server knows and the table does not.
            Err(RuleError::Unknown) => return Listed::when(self.inner.visible),
            Err(RuleError::Malformed(_)) => return Listed::Hidden,
        };
        // Without a token only an entry that nothing restricts is listed. A mapped entry needs
        // a policy, which cannot be asked about nobody.
        let Some(principal) = principal else {
            return Listed::when(found.mapping.is_none() && found.rules.iter().all(|r| r.public));
        };
        if !Self::passes(principal, &found.rules) {
            return Listed::Hidden;
        }
        if self.inner.decider.is_some() && asked {
            self.asked_about(principal, found.mapping, &entry)
        } else {
            Listed::Shown
        }
    }

    /// What the policy has to answer before a list shows the entry. A mapping that reads
    /// arguments has no answer before the call, so the entry stays.
    fn asked_about(
        &self,
        principal: &ZitadelPrincipal,
        mapping: Option<Templates>,
        entry: &Message,
    ) -> Listed {
        if Self::needs_arguments(mapping.as_deref()) {
            return Listed::Shown;
        }
        let server = coaz::Server {
            address: self.inner.resource_url.as_str(),
            audiences: &self.inner.audiences,
        };
        let cel = self.inner.cel.as_ref();
        match coaz::questions(principal, mapping, entry, &server, cel) {
            Ok(Some(questions)) => Listed::Asked(questions),
            _ => Listed::Hidden,
        }
    }

    /// Gets an answer to every question. An engine may stop at its first no, so without
    /// `evaluate_all` the questions after a no are asked again.
    async fn ask(
        evaluator: &dyn ZitadelCoazEvaluator,
        questions: &[ZitadelEvaluation],
    ) -> Result<Vec<bool>> {
        let mut allowed = vec![false; questions.len()];
        let mut start = 0;
        while start < questions.len() {
            let batch = &questions[start..questions.len().min(start + LIST_BATCH)];
            let (answers, complete) = match evaluator.evaluate_all(batch).await {
                Some(answers) => (answers?, true),
                None => (evaluator.evaluate(batch).await?, false),
            };
            if answers.len() != batch.len() {
                return Err(ZitadelAuthError::unavailable());
            }
            let mut used = batch.len();
            for (i, answer) in answers.iter().enumerate() {
                allowed[start + i] = answer.allowed;
                if !answer.allowed && !complete {
                    used = i + 1;
                    break;
                }
            }
            start += used;
        }
        Ok(allowed)
    }

    fn needs_arguments(mapping: Option<&[serde_json::Map<String, Value>]>) -> bool {
        mapping
            .into_iter()
            .flatten()
            .any(|t| json!(t).to_string().contains("params.arguments"))
            || !coaz::arguments(mapping).is_empty()
    }

    fn passes(principal: &ZitadelPrincipal, rules: &[ZitadelPolicy]) -> bool {
        rules
            .iter()
            .filter(|r| !r.public)
            .all(|rule| Self::holds(principal, rule))
    }

    /// Kind, role and team. A missing scope or a weak login does not hide an entry, because the
    /// refusal of the call tells the client how to get it.
    fn holds(principal: &ZitadelPrincipal, rule: &ZitadelPolicy) -> bool {
        let team = principal.team.as_ref();
        let accepted = rule
            .callers
            .as_ref()
            .is_none_or(|c| c.contains(&principal.kind));
        let in_a_role = rule.roles.is_empty()
            || rule.roles.iter().all(|role| {
                team.is_some()
                    && role
                        .parse::<ZitadelRole>()
                        .is_ok_and(|role| principal.has_role(&role, team))
            });
        let in_a_team = team.is_some()
            || rule
                .team
                .as_ref()
                .is_none_or(|t| !(t.required || t.argument.is_some()));
        // A service has no login, so no new login can help it.
        let logged_in = principal.kind != ZitadelPrincipalKind::Service
            || !rule.login.as_ref().is_some_and(needs_login);
        accepted && in_a_role && in_a_team && logged_in
    }

    /// Kind, role, team, scopes and login, in this order.
    fn allow(
        &self,
        principal: &ZitadelPrincipal,
        rule: &ZitadelPolicy,
        message: &Message,
        scheme: Option<Scheme>,
        bound: bool,
    ) -> std::result::Result<(), Response> {
        let forbidden = || {
            because(
                status(StatusCode::FORBIDDEN),
                ZitadelErrorCode::PermissionMissing,
            )
        };
        if rule
            .callers
            .as_ref()
            .is_some_and(|c| !c.contains(&principal.kind))
        {
            return Err(forbidden());
        }
        let team = principal.team.as_ref();
        if !rule.roles.is_empty()
            && !rule.roles.iter().all(|role| {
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
            let challenge = ZitadelChallenge::bearer()
                .with("error", "insufficient_scope")
                .with("scope", self.needed(std::slice::from_ref(rule)).join(" "));
            return Err(because(
                self.challenge(StatusCode::FORBIDDEN, challenge, scheme, bound),
                ZitadelErrorCode::PermissionMissing,
            ));
        }
        let Some(login) = rule.login.as_ref().filter(|l| needs_login(l)) else {
            return Ok(());
        };
        if principal.kind == ZitadelPrincipalKind::Service {
            return Err(forbidden());
        }
        let mut need = ZitadelAssurance::new();
        need.mfa = login.mfa;
        need.max_age_seconds = login.max_age_seconds;
        need.acr.clone_from(&login.acr);
        let now = self.inner.auth.services().unix_now();
        need.check(&principal.claims, &self.inner.mfa_values, now)
            .map_err(|error| {
                ZitadelChallenge::for_error(&error).map_or_else(forbidden, |mut challenge| {
                    let scopes = self.needed(std::slice::from_ref(rule));
                    if !scopes.is_empty() {
                        challenge = challenge.with("scope", scopes.join(" "));
                    }
                    because(
                        self.challenge(StatusCode::UNAUTHORIZED, challenge, scheme, bound),
                        error.code(),
                    )
                })
            })
    }

    /// The policy enforcement point of COAZ. Every doubt refuses the request.
    async fn decide(
        &self,
        principal: &ZitadelPrincipal,
        targets: Vec<(Message, Option<Templates>)>,
        message: &Message,
    ) -> std::result::Result<(), Response> {
        let Some(evaluator) = &self.inner.decider else {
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
        // Each message is asked about on its own, so that one call stays within a batch.
        for (target, mapping) in targets {
            let cel = self.inner.cel.as_ref();
            let questions = match coaz::questions(principal, mapping, &target, &server, cel) {
                Ok(Some(asked)) => asked,
                Ok(None) => return deny(-32001, ZitadelErrorCode::PermissionMissing),
                Err(_) => return deny(-32602, ZitadelErrorCode::ConfigInvalid),
            };
            match evaluator.evaluate(&questions).await {
                Ok(answers) if answers.len() == questions.len() => {
                    if !answers.iter().all(|a| a.allowed) {
                        return deny(-32001, ZitadelErrorCode::PermissionMissing);
                    }
                }
                Err(ZitadelAuthError::ConfigInvalid { .. }) => {
                    return deny(-32602, ZitadelErrorCode::ConfigInvalid);
                }
                _ => {
                    tracing::error!("the policy decision point gave no answer");
                    return deny(-32603, ZitadelErrorCode::PermissionMissing);
                }
            }
        }
        Ok(())
    }

    /// Checks the rules of every target of the message.
    fn rules(
        &self,
        principal: Option<&ZitadelPrincipal>,
        message: &Message,
        stream: bool,
        server: &Backend,
        scheme: Option<Scheme>,
    ) -> std::result::Result<Vec<(Message, Option<Templates>)>, Response> {
        let mut targets = vec![message.clone()];
        if message.method == "subscriptions/listen" {
            let uris = subscribed(message).ok_or_else(|| status(StatusCode::BAD_REQUEST))?;
            if uris.len() > MAX_SUBSCRIPTIONS {
                return Err(status(StatusCode::BAD_REQUEST));
            }
            targets.extend(uris.into_iter().map(|uri| Message {
                method: "resources/subscribe".into(),
                params: serde_json::Map::from_iter([("uri".to_owned(), uri.clone().into())]),
                uri,
                ..message.clone()
            }));
        }
        let mut checked = Vec::with_capacity(targets.len());
        for target in targets {
            // The list filter shares `entry`, and shows an entry that cannot be proven.
            let found = self.entry(&target, server).and_then(|found| {
                for rule in &found.rules {
                    self.provable(rule).map_err(RuleError::Malformed)?;
                }
                Ok(found)
            });
            // Several rules can apply to a resource. One that asks for a proof binds them all.
            let bound = |found: &Found| found.rules.iter().any(|r| r.proof.is_some());
            if principal.is_none() {
                let public = |f: &Found| !f.rules.is_empty() && f.rules.iter().all(|r| r.public);
                let listed = self.inner.anonymous && (stream || open(&target.method));
                // A policy decides about a caller, so it needs a token for every entry with a
                // mapping. A list asks no policy without one.
                let policy = |f: &Found| self.inner.decider.is_some() && f.mapping.is_some();
                let allowed = found
                    .as_ref()
                    .is_ok_and(|f| !policy(f) && (public(f) || (listed && f.rules.is_empty())));
                if !allowed {
                    let rules = found.as_ref().map_or(&[][..], |f| f.rules.as_slice());
                    let mut challenge = ZitadelChallenge::bearer();
                    let scopes = self.needed(rules);
                    if !scopes.is_empty() {
                        challenge = challenge.with("scope", scopes.join(" "));
                    }
                    let bound = found.as_ref().is_ok_and(bound);
                    return Err(because(
                        self.challenge(StatusCode::UNAUTHORIZED, challenge, scheme, bound),
                        ZitadelErrorCode::LoginRequired,
                    ));
                }
            }
            let found = found.map_err(|error| match error {
                RuleError::Unknown => because(
                    status(StatusCode::FORBIDDEN),
                    ZitadelErrorCode::PermissionMissing,
                ),
                RuleError::Malformed(error) => {
                    if self.inner.decider.is_none() {
                        tracing::error!(
                            "a policy question has no decider: give .decider(..) or .authzen(..)"
                        );
                    } else {
                        tracing::error!(
                            code = error.code().as_str(),
                            "an access rule cannot be read"
                        );
                    }
                    let answer = ZitadelProblem::new(ZitadelErrorCode::ConfigInvalid.as_str(), 500)
                        .map_or_else(
                            |_| status(StatusCode::INTERNAL_SERVER_ERROR),
                            |problem| problem.to_response().map(ZitadelBody::from),
                        );
                    because(answer, ZitadelErrorCode::ConfigInvalid)
                }
            })?;
            if let Some(principal) = principal {
                // A token that reached this point with the `DPoP` scheme is bound and proven.
                let bound = bound(&found);
                if bound && scheme != Some(Scheme::DPoP) {
                    let scopes = self.needed(&found.rules);
                    let mut challenge = ZitadelChallenge::bearer().with("error", "invalid_token");
                    if !scopes.is_empty() {
                        challenge = challenge.with("scope", scopes.join(" "));
                    }
                    return Err(because(
                        self.challenge(StatusCode::UNAUTHORIZED, challenge, scheme, true),
                        ZitadelErrorCode::ProofInvalid,
                    ));
                }
                for rule in found.rules.iter().filter(|r| !r.public) {
                    self.allow(principal, rule, &target, scheme, bound)?;
                }
            }
            if matches!(target.method.as_str(), "tools/call" | "prompts/get")
                && target
                    .params
                    .get("arguments")
                    .is_some_and(|a| misspelled(a, &found.names))
            {
                return Err(status(StatusCode::BAD_REQUEST));
            }
            checked.push((target, found.mapping));
        }
        Ok(checked)
    }

    fn sessions(&self) -> std::sync::MutexGuard<'_, Sessions> {
        self.inner
            .sessions
            .lock()
            .unwrap_or_else(PoisonError::into_inner)
    }

    /// The server of a session, `None` for an unknown session.
    fn server_of(&self, id: &str) -> Option<Backend> {
        self.sessions().open.get(id).map(|s| s.server.clone())
    }

    /// True when the caller may use the session of the request. The first caller with a token
    /// claims a session that was opened without one, so that a client can log in without a new
    /// session. After that the session never changes its owner. The claim ends the streams
    /// that were opened without a token.
    fn session_allowed(&self, id: &str, principal: Option<&ZitadelPrincipal>) -> bool {
        let now = self.inner.auth.services().unix_now();
        let mut streams = Vec::new();
        let allowed = {
            let mut sessions = self.sessions();
            let next = sessions.next_use();
            let Some(session) = sessions.open.get_mut(id) else {
                return false;
            };
            let live = now.saturating_sub(session.seen) < SESSION_TIMEOUT;
            let allowed = match principal {
                Some(p) if session.owner.is_some() => session.owner == Some(owner_of(p)),
                Some(p) if live => {
                    session.owner = Some(owner_of(p));
                    streams = std::mem::take(&mut session.streams);
                    true
                }
                None if session.owner.is_none() && live => {
                    session.seen = now;
                    true
                }
                _ => false,
            };
            if allowed {
                session.used = next;
            }
            allowed
        };
        // Outside the lock, because this drops the bodies of the server.
        for stream in streams.iter().filter_map(Weak::upgrade) {
            stream.end();
        }
        allowed
    }

    /// The body of a stream without a token. `None` when the session has an owner by now.
    fn anonymous_stream(&self, id: &str, body: ZitadelBody) -> Option<ZitadelBody> {
        let stream = Arc::new(Stream {
            state: Mutex::new((Some(body), None)),
        });
        let mut sessions = self.sessions();
        let session = sessions.open.get_mut(id).filter(|s| s.owner.is_none())?;
        session.streams.retain(|s| s.strong_count() > 0);
        session.streams.push(Arc::downgrade(&stream));
        Some(ZitadelBody::new(Closable(stream)))
    }

    /// Keeps the session that was just opened. The result names those that the service of
    /// `rmcp` must close.
    fn remember(
        &self,
        id: &str,
        principal: Option<&ZitadelPrincipal>,
        server: Backend,
    ) -> Vec<String> {
        let now = self.inner.auth.services().unix_now();
        let session = Session {
            server,
            owner: principal.map(owner_of),
            seen: if principal.is_some() { 0 } else { now },
            used: 0,
            streams: Vec::new(),
        };
        let dropped = self.sessions().insert(id, session, now);
        // Outside the lock, because this drops the bodies of the server.
        dropped
            .into_iter()
            .map(|(id, session)| {
                for stream in session.streams.iter().filter_map(Weak::upgrade) {
                    stream.end();
                }
                id
            })
            .collect()
    }

    fn forget(&self, id: &str) {
        self.sessions().open.remove(id);
    }

    /// The span of one call. The tool is named only when it exists.
    fn operation(&self, message: &Message, server: Option<&Backend>) -> Operation {
        let mut operation = Operation::new(
            telemetry::SPAN_MCP_CALL,
            telemetry::span!(telemetry::SPAN_MCP_CALL, mcp.method.name, zitadel.mcp.tool),
        );
        operation.server(self.inner.resource_url.as_str());
        if !message.method.is_empty() {
            operation.set(telemetry::ATTRIBUTE_MCP_METHOD, message.method.clone());
        }
        if message.method == "tools/call" && server.and_then(|s| s.tool(&message.name)).is_some() {
            operation.set(telemetry::ATTRIBUTE_MCP_TOOL, message.name.clone());
        }
        operation
    }

    /// The rules and the policy decision.
    async fn authorize(
        &self,
        principal: Option<&ZitadelPrincipal>,
        message: &Message,
        stream: bool,
        server: &Backend,
        scheme: Option<Scheme>,
    ) -> std::result::Result<(), Response> {
        let targets = self.rules(principal, message, stream, server, scheme)?;
        if let Some(principal) = principal {
            self.decide(principal, targets, message).await?;
        }
        Ok(())
    }

    /// Whether the lists of the server fit, which a named call needs before its entry is resolved.
    /// The lists are read without the token and the session of the caller, so one read serves every
    /// caller, as Node reads its rules. A server that answers no list without its session is read in
    /// the session of the caller instead, and a list that cannot be read there is not refused.
    async fn lists_fit<S, R>(
        &self,
        parts: &http::request::Parts,
        server: &Backend,
        session: Option<&str>,
        call: &Value,
        inner: &mut S,
    ) -> bool
    where
        S: tower_service::Service<http::Request<ZitadelBody>, Response = http::Response<R>>,
        S::Error: Into<Infallible>,
        R: http_body::Body<Data = Bytes> + Send + 'static,
        R::Error: Into<BoxError>,
    {
        let mut bare = parts.clone();
        bare.headers.remove(header::AUTHORIZATION);
        bare.headers.remove(SESSION);
        let shared = self.inner.lists.shared();
        let read = *shared
            .get_or_init(|| async {
                CHECKED
                    .scope(server.clone(), filter::pages_fit(inner, &bare, call))
                    .await
            })
            .await;
        if let Some(fits) = read {
            return fits;
        }
        self.inner.lists.forget(&shared);
        let Some(session) = session else {
            return true;
        };
        let read = self.inner.lists.session(session);
        let verdict = *read
            .get_or_init(|| async {
                CHECKED
                    .scope(server.clone(), filter::pages_fit(inner, parts, call))
                    .await
            })
            .await;
        let Some(fits) = verdict else {
            self.inner.lists.forget_session(session, &read);
            return true;
        };
        fits
    }

    /// The server says that a list changed, so the lists that named calls read are read again.
    pub(super) fn lists_changed(&self) {
        self.inner.lists.clear();
    }

    /// The session and the rules. Without a token the rules answer first: a call that needs a
    /// token gets 401 in every session, so that the client logs in.
    async fn admit<S, R>(
        &self,
        parts: &http::request::Parts,
        principal: Option<&ZitadelPrincipal>,
        message: &Message,
        server: &Backend,
        id: Option<&str>,
        inner: &mut S,
    ) -> std::result::Result<(), Response>
    where
        S: tower_service::Service<http::Request<ZitadelBody>, Response = http::Response<R>>,
        S::Error: Into<Infallible>,
        R: http_body::Body<Data = Bytes> + Send + 'static,
        R::Error: Into<BoxError>,
    {
        if named(&message.method) {
            let call = message.id.clone().unwrap_or_else(|| json!("zitadel.lists"));
            if !self.lists_fit(parts, server, id, &call, inner).await {
                return Err(because(
                    status(StatusCode::SERVICE_UNAVAILABLE),
                    ZitadelErrorCode::ServerUnavailable,
                ));
            }
        }
        // A `GET` and a `DELETE` carry no message: they read the stream of a session and end it.
        let stream = matches!(parts.method, Method::GET | Method::DELETE);
        let scheme = dpop::token(parts).ok().flatten().map(|(scheme, _)| scheme);
        if principal.is_none() {
            self.authorize(None, message, stream, server, scheme)
                .await?;
        }
        if let Some(id) = id
            && !self.session_allowed(id, principal)
        {
            return Err(because(
                status(StatusCode::NOT_FOUND),
                ZitadelErrorCode::PermissionMissing,
            ));
        }
        if principal.is_some() {
            self.authorize(principal, message, stream, server, scheme)
                .await?;
        }
        Ok(())
    }

    /// The caller of a request with a token, and the headers of its proof for the answer.
    async fn authenticate(
        &self,
        parts: &http::request::Parts,
        bytes: &Bytes,
    ) -> std::result::Result<Option<(ZitadelPrincipal, http::HeaderMap)>, Response> {
        let present = parts.headers.contains_key(header::AUTHORIZATION)
            || parts.uri.query().is_some_and(|q| {
                url::form_urlencoded::parse(q.as_bytes()).any(|(k, _)| k == "access_token")
            });
        if !present {
            return Ok(None);
        }
        let challenge = || {
            because(
                self.challenge(
                    StatusCode::UNAUTHORIZED,
                    ZitadelChallenge::bearer(),
                    None,
                    false,
                ),
                ZitadelErrorCode::LoginRequired,
            )
        };
        let mut copy = http::Request::new(()).into_parts().0;
        copy.method = parts.method.clone();
        copy.uri = parts.uri.clone();
        copy.headers = parts.headers.clone();
        // The `htu` of a proof is the resource address, wherever the endpoint is mounted.
        if dpop::dpop(&self.inner.resource.proofs).is_some() {
            let path = self.inner.address.path();
            let path = match parts.uri.query() {
                Some(query) => format!("{path}?{query}"),
                None => path.to_owned(),
            };
            if let Ok(uri) = path.parse() {
                copy.uri = uri;
            }
        }
        let mut guarded = ZitadelGuardRequest::new(copy);
        guarded.body = Some(bytes.clone());
        match self.inner.resource.decide(guarded).await {
            ZitadelGuardResult::Proceed(proceed) => {
                let headers = proceed.headers;
                proceed
                    .principal
                    .map(|principal| Some((principal, headers)))
                    .ok_or_else(challenge)
            }
            ZitadelGuardResult::Refuse(refuse) => {
                let reason = refuse.code;
                let mut response = refuse.into_response();
                if let Some(address) = &self.inner.metadata_url
                    && let Ok(default) = ZitadelResourceDocument::address(&self.inner.resource_url)
                {
                    let values: Vec<_> = response
                        .headers()
                        .get_all(header::WWW_AUTHENTICATE)
                        .iter()
                        .map(|value| {
                            value
                                .to_str()
                                .ok()
                                .and_then(|v| {
                                    v.replace(default.as_str(), address.as_str()).parse().ok()
                                })
                                .unwrap_or_else(|| value.clone())
                        })
                        .collect();
                    response.headers_mut().remove(header::WWW_AUTHENTICATE);
                    for value in values {
                        response
                            .headers_mut()
                            .append(header::WWW_AUTHENTICATE, value);
                    }
                }
                Err(because(response, reason))
            }
            ZitadelGuardResult::Redirect(_) => Err(challenge()),
        }
    }

    /// Everything before the service of `rmcp`. The error is the answer of the endpoint.
    #[allow(clippy::too_many_lines)]
    async fn check<B, S, R>(
        &self,
        request: http::Request<B>,
        open: &Open,
        stateful: bool,
        inner: &mut S,
    ) -> std::result::Result<Checked, Response>
    where
        B: http_body::Body<Data = Bytes> + Send + 'static,
        B::Error: Into<BoxError>,
        S: tower_service::Service<http::Request<ZitadelBody>, Response = http::Response<R>>,
        S::Error: Into<Infallible>,
        R: http_body::Body<Data = Bytes> + Send + 'static,
        R::Error: Into<BoxError>,
    {
        let (mut parts, body) = request.into_parts();
        if !self.host_allowed(&parts) {
            return Err(status(StatusCode::MISDIRECTED_REQUEST));
        }
        if let Some(kind) = self.well_known(parts.uri.path()) {
            return Err(self.serve_document(&kind, &parts).await);
        }
        // A page of another site must not reach the server of a user (DNS rebinding).
        if !self.origin_allowed(&parts.headers) {
            return Err(status(StatusCode::FORBIDDEN));
        }
        // A browser sends a preflight without a token. It asks and does nothing.
        if parts.method == Method::OPTIONS
            && parts.headers.contains_key(header::ORIGIN)
            && parts
                .headers
                .contains_key(header::ACCESS_CONTROL_REQUEST_METHOD)
        {
            return Err(Self::preflight(&parts.headers));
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
        // In a session the rules are those of the server that the session was opened with.
        // Without sessions the header means nothing.
        let id = parts
            .headers
            .get(SESSION)
            .filter(|_| stateful)
            // A header that is no text names no session, so it gets 404.
            .map(|v| String::from_utf8_lossy(v.as_bytes()).into_owned());
        let server = match &id {
            Some(id) => self.server_of(id),
            None => Some(open(&parts).map_err(|error| {
                tracing::error!(%error, "the server factory failed");
                status(StatusCode::INTERNAL_SERVER_ERROR)
            })?),
        };
        // The token is checked before the rules are read, so that a caller without one learns
        // nothing about the entries.
        let operation = self.operation(&message, server.as_ref());
        let outcome = operation
            .run(async {
                // Somebody else's session and an unknown one have the same answer.
                let unknown = || {
                    because(
                        status(StatusCode::NOT_FOUND),
                        ZitadelErrorCode::PermissionMissing,
                    )
                };
                let server = server.clone().ok_or_else(unknown)?;
                let (principal, headers) = self.authenticate(&parts, &bytes).await?.unzip();
                let headers = headers.unwrap_or_default();
                if let Err(mut answer) = self
                    .admit(
                        &parts,
                        principal.as_ref(),
                        &message,
                        &server,
                        id.as_deref(),
                        inner,
                    )
                    .await
                {
                    dpop::append(answer.headers_mut(), headers);
                    return Err(answer);
                }
                Ok::<_, Response>((principal, server, headers))
            })
            .await;
        operation.end_code(outcome.as_ref().err().and_then(refusal));
        let (principal, server, headers) = outcome?;
        let anonymous_stream = id.filter(|_| principal.is_none() && parts.method == Method::GET);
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
                url_mode: url_mode(&message.params),
            });
        }
        let body = ZitadelBody::new(Full::new(bytes));
        let request = http::Request::from_parts(parts, body);
        Ok(Checked {
            request,
            principal,
            call: message.id,
            server,
            anonymous_stream,
            headers,
        })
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
        let parts = request.into_parts().0;
        Box::pin(async move {
            Ok(document
                .endpoint
                .serve_document(&document.kind, &parts)
                .await)
        })
    }
}

/// Ends a session in the service of `rmcp`, which would else keep it until it is idle.
type Close = Arc<dyn Fn(String) + Send + Sync>;

/// The service of `rmcp` behind the endpoint, which [`ZitadelMcpEndpoint::serve`] builds.
#[derive(Clone)]
pub struct ZitadelMcpEndpointService<S> {
    endpoint: ZitadelMcpEndpoint,
    inner: S,
    open: Open,
    stateful: bool,
    close: Close,
}

impl<S, B, R> tower_service::Service<http::Request<B>> for ZitadelMcpEndpointService<S>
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
        let endpoint = self.endpoint.clone();
        let open = self.open.clone();
        let stateful = self.stateful;
        let ending = self.close.clone();
        let clone = self.inner.clone();
        let mut inner = std::mem::replace(&mut self.inner, clone);
        Box::pin(async move {
            let origin = request
                .headers()
                .get(header::ORIGIN)
                .filter(|_| endpoint.origin_allowed(request.headers()))
                .cloned();
            let checked = match endpoint.check(request, &open, stateful, &mut inner).await {
                Ok(checked) => checked,
                Err(mut answer) => {
                    ZitadelMcpEndpoint::expose(origin, &mut answer);
                    return Ok(answer);
                }
            };
            let Checked {
                request,
                principal,
                call,
                server,
                anonymous_stream,
                headers,
            } = checked;
            let ends = (request.method() == Method::DELETE)
                .then(|| request.headers().get(SESSION).cloned())
                .flatten();
            let had_session = request.headers().contains_key(SESSION);
            // Every server that `rmcp` asks for during this request is the checked one.
            let mut response = CHECKED
                .scope(server.clone(), filter::all_pages(&mut inner, request))
                .await;
            // The end of a session has no content.
            if ends.is_some() && response.status() == StatusCode::ACCEPTED {
                *response.status_mut() = StatusCode::NO_CONTENT;
            }
            if response.status().is_success() {
                if let Some(id) = ends.as_ref().and_then(|v| v.to_str().ok()) {
                    endpoint.forget(id);
                } else if !had_session
                    && let Some(id) = response
                        .headers()
                        .get(SESSION)
                        .and_then(|v| v.to_str().ok())
                {
                    for dropped in endpoint.remember(id, principal.as_ref(), server.clone()) {
                        ending(dropped);
                    }
                }
            }
            // `rmcp` routes an answer by the `id`, and replays it on a `GET`, so every answer
            // is read, whatever the request asked for.
            let mut response = filter::filter(response, endpoint.clone(), principal, call, server);
            if let Some(id) = anonymous_stream
                && response.status().is_success()
            {
                let (parts, body) = response.into_parts();
                response = match endpoint.anonymous_stream(&id, body) {
                    Some(body) => http::Response::from_parts(parts, body),
                    None => because(
                        status(StatusCode::NOT_FOUND),
                        ZitadelErrorCode::PermissionMissing,
                    ),
                };
            }
            dpop::append(response.headers_mut(), headers);
            ZitadelMcpEndpoint::expose(origin, &mut response);
            Ok(response)
        })
    }
}

#[cfg(test)]
#[path = "endpoint_test.rs"]
pub(crate) mod tests;
