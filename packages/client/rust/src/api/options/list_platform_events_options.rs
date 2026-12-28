use std::collections::HashMap;
use std::time::Duration;

/// Options for the list_platform_events operation.
#[derive(Debug, Clone, Default)]
pub struct ListPlatformEventsOptions {
    /// Only events of this category. Repeat the parameter to match any of
/// several categories.
    pub category: Option<Vec<String>>,
    /// Only events with exactly this `event_type`. Repeat the parameter to
/// match any of several types.
    pub event_type: Option<Vec<String>>,
    /// Only events triggered by this actor ID.
    pub actor_id: Option<String>,
    /// Only events that concern this user ID, whoever triggered them: the
/// user's sign-ins, sessions and credentials, and the changes made to
/// the user. Events recorded by a server version before this filter
/// existed are not matched; they leave the list as retention removes
/// them.
    pub user_id: Option<String>,
    /// Only events produced by this application or agent.
    pub client_id: Option<String>,
    /// Only events of this session ID.
    pub session_id: Option<String>,
    /// Only events of this login flow ID.
    pub flow_id: Option<String>,
    /// Only events of this chain: the requests that one sign-in, invitation
/// or project claim took, whoever sent them. Read the ID from the
/// `correlation_id` of an event in the chain. Events recorded by a server
/// version before this filter existed are not matched; they leave the
/// list as retention removes them.
    pub correlation_id: Option<String>,
    /// Only events of this HTTP request ID.
    pub request_id: Option<String>,
    /// Only events with this device fingerprint ID.
    pub fingerprint: Option<String>,
    /// Only events that affected this type of resource, such as `user`.
    pub entity_type: Option<String>,
    /// Only events that affected the resource with this ID.
    pub entity_id: Option<String>,
    /// Only events emitted under this team, as stored on the event.
    pub team_id: Option<String>,
    /// Only `request.api` events of this API operation, the
/// `payload.operation_id` they record, such as `createUser`. Repeat the
/// parameter to match any of up to 10 operations. Requests recorded by a
/// server version before this filter existed are not matched; they leave
/// the list as retention removes them.
    pub operation_id: Option<Vec<String>>,
    /// Only `request.api` events whose response status, the `payload.status`
/// they record, is in this class: `4xx` is 400 to 499. Repeat the
/// parameter to match any of several classes: `4xx` and `5xx` are the
/// failed requests. Requests recorded by a server version before this
/// filter existed are not matched; they leave the list as retention
/// removes them.
    pub status_class: Option<Vec<String>>,
    /// Inclusive lower bound on `created_at` (RFC 3339).
    pub created_after: Option<crate::date_time::DateTime>,
    /// Exclusive upper bound on `created_at` (RFC 3339).
    pub created_before: Option<crate::date_time::DateTime>,
    /// The sort direction, by `created_at` and then `id`. The default `desc`
/// lists the newest event first; `asc` lists the oldest first.
    pub order: Option<String>,
    /// Token for fetching the next page of results.
/// Obtain this value from `next_page_token` in the previous response.
/// Omit to start from the beginning.
/// Its format is opaque and may change between releases.
    pub page_token: Option<String>,
    /// Maximum number of items to return.
    pub limit: Option<i64>,
    /// Replaces the client's end-to-end timeout for this call. Zero is refused
    /// with `ConfigurationException::InvalidTimeout` before anything is sent.
    pub timeout: Option<Duration>,
    /// Replaces the client's retry budget for this call; `Some(0)` turns the
    /// retries off.
    pub max_retries: Option<u32>,
    /// Decides for this call whether a failed attempt is sent again; `None` keeps the
    /// SDK's own rule.
    pub should_retry: Option<crate::call_hook::ShouldRetry>,
    /// Headers added to this call. They win over the client's default headers
    /// and the operation's header parameters; the authentication headers are
    /// applied after them.
    pub headers: HashMap<String, String>,
    /// Query text appended after the encoded query parameters exactly as
    /// written, for a parameter the specification does not declare. It may hold
    /// only URL query characters and complete percent-encodings.
    pub raw_query: Option<String>,
    /// Fields added to the top level of the JSON object body after the documented
    /// properties, in the order given, for a field the specification does not
    /// declare. A name equal to the wire name of a documented property replaces its
    /// value where it stands. On an operation with no request body the fields are
    /// the whole body, sent as `application/json`; an empty list adds nothing.
    pub raw_body: Option<Vec<(String, crate::json_value::JsonValue)>>,
    /// The names, in any case, of default headers this call leaves out: it is sent as
    /// if neither the configuration nor the transport options held them. A header the
    /// call sets itself, and the credential of the client, are still sent.
    pub omit_headers: Vec<String>,
    /// An absolute http or https URL that takes the place of the base URL, the path
    /// and the documented query. See the setter of the same name.
    pub request_url: Option<String>,
}

