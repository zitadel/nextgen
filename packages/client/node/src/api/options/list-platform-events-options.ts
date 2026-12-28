/**
 * Options for the listPlatformEvents operation.
 */
export interface ListPlatformEventsOptions {
  /** Only events of this category. Repeat the parameter to match any of several categories. */
  readonly category?: Array<string>;
  /** Only events with exactly this `event_type`. Repeat the parameter to match any of several types. */
  readonly eventType?: Array<string>;
  /** Only events triggered by this actor ID. */
  readonly actorId?: string;
  /** Only events that concern this user ID, whoever triggered them: the user's sign-ins, sessions and credentials, and the changes made to the user. Events recorded by a server version before this filter existed are not matched; they leave the list as retention removes them. */
  readonly userId?: string;
  /** Only events produced by this application or agent. */
  readonly clientId?: string;
  /** Only events of this session ID. */
  readonly sessionId?: string;
  /** Only events of this login flow ID. */
  readonly flowId?: string;
  /** Only events of this chain: the requests that one sign-in, invitation or project claim took, whoever sent them. Read the ID from the `correlation_id` of an event in the chain. Events recorded by a server version before this filter existed are not matched; they leave the list as retention removes them. */
  readonly correlationId?: string;
  /** Only events of this HTTP request ID. */
  readonly requestId?: string;
  /** Only events with this device fingerprint ID. */
  readonly fingerprint?: string;
  /** Only events that affected this type of resource, such as `user`. */
  readonly entityType?: string;
  /** Only events that affected the resource with this ID. */
  readonly entityId?: string;
  /** Only events emitted under this team, as stored on the event. */
  readonly teamId?: string;
  /** Only `request.api` events of this API operation, the `payload.operation_id` they record, such as `createUser`. Repeat the parameter to match any of up to 10 operations. Requests recorded by a server version before this filter existed are not matched; they leave the list as retention removes them. */
  readonly operationId?: Array<string>;
  /** Only `request.api` events whose response status, the `payload.status` they record, is in this class: `4xx` is 400 to 499. Repeat the parameter to match any of several classes: `4xx` and `5xx` are the failed requests. Requests recorded by a server version before this filter existed are not matched; they leave the list as retention removes them. */
  readonly statusClass?: Array<string>;
  /** Inclusive lower bound on `created_at` (RFC 3339). */
  readonly createdAfter?: Date;
  /** Exclusive upper bound on `created_at` (RFC 3339). */
  readonly createdBefore?: Date;
  /** The sort direction, by `created_at` and then `id`. The default `desc` lists the newest event first; `asc` lists the oldest first. */
  readonly order?: string;
  /** Token for fetching the next page of results. Obtain this value from `next_page_token` in the previous response. Omit to start from the beginning. Its format is opaque and may change between releases. */
  readonly pageToken?: string;
  /** Maximum number of items to return. */
  readonly limit?: number;
}
