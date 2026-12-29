//! One file for each behaviour that every Zitadel library has, against the mock login server in
//! a container. They need Docker.

mod fixture;

mod api_introspect;
mod api_local;
mod assertion_token;
mod back_channel_logout;
mod client_document;
mod cookie_renewal;
mod cookie_session;
mod dependency_injection;
mod discovery;
mod guard;
mod hosted_session;
mod http_signature;
mod issuer;
mod login;
mod logout;
mod loopback;
mod mcp_client;
mod mcp_server;
mod middleware;
mod own_transport;
mod permission;
mod problem_details;
mod refresh;
mod resource_token;
mod revoke;
mod server_refusal;
mod service_token;
mod signed_credential;
mod stored_session;
mod step_up;
mod team_login;
mod team_switch;
mod webhook;
