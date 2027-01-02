use super::*;
use actix_web::{App, test, web};

async fn handler(_: ZitadelActixPrincipal) -> &'static str {
    "ok"
}

#[actix_web::test]
async fn a_fake_user_or_service_reaches_the_handler() {
    let app = test::init_service(App::new().service(web::resource("/open").to(handler))).await;
    let user = crate::testkit::ZitadelFakeUser::new("robot").as_service();
    let request =
        crate::actix::test::fake_user(test::TestRequest::get().uri("/open").to_request(), &user);
    assert_eq!(
        test::call_service(&app, request).await.status().as_u16(),
        200
    );
}
