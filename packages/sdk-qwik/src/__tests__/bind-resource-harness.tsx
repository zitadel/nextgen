import { component$ } from "@qwik.dev/core";

import { bindResource } from "../hooks/bind-resource";

/**
 * Renders the status and the field names of the result that `bindResource` returns for the
 * session, so the component renders again when the answer arrives.
 *
 * It lives outside the spec because Qwik loads a component's QRL by importing its module, and
 * re-importing a spec file would re-run that file's `describe` calls.
 *
 * @returns The status and the sorted field names.
 */
export const BindResourceHarness = component$(() => {
  const bound = bindResource("useThing", "session", { projectId: "proj-1" });
  return (
    <div>
      <span data-status>{bound.status}</span>
      <span data-keys>{Object.keys(bound).sort().join(",")}</span>
    </div>
  );
});
