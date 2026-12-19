/**
 * Re-exports the API configuration helpers for the browser side of an Astro app.
 *
 * The login and logout widgets are the custom elements that `@zitadel/sdk-astro/components`
 * registers. This entry only re-exports {@link configureZitadel} so that an app can configure the
 * SDK from the one package it depends on, which strict package managers require. Call it in a
 * page `<script>` before the widget connects.
 *
 * @module
 */
export { configureZitadel, getApi, getZitadelConfig } from "@zitadel/sdk-core/config";
export type { ZitadelConfig, ZitadelProject } from "@zitadel/sdk-core/config";
