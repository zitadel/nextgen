import type { VariableKind } from '../../models/index.js';

/**
 * Options for the deleteVariable operation.
 */
export interface DeleteVariableOptions {
  /** The kind of value to address. Omit it for both kinds. */
  readonly kind?: VariableKind;
}
