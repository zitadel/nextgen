//! The Rocket adapter: routes that a guard protects, and a request guard for the caller.

mod handler;
mod principal;

pub use handler::ZitadelRocketRequire;
pub use principal::ZitadelRocketPrincipal;
