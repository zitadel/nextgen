import { component$, type Signal, useTask$ } from "@qwik.dev/core";

import { useMyConsents } from "../../index";

/**
 * Renders the number of consents that {@link useMyConsents} reports, and removes one consent
 * whenever the `removals` counter the spec owns goes up.
 *
 * It lives outside the spec for the same reason as {@link ProfileHarness}: Qwik loads a component's
 * QRL by importing its module.
 *
 * @param props.removals - A counter the spec raises to ask for a removal.
 * @returns The number of consents, or `unread` before the first read.
 */
export const ConsentsHarness = component$<{ removals?: Signal<number> }>((props) => {
  const consents = useMyConsents();
  useTask$(async ({ track }) => {
    const count = track(() => props.removals?.value ?? 0);
    if (count > 0) {
      await consents.remove("consent-1");
    }
  });
  return <span data-count>{consents.data?.consents.length ?? "unread"}</span>;
});
