import { formatDateTime } from "@/lib/date";
import type {
  ListUserIdentityLinks200IdentityLinksItem,
  QueryIdps200IdpsItem,
  ListMyPasskeys200PasskeysItem,
} from "@zitadel/api/generated/model";

/**
 * The person's own sign-in methods, as the account page reads them. Read-only:
 * how a project's users sign in is its login config, which an agent changes
 * over MCP.
 *
 * Orval names the same object once per operation; these alias the query's
 * names and let structural typing carry the others.
 */

/** One connection, at its newest revision. */
export type IdpConnection = QueryIdps200IdpsItem;

/** One provider account linked to a user. */
export type UserIdentityLink = ListUserIdentityLinks200IdentityLinksItem;

/** One registered passkey: its id, name and when it was added, never the credential. */
export type Passkey = ListMyPasskeys200PasskeysItem;

/**
 * A password's state as a row reads it: when it was set, not "verified" (an
 * operator may have set it, and no check of it is recorded); `null` is none,
 * `undefined` a read that failed.
 */
export function passwordState(setAt: string | null | undefined): string {
  if (setAt === undefined) return "Could not be loaded";
  return setAt === null ? "Not set" : `Set ${formatDateTime(setAt)}`;
}
