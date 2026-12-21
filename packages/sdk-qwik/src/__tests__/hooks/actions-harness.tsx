import { component$ } from "@qwik.dev/core";

import {
  useMyAccessTokens,
  useMyConsents,
  useMyPasskeys,
  useMyProfile,
  useMySessions,
} from "../../index";

/**
 * Renders the type of each action that the self-scoped hooks return, so a spec can check that every
 * hook returns its actions beside `refresh`.
 *
 * It lives outside the spec for the same reason as {@link ProfileHarness}: Qwik loads a component's
 * QRL by importing its module.
 *
 * @returns One list item per action, holding the item's type.
 */
export const ActionsHarness = component$(() => {
  const profile = useMyProfile();
  const sessions = useMySessions();
  const passkeys = useMyPasskeys();
  const consents = useMyConsents();
  const tokens = useMyAccessTokens();
  return (
    <ul>
      <li data-profile-update>{typeof profile.update}</li>
      <li data-sessions-sign-out>{typeof sessions.signOut}</li>
      <li data-passkeys-add>{typeof passkeys.add}</li>
      <li data-passkeys-rename>{typeof passkeys.rename}</li>
      <li data-passkeys-remove>{typeof passkeys.remove}</li>
      <li data-consents-refresh>{typeof consents.refresh}</li>
      <li data-consents-remove>{typeof consents.remove}</li>
      <li data-tokens-remove>{typeof tokens.remove}</li>
    </ul>
  );
});
