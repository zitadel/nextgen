//! The hoop that puts a guard in front of a Salvo router.

use std::sync::Arc;

use bytes::Bytes;
use http::HeaderMap;
use http::header::{CONTENT_LENGTH, CONTENT_TYPE};
use http_body_util::{BodyExt, LengthLimitError, Limited};
use salvo::http::{ReqBody, StatusCode};
use salvo::{Depot, FlowCtrl, Handler, Request, Response, async_trait};

use super::ZitadelSalvoPrincipal;
use crate::adapter;
use crate::failure::ZitadelAuthError;
use crate::guard::{Decided, ZitadelGuard, ZitadelRefuse, buffered, decide_with};

/// A hoop that protects the routes under it with a guard. A refusal keeps its status and headers,
/// has no body, and stops the chain, so the handler never runs and the catchers of the application
/// write the body. A caller that the guard approves is put into the
/// depot, where [`crate::salvo::ZitadelSalvoDepotExt::zitadel_principal`] reads it.
#[derive(Clone)]
pub struct ZitadelSalvoRequire {
    guard: Arc<dyn ZitadelGuard>,
}

impl ZitadelSalvoRequire {
    /// Every route under the hoop must pass the guard. To check several rules, combine the guards
    /// into one with `ZitadelAllGuards`, or put several hoops in a row.
    pub fn new(guard: impl ZitadelGuard + 'static) -> Self {
        Self {
            guard: Arc::new(guard),
        }
    }
}

#[async_trait]
impl Handler for ZitadelSalvoRequire {
    async fn handle(
        &self,
        req: &mut Request,
        depot: &mut Depot,
        res: &mut Response,
        ctrl: &mut FlowCtrl,
    ) {
        let seen = match self.guard.body_limit() {
            0 => None,
            limit => {
                let body = match read_body(req.take_body(), limit).await {
                    Ok(body) => body,
                    Err(BodyError::TooLarge) => {
                        return refuse(res, ctrl, StatusCode::PAYLOAD_TOO_LARGE);
                    }
                    Err(BodyError::Unreadable) => {
                        return refuse(res, ctrl, StatusCode::BAD_REQUEST);
                    }
                };
                *req.body_mut() = ReqBody::from(body.clone());
                Some(body)
            }
        };

        let Some(mut parts) = adapter::parts(
            req.method().clone(),
            req.uri(),
            req.headers().clone(),
            req.remote_addr().clone().into_std(),
        ) else {
            return refuse(res, ctrl, StatusCode::BAD_REQUEST);
        };
        adapter::sync(req.extensions(), &mut parts.extensions);

        let (decided, extensions) = decide_with(self.guard.as_ref(), parts, seen).await;
        adapter::sync(&extensions, req.extensions_mut());
        match decided {
            Decided::Redirect(answer) => {
                write(res, buffered(answer).await);
                ctrl.skip_rest();
            }
            Decided::Refuse(answer) => {
                refuse_answer(res, ctrl, buffered(answer).await, &HeaderMap::new());
            }
            Decided::Proceed {
                principal: Some(principal),
                headers,
            } => {
                depot.insert_typed(ZitadelSalvoPrincipal::from(principal));
                ctrl.call_next(req, depot, res).await;
                adapter::merge(res.headers_mut(), &headers);
            }
            Decided::Proceed {
                principal: None,
                headers,
            } => {
                let refusal = ZitadelRefuse::from(ZitadelAuthError::login_required(None));
                refuse_answer(res, ctrl, buffered(refusal.into_response()).await, &headers);
            }
        }
    }
}

enum BodyError {
    TooLarge,
    Unreadable,
}

/// Reads the body up to `limit` bytes. A body over the limit is an error, and so is one that
/// cannot be read.
async fn read_body(body: ReqBody, limit: usize) -> Result<Bytes, BodyError> {
    match Limited::new(body, limit).collect().await {
        Ok(collected) => Ok(collected.to_bytes()),
        Err(error) if error.downcast_ref::<LengthLimitError>().is_some() => {
            Err(BodyError::TooLarge)
        }
        Err(_) => Err(BodyError::Unreadable),
    }
}

pub(super) fn refuse(res: &mut Response, ctrl: &mut FlowCtrl, status: StatusCode) {
    res.status_code(status);
    ctrl.skip_rest();
}

/// Writes a refusal with its status and headers, but without a body. Salvo runs its catchers for
/// an error without a body, so the application writes the answer. The headers that describe the
/// body of the refusal are dropped, and those of the chain are added.
fn refuse_answer(
    res: &mut Response,
    ctrl: &mut FlowCtrl,
    answer: http::Response<Bytes>,
    headers: &HeaderMap,
) {
    let (parts, _) = answer.into_parts();
    let mut own = parts.headers;
    own.remove(CONTENT_TYPE);
    own.remove(CONTENT_LENGTH);
    res.status_code(parts.status);
    adapter::merge(res.headers_mut(), &own);
    adapter::merge(res.headers_mut(), headers);
    ctrl.skip_rest();
}

/// Writes an answer of the guard: its status, its headers and its body.
pub(super) fn write(res: &mut Response, answer: http::Response<Bytes>) {
    let (parts, body) = answer.into_parts();
    res.status_code(parts.status);
    *res.headers_mut() = parts.headers;
    res.body(body);
}

#[cfg(test)]
#[path = "require_test.rs"]
mod tests;
