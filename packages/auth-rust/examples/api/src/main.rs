//! An HTTP API that accepts Zitadel access tokens, with `tower` and `hyper` and no web
//! framework.

use std::convert::Infallible;

use http::header::CONTENT_TYPE;
use http::{HeaderValue, Request, Response, StatusCode};
use hyper::body::{Bytes, Incoming};
use hyper::server::conn::http1;
use hyper_util::rt::TokioIo;
use hyper_util::service::TowerToHyperService;
use tokio::net::TcpListener;
use tower::{Service, ServiceExt as _, service_fn};
use tower_layer::Layer as _;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::dialect::ZitadelPrincipal;
use zitadel_auth::guard::ZitadelGuardExt as _;
use zitadel_auth::identifier::{ZitadelAudience, ZitadelRole};
use zitadel_auth::port::ZitadelBody;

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

fn text(status: StatusCode, text: String) -> Response<ZitadelBody> {
    let mut response = Response::new(ZitadelBody::from(Bytes::from(text)));
    *response.status_mut() = status;
    response.headers_mut().insert(
        CONTENT_TYPE,
        HeaderValue::from_static("text/plain; charset=utf-8"),
    );
    response
}

/// The page behind the guard. The guard puts the caller into the request.
async fn orders(request: Request<ZitadelBody>) -> Result<Response<ZitadelBody>, Infallible> {
    Ok(match request.extensions().get::<ZitadelPrincipal>() {
        Some(caller) => text(StatusCode::OK, format!("Orders of {}\n", caller.id)),
        None => text(StatusCode::UNAUTHORIZED, String::new()),
    })
}

#[tokio::main]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(std::env::vars_os())?).build()?;
    let mut api = auth
        .resource("http://localhost:3001".parse()?)
        .roles(["admin".parse::<ZitadelRole>()?]);
    // The audience of the token when it is not the address of the API, for example the ID of a
    // Zitadel project.
    if let Some(audience) = std::env::var("API_AUDIENCE")
        .ok()
        .filter(|value| !value.is_empty())
    {
        api = api.audiences([audience.parse::<ZitadelAudience>()?]);
    }
    let document = api.document();
    let protected = api.guard().into_layer().layer(service_fn(orders));
    let app = service_fn(move |request: Request<Incoming>| {
        let (mut document, protected) = (document.clone(), protected.clone());
        async move {
            match request.uri().path() {
                "/.well-known/oauth-protected-resource" => document.call(request).await,
                "/orders" => protected.oneshot(request).await,
                _ => Ok(text(StatusCode::NOT_FOUND, String::new())),
            }
        }
    });
    serve("localhost:3001", app).await?;
    Ok(())
}
