import type { SchemaExpand } from '../../models/index.js';

/**
 * Options for the listPlatformSchemas operation.
 */
export interface ListPlatformSchemasOptions {
  /** Maximum number of items to return. */
  readonly limit?: number;
  /** Token for fetching the next page of results. Obtain this value from `next_page_token` in the previous response. Omit to start from the beginning. Its format is opaque and may change between releases. */
  readonly pageToken?: string;
  /** The type of object of the schema to filter by. */
  readonly objectType?: string;
  /** Which revisions to return. Schemas are immutable and versioned by URL, so editing one creates a new revision that shares its `objectType`.  `all` (the default) returns every revision: the full history an export, an audit or a GitOps diff needs. `latest` returns the newest revision of each `objectType`, which is one entry per schema.  A schema stored without an `objectType` is a revision of nothing, and is returned by both.  A `page_token` is bound to the mode it was issued in and is rejected by the other. */
  readonly revisions?: string;
  /** The kind of schema to filter by, read from the stored document's `kind` property.  `schema-url` is not a kind: it discriminates the create request body, not a stored schema. A schema registered by URL is stored as whatever document the URL served, and declares its own kind.  A schema stored without its document being parsed has no kind that could be read, and is excluded from every filtered result. */
  readonly kind?: string;
  /** Extra fields to add onto each returned schema. */
  readonly expand?: Set<SchemaExpand>;
}
