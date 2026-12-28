import type { SortDirection } from '../../models/index.js';

/**
 * Options for the listMyProjects operation.
 */
export interface ListMyProjectsOptions {
  /** Maximum number of items to return. */
  readonly limit?: number;
  /** Token for fetching the next page of results. Obtain this value from `next_page_token` in the previous response. Omit to start from the beginning. Its format is opaque and may change between releases. */
  readonly pageToken?: string;
  /**
   * Narrows the list to the projects whose name contains this text, ignoring case, as `contains` matches text in a query endpoint's filter. Send the same value with every `page_token` the search returns: a token continues the list it came from. An empty value lists every project, as leaving it out does.
   * @example nameContains: Example - acme
   */
  readonly nameContains?: string;
  /**
   * Sorts the list by `created_at` and then `id`: `desc` lists the newest project first, `asc` the oldest first. Leave it out to list by project ID, which says nothing about when a project was created. Send the same value with every `page_token` the list returns: a token continues the list it came from, and under another order it is refused with `400`.
   * @example order: Example - desc
   */
  readonly order?: SortDirection;
}
