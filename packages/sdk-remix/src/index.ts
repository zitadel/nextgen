/**
 * The browser entry of `@zitadel/sdk-remix`: the hooks a Remix component uses to read the session
 * and the signed-in user, and the signed-in user's own data.
 *
 * Remix components receive a `handle`, and every hook takes it as its first argument, because Remix
 * has no hooks of its own. Call the hooks in the setup scope, not in the render function. The server
 * entry is `@zitadel/sdk-remix/server`, and the widgets are in `@zitadel/sdk-remix/components`.
 *
 * @packageDocumentation
 */
export { useSession } from "./hooks/session.js";
export { useUser } from "./hooks/user.js";
export {
  useMyAccessTokens,
  useMyConsents,
  useMyIdentityLinks,
  useMyPasskeys,
  useMyPasswordState,
  useMyProfile,
  useMySessionDetails,
  useMySessions,
  useMyTeams,
  useMyUserSchema,
} from "./hooks/me.js";
export type { ZitadelRemixHandle, ZitadelSessionResult, ZitadelUserResult } from "./hooks/types.js";
export { configureZitadel, getApi, getZitadelConfig } from "@zitadel/sdk-core/config";
export type { ZitadelConfig, ZitadelProject } from "@zitadel/sdk-core/config";
