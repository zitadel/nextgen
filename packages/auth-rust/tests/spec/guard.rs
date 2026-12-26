use axum::Router;
use axum::http::StatusCode;
use axum::routing::get;
use zitadel_auth::dialect::ZitadelPrincipalKind;
use zitadel_auth::guard::ZitadelGuardExt as _;
use zitadel_auth::resource::ZitadelProtectedResource;

use crate::fixture::{API, app};

async fn no_content() -> StatusCode {
    StatusCode::NO_CONTENT
}

#[tokio::test]
async fn an_api_accepts_the_token_of_the_login() {
    let mut app = app("zitadel").await;
    let api = || app.auth.resource(API.parse().unwrap());
    let protected = |resource: ZitadelProtectedResource| {
        get(no_content).route_layer(resource.guard().into_layer())
    };
    let routes = Router::new()
        .route("/orders", app.guarded())
        .route("/local", protected(api()))
        // The mock answers introspection without the claims of the login, so its user counts
        // as a service there.
        .route(
            "/introspection",
            protected(
                api()
                    .verifier(app.auth.remote_verifier())
                    .callers([ZitadelPrincipalKind::Service]),
            ),
        )
        .route("/role", protected(api().roles(["admin".parse().unwrap()])))
        .route(
            "/missing-role",
            protected(api().roles(["owner".parse().unwrap()])),
        );
    app.serve(routes);
    let token = app.get("/orders").await.headers()["x-token"]
        .to_str()
        .unwrap()
        .to_owned();
    let broken = format!("{token}x");
    for (path, token, status) in [
        ("/local", Some(&token), 204),
        ("/introspection", Some(&token), 204),
        ("/role", Some(&token), 204),
        ("/missing-role", Some(&token), 403),
        ("/local", Some(&broken), 401),
        ("/local", None, 401),
    ] {
        let mut request = reqwest::Client::new().get(format!("{}{path}", app.url));
        if let Some(token) = token {
            request = request.bearer_auth(token);
        }
        let response = request.send().await.unwrap();
        assert_eq!(response.status(), status, "{path} {:?}", response.headers());
    }
}
