import type { VariableKind } from '../../models/index.js';

/**
 * Options for the deletePlatformVariable operation.
 */
export interface DeletePlatformVariableOptions {
  /** The kind of value to address. Omit it for both kinds. */
  readonly kind?: VariableKind;
}
