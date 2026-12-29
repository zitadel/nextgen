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
async fn accepts_the_token_of_the_login_and_refuses_others() {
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

#[tokio::test]
async fn refuses_a_service_where_only_users_may_call() {
    let mut app = app("zitadel").await;
    let users = app
        .auth
        .resource(API.parse().unwrap())
        .verifier(app.auth.remote_verifier())
        .callers([ZitadelPrincipalKind::User]);
    let routes = Router::new().route("/orders", app.guarded()).route(
        "/users",
        get(no_content).route_layer(users.guard().into_layer()),
    );
    app.serve(routes);
    let token = app.get("/orders").await.headers()["x-token"]
        .to_str()
        .unwrap()
        .to_owned();

    let response = reqwest::Client::new()
        .get(format!("{}/users", app.url))
        .bearer_auth(token)
        .send()
        .await
        .unwrap();

    assert_eq!(response.status(), 403);
}

#[tokio::test]
async fn names_the_scope_that_is_missing() {
    let mut app = app("zitadel").await;
    let scoped = app
        .auth
        .resource(API.parse().unwrap())
        .scopes(["orders:write".parse().unwrap()]);
    app.serve(Router::new().route(
        "/api",
        get(no_content).route_layer(scoped.guard().into_layer()),
    ));
    let token = app.service_token().await;

    let response = reqwest::Client::new()
        .get(format!("{}/api", app.url))
        .bearer_auth(token.reveal())
        .send()
        .await
        .unwrap();

    assert_eq!(response.status(), 403);
    assert!(
        response.headers()["www-authenticate"]
            .to_str()
            .unwrap()
            .contains(r#"scope="orders:write""#)
    );
}

#[tokio::test]
async fn starts_no_login_at_an_api_guard() {
    let mut app = app("zitadel").await;
    let api = app.auth.resource(API.parse().unwrap());
    app.serve(Router::new().route(
        "/api",
        get(no_content).route_layer(api.guard().into_layer()),
    ));

    let response = app
        .still
        .get(format!("{}/api", app.url))
        .send()
        .await
        .unwrap();

    assert_eq!(response.status(), 401);
    assert!(response.headers().get("location").is_none());
}
