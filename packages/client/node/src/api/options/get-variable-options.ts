import type { VariableKind } from '../../models/index.js';

/**
 * Options for the getVariable operation.
 */
export interface GetVariableOptions {
  /** The kind of value to address. Omit it for both kinds. */
  readonly kind?: VariableKind;
}
