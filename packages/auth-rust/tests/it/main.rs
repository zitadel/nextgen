//! Tests against the mock login server in a container. They need Docker.

#[cfg(feature = "actix")]
mod actix;
mod common;
mod guard;
mod login;
#[cfg(all(feature = "tokio", feature = "reqwest"))]
mod loopback;
#[cfg(all(feature = "mcp", feature = "testkit", feature = "reqwest"))]
mod mcp;
mod send_sync;
