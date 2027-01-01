use rocket::fairing::{Fairing, Info, Kind};
use rocket::{Build, Request, Response, Rocket};

use super::handler::attach;
use super::principal::Pending;

/// Marks the Rocket instance that has the fairing. A protected route answers `500` without it.
pub(crate) struct Attached;

/// Writes the headers and cookies of the guards of a request on its answer, also on the answer
/// of a catcher, so a failing route still renews the session cookie.
pub struct ZitadelRocketFairing;

#[rocket::async_trait]
impl Fairing for ZitadelRocketFairing {
    fn info(&self) -> Info {
        Info {
            name: "Zitadel guard headers",
            kind: Kind::Ignite | Kind::Response,
        }
    }

    async fn on_ignite(&self, rocket: Rocket<Build>) -> rocket::fairing::Result {
        Ok(rocket.manage(Attached))
    }

    async fn on_response<'r>(&self, request: &'r Request<'_>, response: &mut Response<'r>) {
        let pending = request.local_cache(Pending::default);
        if let Some(headers) = pending.for_status(response.status()) {
            attach(response, &headers);
        }
    }
}

#[cfg(test)]
#[path = "fairing_test.rs"]
mod tests;
