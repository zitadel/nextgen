use rocket::http::Status;
use rocket::local::asynchronous::Client;
use rocket::{Build, Rocket, get, routes};

use super::*;

#[get("/bare")]
#[allow(clippy::needless_pass_by_value)]
fn bare(caller: ZitadelRocketPrincipal) -> String {
    caller.principal().id().to_string()
}

fn rocket() -> Rocket<Build> {
    rocket::build().mount("/", routes![bare])
}

#[test]
fn a_route_without_a_guard_has_no_caller() {
    rocket::async_test(async {
        let client = Client::untracked(rocket()).await.expect("a client");

        let answer = client.get("/bare").dispatch().await;

        assert_eq!(answer.status(), Status::Unauthorized);
    });
}
