import type { VariableKind } from '../../models/index.js';

/**
 * Options for the listPlatformVariables operation.
 */
export interface ListPlatformVariablesOptions {
  /** The kind of value to address. Omit it for both kinds. */
  readonly kind?: VariableKind;
}
