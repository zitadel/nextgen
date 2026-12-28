import type { FlowDefinitionExpand } from '../../models/index.js';

/**
 * Options for the listPlatformFlowDefinitions operation.
 */
export interface ListPlatformFlowDefinitionsOptions {
  /** Maximum number of items to return. */
  readonly limit?: number;
  /** Token for fetching the next page of results. Obtain this value from `next_page_token` in the previous response. Omit to start from the beginning. Its format is opaque and may change between releases. */
  readonly pageToken?: string;
  /** Only flow definitions with this purpose, for example `login`. */
  readonly purpose?: string;
  /** The flow name to filter by. Every revision of a flow shares its `name`, so the result is that flow's revisions, newest by creation time first. */
  readonly name?: string;
  /** Which revisions to return. Every revision of a flow shares its `name`, so publishing a definition under an existing `name` adds a new revision.  `all` (the default) returns every revision: the full history an export, an audit or a GitOps diff needs. `latest` returns the newest revision of each `name`, which is one entry per flow.  A `page_token` is bound to the mode it was issued in and is rejected by the other. */
  readonly revisions?: string;
  /** Related entities to embed on each returned flow definition. */
  readonly expand?: Array<FlowDefinitionExpand>;
}
