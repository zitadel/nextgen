//! The Salvo adapter: a hoop that protects a router, the caller in the depot, the session hoop, and
//! the login routes and the MCP endpoint as Salvo handlers.

mod principal;
mod require;
mod routes;
mod session;

pub use principal::{ZitadelSalvoDepotExt, ZitadelSalvoPrincipal};
pub use require::ZitadelSalvoRequire;
#[cfg(feature = "mcp-rmcp-3")]
pub use routes::ZitadelSalvoMcp;
pub use routes::ZitadelSalvoRoutes;
pub use session::ZitadelSalvoSession;
