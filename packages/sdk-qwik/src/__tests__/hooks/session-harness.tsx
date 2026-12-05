import {
  component$,
  type Signal,
  useConstant,
  useSignal,
  useTask$,
  useVisibleTask$,
} from "@qwik.dev/core";
import type { ZitadelSessionSnapshot } from "@zitadel/sdk-core/session";

import { useSession } from "../../index";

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
  refreshes?: Signal<number>;
  refreshed?: Signal<ZitadelSessionSnapshot | undefined>;
}>((props) => {
  const session = useSession();
  const firstStatus = useConstant(() => session.status);
  useTask$(async ({ track }) => {
    const count = track(() => props.refreshes?.value ?? 0);
    if (count > 0 && props.refreshed) {
      props.refreshed.value = await session.refresh();
    }
  });
  return (
    <div>
      <span data-first={firstStatus}>{firstStatus}</span>
      <span data-status>{session.status}</span>
      <span data-name>{session.session?.display ?? "none"}</span>
    </div>
  );
});

/**
 * Calls {@link useSession} from a visible task, after the component has mounted, and renders what
 * the call gave: the status, or the code of the error it threw.
 *
 * @returns The outcome of the late call.
 */
export const LateSessionHarness = component$(() => {
  const late = useSignal("not called");
  // biome-ignore lint/correctness/noQwikUseVisibleTask: the test needs a call made after the component mounted.
  useVisibleTask$(() => {
    try {
      late.value = useSession().status;
    } catch (error) {
      late.value = (error as { code?: string }).code ?? String(error);
    }
  });
  return <span data-late>{late.value}</span>;
});
