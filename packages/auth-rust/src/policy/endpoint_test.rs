use std::cell::RefCell;
use std::collections::{BTreeMap, BTreeSet, HashSet};
use std::sync::Once;
use std::sync::atomic::{AtomicU64, AtomicUsize, Ordering};
use std::time::Duration;

use rmcp::handler::server::router::prompt::PromptRoute;
use rmcp::model::{
    CallToolRequestParams, CallToolResponse, CallToolResult, ContentBlock, GetPromptRequestParams,
    GetPromptResponse, GetPromptResult, ListPromptsResult, ListResourceTemplatesResult,
    ListResourcesResult, ListToolsResult, MetaObject, PaginatedRequestParams,
    ReadResourceRequestParams, ReadResourceResponse, ReadResourceResult, Resource,
    ResourceContents, ResourceTemplate, SubscribeRequestParams,
};
use rmcp::service::RequestContext;
use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
use rmcp::transport::streamable_http_server::{StreamableHttpServerConfig, StreamableHttpService};
use rmcp::{ErrorData, RoleServer, ServerHandler};
use tower_service::Service as _;
use tracing::field::{Field, Visit};
use tracing::span::{Attributes, Id, Record};
use tracing::{Event, Metadata, Subscriber};

use super::*;
use crate::config::ZitadelAuthConfig;
use crate::credential::{ZitadelAccessToken, ZitadelSealer, ZitadelSecret};
use crate::dialect::ZitadelDialect as _;
use crate::port::ZitadelMemoryCache;
use crate::proof::{
    ZitadelDPoPChecker, ZitadelDPoPSender, ZitadelProofSender as _, ZitadelReplayGuard,
};
use crate::testkit::{ZitadelFakeIssuer, ZitadelFakeUser, ZitadelFixedClock, ec_signer};

pub(crate) const API: &str = "https://mcp.test/mcp";
pub(crate) const START: u64 = 1_800_000_000;

pub(crate) fn object(value: &Value) -> Option<MetaObject> {
    value.as_object().cloned().map(MetaObject)
}

pub(crate) fn ruled(policy: &Value) -> Value {
    if policy.is_null() {
        json!({})
    } else {
        json!({ ZitadelPolicy::KEY: policy })
    }
}

/// What a test server has: each entry with its `_meta`.
#[derive(Clone, Default)]
pub(crate) struct Todos {
    pub(crate) tools: Arc<Mutex<BTreeMap<String, Value>>>,
    pub(crate) prompts: BTreeMap<String, Value>,
    pub(crate) resources: BTreeMap<String, Value>,
    pub(crate) templates: BTreeMap<String, Value>,
    /// The names of resources and templates, when they differ from the address.
    pub(crate) names: BTreeMap<String, String>,
    pub(crate) rules: Vec<(String, ZitadelPolicy)>,
    pub(crate) page: usize,
    /// The arguments that every tool declares.
    pub(crate) arguments: Vec<&'static str>,
    /// The list requests that the server answered, for every page of every list.
    pub(crate) reads: Arc<AtomicUsize>,
}

impl Todos {
    pub(crate) fn with_tools(tools: &Value) -> Self {
        let todos = Self::default();
        for (name, meta) in tools.as_object().unwrap() {
            todos.set_tool(name, meta.clone());
        }
        todos
    }

    pub(crate) fn set_tool(&self, name: &str, meta: Value) {
        self.tools.lock().unwrap().insert(name.to_owned(), meta);
    }

    fn tool(&self, name: &str) -> Option<Tool> {
        let meta = self.tools.lock().unwrap().get(name)?.clone();
        let properties: serde_json::Map<String, Value> = self
            .arguments
            .iter()
            .map(|a| ((*a).to_owned(), json!({"type": "string"})))
            .collect();
        let schema = json!({"type": "object", "properties": properties});
        let mut tool = Tool::new(
            name.to_owned(),
            "",
            schema.as_object().cloned().unwrap_or_default(),
        );
        tool.meta = object(&meta).filter(|m| !m.0.is_empty());
        Some(tool)
    }

    fn name_of(&self, address: &str) -> String {
        self.names
            .get(address)
            .map_or_else(|| address.to_owned(), Clone::clone)
    }

    /// One page of a list, and the cursor of the next.
    fn page<T>(
        &self,
        all: Vec<T>,
        request: Option<PaginatedRequestParams>,
    ) -> (Vec<T>, Option<String>) {
        let from = request
            .and_then(|r| r.cursor)
            .map_or(0, |c| c.parse().unwrap());
        let size = if self.page == 0 { all.len() } else { self.page };
        let next = (from + size < all.len()).then(|| (from + size).to_string());
        (all.into_iter().skip(from).take(size).collect(), next)
    }

    /// This server with the rules of its prompts and resources.
    pub(crate) fn hosted(&self) -> ZitadelMcpServer<Self> {
        let mut prompts = PromptRouter::<Self>::new();
        for prompt in self.prompt_list() {
            prompts.add_route(PromptRoute::new_dyn(prompt, |_| {
                Box::pin(async { Ok(GetPromptResult::new(Vec::new()).into()) })
            }));
        }
        ZitadelMcpServer::new(self.clone())
            .prompts(prompts)
            .resource_rules(self.rules.clone())
    }

    fn prompt_list(&self) -> Vec<Prompt> {
        self.prompts
            .iter()
            .map(|(name, meta)| {
                let mut prompt = Prompt::new(name.clone(), None::<String>, None);
                prompt.meta = object(meta);
                prompt
            })
            .collect()
    }
}

macro_rules! paged {
    ($kind:ident, $member:ident, $entries:expr, $next:expr) => {{
        let mut result = $kind::with_all_items($entries);
        result.next_cursor = $next;
        debug_assert!(result.$member.len() < 10_000);
        Ok(result)
    }};
}

#[allow(clippy::unused_async_trait_impl)]
impl ServerHandler for Todos {
    fn get_tool(&self, name: &str) -> Option<Tool> {
        self.tool(name)
    }

    async fn list_tools(
        &self,
        request: Option<PaginatedRequestParams>,
        _: RequestContext<RoleServer>,
    ) -> std::result::Result<ListToolsResult, ErrorData> {
        self.reads.fetch_add(1, Ordering::Relaxed);
        let names: Vec<String> = self.tools.lock().unwrap().keys().cloned().collect();
        let all = names.iter().filter_map(|n| self.tool(n)).collect();
        let (entries, next) = self.page(all, request);
        paged!(ListToolsResult, tools, entries, next)
    }

    async fn list_prompts(
        &self,
        request: Option<PaginatedRequestParams>,
        _: RequestContext<RoleServer>,
    ) -> std::result::Result<ListPromptsResult, ErrorData> {
        self.reads.fetch_add(1, Ordering::Relaxed);
        let (entries, next) = self.page(self.prompt_list(), request);
        paged!(ListPromptsResult, prompts, entries, next)
    }

    async fn list_resources(
        &self,
        request: Option<PaginatedRequestParams>,
        _: RequestContext<RoleServer>,
    ) -> std::result::Result<ListResourcesResult, ErrorData> {
        self.reads.fetch_add(1, Ordering::Relaxed);
        let all = self
            .resources
            .keys()
            .map(|uri| Resource::new(uri.clone(), self.name_of(uri)))
            .collect();
        let (entries, next) = self.page(all, request);
        paged!(ListResourcesResult, resources, entries, next)
    }

    async fn list_resource_templates(
        &self,
        request: Option<PaginatedRequestParams>,
        _: RequestContext<RoleServer>,
    ) -> std::result::Result<ListResourceTemplatesResult, ErrorData> {
        self.reads.fetch_add(1, Ordering::Relaxed);
        let all = self
            .templates
            .keys()
            .map(|uri| ResourceTemplate::new(uri.clone(), self.name_of(uri)))
            .collect();
        let (entries, next) = self.page(all, request);
        paged!(
            ListResourceTemplatesResult,
            resource_templates,
            entries,
            next
        )
    }

    async fn get_prompt(
        &self,
        _: GetPromptRequestParams,
        _: RequestContext<RoleServer>,
    ) -> std::result::Result<GetPromptResponse, ErrorData> {
        Ok(GetPromptResult::new(Vec::new()).into())
    }

    async fn read_resource(
        &self,
        request: ReadResourceRequestParams,
        _: RequestContext<RoleServer>,
    ) -> std::result::Result<ReadResourceResponse, ErrorData> {
        let contents = ResourceContents::text("content", request.uri);
        Ok(ReadResourceResult::new(vec![contents]).into())
    }

