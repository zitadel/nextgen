#![doc = include_str!("README.md")]

mod extract;

pub use extract::{ZitadelAxumPrincipal, ZitadelAxumUserSession};

/// Compiles the snippets of `SKILL.md`.
#[cfg(doctest)]
#[doc = include_str!("SKILL.md")]
struct Skill;
