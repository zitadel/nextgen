//! The Warp adapter: a route that a guard protects. `protect` answers every outcome of the guard as
//! a reply, so a refusal never falls through to another route. `extract` rejects a refusal, so its
//! branch must end with `recover`.

mod filter;
mod forward;
#[cfg(feature = "mcp-rmcp-3")]
mod mcp;
mod routes;

pub use filter::{ZitadelWarpPrincipal, ZitadelWarpRefusal, ZitadelWarpRequire};
#[cfg(feature = "mcp-rmcp-3")]
pub use mcp::mcp;
pub use routes::routes;