    async fn subscribe(
        &self,
        _: SubscribeRequestParams,
        _: RequestContext<RoleServer>,
    ) -> std::result::Result<(), ErrorData> {
        Ok(())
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

pub(crate) fn application(clock: &ZitadelFixedClock) -> (ZitadelFakeIssuer, ZitadelAuth) {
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

pub(crate) type Answered = (u16, http::HeaderMap, String);

/// An endpoint over a test server, with its login server.
pub(crate) struct World {
    pub(crate) issuer: ZitadelFakeIssuer,
    pub(crate) clock: ZitadelFixedClock,
    pub(crate) endpoint: ZitadelMcpEndpoint,
    pub(crate) service:
        ZitadelMcpEndpointService<StreamableHttpService<Arc<Todos>, LocalSessionManager>>,
    pub(crate) todos: Todos,
}

pub(crate) fn builder(auth: &ZitadelAuth) -> ZitadelMcpEndpointBuilder {
    ZitadelMcpEndpoint::builder(auth).resource_url(API.parse().unwrap())
}

/// Tools only, without a session.
pub(crate) fn serve(tools: &Value) -> World {
    world(Todos::with_tools(tools), false, |b| b)
}

/// Tools only, which the endpoint lists as a server does with `.tools(..)`.
pub(crate) fn serve_listed(tools: &Value) -> World {
    use rmcp::handler::server::router::tool::ToolRoute;
    let todos = Todos::with_tools(tools);
    let mut router = ToolRouter::<Todos>::new();
    for name in tools.as_object().into_iter().flat_map(|t| t.keys()) {
        if let Some(tool) = todos.tool(name) {
            router.add_route(ToolRoute::new_dyn(tool, |_| {
                Box::pin(async { Ok(CallToolResult::success(Vec::new()).into()) })
            }));
        }
    }
    world(todos, false, |b| b.tools(router))
}

pub(crate) fn world(
    todos: Todos,
    stateful: bool,
    setup: impl FnOnce(ZitadelMcpEndpointBuilder) -> ZitadelMcpEndpointBuilder,
) -> World {
    let clock = ZitadelFixedClock::at(START);
    let (issuer, auth) = application(&clock);
    let factory = {
        let todos = todos.clone();
        move |_: &http::request::Parts| Ok(todos.hosted())
    };
    let endpoint = setup(builder(&auth)).build().unwrap();
    let config = StreamableHttpServerConfig::default()
        .with_legacy_session_mode(stateful)
        .with_json_response(true)
        .with_allowed_hosts(["mcp.test"]);
    let service = endpoint.serve(factory, Arc::new(LocalSessionManager::default()), config);
    World {
        issuer,
        clock,
        endpoint,
        service,
        todos,
    }
}

impl World {
    pub(crate) async fn token(&self, name: &str) -> String {
        self.token_of(&ZitadelFakeUser::new(name)).await
    }

    pub(crate) async fn token_of(&self, user: &ZitadelFakeUser) -> String {
        self.issuer.access_token(user, API, 600).await
    }

    /// The answer of the endpoint, whose body is not read yet.
    pub(crate) async fn head(
        &self,
        method: &str,
        path: &str,
        token: Option<&str>,
        headers: &[(&str, &str)],
        body: Vec<u8>,
    ) -> Response {
        let mut request = http::Request::builder()
            .method(method)
            .uri(path)
            .header("host", "mcp.test")
            .header("content-type", "application/json")
            .header("accept", "application/json, text/event-stream")
            .header("mcp-protocol-version", "2025-06-18")
            .body(Full::new(Bytes::from(body)))
            .unwrap();
        if let Some(token) = token {
            let value = format!("Bearer {token}").parse().unwrap();
            request.headers_mut().insert(header::AUTHORIZATION, value);
        }
        for (name, value) in headers {
            let name: http::HeaderName = name.parse().unwrap();
            request.headers_mut().insert(name, value.parse().unwrap());
        }
        self.service.clone().call(request).await.unwrap()
    }

    pub(crate) async fn request(
        &self,
        method: &str,
        path: &str,
        token: Option<&str>,
        headers: &[(&str, &str)],
        body: Vec<u8>,
    ) -> Answered {
        let response = self.head(method, path, token, headers, body).await;
        let status = response.status().as_u16();
        let head = response.headers().clone();
        let body = response.into_body().collect().await.unwrap().to_bytes();
        (status, head, String::from_utf8_lossy(&body).into_owned())
    }

    /// One `POST`. The text holds the challenge and the body.
    pub(crate) async fn send(
        &self,
        token: Option<&str>,
        body: impl Into<Vec<u8>>,
    ) -> (u16, String) {
        let (status, head, text) = self.request("POST", "/mcp", token, &[], body.into()).await;
        let challenge = head
            .get(header::WWW_AUTHENTICATE)
            .and_then(|v| v.to_str().ok())
            .unwrap_or_default();
        (status, format!("{challenge}{text}"))
    }

    /// Opens a session and returns its ID.
    pub(crate) async fn open(&self, token: Option<&str>) -> String {
        let (status, head, text) = self
            .request("POST", "/mcp", token, &[], initialize().into_bytes())
            .await;
        let id = head
            .get(SESSION)
            .unwrap_or_else(|| panic!("{status} {text}"));
        let id = id.to_str().unwrap().to_owned();
        let ready = json!({"jsonrpc": "2.0", "method": "notifications/initialized"});
        self.request(
            "POST",
            "/mcp",
            token,
            &[(SESSION, &id)],
            ready.to_string().into(),
        )
        .await;
        id
    }

    /// The status of one request of a session.
    pub(crate) async fn step(
        &self,
        token: Option<&str>,
        method: &str,
        session: &str,
        body: &str,
    ) -> u16 {
        self.head(method, "/mcp", token, &[(SESSION, session)], body.into())
            .await
            .status()
            .as_u16()
    }
}

pub(crate) fn rpc(method: &str, params: &Value) -> String {
    json!({"jsonrpc": "2.0", "id": 1, "method": method, "params": params}).to_string()
}

pub(crate) fn call(name: &str, arguments: &Value) -> String {
    rpc("tools/call", &json!({"name": name, "arguments": arguments}))
}

pub(crate) fn list() -> String {
    rpc("tools/list", &json!({}))
}

pub(crate) fn read(uri: &str) -> String {
    rpc("resources/read", &json!({ "uri": uri }))
}

pub(crate) fn initialize() -> String {
    rpc(
        "initialize",
        &json!({"protocolVersion": "2025-06-18", "capabilities": {},
            "clientInfo": {"name": "c", "version": "1"}}),
    )
}

pub(crate) fn shared() -> Value {
    json_mcp_gate()
}

/// A user of a shared vector file.
pub(crate) fn user(name: &str, spec: &Value) -> ZitadelFakeUser {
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

pub(crate) async fn tokens(world: &World, vectors: &Value) -> BTreeMap<String, String> {
    let mut tokens = BTreeMap::new();
    for (name, spec) in vectors["callers"].as_object().unwrap() {
        let token = world.token_of(&user(name, spec)).await;
        tokens.insert(name.clone(), token);
    }
    tokens
}

/// The token of the caller that a case names.
pub(crate) fn of<'a>(tokens: &'a BTreeMap<String, String>, caller: &Value) -> Option<&'a str> {
    caller.as_str().map(|c| tokens[c].as_str())
}

/// The users of the guarded server.
async fn boss(world: &World) -> String {
    let user = ZitadelFakeUser::new("boss")
        .team("acme")
        .role("admin", "acme");
    world.token_of(&user).await
}

/// Tools and resources, with their rules.
pub(crate) fn guarded_with(
    stateful: bool,
    setup: impl FnOnce(ZitadelMcpEndpointBuilder) -> ZitadelMcpEndpointBuilder,
) -> World {
    let mut todos = Todos::with_tools(&json!({
        "open": ruled(&json!({"public": true})),
        "plain": {},
        "secret": ruled(&json!({"roles": ["admin"]})),
    }));
    todos.arguments = vec!["listId"];
    let admin = || ZitadelPolicy::new().roles(["admin"]);
    let mut rules: Vec<(String, ZitadelPolicy)> = [
        "file:///docs/admin",
        "file:///docs/top secret",
        "file:///docs/caf\u{e9}",
        "file:///docs/a%20b",
        "doc://secret",
    ]
    .into_iter()
    .map(|uri| (uri.to_owned(), admin()))
    .collect();
    for template in [
        "doc://{+path}",
        "file:///docs/{+name}",
        "file:///items/{name}",
        "note://{id}",
    ] {
        rules.push((template.to_owned(), ZitadelPolicy::new()));
    }
    for (uri, _) in &rules {
        if uri.contains('{') {
            todos.templates.insert(uri.clone(), json!({}));
        } else {
            todos.resources.insert(uri.clone(), json!({}));
        }
    }
    todos.rules = rules;
    world(todos, stateful, setup)
}

pub(crate) fn guarded(stateful: bool) -> World {
    guarded_with(stateful, |b| b)
}

pub(crate) mod the_decider_of_the_application {
    use super::*;
    use crate::failure::ZitadelAuthError;
    use crate::permission::{ZitadelAnswer, ZitadelDecider, ZitadelQuestion};
    use async_trait::async_trait;

    #[derive(Clone, Copy)]
    pub(crate) enum Verdict {
        Deny,
        RefusesRolesOnly,
        Unavailable,
        Broken,
    }

    #[async_trait]
    impl ZitadelDecider for Verdict {
        async fn decide(
            &self,
            questions: &[ZitadelQuestion],
        ) -> crate::failure::Result<Vec<ZitadelAnswer>> {
            match self {
                Self::Deny | Self::RefusesRolesOnly => Ok(questions
                    .iter()
                    .map(|_| ZitadelAnswer::new(false, "test"))
                    .collect()),
                Self::Unavailable => Err(ZitadelAuthError::unavailable()),
                Self::Broken => Err(ZitadelAuthError::config_invalid("decider")),
            }
        }

        fn answers_roles(&self) -> bool {
            true
        }

        fn answers_scopes(&self) -> bool {
            !matches!(self, Self::RefusesRolesOnly)
        }
    }

    async fn listed(verdict: Verdict, user: ZitadelFakeUser) -> (u16, String) {
        let world = deciding(verdict);
        let token = world.token_of(&user).await;
        world.send(Some(&token), list()).await
    }

    #[tokio::test]
    async fn hides_a_tool_that_the_decider_refuses_from_the_list() {
        let boss = ZitadelFakeUser::new("boss")
            .team("acme")
            .role("admin", "acme")
            .scope("todos:delete");
        let (status, text) = listed(Verdict::Deny, boss).await;
        assert_eq!(status, 200, "{text}");
        assert!(text.contains(r#""name":"plain""#), "{text}");
        assert!(!text.contains(r#""name":"admin""#), "{text}");
        assert!(!text.contains(r#""name":"scoped""#), "{text}");
    }

    #[tokio::test]
    async fn lists_a_scope_that_the_decider_does_not_answer_even_when_the_token_lacks_it() {
        let ada = ZitadelFakeUser::new("ada").team("acme");
        let (status, text) = listed(Verdict::RefusesRolesOnly, ada).await;
        assert_eq!(status, 200, "{text}");
        assert!(text.contains(r#""name":"scoped""#), "{text}");
        assert!(!text.contains(r#""name":"admin""#), "{text}");
    }

    #[tokio::test]
    async fn hides_a_prompt_that_the_decider_refuses_from_the_list() {
        let world = deciding(Verdict::Deny);
        let boss = ZitadelFakeUser::new("boss")
            .team("acme")
            .role("admin", "acme");
        let token = world.token_of(&boss).await;
        let (status, text) = world
            .send(Some(&token), rpc("prompts/list", &json!({})))
            .await;
        assert_eq!(status, 200, "{text}");
        assert!(text.contains(r#""name":"plain""#), "{text}");
        assert!(!text.contains(r#""name":"admin""#), "{text}");
    }

    #[tokio::test]
    async fn hides_a_resource_that_the_decider_refuses_from_the_list() {
        let world = deciding(Verdict::Deny);
        let boss = ZitadelFakeUser::new("boss")
            .team("acme")
            .role("admin", "acme");
        let token = world.token_of(&boss).await;
        let (status, text) = world
            .send(Some(&token), rpc("resources/list", &json!({})))
            .await;
        assert_eq!(status, 200, "{text}");
        assert!(text.contains(r#""uri":"todo://plain""#), "{text}");
        assert!(!text.contains(r#""uri":"todo://admin""#), "{text}");
    }

    #[tokio::test]
    async fn a_temporary_error_of_the_decider_fails_the_list() {
        let boss = ZitadelFakeUser::new("boss")
            .team("acme")
            .role("admin", "acme")
            .scope("todos:delete");
        let (_, text) = listed(Verdict::Unavailable, boss).await;
        assert!(text.contains(r#""code":-32603"#), "{text}");
    }

    pub(crate) fn deciding(verdict: Verdict) -> World {
        let clock = ZitadelFixedClock::at(START);
        let issuer = ZitadelFakeIssuer::new(clock.clone());
        let variables = [
            ("ZITADEL_ISSUER", ZitadelFakeIssuer::ISSUER),
            ("ZITADEL_CLIENT_ID", "client"),
        ]
        .map(|(k, v)| (k.into(), v.into()));
        let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(variables).unwrap())
            .http_client(issuer.clone())
            .clock(clock.clone())
            .decider(verdict)
            .build()
            .unwrap();
        let mut todos = Todos::with_tools(&json!({
            "plain": {},
            "admin": ruled(&json!({"roles": ["admin"]})),
            "scoped": ruled(&json!({"scopes": ["todos:delete"]})),
        }));
        todos.prompts = BTreeMap::from([
            ("plain".to_owned(), json!({})),
            ("admin".to_owned(), ruled(&json!({"roles": ["admin"]}))),
        ]);
        todos.resources = BTreeMap::from([
            ("todo://plain".to_owned(), json!({})),
            (
                "todo://admin".to_owned(),
                ruled(&json!({"roles": ["admin"]})),
            ),
        ]);
        todos.rules = vec![
            ("todo://plain".to_owned(), ZitadelPolicy::new()),
            (
                "todo://admin".to_owned(),
                ZitadelPolicy {
                    roles: vec!["admin".to_owned()],
                    ..ZitadelPolicy::new()
                },
            ),
        ];
        let factory = {
            let todos = todos.clone();
            move |_: &http::request::Parts| Ok(todos.hosted())
        };
        let endpoint = builder(&auth).build().unwrap();
        let config = StreamableHttpServerConfig::default()
            .with_legacy_session_mode(false)
            .with_json_response(true)
            .with_allowed_hosts(["mcp.test"]);
        let service = endpoint.serve(factory, Arc::new(LocalSessionManager::default()), config);
        World {
            issuer,
            clock,
            endpoint,
            service,
            todos,
        }
    }

    async fn refused(verdict: Verdict, name: &str, status: u16, says: &str) {
        let world = deciding(verdict);
        let boss = ZitadelFakeUser::new("boss")
            .team("acme")
            .role("admin", "acme")
            .scope("todos:delete");
        let token = world.token_of(&boss).await;
        let (got, text) = world.send(Some(&token), call(name, &json!({}))).await;
        assert_eq!(got, status, "{name}: {text}");
        assert!(text.contains(says), "{name}: {text}");
    }

    #[tokio::test]
    async fn refuses_a_role_that_the_decider_refuses() {
        refused(Verdict::Deny, "admin", 403, "").await;
    }

    #[tokio::test]
    async fn refuses_a_scope_that_the_decider_refuses() {
        refused(Verdict::Deny, "scoped", 403, "insufficient_scope").await;
    }

    #[tokio::test]
    async fn answers_503_when_the_decider_is_unavailable() {
        refused(Verdict::Unavailable, "admin", 503, "").await;
    }

    #[tokio::test]
    async fn refuses_when_the_decider_fails() {
        refused(Verdict::Broken, "admin", 403, "").await;
    }
}

mod gate {
    use super::*;

    #[derive(Clone, Copy)]
    enum Caller {
        Nobody,
        Ada,
        Boss,
        Owner,
        Forged,
        OtherAudience,
        Garbage,
    }

    fn gate_world() -> World {
        let entry = |value: Value| ruled(&value);
        let mut todos = Todos::with_tools(&json!({
            "open": entry(json!({"public": true})),
            "plain": {},
            "admin": entry(json!({"roles": ["admin", "owner"]})),
            "scoped": entry(json!({"scopes": ["todos:delete"]})),
            "strong": entry(json!({"login": {"mfa": true}})),
            "team": entry(json!({"team": {"argument": "team_id"}})),
            "broken": entry(json!({"public": "yes"})),
        }));
        todos.arguments = vec!["team_id"];
        world(todos, false, |b| b)
    }

    async fn gate_token(world: &World, caller: Caller) -> Option<String> {
        let user = |name: &str| ZitadelFakeUser::new(name).team("acme");
        let boss = user("boss")
            .role("owner", "acme")
            .role("admin", "acme")
            .mfa()
            .scope("todos:delete");
        match caller {
            Caller::Nobody => None,
            Caller::Ada => Some(world.token_of(&user("ada")).await),
            Caller::Boss => Some(world.token_of(&boss).await),
            Caller::Owner => Some(world.token_of(&user("owner").role("owner", "acme")).await),
            Caller::Forged => Some(format!("{}x", world.token_of(&user("ada")).await)),
            Caller::OtherAudience => Some(
                world
                    .issuer
                    .access_token(&user("ada"), "https://other.test", 600)
                    .await,
            ),
            Caller::Garbage => Some("bad".to_owned()),
        }
    }

    async fn check(caller: Caller, body: String, status: u16, says: &str) {
        let world = gate_world();
        let token = gate_token(&world, caller).await;
        let (got, text) = world.send(token.as_deref(), body).await;
        assert_eq!(got, status, "{text}");
        assert!(text.contains(says), "{text}");
    }

    #[tokio::test]
    async fn takes_an_empty_authorization_header_as_none() {
        let world = gate_world();
        let (status, head, text) = world
            .request(
                "POST",
                "/mcp",
                None,
                &[("authorization", "")],
                bare_call("plain").into(),
            )
            .await;
        assert_eq!(status, 401, "{text}");
        let challenge = head["www-authenticate"].to_str().unwrap();
        assert!(challenge.contains("resource_metadata"), "{challenge}");
        assert!(!challenge.contains("invalid_token"), "{challenge}");
    }

    #[tokio::test]
    async fn refuses_each_status_with_each_body_by_an_empty_body() {
        let world = gate_world();
        for (caller, name, status) in [
            (Caller::Nobody, "plain", 401),
            (Caller::Ada, "scoped", 403),
            (Caller::OtherAudience, "plain", 401),
        ] {
            let token = gate_token(&world, caller).await;
            let (got, _, text) = world
                .request(
                    "POST",
                    "/mcp",
                    token.as_deref(),
                    &[],
                    bare_call(name).into(),
                )
                .await;
            assert_eq!(got, status, "{name}");
            assert_eq!(text, "", "{name}");
        }
    }

    fn bare_call(name: &str) -> String {
        call(name, &json!({}))
    }

    #[tokio::test]
    async fn lets_anybody_list_and_call_public_tools() {
        check(Caller::Nobody, list(), 200, "open").await;
        check(Caller::Nobody, bare_call("open"), 200, "caller=anonymous").await;
    }

    #[tokio::test]
    async fn gives_the_tool_its_caller() {
        check(Caller::Ada, bare_call("plain"), 200, "caller=ada").await;
    }

    #[tokio::test]
    async fn answers_name_with_claims_and_args_by_status() {
        let world = gate_world();
        let cases = [
            (Caller::Nobody, "plain", json!({}), 401, "resource_metadata"),
            (Caller::Nobody, "unknown", json!({}), 401, ""),
            (Caller::Ada, "nope", json!({}), 403, ""),
            (Caller::Ada, "admin", json!({}), 403, ""),
            (Caller::Boss, "admin", json!({}), 200, "caller=boss"),
            (Caller::Ada, "scoped", json!({}), 403, "insufficient_scope"),
            (Caller::Boss, "scoped", json!({}), 200, "caller=boss"),
            (Caller::Ada, "team", json!({"team_id": "evil"}), 403, ""),
            (
                Caller::Ada,
                "team",
                json!({"team_id": "acme"}),
                200,
                "caller=ada",
            ),
            (
                Caller::Ada,
                "strong",
                json!({}),
                401,
                "insufficient_user_authentication",
            ),
            (Caller::Boss, "strong", json!({}), 200, "caller=boss"),
            (Caller::Ada, "broken", json!({}), 500, ""),
            (Caller::OtherAudience, "plain", json!({}), 401, ""),
        ];
        for (caller, name, args, status, says) in cases {
            let token = gate_token(&world, caller).await;
            let (got, text) = world.send(token.as_deref(), call(name, &args)).await;
            assert_eq!(got, status, "{name}: {text}");
            assert!(text.contains(says), "{name}: {text}");
        }
    }

    #[tokio::test]
    async fn refuses_another_letter_case_of_an_argument() {
        check(
            Caller::Ada,
            call("open", &json!({"Team_Id": "acme"})),
            400,
            "",
        )
        .await;
    }

    #[tokio::test]
    async fn a_forged_token() {
        check(Caller::Forged, bare_call("open"), 401, "invalid_token").await;
    }

    #[tokio::test]
    async fn one_of_two_roles_is_refused() {
        check(Caller::Owner, bare_call("admin"), 403, "").await;
    }

    #[tokio::test]
    async fn names_the_missing_scope_and_the_needed_login_in_the_challenge() {
        let world = gate_world();
        let (_, head, _) = world
            .request("POST", "/mcp", None, &[], bare_call("scoped").into())
            .await;
        let challenge = head["www-authenticate"].to_str().unwrap();
        assert!(challenge.contains(r#"scope="todos:delete""#), "{challenge}");
        let ada = gate_token(&world, Caller::Ada).await;
        let (_, head, _) = world
            .request(
                "POST",
                "/mcp",
                ada.as_deref(),
                &[],
                bare_call("strong").into(),
            )
            .await;
        let challenge = head["www-authenticate"].to_str().unwrap();
        assert!(
            challenge.contains(r#"error="insufficient_user_authentication", acr_values="mfa""#),
            "{challenge}"
        );
        let (_, head, _) = world
            .request(
                "POST",
                "/mcp",
                ada.as_deref(),
                &[],
                bare_call("admin").into(),
            )
            .await;
        assert!(head.get("www-authenticate").is_none());
    }

    #[tokio::test]
    async fn applies_the_rule_of_a_resource() {
        let world = guarded(false);
        let ada = world.token("ada").await;
        let (status, text) = world.send(Some(&ada), read("file:///docs/admin")).await;
        assert_eq!(status, 403, "{text}");
    }

    #[tokio::test]
    async fn refuses_a_batch() {
        let world = gate_world();
        let batch = json!([{"jsonrpc": "2.0", "id": 1, "method": "ping", "params": {}}]);
        let (status, text) = world.send(None, batch.to_string()).await;
        assert_eq!(status, 400, "{text}");
    }

    #[tokio::test]
    async fn refuses_the_body_by_its_number() {
        let todos = Todos::with_tools(&json!({"plain": {}}));
        let world = world(todos, false, |b| b.body_limit(64 * 1024));
        let bodies = [
            (
                r#"{"jsonrpc":"2.0","id":1,"method":"ping","method":"tools/call"}"#.to_owned(),
                400,
            ),
            (format!(r#"{{"a":"{}"}}"#, "x".repeat(70_000)), 413),
            ("[]".to_owned(), 400),
            (format!(r#"{{"method":"{}"}}"#, "a".repeat(2 << 20)), 413),
        ];
        for (body, status) in bodies {
            let (got, text) = world.send(None, body).await;
            assert_eq!(got, status, "{text}");
        }
    }

    #[tokio::test]
    async fn refuses_a_token_that_is_bound_to_a_key_without_a_checker() {
        let world = gate_world();
        let user = ZitadelFakeUser::new("ada")
            .team("acme")
            .claim("cnf", json!({"jkt": "x"}));
        let token = world.token_of(&user).await;
        let (status, _, text) = world
            .request("GET", "/mcp", Some(&token), &[], Vec::new())
            .await;
        assert_eq!(status, 401, "{text}");
    }

    #[tokio::test]
    async fn refuses_a_bound_token_when_no_checker_binds_keys() {
        let world = gate_world();
        let user = ZitadelFakeUser::new("ada")
            .team("acme")
            .claim("cnf", Value::Null);
        let token = world.token_of(&user).await;
        let (status, text) = world.send(Some(&token), call("plain", &json!({}))).await;
        assert_eq!(status, 401, "{text}");
    }

    #[tokio::test]
    async fn what_is_no_token() {
        check(Caller::Garbage, "{}".to_owned(), 401, "").await;
    }

    /// The service of `rmcp` must not keep what the endpoint has dropped, or nothing limits its memory.
    #[tokio::test]
    async fn a_dropped_session_is_closed_in_the_server() {
        use rmcp::transport::streamable_http_server::session::SessionManager as _;

        let world = serve(&json!({}));
        let todos = world.todos.clone();
        let factory = move |_: &http::request::Parts| Ok(todos.hosted());
        let manager = Arc::new(LocalSessionManager::default());
        let config = StreamableHttpServerConfig::default()
            .with_legacy_session_mode(true)
            .with_json_response(true)
            .with_allowed_hosts(["mcp.test"]);
        let service = world.endpoint.serve(factory, Arc::clone(&manager), config);
        let world = World { service, ..world };

        let first = world.open(None).await;
        let id = first.clone().into();
        assert!(manager.has_session(&id).await.unwrap());
        for _ in 0..MAX_ANONYMOUS {
            world.open(None).await;
        }

        let closed = async {
            while manager.has_session(&id).await.unwrap() {
                tokio::task::yield_now().await;
            }
        };
        tokio::time::timeout(std::time::Duration::from_secs(5), closed)
            .await
            .unwrap();
    }

    #[tokio::test]
    async fn a_service_cannot_meet_a_login_rule() {
        let todos = Todos::with_tools(&json!({"strong": ruled(&json!({"login": {"mfa": true}}))}));
        let world = world(todos, false, |b| {
            b.callers([ZitadelPrincipalKind::User, ZitadelPrincipalKind::Service])
        });
        let robot = world.issuer.service_token("robot", API).await;
        let (status, text) = world.send(Some(&robot), call("strong", &json!({}))).await;
        assert_eq!(status, 403, "{text}");
        assert!(!text.contains("insufficient_user_authentication"), "{text}");
        let (_, tools) = world.send(Some(&robot), list()).await;
        assert!(!tools.contains("strong"), "{tools}");
    }

    #[tokio::test]
    async fn a_public_tool_is_called_without_anonymous_listing() {
        let world = guarded_with(false, |b| b.anonymous_listing(false));
        let (status, text) = world.send(None, call("open", &json!({}))).await;
        assert_eq!(status, 200, "{text}");
    }
}

#[test]
fn returns_only_a_principal_that_the_gate_wrote() {
    let principal = ZitadelFakeUser::new("u").principal();
    let mut parts = http::Request::new(()).into_parts().0;
    assert!(super::super::caller(&parts).is_none());
    parts.extensions.insert(principal);
    assert_eq!(
        super::super::caller(&parts)
            .map(|p| p.id.to_string())
            .as_deref(),
        Some("u")
    );
}

mod discovery_documents_and_hosts {
    use super::*;

    fn world() -> World {
        serve_listed(&json!({"scoped": ruled(&json!({"scopes": ["todos:do"]}))}))
    }

    async fn serves_its_metadata_with_the_scopes_of_the_rules(
        world: &World,
        kind: ZitadelMcpDocument,
        path: &str,
        says: &str,
    ) {
        let (status, _, text) = world.request("GET", path, None, &[], Vec::new()).await;
        assert_eq!(status, 200, "{path}: {text}");
        assert!(text.contains(says), "{path}: {text}");
        let mut document = kind;
        let request = http::Request::get(path).body(()).unwrap();
        assert_eq!(document.call(request).await.unwrap().status(), 200);
        let preflight = [
            ("origin", "https://any.test"),
            ("access-control-request-method", "GET"),
        ];
        let (status, head, _) = world
            .request("OPTIONS", path, None, &preflight, Vec::new())
            .await;
        assert_eq!(status, 204);
        assert_eq!(head["access-control-allow-origin"], "*");
        assert_eq!(head["access-control-allow-headers"], "*");
    }

    #[tokio::test]
    async fn the_resource_metadata() {
        let world = world();
        let path = "/.well-known/oauth-protected-resource/mcp";
        serves_its_metadata_with_the_scopes_of_the_rules(
            &world,
            world.endpoint.metadata(),
            path,
            "authorization_servers",
        )
        .await;
    }

    #[tokio::test]
    async fn the_server_metadata() {
        let world = world();
        let path = "/.well-known/oauth-authorization-server";
        serves_its_metadata_with_the_scopes_of_the_rules(
            &world,
            world.endpoint.server_metadata(),
            path,
            "token_endpoint",
        )
        .await;
    }

    #[tokio::test]
    async fn the_resource_metadata_names_the_scopes_of_the_rules() {
        let world = world();
        let path = "/.well-known/oauth-protected-resource/mcp";
        let (status, _, text) = world.request("GET", path, None, &[], Vec::new()).await;
        assert_eq!(status, 200, "{text}");
        let value: Value = serde_json::from_str(&text).unwrap();
        assert_eq!(value["resource"], API);
        assert_eq!(value["scopes_supported"], json!(["todos:do"]));
    }

    #[tokio::test]
    async fn refuses_another_host_and_finds_no_stream_for_a_get_without_a_token() {
        let world = world();
        let host = [("host", "evil.example.com")];
        let (status, _, _) = world
            .request("POST", "/mcp", None, &host, b"{}".to_vec())
            .await;
        assert_eq!(status, 421);
        let (status, _, text) = world.request("GET", "/mcp", None, &[], Vec::new()).await;
        assert_eq!(status, 405, "{text}");
    }

    /// The status of a `tools/list` sent to `host`, of a server at `resource` that takes `hosts`.
    async fn answers_host(resource: &str, hosts: &[&str], host: &str) -> u16 {
        let todos = Todos::with_tools(&json!({"open": ruled(&json!({"public": true}))}));
        let world = super::world(todos, false, |b| {
            b.resource_url(resource.parse().unwrap())
                .hosts(hosts.iter().copied())
        });
        let todos = world.todos.clone();
        let factory = move |_: &http::request::Parts| Ok(todos.hosted());
        let config = StreamableHttpServerConfig::default()
            .with_legacy_session_mode(false)
            .with_json_response(true)
            .with_allowed_hosts([host]);
        let service =
            world
                .endpoint
                .serve(factory, Arc::new(LocalSessionManager::default()), config);
        let world = World { service, ..world };
        let (status, _, _) = world
            .request("POST", "/mcp", None, &[("host", host)], list().into())
            .await;
        status
    }

    #[tokio::test]
    async fn serves_each_url_to_the_host_with_its_status() {
        for (resource, host, status) in [
            ("https://mcp.test/mcp", "mcp.test:443", 200),
            ("https://mcp.test/mcp", "MCP.test:443", 200),
            ("https://mcp.test:443/mcp", "mcp.test", 200),
            ("http://localhost:80/mcp", "localhost", 200),
            ("http://[::1]:80/mcp", "[::1]", 200),
            ("http://[::1]/mcp", "[::1]:80", 200),
            ("https://mcp.test/mcp", "mcp.test:80", 421),
            ("https://mcp.test/mcp", "mcp.test:8443", 421),
        ] {
            assert_eq!(
                answers_host(resource, &[], host).await,
                status,
                "{resource} {host}"
            );
        }
    }

    #[tokio::test]
    async fn takes_a_configured_host_with_the_default_port() {
        let status = answers_host(
            "https://mcp.test/mcp",
            &["Other.example:443"],
            "other.example",
        )
        .await;
        assert_eq!(status, 200);
    }
}

mod configuration {
    use super::*;

    fn refused(setup: impl FnOnce(ZitadelMcpEndpointBuilder) -> ZitadelMcpEndpointBuilder) {
        let (_, auth) = application(&ZitadelFixedClock::at(START));
        assert!(setup(builder(&auth)).build().is_err());
    }

    #[test]
    fn no_resource_address() {
        let (_, auth) = application(&ZitadelFixedClock::at(START));
        let built = ZitadelMcpEndpoint::builder(&auth).build();
        assert!(built.is_err());
    }

    #[test]
    fn refuses_to_start_with_a_wrong_field() {
        let address = "http://mcp.example.com/mcp".parse::<ZitadelResourceUrl>();
        assert!(address.is_err());
        refused(|b| b.metadata_url("https://other.example/x".parse().unwrap()));
        refused(|b| b.body_limit(1));
        refused(|b| b.callers([]));
    }
}

mod subscriptions_and_callers_without_a_token {
    use super::*;

    fn world() -> World {
        let rules = json!({
            "broken": ruled(&json!({"public": "yes"})),
            "admin": ruled(&json!({"roles": ["admin"]})),
        });
        let mut todos = Todos::with_tools(&rules);
        todos.rules = vec![
            ("todo://{id}".into(), ZitadelPolicy::new()),
            (
                "todo://archive".into(),
                ZitadelPolicy::new().roles(["admin"]),
            ),
        ];
        todos.resources.insert("todo://archive".into(), json!({}));
        super::world(todos, false, |b| b)
    }

    async fn listen(uris: &[String]) -> (u16, String) {
        let world = world();
        let ada = world.token("ada").await;
        let body = rpc(
            "subscriptions/listen",
            &json!({"notifications": {"resourceSubscriptions": uris}}),
        );
        world.send(Some(&ada), body).await
    }

    fn todos(count: usize) -> Vec<String> {
        (0..count).map(|i| format!("todo://{i}")).collect()
    }

    async fn asks_for_a_token(name: &str) {
        let (status, text) = world().send(None, call(name, &json!({}))).await;
        assert_eq!(status, 401, "{text}");
    }

    #[tokio::test]
    async fn applies_the_rule_of_each_resource_in_its_list() {
        let world = world();
        let ada = world.token("ada").await;
        for (uris, status) in [
            (json!(["todo://archive"]), 403),
            (json!(["nothing://x"]), 403),
            (json!([1]), 400),
        ] {
            let body = rpc(
                "subscriptions/listen",
                &json!({"notifications": {"resourceSubscriptions": uris}}),
            );
            let (got, text) = world.send(Some(&ada), body).await;
            assert_eq!(got, status, "{text}");
        }
    }

    #[tokio::test]
    async fn nineteen_resources_are_read() {
        let (status, text) = listen(&todos(19)).await;
        assert_ne!(status, 400, "{text}");
    }

    #[tokio::test]
    async fn twenty_resources_are_refused() {
        let (status, text) = listen(&todos(20)).await;
        assert_eq!(status, 400, "{text}");
    }

    #[tokio::test]
    async fn an_unknown_tool_asks_for_a_token() {
        asks_for_a_token("nope").await;
    }

    #[tokio::test]
    async fn a_broken_rule_asks_for_a_token() {
        asks_for_a_token("broken").await;
    }

    #[tokio::test]
    async fn a_protected_tool_asks_for_a_token() {
        asks_for_a_token("admin").await;
    }
}

#[cfg(feature = "reqwest")]
#[tokio::test]
async fn a_stateful_session_works_with_the_sdk_client() {
    use rmcp::ServiceExt as _;
    use rmcp::handler::server::router::tool::ToolRoute;
    use rmcp::transport::StreamableHttpClientTransport;
    use rmcp::transport::streamable_http_client::StreamableHttpClientTransportConfig;
    let rules = json!({"do": ruled(&json!({"scopes": ["todos:do"]}))});
    let todos = Todos::with_tools(&rules);
    let mut router = ToolRouter::<Todos>::new();
    if let Some(tool) = todos.tool("do") {
        router.add_route(ToolRoute::new_dyn(tool, |_| {
            Box::pin(async { Ok(CallToolResult::success(Vec::new()).into()) })
        }));
    }
    let (issuer, auth) = application(&ZitadelFixedClock::at(START));
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let address = format!("http://{}/mcp", listener.local_addr().unwrap());
    let factory = {
        let todos = todos.clone();
        move |_: &http::request::Parts| Ok(todos.hosted())
    };
    let endpoint = ZitadelMcpEndpoint::builder(&auth)
        .resource_url(address.parse().unwrap())
        .tools(router)
        .build()
        .unwrap();
    let service = endpoint.serve(
        factory,
        Arc::new(LocalSessionManager::default()),
        StreamableHttpServerConfig::default(),
    );
    let document = "/.well-known/oauth-protected-resource/mcp";
    let app = axum::Router::new()
        .route_service(document, endpoint.metadata())
        .route_service("/mcp", service);
    tokio::spawn(async move { axum::serve(listener, app).await });
    let user = ZitadelFakeUser::new("ada").scope("todos:do");
    let token = issuer.access_token(&user, &address, 600).await;
    let config = StreamableHttpClientTransportConfig::with_uri(address.as_str()).auth_header(token);
    let session = ().serve(StreamableHttpClientTransport::from_config(config)).await.unwrap();
    let result = session
        .call_tool(CallToolRequestParams::new("do"))
        .await
        .unwrap();
    let result = serde_json::to_string(&result).unwrap();
    assert!(result.contains("caller=ada"), "{result}");
    session.cancel().await.unwrap();
    let request = http::Request::get(document).body(()).unwrap();
    let response = endpoint.metadata().call(request).await.unwrap();
    let body = response.into_body().collect().await.unwrap().to_bytes();
    assert!(String::from_utf8_lossy(&body).contains("todos:do"));
}

mod mcp_vectors {
    use super::*;

    /// The server of the vector file, with a tool for each malformed rule.
    async fn fixture() -> (Value, World, BTreeMap<String, String>) {
        let vectors = json_mcp();
        let table = |key: &str| -> BTreeMap<String, Value> {
            let entries = vectors[key].as_object().unwrap();
            entries
                .iter()
                .map(|(name, rule)| (name.clone(), ruled(rule)))
                .collect()
        };
        let mut todos = Todos {
            prompts: table("prompts"),
            resources: table("resources"),
            templates: table("resourceTemplates"),
            arguments: vec!["team_id"],
            ..Todos::default()
        };
        for (name, meta) in table("rules") {
            todos.set_tool(&name, meta);
        }
        let malformed = vectors["malformedRules"].as_array().unwrap();
        for (i, rule) in malformed.iter().enumerate() {
            todos.set_tool(
                &format!("malformed{i}"),
                json!({ ZitadelPolicy::KEY: rule }),
            );
        }
        // `rmcp` has no list of templates for the endpoint, so both go into the one table.
        let resources: Vec<_> = todos
            .resources
            .iter()
            .chain(&todos.templates)
            .map(|(uri, meta)| {
                let access = ZitadelPolicy::of(object(meta).as_ref()).unwrap();
                (uri.clone(), access.unwrap())
            })
            .collect();
        todos.names = resources
            .iter()
            .map(|(u, _)| (u.clone(), "r".into()))
            .collect();
        todos.rules = resources;
        let world = world(todos, false, |b| b);
        let tokens = tokens(&world, &vectors).await;
        (vectors, world, tokens)
    }

    #[tokio::test]
    async fn the_shared_cases() {
        let (_, world, tokens) = fixture().await;
        for case in json_mcp()
            .pointer("/cases")
            .expect("a section")
            .as_array()
            .expect("a list")
            .clone()
        {
            let body = if let Some(text) = case["requestBase64"].as_str() {
                crate::jose::decode_standard(text).unwrap()
            } else if let Some(text) = case["request"].as_str() {
                text.as_bytes().to_vec()
            } else {
                case["body"].to_string().into_bytes()
            };
            let (status, text) = world.send(of(&tokens, &case["caller"]), body).await;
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
    }

    #[tokio::test]
    async fn answers_the_broken_rule_with_500() {
        let (_, world, tokens) = fixture().await;
        let malformed = json_mcp()
            .pointer("/malformedRules")
            .expect("a section")
            .as_array()
            .expect("a list")
            .clone();
        for (i, rule) in malformed.into_iter().enumerate() {
            let body = call(&format!("malformed{i}"), &json!({}));
            let (status, text) = world.send(Some(&tokens["boss"]), body).await;
            assert_eq!(status, 500, "{rule}: {text}");
        }
    }
}

mod the_rules_are_read_once_and_again_after_a_change {
    use super::*;

    /// The endpoint and `rmcp` share the server of a session.
    #[tokio::test]
    async fn the_server_is_built_once() {
        let clock = ZitadelFixedClock::at(START);
        let (issuer, auth) = application(&clock);
        let endpoint = builder(&auth).build().unwrap();
        let todos = Todos::with_tools(&json!({"plain": {}}));
        let built = Arc::new(AtomicUsize::new(0));
        let factory = {
            let (built, todos) = (Arc::clone(&built), todos.clone());
            move |_: &http::request::Parts| {
                built.fetch_add(1, Ordering::Relaxed);
                Ok(todos.hosted())
            }
        };
        let config = StreamableHttpServerConfig::default()
            .with_json_response(true)
            .with_allowed_hosts(["mcp.test"]);
        let service = endpoint.serve(factory, Arc::new(LocalSessionManager::default()), config);
        let world = World {
            issuer,
            clock,
            endpoint,
            service,
            todos,
        };
        let ada = world.token("ada").await;
        let id = world.open(Some(&ada)).await;
        for _ in 0..3 {
            let body = call("plain", &json!({}));
            assert_eq!(world.step(Some(&ada), "POST", &id, &body).await, 200);
        }
        assert_eq!(built.load(Ordering::Relaxed), 1);
    }

    #[tokio::test]
    async fn a_changed_rule_applies() {
        let world = serve(&json!({"plain": {}}));
        let ada = world.token("ada").await;
        for _ in 0..3 {
            let (status, text) = world.send(Some(&ada), call("plain", &json!({}))).await;
            assert_eq!(status, 200, "{text}");
        }
        world
            .todos
            .set_tool("plain", ruled(&json!({"roles": ["admin"]})));
        let (status, text) = world.send(Some(&ada), call("plain", &json!({}))).await;
        assert_eq!(status, 403, "{text}");
    }
}

mod the_lists_of_a_named_call_are_read_once {
    use super::*;

    fn reads(todos: &Todos) -> usize {
        todos.reads.load(Ordering::Relaxed)
    }

    fn long_list() -> Todos {
        let mut todos = Todos::with_tools(&json!({"plain": {}}));
        for i in 0..100 {
            todos.set_tool(&format!("e{i:03}"), json!({}));
        }
        todos.page = 1;
        todos
    }

    #[tokio::test]
    async fn anonymous_named_calls_share_one_read() {
        let world = serve(&json!({"plain": {}}));
        for _ in 0..5 {
            let (status, text) = world.send(None, call("plain", &json!({}))).await;
            assert_ne!(status, 503, "{text}");
        }
        assert_eq!(reads(&world.todos), 4);
    }

    #[tokio::test(flavor = "multi_thread")]
    async fn concurrent_named_calls_share_one_read() {
        let world = Arc::new(serve(&json!({"plain": {}})));
        let requests: Vec<_> = (0..16)
            .map(|_| {
                let world = Arc::clone(&world);
                tokio::spawn(async move { world.send(None, call("plain", &json!({}))).await })
            })
            .collect();
        for request in requests {
            let (status, text) = request.await.unwrap();
            assert_ne!(status, 503, "{text}");
        }
        assert_eq!(reads(&world.todos), 4);
    }

    #[tokio::test]
    async fn a_session_reads_its_lists_once() {
        let world = world(Todos::with_tools(&json!({"plain": {}})), true, |b| b);
        let ada = world.token("ada").await;
        let id = world.open(Some(&ada)).await;
        for _ in 0..3 {
            let body = call("plain", &json!({}));
            assert_eq!(world.step(Some(&ada), "POST", &id, &body).await, 200);
        }
        assert_eq!(reads(&world.todos), 4);
    }

    #[tokio::test]
    async fn a_list_too_long_is_refused_without_reading_it_again() {
        let world = world(long_list(), false, |b| b);
        let (status, text) = world.send(None, call("plain", &json!({}))).await;
        assert_eq!(status, 503, "{text}");
        let first = reads(&world.todos);
        for _ in 0..3 {
            let (status, text) = world.send(None, call("plain", &json!({}))).await;
            assert_eq!(status, 503, "{text}");
        }
        assert_eq!(reads(&world.todos), first);
    }

    #[tokio::test]
    async fn an_invalid_token_is_refused_before_the_lists_are_read() {
        let world = serve(&json!({"plain": {}}));
        let (status, text) = world
            .send(Some("not-a-token"), call("plain", &json!({})))
            .await;
        assert_eq!(status, 401, "{text}");
        assert_eq!(reads(&world.todos), 0);
    }

    #[tokio::test]
    async fn a_change_of_a_list_forgets_the_read() {
        let cache = ListCache::default();
        let first = cache.shared();
        first.get_or_init(|| async { Some(true) }).await;
        cache.clear();
        let second = cache.shared();
        assert!(!Arc::ptr_eq(&first, &second));
        assert!(second.get().is_none());
    }

    #[tokio::test]
    async fn a_read_that_could_not_be_made_is_made_again() {
        let cache = ListCache::default();
        let shared = cache.shared();
        shared.get_or_init(|| async { None }).await;
        cache.forget(&shared);
        assert!(!Arc::ptr_eq(&shared, &cache.shared()));
        let session = cache.session("s0");
        session.get_or_init(|| async { None }).await;
        cache.forget_session("s0", &session);
        assert!(!Arc::ptr_eq(&session, &cache.session("s0")));
    }

    #[test]
    fn a_session_keeps_its_read_for_at_most_100_sessions() {
        let cache = ListCache::default();
        let first = cache.session("s0");
        for i in 1..=MAX_SESSION_LISTS {
            cache.session(&format!("s{i}"));
        }
        assert!(!Arc::ptr_eq(&first, &cache.session("s0")));
    }
}

thread_local! {
    static CODES: RefCell<Vec<String>> = const { RefCell::new(Vec::new()) };
}

/// Keeps the error codes of the spans of MCP calls. There is one for all tests, because a
/// subscriber of one thread can miss a span that another thread met first.
#[derive(Default)]
pub(crate) struct Spans {
    calls: Mutex<HashSet<u64>>,
    next: AtomicU64,
}

impl Spans {
    pub(crate) fn install() {
        static ONCE: Once = Once::new();
        ONCE.call_once(|| tracing::subscriber::set_global_default(Self::default()).unwrap());
        CODES.with_borrow_mut(Vec::clear);
    }

    /// The latest code that a span got on this thread.
    pub(crate) fn last() -> Option<String> {
        CODES.with_borrow_mut(Vec::pop)
    }
}

struct Code;

impl Visit for Code {
    fn record_debug(&mut self, field: &Field, value: &dyn std::fmt::Debug) {
        if field.name() == telemetry::ATTRIBUTE_ERROR_CODE {
            let code = format!("{value:?}").trim_matches('"').to_owned();
            CODES.with_borrow_mut(|codes| codes.push(code));
        }
    }
}

impl Subscriber for Spans {
    fn enabled(&self, _: &Metadata<'_>) -> bool {
        true
    }
    fn new_span(&self, span: &Attributes<'_>) -> Id {
        let id = self.next.fetch_add(1, Ordering::Relaxed) + 1;
        if span.metadata().name() == telemetry::SPAN_MCP_CALL {
            self.calls.lock().unwrap().insert(id);
        }
        Id::from_u64(id)
    }
    fn record(&self, span: &Id, values: &Record<'_>) {
        if self.calls.lock().unwrap().contains(&span.into_u64()) {
            values.record(&mut Code);
        }
    }
    fn record_follows_from(&self, _: &Id, _: &Id) {}
    fn event(&self, _: &Event<'_>) {}
    fn enter(&self, _: &Id) {}
    fn exit(&self, _: &Id) {}
}

mod a_span_carries_the_reason_of_a_refusal {
    use super::*;

    async fn publishes_the_code_of_a_refused_call(
        token: impl FnOnce(String) -> Option<String>,
    ) -> Option<String> {
        let world = serve(&json!({"strong": ruled(&json!({"login": {"mfa": true}}))}));
        let ada = world.token("ada").await;
        Spans::install();
        let token = token(ada);
        world
            .send(token.as_deref(), call("strong", &json!({})))
            .await;
        Spans::last()
    }

    #[tokio::test]
    async fn a_weak_login() {
        assert_eq!(
            publishes_the_code_of_a_refused_call(Some).await.as_deref(),
            Some("assurance_required")
        );
    }

    #[tokio::test]
    async fn a_forged_token() {
        assert_eq!(
            publishes_the_code_of_a_refused_call(|ada| Some(format!("{ada}x")))
                .await
                .as_deref(),
            Some("token_invalid")
        );
    }

    #[tokio::test]
    async fn no_token() {
        assert_eq!(
            publishes_the_code_of_a_refused_call(|_| None)
                .await
                .as_deref(),
            Some("login_required")
        );
    }
}

#[tokio::test]
async fn an_entry_of_a_new_kind_is_found_after_the_first_read() {
    let world = serve(&json!({}));
    let ada = world.token("ada").await;
    let body = call("late", &json!({}));
    let (status, text) = world.send(Some(&ada), body.clone()).await;
    assert_eq!(status, 403, "{text}");
    world.todos.set_tool("late", json!({}));
    let (status, text) = world.send(Some(&ada), body).await;
    assert_eq!(status, 200, "{text}");
}

mod the_named_entry_is_the_one_that_is_checked {
    use super::*;

    /// The status of a call, with or without a token.
    async fn status(logged_in: bool, body: String) -> u16 {
        let world = guarded(false);
        let low = world.token("low").await;
        world.send(logged_in.then_some(low.as_str()), body).await.0
    }

    fn other(name: &str) -> String {
        rpc(
            "tools/call",
            &json!({"name": "secret", "ref": {"name": name}}),
        )
    }

    #[tokio::test]
    async fn a_ref_that_names_a_public_tool() {
        assert_eq!(status(false, other("open")).await, 401);
    }

    #[tokio::test]
    async fn a_ref_with_a_type() {
        let body = rpc(
            "tools/call",
            &json!({"name": "secret", "ref": {"type": "x", "name": "open"}}),
        );
        assert_eq!(status(true, body).await, 403);
    }

    #[tokio::test]
    async fn a_ref_that_names_a_free_tool() {
        assert_eq!(status(true, other("plain")).await, 403);
    }

    #[tokio::test]
    async fn does_not_let_params_ref_replace_the_named_entry() {
        let reference = json!({"type": "ref/prompt", "name": "ask"});
        let body = rpc("tools/call", &json!({"name": "secret", "ref": reference}));
        assert_eq!(status(true, body).await, 403);
        let body = rpc(
            "resources/read",
            &json!({"uri": "file:///docs/admin", "ref": reference}),
        );
        assert_eq!(status(true, body).await, 403);
    }

    #[tokio::test]
    async fn refuses_an_unknown_method_that_names_an_entry() {
        let world = serve(&json!({"plain": {}}));
        let ada = world.token("ada").await;
        for member in ["name", "uri", "ref"] {
            let body = rpc("things/do", &json!({ member: "plain" }));
            let (status, text) = world.send(Some(&ada), body).await;
            assert_eq!(status, 403, "{member}: {text}");
        }
    }
}

#[tokio::test]
async fn a_role_rule_needs_an_active_team() {
    let world = guarded(false);
    let user = ZitadelFakeUser::new("low")
        .role("admin", "acme")
        .claim("urn:zitadel:iam:user:resourceowner:id", Value::Null);
    let token = world.token_of(&user).await;
    let (status, text) = world.send(Some(&token), call("secret", &json!({}))).await;
    assert_eq!(status, 403, "{text}");
}

mod a_resource_address_must_be_in_normal_form {
    use super::*;

    async fn read_as_low(uri: &str) -> (u16, String) {
        let world = guarded(false);
        let low = world.token("low").await;
        world.send(Some(&low), read(uri)).await
    }

    #[tokio::test]
    async fn applies_every_rule_of_both_forms_of_a_uri() {
        let (status, text) = read_as_low("todo://arch\tive").await;
        assert_eq!(status, 403, "{text}");
    }

    #[test]
    fn normal_addresses() {
        for uri in [
            "file:///etc/x",
            "doc://a",
            "doc://a/b/",
            "doc://Team/x?q=..//%20",
            "urn:isbn:1",
            "https://a.test:8/x",
        ] {
            assert!(normal(uri), "{uri}");
        }
    }

    #[test]
    fn other_addresses_are_not_normal() {
        for uri in [
            "a/b",
            "doc://a//b",
            "doc://a/..",
            "urn:a/../b",
            "https://A.test/x",
            "doc://a/%41",
            "doc://a/%25",
            "doc://a/%00",
            "doc://a b",
            "doc://a/%4",
        ] {
            assert!(!normal(uri), "{uri}");
        }
    }

    #[test]
    fn a_simple_expression_takes_one_segment() {
        for uri in ["doc://secret?x", "doc://secret#x", "doc://a/b"] {
            assert!(!matches("doc://{name}", uri), "{uri}");
        }
    }

    #[test]
    fn templates_match_their_expansions() {
        for (template, uri, want) in [
            ("todo://{id}", "todo://1", true),
            ("todo://{id}", "todo://1/2", false),
            ("todo://{id}/x{?q}", "todo://1/x", true),
            ("todo://archive", "todo://archive", true),
            ("todo://archive", "todo://archive2", false),
            ("todo://{id}/x", "note://1/x", false),
            ("doc://{+path}", "doc://a/b?x#y", true),
            ("doc://a{?q}", "doc://a?q=1", true),
            ("doc://a{?q}", "doc://ab", false),
            ("doc://a{/b}{#c}", "doc://a/b#c", true),
        ] {
            assert_eq!(matches(template, uri), want, "{template} {uri}");
        }
    }

    #[tokio::test]
    async fn a_normal_address_is_read() {
        let world = guarded(false);
        let low = world.token("low").await;
        for uri in [
            "file:///docs/a/b",
            "file:///docs/my%20file",
            "note://AbC123",
            "file:///items/a",
        ] {
            let (status, text) = world.send(Some(&low), read(uri)).await;
            assert!(text.contains("content"), "{uri}: {status} {text}");
        }
    }

    #[tokio::test]
    async fn a_query_fragment_or_segment_is_refused() {
        for uri in [
            "file:///items/a?x",
            "file:///items/a#x",
            "file:///items/a/b",
        ] {
            let (status, text) = read_as_low(uri).await;
            assert_eq!(status, 403, "{uri}: {text}");
        }
    }

    #[tokio::test]
    async fn refuses_a_uri_that_is_not_written_as_it_is_served() {
        let world = guarded(false);
        let low = world.token("low").await;
        for uri in [
            "file:///docs/a/../secret",
            "file:///docs/%2e%2e/secret",
            "file:///docs/a%2Fb",
            "file:///docs/%61",
            "file:///docs//a",
            "file:///docs/a#x",
            "FILE:///docs/a",
            "file:///docs/a\\b",
        ] {
            let (status, text) = world.send(Some(&low), read(uri)).await;
            assert_eq!(status, 403, "{uri}: {text}");
            let subscribe = rpc("resources/subscribe", &json!({ "uri": uri }));
            let (status, text) = world.send(Some(&low), subscribe).await;
            assert_eq!(status, 403, "{uri}: {text}");
        }
    }
}

// A broader template must not serve what a rule of a single resource protects.
mod a_template_does_not_bypass_the_rule_of_a_resource {
    use super::*;

    fn world_of_rules<const N: usize>(rules: [(&str, ZitadelPolicy); N]) -> World {
        let todos = Todos {
            rules: rules.into_iter().map(|(t, r)| (t.to_owned(), r)).collect(),
            ..Todos::default()
        };
        world(todos, false, |b| b)
    }

    async fn ruled_resources() -> (World, String) {
        let admin = || ZitadelPolicy::new().roles(["admin"]);
        let rules = [
            ("https://api.test/secret", admin()),
            ("http://api.test/secret", admin()),
            ("https://[::1]/secret", admin()),
            ("https://{+rest}", ZitadelPolicy::new()),
            ("http://{+rest}", ZitadelPolicy::new()),
            ("doc://files/{+path}", ZitadelPolicy::new()),
            ("doc://files/secret", admin()),
            ("doc://files/secret/{+rest}", admin()),
            ("doc://files/closed/", admin()),
            ("doc://list", ZitadelPolicy::new()),
            ("doc://key", ZitadelPolicy::new().scopes(["admin"])),
            ("doc://{+path}", ZitadelPolicy::new()),
            ("todo:///{id}", ZitadelPolicy::new()),
        ];
        let world = world_of_rules(rules);
        let token = world.token("ada").await;
        (world, token)
    }

    #[tokio::test]
    async fn the_protected_resource_is_read_by_its_role() {
        let world = guarded(false);
        let boss = boss(&world).await;
        let (status, text) = world.send(Some(&boss), read("file:///docs/admin")).await;
        assert_eq!(status, 200, "{text}");
    }

    #[tokio::test]
    async fn does_not_let_each_spelling_step_around_the_rule_of_one_resource() {
        let world = guarded(false);
        let low = world.token("low").await;
        for uri in [
            "file:///docs/admin",
            "file:///docs/admin?x=1",
            "file:///docs/admin?",
            "file:///docs/admin/",
            "file:///docs/admin/?x",
            "file:///docs//admin",
            "file:///docs/admin//",
            "file:///docs/top%20secret",
            "file:///docs/top secret",
            "file:///docs/caf%C3%A9",
            "file:///docs/caf%c3%a9",
            "file:///docs/caf\u{e9}",
            "file:///docs/a b",
            "doc://secret/",
            "doc://./secret",
            "doc://../secret",
            "doc:///secret",
            "doc:///secret/",
            "doc:/secret",
            "doc:secret",
            "doc://%2E/secret",
            "doc://%2e%2e/secret",
            "file:/docs/admin",
            "file://docs/admin",
        ] {
            for body in [
                read(uri),
                rpc("resources/subscribe", &json!({ "uri": uri })),
                rpc(
                    "subscriptions/listen",
                    &json!({"notifications": {"resourceSubscriptions": [uri]}}),
                ),
                rpc(
                    "completion/complete",
                    &json!({"ref": {"type": "ref/resource", "uri": uri},
                    "argument": {"name": "a", "value": ""}}),
                ),
            ] {
                let (status, text) = world.send(Some(&low), body.clone()).await;
                assert_eq!(status, 403, "{body}: {text}");
            }
        }
    }

    #[tokio::test]
    async fn does_not_let_each_host_spelling_step_around_the_rule_of_one_resource() {
        let (world, token) = ruled_resources().await;
        for uri in [
            "https://api.test./secret",
            "https://user@api.test/secret",
            "https://user:pw@api.test/secret",
            "https://api.test:443/secret",
            "https://api.test:0443/secret",
            "https://api.test:/secret",
            "https://user@api.test.:443/secret/",
            "http://api.test:80/secret",
            "https://[::1]:443/secret",
        ] {
            let (status, text) = world.send(Some(&token), read(uri)).await;
            assert_eq!(status, 403, "{uri:?}: {text}");
        }
    }

    #[tokio::test]
    async fn does_not_let_each_path_spelling_step_around_the_rule_of_one_resource() {
        let (world, token) = ruled_resources().await;
        for uri in [
            "doc://files/secret/",
            "doc://files/secret/?x=1",
            "doc://files/%73ecret/",
            "doc://files/closed",
            "doc://files//secret",
            "doc://files/secret//x",
            "doc://files/a/../secret/x",
            "doc://files/a/%2e%2e/secret/x",
            "doc://files/a/%2E./secret",
            "doc://files/./secret/x",
            "doc://files/a%2f..%2fsecret",
            "doc://files/a\\..\\secret",
            "doc://files/a/.\t./secret",
            "doc://files/secret#x",
            "doc://files/%zz",
            "DOC://files/open",
            "doc://list?page=2",
            "doc://key?x",
            "doc://key#x",
            "doc://k%65y",
            "doc://files/s%65cret",
        ] {
            let (status, text) = world.send(Some(&token), read(uri)).await;
            assert_eq!(status, 403, "{uri:?}: {text}");
        }
    }

    #[tokio::test]
    async fn applies_the_rule_of_the_template_that_the_sdk_matches_to_each_uri() {
        let world = guarded(false);
        let low = world.token("low").await;
        for uri in ["note://payroll?x", "note://payroll#x"] {
            let (status, text) = world.send(None, read(uri)).await;
            assert_eq!(status, 401, "{uri}: {text}");
            let (status, text) = world.send(Some(&low), read(uri)).await;
            assert_eq!(status, 403, "{uri}: {text}");
        }
    }

    #[tokio::test]
    async fn does_not_read_the_admin_resource_as_each_uri() {
        let world = world_of_rules([
            ("note://vault", ZitadelPolicy::new().roles(["admin"])),
            ("note://{+path}", ZitadelPolicy::new()),
        ]);
        let token = world.token("ada").await;
        for uri in [
            "note://vault",
            "NOTE://vault",
            "note://vault?x",
            "note://vault/",
            "note://vault//",
            "note://vault#x",
            "note://vault/.",
            "note:////vault",
            "note://a//b",
            "note://x/../vault",
            "note://%76ault",
            "note://./vault",
            "note://../vault",
            "note://%2E/vault",
            "note://va\nult",
        ] {
            let (status, text) = world.send(Some(&token), read(uri)).await;
            assert_eq!(status, 403, "{uri:?}: {text}");
        }
    }

    #[tokio::test]
    async fn reads_another_resource_of_the_template() {
        let world = world_of_rules([
            ("note://vault", ZitadelPolicy::new().roles(["admin"])),
            ("note://{+path}", ZitadelPolicy::new()),
        ]);
        let token = world.token("ada").await;
        let (status, text) = world
            .send(Some(&token), read("note://shelf/1?page=2"))
            .await;
        assert_eq!(status, 200, "{text}");
    }

    #[tokio::test]
    async fn does_not_read_an_admin_resource_by_the_encoded_address_each_uri() {
        let world = world_of_rules([
            ("note://x/a b", ZitadelPolicy::new().roles(["admin"])),
            ("note://x/\u{e9}", ZitadelPolicy::new().roles(["admin"])),
            ("note://{+path}", ZitadelPolicy::new()),
        ]);
        let token = world.token("ada").await;
        for uri in ["note://x/a%20b", "note://x/%C3%A9", "note://x/%c3%a9"] {
            let (status, text) = world.send(Some(&token), read(uri)).await;
            assert_eq!(status, 403, "{uri}: {text}");
        }
    }

    #[tokio::test]
    async fn still_serves_each_uri_by_the_template() {
        let (world, token) = ruled_resources().await;
        for uri in [
            "https://api.test:8443/secret",
            "https://api.test.example/secret",
            "https://other.example./admin",
            "https://user@files.example/open",
            "doc://files/open",
            "doc://files/open/",
            "doc://files/a%20b",
            "todo:///1",
        ] {
            let (status, text) = world.send(Some(&token), read(uri)).await;
            assert_eq!(status, 200, "{uri}: {text}");
        }
    }
}

mod another_site_is_refused {
    use super::*;

    fn world() -> World {
        let app: Url = "https://app.example.com".parse().unwrap();
        guarded_with(false, |b| b.allowed_origins([app]))
    }

    fn preflight(origin: &'static str, asked: &'static str) -> [(&'static str, &'static str); 3] {
        [
            ("origin", origin),
            ("access-control-request-method", "POST"),
            ("access-control-request-headers", asked),
        ]
    }

    #[tokio::test]
    async fn takes_with_origins_each_the_origin_each() {
        for (address, allowed, origins) in [
            (
                "https://mcp.test:443/mcp",
                "https://app.test:443",
                ["https://mcp.test", "https://app.test"],
            ),
            (
                "https://mcp.test/mcp",
                "https://app.test",
                ["https://mcp.test:443", "https://app.test:443"],
            ),
            (
                "http://localhost:80/mcp",
                "http://app.test:80",
                ["http://localhost", "http://app.test"],
            ),
        ] {
            let web: Url = allowed.parse().unwrap();
            let world = super::world(Todos::default(), false, |b| {
                b.resource_url(address.parse().unwrap())
                    .hosts(["mcp.test"])
                    .allowed_origins([web])
            });
            for origin in origins {
                let headers = [
                    ("origin", origin),
                    ("access-control-request-method", "POST"),
                ];
                let (status, _, _) = world
                    .request("OPTIONS", "/mcp", None, &headers, Vec::new())
                    .await;
                assert_eq!(status, 204, "{address} {origin}");
            }
        }
    }

    #[tokio::test]
    async fn refuses_the_origin_each_site() {
        let world = world();
        for origin in ["https://evil.example", "null", "http://mcp.test"] {
            let (status, _, text) = world
                .request("POST", "/mcp", None, &[("origin", origin)], list().into())
                .await;
            assert_eq!(status, 403, "{origin}: {text}");
        }
    }

    #[tokio::test]
    async fn refuses_the_other_spelling_each_of_its_origin() {
        let world = world();
        for origin in [
            "https://mcp.test:8443",
            "https://user@mcp.test",
            "https://mcp.test/path",
            "https://mcp.test/",
        ] {
            let (status, _, text) = world
                .request("POST", "/mcp", None, &[("origin", origin)], list().into())
                .await;
            assert_eq!(status, 403, "{origin}: {text}");
        }
    }

    #[tokio::test]
    async fn takes_its_own_origin_and_the_configured_ones() {
        let world = world();
        let low = world.token("low").await;
        for (origin, want) in [("https://app.example.com", 200), ("https://mcp.test", 200)] {
            let (status, head, text) = world
                .request(
                    "POST",
                    "/mcp",
                    Some(&low),
                    &[("origin", origin)],
                    list().into(),
                )
                .await;
            assert_eq!(status, want, "{origin}: {text}");
            if want == 200 {
                assert_eq!(head["access-control-allow-origin"], origin);
            }
        }
    }

    #[tokio::test]
    async fn answers_the_preflight_of_an_allowed_origin_itself_without_a_token() {
        let world = world();
        for origin in ["https://app.example.com", "https://mcp.test"] {
            let (status, head, _) = world
                .request("OPTIONS", "/mcp", None, &preflight(origin, ""), Vec::new())
                .await;
            assert_eq!(status, 204);
            for (name, value) in [
                ("access-control-allow-origin", origin),
                ("vary", "Origin"),
                ("access-control-allow-methods", "GET, POST, DELETE"),
                (
                    "access-control-allow-headers",
                    "Authorization, Content-Type, Accept, DPoP, Last-Event-ID, Mcp-Session-Id, \
                 Mcp-Protocol-Version, Mcp-Method, Mcp-Name",
                ),
                (
                    "access-control-expose-headers",
                    "Mcp-Session-Id, WWW-Authenticate, DPoP-Nonce",
                ),
                ("access-control-max-age", "600"),
            ] {
                assert_eq!(head[name], value, "{name}");
            }
        }
    }

    #[tokio::test]
    async fn allows_the_parameter_headers_that_the_browser_asks_for_and_no_others() {
        let world = world();
        let asked = "authorization, mcp-param-region, Mcp-Param-Id, x-other";
        let headers = preflight("https://app.example.com", asked);
        let (_, head, _) = world
            .request("OPTIONS", "/mcp", None, &headers, Vec::new())
            .await;
        let allowed = head["access-control-allow-headers"].to_str().unwrap();
        assert!(
            allowed.ends_with(", Mcp-Name, mcp-param-region, Mcp-Param-Id"),
            "{allowed}"
        );
        assert!(!allowed.contains("x-other"), "{allowed}");
    }

    #[tokio::test]
    async fn a_preflight_of_another_origin() {
        let world = world();
        let headers = preflight("https://evil.example", "");
        let (status, head, _) = world
            .request("OPTIONS", "/mcp", None, &headers, Vec::new())
            .await;
        assert_eq!(status, 403);
        assert!(!head.contains_key("access-control-allow-origin"));
    }

    #[tokio::test]
    async fn lets_a_browser_of_an_allowed_origin_read_the_answer_of_each_method() {
        let world = world();
        for (body, status) in [(list(), 200), (rpc("logging/setLevel", &json!({})), 401)] {
            let (got, head, text) = world
                .request(
                    "POST",
                    "/mcp",
                    None,
                    &[("origin", "https://app.example.com")],
                    body.into(),
                )
                .await;
            assert_eq!(got, status, "{text}");
            assert_eq!(
                head["access-control-allow-origin"],
                "https://app.example.com"
            );
            assert_eq!(
                head["access-control-expose-headers"],
                "Mcp-Session-Id, WWW-Authenticate, DPoP-Nonce"
            );
            assert!(head["vary"].to_str().unwrap().contains("Origin"));
        }
    }

    #[tokio::test]
    async fn a_page_can_read_a_refusal() {
        let world = world();
        // A page can read a refusal of the endpoint.
        let headers = [("origin", "https://mcp.test")];
        let (status, head, _) = world
            .request("POST", "/mcp", None, &headers, Vec::new())
            .await;
        assert_eq!(status, 400);
        assert_eq!(head["access-control-allow-origin"], "https://mcp.test");
        assert_eq!(
            head["access-control-expose-headers"],
            "Mcp-Session-Id, WWW-Authenticate, DPoP-Nonce"
        );
    }
}

mod the_nonce_of_a_delete_is_readable {
    use super::*;

    #[tokio::test]
    async fn lets_a_browser_read_the_nonce() {
        let world = serve(&json!({}));
        let headers = [("origin", "https://mcp.test")];
        let (_, head, _) = world
            .request("DELETE", "/mcp", None, &headers, Vec::new())
            .await;
        assert_eq!(
            head["access-control-expose-headers"],
            "Mcp-Session-Id, WWW-Authenticate, DPoP-Nonce"
        );
    }
}

mod the_challenge_names_the_scopes {
    use super::*;

    #[tokio::test]
    async fn names_the_scopes_in_the_401_of_each_call() {
        let world = guarded_with(false, |b| b.scopes(["todos:read".parse().unwrap()]));
        for body in [
            call("plain", &json!({})),
            rpc("logging/setLevel", &json!({})),
        ] {
            for token in [None, Some("x.y.z"), Some("bad")] {
                let (status, text) = world.send(token, body.clone()).await;
                assert_eq!(status, 401, "{text}");
                assert!(text.contains("scope=\"todos:read\""), "{token:?}: {text}");
            }
        }
    }

    #[tokio::test]
    async fn names_the_scopes_of_the_rules_in_the_401_of_each_call() {
        let world = serve_listed(&json!({"scoped": ruled(&json!({"scopes": ["todos:delete"]}))}));
        for body in [
            rpc("logging/setLevel", &json!({})),
            call("scoped", &json!({})),
        ] {
            let (status, text) = world.send(None, body).await;
            assert_eq!(status, 401, "{text}");
            assert!(text.contains(r#"scope="todos:delete""#), "{text}");
        }
    }

    #[tokio::test]
    async fn a_scope_is_named_once() {
        // A scope of the endpoint and of the rule is named once.
        let rules = json!({"plain": ruled(&json!({"scopes": ["b", "a"]}))});
        let world = world(Todos::with_tools(&rules), false, |b| {
            b.scopes(["a".parse().unwrap()])
        });
        let (_, text) = world.send(None, call("plain", &json!({}))).await;
        assert!(text.contains("scope=\"a b\""), "{text}");
    }

    #[tokio::test]
    async fn a_missing_scope_names_the_scopes_of_the_endpoint() {
        let todos = Todos::with_tools(&json!({"pay": ruled(&json!({"scopes": ["pay"]}))}));
        let world = world(todos, false, |b| b.scopes([ZitadelScope::new("base")]));
        let ada = ZitadelFakeUser::new("ada").scope("base");
        let token = world.token_of(&ada).await;
        let (status, text) = world.send(Some(&token), call("pay", &json!({}))).await;
        assert_eq!(status, 403, "{text}");
        assert!(text.contains(r#"scope="base pay""#), "{text}");
    }
}

mod a_session_belongs_to_one_caller {
    use super::*;

    /// Alice and Bob use a session that was opened with or without a token.
    async fn shared_by(opened_with_a_token: bool) {
        let world = guarded(true);
        let alice = world.token("alice").await;
        let bob = world.token("bob").await;
        let alice = Some(alice.as_str());
        let bob = Some(bob.as_str());
        let plain = call("plain", &json!({}));
        let cancel = json!({"jsonrpc": "2.0", "method": "notifications/cancelled",
        "params": {"requestId": 1}})
        .to_string();
        let opener = alice.filter(|_| opened_with_a_token);
        let id = world.open(opener).await;
        let mut steps = Vec::new();
        if opener.is_none() {
            steps.push(("POST", None, list(), 200));
        }
        steps.extend([
            ("POST", alice, plain.clone(), 200),
            ("POST", bob, plain.clone(), 404),
            ("GET", bob, String::new(), 404),
            ("DELETE", bob, String::new(), 404),
            ("POST", None, list(), 404),
            ("POST", None, cancel.clone(), 404),
            ("POST", None, plain.clone(), 401),
            ("POST", alice, plain.clone(), 200),
        ]);
        for (i, (method, token, body, want)) in steps.into_iter().enumerate() {
            let status = world.step(token, method, &id, &body).await;
            assert_eq!(status, want, "{opener:?} {i}");
        }
    }

    #[tokio::test]
    async fn opened_without_a_token() {
        shared_by(false).await;
    }

    #[tokio::test]
    async fn opened_with_a_token() {
        shared_by(true).await;
    }

    #[tokio::test]
    async fn an_owner_drops_only_its_own_oldest_session() {
        let world = serve(&json!({}));
        let principal = |name: &str| {
            let claims = serde_json::from_value(json!({"sub": name})).unwrap();
            crate::dialect::ZitadelV4Dialect.principal(&claims).unwrap()
        };
        let (ada, bob) = (principal("ada"), principal("bob"));
        let server: Backend = Arc::new(world.todos.hosted());
        world.endpoint.remember("bobs", Some(&bob), server.clone());
        for i in 0..MAX_SESSIONS_PER_OWNER {
            world
                .endpoint
                .remember(&format!("ada{i}"), Some(&ada), server.clone());
        }
        let dropped = world.endpoint.remember("ada-new", Some(&ada), server);
        assert_eq!(dropped, ["ada0"]);
        assert!(world.endpoint.server_of("bobs").is_some());
        assert!(world.endpoint.server_of("ada1").is_some());
    }

    #[tokio::test]
    async fn a_claim_stays_within_the_limit() {
        let world = serve(&json!({}));
        let principal = |name: &str| {
            let claims = serde_json::from_value(json!({"sub": name})).unwrap();
            crate::dialect::ZitadelV4Dialect.principal(&claims).unwrap()
        };
        let server: Backend = Arc::new(world.todos.hosted());
        for i in 0..MAX_SESSIONS {
            let owner = principal(&format!("owner{}", i / MAX_SESSIONS_PER_OWNER));
            world
                .endpoint
                .remember(&format!("owned{i}"), Some(&owner), server.clone());
        }
        let ada = principal("ada");
        world.endpoint.remember("claimed", None, server);
        assert!(world.endpoint.session_allowed("claimed", Some(&ada)));
        assert_eq!(world.endpoint.sessions().open.len(), MAX_SESSIONS);
        assert!(world.endpoint.server_of("claimed").is_some());
    }

    #[tokio::test]
    async fn answers_404_for_a_session_that_a_stateful_transport_does_not_know() {
        let world = guarded(true);
        let alice = world.token("alice").await;
        let plain = call("plain", &json!({}));
        let status = world.step(Some(&alice), "POST", "unknown", &plain).await;
        assert_eq!(status, 404);
    }

    #[tokio::test]
    async fn gives_a_session_to_its_user_only_for_each_method() {
        for (method, answered) in [("GET", 200), ("DELETE", 204)] {
            let world = guarded(true);
            let alice = world.token("alice").await;
            let bob = world.token("bob").await;
            let id = world.open(Some(&alice)).await;
            assert_eq!(
                world.step(Some(&alice), method, &id, "").await,
                answered,
                "{method}"
            );
            assert_eq!(
                world.step(Some(&bob), method, &id, "").await,
                404,
                "{method}"
            );
            assert_eq!(
                world.step(Some(&alice), method, "other", "").await,
                404,
                "{method}"
            );
            assert_eq!(world.step(None, method, &id, "").await, 404, "{method}");
        }
    }

    #[tokio::test]
    async fn hides_the_session_of_a_user_from_a_caller_without_a_token() {
        let world = guarded(true);
        let alice = world.token("alice").await;
        let id = world.open(Some(&alice)).await;
        let ping = rpc("ping", &json!({}));
        assert_eq!(world.step(None, "POST", &id, &ping).await, 404);
    }

    #[tokio::test]
    async fn keeps_a_session_without_a_token_for_callers_without_one() {
        let world = guarded(true);
        let id = world.open(None).await;
        let ping = rpc("ping", &json!({}));
        assert_eq!(world.step(None, "POST", &id, &ping).await, 200);
    }

    #[tokio::test]
    async fn gives_a_session_without_a_token_to_the_first_caller_with_one() {
        let world = guarded(true);
        let alice = world.token("alice").await;
        let bob = world.token("bob").await;
        let id = world.open(None).await;
        let ping = rpc("ping", &json!({}));
        assert_eq!(world.step(Some(&alice), "POST", &id, &ping).await, 200);
        assert_eq!(world.step(Some(&bob), "POST", &id, &ping).await, 404);
        assert_eq!(world.step(None, "POST", &id, &ping).await, 404);
        assert_eq!(world.step(Some(&alice), "POST", &id, &ping).await, 200);
    }

    async fn token_of_client(world: &World, client: &str) -> String {
        use crate::port::ZitadelClock as _;
        let now = crate::port::unix_seconds(world.clock.now());
        let claims = json!({"iss": ZitadelFakeIssuer::ISSUER, "aud": API, "sub": "alice",
            "client_id": client, "jti": format!("{client}-{now}"), "auth_time": now,
            "iat": now, "exp": now + 600, "acr": "pwd", "amr": ["pwd"]});
        world.issuer.sign("at+jwt", &claims).await
    }

    #[tokio::test]
    async fn gives_a_session_opened_by_each_opener_to_one_client_of_the_user_only() {
        for opened_with_a_token in [true, false] {
            let world = guarded(true);
            let first = token_of_client(&world, "first").await;
            let second = token_of_client(&world, "second").await;
            let opener = opened_with_a_token.then_some(first.as_str());
            let id = world.open(opener).await;
            let ping = rpc("ping", &json!({}));
            assert_eq!(world.step(Some(&first), "POST", &id, &ping).await, 200);
            assert_eq!(world.step(Some(&second), "POST", &id, &ping).await, 404);
            assert_eq!(world.step(Some(&first), "POST", &id, &ping).await, 200);
        }
    }

    #[tokio::test]
    async fn gives_it_to_only_one_of_two_callers_at_the_same_time() {
        let world = guarded(true);
        let alice = world.token("alice").await;
        let bob = world.token("bob").await;
        let id = world.open(None).await;
        let ping = rpc("ping", &json!({}));
        let (a, b) = tokio::join!(
            world.step(Some(&alice), "POST", &id, &ping),
            world.step(Some(&bob), "POST", &id, &ping),
        );
        let mut got = [a, b];
        got.sort_unstable();
        assert_eq!(got, [200, 404]);
    }

    #[tokio::test]
    async fn keeps_the_claim_against_a_caller_without_a_token_at_the_same_time() {
        let world = guarded(true);
        let alice = world.token("alice").await;
        let id = world.open(None).await;
        let ping = rpc("ping", &json!({}));
        let _ = tokio::join!(
            world.step(Some(&alice), "POST", &id, &ping),
            world.step(None, "POST", &id, &ping),
        );
        assert_eq!(world.step(None, "POST", &id, &ping).await, 404);
        assert_eq!(world.step(Some(&alice), "POST", &id, &ping).await, 200);
    }

    #[tokio::test]
    async fn does_not_give_it_to_a_caller_that_the_gate_refuses() {
        let world = guarded(true);
        let machine = world.issuer.service_token("s", API).await;
        let id = world.open(None).await;
        let ping = rpc("ping", &json!({}));
        assert_eq!(world.step(Some(&machine), "POST", &id, &ping).await, 403);
        assert_eq!(world.step(None, "POST", &id, &ping).await, 200);
    }

    #[tokio::test]
    async fn answers_a_call_through_a_stateful_transport() {
        let world = guarded(true);
        let alice = world.token("alice").await;
        let id = world.open(Some(&alice)).await;
        let plain = call("plain", &json!({}));
        assert_eq!(world.step(Some(&alice), "POST", &id, &plain).await, 200);
    }

    #[tokio::test]
    async fn lets_a_client_log_in_without_a_new_session_of_the_sdk_transport() {
        let world = guarded(true);
        let alice = world.token("alice").await;
        let bob = world.token("bob").await;
        let id = world.open(None).await;
        let plain = call("plain", &json!({}));
        assert_eq!(world.step(None, "POST", &id, &plain).await, 401);
        assert_eq!(world.step(Some(&alice), "POST", &id, &plain).await, 200);
        assert_eq!(world.step(Some(&bob), "POST", &id, &plain).await, 404);
    }

    #[tokio::test]
    async fn answers_each_method_of_each_caller_on_a_session_of_each_opener_with_its_status() {
        let rows = [
            (None, None, "GET", 200),
            (None, None, "DELETE", 204),
            (Some("ada"), None, "GET", 404),
            (Some("ada"), None, "DELETE", 404),
            (Some("ada"), Some("boss"), "DELETE", 404),
        ];
        for (opener, caller, method, want) in rows {
            let world = guarded(true);
            let opener = match opener {
                Some(name) => Some(world.token(name).await),
                None => None,
            };
            let caller = match caller {
                Some(name) => Some(world.token(name).await),
                None => None,
            };
            let id = world.open(opener.as_deref()).await;
            let status = world.step(caller.as_deref(), method, &id, "").await;
            let want = if want == 204 { 200 } else { want };
            let status = if status == 204 { 200 } else { status };
            assert_eq!(status, want, "{opener:?} {caller:?} {method}");
        }
    }
}

/// Opens a session for every request, as the server does for `initialize`.
#[derive(Clone, Default)]
struct Opens(Arc<AtomicUsize>);

impl tower_service::Service<http::Request<ZitadelBody>> for Opens {
    type Response = Response;
    type Error = Infallible;
    type Future = std::future::Ready<std::result::Result<Response, Infallible>>;

    fn poll_ready(&mut self, _: &mut Context<'_>) -> Poll<std::result::Result<(), Infallible>> {
        Poll::Ready(Ok(()))
    }

    fn call(&mut self, request: http::Request<ZitadelBody>) -> Self::Future {
        let mut response = status(StatusCode::OK);
        if !request.headers().contains_key(SESSION) {
            let next = self.0.fetch_add(1, Ordering::Relaxed);
            response
                .headers_mut()
                .insert(SESSION, HeaderValue::from(next));
        }
        std::future::ready(Ok(response))
    }
}

#[tokio::test]
async fn sessions_without_a_token_are_bounded() {
    let world = serve(&json!({}));
    let service = world.endpoint.over(world.todos.clone(), Opens::default());
    let send = async |session: Option<&str>, token: Option<&str>| {
        let body = r#"{"jsonrpc":"2.0","id":1,"method":"ping"}"#;
        let mut request = http::Request::post(API).header(header::HOST, "mcp.test");
        if let Some(session) = session {
            request = request.header(SESSION, session);
        }
        if let Some(token) = token {
            request = request.header(header::AUTHORIZATION, format!("Bearer {token}"));
        }
        let request = request.body(Full::new(Bytes::from(body))).unwrap();
        service.clone().call(request).await.unwrap().status()
    };
    let ada = world.token("ada").await;
    // A session of a caller does not count, and is not pushed out.
    assert_eq!(send(None, Some(&ada)).await, 200);
    for _ in 0..1000 {
        assert_eq!(send(None, None).await, 200);
    }
    // The second one is now the one that was used longest ago, and goes for a new one.
    assert_eq!(send(Some("1"), None).await, 200);
    assert_eq!(send(None, None).await, 200);
    assert_eq!(send(Some("2"), None).await, 404);
    assert_eq!(send(Some("0"), Some(&ada)).await, 200);
    assert_eq!(send(Some("1"), None).await, 200);
    assert_eq!(send(None, Some(&ada)).await, 200);
    world.clock.advance(std::time::Duration::from_mins(25));
    assert_eq!(send(Some("1"), None).await, 200);
    world.clock.advance(std::time::Duration::from_secs(400));
    let ada = world.token("ada").await;
    assert_eq!(send(None, None).await, 200);
    assert_eq!(send(Some("1"), None).await, 200);
    assert_eq!(send(Some("2"), None).await, 404);
    assert_eq!(send(Some("0"), Some(&ada)).await, 200);
}

#[tokio::test]
async fn keeps_each_shared_session_by_its_name() {
    let vectors = shared();
    for case in json_mcp_gate()
        .pointer("/sessions")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let world = guarded(true);
        let tokens = tokens(&world, &vectors).await;
        let id = world.open(of(&tokens, &case["opener"])).await;
        for (i, step) in case["requests"].as_array().unwrap().iter().enumerate() {
            let body = if step["method"] == "tools/call" {
                call("plain", &json!({}))
            } else {
                list()
            };
            let token = of(&tokens, &step["caller"]);
            let status = world.step(token, "POST", &id, &body).await;
            assert_eq!(u64::from(status), step["status"], "{} {i}", case["name"]);
        }
    }
}

#[tokio::test]
async fn answers_each_caller_that_reads_each_uri_with_its_status() {
    let vectors = shared();
    let uris = &vectors["uris"];
    let mut todos = Todos::default();
    let mut rules = Vec::new();
    for (uri, rule) in uris["resources"].as_object().unwrap() {
        let access = if rule.is_null() {
            ZitadelPolicy::new()
        } else {
            ZitadelPolicy::read(rule).unwrap()
        };
        rules.push((uri.clone(), access));
        todos.resources.insert(uri.clone(), json!({}));
    }
    let templates = json_mcp_gate()
        .pointer("/uris/templates")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone();
    for template in &templates {
        let template = template.as_str().unwrap().to_owned();
        rules.push((template.clone(), ZitadelPolicy::new()));
        todos.templates.insert(template, json!({}));
    }
    todos.rules = rules;
    let world = world(todos, false, |b| b);
    let tokens = tokens(&world, &vectors).await;
    for case in json_mcp_gate()
        .pointer("/uris/cases")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let uri = case["uri"].as_str().unwrap();
        let (status, text) = world.send(of(&tokens, &case["caller"]), read(uri)).await;
        assert_eq!(u64::from(status), case["status"], "{case}: {text}");
        assert!(
            status != 200 || text.contains("\"result\""),
            "{case}: {text}"
        );
    }
}

#[tokio::test]
async fn answers_the_preflight_of_each_origin_at_each_host_for_each_resource_with_its_status() {
    for case in json_mcp_gate()
        .pointer("/addresses")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let text = |key: &str| case[key].as_str().unwrap();
        let allowed: Vec<Url> = serde_json::from_value(case["allowed"].clone()).unwrap();
        let world = world(Todos::default(), false, |b| {
            b.resource_url(text("resource").parse().unwrap())
                .allowed_origins(allowed)
        });
        let headers = [
            ("host", text("host")),
            ("origin", text("origin")),
            ("access-control-request-method", "POST"),
        ];
        let (status, _, _) = world
            .request("OPTIONS", "/mcp", None, &headers, Vec::new())
            .await;
        assert_eq!(u64::from(status), case["status"], "{case}");
    }
}

#[tokio::test]
async fn a_client_that_logs_in_after_connecting_keeps_its_session() {
    let world = world(Todos::with_tools(&json!({"plain": {}})), true, |b| b);
    let id = world.open(None).await;
    assert_eq!(world.step(None, "POST", &id, &list()).await, 200);
    let body = call("plain", &json!({}));
    assert_eq!(world.step(None, "POST", &id, &body).await, 401);
    let ada = world.token("ada").await;
    let headers = [(SESSION, id.as_str())];
    for (body, says) in [(list(), "plain"), (body, "caller=ada")] {
        let (status, _, text) = world
            .request("POST", "/mcp", Some(&ada), &headers, body.into())
            .await;
        assert_eq!(status, 200, "{text}");
        assert!(text.contains(says), "{text}");
    }
}

#[tokio::test]
async fn shared_no_anonymous_listing_vectors() {
    let want = &shared()["noAnonymousListing"];
    let world = guarded_with(false, |b| b.anonymous_listing(false));
    let body = rpc(want["method"].as_str().unwrap(), &json!({}));
    let (status, text) = world.send(None, body).await;
    assert_eq!(u64::from(status), want["status"], "{text}");
    let (status, _, _) = world.request("GET", "/mcp", None, &[], Vec::new()).await;
    assert_eq!(status, 401);
}

// A `GET` reads the stream of a session and a `DELETE` ends it. Neither needs a token for a
// session that was opened without one.
#[tokio::test]
async fn a_caller_without_a_token_reads_and_ends_its_session() {
    let vectors = shared();
    for case in json_mcp_gate()
        .pointer("/streams")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let world = guarded(true);
        let tokens = tokens(&world, &vectors).await;
        let id = world.open(of(&tokens, &case["opener"])).await;
        let method = case["method"].as_str().unwrap();
        // The answer of a stream stays open, so only its head is read.
        let status = world
            .step(of(&tokens, &case["caller"]), method, &id, "")
            .await;
        assert_eq!(u64::from(status), case["status"], "{case}");
    }
    let names: BTreeSet<_> = vectors["streams"]
        .as_array()
        .unwrap()
        .iter()
        .filter_map(|c| c["method"].as_str())
        .collect();
    assert_eq!(names, BTreeSet::from(["DELETE", "GET"]));
}

mod a_claimed_session_closes_its_anonymous_stream {
    use super::*;

    const STREAM: [(&str, &str); 1] = [("accept", "text/event-stream")];

    async fn listen(world: &World, id: &str, token: Option<&str>) -> Response {
        let headers = [STREAM[0], (SESSION, id)];
        world.head("GET", "/mcp", token, &headers, Vec::new()).await
    }

    async fn ends(response: Response) -> bool {
        let body = response.into_body().collect();
        tokio::time::timeout(std::time::Duration::from_secs(2), body)
            .await
            .is_ok()
    }

    #[tokio::test]
    async fn the_anonymous_stream_ends() {
        let world = guarded(true);
        let id = world.open(None).await;
        let stream = listen(&world, &id, None).await;
        assert_eq!(stream.status(), 200);
        let reader = tokio::spawn(ends(stream));
        let ada = world.token("ada").await;
        let plain = call("plain", &json!({}));
        assert_eq!(world.step(Some(&ada), "POST", &id, &plain).await, 200);
        assert!(reader.await.unwrap());
    }

    /// The claim can come while `rmcp` still opens the stream.
    #[tokio::test]
    async fn a_session_that_has_an_owner_by_now() {
        let world = guarded(true);
        let ada = world.token("ada").await;
        let id = world.open(Some(&ada)).await;
        let body = ZitadelBody::empty();
        assert!(world.endpoint.anonymous_stream(&id, body).is_none());
    }

    #[tokio::test]
    async fn an_open_stream_ends_when_the_token_of_its_owner_expires() {
        let world = guarded(true);
        let short = world
            .issuer
            .access_token(&ZitadelFakeUser::new("ada"), API, 1)
            .await;
        let id = world.open(Some(&short)).await;
        let owned = listen(&world, &id, Some(&short)).await;
        assert_eq!(owned.status(), 200);
        assert!(ends(owned).await);
    }

    #[tokio::test]
    async fn the_owner_gets_the_stream() {
        let world = guarded(true);
        let id = world.open(None).await;
        let unread = listen(&world, &id, None).await;
        let ada = world.token("ada").await;
        let plain = call("plain", &json!({}));
        assert_eq!(world.step(Some(&ada), "POST", &id, &plain).await, 200);
        let owned = listen(&world, &id, Some(&ada)).await;
        assert_eq!(owned.status(), 200);
        assert!(!ends(owned).await);
        assert!(ends(unread).await);
    }
}

mod a_session_belongs_to_one_client_of_its_user {
    use super::*;
    use crate::port::ZitadelClock as _;

    async fn token(world: &World, client: &str) -> String {
        let now = crate::port::unix_seconds(world.clock.now());
        let claims = json!({"iss": ZitadelFakeIssuer::ISSUER, "aud": API, "sub": "ada",
            "client_id": client, "jti": format!("{client}-{now}"), "auth_time": now,
            "iat": now, "exp": now + 600, "acr": "pwd", "amr": ["pwd"]});
        world.issuer.sign("at+jwt", &claims).await
    }

    #[tokio::test]
    async fn another_client_learns_nothing() {
        let world = guarded(true);
        let first = token(&world, "first").await;
        let second = token(&world, "second").await;
        let plain = call("plain", &json!({}));
        for opener in [None, Some(first.as_str())] {
            let id = world.open(opener).await;
            assert_eq!(world.step(Some(&first), "POST", &id, &plain).await, 200);
            assert_eq!(world.step(Some(&second), "POST", &id, &plain).await, 404);
            assert_eq!(world.step(Some(&first), "POST", &id, &plain).await, 200);
        }
    }
}

mod a_session_keeps_the_rules_of_its_server {
    use super::*;

    /// An endpoint whose factory gives an open server to requests with `x-open`, and a strict one
    /// to all others.
    fn two_servers() -> World {
        let server = |rule: Value, access: ZitadelPolicy| {
            let mut todos = Todos::with_tools(&json!({"do": ruled(&rule), "only": ruled(&rule)}));
            todos.prompts = BTreeMap::from([("ask".to_owned(), ruled(&rule))]);
            todos.resources.insert("doc://a".into(), json!({}));
            todos.rules = vec![("doc://a".into(), access)];
            todos
        };
        let admin = ZitadelPolicy::new().roles(["admin"]);
        let mut public = ZitadelPolicy::new();
        public.public = true;
        let strict = server(json!({"roles": ["admin"]}), admin);
        let mut open = server(json!({"public": true}), public);
        open.set_tool("open_only", ruled(&json!({"public": true})));
        open.prompts.insert("open_ask".into(), json!({}));
        let clock = ZitadelFixedClock::at(START);
        let (issuer, auth) = application(&clock);
        let endpoint = builder(&auth).build().unwrap();
        let config = StreamableHttpServerConfig::default()
            .with_json_response(true)
            .with_allowed_hosts(["mcp.test"]);
        let factory = move |parts: &http::request::Parts| {
            let chosen = parts.headers.contains_key("x-open");
            Ok(if chosen {
                open.hosted()
            } else {
                strict.hosted()
            })
        };
        let service = endpoint.serve(factory, Arc::new(LocalSessionManager::default()), config);
        World {
            issuer,
            clock,
            endpoint,
            service,
            todos: Todos::default(),
        }
    }

    /// The answer to a request of `ada` in a session that was opened with or without `x-open`.
    async fn in_session(opened_open: bool, then_open: bool, body: &str) -> (u16, String) {
        let world = two_servers();
        let ada = world.token("ada").await;
        let header = |open: bool| if open { "x-open" } else { "x-other" };
        let first = [(header(opened_open), "1")];
        let (_, head, _) = world
            .request(
                "POST",
                "/mcp",
                Some(&ada),
                &first,
                initialize().into_bytes(),
            )
            .await;
        let id = head[SESSION].to_str().unwrap().to_owned();
        let ready = json!({"jsonrpc": "2.0", "method": "notifications/initialized"});
        world
            .step(Some(&ada), "POST", &id, &ready.to_string())
            .await;
        let next = [(SESSION, id.as_str()), (header(then_open), "1")];
        let (status, _, text) = world
            .request("POST", "/mcp", Some(&ada), &next, body.into())
            .await;
        (status, text)
    }

    #[tokio::test]
    async fn the_rules_of_another_server_do_not_apply() {
        let (status, _) = in_session(false, true, &call("do", &json!({}))).await;
        assert_eq!(status, 403);
    }

    #[tokio::test]
    async fn the_rules_of_the_own_server_stay() {
        let (status, _) = in_session(true, false, &call("do", &json!({}))).await;
        assert_eq!(status, 200);
    }

    #[tokio::test]
    async fn a_tool_of_another_server_is_unknown() {
        let (status, _) = in_session(false, true, &call("open_only", &json!({}))).await;
        assert_eq!(status, 403);
    }

    #[tokio::test]
    async fn a_list_follows_the_rules_of_the_session() {
        let (status, text) = in_session(false, true, &list()).await;
        assert_eq!(status, 200, "{text}");
        assert!(!text.contains("\"only\""), "{text}");
    }

    #[tokio::test]
    async fn a_list_shows_the_entries_of_the_session() {
        let (status, text) = in_session(true, false, &list()).await;
        assert_eq!(status, 200, "{text}");
        assert!(text.contains("\"open_only\""), "{text}");
    }

    fn get_prompt(name: &str) -> String {
        rpc("prompts/get", &json!({ "name": name }))
    }

    #[tokio::test]
    async fn a_prompt_follows_the_rules_of_the_session() {
        let (status, _) = in_session(false, true, &get_prompt("ask")).await;
        assert_eq!(status, 403);
    }

    #[tokio::test]
    async fn a_prompt_of_another_server_is_unknown() {
        let (status, _) = in_session(false, true, &get_prompt("open_ask")).await;
        assert_eq!(status, 403);
    }

    #[tokio::test]
    async fn a_prompt_of_the_own_server_stays_open() {
        let (status, text) = in_session(true, false, &get_prompt("ask")).await;
        assert_eq!(status, 200, "{text}");
    }

    #[tokio::test]
    async fn a_prompt_list_follows_the_rules_of_the_session() {
        let body = rpc("prompts/list", &json!({}));
        let (status, text) = in_session(false, true, &body).await;
        assert_eq!(status, 200, "{text}");
        assert!(!text.contains("\"ask\""), "{text}");
    }

    #[tokio::test]
    async fn a_resource_follows_the_rules_of_the_session() {
        let (status, _) = in_session(false, true, &read("doc://a")).await;
        assert_eq!(status, 403);
    }

    #[tokio::test]
    async fn a_resource_of_the_own_server_stays_open() {
        let (status, text) = in_session(true, false, &read("doc://a")).await;
        assert_eq!(status, 200, "{text}");
    }

    #[tokio::test]
    async fn a_session_header_that_is_no_text() {
        let world = two_servers();
        let request = http::Request::post(API)
            .header(header::HOST, "mcp.test")
            .header(SESSION, HeaderValue::from_bytes(b"\xff").unwrap())
            .body(Full::new(Bytes::from(initialize())))
            .unwrap();
        let response = world.service.clone().call(request).await.unwrap();
        assert_eq!(response.status(), 404);
    }

    #[tokio::test]
    async fn a_request_without_a_session_uses_its_own_server() {
        let world = two_servers();
        let ada = world.token("ada").await;
        let mut statuses = Vec::new();
        for header in ["x-open", "x-other"] {
            let head = [(header, "1")];
            let (status, _, _) = world
                .request("POST", "/mcp", Some(&ada), &head, initialize().into_bytes())
                .await;
            statuses.push(status);
        }
        assert_eq!(statuses, [200, 200]);
    }

    #[tokio::test]
    async fn without_sessions_the_header_means_nothing() {
        let world = serve(&json!({"plain": {}}));
        let ada = world.token("ada").await;
        let body = call("plain", &json!({}));
        assert_eq!(world.step(Some(&ada), "POST", "unknown", &body).await, 200);
    }

    #[tokio::test]
    async fn a_factory_that_fails() {
        let world = two_servers();
        let failing = |_: &http::request::Parts| {
            Err::<ZitadelMcpServer<Todos>, _>(std::io::Error::other("down"))
        };
        let config = StreamableHttpServerConfig::default().with_allowed_hosts(["mcp.test"]);
        let service =
            world
                .endpoint
                .serve(failing, Arc::new(LocalSessionManager::default()), config);
        let request = http::Request::post(API)
            .header(header::HOST, "mcp.test")
            .body(Full::new(Bytes::from(initialize())))
            .unwrap();
        let response = service.clone().call(request).await.unwrap();
        assert_eq!(response.status(), 500);
    }

    #[tokio::test]
    async fn an_unknown_session() {
        let world = two_servers();
        let ada = world.token("ada").await;
        let body = call("do", &json!({}));
        assert_eq!(world.step(Some(&ada), "POST", "unknown", &body).await, 404);
    }
}

/// An endpoint over one tool that needs DPoP, one that also needs a scope, a plain and a public one.
struct Proving {
    world: World,
    /// The clock of the proofs.
    clock: ZitadelFixedClock,
    sender: ZitadelDPoPSender,
    bound: String,
}

fn proof_tools() -> Todos {
    let mut todos = Todos::with_tools(&json!({
        "pay": ruled(&json!({"proof": "dpop", "scopes": ["pay"]})),
        "proof": ruled(&json!({"proof": "dpop"})),
        "plain": {},
        "open": ruled(&json!({"public": true})),
    }));
    // Two rules apply to a document, and only one of them asks for a proof.
    todos.rules = vec![
        (
            "doc://{name}".into(),
            ZitadelPolicy::new().proof(ZitadelProof::DPoP),
        ),
        ("doc://{+path}".into(), ZitadelPolicy::new().scopes(["pay"])),
    ];
    for (template, _) in &todos.rules {
        todos.templates.insert(template.clone(), json!({}));
    }
    todos
}

/// `checker` sets the DPoP checker, `None` leaves it out.
async fn proving(
    checker: Option<fn(ZitadelDPoPChecker) -> ZitadelDPoPChecker>,
    setup: impl FnOnce(ZitadelMcpEndpointBuilder) -> ZitadelMcpEndpointBuilder,
) -> Proving {
    let clock = ZitadelFixedClock::at(START);
    let world = world(proof_tools(), false, |b| {
        let clock = Arc::new(clock.clone());
        let cache = ZitadelMemoryCache::new(clock.clone());
        let guard = ZitadelReplayGuard::new(Arc::new(cache));
        setup(match checker {
            Some(change) => b.proof(change(ZitadelDPoPChecker::new(guard, clock))),
            None => b,
        })
    });
    let sender = ZitadelDPoPSender::new(ec_signer())
        .unwrap()
        .clock(Arc::new(clock.clone()));
    let claims = json!({"iss": ZitadelFakeIssuer::ISSUER, "aud": API, "sub": "ada",
        "auth_time": START, "jti": "b", "exp": START + 600,
        "cnf": {"jkt": sender.thumbprint().as_str()}});
    let bound = world.issuer.sign("at+jwt", &claims).await;
    Proving {
        world,
        clock,
        sender,
        bound,
    }
}

impl Proving {
    /// Sends a message. The answer is the status, the headers and the challenges with the body.
    async fn send(
        &self,
        scheme: &str,
        token: &str,
        body: String,
        nonce: Option<&str>,
    ) -> (u16, http::HeaderMap, String) {
        let mut headers = Vec::new();
        if scheme == "DPoP" {
            let request = http::Request::post(API).body(Bytes::new()).unwrap();
            let token = ZitadelAccessToken::new(token);
            let signed = self.sender.prove(request, Some(&token), nonce).await;
            let signed = signed.unwrap();
            for name in ["authorization", "dpop"] {
                headers.push((name, signed.headers()[name].to_str().unwrap().to_owned()));
            }
        } else if !scheme.is_empty() {
            headers.push(("authorization", format!("{scheme} {token}")));
        }
        let headers: Vec<_> = headers.iter().map(|(n, v)| (*n, v.as_str())).collect();
        let (status, head, text) = self
            .world
            .request("POST", "/mcp", None, &headers, body.into_bytes())
            .await;
        let challenges: Vec<_> = head
            .get_all(header::WWW_AUTHENTICATE)
            .iter()
            .map(|v| v.to_str().unwrap())
            .collect();
        let says = format!("{}\n{text}", challenges.join("\n"));
        (status, head, says)
    }

    /// Calls a tool.
    async fn call(&self, scheme: &str, token: &str, name: &str) -> (u16, String) {
        let (status, _, says) = self.send(scheme, token, call(name, &json!({})), None).await;
        (status, says)
    }

    async fn bearer(&self) -> String {
        self.world.token("bob").await
    }
}

#[tokio::test]
async fn a_tool_that_needs_dpop_answers_429_to_a_user_with_too_many_unexpired_proofs() {
    let limited = |checker: ZitadelDPoPChecker| checker.max_proofs_per_user(1).unwrap();
    let endpoint = proving(Some(limited), |b| b.anonymous_listing(false)).await;
    let plain = || call("plain", &json!({}));
    let first = endpoint.send("DPoP", &endpoint.bound, plain(), None).await;
    assert_eq!(first.0, 200, "{}", first.2);
    let (status, head, says) = endpoint.send("DPoP", &endpoint.bound, plain(), None).await;
    assert_eq!(status, 429, "{says}");
    assert_eq!(head["retry-after"], "5");
    assert!(!head.contains_key(header::WWW_AUTHENTICATE), "{says}");
}

#[tokio::test]
#[allow(clippy::too_many_lines)]
async fn a_tool_that_needs_dpop() {
    let endpoint = proving(Some(ZitadelDPoPChecker::allow_bearer), |b| b).await;
    let bearer = endpoint.bearer().await;
    let bound = endpoint.bound.as_str();
    #[rustfmt::skip]
    let cases = [
        ("a proven call", "DPoP", bound, "proof", 200, "caller=ada", ""),
        ("a plain tool", "DPoP", bound, "plain", 200, "caller=ada", ""),
        ("bearer on a plain tool", "Bearer", &bearer, "plain", 200, "caller=bob", ""),
        ("a public tool", "", "", "open", 200, "caller=anonymous", ""),
        ("a bearer token", "Bearer", &bearer, "proof", 401, r#"DPoP error="invalid_token""#, "Bearer"),
        ("no token", "", "", "proof", 401, "DPoP resource_metadata=", "Bearer"),
        ("a stolen token", "Bearer", bound, "open", 401, r#"Bearer error="invalid_token""#, "caller="),
        ("a missing scope", "DPoP", bound, "pay", 403, r#"DPoP error="insufficient_scope", scope="pay""#, "Bearer"),
        ("no token, plain tool", "", "", "plain", 401, "Bearer resource_metadata=", ""),
    ];
    for (name, scheme, token, tool, status, says, not) in cases {
        let (got, text) = endpoint.call(scheme, token, tool).await;
        assert_eq!(got, status, "{name}: {text}");
        assert!(text.contains(says), "{name}: {text}");
        if !not.is_empty() {
            assert!(!text.contains(not), "{name}: {text}");
        }
    }

    // One rule of a resource that asks for a proof binds the others.
    let (status, _, says) = endpoint.send("DPoP", bound, read("doc://x"), None).await;
    assert_eq!(status, 403, "{says}");
    assert!(
        says.contains(r#"DPoP error="insufficient_scope""#),
        "{says}"
    );
    assert!(!says.contains("Bearer"), "{says}");

    // The scopes of the endpoint and of the rule are named once.
    let scoped = proving(Some(ZitadelDPoPChecker::allow_bearer), |b| {
        b.scopes(["a".parse().unwrap(), "pay".parse().unwrap()])
    })
    .await;
    let holds = ZitadelFakeUser::new("bob").scope("a").scope("pay");
    let holds = scoped.world.token_of(&holds).await;
    let (status, says) = scoped.call("Bearer", &holds, "pay").await;
    assert_eq!(status, 401, "{says}");
    assert!(says.contains(r#"scope="a pay""#), "{says}");

    // Every challenge names the own address of the metadata.
    let named = proving(Some(ZitadelDPoPChecker::allow_bearer), |b| {
        b.metadata_url(Url::parse("https://mcp.test/custom").unwrap())
    })
    .await;
    let (status, says) = named.call("Bearer", "bad", "plain").await;
    assert_eq!(status, 401, "{says}");
    let custom = r#"resource_metadata="https://mcp.test/custom""#;
    assert_eq!(says.matches(custom).count(), 2, "{says}");

    // A new nonce reaches the client with a refusal and with an answer.
    let asks = proving(
        Some(|c| {
            let secret = ZitadelSecret::new("0123456789abcdef0123456789abcdef");
            c.allow_bearer()
                .nonce(ZitadelSealer::new(&[secret]).unwrap())
        }),
        |b| b,
    )
    .await;
    let plain = || call("plain", &json!({}));
    let (status, head, says) = asks.send("DPoP", &asks.bound, plain(), None).await;
    assert_eq!(status, 401, "{says}");
    assert!(says.contains("use_dpop_nonce"), "{says}");
    let nonce = head["dpop-nonce"].to_str().unwrap().to_owned();
    asks.clock.advance(Duration::from_secs(180));
    for (tool, expected) in [("plain", 200), ("pay", 403)] {
        let body = call(tool, &json!({}));
        let (status, head, says) = asks.send("DPoP", &asks.bound, body, Some(&nonce)).await;
        assert_eq!(status, expected, "{says}");
        assert!(head.contains_key("dpop-nonce"), "{tool}: {head:?}");
    }

    // A proof names the address of the endpoint, wherever the endpoint is mounted.
    let request = http::Request::post(API).body(Bytes::new()).unwrap();
    let token = ZitadelAccessToken::new(endpoint.bound.as_str());
    let signed = endpoint
        .sender
        .prove(request, Some(&token), None)
        .await
        .unwrap();
    let headers: Vec<_> = ["authorization", "dpop"]
        .iter()
        .map(|n| (*n, signed.headers()[*n].to_str().unwrap()))
        .collect();
    let body = call("plain", &json!({})).into_bytes();
    let (status, _, text) = endpoint
        .world
        .request("POST", "/inner", None, &headers, body)
        .await;
    assert_eq!(status, 200, "{text}");
}

#[tokio::test]
async fn a_gate_without_bearer_tokens() {
    let clock = ZitadelFixedClock::at(START);
    let (_, auth) = application(&clock);
    let cache = ZitadelMemoryCache::new(Arc::new(clock.clone()));
    let checker =
        ZitadelDPoPChecker::new(ZitadelReplayGuard::new(Arc::new(cache)), Arc::new(clock));
    let refused = builder(&auth).proof(checker).build().map(|_| ());
    assert!(
        matches!(refused, Err(ZitadelAuthError::ConfigInvalid { .. })),
        "anonymous listing"
    );

    let endpoint = proving(Some(|c| c), |b| b.anonymous_listing(false)).await;
    let bearer = endpoint.bearer().await;
    let bound = endpoint.bound.as_str();
    #[rustfmt::skip]
    let cases = [
        ("a proven call", "DPoP", bound, "plain", 200, "caller=ada"),
        ("a public rule", "DPoP", bound, "open", 500, ""),
        ("a bearer token", "Bearer", &bearer, "plain", 401, r#"DPoP error="invalid_token""#),
        ("no token", "", "", "open", 401, "DPoP resource_metadata="),
    ];
    for (name, scheme, token, tool, status, says) in cases {
        let (got, text) = endpoint.call(scheme, token, tool).await;
        assert_eq!(got, status, "{name}: {text}");
        assert!(text.contains(says), "{name}: {text}");
        assert!(!text.contains("Bearer "), "{name}: {text}");
    }
    let (status, _, text) = endpoint
        .world
        .request(
            "GET",
            "/.well-known/oauth-protected-resource/mcp",
            None,
            &[],
            Vec::new(),
        )
        .await;
    assert_eq!(status, 200, "{text}");
    assert!(
        text.contains(r#""dpop_bound_access_tokens_required":true"#),
        "{text}"
    );
}

#[tokio::test]
async fn a_bound_token_without_a_checker_is_refused() {
    let endpoint = proving(None, |b| b).await;
    let (status, text) = endpoint.call("Bearer", &endpoint.bound, "plain").await;
    assert_eq!(status, 401, "{text}");
}

#[tokio::test]
async fn a_dpop_rule_needs_a_checker() {
    let endpoint = proving(None, |b| b).await;
    let bearer = endpoint.bearer().await;
    let (status, text) = endpoint.call("Bearer", &bearer, "proof").await;
    assert_eq!(status, 500, "{text}");
    // The list shows it: only a call needs the checker.
    let (status, _, text) = endpoint.send("Bearer", &bearer, list(), None).await;
    assert_eq!(status, 200, "{text}");
    assert!(text.contains(r#""name":"proof""#), "{text}");
}

mod audiences_of_the_resource {
    use super::*;

    #[tokio::test]
    async fn takes_a_token_for_the_portless_form_of_an_address_with_the_default_port() {
        let world = world(Todos::default(), false, |b| {
            b.resource_url("https://mcp.test:443/mcp".parse().unwrap())
        });
        let token = world.token("ada").await;
        let (status, _, text) = world
            .request("POST", "/mcp", Some(&token), &[], list().into())
            .await;
        assert_eq!(status, 200, "{text}");
    }

    #[tokio::test]
    async fn keeps_the_address_as_the_audience_of_an_empty_list() {
        let world = world(Todos::default(), false, |b| {
            b.audiences(Vec::<ZitadelAudience>::new())
        });
        let token = world.token("ada").await;
        let (status, _, text) = world
            .request("POST", "/mcp", Some(&token), &[], list().into())
            .await;
        assert_eq!(status, 200, "{text}");
    }
}

fn json_mcp() -> serde_json::Value {
    serde_json::json!({ "rules": serde_json::json!({ "open": serde_json::json!({ "public": serde_json::Value::Bool(true) }), "plain": serde_json::Value::Null, "admin": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin"), serde_json::Value::from("owner")]) }), "scoped": serde_json::json!({ "scopes": serde_json::Value::Array(vec![serde_json::Value::from("todos:delete")]) }), "strong": serde_json::json!({ "login": serde_json::json!({ "mfa": serde_json::Value::Bool(true) }) }), "team": serde_json::json!({ "team": serde_json::json!({ "argument": serde_json::Value::from("team_id") }) }), "broken": serde_json::json!({ "public": serde_json::Value::from("yes") }) }), "callers": serde_json::json!({ "ada": serde_json::json!({ "team": serde_json::Value::from("acme"), "roles": serde_json::Value::Array(vec![]), "scopes": serde_json::Value::Array(vec![]), "mfa": serde_json::Value::Bool(false) }), "boss": serde_json::json!({ "team": serde_json::Value::from("acme"), "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin"), serde_json::Value::from("owner")]), "scopes": serde_json::Value::Array(vec![serde_json::Value::from("todos:delete")]), "mfa": serde_json::Value::Bool(true) }), "lead": serde_json::json!({ "team": serde_json::Value::from("acme"), "roles": serde_json::Value::Array(vec![serde_json::Value::from("owner")]), "scopes": serde_json::Value::Array(vec![]), "mfa": serde_json::Value::Bool(false) }) }), "malformedRules": serde_json::Value::Array(vec![serde_json::json!({ "rols": serde_json::Value::Array(vec![serde_json::Value::from("a")]) }), serde_json::json!({ "public": serde_json::Value::from("false") }), serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("")]) }), serde_json::json!({ "login": serde_json::json!({ "maxAgeSeconds": serde_json::Value::from(0) }) }), serde_json::json!({ "callers": serde_json::Value::Array(vec![]) }), serde_json::json!({ "callers": serde_json::Value::Array(vec![serde_json::Value::from("robot")]) }), serde_json::json!({ "public": serde_json::Value::Bool(true), "roles": serde_json::Value::Array(vec![serde_json::Value::from("a")]) }), serde_json::Value::from("public"), serde_json::Value::Null]), "cases": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("list without a token"), "caller": serde_json::Value::Null, "status": serde_json::Value::from(200), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("tools/list") }), "contains": serde_json::Value::from("open") }), serde_json::json!({ "name": serde_json::Value::from("public without a token"), "caller": serde_json::Value::Null, "status": serde_json::Value::from(200), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("tools/call"), "params": serde_json::json!({ "name": serde_json::Value::from("open"), "arguments": serde_json::json!({}) }) }) }), serde_json::json!({ "name": serde_json::Value::from("no token"), "caller": serde_json::Value::Null, "status": serde_json::Value::from(401), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("tools/call"), "params": serde_json::json!({ "name": serde_json::Value::from("plain"), "arguments": serde_json::json!({}) }) }), "contains": serde_json::Value::from("resource_metadata") }), serde_json::json!({ "name": serde_json::Value::from("unknown tool without a token"), "caller": serde_json::Value::Null, "status": serde_json::Value::from(401), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("tools/call"), "params": serde_json::json!({ "name": serde_json::Value::from("nope"), "arguments": serde_json::json!({}) }) }) }), serde_json::json!({ "name": serde_json::Value::from("token"), "caller": serde_json::Value::from("ada"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("tools/call"), "params": serde_json::json!({ "name": serde_json::Value::from("plain"), "arguments": serde_json::json!({}) }) }) }), serde_json::json!({ "name": serde_json::Value::from("no role"), "caller": serde_json::Value::from("ada"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("tools/call"), "params": serde_json::json!({ "name": serde_json::Value::from("admin"), "arguments": serde_json::json!({}) }) }) }), serde_json::json!({ "name": serde_json::Value::from("role"), "caller": serde_json::Value::from("boss"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("tools/call"), "params": serde_json::json!({ "name": serde_json::Value::from("admin"), "arguments": serde_json::json!({}) }) }) }), serde_json::json!({ "name": serde_json::Value::from("one of the two roles"), "caller": serde_json::Value::from("lead"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("tools/call"), "params": serde_json::json!({ "name": serde_json::Value::from("admin"), "arguments": serde_json::json!({}) }) }) }), serde_json::json!({ "name": serde_json::Value::from("no scope"), "caller": serde_json::Value::from("ada"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("tools/call"), "params": serde_json::json!({ "name": serde_json::Value::from("scoped"), "arguments": serde_json::json!({}) }) }), "contains": serde_json::Value::from("insufficient_scope") }), serde_json::json!({ "name": serde_json::Value::from("scope"), "caller": serde_json::Value::from("boss"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("tools/call"), "params": serde_json::json!({ "name": serde_json::Value::from("scoped"), "arguments": serde_json::json!({}) }) }) }), serde_json::json!({ "name": serde_json::Value::from("weak login"), "caller": serde_json::Value::from("ada"), "status": serde_json::Value::from(401), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("tools/call"), "params": serde_json::json!({ "name": serde_json::Value::from("strong"), "arguments": serde_json::json!({}) }) }), "contains": serde_json::Value::from("insufficient_user_authentication") }), serde_json::json!({ "name": serde_json::Value::from("strong login"), "caller": serde_json::Value::from("boss"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("tools/call"), "params": serde_json::json!({ "name": serde_json::Value::from("strong"), "arguments": serde_json::json!({}) }) }) }), serde_json::json!({ "name": serde_json::Value::from("own team"), "caller": serde_json::Value::from("ada"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("tools/call"), "params": serde_json::json!({ "name": serde_json::Value::from("team"), "arguments": serde_json::json!({ "team_id": serde_json::Value::from("acme") }) }) }) }), serde_json::json!({ "name": serde_json::Value::from("other team"), "caller": serde_json::Value::from("ada"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("tools/call"), "params": serde_json::json!({ "name": serde_json::Value::from("team"), "arguments": serde_json::json!({ "team_id": serde_json::Value::from("evil") }) }) }) }), serde_json::json!({ "name": serde_json::Value::from("unknown tool"), "caller": serde_json::Value::from("ada"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("tools/call"), "params": serde_json::json!({ "name": serde_json::Value::from("nope"), "arguments": serde_json::json!({}) }) }) }), serde_json::json!({ "name": serde_json::Value::from("unknown resource subscription"), "caller": serde_json::Value::from("ada"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("subscriptions/listen"), "params": serde_json::json!({ "notifications": serde_json::json!({ "resourceSubscriptions": serde_json::Value::Array(vec![serde_json::Value::from("todo://x")]) }) }) }) }), serde_json::json!({ "name": serde_json::Value::from("unknown completion reference"), "caller": serde_json::Value::from("ada"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("completion/complete"), "params": serde_json::json!({ "ref": serde_json::json!({ "type": serde_json::Value::from("ref/other") }) }) }) }), serde_json::json!({ "name": serde_json::Value::from("subscribe to unknown resource"), "caller": serde_json::Value::from("ada"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("resources/subscribe"), "params": serde_json::json!({ "uri": serde_json::Value::from("todo://x") }) }) }), serde_json::json!({ "name": serde_json::Value::from("broken rule"), "caller": serde_json::Value::from("ada"), "status": serde_json::Value::from(500), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("tools/call"), "params": serde_json::json!({ "name": serde_json::Value::from("broken"), "arguments": serde_json::json!({}) }) }) }), serde_json::json!({ "name": serde_json::Value::from("repeated key"), "caller": serde_json::Value::from("boss"), "status": serde_json::Value::from(400), "request": serde_json::Value::from("{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\",\"method\":\"tools/call\"}") }), serde_json::json!({ "name": serde_json::Value::from("key in another case"), "caller": serde_json::Value::from("boss"), "status": serde_json::Value::from(400), "request": serde_json::Value::from("{\"jsonrpc\":\"2.0\",\"id\":1,\"Method\":\"tools/call\"}") }), serde_json::json!({ "name": serde_json::Value::from("name in another case"), "caller": serde_json::Value::from("boss"), "status": serde_json::Value::from(400), "request": serde_json::Value::from("{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"NAME\":\"admin\"}}") }), serde_json::json!({ "name": serde_json::Value::from("batch"), "caller": serde_json::Value::from("boss"), "status": serde_json::Value::from(400), "request": serde_json::Value::from("[{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\"}]") }), serde_json::json!({ "name": serde_json::Value::from("resources/subscribe on a protected resource"), "caller": serde_json::Value::from("ada"), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("resources/subscribe"), "params": serde_json::json!({ "uri": serde_json::Value::from("todo://secret") }) }), "status": serde_json::Value::from(403) }), serde_json::json!({ "name": serde_json::Value::from("resources/unsubscribe on a protected resource"), "caller": serde_json::Value::from("ada"), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("resources/unsubscribe"), "params": serde_json::json!({ "uri": serde_json::Value::from("todo://secret") }) }), "status": serde_json::Value::from(403) }), serde_json::json!({ "name": serde_json::Value::from("resources/read on a protected resource"), "caller": serde_json::Value::from("ada"), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("resources/read"), "params": serde_json::json!({ "uri": serde_json::Value::from("todo://secret") }) }), "status": serde_json::Value::from(403) }), serde_json::json!({ "name": serde_json::Value::from("completion on a protected prompt"), "caller": serde_json::Value::from("ada"), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("completion/complete"), "params": serde_json::json!({ "ref": serde_json::json!({ "type": serde_json::Value::from("ref/prompt"), "name": serde_json::Value::from("audit") }), "argument": serde_json::json!({ "name": serde_json::Value::from("a"), "value": serde_json::Value::from("") }) }) }), "status": serde_json::Value::from(403) }), serde_json::json!({ "name": serde_json::Value::from("protected prompt"), "caller": serde_json::Value::from("ada"), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("prompts/get"), "params": serde_json::json!({ "name": serde_json::Value::from("audit") }) }), "status": serde_json::Value::from(403) }), serde_json::json!({ "name": serde_json::Value::from("protected prompt with the role"), "caller": serde_json::Value::from("boss"), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("prompts/get"), "params": serde_json::json!({ "name": serde_json::Value::from("audit") }) }), "status": serde_json::Value::from(200) }), serde_json::json!({ "name": serde_json::Value::from("invalid UTF-8"), "caller": serde_json::Value::from("boss"), "requestBase64": serde_json::Value::from("eyJqc29ucnBjIjoiMi4wIiwiaWQiOjEsIm1ldGhvZCI6InRvb2xzL2NhbGwiLCJwYXJhbXMiOnsibmFtZSI6ImFkbf9pbiJ9fQ=="), "status": serde_json::Value::from(400) }), serde_json::json!({ "name": serde_json::Value::from("completion on a protected resource template"), "caller": serde_json::Value::from("ada"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("completion/complete"), "params": serde_json::json!({ "ref": serde_json::json!({ "type": serde_json::Value::from("ref/resource"), "uri": serde_json::Value::from("todo://item/{id}") }), "argument": serde_json::json!({ "name": serde_json::Value::from("id"), "value": serde_json::Value::from("1") }) }) }) }), serde_json::json!({ "name": serde_json::Value::from("read of a protected resource template"), "caller": serde_json::Value::from("ada"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("resources/read"), "params": serde_json::json!({ "uri": serde_json::Value::from("todo://item/7") }) }) }), serde_json::json!({ "name": serde_json::Value::from("a template serves another address"), "caller": serde_json::Value::from("ada"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("resources/read"), "params": serde_json::json!({ "uri": serde_json::Value::from("doc://public") }) }) }), serde_json::json!({ "name": serde_json::Value::from("the static resource with the role"), "caller": serde_json::Value::from("boss"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("resources/read"), "params": serde_json::json!({ "uri": serde_json::Value::from("doc://secret") }) }) }), serde_json::json!({ "name": serde_json::Value::from("another spelling of a static resource: doc://secret/"), "caller": serde_json::Value::from("ada"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("resources/read"), "params": serde_json::json!({ "uri": serde_json::Value::from("doc://secret/") }) }) }), serde_json::json!({ "name": serde_json::Value::from("another spelling of a static resource: doc://secret?x=1"), "caller": serde_json::Value::from("ada"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("resources/read"), "params": serde_json::json!({ "uri": serde_json::Value::from("doc://secret?x=1") }) }) }), serde_json::json!({ "name": serde_json::Value::from("another spelling of a static resource: doc://./secret"), "caller": serde_json::Value::from("ada"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("resources/read"), "params": serde_json::json!({ "uri": serde_json::Value::from("doc://./secret") }) }) }), serde_json::json!({ "name": serde_json::Value::from("another spelling of a static resource: doc://../secret"), "caller": serde_json::Value::from("ada"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("resources/read"), "params": serde_json::json!({ "uri": serde_json::Value::from("doc://../secret") }) }) }), serde_json::json!({ "name": serde_json::Value::from("another spelling of a static resource: doc:///secret"), "caller": serde_json::Value::from("ada"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("resources/read"), "params": serde_json::json!({ "uri": serde_json::Value::from("doc:///secret") }) }) }), serde_json::json!({ "name": serde_json::Value::from("another spelling of a static resource: doc:/secret"), "caller": serde_json::Value::from("ada"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("resources/read"), "params": serde_json::json!({ "uri": serde_json::Value::from("doc:/secret") }) }) }), serde_json::json!({ "name": serde_json::Value::from("another spelling of a static resource: doc:secret"), "caller": serde_json::Value::from("ada"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("resources/read"), "params": serde_json::json!({ "uri": serde_json::Value::from("doc:secret") }) }) }), serde_json::json!({ "name": serde_json::Value::from("another spelling of a static resource: doc://%2E/secret"), "caller": serde_json::Value::from("ada"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "jsonrpc": serde_json::Value::from("2.0"), "id": serde_json::Value::from(1), "method": serde_json::Value::from("resources/read"), "params": serde_json::json!({ "uri": serde_json::Value::from("doc://%2E/secret") }) }) })]), "resources": serde_json::json!({ "doc://secret": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("owner")]) }), "todo://secret": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("owner")]) }) }), "prompts": serde_json::json!({ "audit": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("owner")]) }) }), "resourceTemplates": serde_json::json!({ "doc://{+path}": serde_json::json!({}), "todo://item/{id}": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("owner")]) }) }) })
}

fn json_mcp_gate() -> serde_json::Value {
    serde_json::json!({ "callers": serde_json::json!({ "ada": serde_json::json!({ "team": serde_json::Value::from("acme"), "roles": serde_json::Value::Array(vec![]), "scopes": serde_json::Value::Array(vec![]) }), "boss": serde_json::json!({ "team": serde_json::Value::from("acme"), "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]), "scopes": serde_json::Value::Array(vec![serde_json::Value::from("todos:delete")]) }) }), "visibility": serde_json::json!({ "entries": serde_json::json!({ "open": serde_json::json!({ "public": serde_json::Value::Bool(true) }), "plain": serde_json::Value::Null, "admin": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }), "admin_shown": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]), "visibleToEveryone": serde_json::Value::Bool(true) }), "admin_hidden": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]), "visibleToEveryone": serde_json::Value::Bool(false) }), "team_shown": serde_json::json!({ "team": serde_json::json!({ "required": serde_json::Value::Bool(true) }), "visibleToEveryone": serde_json::Value::Bool(true) }), "scoped": serde_json::json!({ "scopes": serde_json::Value::Array(vec![serde_json::Value::from("todos:delete")]) }), "plain_shown": serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(true) }) }), "lists": serde_json::Value::Array(vec![serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(false), "caller": serde_json::Value::Null, "names": serde_json::Value::Array(vec![serde_json::Value::from("admin_shown"), serde_json::Value::from("open"), serde_json::Value::from("plain"), serde_json::Value::from("plain_shown"), serde_json::Value::from("team_shown")]) }), serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(false), "caller": serde_json::Value::from("ada"), "names": serde_json::Value::Array(vec![serde_json::Value::from("admin_shown"), serde_json::Value::from("open"), serde_json::Value::from("plain"), serde_json::Value::from("plain_shown"), serde_json::Value::from("scoped"), serde_json::Value::from("team_shown")]) }), serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(false), "caller": serde_json::Value::from("boss"), "names": serde_json::Value::Array(vec![serde_json::Value::from("admin"), serde_json::Value::from("admin_hidden"), serde_json::Value::from("admin_shown"), serde_json::Value::from("open"), serde_json::Value::from("plain"), serde_json::Value::from("plain_shown"), serde_json::Value::from("scoped"), serde_json::Value::from("team_shown")]) }), serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(true), "caller": serde_json::Value::Null, "names": serde_json::Value::Array(vec![serde_json::Value::from("admin"), serde_json::Value::from("admin_shown"), serde_json::Value::from("open"), serde_json::Value::from("plain"), serde_json::Value::from("plain_shown"), serde_json::Value::from("scoped"), serde_json::Value::from("team_shown")]) }), serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(true), "caller": serde_json::Value::from("ada"), "names": serde_json::Value::Array(vec![serde_json::Value::from("admin"), serde_json::Value::from("admin_shown"), serde_json::Value::from("open"), serde_json::Value::from("plain"), serde_json::Value::from("plain_shown"), serde_json::Value::from("scoped"), serde_json::Value::from("team_shown")]) }), serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(true), "caller": serde_json::Value::from("boss"), "names": serde_json::Value::Array(vec![serde_json::Value::from("admin"), serde_json::Value::from("admin_hidden"), serde_json::Value::from("admin_shown"), serde_json::Value::from("open"), serde_json::Value::from("plain"), serde_json::Value::from("plain_shown"), serde_json::Value::from("scoped"), serde_json::Value::from("team_shown")]) })]), "calls": serde_json::Value::Array(vec![serde_json::json!({ "caller": serde_json::Value::Null, "tool": serde_json::Value::from("admin_shown"), "status": serde_json::Value::from(401) }), serde_json::json!({ "caller": serde_json::Value::Null, "tool": serde_json::Value::from("plain_shown"), "status": serde_json::Value::from(401) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "tool": serde_json::Value::from("admin_shown"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "tool": serde_json::Value::from("admin"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "tool": serde_json::Value::from("plain_shown"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("boss"), "tool": serde_json::Value::from("admin_shown"), "status": serde_json::Value::from(200) })]), "malformed": serde_json::Value::Array(vec![serde_json::json!({ "visibleToEveryone": serde_json::Value::from("yes") }), serde_json::json!({ "visibleToEveryone": serde_json::Value::Null }), serde_json::json!({ "public": serde_json::Value::Bool(true), "visibleToEveryone": serde_json::Value::Bool(true) })]) }), "policy": serde_json::json!({ "entries": serde_json::json!({ "open": serde_json::json!({ "rule": serde_json::json!({ "public": serde_json::Value::Bool(true) }) }), "plain": serde_json::json!({}), "mapped": serde_json::json!({ "mapped": serde_json::Value::Bool(true) }), "public_mapped": serde_json::json!({ "rule": serde_json::json!({ "public": serde_json::Value::Bool(true) }), "mapped": serde_json::Value::Bool(true) }), "mapped_shown": serde_json::json!({ "rule": serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(true) }), "mapped": serde_json::Value::Bool(true) }), "admin": serde_json::json!({ "rule": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }) }), "admin_shown": serde_json::json!({ "rule": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]), "visibleToEveryone": serde_json::Value::Bool(true) }) }), "plain_hidden": serde_json::json!({ "rule": serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(false) }) }) }), "anonymousLists": serde_json::Value::Array(vec![serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(false), "names": serde_json::Value::Array(vec![serde_json::Value::from("admin_shown"), serde_json::Value::from("mapped_shown"), serde_json::Value::from("open"), serde_json::Value::from("plain")]) }), serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(true), "names": serde_json::Value::Array(vec![serde_json::Value::from("admin"), serde_json::Value::from("admin_shown"), serde_json::Value::from("mapped"), serde_json::Value::from("mapped_shown"), serde_json::Value::from("open"), serde_json::Value::from("plain"), serde_json::Value::from("public_mapped")]) })]), "anonymousCalls": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("plain"), "status": serde_json::Value::from(401) }), serde_json::json!({ "name": serde_json::Value::from("mapped"), "status": serde_json::Value::from(401) }), serde_json::json!({ "name": serde_json::Value::from("public_mapped"), "status": serde_json::Value::from(401) }), serde_json::json!({ "name": serde_json::Value::from("mapped_shown"), "status": serde_json::Value::from(401) }), serde_json::json!({ "name": serde_json::Value::from("open"), "status": serde_json::Value::from(200) })]) }), "sessions": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("the first token claims a session without one"), "opener": serde_json::Value::Null, "requests": serde_json::Value::Array(vec![serde_json::json!({ "caller": serde_json::Value::Null, "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "method": serde_json::Value::from("tools/call"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("boss"), "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(404) }), serde_json::json!({ "caller": serde_json::Value::Null, "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(404) }), serde_json::json!({ "caller": serde_json::Value::Null, "method": serde_json::Value::from("tools/call"), "status": serde_json::Value::from(401) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "method": serde_json::Value::from("tools/call"), "status": serde_json::Value::from(200) })]) }), serde_json::json!({ "name": serde_json::Value::from("a session opened with a token"), "opener": serde_json::Value::from("ada"), "requests": serde_json::Value::Array(vec![serde_json::json!({ "caller": serde_json::Value::from("boss"), "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(404) }), serde_json::json!({ "caller": serde_json::Value::Null, "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(404) }), serde_json::json!({ "caller": serde_json::Value::Null, "method": serde_json::Value::from("tools/call"), "status": serde_json::Value::from(401) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(200) })]) })]), "streams": serde_json::Value::Array(vec![serde_json::json!({ "opener": serde_json::Value::Null, "caller": serde_json::Value::Null, "method": serde_json::Value::from("GET"), "status": serde_json::Value::from(200) }), serde_json::json!({ "opener": serde_json::Value::Null, "caller": serde_json::Value::Null, "method": serde_json::Value::from("DELETE"), "status": serde_json::Value::from(204) }), serde_json::json!({ "opener": serde_json::Value::from("ada"), "caller": serde_json::Value::Null, "method": serde_json::Value::from("GET"), "status": serde_json::Value::from(404) }), serde_json::json!({ "opener": serde_json::Value::from("ada"), "caller": serde_json::Value::Null, "method": serde_json::Value::from("DELETE"), "status": serde_json::Value::from(404) }), serde_json::json!({ "opener": serde_json::Value::from("ada"), "caller": serde_json::Value::from("boss"), "method": serde_json::Value::from("DELETE"), "status": serde_json::Value::from(404) })]), "uris": serde_json::json!({ "resources": serde_json::json!({ "https://tools.example/secret": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }), "note://vault/secret": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }), "file:///docs/admin": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }), "http://tools.example/plain": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }), "https://[::1]/secret": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }), "doc://list": serde_json::Value::Null }), "templates": serde_json::Value::Array(vec![serde_json::Value::from("doc://{+path}"), serde_json::Value::from("https://{+rest}"), serde_json::Value::from("http://{+rest}"), serde_json::Value::from("note://{+rest}"), serde_json::Value::from("file://{+rest}")]), "cases": serde_json::Value::Array(vec![serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("doc://a%20b"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("doc://a%3Ab"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("doc://list"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("doc://list?page=2"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example/other"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("boss"), "uri": serde_json::Value::from("https://tools.example/secret"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example./secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://u@tools.example/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example:443/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://u@tools.example.:443/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example:/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example:0443/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("file://u@/docs/admin"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://u:pw@tools.example/secret/"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("http://tools.example:80/plain"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://[::1]:443/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example:8443/secret"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example.org/secret"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("note://vault./secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("note://u@vault/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("note://vault/other"), "status": serde_json::Value::from(200) })]) }), "noAnonymousListing": serde_json::json!({ "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(401) }), "addresses": serde_json::Value::Array(vec![serde_json::json!({ "resource": serde_json::Value::from("https://tools.example.com:443/mcp"), "allowed": serde_json::Value::Array(vec![]), "host": serde_json::Value::from("tools.example.com"), "origin": serde_json::Value::from("https://tools.example.com"), "status": serde_json::Value::from(204) }), serde_json::json!({ "resource": serde_json::Value::from("https://tools.example.com/mcp"), "allowed": serde_json::Value::Array(vec![]), "host": serde_json::Value::from("tools.example.com:443"), "origin": serde_json::Value::from("https://tools.example.com:443"), "status": serde_json::Value::from(204) }), serde_json::json!({ "resource": serde_json::Value::from("http://localhost:80/mcp"), "allowed": serde_json::Value::Array(vec![]), "host": serde_json::Value::from("localhost"), "origin": serde_json::Value::from("http://localhost"), "status": serde_json::Value::from(204) }), serde_json::json!({ "resource": serde_json::Value::from("https://tools.example.com/mcp"), "allowed": serde_json::Value::Array(vec![serde_json::Value::from("https://app.example.com:443")]), "host": serde_json::Value::from("tools.example.com"), "origin": serde_json::Value::from("https://app.example.com"), "status": serde_json::Value::from(204) }), serde_json::json!({ "resource": serde_json::Value::from("https://tools.example.com/mcp"), "allowed": serde_json::Value::Array(vec![serde_json::Value::from("http://app.example.com")]), "host": serde_json::Value::from("tools.example.com"), "origin": serde_json::Value::from("http://app.example.com:80"), "status": serde_json::Value::from(204) }), serde_json::json!({ "resource": serde_json::Value::from("https://tools.example.com/mcp"), "allowed": serde_json::Value::Array(vec![serde_json::Value::from("https://app.example.com:8443")]), "host": serde_json::Value::from("tools.example.com"), "origin": serde_json::Value::from("https://app.example.com"), "status": serde_json::Value::from(403) }), serde_json::json!({ "resource": serde_json::Value::from("https://tools.example.com:443/mcp"), "allowed": serde_json::Value::Array(vec![]), "host": serde_json::Value::from("other.example.com"), "origin": serde_json::Value::from("https://tools.example.com"), "status": serde_json::Value::from(421) })]) })
}

mod url_mode {
    use super::*;

    fn params(meta: Value) -> serde_json::Map<String, Value> {
        let mut map = serde_json::Map::new();
        map.insert("_meta".into(), meta);
        map
    }

    #[test]
    fn a_client_that_opens_links_is_marked() {
        let meta =
            json!({"io.modelcontextprotocol/clientCapabilities": {"elicitation": {"url": {}}}});
        assert!(url_mode(&params(meta)));
    }

    #[test]
    fn a_client_without_url_mode_is_not_marked() {
        let meta =
            json!({"io.modelcontextprotocol/clientCapabilities": {"elicitation": {"form": {}}}});
        assert!(!url_mode(&params(meta)));
        assert!(!url_mode(&serde_json::Map::new()));
    }
}
