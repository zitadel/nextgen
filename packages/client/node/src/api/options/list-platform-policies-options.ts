import type { PolicyName } from '../../models/index.js';

/**
 * Options for the listPlatformPolicies operation.
 */
export interface ListPlatformPoliciesOptions {
  /** Maximum number of items to return. */
  readonly limit?: number;
  /** Token for fetching the next page of results. Obtain this value from `next_page_token` in the previous response. Omit to start from the beginning. Its format is opaque and may change between releases. */
  readonly pageToken?: string;
  /** Only the policy of this name. */
  readonly policy?: PolicyName;
}
