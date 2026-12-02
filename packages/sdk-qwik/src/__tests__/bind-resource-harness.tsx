import { component$, useVisibleTask$ } from "@qwik.dev/core";

import { useBindResource } from "../hooks/bind-resource";

/**
 * Renders the status and the field names of the result that `useBindResource` returns for the
 * session, so the component renders again when the answer arrives.
 *
 * It lives outside the spec because Qwik loads a component's QRL by importing its module, and
 * re-importing a spec file would re-run that file's `describe` calls.
 *
 * @returns The status and the sorted field names.
 */
export const BindResourceHarness = component$<{ projectId: string }>(({ projectId }) => {
  const bound = useBindResource("useThing", "session", { projectId });
  // biome-ignore lint/correctness/noQwikUseVisibleTask: the refresh is driven from the browser, as a page event would drive it.
  useVisibleTask$(
    ({ cleanup }) => {
      const refresh = (): void => {
        void bound.refresh();
      };
      document.addEventListener("harness-refresh", refresh);
      cleanup(() => {
        document.removeEventListener("harness-refresh", refresh);
      });
    },
    { strategy: "document-ready" },
  );
  return (
    <div>
      <span data-status>{bound.status}</span>
      <span data-display>{bound.session?.display}</span>
      <span data-keys>{Object.keys(bound).sort().join(",")}</span>
      <span data-refresh-type>{typeof bound.refresh}</span>
    </div>
  );
});
