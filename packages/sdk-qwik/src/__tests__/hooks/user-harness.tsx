import { component$, type Signal, useConstant, useTask$ } from "@qwik.dev/core";
import type { ZitadelUserSnapshot } from "@zitadel/sdk-core/session";

import { useUser } from "../../index";

/**
 * Renders the status and the display name that {@link useUser} reports, and refreshes the user
 * whenever the `refreshes` counter the spec owns goes up.
 *
 * It lives outside the spec because Qwik loads a component's QRL by importing its module, and
 * re-importing a spec file would re-run that file's `describe` calls.
 *
 * @param props.refreshes - A counter the spec raises to ask for a refresh.
 * @param props.refreshed - A signal that receives the snapshot the refresh resolved with.
 * @returns The status, the display name and the refresh trigger.
 */
export const UserHarness = component$<{
  refreshes?: Signal<number>;
  refreshed?: Signal<ZitadelUserSnapshot | undefined>;
}>((props) => {
  const user = useUser();
  const firstStatus = useConstant(() => user.status);
  useTask$(async ({ track }) => {
    const count = track(() => props.refreshes?.value ?? 0);
    if (count > 0 && props.refreshed) {
      props.refreshed.value = await user.refresh();
    }
  });
  return (
    <div>
      <span data-first={firstStatus}>{firstStatus}</span>
      <span data-status>{user.status}</span>
      <span data-name>{user.user?.display ?? "none"}</span>
    </div>
  );
});
