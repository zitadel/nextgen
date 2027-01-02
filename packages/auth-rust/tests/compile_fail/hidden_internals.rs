//! The parts that only the library uses.

use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::login::{ZitadelAttemptCookie, ZitadelLoginAttempt};
use zitadel_auth::logout::ZitadelBackChannelReceiver;

fn services(auth: &ZitadelAuth) {
    let _ = auth.services();
    let _ = auth.parts();
}

fn hosted(session: &zitadel_auth::session::ZitadelHostedSession) {
    let _ = session.cookie_name();
}

fn foreign_errors(error: std::io::Error) -> zitadel_auth::failure::ZitadelAuthError {
    let _ = zitadel_auth::failure::ZitadelAuthError::from(
        "x".parse::<url::Url>().unwrap_err(),
    );
    error.into()
}

fn main() {}
