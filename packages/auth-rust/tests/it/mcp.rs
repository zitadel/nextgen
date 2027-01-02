//! A client and an endpoint that talk over a real socket, with a login server in memory.

use std::sync::Arc;

use async_trait::async_trait;
use axum::Router;
use bytes::Bytes;
use rmcp::model::{
    CallToolRequestParams, CallToolResponse, CallToolResult, ContentBlock, ListToolsResult,
    PaginatedRequestParams, ServerCapabilities, ServerConfig, Tool,
};
use rmcp::service::RequestContext;
use rmcp::transport::StreamableHttpClientTransport;
use rmcp::transport::streamable_http_client::StreamableHttpClientTransportConfig;
use rmcp::transport::streamable_http_server::StreamableHttpServerConfig;
use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
use rmcp::{ErrorData, RoleServer, ServerHandler, ServiceExt as _};
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::client::ZitadelMcpClient;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::failure::ZitadelAuthError;
use zitadel_auth::policy::{ZitadelMcpEndpoint, ZitadelMcpServer, ZitadelPolicy, caller, create};
use zitadel_auth::port::{ZitadelHttpClient, ZitadelReqwestClient};
use zitadel_auth::testkit::{ZitadelFakeIssuer, ZitadelFakeUser, ZitadelFixedClock};

const CALLBACK: &str = "https://app.test/callback";

/// The login server is in memory. The MCP server is on a socket.
#[derive(Clone)]
struct Network {
    issuer: ZitadelFakeIssuer,
    real: ZitadelReqwestClient,
}

#[async_trait]
impl ZitadelHttpClient for Network {
    async fn send(
        &self,
        request: http::Request<Bytes>,
    ) -> Result<http::Response<Bytes>, ZitadelAuthError> {
        if request.uri().host() == Some("issuer.test") {
            self.issuer.send(request).await
        } else {
            self.real.send(request).await
        }
    }
}

#[derive(Clone)]
struct Todos;

impl Todos {
    fn tool(name: &'static str) -> Tool {
        let schema = serde_json::Map::from_iter([("type".to_owned(), "object".into())]);
        let mut tool = Tool::new(name, name, schema);
        if name == "delete" {
            tool.meta = Some(create(ZitadelPolicy::new().scopes(["todos:delete"])));
        }
        tool
    }
}

impl ServerHandler for Todos {
    fn get_info(&self) -> ServerConfig {
        ServerConfig::new(ServerCapabilities::builder().enable_tools().build())
    }

    fn get_tool(&self, name: &str) -> Option<Tool> {
        ["whoami", "delete"]
            .into_iter()
            .find(|n| *n == name)
            .map(Self::tool)
    }

    #[allow(clippy::unused_async_trait_impl)]
    async fn list_tools(
        &self,
        _: Option<PaginatedRequestParams>,
        _: RequestContext<RoleServer>,
    ) -> Result<ListToolsResult, ErrorData> {
        Ok(ListToolsResult::with_all_items(vec![
            Self::tool("whoami"),
            Self::tool("delete"),
        ]))
    }

    #[allow(clippy::unused_async_trait_impl)]
    async fn call_tool(
        &self,
        _: CallToolRequestParams,
        context: RequestContext<RoleServer>,
    ) -> Result<CallToolResponse, ErrorData> {
        let who = context
            .extensions
            .get::<http::request::Parts>()
            .and_then(caller)
            .map_or_else(|| "anonymous".to_owned(), |p| p.id.to_string());
        Ok(CallToolResult::success(vec![ContentBlock::text(who)]).into())
    }
}

fn answer(login: &str, issuer: &ZitadelFakeIssuer) -> http::request::Parts {
    let query = issuer.authorize(login);
    http::Request::get(format!("{CALLBACK}?{query}"))
        .body(())
        .unwrap()
        .into_parts()
        .0
}

