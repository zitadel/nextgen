//! Takes the entries that a caller may not call out of every answer while it streams, as JSON
//! or as events.

use std::convert::Infallible;
use std::future::Future;
use std::pin::Pin;
use std::task::{Context, Poll};

use bytes::{Bytes, BytesMut};
use http::header;
use http_body::{Body, Frame};
use http_body_util::{BodyExt as _, Collected};
use serde_json::{Value, json};

use crate::dialect::ZitadelPrincipal;
use crate::port::{BoxError, ZitadelBody};

use super::endpoint::Backend;
use super::endpoint::{ListAnswers, ZitadelMcpEndpoint};

/// Who reads the answer, and the endpoint that knows what that caller may call.
#[derive(Clone)]
struct Reader {
    endpoint: ZitadelMcpEndpoint,
    /// `None` for a caller without a token.
    principal: Option<ZitadelPrincipal>,
    /// The `id` of the request, for the error when the answer cannot be read.
    call: Option<Value>,
    server: Backend,
}

impl Reader {
    /// One JSON message, `None` when it stays as it is. An answer that cannot be read is
    /// refused, because nothing says what it holds. Without an answer of the policy the whole
    /// list is refused.
    async fn message(&self, text: &[u8]) -> Option<Vec<u8>> {
        let refusal = |id: Option<&Value>| {
            let error = json!({
                "jsonrpc": "2.0",
                "id": id,
                "error": {"code": -32603, "message": "permission_missing"},
            });
            Some(error.to_string().into_bytes())
        };
        let Ok(mut message @ Value::Object(_)) = serde_json::from_slice(text) else {
            tracing::error!("an answer of the server could not be read");
            return refusal(self.call.as_ref());
        };
        if lists_changed(&message) {
            self.endpoint.lists_changed();
        }
        let answers = match self.principal.as_ref() {
            Some(principal) => {
                match self
                    .endpoint
                    .list_answers(principal, &self.server, Some(&message))
                    .await
                {
                    Ok(answers) => answers,
                    Err(error) => {
                        let error = json!({
                            "jsonrpc": "2.0",
                            "id": message.get("id"),
                            "error": {"code": -32603, "message": error.code().as_str()},
                        });
                        return Some(error.to_string().into_bytes());
                    }
                }
            }
            None => ListAnswers::default(),
        };
        let changed = self.endpoint.filter_list(
            self.principal.as_ref(),
            &mut message,
            &self.server,
            &answers,
        );
        changed.then(|| message.to_string().into_bytes())
    }

    /// One event of a stream, whose `data` lines are one message.
    async fn event(&self, event: &[u8], out: &mut Vec<u8>) {
        let lines = || event.split_inclusive(|b| *b == b'\n');
        let data: Vec<u8> = lines().filter_map(data_of).collect::<Vec<_>>().join(&b'\n');
        let filtered = if data.trim_ascii().is_empty() {
            None
        } else {
            self.message(&data).await
        };
        let Some(filtered) = filtered else {
            out.extend_from_slice(event);
            return;
        };
        let mut written = false;
        for line in lines() {
            if data_of(line).is_none() {
                out.extend_from_slice(line);
            } else if !written {
                out.extend_from_slice(b"data: ");
                out.extend_from_slice(&filtered);
                out.push(b'\n');
                written = true;
            }
        }
    }

    async fn part(self, events: bool, part: Bytes) -> Bytes {
        if !events {
            if part.is_empty() {
                return part;
            }
            return self.message(&part).await.map_or(part, Bytes::from);
        }
        let mut out = Vec::with_capacity(part.len());
        let mut start = 0;
        let mut at = 0;
        for line in part.split_inclusive(|b| *b == b'\n') {
            at += line.len();
            if line == b"\n" {
                self.event(&part[start..at], &mut out).await;
                start = at;
            }
        }
        if start < part.len() {
            self.event(&part[start..], &mut out).await;
        }
        out.into()
    }
}

/// The value of a `data` line of an event.
fn data_of(line: &[u8]) -> Option<&[u8]> {
    let line = line.strip_suffix(b"\n").unwrap_or(line);
    let line = line.strip_prefix("\u{feff}".as_bytes()).unwrap_or(line);
    let value = line.strip_prefix(b"data")?;
    match value.strip_prefix(b":") {
        Some(value) => Some(value.strip_prefix(b" ").unwrap_or(value)),
        None => value.is_empty().then_some(value),
    }
}

