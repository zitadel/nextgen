//! The Warp adapter: a route that a guard protects. Every outcome of the guard is a reply, so a
//! refusal never falls through to another route.

mod filter;
#[cfg(feature = "mcp-rmcp-3")]
mod mcp;

pub use filter::{ZitadelWarpPrincipal, ZitadelWarpRefusal, ZitadelWarpRequire};
#[cfg(feature = "mcp-rmcp-3")]
pub use mcp::mcp;
