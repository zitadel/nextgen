import type { DeploymentExpand } from '../../models/index.js';

/**
 * Options for the listPlatformDeployments operation.
 */
export interface ListPlatformDeploymentsOptions {
  /** Narrows the list to the deployments that targeted this origin, given exactly as the deployment records it. An origin no deployment targeted answers an empty list, not an error. */
  readonly origin?: string;
  /** Narrows the list to the deployments of this release: the `id` that `createRelease` (`POST /releases`) returns or `listReleases` (`GET /releases`) lists. A release with nothing to list, one never deployed, one no longer served with `live=true`, or one of another project, answers an empty list, not an error. */
  readonly releaseId?: string;
  /** Lists what each target serves now instead of the history. Defaults to `false`. */
  readonly live?: boolean;
  /** Related objects to embed on each returned deployment. */
  readonly expand?: Set<DeploymentExpand>;
  /** Maximum number of items to return. */
  readonly limit?: number;
  /** Token for fetching the next page of results. Obtain this value from `next_page_token` in the previous response. Omit to start from the beginning. Its format is opaque and may change between releases. */
  readonly pageToken?: string;
}
