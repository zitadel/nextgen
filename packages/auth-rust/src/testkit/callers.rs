//! Guards for the tests of the framework adapters: a caller that a header names, and the role and
//! scope guards that a route asks for.

use std::sync::Arc;

use crate::dialect::ZitadelV4Dialect;
use crate::failure::ZitadelAuthError;
use crate::guard::{
    ZitadelGuard, ZitadelGuardRequest, ZitadelGuardResult, ZitadelPermissionGuard, ZitadelProceed,
    from_fn,
};
use crate::identifier::{ZitadelRole, ZitadelScope};
use crate::permission::{Deciders, ZitadelSubject};
use crate::session::ZitadelUserSession;
use crate::testkit::ZitadelFakeUser;

/// The caller that the `x-user` header names. `admin` holds the role `admin` and the scope
/// `orders:read`, `reader` holds only the role `reader`, and a request without the header is
/// anonymous.
pub(crate) fn named_caller() -> impl ZitadelGuard {
    from_fn(|request: ZitadelGuardRequest| async move {
        let name = request
            .parts
            .headers
            .get("x-user")
            .and_then(|v| v.to_str().ok())
            .unwrap_or_default()
            .to_owned();
        let user = match name.as_str() {
            "admin" => ZitadelFakeUser::new("ada")
                .team("acme")
                .role("admin", "acme")
                .scope("orders:read"),
            "reader" => ZitadelFakeUser::new("ada")
                .team("acme")
                .role("reader", "acme"),
            _ => return ZitadelGuardResult::refuse(ZitadelAuthError::login_required(None)),
        };
        let mut held = http::Extensions::new();
        user.attach(&mut held);
        match held
            .remove::<ZitadelUserSession>()
            .map(|session| session.principal(&ZitadelV4Dialect))
        {
            Some(Ok(principal)) => ZitadelGuardResult::Proceed(ZitadelProceed {
                principal: Some(principal),
                ..Default::default()
            }),
            _ => ZitadelGuardResult::refuse(ZitadelAuthError::login_required(None)),
        }
    })
}

/// A role that the caller must hold in its team.
pub(crate) fn role_guard(role: &str) -> ZitadelPermissionGuard {
    ZitadelPermissionGuard::new(
        ZitadelSubject::from(ZitadelRole::new(role)),
        Deciders { actions: None },
        Arc::new(ZitadelV4Dialect),
    )
    .expect("a role guard")
}

/// A scope that the token of the caller must carry.
pub(crate) fn scope_guard(scope: &str) -> ZitadelPermissionGuard {
    ZitadelPermissionGuard::new(
        ZitadelSubject::from(ZitadelScope::new(scope)),
        Deciders { actions: None },
        Arc::new(ZitadelV4Dialect),
    )
    .expect("a scope guard")
}
