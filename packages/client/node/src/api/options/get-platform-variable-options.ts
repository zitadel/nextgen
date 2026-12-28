import type { VariableKind } from '../../models/index.js';

/**
 * Options for the getPlatformVariable operation.
 */
export interface GetPlatformVariableOptions {
  /** The kind of value to address. Omit it for both kinds. */
  readonly kind?: VariableKind;
}
