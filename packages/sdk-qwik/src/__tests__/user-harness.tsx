import { component$ } from "@qwik.dev/core";

import { useUser } from "../index";

/**
 * Renders the status of `useUser()` called without options, and the names of its result's fields.
 *
 * It lives outside the spec because Qwik loads a component's QRL by importing its module, and
 * re-importing a spec file would re-run that file's `describe` calls.
 *
 * @returns The status and the sorted field names.
 */
export const DefaultUserProbe = component$(() => {
  const user = useUser();
  return (
    <div>
      <span data-status>{user.status}</span>
      <span data-keys>{Object.keys(user).sort().join(",")}</span>
    </div>
  );
});
