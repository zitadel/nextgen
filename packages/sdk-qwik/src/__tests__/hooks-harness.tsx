import { component$ } from "@qwik.dev/core";

import { useSession, useUser } from "../index";

const project = { projectId: "proj-1", proxyPath: "/__nextgen" };

/**
 * Renders the status and the display name of {@link useSession}, with the project the spec
 * configured or none.
 *
 * It lives outside the spec because Qwik loads a component's QRL by importing its module, and
 * re-importing a spec file would re-run that file's `describe` calls.
 *
 * @param props.configured - Whether to pass the project to the hook.
 * @returns The status and the display name.
 */
export const SessionProbe = component$<{ configured: boolean }>((props) => {
  const session = useSession(props.configured ? { project } : {});
  return (
    <div>
      <span data-testid="status">{session.status}</span>
      <span data-testid="name">{session.session?.display ?? ""}</span>
    </div>
  );
});

/**
 * Renders the status and the display name of {@link useUser}, with the project the spec
 * configured or none.
 *
 * It lives in the harness for the same reason as {@link SessionProbe}.
 *
 * @param props.configured - Whether to pass the project to the hook.
 * @returns The status and the display name.
 */
export const UserProbe = component$<{ configured: boolean }>((props) => {
  const user = useUser(props.configured ? { project } : {});
  return (
    <div>
      <span data-testid="status">{user.status}</span>
      <span data-testid="name">{user.user?.display ?? ""}</span>
    </div>
  );
});
