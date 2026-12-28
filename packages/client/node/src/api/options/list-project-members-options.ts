/**
 * Options for the listProjectMembers operation.
 */
export interface ListProjectMembersOptions {
  /** Maximum number of items to return. */
  readonly limit?: number;
  /** Token for fetching the next page of results. Obtain this value from `next_page_token` in the previous response. Omit to start from the beginning. Its format is opaque and may change between releases. */
  readonly pageToken?: string;
  /** Only the people whose strongest role is at least this strong. Absent lists everyone with a role. */
  readonly role?: string;
}
