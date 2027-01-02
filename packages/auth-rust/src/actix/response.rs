use actix_web::HttpResponse;
use actix_web::body::BoxBody;
use actix_web::dev::ServiceResponse;
use actix_web::http::StatusCode;
use actix_web::http::header::{HeaderName, HeaderValue};
use bytes::Bytes;
use http_body_util::BodyExt;

use crate::port::ZitadelBody;

/// Marks the cookies in the headers of an answer.
pub(super) fn secure_headers(
    secure: &impl Fn(Vec<http::HeaderValue>) -> Vec<http::HeaderValue>,
    headers: &mut http::HeaderMap,
) {
    let cookies = headers.get_all(http::header::SET_COOKIE);
    let cookies: Vec<_> = cookies.iter().cloned().collect();
    if cookies.is_empty() {
        return;
    }
    headers.remove(http::header::SET_COOKIE);
    for cookie in secure(cookies) {
        headers.append(http::header::SET_COOKIE, cookie);
    }
}

/// Appends the cookies of a session. Such an answer is for one browser only.
pub(super) fn set_cookies(
    headers: &mut actix_web::http::header::HeaderMap,
    cookies: &[http::HeaderValue],
) {
    if cookies.is_empty() {
        return;
    }
    headers.insert(
        actix_web::http::header::CACHE_CONTROL,
        HeaderValue::from_static("private, no-store"),
    );
    append(
        headers,
        cookies.iter().map(|c| ("set-cookie", c.as_bytes())),
    );
}

/// A cookie that the handler wrote itself, such as at logout, wins by its name.
pub(super) fn set_own_cookies<B>(
    answer: &mut ServiceResponse<B>,
    mut cookies: Vec<http::HeaderValue>,
) {
    let name = |c: &[u8]| c.split(|b| *b == b'=').next().map(<[u8]>::to_vec);
    let written: Vec<_> = answer
        .headers()
        .get_all(actix_web::http::header::SET_COOKIE)
        .map(|c| name(c.as_bytes()))
        .collect();
    cookies.retain(|c| !written.contains(&name(c.as_bytes())));
    set_cookies(answer.headers_mut(), &cookies);
}

pub(super) fn append<'a>(
    headers: &mut actix_web::http::header::HeaderMap,
    values: impl IntoIterator<Item = (&'a str, &'a [u8])>,
) {
    for (name, value) in values {
        if let (Ok(name), Ok(value)) = (
            HeaderName::from_bytes(name.as_bytes()),
            HeaderValue::from_bytes(value),
        ) {
            headers.append(name, value);
        }
    }
}

pub(super) async fn response(answer: http::Response<ZitadelBody>) -> HttpResponse {
    let (head, body) = answer.into_parts();
    let body = body
        .collect()
        .await
        .map_or_else(|_| Bytes::new(), http_body_util::Collected::to_bytes);
    let status =
        StatusCode::from_u16(head.status.as_u16()).unwrap_or(StatusCode::INTERNAL_SERVER_ERROR);
    let mut response = HttpResponse::new(status).set_body(BoxBody::new(body));
    append(
        response.headers_mut(),
        head.headers.iter().map(|(n, v)| (n.as_str(), v.as_bytes())),
    );
    response
}
