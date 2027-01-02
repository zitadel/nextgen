//! An application with the web login of the library, for the tests of the adapters.

use crate::auth::ZitadelAuth;
use crate::testkit::ZitadelFixedClock;

/// An application with the web login of the library, whose sessions and login routes the adapter
/// tests use. The clock is the one of the test.
pub(crate) fn web_auth(clock: &ZitadelFixedClock) -> ZitadelAuth {
    use std::time::Duration;

    use crate::config::{ZitadelAuthConfig, ZitadelLifetime, ZitadelWebLogin};
    use crate::credential::ZitadelSecret;
    use crate::testkit::ZitadelFakeIssuer;

    let web = ZitadelWebLogin::new(
        "https://app.test/auth/callback",
        [ZitadelSecret::new("s".repeat(32))],
        ZitadelLifetime::idle(Duration::from_secs(3600)),
    )
    .expect("a web login");
    let config = ZitadelAuthConfig::new(
        ZitadelFakeIssuer::ISSUER.parse().expect("an issuer"),
        "client".parse().expect("a client"),
    )
    .web_login(web);
    ZitadelAuth::builder(config)
        .http_client(ZitadelFakeIssuer::new(clock.clone()))
        .clock(clock.clone())
        .build()
        .expect("an application")
}
