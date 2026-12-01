import { component$ } from "@qwik.dev/core";

import type { ZitadelProject } from "@zitadel/api/config";

import { useSession, useUser } from "../index";

/**
 * Renders the status and the display name of {@link useSession}, with the project the spec
 * configured or none.
 *
 * It lives outside the spec because Qwik loads a component's QRL by importing its module, and
 * re-importing a spec file would re-run that file's `describe` calls.
 *
 * @param props.project - The project to pass to the hook, or none.
 * @returns The status and the display name.
 */
export const SessionProbe = component$<{ project?: ZitadelProject }>((props) => {
  const session = useSession(props.project ? { project: props.project } : {});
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
 * @param props.project - The project to pass to the hook, or none.
 * @returns The status and the display name.
 */
export const UserProbe = component$<{ project?: ZitadelProject }>((props) => {
  const user = useUser(props.project ? { project: props.project } : {});
  return (
    <div>
      <span data-testid="status">{user.status}</span>
      <span data-testid="name">{user.user?.display ?? ""}</span>
    </div>
  );
});