#[tokio::test]
// One scenario over one server.
#[allow(clippy::too_many_lines)]
async fn a_client_logs_in_and_calls_a_tool_behind_the_gate() {
    let clock = ZitadelFixedClock::at(1_800_000_000);
    let issuer = ZitadelFakeIssuer::new(clock.clone());
    issuer.sign_in(ZitadelFakeUser::new("ada"));
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let address = format!("http://{}/mcp", listener.local_addr().unwrap());
    let variables = [
        ("ZITADEL_ISSUER", ZitadelFakeIssuer::ISSUER),
        ("ZITADEL_CLIENT_ID", "client"),
    ]
    .map(|(k, v)| (k.into(), v.into()));
    let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(variables).unwrap())
        .http_client(Network {
            issuer: issuer.clone(),
            real: ZitadelReqwestClient::new().unwrap(),
        })
        .allowed_private_hosts(["127.0.0.1", "issuer.test"])
        .clock(clock.clone())
        .build()
        .unwrap();
    let endpoint = ZitadelMcpEndpoint::builder(&auth)
        .resource_url(address.parse().unwrap())
        .build()
        .unwrap();
    let config = StreamableHttpServerConfig::default();
    let service = endpoint.serve(
        |_| Ok(ZitadelMcpServer::new(Todos)),
        Arc::new(LocalSessionManager::default()),
        config,
    );
    let app = Router::new()
        .route_service(
            "/.well-known/oauth-protected-resource/mcp",
            endpoint.metadata(),
        )
        .route_service("/mcp", service);
    tokio::spawn(async move { axum::serve(listener, app).await });

    let client = ZitadelMcpClient::new(&auth)
        .unwrap()
        .app_client_servers([address.trim_end_matches("/mcp")])
        .unwrap()
        .redirect_url(CALLBACK.parse().unwrap());
    let refused = client.connect(&address, "ada").await.err().unwrap();
    let ZitadelAuthError::LoginRequired {
        login_url: Some(login),
        ..
    } = refused
    else {
        panic!("{refused:?}");
    };
    let transport = client
        .finish(&answer(&login.to_string(), &issuer), "ada")
        .await
        .unwrap();
    let transport = StreamableHttpClientTransport::with_client(
        transport,
        StreamableHttpClientTransportConfig::with_uri(address.as_str()),
    );
    let session = ().serve(transport).await.unwrap();

    let result = session
        .call_tool(CallToolRequestParams::new("whoami"))
        .await
        .unwrap();
    assert!(serde_json::to_string(&result).unwrap().contains("ada"));
    // The login server never grants the scope, so the new logins end at the limit of two.
    // Each new transport sends `initialize` first, which must not reset the count.
    let mut session = session;
    for login in 1..=3 {
        let denied = session
            .call_tool(CallToolRequestParams::new("delete"))
            .await;
        let text = format!("{denied:?}");
        if login == 3 {
            assert!(text.contains("PermissionMissing"), "{text}");
            break;
        }
        assert!(text.contains("LoginRequired"), "{login}: {text}");
        let query = text
            .split_once("login_url: Some(")
            .and_then(|(_, rest)| rest.split_once('?'))
            .and_then(|(_, rest)| rest.split(')').next())
            .unwrap();
        let login_page = format!("https://issuer.test/authorize?{query}");
        let transport = client
            .finish(&answer(&login_page, &issuer), "ada")
            .await
            .unwrap();
        session = ()
            .serve(StreamableHttpClientTransport::with_client(
                transport,
                StreamableHttpClientTransportConfig::with_uri(address.as_str()),
            ))
            .await
            .unwrap();
    }

    // Another user cannot use the session of this one.
    let other = issuer
        .access_token(&ZitadelFakeUser::new("eve"), &address, 600)
        .await;
    let mine = issuer
        .access_token(&ZitadelFakeUser::new("ada"), &address, 600)
        .await;
    let web = reqwest::Client::new();
    let initialize = r#"{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}"#;
    let send = |token: &str, session: Option<&str>, body: &str| {
        let mut request = web
            .post(&address)
            .bearer_auth(token)
            .header("content-type", "application/json")
            .header("accept", "application/json, text/event-stream")
            .body(body.to_owned());
        if let Some(session) = session {
            request = request.header("mcp-session-id", session);
        }
        request.send()
    };
    let opened = send(&mine, None, initialize).await.unwrap();
    let id = opened.headers()["mcp-session-id"]
        .to_str()
        .unwrap()
        .to_owned();
    let ping = r#"{"jsonrpc":"2.0","id":2,"method":"ping"}"#;
    assert_eq!(send(&mine, Some(&id), ping).await.unwrap().status(), 200);
    assert_eq!(send(&other, Some(&id), ping).await.unwrap().status(), 404);
    for method in [reqwest::Method::GET, reqwest::Method::DELETE] {
        let answer = web
            .request(method, &address)
            .bearer_auth(&other)
            .header("accept", "text/event-stream")
            .header("mcp-session-id", &id)
            .send()
            .await
            .unwrap();
        assert_eq!(answer.status(), 404);
    }
    // Without a token the session of a user does not exist either.
    let anonymous = web
        .post(&address)
        .header("content-type", "application/json")
        .header("accept", "application/json, text/event-stream")
        .header("mcp-session-id", &id)
        .body(r#"{"jsonrpc":"2.0","method":"notifications/initialized"}"#)
        .send()
        .await
        .unwrap();
    assert!(matches!(anonymous.status().as_u16(), 401 | 404));
    let robot = client.connect_service(&address.parse().unwrap()).await;
    assert!(matches!(robot, Err(ZitadelAuthError::ConfigInvalid { .. })));
}
