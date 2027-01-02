#![doc = include_str!("README.md")]

mod error;
mod principal;
mod request;
mod require;
mod response;
mod routes;
mod session;
/// Helpers for the tests of an application.
#[cfg(any(test, feature = "testkit"))]
pub mod test;

pub use error::ZitadelActixError;
pub use principal::{ZitadelActixPrincipal, ZitadelActixUserSession};
pub use require::ZitadelActixRequire;
pub use routes::ZitadelActixRoutes;
pub use session::ZitadelActixSession;

/// Compiles the snippets of `SKILL.md`.
#[cfg(doctest)]
#[doc = include_str!("SKILL.md")]
struct Skill;
