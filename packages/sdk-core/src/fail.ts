/**
 * Throws `error`, so `value ?? fail(error)` reads as "the value, or refuse".
 *
 * Because `??` skips its right side when the value is there, the error is built only when the
 * value is missing.
 *
 * @param error - The error to throw.
 * @returns Never: it always throws.
 * @throws The given error.
 *
 * @example
 * ```ts
 * import { LocalPath } from "@zitadel/api/runtime/localpath";
 *
 * const login = LocalPath.parse(option) ?? fail(new Error("loginPath must be a local path"));
 * ```
 *
 * @internal
 */
export function fail(error: Error): never {
  throw error;
}
