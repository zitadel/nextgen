import type { ZitadelCaller } from "@zitadel/sdk-resource";

/** A caller as Shop reads it: Zitadel's, with Shop's own id for the user when the token carries one. */
export type ShopCaller = ZitadelCaller & { readonly appUserId?: string };

/**
 * The id Shop keeps a user's orders under: Shop's own id when Zitadel knows
 * it (`appUserId`, from the token's `app_sub`, for a user Shop vouched for or
 * imported, on-ramp.md §2), else Zitadel's user id, for a user who signed up
 * through Zitadel and never had a Shop account.
 */
export const shopperId = (caller: ShopCaller): string => caller.appUserId ?? caller.userId;
