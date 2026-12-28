import type { URI } from '../../brand.js';

/**
 * Options for the createPlatformFlow operation.
 */
export interface CreatePlatformFlowOptions {
  /** Standard browser `Origin` header. Selects the deployment that serves this attempt: matched against the project's origin patterns and live previews, then against the deployment that origin serves. Browsers send it automatically; no client action is required. Absent when the caller is not a browser. */
  readonly origin?: URI;
}
