use rocket::http::{ContentType, Header, Status};
use rocket::local::asynchronous::Client;
use rocket::{Build, Rocket};
use serde_json::json;

use crate::policy::endpoint::tests::{Todos, world};
use crate::rocket::{mcp, metadata};

/// An endpoint that lists its tools to no anonymous caller, so every call must carry a caller.
fn hidden() -> crate::policy::endpoint::tests::World {
    world(Todos::with_tools(&json!({})), false, |b| {
        b.anonymous_listing(false)
    })
}

const CALL: &str = r#"{"jsonrpc":"2.0","id":1,"method":"tools/list"}"#;

fn app() -> Rocket<Build> {
    let world = hidden();
    let mut routes = mcp("/mcp", &world.endpoint, &world.service);
    routes.push(metadata(
        "/.well-known/oauth-protected-resource/mcp",
        &world.endpoint,
        &world.endpoint.metadata(),
    ));
    rocket::build().mount("/", routes)
}

#[test]
fn an_anonymous_call_is_refused_with_the_challenge_of_the_endpoint() {
    rocket::async_test(async {
        let client = Client::untracked(app()).await.expect("a client");

        let answer = client
            .post("/mcp")
            .header(Header::new("host", "mcp.test"))
            .header(ContentType::JSON)
            .header(Header::new("accept", "application/json, text/event-stream"))
            .body(CALL)
            .dispatch()
            .await;

        assert_eq!(answer.status(), Status::Unauthorized);
        assert!(answer.headers().contains("www-authenticate"));
    });
}

#[test]
fn the_metadata_document_is_served_under_its_own_path() {
    rocket::async_test(async {
        let client = Client::untracked(app()).await.expect("a client");

        let answer = client
            .get("/.well-known/oauth-protected-resource/mcp")
            .dispatch()
            .await;

        assert_eq!(answer.status(), Status::Ok);
        assert!(
            answer
                .into_string()
                .await
                .unwrap_or_default()
                .contains("resource")
        );
    });
}
