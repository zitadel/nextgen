use std::future::ready;
use std::rc::Rc;
use std::sync::Arc;

use actix_web::body::{EitherBody, MessageBody};
use actix_web::dev::{Service, ServiceRequest, ServiceResponse, Transform, forward_ready};
use actix_web::error::PayloadError;
use actix_web::{FromRequest, HttpMessage, web};

use super::error::refused;
use super::request::{Approved, BoxedPayloadStream, GuardOwner, LocalFuture, SessionUser, parts};
use super::response::{append, response, secure_headers, set_own_cookies};
use crate::dialect::ZitadelPrincipal;
use crate::guard::{ZitadelGuard, ZitadelGuardRequest, ZitadelGuardResult, ZitadelProceed};
use crate::session::ZitadelUserSession;

/// Puts a guard in front of a resource.
#[derive(Clone)]
pub struct ZitadelActixRequire {
    guard: Arc<dyn ZitadelGuard>,
}

impl ZitadelActixRequire {
    /// Every request must pass the guard.
    pub fn new(guard: impl ZitadelGuard + 'static) -> Self {
        Self {
            guard: Arc::new(guard),
        }
    }
}

impl<S, B> Transform<S, ServiceRequest> for ZitadelActixRequire
where
    S: Service<ServiceRequest, Response = ServiceResponse<B>, Error = actix_web::Error> + 'static,
    B: MessageBody + 'static,
{
    type Response = ServiceResponse<EitherBody<B>>;
    type Error = actix_web::Error;
    type Transform = ZitadelActixRequireService<S>;
    type InitError = ();
    type Future = std::future::Ready<Result<Self::Transform, ()>>;

    fn new_transform(&self, service: S) -> Self::Future {
        ready(Ok(ZitadelActixRequireService {
            guard: Arc::clone(&self.guard),
            service: Rc::new(service),
        }))
    }
}

#[doc(hidden)]
pub struct ZitadelActixRequireService<S> {
    guard: Arc<dyn ZitadelGuard>,
    service: Rc<S>,
}

impl<S, B> Service<ServiceRequest> for ZitadelActixRequireService<S>
where
    S: Service<ServiceRequest, Response = ServiceResponse<B>, Error = actix_web::Error> + 'static,
    B: MessageBody + 'static,
{
    type Response = ServiceResponse<EitherBody<B>>;
    type Error = actix_web::Error;
    type Future = LocalFuture<Result<Self::Response, Self::Error>>;

    forward_ready!(service);

    fn call(&self, mut request: ServiceRequest) -> Self::Future {
        let guard = Arc::clone(&self.guard);
        let service = Rc::clone(&self.service);
        Box::pin(async move {
            let owner = guard.owner();
            let Some(parts) = parts(request.request()) else {
                return Ok(request
                    .into_response(actix_web::HttpResponse::BadRequest().finish())
                    .map_into_right_body());
            };
            let mut seen = ZitadelGuardRequest::new(parts);
            // A caller that a guard of another instance let on is no input of this guard.
            if request
                .request()
                .extensions()
                .get::<GuardOwner>()
                .is_some_and(|found| found.0 != owner)
            {
                seen.parts.extensions.remove::<ZitadelPrincipal>();
                seen.parts.extensions.remove::<ZitadelUserSession>();
            }
            let limit = guard.body_limit();
            if limit > 0 {
                let mut payload = request.take_payload();
                let body = web::Payload::from_request(request.request(), &mut payload)
                    .await?
                    .to_bytes_limited(limit)
                    .await
                    .map_err(actix_web::error::ErrorPayloadTooLarge)??;
                seen.body = Some(body.clone());
                // The handler reads the body again.
                let again = futures_util::stream::once(ready(Ok::<_, PayloadError>(body)));
                let again: BoxedPayloadStream = Box::pin(again);
                request.set_payload(again.into());
            }
            // Cookies of a guard travel over `https` only, except to the own machine.
            let asked = seen.parts.clone();
            let secure = |cookies: Vec<http::HeaderValue>| {
                cookies
                    .into_iter()
                    .map(|c| ZitadelProceed::secure_cookie(&asked, c))
                    .collect::<Vec<_>>()
            };
            match guard.decide(seen).await {
                ZitadelGuardResult::Proceed(proceed) => {
                    // Guards that run after each other are one chain, so they approve one caller.
                    let another = {
                        let extensions = request.extensions();
                        match extensions.get::<Approved>() {
                            Some(earlier) => proceed.another_caller(&earlier.0),
                            None => extensions
                                .get::<SessionUser>()
                                .and_then(|user| proceed.another_user(&user.0)),
                        }
                    };
                    if let Some(refuse) = another {
                        let mut answer = refuse.into_response();
                        secure_headers(&secure, answer.headers_mut());
                        return Ok(request
                            .error_response(refused(answer).await)
                            .map_into_right_body());
                    }
                    request.extensions_mut().insert(GuardOwner(owner));
                    // A caller of a token is not the user of a session cookie.
                    if proceed.principal.is_some() && proceed.session.is_none() {
                        request.extensions_mut().remove::<ZitadelUserSession>();
                    }
                    if let Some(principal) = proceed.principal {
                        let first = request.extensions().get::<Approved>().and_then(|a| a.1);
                        request
                            .extensions_mut()
                            .insert(Approved(principal.clone(), first.or(owner)));
                        request.extensions_mut().insert(principal);
                    }
                    if let Some(session) = proceed.session {
                        request.extensions_mut().insert(session);
                    }
                    let answer = service.call(request).await?;
                    Ok(answered(answer, &proceed.headers, secure(proceed.cookies)))
                }
                ZitadelGuardResult::Redirect(mut redirect) => {
                    redirect.cookies = secure(redirect.cookies);
                    let answer = response(redirect.found()).await;
                    Ok(request.into_response(answer).map_into_right_body())
                }
                ZitadelGuardResult::Refuse(refuse) => {
                    let mut answer = refuse.into_response();
                    secure_headers(&secure, answer.headers_mut());
                    Ok(request
                        .error_response(refused(answer).await)
                        .map_into_right_body())
                }
            }
        })
    }
}

#[cfg(test)]
#[path = "require_test.rs"]
mod tests;

/// Answers with the answer of the handler, and sends the headers and cookies of the guard.
fn answered<B>(
    mut answer: ServiceResponse<B>,
    headers: &http::HeaderMap,
    cookies: Vec<http::HeaderValue>,
) -> ServiceResponse<EitherBody<B>> {
    append(
        answer.headers_mut(),
        headers.iter().map(|(n, v)| (n.as_str(), v.as_bytes())),
    );
    set_own_cookies(&mut answer, cookies);
    answer.map_into_left_body()
}
