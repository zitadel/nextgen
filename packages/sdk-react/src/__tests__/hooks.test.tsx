import { cleanup, render } from "@testing-library/react";
import { _resetConfigForTesting, configureZitadel, type ZitadelProject } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import {
  describeHookCases,
  type HookGlue,
  type HookView,
} from "@zitadel/client-sdk-contract/hooks";
import { _resetSessionStoresForTesting } from "@zitadel/sdk-core/session";

import { useSession, useUser } from "../index";

function SessionProbe({ project }: { project?: ZitadelProject }) {
  const { status, session } = useSession(project ? { project } : {});
  return (
    <>
      <span data-testid="status">{status}</span>
      <span data-testid="name">{session?.display ?? ""}</span>
    </>
  );
}

function UserProbe({ project }: { project?: ZitadelProject }) {
  const { status, user } = useUser(project ? { project } : {});
  return (
    <>
      <span data-testid="status">{status}</span>
      <span data-testid="name">{user?.display ?? ""}</span>
    </>
  );
}

const glue: HookGlue = {
  kinds: ["session", "user"],
  reset() {
    cleanup();
    _resetConfigForTesting();
    _resetSessionStoresForTesting();
  },
  signIn() {
    applySession({
      project_id: "proj-1",
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });
  },
  async mount(kind, options): Promise<HookView> {
    const project = options.withoutProject ? undefined : configureZitadel({ projectId: "proj-1" });
    const Probe = kind === "session" ? SessionProbe : UserProbe;
    const { container, unmount } = render(<Probe project={project} />);
    const text = (id: string): string | null => {
      return container.querySelector(`[data-testid="${id}"]`)?.textContent ?? null;
    };
    return {
      status: () => text("status"),
      name: () => text("name"),
      unmount,
    };
  },
};

describeHookCases(glue);
