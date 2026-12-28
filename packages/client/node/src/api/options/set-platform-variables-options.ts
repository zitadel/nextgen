import type { VariableKind } from '../../models/index.js';

/**
 * Options for the setPlatformVariables operation.
 */
export interface SetPlatformVariablesOptions {
  /** The kind of value to address. Omit it for both kinds. */
  readonly kind?: VariableKind;
}
