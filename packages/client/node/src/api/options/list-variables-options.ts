import type { VariableKind } from '../../models/index.js';

/**
 * Options for the listVariables operation.
 */
export interface ListVariablesOptions {
  /** The kind of value to address. Omit it for both kinds. */
  readonly kind?: VariableKind;
}
