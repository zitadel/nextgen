import type { URI } from '../../brand.js';

/**
 * Options for the setUserPassword operation.
 */
export interface SetUserPasswordOptions {
  /** Standard browser `Origin` header. Selects the deployment whose password policy applies. Browsers send it automatically; no client action is required. Absent when the caller is not a browser. */
  readonly origin?: URI;
}
