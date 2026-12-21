import { LocalPath } from "@zitadel/api/runtime/localpath";

/**
 * The path the page's `next` query parameter names, when it is a local one
 * ({@link LocalPath.next}): the path the server SDK's middleware sent the
 * browser from, to return to after sign-in.
 */
export function returnPathFromLocation(): string | undefined {
  return LocalPath.next()?.toString();
}
