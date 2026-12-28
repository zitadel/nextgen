import type { InvitationStatus } from '../../models/index.js';
import type { InvitationExpand } from '../../models/index.js';

/**
 * Options for the listInvitations operation.
 */
export interface ListInvitationsOptions {
  /** Maximum number of items to return. */
  readonly limit?: number;
  /** Token for fetching the next page of results. Obtain this value from `next_page_token` in the previous response. Omit to start from the beginning. Its format is opaque and may change between releases. */
  readonly pageToken?: string;
  /** Only invitations with this status. Repeat the parameter to match any of several statuses. */
  readonly status?: Set<InvitationStatus>;
  /** Only invitations of this type. */
  readonly _type?: string;
  /** Related objects to embed on each returned invitation. */
  readonly expand?: Set<InvitationExpand>;
}
