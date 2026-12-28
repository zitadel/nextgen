//! Protects an MCP server made with `rmcp`. The policy of a tool, a prompt or a resource sits in
//! its `_meta` under [`ZitadelPolicy::KEY`], and [`ZitadelMcpEndpoint`] reads it and checks every
//! call. The module `client` is the other side.

mod card;
mod coaz;
pub(crate) mod endpoint;
mod filter;
mod message;
mod policy;
mod question;

pub use card::ZitadelServerCard;
pub use coaz::{ZitadelCoazEvaluation, ZitadelCoazEvaluator, ZitadelCoazResource, coaz};
pub use endpoint::{
    ZitadelMcpDocument, ZitadelMcpEndpoint, ZitadelMcpEndpointBuilder, ZitadelMcpEndpointService,
    ZitadelMcpServer, mcp,
};
#[cfg(fuzzing)]
pub use message::fuzz_json_rpc;
pub use policy::{
    ZitadelLoginRule, ZitadelPolicy, ZitadelProof, ZitadelTeamRule, arg, caller, create, roles,
    scopes,
};
pub use question::{
    ZitadelConsentPrompt, ZitadelUrlAnswer, ZitadelUrlQuestion, ZitadelUrlQuestionState,
};
