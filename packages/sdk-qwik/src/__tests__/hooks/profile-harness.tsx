import { component$, type Signal, useTask$ } from "@qwik.dev/core";

import { useMyProfile } from "../../index";

/**
 * Renders the status and the display name that {@link useMyProfile} reports, and refreshes the
 * profile whenever the `refreshes` counter the spec owns goes up.
 *
 * It lives outside the spec because Qwik loads a component's QRL by importing its module, and
 * re-importing a spec file would re-run that file's `describe` calls.
 *
 * @param props.refreshes - A counter the spec raises to ask for a refresh.
 * @returns The status and the display name.
 */
export const ProfileHarness = component$<{ refreshes?: Signal<number> }>((props) => {
  const profile = useMyProfile();
  useTask$(async ({ track }) => {
    const count = track(() => props.refreshes?.value ?? 0);
    if (count > 0) {
      await profile.refresh();
    }
  });
  return (
    <div>
      <span data-status>{profile.status}</span>
      <span data-name>{profile.data?.display ?? "none"}</span>
    </div>
  );
});
