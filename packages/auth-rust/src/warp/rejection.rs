use bytes::Bytes;
use warp::Reply;
use warp::reject::Rejection;

/// The answer of a guard that refused a request. `recover` writes it unchanged.
#[derive(Debug)]
pub struct ZitadelWarpRejection {
    response: http::Response<Bytes>,
}

impl ZitadelWarpRejection {
    /// Keeps the answer of a guard.
    pub(crate) fn new(response: http::Response<Bytes>) -> Self {
        Self { response }
    }
}

impl warp::reject::Reject for ZitadelWarpRejection {}

/// Writes the answer of a guard. Other rejections pass on, so that a path that no route
/// matches still answers 404.
pub async fn recover(rejection: Rejection) -> Result<warp::reply::Response, Rejection> {
    match rejection.find::<ZitadelWarpRejection>() {
        Some(found) => Ok(found.response.clone().into_response()),
        None => Err(rejection),
    }
}

#[cfg(test)]
#[path = "rejection_test.rs"]
mod tests;
