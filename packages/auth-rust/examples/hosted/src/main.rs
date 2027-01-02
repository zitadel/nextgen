//! A web application with the hosted login: the web components of Zitadel on your own page,
//! with no OIDC client. It uses `tower` and `hyper` and no web framework.

use std::convert::Infallible;
use std::pin::Pin;

use http::{Request, Response, StatusCode, header};
use hyper::body::{Bytes, Incoming};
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
        let (stream, peer) = listener.accept().await?;
        let service = service.clone();
        // The proxy tells ZITADEL the address of the caller.
        let service = service_fn(move |mut request: Request<Incoming>| {
            request.extensions_mut().insert(peer);
            service.clone().call(request)
        });
        let service = TowerToHyperService::new(service);
        tokio::spawn(async move {
            let connection = http1::Builder::new().serve_connection(TokioIo::new(stream), service);
            if let Err(error) = connection.await {
                eprintln!("{error}");
            }
        });
    }
}

type Answer = Pin<Box<dyn Future<Output = Result<Response<ZitadelBody>, Infallible>> + Send>>;

fn answer(status: StatusCode, content: &'static str, text: String) -> Response<ZitadelBody> {
    let mut response = Response::new(ZitadelBody::from(Bytes::from(text)));
    *response.status_mut() = status;
    response.headers_mut().insert(
        header::CONTENT_TYPE,
        header::HeaderValue::from_static(content),
    );
    response
}

/// The page with the login web component.
fn login_page(project: &str) -> Response<ZitadelBody> {
    let page = format!(
        "<!doctype html>\n<meta charset=\"utf-8\">\n<title>Sign in</title>\n\
         <script type=\"module\" src=\"https://cdn.jsdelivr.net/npm/@zitadel/components\">\
         </script>\n\
         <zitadel-login variant=\"page\" proxy-path=\"/__nextgen\" project-id=\"{project}\">\
         </zitadel-login>\n"
    );
    answer(StatusCode::OK, "text/html; charset=utf-8", page)
}

/// The home page. The guard puts the session into the request.
async fn home(request: Request<ZitadelBody>) -> Result<Response<ZitadelBody>, Infallible> {
    let plain = "text/plain; charset=utf-8";
    let Some(session) = request.extensions().get::<ZitadelUserSession>() else {
        return Ok(answer(StatusCode::UNAUTHORIZED, plain, String::new()));
    };
    if request.uri().path() != "/" {
        return Ok(answer(StatusCode::NOT_FOUND, plain, String::new()));
    }
    let name = session
        .display
        .clone()
        .or_else(|| session.identifier.clone())
        .unwrap_or_else(|| session.user_id.to_string());
    Ok(answer(StatusCode::OK, plain, format!("Hello {name}\n")))
}

#[tokio::main]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let config = ZitadelAuthConfig::from_env(std::env::vars_os())?;
    let project = config
        .project_id()
        .map(ToString::to_string)
        .unwrap_or_default();
    let auth = ZitadelAuth::builder(config).build()?;
    let guest = auth.guards().signed_out("/")?.into_layer();
    let login = guest.layer(service_fn(move |_: Request<ZitadelBody>| {
        let page = login_page(&project);
        async move { Ok::<_, Infallible>(page) }
    }));
    let protected = auth.guards().login()?.into_layer().layer(service_fn(home));
    let routes = auth.routes()?;
    let app = service_fn(move |request: Request<Incoming>| {
        let (mut routes, mut login) = (routes.clone(), login.clone());
        let mut protected = protected.clone();
        // All services are always ready.
        let path = request.uri().path();
        if path == "/login" {
            Box::pin(login.call(request)) as Answer
        } else if path.starts_with("/__nextgen/")
            || path.starts_with("/.well-known/")
            || path == "/auth/logout"
        {
            Box::pin(routes.call(request))
        } else {
            Box::pin(protected.call(request))
        }
    });
    serve("127.0.0.1:3000", app).await?;
    Ok(())
}