impl ListPlatformEventsOptions {
    /// Creates a new ListPlatformEventsOptions with default values.
    pub fn new() -> Self {
        Self::default()
    }

    /// Sets the category field.
    pub fn category(mut self, category: Vec<String>) -> Self {
        self.category = Some(category);
        self
    }

    /// Sets the event_type field.
    pub fn event_type(mut self, event_type: Vec<String>) -> Self {
        self.event_type = Some(event_type);
        self
    }

    /// Sets the actor_id field.
    pub fn actor_id(mut self, actor_id: String) -> Self {
        self.actor_id = Some(actor_id);
        self
    }

    /// Sets the user_id field.
    pub fn user_id(mut self, user_id: String) -> Self {
        self.user_id = Some(user_id);
        self
    }

    /// Sets the client_id field.
    pub fn client_id(mut self, client_id: String) -> Self {
        self.client_id = Some(client_id);
        self
    }

    /// Sets the session_id field.
    pub fn session_id(mut self, session_id: String) -> Self {
        self.session_id = Some(session_id);
        self
    }

    /// Sets the flow_id field.
    pub fn flow_id(mut self, flow_id: String) -> Self {
        self.flow_id = Some(flow_id);
        self
    }

    /// Sets the correlation_id field.
    pub fn correlation_id(mut self, correlation_id: String) -> Self {
        self.correlation_id = Some(correlation_id);
        self
    }

    /// Sets the request_id field.
    pub fn request_id(mut self, request_id: String) -> Self {
        self.request_id = Some(request_id);
        self
    }

    /// Sets the fingerprint field.
    pub fn fingerprint(mut self, fingerprint: String) -> Self {
        self.fingerprint = Some(fingerprint);
        self
    }

    /// Sets the entity_type field.
    pub fn entity_type(mut self, entity_type: String) -> Self {
        self.entity_type = Some(entity_type);
        self
    }

    /// Sets the entity_id field.
    pub fn entity_id(mut self, entity_id: String) -> Self {
        self.entity_id = Some(entity_id);
        self
    }

    /// Sets the team_id field.
    pub fn team_id(mut self, team_id: String) -> Self {
        self.team_id = Some(team_id);
        self
    }

    /// Sets the operation_id field.
    pub fn operation_id(mut self, operation_id: Vec<String>) -> Self {
        self.operation_id = Some(operation_id);
        self
    }

    /// Sets the status_class field.
    pub fn status_class(mut self, status_class: Vec<String>) -> Self {
        self.status_class = Some(status_class);
        self
    }

    /// Sets the created_after field.
    pub fn created_after(mut self, created_after: crate::date_time::DateTime) -> Self {
        self.created_after = Some(created_after);
        self
    }

    /// Sets the created_before field.
    pub fn created_before(mut self, created_before: crate::date_time::DateTime) -> Self {
        self.created_before = Some(created_before);
        self
    }

    /// Sets the order field.
    pub fn order(mut self, order: String) -> Self {
        self.order = Some(order);
        self
    }

    /// Sets the page_token field.
    pub fn page_token(mut self, page_token: String) -> Self {
        self.page_token = Some(page_token);
        self
    }

    /// Sets the limit field.
    pub fn limit(mut self, limit: i64) -> Self {
        self.limit = Some(limit);
        self
    }

