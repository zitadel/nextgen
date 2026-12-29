//! The outbound MCP client: it logs in to MCP servers and keeps the tokens of each one.

mod address;
mod client;
mod registration;
mod store;

pub use client::{ZitadelMcpClient, ZitadelMcpClientError, ZitadelMcpTransportClient};
pub use registration::{
    ZitadelClientDocument, ZitadelClientInfo, ZitadelFixedRegistration, ZitadelRegisteredClient,
    ZitadelRegistration,
};
pub use store::{ZitadelMemoryTokenStore, ZitadelTokenStore};
