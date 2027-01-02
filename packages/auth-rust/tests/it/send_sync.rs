//! The types that an application shares between threads.

use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::guard::{ZitadelGuard, ZitadelLoginGuard, ZitadelRejectGuard};
use zitadel_auth::login::{ZitadelLogin, ZitadelLoginStartOptions};
use zitadel_auth::logout::ZitadelLogout;
use zitadel_auth::middleware::{ZitadelRouteHandler, ZitadelSessionMiddleware};
use zitadel_auth::resource::ZitadelProtectedResource;
use zitadel_auth::session::{ZitadelSessions, ZitadelUserSession};
use zitadel_auth::token::{ZitadelServiceTokenSource, ZitadelTokens};
use zitadel_auth::webhook::ZitadelWebhookVerifier;

fn shared<T: Send + Sync + 'static + ?Sized>() {}
fn future<F: Future + Send>(_: F) {}

#[test]
fn the_shared_types_are_send_and_sync() {
    shared::<ZitadelAuth>();
    shared::<ZitadelLogin>();
    shared::<ZitadelLogout>();
    shared::<ZitadelSessions>();
    shared::<ZitadelUserSession>();
    shared::<ZitadelTokens>();
    shared::<ZitadelServiceTokenSource>();
    shared::<ZitadelProtectedResource>();
    shared::<ZitadelRouteHandler>();
    shared::<ZitadelSessionMiddleware>();
    shared::<ZitadelLoginGuard>();
    shared::<ZitadelRejectGuard>();
    shared::<ZitadelWebhookVerifier>();
    shared::<dyn ZitadelGuard>();
}

#[test]
fn the_futures_of_the_library_can_move_between_threads() {
    let build = |auth: &ZitadelAuth, session: &ZitadelUserSession| {
        future(auth.ready());
        future(auth.login().start(ZitadelLoginStartOptions::new()));
        let api = "https://api.example.com".parse().unwrap();
        future(auth.tokens().access_token_for(session, &api));
    };
    let _ = build;
}
