import {
  configureZitadel as configureShared,
  type ZitadelConfig,
  type ZitadelProject,
} from "@zitadel/sdk-core/config";

/**
 * Registers the project that the app signs users in to and returns the frozen project handle, as
 * the shared `configureZitadel` of every SDK does, with one Next.js default: an unset `release` is
 * read from `NEXT_PUBLIC_ZITADEL_RELEASE`.
 *
 * Next.js writes the value of `NEXT_PUBLIC_ZITADEL_RELEASE` into the build where the expression
 * stands, on the server and in the browser bundle alike, so both sides of a hydrated page hold the
 * same handle. Set it to the release id `zitadel deploy` or `zitadel preview` printed for the
 * build. The login widget then sends it as `X-Zitadel-Release` when a flow starts, so a tab that
 * still runs an older build keeps asking for the release it was built against. An empty value
 * pins nothing. A `release` passed here wins.
 *
 * @param config - The project id and, optionally, the proxy path, server URL, publishable key and
 * release.
 * @returns The frozen handle to pass to the widgets as `project`.
 *
 * @example
 * ```ts
 * import { configureZitadel } from "@zitadel/sdk-next/client";
 *
 * export const project = configureZitadel({
 *   projectId: process.env.NEXT_PUBLIC_ZITADEL_PROJECT_ID ?? "",
 *   proxyPath: "/__nextgen",
 * });
 * ```
 */
export function configureZitadel(config: ZitadelConfig): ZitadelProject {
  return configureShared({
    ...config,
    release: config.release ?? buildRelease(),
  });
}

/**
 * The release `NEXT_PUBLIC_ZITADEL_RELEASE` names. Next.js replaces the expression with its value
 * when it builds, so it stays written out in full; a bundle no one replaced it in, and that runs
 * where there is no `process`, has none.
 *
 * @returns The release, or `undefined` when none is set.
 */
function buildRelease(): string | undefined {
  return typeof process === "undefined" ? undefined : process.env.NEXT_PUBLIC_ZITADEL_RELEASE;
}
