/** `[name, value]` of a string every local-path check must refuse. */
export const HOSTILE_PATHS: readonly (readonly [name: string, value: string])[];

/** `[name, value, resolved]` of a path every local-path check must accept. */
export const LOCAL_PATHS: readonly (readonly [name: string, value: string, resolved: string])[];

/** `[name, value, resolved]` of a path only a check that resolves it accepts. */
export const DOT_SEGMENT_PATHS: readonly (readonly [
  name: string,
  value: string,
  resolved: string,
])[];