struct Filtered {
    inner: ZitadelBody,
    reader: Reader,
    /// The answer is a stream of events, which is filtered line by line.
    events: bool,
    held: BytesMut,
    /// The last byte of the stream ended a line with a carriage return.
    carriage: bool,
    /// The part that is filtered, once the decider of the application has answered its lists, and
    /// that is sent next.
    pending: Option<Pin<Box<dyn Future<Output = Bytes> + Send>>>,
    ended: bool,
}

impl Filtered {
    /// Keeps the bytes. The lines of a stream of events can end in three ways, and they are
    /// kept with one.
    fn hold(&mut self, data: &[u8]) {
        if !self.events {
            self.held.extend_from_slice(data);
            return;
        }
        for &byte in data {
            if !(self.carriage && byte == b'\n') {
                self.held
                    .extend_from_slice(&[if byte == b'\r' { b'\n' } else { byte }]);
            }
            self.carriage = byte == b'\r';
        }
    }

    /// Starts on the part of the held bytes that is complete.
    fn start(&mut self) {
        let end = if self.ended {
            self.held.len()
        } else if self.events {
            // Up to the last blank line, which ends an event.
            self.held
                .windows(2)
                .rposition(|pair| pair == b"\n\n")
                .map_or(usize::from(self.held.starts_with(b"\n")), |at| at + 2)
        } else {
            0
        };
        if end > 0 {
            let part = self.held.split_to(end).freeze();
            let reader = self.reader.clone();
            let events = self.events;
            self.pending = Some(Box::pin(async move { reader.part(events, part).await }));
        }
    }
}

impl Body for Filtered {
    type Data = Bytes;
    type Error = BoxError;

    fn poll_frame(
        mut self: Pin<&mut Self>,
        context: &mut Context<'_>,
    ) -> Poll<Option<Result<Frame<Bytes>, BoxError>>> {
        loop {
            if let Some(pending) = self.pending.as_mut() {
                let part = std::task::ready!(pending.as_mut().poll(context));
                self.pending = None;
                return Poll::Ready(Some(Ok(Frame::data(part))));
            }
            if self.ended {
                return Poll::Ready(None);
            }
            match std::task::ready!(Pin::new(&mut self.inner).poll_frame(context)) {
                Some(Ok(frame)) => match frame.into_data() {
                    Ok(data) => self.hold(&data),
                    Err(other) => return Poll::Ready(Some(Ok(other))),
                },
                Some(Err(error)) => return Poll::Ready(Some(Err(error))),
                None => self.ended = true,
            }
            self.start();
        }
    }
}

/// The most pages of one list. A longer list is refused, because it cannot be shown whole.
const MAX_PAGES: usize = 100;

/// The lists, with the member of the result that holds their entries.
const LISTS: [(&str, &str); 4] = [
    ("tools/list", "tools"),
    ("prompts/list", "prompts"),
    ("resources/list", "resources"),
    ("resources/templates/list", "resourceTemplates"),
];

/// The message with a result or an error that a body holds, as JSON or as events.
fn answer_of(events: bool, body: &[u8]) -> Option<Value> {
    let answer = |text: &[u8]| {
        serde_json::from_slice::<Value>(text)
            .ok()
            .filter(|v| v.get("result").is_some() || v.get("error").is_some())
    };
    if !events {
        return answer(body);
    }
    let text = String::from_utf8_lossy(body)
        .replace("\r\n", "\n")
        .replace('\r', "\n");
    text.split("\n\n").find_map(|event| {
        let data: Vec<&[u8]> = event
            .split('\n')
            .filter_map(|line| data_of(line.as_bytes()))
            .collect();
        answer(&data.join(&b'\n'))
    })
}

fn next_cursor(answer: Option<&Value>) -> Option<String> {
    let cursor = answer?.get("result")?.get("nextCursor")?.as_str()?;
    (!cursor.is_empty()).then(|| cursor.to_owned())
}

fn whole(mut parts: http::response::Parts, body: Bytes) -> http::Response<ZitadelBody> {
    parts.headers.remove(header::CONTENT_LENGTH);
    http::Response::from_parts(parts, ZitadelBody::from(body))
}

