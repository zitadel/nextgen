//! The Poem adapter: a middleware that protects a route, an extractor for the caller, the session
//! middleware, and the login routes and the MCP endpoint as Poem endpoints.

mod principal;
mod require;
mod routes;
mod session;

pub use principal::ZitadelPoemPrincipal;
pub use require::{ZitadelPoemEndpoint, ZitadelPoemRefusal, ZitadelPoemRequire};
#[cfg(feature = "mcp-rmcp-3")]
pub use routes::ZitadelPoemMcp;
pub use routes::ZitadelPoemRoutes;
pub use session::{ZitadelPoemSession, ZitadelPoemSessionEndpoint};
