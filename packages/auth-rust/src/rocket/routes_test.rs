use rocket::http::Status;
use rocket::local::asynchronous::Client;
use rocket::{Build, Rocket};

use super::*;
use crate::testkit::ZitadelFixedClock;
use crate::testkit::web::web_auth;

fn app() -> Rocket<Build> {
    let auth = web_auth(&ZitadelFixedClock::at(1_000_000));
    let routes = routes(&auth.routes().expect("routes"));
    rocket::build().mount("/", routes)
}

#[test]
fn the_login_route_answers_under_the_base_path() {
    rocket::async_test(async {
        let client = Client::untracked(app()).await.expect("a client");

        let answer = client.get("/auth/login").dispatch().await;

        assert_eq!(answer.status(), Status::Found);
    });
}

#[test]
fn a_path_outside_the_base_is_not_one_of_the_routes() {
    rocket::async_test(async {
        let client = Client::untracked(app()).await.expect("a client");

        let answer = client.get("/login").dispatch().await;

        assert_eq!(answer.status(), Status::NotFound);
    });
}
