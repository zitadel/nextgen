//! A web application that logs users in with Zitadel, with `tower` and `hyper` and no web
//! framework.

use std::convert::Infallible;
use std::pin::Pin;

use http::{Request, Response, StatusCode};
use hyper::body::Incoming;
use hyper::server::conn::http1;
use hyper_util::rt::TokioIo;
use hyper_util::service::TowerToHyperService;
use tokio::net::TcpListener;
use tower::{Service, service_fn};
use tower_layer::Layer as _;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::guard::ZitadelGuardExt as _;
use zitadel_auth::port::ZitadelBody;
use zitadel_auth::session::ZitadelUserSession;

/// Serves a `tower` service with `hyper`.
async fn serve<S, B>(address: &str, service: S) -> std::io::Result<()>
where
    S: Service<Request<Incoming>, Response = Response<B>, Error = Infallible>,
    S: Clone + Send + 'static,
    S::Future: Send,
    B: hyper::body::Body + Send + 'static,
    B::Data: Send,
    B::Error: Into<Box<dyn std::error::Error + Send + Sync>>,
{
    let listener = TcpListener::bind(address).await?;
    loop {
        let (stream, _) = listener.accept().await?;
        let service = TowerToHyperService::new(service.clone());
        tokio::spawn(async move {
            let connection = http1::Builder::new().serve_connection(TokioIo::new(stream), service);
            if let Err(error) = connection.await {
                eprintln!("{error}");
            }
        });
    }
}

type Answer = Pin<Box<dyn Future<Output = Result<Response<ZitadelBody>, Infallible>> + Send>>;

fn text(status: StatusCode, text: String) -> Response<ZitadelBody> {
    let mut response = Response::new(ZitadelBody::from(hyper::body::Bytes::from(text)));
    *response.status_mut() = status;
    response
}

/// The pages behind the guard. The guard puts the session into the request.
async fn page(request: Request<ZitadelBody>) -> Result<Response<ZitadelBody>, Infallible> {
    let Some(session) = request.extensions().get::<ZitadelUserSession>() else {
        return Ok(text(StatusCode::UNAUTHORIZED, String::new()));
    };
    let body = match request.uri().path() {
        "/" => format!("Hello {}\n", session.user_id),
        // For the local try only: it shows the access token, so that you can call the API with
        // curl. Do not copy it into a real application.
        "/token" => session.access_token().map_or_else(
            |error| format!("no access token: {}\n", error.code()),
            |token| format!("{}\n", token.reveal()),
        ),
        _ => return Ok(text(StatusCode::NOT_FOUND, String::new())),
    };
    Ok(text(StatusCode::OK, body))
}

#[tokio::main]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(std::env::vars_os())?).build()?;
    let protected = auth.guards().login()?.into_layer().layer(service_fn(page));
    let routes = auth.routes()?;
    let app = auth
        .session_middleware()?
        .layer(service_fn(move |request: Request<Incoming>| {
            let (mut routes, mut protected) = (routes.clone(), protected.clone());
            // Both services are always ready.
            if request.uri().path().starts_with("/auth/") {
                Box::pin(routes.call(request)) as Answer
            } else {
                protected.call(request)
            }
        }));
    serve("127.0.0.1:3000", app).await?;
    Ok(())
}