fn replaced(mut parts: http::response::Parts, message: &Value) -> http::Response<ZitadelBody> {
    parts.headers.insert(
        header::CONTENT_TYPE,
        http::HeaderValue::from_static("application/json"),
    );
    whole(parts, message.to_string().into())
}

async fn call<S, R>(
    inner: &mut S,
    request: http::Request<ZitadelBody>,
) -> http::Response<ZitadelBody>
where
    S: tower_service::Service<http::Request<ZitadelBody>, Response = http::Response<R>>,
    S::Error: Into<Infallible>,
    R: Body<Data = Bytes> + Send + 'static,
    R::Error: Into<BoxError>,
{
    let never = |error: S::Error| match error.into() {};
    let ready = std::future::poll_fn(|cx| inner.poll_ready(cx))
        .await
        .map_err(never);
    let Ok(()) = ready;
    let Ok(response) = inner.call(request).await.map_err(never);
    response.map(ZitadelBody::new)
}

/// Calls the server. A list is read with all its pages and returned as one, because a cursor of
/// the server names the last entry of its page, which can be one that the caller must not learn
/// of.
pub(super) async fn all_pages<S, R>(
    inner: &mut S,
    request: http::Request<ZitadelBody>,
) -> http::Response<ZitadelBody>
where
    S: tower_service::Service<http::Request<ZitadelBody>, Response = http::Response<R>>,
    S::Error: Into<Infallible>,
    R: Body<Data = Bytes> + Send + 'static,
    R::Error: Into<BoxError>,
{
    let (parts, body) = request.into_parts();
    // The body of the endpoint is read already, so this does not wait for the network.
    let Ok(bytes) = body.collect().await.map(Collected::to_bytes) else {
        return broken();
    };
    let message: Option<Value> = serde_json::from_slice(&bytes).ok();
    let list = message.as_ref().and_then(|m| {
        let method = m.get("method")?.as_str()?;
        LISTS.iter().find(|(l, _)| *l == method)
    });
    let (Some(mut message), Some(&(_, member))) = (message, list) else {
        let request = http::Request::from_parts(parts, ZitadelBody::from(bytes));
        return call(inner, request).await;
    };
    let mut entries = Vec::new();
    let mut cursor: Option<String> = None;
    let mut first: Option<http::response::Parts> = None;
    for page in 0..MAX_PAGES {
        if let Some(params) = message
            .as_object_mut()
            .map(|m| m.entry("params").or_insert_with(|| json!({})))
            .and_then(Value::as_object_mut)
        {
            match &cursor {
                Some(cursor) => params.insert("cursor".into(), cursor.as_str().into()),
                None => params.remove("cursor"),
            };
        }
        let (head, body) = call(inner, page_of(&parts, &message)).await.into_parts();
        let events = events_of(&head);
        let Ok(body) = body.collect().await.map(Collected::to_bytes) else {
            return broken();
        };
        let mut answer = answer_of(events, &body);
        let following = next_cursor(answer.as_ref());
        // A list of one page stays as the server wrote it.
        if page == 0 && following.is_none() {
            return whole(head, body);
        }
        let found = answer
            .as_mut()
            .and_then(|a| a.get_mut("result")?.get_mut(member)?.as_array_mut());
        let Some(found) = found else {
            return whole(head, body);
        };
        entries.append(found);
        let head = first.get_or_insert(head);
        if let Some(following) = following {
            cursor = Some(following);
            continue;
        }
        let mut answer = answer.unwrap_or_default();
        if let Some(result) = answer.get_mut("result").and_then(Value::as_object_mut) {
            result.insert(member.into(), Value::Array(entries));
            result.remove("nextCursor");
        }
        return replaced(head.clone(), &answer);
    }
    let error = json!({
        "jsonrpc": "2.0",
        "id": message.get("id"),
        "error": {"code": -32603, "message": "the list has too many pages"},
    });
    first.map_or_else(broken, |head| replaced(head, &error))
}

/// The request of one page: the message of the list with the headers of the caller's request.
fn page_of(parts: &http::request::Parts, message: &Value) -> http::Request<ZitadelBody> {
    let mut next = http::Request::new(ZitadelBody::from(Bytes::from(message.to_string())));
    *next.method_mut() = parts.method.clone();
    *next.uri_mut() = parts.uri.clone();
    *next.version_mut() = parts.version;
    *next.headers_mut() = parts.headers.clone();
    next.headers_mut().remove(header::CONTENT_LENGTH);
    *next.extensions_mut() = parts.extensions.clone();
    next
}

