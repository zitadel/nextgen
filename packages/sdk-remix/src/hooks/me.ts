import type { ZitadelResourceOptions } from "@zitadel/sdk-core/session";

import { bindResource } from "./bind-resource.js";
import type { ZitadelRemixHandle } from "./types.js";

/**
 * Reads the signed-in user's own profile for a Remix component's own UI.
 *
 * Use it in an account page or menu that shows this data. Call it in the component's setup scope,
 * with the `handle` the component receives, and read the result in the render function. It binds
 * the component to the shared `getMyUser` store. The first component that uses it asks the server,
 * and every component on the page shares that one read, so several components cause one request.
 * On the server nothing is read.
 *
 * @example
 * ```tsx
 * import { useMyProfile } from "@zitadel/sdk-remix";
 * import type { Handle } from "remix/component";
 *
 * export function Section(handle: Handle) {
 *   const data = useMyProfile(handle);
 *   return () => <p>{data.status}</p>;
 * }
 * ```
 *
 * @param handle - The component's handle, which the component receives as its first argument.
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error`, and `refresh`, read during render.
 */
export function useMyProfile(
  handle: ZitadelRemixHandle,
  options?: ZitadelResourceOptions["myProfile"],
) {
  return bindResource(handle, "useMyProfile", "myProfile", options);
}

/**
 * Reads the schema that describes the signed-in user's profile fields for a Remix component's own
 * UI.
 *
 * Use it in an account page or menu that shows this data. Call it in the component's setup scope,
 * with the `handle` the component receives, and read the result in the render function. It binds
 * the component to the shared `getMyUserSchema` store. The first component that uses it asks the
 * server, and every component on the page shares that one read, so several components cause one
 * request. On the server nothing is read.
 *
 * @example
 * ```tsx
 * import { useMyUserSchema } from "@zitadel/sdk-remix";
 * import type { Handle } from "remix/component";
 *
 * export function Section(handle: Handle) {
 *   const data = useMyUserSchema(handle);
 *   return () => <p>{data.status}</p>;
 * }
 * ```
 *
 * @param handle - The component's handle, which the component receives as its first argument.
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error`, and `refresh`, read during render.
 */
export function useMyUserSchema(
  handle: ZitadelRemixHandle,
  options?: ZitadelResourceOptions["myUserSchema"],
) {
  return bindResource(handle, "useMyUserSchema", "myUserSchema", options);
}

/**
 * Reads the details of the current session for a Remix component's own UI.
 *
 * Use it in an account page or menu that shows this data. Call it in the component's setup scope,
 * with the `handle` the component receives, and read the result in the render function. It binds
 * the component to the shared `getMySession` store. The first component that uses it asks the
 * server, and every component on the page shares that one read, so several components cause one
 * request. On the server nothing is read.
 *
 * @example
 * ```tsx
 * import { useMySessionDetails } from "@zitadel/sdk-remix";
 * import type { Handle } from "remix/component";
 *
 * export function Section(handle: Handle) {
 *   const data = useMySessionDetails(handle);
 *   return () => <p>{data.status}</p>;
 * }
 * ```
 *
 * @param handle - The component's handle, which the component receives as its first argument.
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error`, and `refresh`, read during render.
 */
export function useMySessionDetails(
  handle: ZitadelRemixHandle,
  options?: ZitadelResourceOptions["mySessionDetails"],
) {
  return bindResource(handle, "useMySessionDetails", "mySessionDetails", options);
}

/**
 * Reads the signed-in user's sessions for a Remix component's own UI.
 *
 * Use it in an account page or menu that shows this data. Call it in the component's setup scope,
 * with the `handle` the component receives, and read the result in the render function. It binds
 * the component to the shared `listMySessions` store. The first component that uses it asks the
 * server, and every component on the page shares that one read, so several components cause one
 * request. On the server nothing is read.
 *
 * @example
 * ```tsx
 * import { useMySessions } from "@zitadel/sdk-remix";
 * import type { Handle } from "remix/component";
 *
 * export function Section(handle: Handle) {
 *   const data = useMySessions(handle);
 *   return () => <p>{data.status}</p>;
 * }
 * ```
 *
 * @param handle - The component's handle, which the component receives as its first argument.
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error`, and `refresh`, read during render.
 */
export function useMySessions(
  handle: ZitadelRemixHandle,
  options?: ZitadelResourceOptions["mySessions"],
) {
  return bindResource(handle, "useMySessions", "mySessions", options);
}

/**
 * Reads the signed-in user's registered passkeys for a Remix component's own UI.
 *
 * Use it in an account page or menu that shows this data. Call it in the component's setup scope,
 * with the `handle` the component receives, and read the result in the render function. It binds
 * the component to the shared `listMyPasskeys` store. The first component that uses it asks the
 * server, and every component on the page shares that one read, so several components cause one
 * request. On the server nothing is read.
 *
 * @example
 * ```tsx
 * import { useMyPasskeys } from "@zitadel/sdk-remix";
 * import type { Handle } from "remix/component";
 *
 * export function Section(handle: Handle) {
 *   const data = useMyPasskeys(handle);
 *   return () => <p>{data.status}</p>;
 * }
 * ```
 *
 * @param handle - The component's handle, which the component receives as its first argument.
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error`, and `refresh`, read during render.
 */
export function useMyPasskeys(
  handle: ZitadelRemixHandle,
  options?: ZitadelResourceOptions["myPasskeys"],
) {
  return bindResource(handle, "useMyPasskeys", "myPasskeys", options);
}

