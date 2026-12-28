import type { VariableKind } from '../../models/index.js';

/**
 * Options for the setVariables operation.
 */
export interface SetVariablesOptions {
  /** The kind of value to address. Omit it for both kinds. */
  readonly kind?: VariableKind;
}
