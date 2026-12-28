/**
 * Options for the listPlatformReleases operation.
 */
export interface ListPlatformReleasesOptions {
  /** Narrows the list to the release with this content digest, given in full with its `sha256:` prefix. A project holds at most one release per digest, so the result has one entry or none.  A digest no release of the project carries answers an empty list, not an error: the filter asks which release has this content, and "none" is a valid answer. Paths never take a digest; read the matched entry's `id` and use that. */
  readonly contentHash?: string;
  /** Maximum number of items to return. */
  readonly limit?: number;
  /** Token for fetching the next page of results. Obtain this value from `next_page_token` in the previous response. Omit to start from the beginning. Its format is opaque and may change between releases. */
  readonly pageToken?: string;
}
