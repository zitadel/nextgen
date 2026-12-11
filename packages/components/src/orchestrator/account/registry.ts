import { connectedAppsSection } from "./connected-apps.js";
import { deleteAccountSection } from "./delete-account.js";
import { linkedAccountsSection } from "./linked-accounts.js";
import { passkeysSection } from "./passkeys.js";
import { passwordSection } from "./password.js";
import { profileSection } from "./profile.js";
import { sessionsSection } from "./sessions.js";
import type { AccountSection } from "./section.js";

/**
 * The sections of `<zitadel-account>`, in the order the navigation lists them. The first one is
 * shown until the visitor picks another. With none, the element shows who is signed in and nothing
 * else.
 */
export const ACCOUNT_SECTIONS: readonly AccountSection[] = [
  profileSection,
  sessionsSection,
  passwordSection,
  passkeysSection,
  linkedAccountsSection,
  connectedAppsSection,
  deleteAccountSection,
];
