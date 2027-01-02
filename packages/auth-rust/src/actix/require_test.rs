use super::*;
use crate::actix::ZitadelActixPrincipal;
use crate::dialect::{ZitadelDialect as _, ZitadelV5Dialect};
use crate::guard::{ZitadelGuardRequest, ZitadelRejectGuard};
use actix_web::{App, test, web};
use std::sync::Arc;

async fn handler(_: ZitadelActixPrincipal) -> &'static str {
    "ok"
}

#[actix_web::test]
async fn a_guard_and_a_missing_caller_refuse() {
    let app = test::init_service(
        App::new()
            .service(
                web::resource("/closed")
                    .wrap(ZitadelActixRequire::new(ZitadelRejectGuard::new(Arc::new(
                        ZitadelV5Dialect,
                    ))))
                    .to(handler),
            )
            .service(web::resource("/open").to(handler)),
    )
    .await;
    for (path, status) in [("/closed", 401), ("/open", 401)] {
        let request = test::TestRequest::get().uri(path).to_request();
        let answer = test::call_service(&app, request).await;
        assert_eq!(answer.status().as_u16(), status, "{path}");
        assert_eq!(test::read_body(answer).await, "", "{path}");
    }
}

/// A guard that finds this caller.
struct Finds(&'static str);

/// Written out as `async_trait` writes it, which this crate does not depend on.
impl ZitadelGuard for Finds {
    fn decide<'life, 'call>(
        &'life self,
        _: ZitadelGuardRequest,
    ) -> std::pin::Pin<Box<dyn Future<Output = ZitadelGuardResult> + Send + 'call>>
    where
        'life: 'call,
        Self: 'call,
    {
        Box::pin(ready(self.result()))
    }
}

impl Finds {
    fn result(&self) -> ZitadelGuardResult {
        let claims = serde_json::json!({"sub": self.0, "sid": "s"});
        let claims = claims.as_object().cloned().unwrap_or_default();
        match ZitadelV5Dialect.principal(&claims.into()) {
            Ok(principal) => ZitadelGuardResult::Proceed(ZitadelProceed {
                principal: Some(principal),
                ..Default::default()
            }),
            Err(error) => ZitadelGuardResult::Refuse(error.into()),
        }
    }
}

#[actix_web::test]
async fn refuses_stacked_guards_that_find_different_callers() {
    let app = test::init_service(
        App::new().service(
            web::resource("/both")
                .wrap(ZitadelActixRequire::new(Finds("ada")))
                .wrap(ZitadelActixRequire::new(Finds("bob")))
                .to(handler),
        ),
    )
    .await;

    let request = test::TestRequest::get().uri("/both").to_request();
    let answer = test::call_service(&app, request).await;

    assert_eq!(answer.status().as_u16(), 403);
}
