import {
  type EnvironmentProviders,
  makeEnvironmentProviders,
  provideEnvironmentInitializer,
} from "@angular/core";
import { configureZitadel, type ZitadelConfig } from "@zitadel/sdk-core/config";

/**
 * Sets up the project that the app signs users in to, once, in the application's providers, so
 * no widget or hook needs a `project` input or an option.
 *
 * Put it in `app.config.ts` next to the router, for example
 * `providers: [provideZitadel({ projectId })]`. The project is registered when the root injector
 * is created, which is before the first component renders, so `injectSession()`, `injectUser()`
 * and every widget read it from the first render, including in lazy-loaded routes. It is a thin
 * wrapper over {@link configureZitadel} and takes the same options with the same defaults, so
 * `configureZitadel` and the `project` input keep working alongside it. The registration is
 * write-once, as it is for `configureZitadel`: a second call with the same values returns the
 * original handle, and different values log a warning and keep the first one.
 *
 * Precedence: a `project` input wins, then the project registered here, then a `projectId`
 * attribute. A `projectId` or `proxyPath` attribute is read only when no project is registered.
 *
 * It adds no behavior beyond the setup. It guards no route, adds no directive and renders no
 * button. Server rendering runs it once per request with the same options, so the page-global
 * configuration holds only the project id, proxy path, server URL and publishable key, never a
 * user.
 *
 * @param config - The project id and, optionally, the proxy path, server URL and publishable key.
 * @returns The environment providers to add to `ApplicationConfig.providers`.
 *
 * @example
 * ```ts
 * import type { ApplicationConfig } from "@angular/core";
 * import { provideZitadel } from "@zitadel/sdk-angular";
 *
 * export const appConfig: ApplicationConfig = {
 *   providers: [
 *     provideZitadel({
 *       projectId: ZITADEL_PROJECT_ID,
 *       proxyPath: "/__nextgen",
 *     }),
 *   ],
 * };
 * ```
 */
export function provideZitadel(config: ZitadelConfig): EnvironmentProviders {
  return makeEnvironmentProviders([
    provideEnvironmentInitializer(() => {
      configureZitadel(config);
    }),
  ]);
}