fn events_of(head: &http::response::Parts) -> bool {
    head.headers
        .get(header::CONTENT_TYPE)
        .and_then(|v| v.to_str().ok())
        .is_some_and(|v| v.starts_with("text/event-stream"))
}

/// Whether the four lists of the server are within `MAX_PAGES` pages, which a named call needs
/// before its entry is resolved. `Some(false)` when a list is longer, and `None` when a list
/// cannot be read, because the server can then answer only inside a session.
pub(super) async fn pages_fit<S, R>(
    inner: &mut S,
    parts: &http::request::Parts,
    id: &Value,
) -> Option<bool>
where
    S: tower_service::Service<http::Request<ZitadelBody>, Response = http::Response<R>>,
    S::Error: Into<Infallible>,
    R: Body<Data = Bytes> + Send + 'static,
    R::Error: Into<BoxError>,
{
    let mut readable = true;
    for (method, _) in LISTS {
        match list_fits(inner, parts, id, method).await {
            Some(true) => {}
            Some(false) => return Some(false),
            None => readable = false,
        }
    }
    readable.then_some(true)
}

async fn list_fits<S, R>(
    inner: &mut S,
    parts: &http::request::Parts,
    id: &Value,
    method: &str,
) -> Option<bool>
where
    S: tower_service::Service<http::Request<ZitadelBody>, Response = http::Response<R>>,
    S::Error: Into<Infallible>,
    R: Body<Data = Bytes> + Send + 'static,
    R::Error: Into<BoxError>,
{
    let mut cursor: Option<String> = None;
    for _ in 0..MAX_PAGES {
        let params = cursor
            .as_ref()
            .map_or_else(|| json!({}), |c| json!({"cursor": c}));
        let message = json!({"jsonrpc": "2.0", "id": id, "method": method, "params": params});
        let (head, body) = call(inner, page_of(parts, &message)).await.into_parts();
        let Ok(body) = body.collect().await.map(Collected::to_bytes) else {
            return None;
        };
        let answer = answer_of(events_of(&head), &body).filter(|a| a.get("result").is_some())?;
        match next_cursor(Some(&answer)) {
            Some(next) => cursor = Some(next),
            None => return Some(true),
        }
    }
    Some(false)
}

/// Whether a message says that a list of the server changed, so that the lists are read again.
pub(super) fn lists_changed(message: &Value) -> bool {
    message
        .get("method")
        .and_then(Value::as_str)
        .is_some_and(|method| {
            matches!(
                method,
                "notifications/tools/list_changed"
                    | "notifications/prompts/list_changed"
                    | "notifications/resources/list_changed"
            )
        })
}

fn broken() -> http::Response<ZitadelBody> {
    let mut response = http::Response::new(ZitadelBody::empty());
    *response.status_mut() = http::StatusCode::INTERNAL_SERVER_ERROR;
    response
}

/// The answer without the entries that the caller may not call. A refusal of the server in
/// plain text stays as it is.
pub(super) fn filter(
    response: http::Response<ZitadelBody>,
    endpoint: ZitadelMcpEndpoint,
    principal: Option<ZitadelPrincipal>,
    call: Option<Value>,
    server: Backend,
) -> http::Response<ZitadelBody> {
    let (mut parts, inner) = response.into_parts();
    let kind = parts
        .headers
        .get(header::CONTENT_TYPE)
        .and_then(|v| v.to_str().ok())
        .map_or_else(String::new, str::to_ascii_lowercase);
    let events = kind.starts_with("text/event-stream");
    if !parts.status.is_success() && !events && !kind.starts_with("application/json") {
        return http::Response::from_parts(parts, inner);
    }
    parts.headers.remove(header::CONTENT_LENGTH);
    let body = Filtered {
        inner,
        reader: Reader {
            endpoint,
            principal,
            call,
            server,
        },
        events,
        held: BytesMut::new(),
        carriage: false,
        pending: None,
        ended: false,
    };
    http::Response::from_parts(parts, ZitadelBody::new(body))
}

#[cfg(test)]
#[path = "filter_test.rs"]
mod tests;
