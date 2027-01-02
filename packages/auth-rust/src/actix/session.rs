use std::future::ready;
use std::rc::Rc;

use actix_web::HttpMessage;
use actix_web::body::{EitherBody, MessageBody};
use actix_web::dev::{Service, ServiceRequest, ServiceResponse, Transform, forward_ready};

use super::request::{Approved, Checked, LocalFuture, SessionUser, parts};
use super::response::{response, set_cookies, set_own_cookies};
use crate::auth::ZitadelAuth;
use crate::dialect::ZitadelPrincipal;
use crate::failure::ZitadelAuthError;
use crate::guard::{ZitadelProceed, ZitadelRefuse};
use crate::session::{ZitadelSessions, ZitadelUserSession};

/// Loads and renews the session before the handler runs.
#[derive(Clone)]
pub struct ZitadelActixSession {
    auth: ZitadelAuth,
}

impl ZitadelActixSession {
    /// Uses the sessions of the application.
    pub fn new(auth: ZitadelAuth) -> Self {
        Self { auth }
    }
}

impl<S, B> Transform<S, ServiceRequest> for ZitadelActixSession
where
    S: Service<ServiceRequest, Response = ServiceResponse<B>, Error = actix_web::Error> + 'static,
    B: MessageBody + 'static,
{
    type Response = ServiceResponse<EitherBody<B>>;
    type Error = actix_web::Error;
    type Transform = ZitadelActixSessionService<S>;
    type InitError = ();
    type Future = std::future::Ready<Result<Self::Transform, ()>>;

    fn new_transform(&self, service: S) -> Self::Future {
        ready(Ok(ZitadelActixSessionService {
            auth: self.auth.clone(),
            service: Rc::new(service),
        }))
    }
}

#[doc(hidden)]
pub struct ZitadelActixSessionService<S> {
    auth: ZitadelAuth,
    service: Rc<S>,
}

impl<S, B> Service<ServiceRequest> for ZitadelActixSessionService<S>
where
    S: Service<ServiceRequest, Response = ServiceResponse<B>, Error = actix_web::Error> + 'static,
    B: MessageBody + 'static,
{
    type Response = ServiceResponse<EitherBody<B>>;
    type Error = actix_web::Error;
    type Future = LocalFuture<Result<Self::Response, Self::Error>>;

    forward_ready!(service);

    fn call(&self, request: ServiceRequest) -> Self::Future {
        let auth = self.auth.clone();
        let service = Rc::clone(&self.service);
        Box::pin(async move {
            let Some(read) = parts(request.request()) else {
                return Ok(request
                    .into_response(actix_web::HttpResponse::BadRequest().finish())
                    .map_into_right_body());
            };
            let found = match auth.sessions() {
                // The routes of the library need no session.
                Ok(sessions) if sessions.is_route(request.path()) => Ok((None, Vec::new())),
                Ok(sessions) => {
                    let found = sessions.fresh(&read).await;
                    let outcome = Checked(found.as_ref().err().cloned(), sessions.clone());
                    request.extensions_mut().insert(outcome);
                    found
                }
                Err(error) => Err(error),
            };
            let own = crate::guard::owner_of(auth.dialect().as_ref());
            let elsewhere = request
                .extensions()
                .get::<Approved>()
                .is_some_and(|a| a.1.is_some_and(|o| o != own));
            if elsewhere {
                request.extensions_mut().remove::<ZitadelPrincipal>();
                request.extensions_mut().remove::<ZitadelUserSession>();
            }
            let hosted = auth.sessions().is_ok_and(ZitadelSessions::is_hosted);
            let cookies = match found {
                Ok((Some(renewed), _)) => {
                    let token = renewed.session.access_token();
                    let found = token
                        .as_ref()
                        .ok()
                        .and_then(|_| renewed.session.principal(auth.dialect().as_ref()).ok());
                    let mut checked = ZitadelProceed::default();
                    checked.principal.clone_from(&found);
                    checked.session = Some(renewed.session.clone());
                    let another = {
                        let extensions = request.extensions();
                        match extensions.get::<Approved>() {
                            Some(earlier) => checked.another_caller(&earlier.0),
                            None => extensions
                                .get::<SessionUser>()
                                .and_then(|user| checked.another_user(&user.0)),
                        }
                    };
                    // In the minute after expiry another server can still be renewing.
                    let refused = if matches!(token, Err(ZitadelAuthError::TryAgain)) {
                        token.err().map(ZitadelRefuse::from)
                    } else {
                        another
                    };
                    if let Some(refuse) = refused {
                        let mut answer = response(refuse.into_response()).await;
                        set_cookies(answer.headers_mut(), &renewed.cookies);
                        return Ok(request.into_response(answer).map_into_right_body());
                    }
                    if let Some(principal) = found {
                        if request.extensions().get::<Approved>().is_none() {
                            let approved = Approved(principal.clone(), Some(own));
                            request.extensions_mut().insert(approved);
                        }
                        request.extensions_mut().insert(principal);
                    } else if request.extensions().get::<Approved>().is_none()
                        && request.extensions().get::<SessionUser>().is_none()
                    {
                        let user = SessionUser(renewed.session.user_id.clone());
                        request.extensions_mut().insert(user);
                    }
                    request.extensions_mut().insert(renewed.session);
                    renewed.cookies
                }
                // The session has ended: the guard sends the user to the login.
                Ok((None, cleared)) => cleared,
                Err(ZitadelAuthError::RenewalRefused) => Vec::new(),
                // A public page still renders. A guard answers 503.
                Err(ZitadelAuthError::ServerUnavailable { .. }) if hosted => Vec::new(),
                Err(error) => {
                    let answer = response(ZitadelRefuse::from(error).into_response()).await;
                    return Ok(request.into_response(answer).map_into_right_body());
                }
            };
            let mut answer = service.call(request).await?;
            set_own_cookies(&mut answer, cookies);
            Ok(answer.map_into_left_body())
        })
    }
}
