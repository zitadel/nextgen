//! A to-do list as an MCP server. The login server says who calls, and the gate of the library
//! asks `OpenFGA` through `AuthZEN` what the caller can do.

use std::sync::{Arc, Mutex, PoisonError};
use std::time::Duration;

use axum::Router;
use rmcp::handler::server::tool::Extension;
use rmcp::handler::server::wrapper::Parameters;
use rmcp::transport::streamable_http_server::StreamableHttpServerConfig;
use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
use rmcp::{ServerHandler, tool, tool_handler, tool_router};
use schemars::JsonSchema;
use serde::Deserialize;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::authzen::{ZitadelAuthZenDecider, ZitadelIdEncoding};
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::mcp::{
    ZitadelAccess, ZitadelCoazEvaluation, ZitadelMcpGate, ZitadelMcpServer, caller, coaz, rule,
};

// The address is the same for the demo server of every language.
const ADDRESS: &str = "localhost:3002";
const RESOURCE: &str = "http://localhost:3002/mcp";

struct Todo {
    list: &'static str,
    id: String,
    title: String,
}

struct Store {
    next: u64,
    todos: Vec<Todo>,
}

const LISTS: [&str; 2] = ["groceries", "work"];

#[derive(Deserialize, JsonSchema)]
struct Addition {
    /// the ID of the list
    #[serde(rename = "listId")]
    list_id: String,
    /// what there is to do
    title: String,
}

#[derive(Deserialize, JsonSchema)]
struct Removal {
    /// the ID of the list
    #[serde(rename = "listId")]
    list_id: String,
    /// the ID of the to-do in that list
    #[serde(rename = "todoId")]
    todo_id: String,
}

#[derive(Clone)]
struct Todos(Arc<Mutex<Store>>);

impl Todos {
    fn new() -> Self {
        let todo = |list, id: &str, title: &str| Todo {
            list,
            id: id.to_owned(),
            title: title.to_owned(),
        };
        Self(Arc::new(Mutex::new(Store {
            next: 0,
            todos: vec![
                todo(LISTS[0], "g1", "Buy milk"),
                todo(LISTS[1], "w1", "Write the report"),
            ],
        })))
    }
}

#[tool_router]
impl Todos {
    #[tool(description = "Says who you are.")]
    #[allow(clippy::unused_self)]
    fn whoami(&self, Extension(parts): Extension<http::request::Parts>) -> String {
        caller(&parts).map_or_else(String::new, |who| who.id.to_string())
    }

    #[tool(
        description = "Lists the to-dos of all lists.",
        meta = rule(ZitadelAccess::new().scopes(["todos:read"]))
    )]
    fn list_todos(&self) -> String {
        let store = self.0.lock().unwrap_or_else(PoisonError::into_inner);
        let lines: Vec<_> = LISTS
            .iter()
            .flat_map(|list| store.todos.iter().filter(move |t| t.list == *list))
            .map(|t| format!("{} {} {}", t.list, t.id, t.title))
            .collect();
        lines.join("\n")
    }

    #[tool(
        description = "Adds a to-do. Editors of the list can do this.",
        meta = coaz(ZitadelCoazEvaluation::new("can_add_todo", "list", "$params.arguments.listId"))
    )]
    fn add_todo(&self, Parameters(new): Parameters<Addition>) -> Result<String, String> {
        let list = LISTS
            .into_iter()
            .find(|l| *l == new.list_id)
            .ok_or_else(|| format!("there is no list {}", new.list_id))?;
        let mut store = self.0.lock().unwrap_or_else(PoisonError::into_inner);
        store.next += 1;
        let id = format!("todo-{}", store.next);
        store.todos.push(Todo {
            list,
            id: id.clone(),
            title: new.title,
        });
        Ok(format!("added {id} to {list}"))
    }

    /// The gate only checked the list, so a to-do of another list must not be found.
    #[tool(
        description = "Deletes a to-do. Owners of the list can do this.",
        meta = coaz(ZitadelCoazEvaluation::new("can_delete_todo", "list", "$params.arguments.listId"))
    )]
    fn delete_todo(&self, Parameters(old): Parameters<Removal>) -> Result<String, String> {
        let mut store = self.0.lock().unwrap_or_else(PoisonError::into_inner);
        let index = store
            .todos
            .iter()
            .position(|t| t.list == old.list_id && t.id == old.todo_id)
            .ok_or_else(|| format!("to-do {} is not in list {}", old.todo_id, old.list_id))?;
        store.todos.remove(index);
        Ok(format!("deleted {} from {}", old.todo_id, old.list_id))
    }
}

#[tool_handler(router = Self::tool_router(), name = "todo-demo", version = "1")]
impl ServerHandler for Todos {}

#[tokio::main]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(std::env::vars_os())?).build()?;
    // A direct call to OpenFGA needs encoded IDs.
    let decider = ZitadelAuthZenDecider::builder(&auth)
        .endpoint(std::env::var("AUTHZEN_ENDPOINT").map_err(|_| "AUTHZEN_ENDPOINT is not set")?)
        .id_encoding(ZitadelIdEncoding::OpenFga)
        .timeout(Duration::from_secs(3))
        .build()?;
    let todos = Todos::new();
    let server = move |_: &_| Ok(ZitadelMcpServer::new(todos.clone()));
    let gate = ZitadelMcpGate::builder(&auth)
        .resource_url(RESOURCE.parse()?)
        .tools(Todos::tool_router())
        .coaz(decider)
        // A client sees the tools before the login. A call still needs a token and the rules.
        .visible_to_everyone(true)
        .build()?;
    let service = gate.serve(
        server,
        Arc::new(LocalSessionManager::default()),
        StreamableHttpServerConfig::default(),
    );
    let app = Router::new()
        .route_service("/.well-known/oauth-protected-resource/mcp", gate.metadata())
        .route_service("/mcp", service);
    let listener = tokio::net::TcpListener::bind(ADDRESS).await?;
    println!("listening on {RESOURCE}");
    axum::serve(listener, app).await?;
    Ok(())
}
