use poem::http::StatusCode;
use poem::test::TestClient;
use poem::{Route, handler};

use super::*;

#[handler]
#[allow(clippy::needless_pass_by_value)]
fn who(principal: ZitadelPoemPrincipal) -> String {
    principal.principal().id().to_string()
}

#[tokio::test]
async fn the_extractor_refuses_a_request_without_a_principal_with_401() {
    let client = TestClient::new(Route::new().at("/who", who));

    let answer = client.get("/who").send().await;

    answer.assert_status(StatusCode::UNAUTHORIZED);
}
