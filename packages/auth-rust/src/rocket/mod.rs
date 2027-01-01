//! The Rocket adapter: routes that a guard protects, and a request guard for the caller.

mod fairing;
mod handler;
#[cfg(feature = "mcp-rmcp-3")]
mod mcp;
mod principal;

pub use fairing::ZitadelRocketFairing;
pub use handler::{ZitadelRocketRequire, ZitadelRocketSetupError};
#[cfg(feature = "mcp-rmcp-3")]
pub use mcp::{mcp, metadata};
pub use principal::ZitadelRocketPrincipal;
