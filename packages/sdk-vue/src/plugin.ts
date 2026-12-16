import { configureZitadel, type ZitadelConfig } from "@zitadel/sdk-core/config";
import type { Plugin } from "vue";

/**
 * Creates the app plugin that sets up the project the app signs users in to, once, in `main.ts`,
 * so no component or composable needs a `project` prop or an option.
 *
 * Register it with `app.use(zitadel({ projectId }))` before the app mounts. Vue runs the plugin's
 * install step synchronously inside `app.use`, so the project is registered before the first
 * component renders, and {@link useSession}, {@link useUser} and the widgets read it from the
 * first render. It is a thin wrapper over {@link configureZitadel} and takes the same options with
 * the same defaults, so `configureZitadel` and the `project` prop keep working alongside it. The
 * registration is write-once, as it is for `configureZitadel`: a second call with the same values
 * returns the original handle, and different values log a warning and keep the first one.
 *
 * It adds no behavior beyond the setup. It guards no route, adds no directive and renders no
 * button. On the server, the page-global configuration holds only the project id, proxy path,
 * server URL and publishable key, never a user. Server markup carries the project attributes only
 * when a component receives them as props, so a plugin-only app resolves the project in the
 * browser. Vue installs a plugin once per app, so a second `app.use` of the same plugin
 * object does nothing.
 *
 * @param config - The project id and, optionally, the proxy path, server URL and publishable key.
 * @returns The plugin to pass to `app.use`.
 *
 * @example
 * ```ts
 * import { createApp } from "vue";
 * import { zitadel } from "@zitadel/sdk-vue";
 * import App from "./App.vue";
 *
 * createApp(App)
 *   .use(zitadel({ projectId: import.meta.env.VITE_ZITADEL_PROJECT_ID, proxyPath: "/__nextgen" }))
 *   .mount("#app");
 * ```
 */
export function zitadel(config: ZitadelConfig): Plugin {
  return {
    install() {
      configureZitadel(config);
    },
  };
}