    /// Sets the end-to-end timeout of this call, replacing the client's.
    pub fn timeout(mut self, timeout: Duration) -> Self {
        self.timeout = Some(timeout);
        self
    }

    /// Sets the retry budget of this call, replacing the client's.
    pub fn max_retries(mut self, max_retries: u32) -> Self {
        self.max_retries = Some(max_retries);
        self
    }

    /// Decides for this call only whether a failed attempt is sent again. The closure is
    /// asked before each retry that is still possible, with the attempt that failed and
    /// whether the SDK would retry it by its own rule, and its answer decides: `false`
    /// stops, `true` retries. It is not asked when no retry is left, when the body can be
    /// sent only once, when the timeout leaves no time for the wait, or after a timeout or a 401.
    /// It runs inline in the call's task, so it must not block, and a panic in it unwinds
    /// to the caller.
    pub fn should_retry(
        mut self,
        should_retry: impl Fn(&crate::call_hook::RetryInfo<'_>, bool) -> bool + Send + Sync + 'static,
    ) -> Self {
        self.should_retry = Some(crate::call_hook::ShouldRetry::new(should_retry));
        self
    }

    /// Adds one header to this call, replacing an earlier one of the same name.
    pub fn header(mut self, name: &str, value: &str) -> Self {
        self.headers.insert(name.to_string(), value.to_string());
        self
    }

    /// Sets query text appended after the encoded query parameters exactly as
    /// written, for a parameter the specification does not declare. It may hold
    /// only URL query characters and complete percent-encodings; anything else is
    /// refused with `ConfigurationException::InvalidRawQuery` before the request is
    /// sent. An empty value adds nothing.
    pub fn raw_query(mut self, raw_query: &str) -> Self {
        self.raw_query = Some(raw_query.to_string());
        self
    }

    /// Sets fields added to the top level of the JSON object body after the
    /// documented properties, in the order given, for a field the specification does
    /// not declare. A name equal to the wire name of a documented property replaces
    /// its value where it stands; a `null` value is sent as JSON `null`. On an
    /// operation with no request body the fields are the whole body, sent as
    /// `application/json`; an empty list adds nothing. A body that is not a JSON
    /// object (a form, multipart, binary, array or scalar body) is refused with
    /// `ConfigurationException::InvalidRawBody` before the request is sent.
    pub fn raw_body(mut self, raw_body: Vec<(String, crate::json_value::JsonValue)>) -> Self {
        self.raw_body = Some(raw_body);
        self
    }

    /// Leaves default headers out of this call: it is sent as if neither the
    /// configuration nor the transport options held a header of these names, in any
    /// case. A header the call sets itself, and the credential of the client, are still
    /// sent. A name that no default header has does nothing. The names of several calls
    /// add up.
    pub fn omit_headers(mut self, names: &[&str]) -> Self {
        self.omit_headers.extend(names.iter().map(|name| name.to_string()));
        self
    }

    /// Sends this call to an absolute http or https URL that the server returned, such
    /// as a saved link or a delta link, and still returns the typed result of the
    /// operation. The URL takes the place of the base URL, the path and the documented
    /// query, so the path and query arguments of the call are not sent. The credential
    /// of the client is sent only when the URL has the origin (scheme, host and port) of
    /// the base URL. On a `_pages` method the URL is the first page. Any other text is
    /// refused with `ConfigurationException::InvalidRequestUrl` before the request is sent.
    pub fn request_url(mut self, request_url: &str) -> Self {
        self.request_url = Some(request_url.to_string());
        self
    }

    /// The per-call settings the transport layer applies.
    pub(crate) fn call_options(&self) -> crate::api::base_api::CallOptions {
        crate::api::base_api::CallOptions {
            timeout: self.timeout,
            max_retries: self.max_retries,
            should_retry: self.should_retry.clone(),
            headers: self.headers.clone(),
            raw_query: self.raw_query.clone(),
            raw_body: self.raw_body.clone(),
            idle_timeout: None,
            cancellation_token: None,
            omit_headers: self.omit_headers.clone(),
            request_url: self.request_url.clone(),
        }
    }
}