/**
 * Reads the external identities linked to the signed-in user for a Remix component's own UI.
 *
 * Use it in an account page or menu that shows this data. Call it in the component's setup scope,
 * with the `handle` the component receives, and read the result in the render function. It binds
 * the component to the shared `listMyIdentityLinks` store. The first component that uses it asks
 * the server, and every component on the page shares that one read, so several components cause one
 * request. On the server nothing is read.
 *
 * @example
 * ```tsx
 * import { useMyIdentityLinks } from "@zitadel/sdk-remix";
 * import type { Handle } from "remix/component";
 *
 * export function Section(handle: Handle) {
 *   const data = useMyIdentityLinks(handle);
 *   return () => <p>{data.status}</p>;
 * }
 * ```
 *
 * @param handle - The component's handle, which the component receives as its first argument.
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error`, and `refresh`, read during render.
 */
export function useMyIdentityLinks(
  handle: ZitadelRemixHandle,
  options?: ZitadelResourceOptions["myIdentityLinks"],
) {
  return bindResource(handle, "useMyIdentityLinks", "myIdentityLinks", options);
}

/**
 * Reads the consents the signed-in user has granted for a Remix component's own UI.
 *
 * Use it in an account page or menu that shows this data. Call it in the component's setup scope,
 * with the `handle` the component receives, and read the result in the render function. It binds
 * the component to the shared `listMyConsents` store. The first component that uses it asks the
 * server, and every component on the page shares that one read, so several components cause one
 * request. On the server nothing is read.
 *
 * @example
 * ```tsx
 * import { useMyConsents } from "@zitadel/sdk-remix";
 * import type { Handle } from "remix/component";
 *
 * export function Section(handle: Handle) {
 *   const data = useMyConsents(handle);
 *   return () => <p>{data.status}</p>;
 * }
 * ```
 *
 * @param handle - The component's handle, which the component receives as its first argument.
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error`, and `refresh`, read during render.
 */
export function useMyConsents(
  handle: ZitadelRemixHandle,
  options?: ZitadelResourceOptions["myConsents"],
) {
  return bindResource(handle, "useMyConsents", "myConsents", options);
}

/**
 * Reads whether the signed-in user has a password and its state for a Remix component's own UI.
 *
 * Use it in an account page or menu that shows this data. Call it in the component's setup scope,
 * with the `handle` the component receives, and read the result in the render function. It binds
 * the component to the shared `getMyPasswordState` store. The first component that uses it asks
 * the server, and every component on the page shares that one read, so several components cause one
 * request. On the server nothing is read.
 *
 * @example
 * ```tsx
 * import { useMyPasswordState } from "@zitadel/sdk-remix";
 * import type { Handle } from "remix/component";
 *
 * export function Section(handle: Handle) {
 *   const data = useMyPasswordState(handle);
 *   return () => <p>{data.status}</p>;
 * }
 * ```
 *
 * @param handle - The component's handle, which the component receives as its first argument.
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error`, and `refresh`, read during render.
 */
export function useMyPasswordState(
  handle: ZitadelRemixHandle,
  options?: ZitadelResourceOptions["myPasswordState"],
) {
  return bindResource(handle, "useMyPasswordState", "myPasswordState", options);
}

/**
 * Reads the signed-in user's personal access tokens for a Remix component's own UI.
 *
 * Use it in an account page or menu that shows this data. Call it in the component's setup scope,
 * with the `handle` the component receives, and read the result in the render function. It binds
 * the component to the shared `listMyPersonalAccessTokens` store. The first component that uses it
 * asks the server, and every component on the page shares that one read, so several components
 * cause one request. On the server nothing is read.
 *
 * @example
 * ```tsx
 * import { useMyAccessTokens } from "@zitadel/sdk-remix";
 * import type { Handle } from "remix/component";
 *
 * export function Section(handle: Handle) {
 *   const data = useMyAccessTokens(handle);
 *   return () => <p>{data.status}</p>;
 * }
 * ```
 *
 * @param handle - The component's handle, which the component receives as its first argument.
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error`, and `refresh`, read during render.
 */
export function useMyAccessTokens(
  handle: ZitadelRemixHandle,
  options?: ZitadelResourceOptions["myAccessTokens"],
) {
  return bindResource(handle, "useMyAccessTokens", "myAccessTokens", options);
}

/**
 * Reads the teams the signed-in user belongs to for a Remix component's own UI.
 *
 * Use it in an account page or menu that shows this data. Call it in the component's setup scope,
 * with the `handle` the component receives, and read the result in the render function. It binds
 * the component to the shared `listMyTeams` store. The first component that uses it asks the
 * server, and every component on the page shares that one read, so several components cause one
 * request. On the server nothing is read.
 *
 * @example
 * ```tsx
 * import { useMyTeams } from "@zitadel/sdk-remix";
 * import type { Handle } from "remix/component";
 *
 * export function Section(handle: Handle) {
 *   const data = useMyTeams(handle);
 *   return () => <p>{data.status}</p>;
 * }
 * ```
 *
 * @param handle - The component's handle, which the component receives as its first argument.
 * @param options - Optional parameters of the read.
 * @returns The read's `status`, `data` and `error`, and `refresh`, read during render.
 */
export function useMyTeams(
  handle: ZitadelRemixHandle,
  options?: ZitadelResourceOptions["myTeams"],
) {
  return bindResource(handle, "useMyTeams", "myTeams", options);
}
