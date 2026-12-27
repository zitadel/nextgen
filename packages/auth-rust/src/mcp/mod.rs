//! Protects an MCP server made with `rmcp`, and logs in to MCP servers.
//!
//! The rules of a tool or a prompt sit in its `_meta` under [`ZitadelAccess::KEY`]. The
//! [`ZitadelMcpGate`] reads them and checks every call. [`ZitadelMcpClient`] is the other side.

mod card;
mod client;
mod coaz;
mod filter;
mod gate;
mod message;
mod question;
mod registration;
mod rule;
mod store;

pub use card::ZitadelServerCard;
pub use client::{ZitadelMcpClient, ZitadelMcpClientError, ZitadelMcpTransportClient};
pub use coaz::{ZitadelCoazEvaluation, ZitadelCoazEvaluator, ZitadelCoazResource, coaz};
pub use gate::{
    ZitadelMcpDocument, ZitadelMcpGate, ZitadelMcpGateBuilder, ZitadelMcpGateService,
    ZitadelMcpServer,
};
#[cfg(fuzzing)]
pub use message::fuzz_json_rpc;
pub use question::{ZitadelUrlAnswer, ZitadelUrlQuestion, ZitadelUrlQuestionState};
pub use registration::{
    ZitadelClientDocument, ZitadelClientInfo, ZitadelFixedRegistration, ZitadelRegisteredClient,
    ZitadelRegistration,
};
pub use rule::{
    ZitadelAccess, ZitadelLoginRule, ZitadelProof, ZitadelTeamRule, caller, meta, rule,
};
pub use store::{ZitadelMemoryTokenStore, ZitadelTokenStore};
