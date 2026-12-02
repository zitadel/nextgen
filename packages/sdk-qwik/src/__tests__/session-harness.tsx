import { component$, type Signal, useTask$ } from "@qwik.dev/core";
import type { ZitadelSessionSnapshot } from "@zitadel/sdk-core/session";

import { useSession } from "../index";

/**
 * Renders the status and the display name that {@link useSession} reports, and refreshes the
 * session whenever the `refreshes` counter the spec owns goes up.
 *
 * It lives outside the spec because Qwik loads a component's QRL by importing its module, and
 * re-importing a spec file would re-run that file's `describe` calls.
 *
 * @param props.refreshes - A counter the spec raises to ask for a refresh.
 * @param props.refreshed - A signal that receives the snapshot the refresh resolved with.
 * @returns The status, the display name and the refresh button.
 */
export const SessionHarness = component$<{
  projectId: string;
  refreshes?: Signal<number>;
  refreshed?: Signal<ZitadelSessionSnapshot | undefined>;
}>((props) => {
  const session = useSession({ project: { projectId: props.projectId, proxyPath: "/__nextgen" } });
  useTask$(async ({ track }) => {
    const count = track(() => props.refreshes?.value ?? 0);
    if (count > 0 && props.refreshed) {
      props.refreshed.value = await session.refresh();
    }
  });
  return (
    <div>
      <span data-status>{session.status}</span>
      <span data-name>{session.session?.display ?? "none"}</span>
    </div>
  );
});

/**
 * Renders the status and the error code of {@link useSession} for a page with no project id.
 *
 * It lives in the harness for the same reason as {@link SessionHarness}.
 */
export const NoProjectHarness = component$(() => {
  const session = useSession();
  return (
    <div>
      <span data-status>{session.status}</span>
      <span data-code>{session.error?.code ?? ""}</span>
    </div>
  );
});
