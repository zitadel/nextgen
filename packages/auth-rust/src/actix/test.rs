use actix_web::HttpMessage;

use crate::testkit::ZitadelFakeUser;

/// Makes a test request the request of this user or service, without a login.
///
/// Use it on `TestRequest::to_request()`.
pub fn fake_user<R: HttpMessage>(request: R, user: &ZitadelFakeUser) -> R {
    let mut held = http::Extensions::new();
    user.attach(&mut held);
    if let Some(session) = held.remove::<crate::session::ZitadelUserSession>() {
        request.extensions_mut().insert(session);
    }
    if let Some(principal) = held.remove::<crate::dialect::ZitadelPrincipal>() {
        request.extensions_mut().insert(principal);
    }
    request
}
