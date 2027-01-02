//! The hoop that loads and renews the session of a Salvo request, for the routes that no guard
//! protects. It is the session middleware of the library, so a route sees the same session as a
//! `tower` service does.

use crate::auth::ZitadelAuth;
use salvo::http::StatusCode;
use salvo::{Depot, FlowCtrl, Handler, Request, Response, async_trait};

use super::require::{refuse, write};
use crate::adapter::{self, Opened};
use crate::failure::ZitadelAuthError;
use crate::middleware::ZitadelSessionMiddleware;

/// Loads and renews the session before the handlers of the router run, and writes the session
/// cookies on their answer. Put it with `.hoop(...)` on a router.
///
/// A handler reads the session from the request with `req.extensions().get::<ZitadelUserSession>()`,
/// which is `None` when the request has no session. A route that needs a session must also have a
/// guard, because this hoop does not refuse a request without one.
#[derive(Clone)]
pub struct ZitadelSalvoSession {
    middleware: ZitadelSessionMiddleware,
}

impl ZitadelSalvoSession {
    /// Uses the sessions of the application.
    ///
    /// # Errors
    /// `config_invalid` without `web_login` in the settings.
    pub fn new(auth: &ZitadelAuth) -> Result<Self, ZitadelAuthError> {
        Ok(Self {
            middleware: auth.session_middleware()?,
        })
    }
}

#[async_trait]
impl Handler for ZitadelSalvoSession {
    async fn handle(
        &self,
        req: &mut Request,
        depot: &mut Depot,
        res: &mut Response,
        ctrl: &mut FlowCtrl,
    ) {
        let Some(mut parts) = adapter::parts(
            req.method().clone(),
            req.uri(),
            req.headers().clone(),
            req.remote_addr().clone().into_std(),
        ) else {
            return refuse(res, ctrl, StatusCode::BAD_REQUEST);
        };
        adapter::sync(req.extensions(), &mut parts.extensions);
        match adapter::open_session(&self.middleware, parts).await {
            Opened::Answer(answer) => {
                write(res, answer);
                ctrl.skip_rest();
            }
            Opened::Proceed {
                extensions,
                cookies,
            } => {
                adapter::sync(&extensions, req.extensions_mut());
                ctrl.call_next(req, depot, res).await;
                adapter::merge(res.headers_mut(), &cookies);
            }
        }
    }
}

#[cfg(test)]
#[path = "session_test.rs"]
mod tests;
