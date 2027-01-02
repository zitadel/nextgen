use salvo::http::StatusCode;
use salvo::test::TestClient;
use salvo::{Depot, Router, Service, handler};

use super::*;

#[handler]
fn who(depot: &mut Depot) -> Result<String, StatusError> {
    let caller = depot.zitadel_principal()?;
    Ok(caller.principal().id().to_string())
}

#[tokio::test]
async fn a_handler_without_the_hoop_is_answered_401() {
    let service = Service::new(Router::with_path("who").goal(who));

    let answer = TestClient::get("http://127.0.0.1/who").send(&service).await;

    assert_eq!(answer.status_code, Some(StatusCode::UNAUTHORIZED));
}
