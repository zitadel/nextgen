/** @jsxImportSource remix/component */
import { clientEntry, type EntryComponent, type Handle } from "remix/component";

import { bindResource } from "../../hooks/bind-resource";

/** The client entry that binds the session store and renders its status. */
export const BindHarness: EntryComponent<Record<string, never>> = clientEntry<
  Record<string, never>
>("/bind-harness.js#BindHarness", function BindHarness(handle: Handle) {
  const bound = bindResource(handle, "useThing", "session");
  return () => <span>{bound.status}</span>;
});
